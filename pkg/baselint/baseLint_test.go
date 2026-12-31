package baselint_test

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/it-timo/goboot/pkg/baselint"
	"github.com/it-timo/goboot/pkg/config"
	"github.com/it-timo/goboot/pkg/goboottypes"
)

type recordingRegistrar struct {
	linesCalls map[string][]string
	fileCalls  map[string][]string
	linesErr   error
	fileErr    error
}

func (r *recordingRegistrar) RegisterLines(name string, lines []string) error {
	if r.linesCalls == nil {
		r.linesCalls = make(map[string][]string)
	}

	if r.linesErr != nil {
		return r.linesErr
	}

	r.linesCalls[name] = append([]string{}, lines...)

	return nil
}

func (r *recordingRegistrar) RegisterFile(name string, lines []string) error {
	if r.fileCalls == nil {
		r.fileCalls = make(map[string][]string)
	}

	if r.fileErr != nil {
		return r.fileErr
	}

	r.fileCalls[name] = append([]string{}, lines...)

	return nil
}

var _ = Describe("BaseLint Service", func() {
	const (
		commandGoLint   = "go-cmd"
		commandYAMLLint = "yaml-cmd"
	)

	var (
		tempDir     string
		baseLint    *baselint.BaseLint
		validConfig *config.BaseLintConfig
	)

	BeforeEach(func() {
		var err error

		tempDir, err = os.MkdirTemp("", "baselint-test-*")
		Expect(err).NotTo(HaveOccurred())

		validConfig = &config.BaseLintConfig{
			SourcePath:     tempDir,
			ProjectName:    "testproject",
			RepoImportPath: "github.com/test/testproject",
			Linters: map[string]*config.Linter{
				goboottypes.LinterGo: {
					Enabled: true,
					Cmd:     goboottypes.DefaultGoLintCmd,
				},
			},
		}

		baseLint = baselint.NewBaseLint(tempDir)
	})

	AfterEach(func() {
		if tempDir != "" {
			Expect(os.RemoveAll(tempDir)).To(Succeed())
		}
	})

	Describe("NewBaseLint", func() {
		It("creates a new BaseLint instance", func() {
			bl := baselint.NewBaseLint("/some/path")
			Expect(bl).NotTo(BeNil())
		})
	})

	Describe("ID", func() {
		It("returns the correct service identifier", func() {
			Expect(baseLint.ID()).To(Equal(goboottypes.ServiceNameBaseLint))
			Expect(baseLint.ID()).To(Equal("base_lint"))
		})
	})

	Describe("SetConfig", func() {
		var sourceDir string

		BeforeEach(func() {
			var err error

			sourceDir, err = os.MkdirTemp("", "source-*")
			Expect(err).NotTo(HaveOccurred())
		})

		AfterEach(func() {
			if sourceDir != "" {
				Expect(os.RemoveAll(sourceDir)).To(Succeed())
			}
		})

		Context("with valid config", func() {
			It("accepts BaseLintConfig", func() {
				validConfig.SourcePath = sourceDir
				err := baseLint.SetConfig(validConfig)
				Expect(err).NotTo(HaveOccurred())
			})
		})

		Context("with invalid config type", func() {
			It("returns an error for wrong config type", func() {
				wrongConfig := &config.BaseProjectConfig{}
				err := baseLint.SetConfig(wrongConfig)
				Expect(err).To(HaveOccurred())
				Expect(err.Error()).To(ContainSubstring("invalid config type"))
			})
		})

		It("fails when source and target paths are identical", func() {
			validConfig.SourcePath = tempDir
			err := baseLint.SetConfig(validConfig)
			Expect(err).To(HaveOccurred())
		})

		It("fails when source is the final project root", func() {
			projectRoot := filepath.Join(tempDir, validConfig.ProjectName)
			Expect(os.MkdirAll(projectRoot, 0o755)).To(Succeed())

			validConfig.SourcePath = projectRoot
			err := baseLint.SetConfig(validConfig)
			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring("must not overlap"))
		})

		It("rejects symlinked lint templates via template source guardrails", func() {
			if runtime.GOOS == "windows" {
				Skip("symlinks may require elevated privileges on Windows")
			}

			Expect(os.CopyFS(sourceDir, os.DirFS(filepath.Join("..", "..", "templates", "lint_base")))).To(Succeed())

			markerDir := GinkgoT().TempDir()
			markerFile := filepath.Join(markerDir, "marker.yml")
			Expect(os.WriteFile(markerFile, []byte("SYMLINK_MARKER_LINT\n"), 0o600)).To(Succeed())

			tmplPath := filepath.Join(sourceDir, ".golangci.yml"+goboottypes.TemplateSuffix)
			Expect(os.Remove(tmplPath)).To(Succeed())
			Expect(os.Symlink(markerFile, tmplPath)).To(Succeed())

			validConfig.SourcePath = sourceDir
			err := baseLint.SetConfig(validConfig)
			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring("unsupported symlink"))

			targetFile := filepath.Join(tempDir, validConfig.ProjectName, ".golangci.yml")
			Expect(targetFile).NotTo(BeAnExistingFile())
		})
	})

	Describe("SetScriptReceiver", func() {
		It("accepts a registrar implementation", func() {
			// We can't easily test the full registrar without mocking
			// but we can verify the method exists and doesn't panic
			Expect(func() {
				baseLint.SetScriptReceiver(nil)
			}).NotTo(Panic())
		})
	})

	Describe("Run", func() {
		var sourceDir string

		createTemplate := func(name, content string) {
			Expect(os.WriteFile(filepath.Join(sourceDir, name+goboottypes.TemplateSuffix), []byte(content), 0o644)).To(Succeed())
		}

		BeforeEach(func() {
			var err error

			sourceDir, err = os.MkdirTemp("", "source-*")
			Expect(err).NotTo(HaveOccurred())

			validConfig.SourcePath = sourceDir
		})

		AfterEach(func() {
			if sourceDir != "" {
				Expect(os.RemoveAll(sourceDir)).To(Succeed())
			}
		})

		It("copies and renders enabled linter templates", func() {
			createTemplate(".golangci.yml", "run: {{ .ProjectName }} {{ .RepoImportPath }}")
			createTemplate(".yamllint.yml", "yaml: {{ .ProjectName }}")

			validConfig.Linters = map[string]*config.Linter{
				goboottypes.LinterGo:   {Enabled: true, Cmd: commandGoLint},
				goboottypes.LinterYAML: {Enabled: true, Cmd: commandYAMLLint},
			}

			Expect(baseLint.SetConfig(validConfig)).To(Succeed())
			Expect(baseLint.Run()).To(Succeed())

			targetRoot := filepath.Join(tempDir, validConfig.ProjectName)
			golangFile := filepath.Join(targetRoot, ".golangci.yml")
			yamlFile := filepath.Join(targetRoot, ".yamllint.yml")

			Expect(golangFile).To(BeAnExistingFile())
			Expect(yamlFile).To(BeAnExistingFile())

			content, err := os.ReadFile(golangFile)
			Expect(err).NotTo(HaveOccurred())
			Expect(string(content)).To(ContainSubstring(validConfig.ProjectName))
			Expect(string(content)).To(ContainSubstring(validConfig.RepoImportPath))
		})

		It("skips disabled or unknown linters", func() {
			createTemplate(".golangci.yml", "run: {{ .ProjectName }}")

			validConfig.Linters = map[string]*config.Linter{
				goboottypes.LinterGo:   {Enabled: false, Cmd: commandGoLint},
				"unknown":              {Enabled: true, Cmd: "unknown-cmd"},
				goboottypes.LinterYAML: {Enabled: false, Cmd: commandYAMLLint},
			}

			Expect(baseLint.SetConfig(validConfig)).To(Succeed())
			Expect(baseLint.Run()).To(Succeed())

			targetRoot := filepath.Join(tempDir, validConfig.ProjectName)
			Expect(filepath.Join(targetRoot, ".golangci.yml")).NotTo(BeAnExistingFile())
			Expect(filepath.Join(targetRoot, ".yamllint.yml")).NotTo(BeAnExistingFile())
		})

		assertRegistersEnabledCommands := func(fileKey string, setReceiver func(*recordingRegistrar)) {
			createTemplate(".golangci.yml", "go")

			validConfig.Linters = map[string]*config.Linter{
				goboottypes.LinterGo:   {Enabled: true, Cmd: commandGoLint},
				goboottypes.LinterYAML: {Enabled: false, Cmd: commandYAMLLint},
				"unknown":              {Enabled: true, Cmd: "unknown-cmd"},
			}

			Expect(baseLint.SetConfig(validConfig)).To(Succeed())

			registrar := &recordingRegistrar{}
			setReceiver(registrar)

			Expect(baseLint.Run()).To(Succeed())

			Expect(registrar.linesCalls).To(HaveKey(goboottypes.ServiceNameBaseLint))
			Expect(registrar.linesCalls[goboottypes.ServiceNameBaseLint]).To(ConsistOf(commandGoLint))
			Expect(registrar.fileCalls).To(HaveKey(fileKey))
			Expect(registrar.fileCalls[fileKey]).To(ConsistOf("go-cmd"))
		}

		It("registers scripts for enabled linters only", func() {
			assertRegistersEnabledCommands(goboottypes.ScriptFileLint, func(reg *recordingRegistrar) {
				baseLint.SetScriptReceiver(reg)
			})
		})

		It("registers enabled linter commands in deterministic name order", func() {
			createTemplate(".golangci.yml", "go")
			createTemplate(".yamllint.yml", "yaml")

			validConfig.Linters = map[string]*config.Linter{
				goboottypes.LinterYAML:   {Enabled: true, Cmd: commandYAMLLint},
				goboottypes.LinterGo:     {Enabled: true, Cmd: commandGoLint},
				goboottypes.LinterEditor: {Enabled: true, Cmd: "editor-cmd"},
			}

			Expect(baseLint.SetConfig(validConfig)).To(Succeed())

			registrar := &recordingRegistrar{}
			baseLint.SetScriptReceiver(registrar)

			Expect(baseLint.Run()).To(Succeed())
			Expect(registrar.linesCalls[goboottypes.ServiceNameBaseLint]).To(Equal([]string{
				"editor-cmd",
				commandGoLint,
				commandYAMLLint,
			}))
		})

		It("registers CI jobs for enabled linters only", func() {
			assertRegistersEnabledCommands(goboottypes.CIFileLint, func(reg *recordingRegistrar) {
				baseLint.SetCIReceiver(reg)
			})
		})

		It("returns an error when template file is missing", func() {
			validConfig.Linters = map[string]*config.Linter{
				goboottypes.LinterGo: {Enabled: true, Cmd: commandGoLint},
			}
			// no template created

			Expect(baseLint.SetConfig(validConfig)).To(Succeed())
			err := baseLint.Run()
			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring("missing required template \".golangci.yml"))
		})

		It("propagates template rendering errors", func() {
			createTemplate(".golangci.yml", "{{") // invalid template

			validConfig.Linters = map[string]*config.Linter{
				goboottypes.LinterGo: {Enabled: true, Cmd: commandGoLint},
			}

			Expect(baseLint.SetConfig(validConfig)).To(Succeed())
			err := baseLint.Run()
			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring("failed template render"))
		})

		It("propagates registrar errors", func() {
			createTemplate(".golangci.yml", "go")

			validConfig.Linters = map[string]*config.Linter{
				goboottypes.LinterGo: {Enabled: true, Cmd: commandGoLint},
			}
			Expect(baseLint.SetConfig(validConfig)).To(Succeed())

			registrar := &recordingRegistrar{linesErr: errors.New("lines boom")}
			baseLint.SetScriptReceiver(registrar)

			err := baseLint.Run()
			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring("failed to register script commands"))
		})

		It("uses default linter command when none is provided", func() {
			createTemplate(".golangci.yml", "go")

			validConfig.Linters = map[string]*config.Linter{
				goboottypes.LinterGo: {Enabled: true, Cmd: ""},
			}
			// mimic validation pipeline to populate default commands.
			Expect(validConfig.Validate()).To(Succeed())

			Expect(baseLint.SetConfig(validConfig)).To(Succeed())

			registrar := &recordingRegistrar{}
			baseLint.SetScriptReceiver(registrar)

			Expect(baseLint.Run()).To(Succeed())

			Expect(registrar.linesCalls).To(HaveKey(goboottypes.ServiceNameBaseLint))
			Expect(registrar.linesCalls[goboottypes.ServiceNameBaseLint][0]).To(ContainSubstring("golangci-lint run"))
		})

		It("propagates registrar file errors", func() {
			createTemplate(".golangci.yml", "go")

			validConfig.Linters = map[string]*config.Linter{
				goboottypes.LinterGo: {Enabled: true, Cmd: "go-cmd"},
			}
			Expect(baseLint.SetConfig(validConfig)).To(Succeed())

			registrar := &recordingRegistrar{fileErr: errors.New("file boom")}
			baseLint.SetScriptReceiver(registrar)

			err := baseLint.Run()
			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring("failed to register script file"))
		})

		It("propagates CI registrar errors", func() {
			createTemplate(".golangci.yml", "go")

			validConfig.Linters = map[string]*config.Linter{
				goboottypes.LinterGo: {Enabled: true, Cmd: "go-cmd"},
			}
			Expect(baseLint.SetConfig(validConfig)).To(Succeed())

			registrar := &recordingRegistrar{linesErr: errors.New("ci lines boom")}
			baseLint.SetCIReceiver(registrar)

			err := baseLint.Run()
			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring("failed to register ci jobs"))
		})
	})
})
