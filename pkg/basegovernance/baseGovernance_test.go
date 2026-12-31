package basegovernance_test

import (
	"os"
	"path/filepath"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/it-timo/goboot/pkg/basegovernance"
	"github.com/it-timo/goboot/pkg/config"
	"github.com/it-timo/goboot/pkg/goboottypes"
)

const (
	conductLink       = "./CODE_OF_CONDUCT.md"
	accessibilityLink = "./ACCESSIBILITY.md"
)

var _ = Describe("BaseGovernance", func() {
	var (
		targetDir     string
		sourceDir     string
		service       *basegovernance.BaseGovernance
		governanceCfg *config.BaseGovernanceConfig
	)

	BeforeEach(func() {
		var err error

		targetDir, err = os.MkdirTemp("", "basegovernance-target-*")
		Expect(err).NotTo(HaveOccurred())
		sourceDir, err = os.MkdirTemp("", "basegovernance-source-*")
		Expect(err).NotTo(HaveOccurred())

		writeGovernanceTemplates(sourceDir)

		governanceCfg = &config.BaseGovernanceConfig{
			SourcePath:    sourceDir,
			Maintainers:   []string{"@maintainer"},
			DefaultBranch: "main",
			ProjectName:   "IntroProject",
			ProjectURL:    "https://github.com/example/introproject",
			GitProvider:   goboottypes.GitProviderGitHub,
			Profile:       goboottypes.ProfileStandard,
		}
		service = basegovernance.NewBaseGovernance(targetDir)
	})

	AfterEach(func() {
		Expect(os.RemoveAll(targetDir)).To(Succeed())
		Expect(os.RemoveAll(sourceDir)).To(Succeed())
	})

	It("renders common and standard GitHub governance files", func() {
		Expect(service.SetConfig(governanceCfg)).To(Succeed())
		Expect(service.Run()).To(Succeed())

		projectDir := filepath.Join(targetDir, "IntroProject")
		Expect(filepath.Join(projectDir, "CODEOWNERS")).To(BeAnExistingFile())
		Expect(filepath.Join(projectDir, "CONTRIBUTING.md")).To(BeAnExistingFile())
		Expect(filepath.Join(projectDir, "SECURITY.md")).To(BeAnExistingFile())
		Expect(filepath.Join(projectDir, ".github", "PULL_REQUEST_TEMPLATE.md")).To(BeAnExistingFile())
		Expect(filepath.Join(projectDir, ".github", "ISSUE_TEMPLATE", "bug_report.yml")).To(BeAnExistingFile())
		Expect(filepath.Join(projectDir, ".github", "ISSUE_TEMPLATE", "feature_request.yml")).To(BeAnExistingFile())
		Expect(filepath.Join(projectDir, ".github", "ISSUE_TEMPLATE", "documentation.yml")).NotTo(BeAnExistingFile())

		content, err := os.ReadFile(filepath.Join(projectDir, "CONTRIBUTING.md"))
		Expect(err).NotTo(HaveOccurred())
		Expect(string(content)).To(ContainSubstring("IntroProject"))
	})

	It("renders the enterprise GitLab change workflow", func() {
		governanceCfg.GitProvider = goboottypes.GitProviderGitLab
		governanceCfg.ProjectURL = "https://gitlab.com/example/introproject"
		governanceCfg.Profile = goboottypes.ProfileEnterprise

		Expect(service.SetConfig(governanceCfg)).To(Succeed())
		Expect(service.Run()).To(Succeed())

		projectDir := filepath.Join(targetDir, "IntroProject")
		Expect(filepath.Join(projectDir, ".gitlab", "merge_request_templates", "Default.md")).To(BeAnExistingFile())
		Expect(filepath.Join(projectDir, ".gitlab", "issue_templates", "Bug.md")).To(BeAnExistingFile())
		Expect(filepath.Join(projectDir, ".gitlab", "issue_templates", "Feature.md")).To(BeAnExistingFile())
		Expect(filepath.Join(projectDir, ".gitlab", "issue_templates", "Change.md")).To(BeAnExistingFile())
	})

	It("directs GitLab vulnerability reports to confidential issues or a private contact", func() {
		governanceCfg.SourcePath = filepath.Join("..", "..", "templates", "governance_base")
		governanceCfg.GitProvider = goboottypes.GitProviderGitLab
		governanceCfg.ProjectURL = "https://gitlab.com/example/introproject"

		Expect(service.SetConfig(governanceCfg)).To(Succeed())
		Expect(service.Run()).To(Succeed())

		content, err := os.ReadFile(filepath.Join(targetDir, "IntroProject", "SECURITY.md"))
		Expect(err).NotTo(HaveOccurred())
		Expect(string(content)).To(ContainSubstring("confidential issue"))
		Expect(string(content)).To(ContainSubstring("contact a CODEOWNER privately"))
		Expect(string(content)).NotTo(ContainSubstring("/-/security/vulnerability_report"))
	})

	It("uses the reduced minimal issue baseline", func() {
		governanceCfg.Profile = goboottypes.ProfileMinimal
		Expect(service.SetConfig(governanceCfg)).To(Succeed())
		Expect(service.Run()).To(Succeed())

		issueDir := filepath.Join(targetDir, "IntroProject", ".github", "ISSUE_TEMPLATE")
		Expect(filepath.Join(issueDir, "bug_report.yml")).To(BeAnExistingFile())
		Expect(filepath.Join(issueDir, "feature_request.yml")).NotTo(BeAnExistingFile())
	})

	DescribeTable("generates and links a code of conduct only when a contact is configured",
		func(provider, contact string) {
			governanceCfg.SourcePath = filepath.Join("..", "..", "templates", "governance_base")
			governanceCfg.GitProvider = provider
			governanceCfg.ConductContact = contact

			Expect(service.SetConfig(governanceCfg)).To(Succeed())
			Expect(service.Run()).To(Succeed())

			projectDir := filepath.Join(targetDir, governanceCfg.ProjectName)
			conductPath := filepath.Join(projectDir, "CODE_OF_CONDUCT.md")
			contributing, err := os.ReadFile(filepath.Join(projectDir, "CONTRIBUTING.md"))
			Expect(err).NotTo(HaveOccurred())

			if contact == "" {
				Expect(conductPath).NotTo(BeAnExistingFile())
				Expect(string(contributing)).NotTo(ContainSubstring(conductLink))

				return
			}

			conduct, err := os.ReadFile(conductPath)
			Expect(err).NotTo(HaveOccurred())
			Expect(string(conduct)).To(ContainSubstring("Code of Conduct for " + governanceCfg.ProjectName))
			Expect(string(conduct)).To(ContainSubstring(contact))
			Expect(string(contributing)).To(ContainSubstring(conductLink))
		},
		Entry("GitHub with a reporting alias", goboottypes.GitProviderGitHub, "conduct@example.org"),
		Entry("GitLab with a reporting form", goboottypes.GitProviderGitLab, "https://example.org/conduct"),
		Entry("without a reporting channel", goboottypes.GitProviderGitHub, ""),
	)

	DescribeTable("links the project's accessibility statement only when configured",
		func(provider string, accessibility *config.AccessibilityConfig) {
			governanceCfg.SourcePath = filepath.Join("..", "..", "templates", "governance_base")
			governanceCfg.GitProvider = provider
			governanceCfg.Accessibility = accessibility

			Expect(service.SetConfig(governanceCfg)).To(Succeed())
			Expect(service.Run()).To(Succeed())

			projectDir := filepath.Join(targetDir, governanceCfg.ProjectName)
			statementPath := filepath.Join(projectDir, "ACCESSIBILITY.md")
			contributing, err := os.ReadFile(filepath.Join(projectDir, "CONTRIBUTING.md"))
			Expect(err).NotTo(HaveOccurred())

			if accessibility == nil {
				Expect(statementPath).NotTo(BeAnExistingFile())
				Expect(string(contributing)).NotTo(ContainSubstring(accessibilityLink))

				return
			}

			statement, err := os.ReadFile(statementPath)
			Expect(err).NotTo(HaveOccurred())
			Expect(string(statement)).To(ContainSubstring(accessibility.Contact))
			Expect(string(contributing)).To(ContainSubstring(accessibilityLink))

			for _, detail := range append(accessibility.SupportedEnvironments, accessibility.KnownLimitations...) {
				Expect(string(statement)).To(ContainSubstring(detail))
			}
		},
		Entry("GitHub with support details", goboottypes.GitProviderGitHub, &config.AccessibilityConfig{
			Contact:               "accessibility@example.org",
			SupportedEnvironments: []string{"Linux terminals using keyboard input"},
			KnownLimitations:      []string{"Screen reader combinations are still being evaluated."},
		}),
		Entry("GitLab with a contact only", goboottypes.GitProviderGitLab, &config.AccessibilityConfig{
			Contact: "https://example.org/accessibility",
		}),
		Entry("GitHub without an accessibility configuration", goboottypes.GitProviderGitHub, nil),
	)

	It("returns its stable identifier", func() {
		Expect(service.ID()).To(Equal(goboottypes.ServiceNameBaseGovernance))
	})

	It("rejects another service config type", func() {
		Expect(service.SetConfig(&config.BaseDockerConfig{})).NotTo(Succeed())
	})
})

func writeGovernanceTemplates(root string) {
	templates := map[string]string{
		"CODEOWNERS.tmpl":                      "* {{range .Maintainers}}{{.}} {{end}}\n",
		"CONTRIBUTING.md.tmpl":                 "# Contributing to {{.ProjectName}}\n",
		"SECURITY.md.tmpl":                     "# Security for {{.ProjectName}}\n",
		"github/PULL_REQUEST_TEMPLATE.md.tmpl": "# Pull request\n",
		"github/bug_report.yml.tmpl":           "name: Bug for {{.ProjectName}}\n",
		"github/feature_request.yml.tmpl":      "name: Feature\n",
		"github/documentation.yml.tmpl":        "name: Documentation\n",
		"github/config.yml.tmpl":               "blank_issues_enabled: false\n",
		"github/change_request.yml.tmpl":       "name: Change\n",
		"gitlab/Default.md.tmpl":               "# Merge request\n",
		"gitlab/Bug.md.tmpl":                   "# Bug\n",
		"gitlab/Feature.md.tmpl":               "# Feature\n",
		"gitlab/Documentation.md.tmpl":         "# Documentation\n",
		"gitlab/Change.md.tmpl":                "# Change\n",
	}

	for relativePath, content := range templates {
		fullPath := filepath.Join(root, filepath.FromSlash(relativePath))
		Expect(os.MkdirAll(filepath.Dir(fullPath), 0o755)).To(Succeed())
		Expect(os.WriteFile(fullPath, []byte(content), 0o644)).To(Succeed())
	}
}
