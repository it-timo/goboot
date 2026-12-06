package baseci_test

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/it-timo/goboot/pkg/gobootutils"
)

func baseCIRepoRoot(t GinkgoTInterface) string {
	t.Helper()

	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatalf("unable to resolve current file location")
	}

	return filepath.Clean(filepath.Join(filepath.Dir(file), "..", ".."))
}

var _ = Describe("CI template render-field contract", func() {
	It("uses only allowed render fields in ci_base templates", func() {
		allowedFields := map[string]struct{}{
			"ProjectName":      {},
			"CIDir":            {},
			"JobScripts":       {},
			"FileScripts":      {},
			"EnabledJobFiles":  {},
			"GoVersions":       {},
			"AutoBranches":     {},
			"ImagePolicy":      {},
			"GoModulePath":     {},
			"FileAllowFailure": {},
		}

		root := baseCIRepoRoot(GinkgoT())
		templateRoot := filepath.Join(root, "templates", "ci_base")
		fieldPattern := regexp.MustCompile(`\.[A-Z][A-Za-z0-9_]*`)

		var violations []string

		err := filepath.WalkDir(templateRoot, func(path string, dirEntry os.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}

			if dirEntry.IsDir() || filepath.Ext(path) != ".tmpl" {
				return nil
			}

			content, err := os.ReadFile(path)
			if err != nil {
				return fmt.Errorf("failed to read template %q: %w", path, err)
			}

			matches := fieldPattern.FindAllString(string(content), -1)
			for _, match := range matches {
				field := strings.TrimPrefix(match, ".")
				if _, ok := allowedFields[field]; ok {
					continue
				}

				relPath, relErr := filepath.Rel(templateRoot, path)
				if relErr != nil {
					relPath = path
				}

				violations = append(violations, relPath+": "+field)
			}

			return nil
		})

		Expect(err).NotTo(HaveOccurred())

		sort.Strings(violations)
		Expect(violations).To(BeEmpty(), "unexpected template render fields:\n%s", strings.Join(violations, "\n"))
	})

	It("clears the GoReleaser image entrypoint for GitLab Docker executors", func() {
		root := baseCIRepoRoot(GinkgoT())
		templatePath := filepath.Join(
			root,
			"templates",
			"ci_base",
			"gitlab",
			".gitlab",
			"ci",
			"release.yml.tmpl",
		)

		content, err := os.ReadFile(templatePath)
		Expect(err).NotTo(HaveOccurred())
		Expect(string(content)).To(ContainSubstring("entrypoint: [\"\"]"))
	})

	It("pins security actions and installs pinned Syft in the GitLab shell image", func() {
		root := baseCIRepoRoot(GinkgoT())
		githubTemplate, err := os.ReadFile(filepath.Join(
			root, "templates", "ci_base", "github", ".github", "workflows", "security.yml.tmpl",
		))
		Expect(err).NotTo(HaveOccurred())
		Expect(string(githubTemplate)).To(ContainSubstring(
			"github/codeql-action/init@54f647b7e1bb85c95cddabcd46b0c578ec92bc1a",
		))
		Expect(string(githubTemplate)).To(ContainSubstring(
			"anchore/sbom-action@e22c389904149dbc22b58101806040fa8d37a610",
		))

		gitlabTemplate, err := os.ReadFile(filepath.Join(
			root, "templates", "ci_base", "gitlab", ".gitlab", "ci", "security.yml.tmpl",
		))
		Expect(err).NotTo(HaveOccurred())

		for _, testCase := range []struct {
			imagePolicy string
			image       string
		}{
			{imagePolicy: "balanced", image: "golang:1.26.9"},
			{imagePolicy: "strict", image: "golang@$GO_1_26_9_DIGEST"},
		} {
			rendered, err := gobootutils.ExecuteTemplateText("gitlab-security", string(gitlabTemplate), map[string]any{
				"GoVersions":  []string{"1.26.9"},
				"ImagePolicy": testCase.imagePolicy,
				"FileScripts": map[string][]string{},
			})
			Expect(err).NotTo(HaveOccurred())

			sections := strings.SplitN(rendered, "\nsbom:\n", 2)
			Expect(sections).To(HaveLen(2))
			Expect(sections[1]).To(ContainSubstring("image: " + testCase.image))
			Expect(sections[1]).To(ContainSubstring(
				"https://raw.githubusercontent.com/anchore/syft/v1.46.0/install.sh",
			))
			Expect(sections[1]).To(ContainSubstring("DOWNLOAD_TAG_INSTALL_SCRIPT=false"))
			Expect(sections[1]).NotTo(ContainSubstring("anchore/syft:v1.46.0"))
		}
	})
})
