package config_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/it-timo/goboot/pkg/config"
	"github.com/it-timo/goboot/pkg/goboottypes"
	"github.com/it-timo/goboot/pkg/gobootutils"
)

var (
	_ goboottypes.ProfileReceiver = (*config.BaseProjectConfig)(nil)
	_ goboottypes.ProfileReceiver = (*config.BaseLintConfig)(nil)
	_ goboottypes.ProfileReceiver = (*config.BaseTestConfig)(nil)
	_ goboottypes.ProfileReceiver = (*config.BaseGovernanceConfig)(nil)
)

const (
	profileTestRepoPath   = "github.com/test/testproject"
	profileTestSourcePath = "templates/test_base"
)

var _ = Describe("Template profiles", func() {
	Describe("When everything works as expected", func() {
		It("applies profile-specific test defaults", func() {
			cases := []struct {
				profile string
				style   string
				command string
			}{
				{goboottypes.ProfileMinimal, goboottypes.TestStyleGo, "go test ./..."},
				{goboottypes.ProfileStandard, goboottypes.TestStyleGinkgo, "-race"},
				{goboottypes.ProfileEnterprise, goboottypes.TestStyleGinkgo, "-shuffle=on"},
				{goboottypes.ProfileOSS, goboottypes.TestStyleGinkgo, "-covermode=atomic"},
			}

			for _, curCase := range cases {
				testConfig := &config.BaseTestConfig{
					SourcePath:     profileTestSourcePath,
					ProjectName:    testProjectName,
					RepoImportPath: profileTestRepoPath,
				}
				testConfig.SetProfile(curCase.profile)

				Expect(testConfig.Validate()).To(Succeed())
				Expect(testConfig.UseStyle).To(Equal(curCase.style))
				Expect(testConfig.TestCMD).To(ContainSubstring(curCase.command))

				if curCase.profile == goboottypes.ProfileStandard {
					Expect(testConfig.TestCMD).To(ContainSubstring("./..."))
				}
			}
		})

		It("preserves test failures while cleaning up coverage files", func() {
			if runtime.GOOS == "windows" {
				Skip("profile test commands use POSIX shell syntax")
			}

			for _, profile := range []string{
				goboottypes.ProfileStandard,
				goboottypes.ProfileEnterprise,
				goboottypes.ProfileOSS,
			} {
				testConfig := &config.BaseTestConfig{
					SourcePath:     profileTestSourcePath,
					ProjectName:    testProjectName,
					RepoImportPath: profileTestRepoPath,
				}
				testConfig.SetProfile(profile)
				Expect(testConfig.Validate()).To(Succeed())

				binDir := filepath.Join(GinkgoT().TempDir(), "bin")
				Expect(os.MkdirAll(binDir, 0o755)).To(Succeed())
				goCommand := filepath.Join(binDir, "go")
				script := "#!/bin/sh\nprintf coverage > coverage.txt\nexit 23\n"
				Expect(os.WriteFile(goCommand, []byte(script), 0o755)).To(Succeed())

				command := exec.Command("sh", "-c", testConfig.TestCMD) // #nosec G204 -- exercise generated test command behavior.
				command.Dir = GinkgoT().TempDir()

				command.Env = append(os.Environ(), "PATH="+binDir+string(os.PathListSeparator)+os.Getenv("PATH"))
				err := command.Run()
				Expect(err).To(HaveOccurred())
				Expect(command.ProcessState.ExitCode()).To(Equal(23))
				Expect(filepath.Join(command.Dir, "coverage.txt")).NotTo(BeAnExistingFile())
			}
		})

		It("preserves shell variables in profile test recipes rendered to Make", func() {
			if runtime.GOOS == "windows" {
				Skip("Make recipes use POSIX shell syntax")
			}

			templatePath := filepath.Join("..", "..", "templates", "local_base", "Makefile.tmpl")
			templateContent, err := os.ReadFile(templatePath)
			Expect(err).NotTo(HaveOccurred())

			for _, profile := range []string{goboottypes.ProfileEnterprise, goboottypes.ProfileOSS} {
				testConfig := &config.BaseTestConfig{
					SourcePath:     profileTestSourcePath,
					ProjectName:    testProjectName,
					RepoImportPath: profileTestRepoPath,
				}
				testConfig.SetProfile(profile)
				Expect(testConfig.Validate()).To(Succeed())

				rendered, err := gobootutils.ExecuteTemplateText(
					"profile_makefile",
					string(templateContent),
					map[string]interface{}{
						"ProjectName": testProjectName,
						"MakeScripts": map[string][]string{
							"base_test": {testConfig.TestCMD},
						},
					},
				)
				Expect(err).NotTo(HaveOccurred())

				tempDir := GinkgoT().TempDir()
				makefilePath := filepath.Join(tempDir, "Makefile")
				Expect(os.WriteFile(makefilePath, []byte(rendered), 0o644)).To(Succeed())
				Expect(os.WriteFile(filepath.Join(tempDir, ".version"), []byte("0.1.0\n"), 0o644)).To(Succeed())

				binDir := filepath.Join(tempDir, "bin")
				Expect(os.MkdirAll(binDir, 0o755)).To(Succeed())

				fakeGo := `#!/bin/sh
if [ "$1" = test ]; then
	printf coverage > coverage.txt
	exit "$TEST_EXIT_CODE"
fi
exit 0
`
				Expect(os.WriteFile(filepath.Join(binDir, "go"), []byte(fakeGo), 0o755)).To(Succeed())

				for _, testCase := range []struct {
					exitCode string
					succeeds bool
				}{
					{exitCode: "0", succeeds: true},
					{exitCode: "23", succeeds: false},
				} {
					command := exec.Command("make", "-f", makefilePath, "test")
					command.Dir = tempDir

					command.Env = append(
						os.Environ(),
						"PATH="+binDir+string(os.PathListSeparator)+os.Getenv("PATH"),
						"TEST_EXIT_CODE="+testCase.exitCode,
					)

					err := command.Run()
					if testCase.succeeds {
						Expect(err).NotTo(HaveOccurred())
					} else {
						Expect(err).To(HaveOccurred())
					}

					Expect(filepath.Join(tempDir, "coverage.txt")).NotTo(BeAnExistingFile())
				}
			}
		})

		It("preserves test failures while cleaning up coverage files", func() {
			if runtime.GOOS == "windows" {
				Skip("profile test commands use POSIX shell syntax")
			}

			for _, profile := range []string{goboottypes.ProfileEnterprise, goboottypes.ProfileOSS} {
				testConfig := &config.BaseTestConfig{
					SourcePath:     profileTestSourcePath,
					ProjectName:    testProjectName,
					RepoImportPath: profileTestRepoPath,
				}
				testConfig.SetProfile(profile)
				Expect(testConfig.Validate()).To(Succeed())

				binDir := filepath.Join(GinkgoT().TempDir(), "bin")
				Expect(os.MkdirAll(binDir, 0o755)).To(Succeed())
				goCommand := filepath.Join(binDir, "go")
				script := "#!/bin/sh\nprintf coverage > coverage.txt\nexit 23\n"
				Expect(os.WriteFile(goCommand, []byte(script), 0o755)).To(Succeed())

				command := exec.Command("sh", "-c", testConfig.TestCMD) // #nosec G204 -- exercise generated test command behavior.
				command.Dir = GinkgoT().TempDir()

				command.Env = append(os.Environ(), "PATH="+binDir+string(os.PathListSeparator)+os.Getenv("PATH"))
				err := command.Run()
				Expect(err).To(HaveOccurred())
				Expect(command.ProcessState.ExitCode()).To(Equal(23))
				Expect(filepath.Join(command.Dir, "coverage.txt")).NotTo(BeAnExistingFile())
			}
		})

		It("preserves test failures while cleaning up coverage files", func() {
			if runtime.GOOS == "windows" {
				Skip("profile test commands use POSIX shell syntax")
			}

			for _, profile := range []string{goboottypes.ProfileEnterprise, goboottypes.ProfileOSS} {
				testConfig := &config.BaseTestConfig{
					SourcePath:     profileTestSourcePath,
					ProjectName:    testProjectName,
					RepoImportPath: profileTestRepoPath,
				}
				testConfig.SetProfile(profile)
				Expect(testConfig.Validate()).To(Succeed())

				binDir := filepath.Join(GinkgoT().TempDir(), "bin")
				Expect(os.MkdirAll(binDir, 0o755)).To(Succeed())
				goCommand := filepath.Join(binDir, "go")
				script := "#!/bin/sh\nprintf coverage > coverage.txt\nexit 23\n"
				Expect(os.WriteFile(goCommand, []byte(script), 0o755)).To(Succeed())

				command := exec.Command("sh", "-c", testConfig.TestCMD) // #nosec G204 -- exercise generated test command behavior.
				command.Dir = GinkgoT().TempDir()

				command.Env = append(os.Environ(), "PATH="+binDir+string(os.PathListSeparator)+os.Getenv("PATH"))
				err := command.Run()
				Expect(err).To(HaveOccurred())
				Expect(command.ProcessState.ExitCode()).To(Equal(23))
				Expect(filepath.Join(command.Dir, "coverage.txt")).NotTo(BeAnExistingFile())
			}
		})

		It("preserves test failures while cleaning up coverage files", func() {
			if runtime.GOOS == "windows" {
				Skip("profile test commands use POSIX shell syntax")
			}

			for _, profile := range []string{goboottypes.ProfileEnterprise, goboottypes.ProfileOSS} {
				testConfig := &config.BaseTestConfig{
					SourcePath:     profileTestSourcePath,
					ProjectName:    testProjectName,
					RepoImportPath: profileTestRepoPath,
				}
				testConfig.SetProfile(profile)
				Expect(testConfig.Validate()).To(Succeed())

				binDir := filepath.Join(GinkgoT().TempDir(), "bin")
				Expect(os.MkdirAll(binDir, 0o755)).To(Succeed())
				goCommand := filepath.Join(binDir, "go")
				script := "#!/bin/sh\nprintf coverage > coverage.txt\nexit 23\n"
				Expect(os.WriteFile(goCommand, []byte(script), 0o755)).To(Succeed())

				command := exec.Command("sh", "-c", testConfig.TestCMD) // #nosec G204 -- exercise generated test command behavior.
				command.Dir = GinkgoT().TempDir()

				command.Env = append(os.Environ(), "PATH="+binDir+string(os.PathListSeparator)+os.Getenv("PATH"))
				err := command.Run()
				Expect(err).To(HaveOccurred())
				Expect(command.ProcessState.ExitCode()).To(Equal(23))
				Expect(filepath.Join(command.Dir, "coverage.txt")).NotTo(BeAnExistingFile())
			}
		})

		It("preserves test failures while cleaning up coverage files", func() {
			if runtime.GOOS == "windows" {
				Skip("profile test commands use POSIX shell syntax")
			}

			for _, profile := range []string{goboottypes.ProfileEnterprise, goboottypes.ProfileOSS} {
				testConfig := &config.BaseTestConfig{
					SourcePath:     profileTestSourcePath,
					ProjectName:    testProjectName,
					RepoImportPath: profileTestRepoPath,
				}
				testConfig.SetProfile(profile)
				Expect(testConfig.Validate()).To(Succeed())

				binDir := filepath.Join(GinkgoT().TempDir(), "bin")
				Expect(os.MkdirAll(binDir, 0o755)).To(Succeed())
				goCommand := filepath.Join(binDir, "go")
				script := "#!/bin/sh\nprintf coverage > coverage.txt\nexit 23\n"
				Expect(os.WriteFile(goCommand, []byte(script), 0o755)).To(Succeed())

				command := exec.Command("sh", "-c", testConfig.TestCMD) // #nosec G204 -- exercise generated test command behavior.
				command.Dir = GinkgoT().TempDir()

				command.Env = append(os.Environ(), "PATH="+binDir+string(os.PathListSeparator)+os.Getenv("PATH"))
				err := command.Run()
				Expect(err).To(HaveOccurred())
				Expect(command.ProcessState.ExitCode()).To(Equal(23))
				Expect(filepath.Join(command.Dir, "coverage.txt")).NotTo(BeAnExistingFile())
			}
		})

		It("preserves test failures while cleaning up coverage files", func() {
			if runtime.GOOS == "windows" {
				Skip("profile test commands use POSIX shell syntax")
			}

			for _, profile := range []string{goboottypes.ProfileEnterprise, goboottypes.ProfileOSS} {
				testConfig := &config.BaseTestConfig{
					SourcePath:     profileTestSourcePath,
					ProjectName:    testProjectName,
					RepoImportPath: profileTestRepoPath,
				}
				testConfig.SetProfile(profile)
				Expect(testConfig.Validate()).To(Succeed())

				binDir := filepath.Join(GinkgoT().TempDir(), "bin")
				Expect(os.MkdirAll(binDir, 0o755)).To(Succeed())
				goCommand := filepath.Join(binDir, "go")
				script := "#!/bin/sh\nprintf coverage > coverage.txt\nexit 23\n"
				Expect(os.WriteFile(goCommand, []byte(script), 0o755)).To(Succeed())

				command := exec.Command("sh", "-c", testConfig.TestCMD) // #nosec G204 -- exercise generated test command behavior.
				command.Dir = GinkgoT().TempDir()

				command.Env = append(os.Environ(), "PATH="+binDir+string(os.PathListSeparator)+os.Getenv("PATH"))
				err := command.Run()
				Expect(err).To(HaveOccurred())
				Expect(command.ProcessState.ExitCode()).To(Equal(23))
				Expect(filepath.Join(command.Dir, "coverage.txt")).NotTo(BeAnExistingFile())
			}
		})

		It("applies profile-specific complexity thresholds", func() {
			expectedThresholds := map[string]int{
				goboottypes.ProfileMinimal:    20,
				goboottypes.ProfileStandard:   10,
				goboottypes.ProfileEnterprise: 8,
				goboottypes.ProfileOSS:        10,
			}

			for profile, expected := range expectedThresholds {
				lintConfig := &config.BaseLintConfig{
					SourcePath:     "templates/lint_base",
					ProjectName:    testProjectName,
					RepoImportPath: profileTestRepoPath,
					Linters: map[string]*config.Linter{
						goboottypes.LinterGo: {Enabled: true},
					},
				}
				lintConfig.SetProfile(profile)

				Expect(lintConfig.Validate()).To(Succeed())
				Expect(lintConfig.CyclomaticComplexity).To(Equal(expected))
			}
		})

		It("preserves explicit test settings", func() {
			testConfig := &config.BaseTestConfig{
				SourcePath:     profileTestSourcePath,
				ProjectName:    testProjectName,
				RepoImportPath: profileTestRepoPath,
				UseStyle:       goboottypes.TestStyleGo,
				TestCMD:        "go test -count=1 ./...",
			}
			testConfig.SetProfile(goboottypes.ProfileEnterprise)

			Expect(testConfig.Validate()).To(Succeed())
			Expect(testConfig.UseStyle).To(Equal(goboottypes.TestStyleGo))
			Expect(testConfig.TestCMD).To(Equal("go test -count=1 ./..."))
		})

		It("renders a smaller Go linter set for the minimal profile", func() {
			templatePath := filepath.Join("..", "..", "templates", "lint_base", ".golangci.yml.tmpl")
			templateContent, err := os.ReadFile(templatePath)
			Expect(err).NotTo(HaveOccurred())

			lintConfig := &config.BaseLintConfig{
				SourcePath:     "templates/lint_base",
				ProjectName:    testProjectName,
				RepoImportPath: profileTestRepoPath,
				Linters: map[string]*config.Linter{
					goboottypes.LinterGo: {Enabled: true},
				},
			}
			lintConfig.SetProfile(goboottypes.ProfileMinimal)
			Expect(lintConfig.Validate()).To(Succeed())

			rendered, err := gobootutils.ExecuteTemplateText("minimal_lint", string(templateContent), lintConfig)
			Expect(err).NotTo(HaveOccurred())
			Expect(rendered).To(ContainSubstring("max-complexity: 20"))
			Expect(rendered).To(ContainSubstring("- gosec"))
			Expect(rendered).NotTo(ContainSubstring("- ginkgolinter"))
		})

		It("defaults an omitted root profile to standard", func() {
			tempDir := GinkgoT().TempDir()
			configPath := filepath.Join(tempDir, "goboot.yml")
			content := "projectName: TestProject\n" +
				"targetPath: /tmp/test\n" +
				"services: []\n"

			Expect(os.WriteFile(configPath, []byte(content), 0o644)).To(Succeed())
			goBoot := config.NewGoBoot(configPath)
			Expect(goBoot.Init()).To(Succeed())
			Expect(goBoot.Profile).To(Equal(goboottypes.ProfileStandard))
		})
	})

	Describe("When the setup is incorrect", func() {
		It("rejects unsupported root profiles", func() {
			tempDir := GinkgoT().TempDir()
			configPath := filepath.Join(tempDir, "goboot.yml")
			content := "projectName: TestProject\n" +
				"targetPath: /tmp/test\n" +
				"profile: impossible\n" +
				"services: []\n"

			Expect(os.WriteFile(configPath, []byte(content), 0o644)).To(Succeed())
			goBoot := config.NewGoBoot(configPath)
			err := goBoot.Init()
			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring("unsupported profile"))
		})
	})
})
