package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/it-timo/goboot/pkg/config"
	"github.com/it-timo/goboot/pkg/goboot"
	"github.com/it-timo/goboot/pkg/regeneration"
	"github.com/rs/zerolog"
)

type failingWriter struct {
	buf       bytes.Buffer
	prefixLen int
	err       error
}

func (w *failingWriter) Write(p []byte) (int, error) {
	remaining := w.prefixLen - w.buf.Len()
	if remaining > 0 {
		n := min(len(p), remaining)
		written, _ := w.buf.Write(p[:n])

		return written, w.err
	}

	return 0, w.err
}

const (
	generatedProjectName = "Generated"
	standardProfile      = "standard"
	testBinaryName       = "goboot"
	argHelp              = "--help"
)

func withFakeGo() func() {
	return withFakeGoScript("#!/usr/bin/env bash\nexit 0\n")
}

func withFakeGoScript(script string) func() {
	fakeDir, err := os.MkdirTemp("", "fake-go-*")
	if err != nil {
		panic(err)
	}

	goPath := filepath.Join(fakeDir, "go")

	err = os.WriteFile(goPath, []byte(script), 0o755)
	if err != nil {
		panic(err)
	}

	origPath := os.Getenv("PATH")

	err = os.Setenv("PATH", fakeDir+string(os.PathListSeparator)+origPath)
	if err != nil {
		panic(err)
	}

	return func() {
		_ = os.Setenv("PATH", origPath)
		_ = os.RemoveAll(fakeDir)
	}
}

var _ = Describe("CLI entrypoint", func() {
	// No BeforeEach needed for flag cleanup anymore as strictly local FlagSets are used.
	It("runs end-to-end with a minimal valid config", func() {
		tempDir := GinkgoT().TempDir()
		configFile := filepath.Join(tempDir, "goboot.yml")
		targetDir := filepath.Join(tempDir, "out")

		yamlContent, err := loadTestFixtureWithVars("cmd_goboot/goboot/minimal.yml", map[string]string{
			fixtureProjectName: "CliProject",
			fixtureTargetDir:   targetDir,
		})
		Expect(err).NotTo(HaveOccurred())
		Expect(os.WriteFile(configFile, yamlContent, 0o644)).To(Succeed())

		// Pass args explicitly, avoiding os.Args hacks
		err = run([]string{argConfig, configFile})
		Expect(err).To(Succeed())

		info, err := os.Stat(targetDir)
		Expect(err).NotTo(HaveOccurred())
		Expect(info.IsDir()).To(BeTrue())
	})

	It("returns error for missing config file", func() {
		err := run([]string{argConfig, missingConfigPath})
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("failed to initialize configuration"))
	})

	It("returns error for malformed flags", func() {
		err := run([]string{"--unknown-flag"})
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("failed to parse flags"))
	})

	It("returns error for invalid log level", func() {
		err := run([]string{"--log-level", "verbose"})
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("invalid --log-level value"))
	})

	It("returns error for malformed YAML", func() {
		tempDir := GinkgoT().TempDir()
		configFile := filepath.Join(tempDir, "goboot.yml")
		yamlContent, err := loadTestFixture("cmd_goboot/goboot/invalid.yml")
		Expect(err).NotTo(HaveOccurred())
		Expect(os.WriteFile(configFile, yamlContent, 0o644)).To(Succeed())

		err = run([]string{argConfig, configFile})
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("failed to initialize configuration"))
	})

	It("returns error when service registration fails", func() {
		tempDir := GinkgoT().TempDir()
		configFile := filepath.Join(tempDir, "goboot.yml")
		// no services declared -> RegisterServices fails
		yamlContent, err := loadTestFixtureWithVars("cmd_goboot/goboot/missing_services.yml", map[string]string{
			fixtureTargetDir: filepath.Join(tempDir, "out"),
		})
		Expect(err).NotTo(HaveOccurred())
		Expect(os.WriteFile(configFile, yamlContent, 0o644)).To(Succeed())

		err = run([]string{argConfig, configFile})
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("service registration failed"))
		Expect(commandExitCode(err)).To(Equal(exitGeneration))
	})

	It("returns error when service execution fails", func() {
		tempDir := GinkgoT().TempDir()
		configFile := filepath.Join(tempDir, "goboot.yml")
		baseProjConfig := filepath.Join(tempDir, "base_project.yml")
		sourceDir := filepath.Join(tempDir, "templates")
		Expect(os.MkdirAll(sourceDir, 0o755)).To(Succeed())
		// invalid template filename to force render path failure
		Expect(os.WriteFile(filepath.Join(sourceDir, "{{.ProjectName"), []byte("content"), 0o644)).To(Succeed())

		baseProjContent, err := loadTestFixtureWithVars("cmd_goboot/goboot/service_execution_base_project.yml",
			map[string]string{
				fixtureSourceDir: sourceDir,
			})
		Expect(err).NotTo(HaveOccurred())
		Expect(os.WriteFile(baseProjConfig, baseProjContent, 0o644)).To(Succeed())

		yamlContent, err := loadTestFixtureWithVars("cmd_goboot/goboot/service_execution_goboot.yml", map[string]string{
			fixtureTargetDir:   filepath.Join(tempDir, "out"),
			fixtureBaseProject: baseProjConfig,
		})
		Expect(err).NotTo(HaveOccurred())
		Expect(os.WriteFile(configFile, yamlContent, 0o644)).To(Succeed())

		err = run([]string{argConfig, configFile})
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("service execution failed"))
	})

	It("accepts a valid log level", func() {
		tempDir := GinkgoT().TempDir()
		configFile := filepath.Join(tempDir, "goboot.yml")
		targetDir := filepath.Join(tempDir, "out")

		yamlContent, err := loadTestFixtureWithVars("cmd_goboot/goboot/minimal.yml", map[string]string{
			fixtureProjectName: "CliProject",
			fixtureTargetDir:   targetDir,
		})
		Expect(err).NotTo(HaveOccurred())
		Expect(os.WriteFile(configFile, yamlContent, 0o644)).To(Succeed())

		err = run([]string{argConfig, configFile, "--log-level", "debug"})
		Expect(err).To(Succeed())
	})

	It("skips host go mod tidy when requested", func() {
		defer withFakeGoScript("#!/usr/bin/env bash\nexit 42\n")()

		tempDir := GinkgoT().TempDir()
		configFile := filepath.Join(tempDir, "goboot.yml")
		targetDir := filepath.Join(tempDir, "out")

		yamlContent, err := loadTestFixtureWithVars("cmd_goboot/goboot/minimal.yml", map[string]string{
			fixtureProjectName: "CliSkipTidy",
			fixtureTargetDir:   targetDir,
		})
		Expect(err).NotTo(HaveOccurred())
		Expect(os.WriteFile(configFile, yamlContent, 0o644)).To(Succeed())

		err = run([]string{argConfig, configFile, "--skip-go-mod-tidy"})
		Expect(err).To(Succeed())
	})

	It("resolves relative sibling module replacements against the configured target during tidy", func() {
		root := GinkgoT().TempDir()
		stagingRoot := filepath.Join(root, "staging")
		stagedProject := filepath.Join(stagingRoot, generatedProjectName)
		targetRoot := filepath.Join(root, "target")
		targetProject := filepath.Join(targetRoot, generatedProjectName)
		sharedModule := filepath.Join(targetRoot, "shared")

		Expect(os.MkdirAll(stagedProject, 0o755)).To(Succeed())
		Expect(os.MkdirAll(sharedModule, 0o755)).To(Succeed())
		Expect(os.WriteFile(
			filepath.Join(stagedProject, "go.mod"),
			[]byte(`module example.com/generated

go 1.21

require example.com/shared v0.0.0

replace example.com/shared => ../shared
`),
			0o644,
		)).To(Succeed())
		Expect(os.WriteFile(
			filepath.Join(stagedProject, "main.go"),
			[]byte("package main\n\nimport \"example.com/shared\"\n\nfunc main() { _ = shared.Value }\n"),
			0o644,
		)).To(Succeed())
		Expect(os.WriteFile(
			filepath.Join(sharedModule, "go.mod"),
			[]byte("module example.com/shared\n\ngo 1.21\n"),
			0o644,
		)).To(Succeed())
		Expect(os.WriteFile(
			filepath.Join(sharedModule, "shared.go"),
			[]byte("package shared\n\nconst Value = \"available\"\n"),
			0o644,
		)).To(Succeed())

		app := goboot.NewGoBoot(&config.GoBoot{
			TargetPath:  stagingRoot,
			ProjectName: generatedProjectName,
		})
		err := app.RunGoModTidyWithTarget(true, targetProject)
		Expect(err).NotTo(HaveOccurred())

		goMod, err := os.ReadFile(filepath.Join(stagedProject, "go.mod"))
		Expect(err).NotTo(HaveOccurred())
		Expect(string(goMod)).To(ContainSubstring("replace example.com/shared => ../shared"))
		Expect(string(goMod)).NotTo(ContainSubstring(filepath.ToSlash(sharedModule)))

		Expect(os.WriteFile(
			filepath.Join(stagedProject, "go.mod"),
			[]byte(`module example.com/generated

go 1.21

require example.com/shared v0.0.0

replace (
	example.com/shared => ../shared
)
`),
			0o644,
		)).To(Succeed())

		err = app.RunGoModTidyWithTarget(true, targetProject)
		Expect(err).NotTo(HaveOccurred())

		goMod, err = os.ReadFile(filepath.Join(stagedProject, "go.mod"))
		Expect(err).NotTo(HaveOccurred())
		Expect(string(goMod)).To(ContainSubstring("example.com/shared => ../shared"))
		Expect(string(goMod)).NotTo(ContainSubstring(filepath.ToSlash(sharedModule)))
	})

	It("resolves a bare parent-directory module replacement against the configured target", func() {
		root := GinkgoT().TempDir()
		stagingRoot := filepath.Join(root, "staging")
		stagedProject := filepath.Join(stagingRoot, generatedProjectName)
		parentModule := filepath.Join(root, "target", "nested")
		targetProject := filepath.Join(parentModule, generatedProjectName)

		Expect(os.MkdirAll(stagedProject, 0o755)).To(Succeed())
		Expect(os.MkdirAll(parentModule, 0o755)).To(Succeed())
		Expect(os.WriteFile(
			filepath.Join(stagedProject, "go.mod"),
			[]byte(`module example.com/generated

go 1.21

require example.com/parent v0.0.0

replace example.com/parent => ..
`),
			0o644,
		)).To(Succeed())
		Expect(os.WriteFile(
			filepath.Join(stagedProject, "main.go"),
			[]byte("package main\n\nimport \"example.com/parent\"\n\nfunc main() { _ = parent.Value }\n"),
			0o644,
		)).To(Succeed())
		Expect(os.WriteFile(
			filepath.Join(parentModule, "go.mod"),
			[]byte("module example.com/parent\n\ngo 1.21\n"),
			0o644,
		)).To(Succeed())
		Expect(os.WriteFile(
			filepath.Join(parentModule, "parent.go"),
			[]byte("package parent\n\nconst Value = \"available\"\n"),
			0o644,
		)).To(Succeed())

		app := goboot.NewGoBoot(&config.GoBoot{
			TargetPath:  stagingRoot,
			ProjectName: generatedProjectName,
		})
		err := app.RunGoModTidyWithTarget(true, targetProject)
		Expect(err).NotTo(HaveOccurred())

		goMod, err := os.ReadFile(filepath.Join(stagedProject, "go.mod"))
		Expect(err).NotTo(HaveOccurred())
		Expect(string(goMod)).To(ContainSubstring("replace example.com/parent => .."))
		Expect(string(goMod)).NotTo(ContainSubstring(filepath.ToSlash(parentModule)))
	})

	It("keeps dependencies imported by retained user source during tidy", func() {
		root := GinkgoT().TempDir()
		stagingRoot := filepath.Join(root, "staging")
		stagedProject := filepath.Join(stagingRoot, generatedProjectName)
		targetRoot := filepath.Join(root, "target")
		targetProject := filepath.Join(targetRoot, generatedProjectName)
		sharedModule := filepath.Join(targetRoot, "shared")

		Expect(os.MkdirAll(stagedProject, 0o755)).To(Succeed())
		Expect(os.MkdirAll(targetProject, 0o755)).To(Succeed())
		Expect(os.MkdirAll(sharedModule, 0o755)).To(Succeed())
		Expect(os.WriteFile(
			filepath.Join(stagedProject, "go.mod"),
			[]byte(`module example.com/generated

go 1.21

replace example.com/shared => ../shared
`),
			0o644,
		)).To(Succeed())
		Expect(os.WriteFile(
			filepath.Join(stagedProject, "main.go"),
			[]byte("package main\n\nfunc main() {}\n"),
			0o644,
		)).To(Succeed())
		Expect(os.WriteFile(
			filepath.Join(targetProject, "user.go"),
			[]byte("package main\n\nimport \"example.com/shared\"\n\nfunc retainedValue() string { return shared.Value }\n"),
			0o644,
		)).To(Succeed())
		Expect(os.WriteFile(
			filepath.Join(sharedModule, "go.mod"),
			[]byte("module example.com/shared\n\ngo 1.21\n"),
			0o644,
		)).To(Succeed())
		Expect(os.WriteFile(
			filepath.Join(sharedModule, "shared.go"),
			[]byte("package shared\n\nconst Value = \"available\"\n"),
			0o644,
		)).To(Succeed())

		cfg := &config.GoBoot{
			TargetPath:  stagingRoot,
			ProjectName: generatedProjectName,
			Profile:     standardProfile,
		}
		err := runStagedGoModTidy(
			cfg,
			zerolog.Nop(),
			true,
			stagedProject,
			targetProject,
			regeneration.PolicyReplace,
			true,
		)
		Expect(err).NotTo(HaveOccurred())

		goMod, err := os.ReadFile(filepath.Join(stagedProject, "go.mod"))
		Expect(err).NotTo(HaveOccurred())
		Expect(string(goMod)).To(ContainSubstring("require example.com/shared v0.0.0"))

		_, err = regeneration.Apply(regeneration.Request{
			StagedProject:    stagedProject,
			TargetProject:    targetProject,
			GeneratorVersion: version,
			Profile:          cfg.Profile,
			Policy:           regeneration.PolicyReplace,
		})
		Expect(err).NotTo(HaveOccurred())

		cmd := exec.Command("go", "test")
		cmd.Dir = targetProject
		output, err := cmd.CombinedOutput()
		Expect(err).NotTo(HaveOccurred(), string(output))
	})

	It("does not reclaim ownership of a preserved user-edited go.mod", func() {
		root := GinkgoT().TempDir()
		stagingRoot := filepath.Join(root, "staging")
		stagedProject := filepath.Join(stagingRoot, generatedProjectName)
		targetProject := filepath.Join(root, "target", generatedProjectName)
		generatedGoMod := []byte("module example.com/generated\n\ngo 1.21\n")

		Expect(os.MkdirAll(stagedProject, 0o755)).To(Succeed())
		Expect(os.WriteFile(filepath.Join(stagedProject, "go.mod"), generatedGoMod, 0o644)).To(Succeed())
		Expect(os.WriteFile(
			filepath.Join(stagedProject, "main.go"),
			[]byte("package main\n\nfunc main() {}\n"),
			0o644,
		)).To(Succeed())

		request := regeneration.Request{
			StagedProject:    stagedProject,
			TargetProject:    targetProject,
			GeneratorVersion: version,
			Profile:          standardProfile,
			Policy:           regeneration.PolicyReplace,
		}
		_, err := regeneration.Apply(request)
		Expect(err).NotTo(HaveOccurred())

		userGoMod := append(append([]byte(nil), generatedGoMod...), []byte("\n// user customization\n")...)
		Expect(os.WriteFile(filepath.Join(targetProject, "go.mod"), userGoMod, 0o644)).To(Succeed())

		cfg := &config.GoBoot{
			TargetPath:  stagingRoot,
			ProjectName: generatedProjectName,
			Profile:     standardProfile,
		}
		err = runStagedGoModTidy(
			cfg,
			zerolog.Nop(),
			true,
			stagedProject,
			targetProject,
			regeneration.PolicyPreserve,
			true,
		)
		Expect(err).NotTo(HaveOccurred())

		stagedGoMod, err := os.ReadFile(filepath.Join(stagedProject, "go.mod"))
		Expect(err).NotTo(HaveOccurred())
		Expect(string(stagedGoMod)).NotTo(ContainSubstring("user customization"))

		request.Policy = regeneration.PolicyPreserve
		plan, err := regeneration.Apply(request)
		Expect(err).NotTo(HaveOccurred())
		Expect(plan.Count(regeneration.ActionPreserve)).To(Equal(1))

		request.Policy = regeneration.PolicyManaged
		plan, err = regeneration.Apply(request)
		Expect(regeneration.IsConflict(err)).To(BeTrue())
		Expect(plan.Count(regeneration.ActionConflict)).To(Equal(1))

		targetGoMod, err := os.ReadFile(filepath.Join(targetProject, "go.mod"))
		Expect(err).NotTo(HaveOccurred())
		Expect(string(targetGoMod)).To(ContainSubstring("user customization"))
	})

	It("prints a dry-run plan without changing the target", func() {
		tempDir := GinkgoT().TempDir()
		configFile := filepath.Join(tempDir, "goboot.yml")
		targetDir := filepath.Join(tempDir, "out")
		targetProject := filepath.Join(targetDir, "CliDryRun")
		lockPath := filepath.Join(targetDir, ".CliDryRun.goboot.lock")
		Expect(os.MkdirAll(targetDir, 0o755)).To(Succeed())

		yamlContent, err := loadTestFixtureWithVars("cmd_goboot/goboot/minimal.yml", map[string]string{
			fixtureProjectName: "CliDryRun",
			fixtureTargetDir:   targetDir,
		})
		Expect(err).NotTo(HaveOccurred())
		Expect(os.WriteFile(configFile, yamlContent, 0o644)).To(Succeed())

		originalWriter := outputWriter
		buffer := &bytes.Buffer{}

		outputWriter = buffer
		defer func() {
			outputWriter = originalWriter
		}()

		err = run([]string{argConfig, configFile, "--dry-run"})
		Expect(err).To(Succeed())
		Expect(targetProject).NotTo(BeAnExistingFile())
		Expect(lockPath).NotTo(BeAnExistingFile())
		Expect(buffer.String()).To(ContainSubstring("CREATE\t.goboot-manifest.yml"))
		Expect(buffer.String()).To(ContainSubstring("dry run completed"))
	})

	DescribeTable("keeps existing user files unchanged during dependency tidy",
		func(lockSnapshot bool, fakeGo string, wantError bool) {
			defer withFakeGoScript(fakeGo)()

			root := GinkgoT().TempDir()
			stagedProject := filepath.Join(root, "staged")
			targetProject := filepath.Join(root, generatedProjectName)

			Expect(os.Mkdir(stagedProject, 0o755)).To(Succeed())
			Expect(os.Mkdir(targetProject, 0o755)).To(Succeed())

			goMod := []byte("module example.com/generated\n\ngo 1.21\n")
			Expect(os.WriteFile(filepath.Join(stagedProject, goModFileName), goMod, 0o644)).To(Succeed())

			userFile := filepath.Join(targetProject, "notes.txt")
			userContents := []byte("original user content")
			Expect(os.WriteFile(userFile, userContents, 0o644)).To(Succeed())

			cfg := &config.GoBoot{ProjectName: generatedProjectName, Profile: standardProfile}
			err := runStagedGoModTidy(
				cfg, zerolog.Nop(), true, stagedProject, targetProject, regeneration.PolicyManaged, lockSnapshot,
			)

			if wantError {
				Expect(err).To(MatchError(ContainSubstring("dependency view is missing go.mod after tidy")))
			} else {
				Expect(err).NotTo(HaveOccurred())
				Expect(filepath.Join(root, "."+generatedProjectName+".goboot.lock")).NotTo(BeAnExistingFile())

				sum, err := os.ReadFile(filepath.Join(stagedProject, goSumFileName))
				Expect(err).NotTo(HaveOccurred())
				Expect(string(sum)).To(Equal("checksum"))
			}

			content, err := os.ReadFile(userFile)
			Expect(err).NotTo(HaveOccurred())
			Expect(content).To(Equal(userContents))
			Expect(filepath.Join(targetProject, goModFileName)).NotTo(BeAnExistingFile())
			Expect(filepath.Join(targetProject, regeneration.ManifestFileName)).NotTo(BeAnExistingFile())
		},
		Entry("dry run with an existing user file", false,
			"#!/usr/bin/env bash\nprintf changed > notes.txt\nprintf checksum > go.sum\n", false),
		Entry("tidy unexpectedly removes go.mod", true, "#!/usr/bin/env bash\nrm go.mod\n", true),
	)

	It("rejects an invalid regeneration-policy override", func() {
		tempDir := GinkgoT().TempDir()
		configFile := filepath.Join(tempDir, "goboot.yml")

		yamlContent, err := loadTestFixtureWithVars("cmd_goboot/goboot/minimal.yml", map[string]string{
			fixtureProjectName: "CliPolicy",
			fixtureTargetDir:   filepath.Join(tempDir, "out"),
		})
		Expect(err).NotTo(HaveOccurred())
		Expect(os.WriteFile(configFile, yamlContent, 0o644)).To(Succeed())

		err = run([]string{argConfig, configFile, "--regeneration-policy", "merge"})
		Expect(err).To(MatchError(ContainSubstring("invalid regeneration policy")))
	})

	It("validates configuration without generating output", func() {
		tempDir := GinkgoT().TempDir()
		configFile := filepath.Join(tempDir, "goboot.yml")
		targetDir := filepath.Join(tempDir, "out")

		yamlContent, err := loadTestFixtureWithVars("cmd_goboot/goboot/minimal.yml", map[string]string{
			fixtureProjectName: "CliValidate",
			fixtureTargetDir:   targetDir,
		})
		Expect(err).NotTo(HaveOccurred())
		Expect(os.WriteFile(configFile, yamlContent, 0o644)).To(Succeed())

		originalWriter := outputWriter
		buffer := &bytes.Buffer{}

		outputWriter = buffer
		defer func() {
			outputWriter = originalWriter
		}()

		err = run([]string{argConfig, configFile, argValidate})
		Expect(err).NotTo(HaveOccurred())
		Expect(targetDir).NotTo(BeAnExistingFile())
		Expect(buffer.String()).To(Equal("configuration is valid.\n"))
	})

	It("emits one machine-readable validation result", func() {
		tempDir := GinkgoT().TempDir()
		configFile := filepath.Join(tempDir, "goboot.yml")

		yamlContent, err := loadTestFixtureWithVars("cmd_goboot/goboot/minimal.yml", map[string]string{
			fixtureProjectName: "CliJSON",
			fixtureTargetDir:   filepath.Join(tempDir, "out"),
		})
		Expect(err).NotTo(HaveOccurred())
		Expect(os.WriteFile(configFile, yamlContent, 0o644)).To(Succeed())

		originalWriter := outputWriter
		buffer := &bytes.Buffer{}

		outputWriter = buffer
		defer func() {
			outputWriter = originalWriter
		}()

		err = run([]string{argConfig, configFile, argValidate, argOutput, string(outputJSON)})
		Expect(err).NotTo(HaveOccurred())

		var result successResult
		Expect(json.Unmarshal(buffer.Bytes(), &result)).To(Succeed())
		Expect(result.Status).To(Equal("success"))
		Expect(result.Operation).To(Equal(operationValidate))
		Expect(result.Project).To(Equal("CliJSON"))
	})

	It("prints version without loading configuration", func() {
		originalWriter := outputWriter
		buffer := &bytes.Buffer{}

		outputWriter = buffer
		defer func() {
			outputWriter = originalWriter
		}()

		err := run([]string{"--version"})
		Expect(err).NotTo(HaveOccurred())
		Expect(buffer.String()).To(Equal("goboot " + version + "\n"))
	})

	It("prints help successfully without loading configuration", func() {
		originalWriter := outputWriter
		buffer := &bytes.Buffer{}

		outputWriter = buffer
		defer func() {
			outputWriter = originalWriter
		}()

		err := run([]string{argHelp})
		Expect(err).NotTo(HaveOccurred())
		Expect(buffer.String()).To(ContainSubstring("Usage of goboot:"))
		Expect(buffer.String()).To(ContainSubstring("-validate"))
	})

	It("prints JSON help when --output json is passed with --help", func() {
		originalWriter := outputWriter
		buffer := &bytes.Buffer{}

		outputWriter = buffer
		defer func() {
			outputWriter = originalWriter
		}()

		err := run([]string{"--output", string(outputJSON), argHelp})
		Expect(err).NotTo(HaveOccurred())

		var payload successResult
		Expect(json.Unmarshal(buffer.Bytes(), &payload)).To(Succeed())
		Expect(payload.Status).To(Equal("success"))
		Expect(payload.Operation).To(Equal(operationHelp))
		Expect(payload.Message).To(ContainSubstring("Usage of goboot:"))
	})

	DescribeTable("assigns stable exit codes",
		func(args []string, expectedCode int) {
			err := run(args)
			Expect(commandExitCode(err)).To(Equal(expectedCode))
		},
		Entry("usage errors", []string{"--output", "xml"}, exitUsage),
		Entry("configuration errors", []string{argConfig, missingConfigPath}, exitConfig),
	)

	It("assigns the dedicated conflict exit code and preserves the target", func() {
		tempDir := GinkgoT().TempDir()
		stagingRoot := filepath.Join(tempDir, "staging")
		targetRoot := filepath.Join(tempDir, "target")
		projectName := "ConflictProject"
		stagedProject := filepath.Join(stagingRoot, projectName)
		targetProject := filepath.Join(targetRoot, projectName)

		Expect(os.MkdirAll(stagedProject, 0o755)).To(Succeed())
		Expect(os.MkdirAll(targetProject, 0o755)).To(Succeed())
		Expect(os.WriteFile(filepath.Join(stagedProject, "README.md"), []byte("generated\n"), 0o644)).To(Succeed())
		Expect(os.WriteFile(filepath.Join(targetProject, "README.md"), []byte("user\n"), 0o644)).To(Succeed())

		_, err := applyStagedProject(
			cliOptions{},
			&config.GoBoot{ProjectName: projectName},
			regeneration.PolicyManaged,
			stagingRoot,
			targetRoot,
		)
		Expect(err).To(HaveOccurred())
		Expect(commandExitCode(err)).To(Equal(exitConflict))

		content, readErr := os.ReadFile(filepath.Join(targetProject, "README.md"))
		Expect(readErr).NotTo(HaveOccurred())
		Expect(string(content)).To(Equal("user\n"))
	})

	Describe("main", func() {
		var (
			originalArgs   []string
			originalExit   func(int)
			originalWriter io.Writer
		)

		BeforeEach(func() {
			originalArgs = os.Args
			originalExit = exitFunc
			originalWriter = outputWriter
		})

		AfterEach(func() {
			os.Args = originalArgs
			exitFunc = originalExit
			outputWriter = originalWriter
		})

		It("runs without triggering exit on success", func() {
			defer withFakeGo()()

			tempDir := GinkgoT().TempDir()
			configFile := filepath.Join(tempDir, "goboot.yml")
			targetDir := filepath.Join(tempDir, "out")

			yamlContent, err := loadTestFixtureWithVars("cmd_goboot/goboot/minimal.yml", map[string]string{
				fixtureProjectName: "CliMain",
				fixtureTargetDir:   targetDir,
			})
			Expect(err).NotTo(HaveOccurred())
			Expect(os.WriteFile(configFile, yamlContent, 0o644)).To(Succeed())

			buf := &bytes.Buffer{}
			outputWriter = buf
			exitCalled := false
			exitFunc = func(code int) { exitCalled = true }
			os.Args = []string{testBinaryName, argConfig, configFile}

			main()

			Expect(exitCalled).To(BeFalse())
			Expect(buf.String()).To(ContainSubstring("goboot execution completed successfully."))

			info, err := os.Stat(targetDir)
			Expect(err).NotTo(HaveOccurred())
			Expect(info.IsDir()).To(BeTrue())
		})

		const singleDashJSON = "-output=json"

		DescribeTable("uses the parsed output format for errors",
			func(args []string, expectedCode int, expectedCategory string, wantJSON bool) {
				buf := &bytes.Buffer{}
				outputWriter = buf

				var exitCode int

				exitFunc = func(code int) { exitCode = code }

				os.Args = append([]string{testBinaryName}, args...)

				main()

				Expect(exitCode).To(Equal(expectedCode))

				var result errorResult

				err := json.Unmarshal(buf.Bytes(), &result)
				if wantJSON {
					Expect(err).NotTo(HaveOccurred())
					Expect(result.Category).To(Equal(expectedCategory))
					Expect(result.ExitCode).To(Equal(expectedCode))

					return
				}

				Expect(err).To(HaveOccurred())
				Expect(buf.String()).To(ContainSubstring("failed to initialize configuration"))
			},
			Entry("double-dash split", []string{argOutput, "json", argConfig, missingConfigPath},
				exitConfig, categoryConfig, true),
			Entry("single-dash inline", []string{singleDashJSON, argValidate, argConfig, missingConfigPath},
				exitConfig, categoryConfig, true),
			Entry("single-dash split with normalization", []string{"-output", " JSON ", argConfig, missingConfigPath},
				exitConfig, categoryConfig, true),
			Entry("last output flag wins", []string{"--output=json", "-output=human", argConfig, missingConfigPath},
				exitConfig, categoryConfig, false),
			Entry("output before an invalid flag", []string{singleDashJSON, "--unknown-flag"},
				exitUsage, categoryUsage, true),
			Entry("output before the option terminator", []string{singleDashJSON, "--", "-output=human"},
				exitUsage, categoryUsage, true),
			Entry("output-like config path", []string{argConfig, "--output=json"},
				exitConfig, categoryConfig, false),
		)

		DescribeTable("exits non-zero when writing JSON validation output fails",
			func(prefixLen int) {
				tempDir := GinkgoT().TempDir()
				configFile := filepath.Join(tempDir, "goboot.yml")

				yamlContent, err := loadTestFixtureWithVars("cmd_goboot/goboot/minimal.yml", map[string]string{
					fixtureProjectName: "CliFull",
					fixtureTargetDir:   filepath.Join(tempDir, "out"),
				})
				Expect(err).NotTo(HaveOccurred())
				Expect(os.WriteFile(configFile, yamlContent, 0o644)).To(Succeed())

				writer := &failingWriter{
					prefixLen: prefixLen,
					err:       errors.New("no space left on device"),
				}
				outputWriter = writer

				var exitCode int

				exitFunc = func(code int) { exitCode = code }
				os.Args = []string{testBinaryName, argConfig, configFile, argValidate, argOutput, string(outputJSON)}

				main()

				Expect(exitCode).To(Equal(exitInternal))
				Expect(writer.buf.Len()).To(Equal(prefixLen))
			},
			Entry("immediate write failure", 0),
			Entry("write failure after prefix", 8),
		)
	})
})
