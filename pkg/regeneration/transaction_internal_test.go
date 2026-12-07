package regeneration

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/onsi/gomega"
)

func TestSwapProjectRestoresPreviousProjectWhenCommitFails(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	target := filepath.Join(root, "project")

	if err := os.Mkdir(target, 0o755); err != nil {
		t.Fatal(err)
	}

	userFile := filepath.Join(target, "notes.txt")
	if err := os.WriteFile(userFile, []byte("user content"), 0o644); err != nil {
		t.Fatal(err)
	}

	err := swapProject(filepath.Join(root, "missing-candidate"), target)
	if err == nil || !strings.Contains(err.Error(), "previous project restored") {
		t.Fatalf("expected a commit failure followed by rollback, got %v", err)
	}

	contents, err := os.ReadFile(userFile)
	if err != nil || string(contents) != "user content" {
		t.Fatalf("rollback did not restore the original user file: content %q, error %v", contents, err)
	}

	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}

	if len(entries) != 1 || entries[0].Name() != filepath.Base(target) {
		t.Fatalf("rollback left unexpected files beside the target: %v", entries)
	}
}

func TestPrepareBackupCleanupRestoresDirectoryAccess(t *testing.T) {
	t.Parallel()

	if runtime.GOOS == "windows" {
		t.Skip("Windows does not support POSIX directory modes")
	}

	check := gomega.NewWithT(t)
	backup := t.TempDir()
	nested := filepath.Join(backup, "parent", "child")
	check.Expect(os.MkdirAll(nested, 0o755)).To(gomega.Succeed())

	note := filepath.Join(nested, "notes.txt")
	check.Expect(os.WriteFile(note, []byte("backup contents"), 0o400)).To(gomega.Succeed())

	for _, dir := range []string{nested, filepath.Dir(nested), backup} {
		check.Expect(os.Chmod(dir, 0o500)).To(gomega.Succeed())
		t.Cleanup(func() {
			check.Expect(os.Chmod(dir, 0o700)).To(gomega.Succeed())
		})
	}

	check.Expect(makeTransactionTreeRemovable(backup)).To(gomega.Succeed())

	for _, dir := range []string{backup, filepath.Dir(nested), nested} {
		info, err := os.Stat(dir)
		check.Expect(err).NotTo(gomega.HaveOccurred())
		check.Expect(info.Mode().Perm()).To(gomega.Equal(os.FileMode(0o700)), dir)
	}

	info, err := os.Stat(note)
	check.Expect(err).NotTo(gomega.HaveOccurred())
	check.Expect(info.Mode().Perm()).To(gomega.Equal(os.FileMode(0o400)))
}
