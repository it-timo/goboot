package gobootutils_test

import (
	"os"
	"path/filepath"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/it-timo/goboot/pkg/gobootutils"
)

var _ = Describe("Template helpers (rendering)", func() {
	const worldName = "World"

	var (
		tempDir string
		root    *os.Root
	)

	BeforeEach(func() {
		var err error

		tempDir, err = os.MkdirTemp("", "goboot-template-*")
		Expect(err).NotTo(HaveOccurred())

		root, err = os.OpenRoot(tempDir)
		Expect(err).NotTo(HaveOccurred())
	})

	AfterEach(func() {
		if root != nil {
			Expect(root.Close()).To(Succeed())
		}

		if tempDir != "" {
			Expect(os.RemoveAll(tempDir)).To(Succeed())
		}
	})

	Describe("ExecuteTemplateText", func() {
		Context("with valid template and data", func() {
			It("renders the template correctly", func() {
				template := "Hello {{.Name}}!"
				data := struct{ Name string }{Name: worldName}

				result, err := gobootutils.ExecuteTemplateText("test", template, data)
				Expect(err).NotTo(HaveOccurred())
				Expect(result).To(Equal("Hello World!"))
			})
		})

		Context("with complex template data", func() {
			It("handles nested fields", func() {
				template := "Project: {{.ProjectName}}, Version: {{.Version}}"
				data := struct {
					ProjectName string
					Version     string
				}{
					ProjectName: testProjectName,
					Version:     "1.0.0",
				}

				result, err := gobootutils.ExecuteTemplateText("complex", template, data)
				Expect(err).NotTo(HaveOccurred())
				Expect(result).To(Equal("Project: goboot, Version: 1.0.0"))
			})
		})

		Context("with invalid template syntax", func() {
			It("returns an error", func() {
				template := "Hello {{.Name" // Missing closing braces
				data := struct{ Name string }{Name: worldName}

				_, err := gobootutils.ExecuteTemplateText("invalid", template, data)
				Expect(err).To(HaveOccurred())
				Expect(err.Error()).To(ContainSubstring("failed template parse"))
			})
		})

		Context("with missing template data", func() {
			It("returns an error when accessing undefined fields", func() {
				template := "Hello {{.MissingField}}!"
				data := struct{ Name string }{Name: worldName}

				_, err := gobootutils.ExecuteTemplateText("missing", template, data)
				Expect(err).To(HaveOccurred())
				Expect(err.Error()).To(ContainSubstring("failed template execution"))
			})
		})

		Context("with indent helper", func() {
			It("indents all lines in the provided string", func() {
				template := "entry:\n{{ indent 2 .Command }}"
				data := struct{ Command string }{
					Command: "line1\nline2\n\nline4",
				}

				result, err := gobootutils.ExecuteTemplateText("indent", template, data)
				Expect(err).NotTo(HaveOccurred())
				Expect(result).To(Equal("entry:\n  line1\n  line2\n\n  line4"))
			})
		})
	})

	Describe("RenderTemplateToFile", func() {
		Context("when rendering a template file", func() {
			It("renders and overwrites the file correctly", func() {
				templateContent := "Name: {{.Name}}\nValue: {{.Value}}"
				file, err := root.Create("template.txt")
				Expect(err).NotTo(HaveOccurred())
				_, err = file.WriteString(templateContent)
				Expect(err).NotTo(HaveOccurred())
				Expect(file.Close()).To(Succeed())

				data := struct {
					Name  string
					Value int
				}{
					Name:  "TestItem",
					Value: 42,
				}

				err = gobootutils.RenderTemplateToFile("test-render", root, "template.txt", data)
				Expect(err).NotTo(HaveOccurred())

				content, err := os.ReadFile(filepath.Join(tempDir, "template.txt"))
				Expect(err).NotTo(HaveOccurred())
				Expect(string(content)).To(Equal("Name: TestItem\nValue: 42"))
			})
		})

		Context("when file does not exist", func() {
			It("returns an error", func() {
				data := struct{ Name string }{Name: "Test"}
				err := gobootutils.RenderTemplateToFile("missing", root, "nonexistent.txt", data)
				Expect(err).To(HaveOccurred())
				Expect(err.Error()).To(ContainSubstring("failed to open file"))
			})
		})

		Context("when file cannot be opened", func() {
			It("returns an error", func() {
				file, err := root.Create("locked.txt")
				Expect(err).NotTo(HaveOccurred())
				Expect(file.Close()).To(Succeed())

				Expect(os.Chmod(filepath.Join(tempDir, "locked.txt"), 0o000)).To(Succeed())
				defer func() {
					Expect(os.Chmod(filepath.Join(tempDir, "locked.txt"), 0o644)).To(Succeed())
				}()

				err = gobootutils.RenderTemplateToFile("locked", root, "locked.txt", struct{}{})
				Expect(err).To(HaveOccurred())
				Expect(err.Error()).To(ContainSubstring("failed to open file"))
			})
		})

		Context("when template content is invalid", func() {
			It("returns a rendering error and preserves the original file", func() {
				file, err := root.Create("broken.txt")
				Expect(err).NotTo(HaveOccurred())
				_, err = file.WriteString("{{")
				Expect(err).NotTo(HaveOccurred())
				Expect(file.Close()).To(Succeed())

				err = gobootutils.RenderTemplateToFile("broken", root, "broken.txt", struct{}{})
				Expect(err).To(HaveOccurred())
				Expect(err.Error()).To(ContainSubstring("failed template render"))

				content, err := os.ReadFile(filepath.Join(tempDir, "broken.txt"))
				Expect(err).NotTo(HaveOccurred())
				Expect(string(content)).To(Equal("{{"))
			})
		})

		It("preserves both files when the temporary render path already exists", func() {
			const templatePath = "collision.txt"

			templateContents := []byte("Hello {{.Name}}")
			userContents := []byte("user content")

			tempPath := ".collision.txt.goboot-tmp"

			Expect(gobootutils.WriteRootFile(root, templatePath, templateContents, 0o644)).To(Succeed())
			Expect(gobootutils.WriteRootFile(root, tempPath, userContents, 0o644)).To(Succeed())

			err := gobootutils.RenderTemplateToFile("collision", root, templatePath, struct{ Name string }{Name: worldName})
			Expect(err).To(MatchError(ContainSubstring("failed creation in root")))

			for path, expected := range map[string][]byte{templatePath: templateContents, tempPath: userContents} {
				actual, err := os.ReadFile(filepath.Join(tempDir, path))
				Expect(err).NotTo(HaveOccurred())
				Expect(actual).To(Equal(expected))
			}
		})

		Context("when rendering succeeds", func() {
			It("does not leave a temporary file behind", func() {
				file, err := root.Create("cleanup.txt")
				Expect(err).NotTo(HaveOccurred())
				_, err = file.WriteString("Hello {{.Name}}")
				Expect(err).NotTo(HaveOccurred())
				Expect(file.Close()).To(Succeed())

				err = gobootutils.RenderTemplateToFile(
					"cleanup",
					root,
					"cleanup.txt",
					struct{ Name string }{Name: testProjectName},
				)
				Expect(err).NotTo(HaveOccurred())

				_, err = os.Stat(filepath.Join(tempDir, ".cleanup.txt.goboot-tmp"))
				Expect(os.IsNotExist(err)).To(BeTrue())
			})

			It("preserves the original file mode", func() {
				file, err := root.Create("script.sh")
				Expect(err).NotTo(HaveOccurred())
				_, err = file.WriteString("#!/usr/bin/env bash\necho {{.Value}}\n")
				Expect(err).NotTo(HaveOccurred())
				Expect(file.Close()).To(Succeed())
				Expect(os.Chmod(filepath.Join(tempDir, "script.sh"), 0o755)).To(Succeed())

				err = gobootutils.RenderTemplateToFile("mode", root, "script.sh", struct{ Value string }{Value: "ok"})
				Expect(err).NotTo(HaveOccurred())

				info, err := os.Stat(filepath.Join(tempDir, "script.sh"))
				Expect(err).NotTo(HaveOccurred())
				Expect(info.Mode().Perm()).To(Equal(os.FileMode(0o755)))
			})
		})
	})

	Describe("WriteRootFile", func() {
		It("writes content and preserves the requested file mode", func() {
			err := gobootutils.WriteRootFile(root, "written.txt", []byte("content"), 0o640)
			Expect(err).NotTo(HaveOccurred())

			content, err := os.ReadFile(filepath.Join(tempDir, "written.txt"))
			Expect(err).NotTo(HaveOccurred())
			Expect(string(content)).To(Equal("content"))

			info, err := os.Stat(filepath.Join(tempDir, "written.txt"))
			Expect(err).NotTo(HaveOccurred())
			Expect(info.Mode().Perm()).To(Equal(os.FileMode(0o640)))
		})
	})

	Describe("oneLine", func() {
		It("converts newlines to spaces and trims surrounding whitespace", func() {
			input := "  first line\r\nsecond line\nthird line  "
			result, err := gobootutils.ExecuteTemplateText("oneline", "{{ oneLine .Val }}", map[string]string{
				"Val": input,
			})

			Expect(err).NotTo(HaveOccurred())
			Expect(result).To(Equal("first line second line third line"))
		})

		It("preserves intentional spacing between content segments", func() {
			input := "alpha\n\nbeta\tgamma"
			result, err := gobootutils.ExecuteTemplateText("oneline-spaces", "{{ oneLine .Val }}", map[string]string{
				"Val": input,
			})

			Expect(err).NotTo(HaveOccurred())
			Expect(result).To(Equal("alpha  beta\tgamma"))
		})
	})
})
