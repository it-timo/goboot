package regeneration_test

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"gopkg.in/yaml.v3"

	"github.com/it-timo/goboot/pkg/regeneration"
)

const windowsOS = "windows"

func writeFile(root, relativePath, content string, mode os.FileMode) {
	path := filepath.Join(root, filepath.FromSlash(relativePath))
	Expect(os.MkdirAll(filepath.Dir(path), 0o755)).To(Succeed())
	Expect(os.WriteFile(path, []byte(content), mode)).To(Succeed())
}

func readFile(root, relativePath string) string {
	content, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(relativePath)))
	Expect(err).NotTo(HaveOccurred())

	return string(content)
}

func readManifest(projectPath string) regeneration.Manifest {
	content, err := os.ReadFile(filepath.Join(projectPath, regeneration.ManifestFileName))
	Expect(err).NotTo(HaveOccurred())

	var manifest regeneration.Manifest
	Expect(yaml.Unmarshal(content, &manifest)).To(Succeed())

	return manifest
}

var _ = Describe("Regeneration transactions", func() {
	var (
		tempDir       string
		stagedProject string
		targetProject string
		request       regeneration.Request
	)

	BeforeEach(func() {
		tempDir = GinkgoT().TempDir()
		stagedProject = filepath.Join(tempDir, "staged", "Example")
		targetProject = filepath.Join(tempDir, "target", "Example")

		Expect(os.MkdirAll(stagedProject, 0o755)).To(Succeed())

		request = regeneration.Request{
			StagedProject:    stagedProject,
			TargetProject:    targetProject,
			GeneratorVersion: "v0.7.0",
			Profile:          "standard",
			Services:         []string{"base_test", "base_project"},
			Policy:           regeneration.PolicyManaged,
		}
	})

	It("creates a project and deterministic ownership manifest", func() {
		writeFile(stagedProject, "README.md", "generated\n", 0o644)
		writeFile(stagedProject, "scripts/check.sh", "#!/bin/sh\n", 0o755)

		stagedInfo, err := os.Stat(filepath.Join(stagedProject, "scripts", "check.sh"))
		Expect(err).NotTo(HaveOccurred())

		plan, err := regeneration.Apply(request)
		Expect(err).NotTo(HaveOccurred())
		Expect(plan.Count(regeneration.ActionCreate)).To(Equal(3))
		Expect(readFile(targetProject, "README.md")).To(Equal("generated\n"))

		manifest := readManifest(targetProject)
		Expect(manifest.SchemaVersion).To(Equal(regeneration.ManifestSchemaVersion))
		Expect(manifest.GeneratorVersion).To(Equal("v0.7.0"))
		Expect(manifest.Services).To(Equal([]string{"base_project", "base_test"}))
		Expect(manifest.Files).To(HaveLen(2))
		Expect(manifest.Files[0].Path).To(Equal("README.md"))
		Expect(manifest.Files[1].Path).To(Equal("scripts/check.sh"))
		Expect(manifest.Files[1].Mode).To(Equal(uint32(stagedInfo.Mode().Perm())))
	})

	It("normalizes a trailing separator before creating the transaction candidate", func() {
		writeFile(stagedProject, "README.md", "generated\n", 0o644)
		writeFile(targetProject, "notes.txt", "user-owned\n", 0o644)

		request.TargetProject += string(os.PathSeparator)

		plan, err := regeneration.Apply(request)
		Expect(err).NotTo(HaveOccurred())
		Expect(plan.Count(regeneration.ActionCreate)).To(Equal(2))
		Expect(readFile(targetProject, "README.md")).To(Equal("generated\n"))
		Expect(readFile(targetProject, "notes.txt")).To(Equal("user-owned\n"))

		candidateDirectories, err := filepath.Glob(filepath.Join(targetProject, ".goboot-candidate-*"))
		Expect(err).NotTo(HaveOccurred())
		Expect(candidateDirectories).To(BeEmpty())
	})

	It("preserves empty staged directories when creating and regenerating a project", func() {
		emptyDirectory := filepath.Join(stagedProject, "empty")
		Expect(os.MkdirAll(emptyDirectory, 0o755)).To(Succeed())

		_, err := regeneration.Apply(request)
		Expect(err).NotTo(HaveOccurred())

		info, err := os.Stat(filepath.Join(targetProject, "empty"))
		Expect(err).NotTo(HaveOccurred())
		Expect(info.IsDir()).To(BeTrue())

		newEmptyDirectory := filepath.Join(stagedProject, "new", "nested")
		Expect(os.MkdirAll(newEmptyDirectory, 0o755)).To(Succeed())

		_, err = regeneration.Apply(request)
		Expect(err).NotTo(HaveOccurred())

		info, err = os.Stat(filepath.Join(targetProject, "new", "nested"))
		Expect(err).NotTo(HaveOccurred())
		Expect(info.IsDir()).To(BeTrue())
	})

	It("copies existing read-only directories before restoring their modes", func() {
		if runtime.GOOS == windowsOS {
			Skip("Windows does not preserve POSIX permission bits")
		}

		writeFile(targetProject, "assets/keep.txt", "user asset\n", 0o644)
		assetsDirectory := filepath.Join(targetProject, "assets")
		Expect(os.Chmod(assetsDirectory, 0o555)).To(Succeed())
		DeferCleanup(func() {
			Expect(os.Chmod(assetsDirectory, 0o755)).To(Succeed())
		})
		writeFile(stagedProject, "README.md", "generated\n", 0o644)

		_, err := regeneration.Apply(request)
		Expect(err).NotTo(HaveOccurred())
		Expect(readFile(targetProject, "assets/keep.txt")).To(Equal("user asset\n"))

		info, err := os.Stat(assetsDirectory)
		Expect(err).NotTo(HaveOccurred())
		Expect(info.Mode().Perm()).To(Equal(os.FileMode(0o555)))
	})

	It("restores staged directory modes after populating the candidate", func() {
		if runtime.GOOS == windowsOS {
			Skip("Windows does not preserve POSIX permission bits")
		}

		readOnlyDirectory := filepath.Join(stagedProject, "assets")
		Expect(os.MkdirAll(readOnlyDirectory, 0o755)).To(Succeed())
		Expect(os.Chmod(readOnlyDirectory, 0o555)).To(Succeed())
		DeferCleanup(func() {
			Expect(os.Chmod(readOnlyDirectory, 0o755)).To(Succeed())

			targetDirectory := filepath.Join(targetProject, "assets")
			if _, err := os.Stat(targetDirectory); errors.Is(err, os.ErrNotExist) {
				return
			} else {
				Expect(err).NotTo(HaveOccurred())
			}

			Expect(os.Chmod(targetDirectory, 0o755)).To(Succeed())
		})

		_, err := regeneration.Apply(request)
		Expect(err).NotTo(HaveOccurred())

		info, err := os.Stat(filepath.Join(targetProject, "assets"))
		Expect(err).NotTo(HaveOccurred())
		Expect(info.Mode().Perm()).To(Equal(os.FileMode(0o555)))
	})

	It("produces a dry-run plan without creating the target", func() {
		writeFile(stagedProject, "README.md", "planned\n", 0o644)

		request.DryRun = true

		plan, err := regeneration.Apply(request)
		Expect(err).NotTo(HaveOccurred())
		Expect(plan.Count(regeneration.ActionCreate)).To(Equal(2))
		Expect(targetProject).NotTo(BeAnExistingFile())
	})

	It("does not claim an identical file without ownership evidence", func() {
		writeFile(stagedProject, "README.md", "same bytes\n", 0o644)
		writeFile(targetProject, "README.md", "same bytes\n", 0o644)

		plan, err := regeneration.Apply(request)
		Expect(regeneration.IsConflict(err)).To(BeTrue())
		Expect(plan.Count(regeneration.ActionConflict)).To(Equal(1))
		Expect(filepath.Join(targetProject, regeneration.ManifestFileName)).NotTo(BeAnExistingFile())
	})

	It("rejects project paths that overlap through a symlinked ancestor", func() {
		targetAlias := filepath.Join(tempDir, "target-alias")
		Expect(os.Symlink(filepath.Dir(stagedProject), targetAlias)).To(Succeed())

		request.TargetProject = filepath.Join(targetAlias, filepath.Base(stagedProject))
		request.DryRun = true

		_, err := regeneration.Apply(request)
		Expect(err).To(MatchError(ContainSubstring("staged and target project paths must not overlap")))
	})

	It("protects files addressed through filesystem case aliases", func() {
		writeFile(targetProject, "readme.md", "user file\n", 0o644)
		writeFile(stagedProject, "README.md", "generated file\n", 0o644)

		_, err := os.Stat(filepath.Join(targetProject, "README.md"))

		hasFilesystemAlias := err == nil
		if err != nil {
			Expect(errors.Is(err, os.ErrNotExist)).To(BeTrue())
		}

		plan, err := regeneration.Apply(request)
		if hasFilesystemAlias {
			Expect(regeneration.IsConflict(err)).To(BeTrue())
			Expect(plan.Count(regeneration.ActionConflict)).To(Equal(1))
			Expect(readFile(targetProject, "readme.md")).To(Equal("user file\n"))

			request.Policy = regeneration.PolicyPreserve

			plan, err = regeneration.Apply(request)
			Expect(err).NotTo(HaveOccurred())
			Expect(plan.Count(regeneration.ActionPreserve)).To(Equal(1))
			Expect(readFile(targetProject, "readme.md")).To(Equal("user file\n"))

			return
		}

		Expect(err).NotTo(HaveOccurred())
		Expect(plan.Count(regeneration.ActionCreate)).To(Equal(2))
		Expect(readFile(targetProject, "readme.md")).To(Equal("user file\n"))
		Expect(readFile(targetProject, "README.md")).To(Equal("generated file\n"))
	})

	It("rejects staged files that alias the reserved manifest name", func() {
		aliasPath := filepath.Join(stagedProject, ".GOBOOT-MANIFEST.YML")
		writeFile(stagedProject, filepath.Base(aliasPath), "user file\n", 0o644)

		aliasInfo, err := os.Stat(aliasPath)
		Expect(err).NotTo(HaveOccurred())

		manifestInfo, manifestErr := os.Stat(filepath.Join(stagedProject, regeneration.ManifestFileName))
		manifestAliasesFile := manifestErr == nil && os.SameFile(aliasInfo, manifestInfo)

		_, err = regeneration.Apply(request)
		if manifestAliasesFile {
			Expect(err).To(MatchError(ContainSubstring("case-insensitive alias of reserved regeneration manifest path")))
			Expect(targetProject).NotTo(BeAnExistingFile())
			Expect(readFile(stagedProject, filepath.Base(aliasPath))).To(Equal("user file\n"))

			return
		}

		Expect(errors.Is(manifestErr, os.ErrNotExist)).To(BeTrue())
		Expect(err).NotTo(HaveOccurred())
		Expect(readFile(targetProject, filepath.Base(aliasPath))).To(Equal("user file\n"))
	})

	It("updates an unchanged file owned by the previous manifest", func() {
		writeFile(stagedProject, "README.md", "first\n", 0o644)

		_, err := regeneration.Apply(request)
		Expect(err).NotTo(HaveOccurred())

		writeFile(stagedProject, "README.md", "second\n", 0o644)

		plan, err := regeneration.Apply(request)
		Expect(err).NotTo(HaveOccurred())
		Expect(plan.Count(regeneration.ActionUpdate)).To(Equal(2))
		Expect(readFile(targetProject, "README.md")).To(Equal("second\n"))
	})

	It("rewrites a read-only ownership manifest", func() {
		if runtime.GOOS == windowsOS {
			Skip("Windows does not preserve POSIX permission bits")
		}

		if os.Geteuid() == 0 {
			Skip("root can write through read-only file permissions")
		}

		writeFile(stagedProject, "README.md", "first\n", 0o644)

		_, err := regeneration.Apply(request)
		Expect(err).NotTo(HaveOccurred())

		manifestPath := filepath.Join(targetProject, regeneration.ManifestFileName)
		Expect(os.Chmod(manifestPath, 0o444)).To(Succeed())
		DeferCleanup(func() {
			Expect(os.Chmod(manifestPath, 0o644)).To(Succeed())
		})

		writeFile(stagedProject, "README.md", "second\n", 0o644)

		_, err = regeneration.Apply(request)
		Expect(err).NotTo(HaveOccurred())
		Expect(readFile(targetProject, "README.md")).To(Equal("second\n"))

		info, err := os.Stat(manifestPath)
		Expect(err).NotTo(HaveOccurred())
		Expect(info.Mode().Perm()).To(Equal(os.FileMode(0o644)))
	})

	It("recognizes Windows manifest paths after moving to another platform", func() {
		writeFile(stagedProject, "scripts/check.sh", "first\n", 0o644)

		_, err := regeneration.Apply(request)
		Expect(err).NotTo(HaveOccurred())

		manifest := readManifest(targetProject)
		manifest.Files[0].Path = strings.ReplaceAll(manifest.Files[0].Path, "/", `\`)
		manifestContent, err := yaml.Marshal(manifest)
		Expect(err).NotTo(HaveOccurred())
		Expect(os.WriteFile(
			filepath.Join(targetProject, regeneration.ManifestFileName),
			manifestContent,
			0o644,
		)).To(Succeed())

		writeFile(stagedProject, "scripts/check.sh", "second\n", 0o644)

		plan, err := regeneration.Apply(request)
		Expect(err).NotTo(HaveOccurred())
		Expect(plan.Count(regeneration.ActionUpdate)).To(Equal(2))
		Expect(readFile(targetProject, "scripts/check.sh")).To(Equal("second\n"))
	})

	It("preserves literal backslashes in Unix filenames during managed regeneration", func() {
		if runtime.GOOS == windowsOS {
			Skip("Windows treats backslash as a directory separator")
		}

		const literalName = `foo\bar.txt`

		writeFile(stagedProject, literalName, "first\n", 0o644)

		_, err := regeneration.Apply(request)
		Expect(err).NotTo(HaveOccurred())

		writeFile(stagedProject, literalName, "second\n", 0o644)

		plan, err := regeneration.Apply(request)
		Expect(err).NotTo(HaveOccurred())
		Expect(plan.Count(regeneration.ActionUpdate)).To(Equal(2))
		Expect(readFile(targetProject, literalName)).To(Equal("second\n"))
	})

	It("rejects a manifest containing trailing YAML documents", func() {
		writeFile(stagedProject, "README.md", "generated\n", 0o644)
		writeFile(
			targetProject,
			regeneration.ManifestFileName,
			"schemaVersion: 1\nfiles: []\n---\nschemaVersion: 1\n",
			0o644,
		)

		_, err := regeneration.Apply(request)
		Expect(err).To(MatchError(ContainSubstring("trailing YAML document")))
	})

	It("rejects user modifications under the managed policy", func() {
		writeFile(stagedProject, "README.md", "first\n", 0o644)

		_, err := regeneration.Apply(request)
		Expect(err).NotTo(HaveOccurred())

		writeFile(targetProject, "README.md", "user edit\n", 0o644)
		writeFile(stagedProject, "README.md", "second\n", 0o644)

		plan, err := regeneration.Apply(request)
		Expect(regeneration.IsConflict(err)).To(BeTrue())
		Expect(plan.Count(regeneration.ActionConflict)).To(Equal(1))
		Expect(readFile(targetProject, "README.md")).To(Equal("user edit\n"))
	})

	It("detects user changes to an owned file mode", func() {
		if runtime.GOOS == "windows" {
			Skip("Windows does not preserve POSIX permission bits")
		}

		writeFile(stagedProject, "scripts/check.sh", "#!/bin/sh\n", 0o755)

		_, err := regeneration.Apply(request)
		Expect(err).NotTo(HaveOccurred())

		Expect(os.Chmod(filepath.Join(targetProject, "scripts", "check.sh"), 0o644)).To(Succeed())

		_, err = regeneration.Apply(request)
		Expect(regeneration.IsConflict(err)).To(BeTrue())
	})

	It("overwrites modified files only under the replace policy", func() {
		if runtime.GOOS == windowsOS {
			Skip("Windows does not preserve POSIX permission bits")
		}

		writeFile(stagedProject, "README.md", "first\n", 0o644)

		_, err := regeneration.Apply(request)
		Expect(err).NotTo(HaveOccurred())

		writeFile(targetProject, "README.md", "user edit\n", 0o644)
		targetFile := filepath.Join(targetProject, "README.md")
		Expect(os.Chmod(targetFile, 0o444)).To(Succeed())
		DeferCleanup(func() {
			Expect(os.Chmod(targetFile, 0o644)).To(Succeed())
		})
		writeFile(stagedProject, "README.md", "replacement\n", 0o644)

		request.Policy = regeneration.PolicyReplace

		plan, err := regeneration.Apply(request)
		Expect(err).NotTo(HaveOccurred())
		Expect(plan.Count(regeneration.ActionUpdate)).To(Equal(2))
		Expect(readFile(targetProject, "README.md")).To(Equal("replacement\n"))

		info, err := os.Stat(targetFile)
		Expect(err).NotTo(HaveOccurred())
		Expect(info.Mode().Perm()).To(Equal(os.FileMode(0o644)))
	})

	It("preserves collisions and relinquishes their ownership", func() {
		writeFile(stagedProject, "README.md", "first\n", 0o644)

		_, err := regeneration.Apply(request)
		Expect(err).NotTo(HaveOccurred())

		writeFile(targetProject, "README.md", "user edit\n", 0o644)
		writeFile(stagedProject, "README.md", "second\n", 0o644)

		request.Policy = regeneration.PolicyPreserve

		plan, err := regeneration.Apply(request)
		Expect(err).NotTo(HaveOccurred())
		Expect(plan.Count(regeneration.ActionPreserve)).To(Equal(1))
		Expect(readFile(targetProject, "README.md")).To(Equal("user edit\n"))
		Expect(readManifest(targetProject).Files).To(BeEmpty())
	})

	It("deletes unchanged stale generated files", func() {
		writeFile(stagedProject, "keep.txt", "keep\n", 0o644)
		writeFile(stagedProject, "stale.txt", "stale\n", 0o644)

		_, err := regeneration.Apply(request)
		Expect(err).NotTo(HaveOccurred())
		Expect(os.Remove(filepath.Join(stagedProject, "stale.txt"))).To(Succeed())

		plan, err := regeneration.Apply(request)
		Expect(err).NotTo(HaveOccurred())
		Expect(plan.Count(regeneration.ActionDelete)).To(Equal(1))
		Expect(filepath.Join(targetProject, "stale.txt")).NotTo(BeAnExistingFile())
	})

	It("rejects deletion of a modified stale file", func() {
		writeFile(stagedProject, "stale.txt", "stale\n", 0o644)

		_, err := regeneration.Apply(request)
		Expect(err).NotTo(HaveOccurred())
		writeFile(targetProject, "stale.txt", "user edit\n", 0o644)
		Expect(os.Remove(filepath.Join(stagedProject, "stale.txt"))).To(Succeed())

		plan, err := regeneration.Apply(request)
		Expect(regeneration.IsConflict(err)).To(BeTrue())
		Expect(plan.Count(regeneration.ActionConflict)).To(Equal(1))
		Expect(readFile(targetProject, "stale.txt")).To(Equal("user edit\n"))
	})

	It("preserves unowned files across a successful transaction", func() {
		Expect(os.MkdirAll(targetProject, 0o755)).To(Succeed())
		writeFile(targetProject, "notes.txt", "user owned\n", 0o600)
		writeFile(stagedProject, "README.md", "generated\n", 0o644)

		originalInfo, err := os.Stat(filepath.Join(targetProject, "notes.txt"))
		Expect(err).NotTo(HaveOccurred())

		_, err = regeneration.Apply(request)
		Expect(err).NotTo(HaveOccurred())
		Expect(readFile(targetProject, "notes.txt")).To(Equal("user owned\n"))

		info, err := os.Stat(filepath.Join(targetProject, "notes.txt"))
		Expect(err).NotTo(HaveOccurred())
		Expect(info.Mode().Perm()).To(Equal(originalInfo.Mode().Perm()))
	})

	It("rejects a malformed ownership manifest without changing the project", func() {
		Expect(os.MkdirAll(targetProject, 0o755)).To(Succeed())
		writeFile(targetProject, regeneration.ManifestFileName, "schemaVersion: invalid\n", 0o644)
		writeFile(targetProject, "notes.txt", "untouched\n", 0o644)
		writeFile(stagedProject, "README.md", "generated\n", 0o644)

		_, err := regeneration.Apply(request)
		Expect(err).To(HaveOccurred())
		Expect(readFile(targetProject, "notes.txt")).To(Equal("untouched\n"))
		Expect(filepath.Join(targetProject, "README.md")).NotTo(BeAnExistingFile())
	})

	DescribeTable("rejects invalid ownership records before acting on them",
		func(entries []regeneration.ManifestFile, expectedError string) {
			manifest, err := yaml.Marshal(regeneration.Manifest{
				SchemaVersion: regeneration.ManifestSchemaVersion,
				Files:         entries,
			})
			Expect(err).NotTo(HaveOccurred())

			writeFile(targetProject, regeneration.ManifestFileName, string(manifest), 0o644)
			writeFile(targetProject, "notes.txt", "keep this edit", 0o644)
			writeFile(stagedProject, "new.txt", "generated", 0o644)

			_, err = regeneration.Apply(request)
			Expect(err).To(MatchError(ContainSubstring(expectedError)))
			Expect(readFile(targetProject, regeneration.ManifestFileName)).To(Equal(string(manifest)))
			Expect(readFile(targetProject, "notes.txt")).To(Equal("keep this edit"))
			Expect(filepath.Join(targetProject, "new.txt")).NotTo(BeAnExistingFile())
		},
		Entry("a parent-relative path", []regeneration.ManifestFile{{Path: "../outside.txt"}},
			"invalid path in regeneration manifest"),
		Entry("a Windows drive-relative path", []regeneration.ManifestFile{{Path: "C:outside.txt"}},
			"invalid path in regeneration manifest"),
		Entry("two spellings of the same portable path", []regeneration.ManifestFile{
			{Path: "docs/readme.md", SHA256: strings.Repeat("a", 64), Mode: 0o644},
			{Path: `docs\readme.md`, SHA256: strings.Repeat("a", 64), Mode: 0o644},
		}, "duplicate path in regeneration manifest"),
		Entry("an invalid digest", []regeneration.ManifestFile{{Path: "notes.txt", SHA256: "invalid"}},
			"invalid SHA-256"),
		Entry("a mode with unsupported bits", []regeneration.ManifestFile{
			{Path: "notes.txt", SHA256: strings.Repeat("a", 64), Mode: 0o4644},
		}, "invalid file mode"),
		Entry("a case-insensitive manifest alias", []regeneration.ManifestFile{
			{Path: ".GOBOOT-MANIFEST.YML", SHA256: strings.Repeat("a", 64), Mode: 0o644},
		}, "invalid path in regeneration manifest"),
	)

	It("preserves stale files under preserve policy and drops their ownership", func() {
		writeFile(stagedProject, "retired.txt", "generated", 0o644)

		_, err := regeneration.Apply(request)
		Expect(err).NotTo(HaveOccurred())
		Expect(os.Remove(filepath.Join(stagedProject, "retired.txt"))).To(Succeed())
		writeFile(targetProject, "retired.txt", "user edit", 0o644)

		request.Policy = regeneration.PolicyPreserve

		plan, err := regeneration.Apply(request)
		Expect(err).NotTo(HaveOccurred())
		Expect(plan.Count(regeneration.ActionPreserve)).To(Equal(1))
		Expect(readFile(targetProject, "retired.txt")).To(Equal("user edit"))
		Expect(readManifest(targetProject).Files).To(BeEmpty())
	})

	It("refuses to merge a snapshot into an existing destination", func() {
		writeFile(stagedProject, "new.txt", "source", 0o644)
		writeFile(targetProject, "keep.txt", "destination", 0o644)

		copied, err := regeneration.CopyProjectTreeIfExists(stagedProject, targetProject)
		Expect(err).To(MatchError(ContainSubstring("project copy destination already exists")))
		Expect(copied).To(BeFalse())
		Expect(readFile(targetProject, "keep.txt")).To(Equal("destination"))
		Expect(filepath.Join(targetProject, "new.txt")).NotTo(BeAnExistingFile())
	})

	It("reports a missing snapshot source without creating the destination", func() {
		copied, err := regeneration.CopyProjectTreeIfExists(targetProject, stagedProject)
		Expect(err).NotTo(HaveOccurred())
		Expect(copied).To(BeFalse())

		Expect(os.MkdirAll(filepath.Dir(targetProject), 0o755)).To(Succeed())

		destination := filepath.Join(tempDir, "snapshot")
		copied, err = regeneration.CopyProjectTreeIfExists(targetProject, destination)
		Expect(err).NotTo(HaveOccurred())
		Expect(copied).To(BeFalse())
		Expect(destination).NotTo(BeAnExistingFile())
	})

	It("rejects a project file as a snapshot source", func() {
		writeFile(stagedProject, "not-a-directory", "user file", 0o644)

		source := filepath.Join(stagedProject, "not-a-directory")
		copied, err := regeneration.CopyProjectTreeIfExists(source, targetProject)
		Expect(err).To(MatchError(ContainSubstring("project copy source is not a directory")))
		Expect(copied).To(BeFalse())
		Expect(targetProject).NotTo(BeAnExistingFile())
	})

	It("rejects symbolic links in staged or target trees", func() {
		if runtime.GOOS == "windows" {
			Skip("symbolic-link permissions differ on Windows")
		}

		writeFile(stagedProject, "source.txt", "source\n", 0o644)
		Expect(os.Symlink("source.txt", filepath.Join(stagedProject, "link.txt"))).To(Succeed())

		_, err := regeneration.Apply(request)
		Expect(err).To(MatchError(ContainSubstring("symbolic links are not supported")))
		Expect(targetProject).NotTo(BeAnExistingFile())
	})

	It("keeps the previous project when the staging directory disappears", func() {
		writeFile(targetProject, "notes.txt", "keep this edit", 0o644)
		Expect(os.Remove(stagedProject)).To(Succeed())

		_, err := regeneration.Apply(request)
		Expect(err).To(MatchError(ContainSubstring("failed to scan staged project")))
		Expect(readFile(targetProject, "notes.txt")).To(Equal("keep this edit"))
		Expect(filepath.Join(targetProject, regeneration.ManifestFileName)).NotTo(BeAnExistingFile())
	})

	It("rejects a regular file as the dry-run target without replacing it", func() {
		writeFile(filepath.Dir(targetProject), filepath.Base(targetProject), "user file", 0o644)
		writeFile(stagedProject, "README.md", "generated", 0o644)

		request.DryRun = true

		_, err := regeneration.Apply(request)
		Expect(err).To(MatchError(ContainSubstring("target project must be a real directory")))
		Expect(readFile(filepath.Dir(targetProject), filepath.Base(targetProject))).To(Equal("user file"))
	})

	It("refuses a directory in place of the ownership manifest", func() {
		manifestDirectory := filepath.Join(targetProject, regeneration.ManifestFileName)
		writeFile(manifestDirectory, "notes.txt", "user file", 0o644)
		writeFile(stagedProject, "README.md", "generated", 0o644)

		_, err := regeneration.Apply(request)
		Expect(err).To(MatchError(ContainSubstring("reserved regeneration manifest path must be a regular file")))
		Expect(readFile(manifestDirectory, "notes.txt")).To(Equal("user file"))
		Expect(filepath.Join(targetProject, "README.md")).NotTo(BeAnExistingFile())
	})

	It("leaves the target untouched for path type conflicts", func() {
		Expect(os.MkdirAll(filepath.Join(targetProject, "collision"), 0o755)).To(Succeed())
		writeFile(targetProject, "notes.txt", "untouched\n", 0o644)
		writeFile(stagedProject, "collision", "generated file\n", 0o644)

		_, err := regeneration.Apply(request)
		Expect(regeneration.IsConflict(err)).To(BeTrue())
		Expect(readFile(targetProject, "notes.txt")).To(Equal("untouched\n"))
		Expect(filepath.Join(targetProject, regeneration.ManifestFileName)).NotTo(BeAnExistingFile())
	})

	It("recognizes typed conflict errors through wrapping", func() {
		wrapped := errors.New("ordinary error")
		Expect(regeneration.IsConflict(wrapped)).To(BeFalse())
	})
})
