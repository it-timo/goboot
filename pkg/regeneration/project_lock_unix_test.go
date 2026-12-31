//go:build unix

//nolint:testpackage // This test must exercise the package-private lock primitive.
package regeneration

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/unix"
)

func TestProjectLockRejectsSymlink(t *testing.T) {
	t.Parallel()

	t.Run("existing target", testProjectLockRejectsExistingSymlink)
	t.Run("dangling target", testProjectLockRejectsDanglingSymlink)
}

func testProjectLockRejectsExistingSymlink(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	targetProject := filepath.Join(root, "project")
	lockPath := filepath.Join(root, ".project.goboot.lock")
	victimPath := filepath.Join(root, "victim.txt")

	if err := os.WriteFile(victimPath, []byte("preserve\n"), 0o600); err != nil {
		t.Fatalf("write victim file: %v", err)
	}

	if err := os.Symlink(victimPath, lockPath); err != nil {
		t.Fatalf("create lock symlink: %v", err)
	}

	assertProjectLockELOOP(t, targetProject)

	content, readErr := os.ReadFile(victimPath)
	if readErr != nil {
		t.Fatalf("read victim file: %v", readErr)
	}

	if string(content) != "preserve\n" {
		t.Fatalf("victim file content = %q, want %q", content, "preserve\n")
	}
}

func testProjectLockRejectsDanglingSymlink(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	targetProject := filepath.Join(root, "project")
	lockPath := filepath.Join(root, ".project.goboot.lock")
	danglingTarget := filepath.Join(root, "must-not-exist.txt")

	if err := os.Symlink(danglingTarget, lockPath); err != nil {
		t.Fatalf("create dangling lock symlink: %v", err)
	}

	assertProjectLockELOOP(t, targetProject)

	if _, statErr := os.Lstat(danglingTarget); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("dangling target stat err = %v, want ErrNotExist", statErr)
	}
}

func assertProjectLockELOOP(t *testing.T, targetProject string) {
	t.Helper()

	unlock, err := acquireProjectLock(targetProject)
	if err == nil {
		_ = unlock()

		t.Fatal("expected acquireProjectLock to reject symlinked lock file")
	}

	if !errors.Is(err, unix.ELOOP) {
		t.Fatalf("acquireProjectLock error = %v, want ELOOP", err)
	}
}
