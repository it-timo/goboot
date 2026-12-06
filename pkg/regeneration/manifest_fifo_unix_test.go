//go:build unix

//nolint:testpackage // This test must exercise the package-private manifest reader.
package regeneration

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

func TestApplyRejectsFIFOManifest(t *testing.T) {
	t.Parallel()

	if os.Getenv("GOBOOT_TEST_FIFO_MANIFEST_HELPER") == "1" {
		verifyFIFOManifestHelper(t)

		return
	}

	projectRoot := t.TempDir()
	stagedProject := filepath.Join(projectRoot, "staged")
	targetProject := filepath.Join(projectRoot, "target")

	if err := os.MkdirAll(stagedProject, 0o755); err != nil {
		t.Fatalf("create staged project: %v", err)
	}

	if err := os.MkdirAll(targetProject, 0o755); err != nil {
		t.Fatalf("create target project: %v", err)
	}

	if err := os.WriteFile(filepath.Join(stagedProject, "README.md"), []byte("generated\n"), 0o644); err != nil {
		t.Fatalf("write staged project file: %v", err)
	}

	manifestPath := filepath.Join(targetProject, ManifestFileName)
	if err := unix.Mkfifo(manifestPath, 0o600); err != nil {
		t.Fatalf("create FIFO manifest: %v", err)
	}

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()

	command := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestApplyRejectsFIFOManifest$")

	command.Env = append(os.Environ(),
		"GOBOOT_TEST_FIFO_MANIFEST_HELPER=1",
		"GOBOOT_TEST_TARGET_PROJECT="+targetProject,
		"GOBOOT_TEST_STAGED_PROJECT="+stagedProject,
	)

	output, err := command.CombinedOutput()
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		t.Fatalf("manifest FIFO caused regeneration to hang:\n%s", output)
	}

	if err != nil {
		t.Fatalf("helper process failed: %v\n%s", err, output)
	}
}

func verifyFIFOManifestHelper(t *testing.T) {
	t.Helper()

	targetProject := os.Getenv("GOBOOT_TEST_TARGET_PROJECT")
	stagedProject := os.Getenv("GOBOOT_TEST_STAGED_PROJECT")

	_, err := readManifest(targetProject)
	if err == nil || !strings.Contains(err.Error(), "must be a regular file") {
		t.Fatalf("readManifest error = %v, want non-regular file error", err)
	}

	_, err = Apply(Request{
		StagedProject:    stagedProject,
		TargetProject:    targetProject,
		GeneratorVersion: testGeneratorVersion,
		Profile:          testProfile,
		Policy:           PolicyManaged,
		DryRun:           true,
	})
	if err == nil || !strings.Contains(err.Error(), "must be a regular file") {
		t.Fatalf("Apply error = %v, want non-regular file error", err)
	}
}
