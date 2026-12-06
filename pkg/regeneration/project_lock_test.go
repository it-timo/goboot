//nolint:testpackage // This test must exercise the package-private lock primitive.
package regeneration

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const (
	testGeneratorVersion = "test"
	testProfile          = "standard"
)

func TestApplyRejectsWorkingDirectoryInsideTarget(t *testing.T) {
	t.Parallel()

	if os.Getenv("GOBOOT_TEST_WORKING_DIRECTORY_HELPER") == "1" {
		verifyWorkingDirectoryHelper(t)

		return
	}

	stagedProject, targetProject, nestedWorkingDirectory := createWorkingDirectoryFixture(t)

	for _, testCase := range []struct {
		name         string
		directory    string
		relativeFile string
	}{
		{name: "project root", directory: targetProject, relativeFile: "keep.txt"},
		{name: "nested directory", directory: nestedWorkingDirectory, relativeFile: "../keep.txt"},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			assertWorkingDirectoryHelper(t, testCase.directory, testCase.relativeFile, stagedProject, targetProject)
		})
	}
}

func verifyWorkingDirectoryHelper(t *testing.T) {
	t.Helper()

	_, err := Apply(Request{
		StagedProject:    os.Getenv("GOBOOT_TEST_STAGED_PROJECT"),
		TargetProject:    os.Getenv("GOBOOT_TEST_TARGET_PROJECT"),
		GeneratorVersion: testGeneratorVersion,
		Profile:          testProfile,
		Policy:           PolicyReplace,
	})
	if err == nil || !strings.Contains(err.Error(), "run Goboot from outside") {
		t.Fatalf("Apply error = %v, want working-directory protection error", err)
	}

	if _, err := os.Getwd(); err != nil {
		t.Fatalf("get current directory after rejected Apply: %v", err)
	}

	if _, err := os.ReadFile(os.Getenv("GOBOOT_TEST_RELATIVE_FILE")); err != nil {
		t.Fatalf("read project file after rejected Apply: %v", err)
	}
}

func createWorkingDirectoryFixture(t *testing.T) (string, string, string) {
	t.Helper()

	projectRoot := t.TempDir()
	stagedProject := filepath.Join(projectRoot, "staged")
	targetProject := filepath.Join(projectRoot, "target", "Example")
	nestedWorkingDirectory := filepath.Join(targetProject, "nested")

	if err := os.MkdirAll(stagedProject, 0o755); err != nil {
		t.Fatalf("create staged project: %v", err)
	}

	if err := os.MkdirAll(nestedWorkingDirectory, 0o755); err != nil {
		t.Fatalf("create target project directories: %v", err)
	}

	if err := os.WriteFile(filepath.Join(stagedProject, "README.md"), []byte("generated\n"), 0o644); err != nil {
		t.Fatalf("write staged project file: %v", err)
	}

	if err := os.WriteFile(filepath.Join(targetProject, "keep.txt"), []byte("keep\n"), 0o644); err != nil {
		t.Fatalf("write target project file: %v", err)
	}

	return stagedProject, targetProject, nestedWorkingDirectory
}

func assertWorkingDirectoryHelper(
	t *testing.T,
	directory string,
	relativeFile string,
	stagedProject string,
	targetProject string,
) {
	t.Helper()

	command := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestApplyRejectsWorkingDirectoryInsideTarget$")
	command.Dir = directory

	command.Env = append(os.Environ(),
		"GOBOOT_TEST_WORKING_DIRECTORY_HELPER=1",
		"GOBOOT_TEST_TARGET_PROJECT="+targetProject,
		"GOBOOT_TEST_STAGED_PROJECT="+stagedProject,
		"GOBOOT_TEST_RELATIVE_FILE="+relativeFile,
	)

	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("helper process failed: %v\n%s", err, output)
	}
}

func TestProjectLockSerializesConcurrentCallers(t *testing.T) {
	t.Parallel()

	targetProject := filepath.Join(t.TempDir(), "project")

	firstUnlock, err := acquireProjectLock(targetProject)
	if err != nil {
		t.Fatalf("acquire first project lock: %v", err)
	}

	type lockResult struct {
		unlock func() error
		err    error
	}

	started := make(chan struct{})
	result := make(chan lockResult, 1)

	go func() {
		close(started)

		unlock, err := acquireProjectLock(targetProject)
		result <- lockResult{unlock: unlock, err: err}
	}()

	<-started

	select {
	case <-result:
		t.Fatal("second caller acquired the project lock before the first caller released it")
	case <-time.After(100 * time.Millisecond):
	}

	if err := firstUnlock(); err != nil {
		t.Fatalf("release first project lock: %v", err)
	}

	select {
	case second := <-result:
		if second.err != nil {
			t.Fatalf("acquire second project lock: %v", second.err)
		}

		if err := second.unlock(); err != nil {
			t.Fatalf("release second project lock: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("second caller did not acquire the project lock after release")
	}
}

//nolint:cyclop,funlen // Exercises the transaction lock handoff and snapshot in one scenario.
func TestCopyProjectTreeIfExistsWaitsForProjectLock(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	sourceProject := filepath.Join(root, "project")
	destinationProject := filepath.Join(root, "snapshot")
	backupProject := filepath.Join(root, "backup")

	if err := os.Mkdir(sourceProject, 0o755); err != nil {
		t.Fatalf("create source project: %v", err)
	}

	if err := os.WriteFile(filepath.Join(sourceProject, "user.go"), []byte("before\n"), 0o644); err != nil {
		t.Fatalf("write initial source file: %v", err)
	}

	unlock, err := acquireProjectLock(sourceProject)
	if err != nil {
		t.Fatalf("acquire project lock: %v", err)
	}

	lockHeld := true
	defer func() {
		if lockHeld {
			if err := unlock(); err != nil {
				t.Errorf("release project lock during cleanup: %v", err)
			}
		}
	}()

	type copyResult struct {
		copied bool
		err    error
	}

	result := make(chan copyResult, 1)

	go func() {
		copied, err := CopyProjectTreeIfExists(sourceProject, destinationProject)
		result <- copyResult{copied: copied, err: err}
	}()

	select {
	case <-result:
		t.Fatal("project snapshot completed before the project lock was released")
	case <-time.After(100 * time.Millisecond):
	}

	if err := os.Rename(sourceProject, backupProject); err != nil {
		t.Fatalf("move source project during transaction: %v", err)
	}

	if err := os.Mkdir(sourceProject, 0o755); err != nil {
		t.Fatalf("create replacement source project: %v", err)
	}

	if err := os.WriteFile(filepath.Join(sourceProject, "user.go"), []byte("after\n"), 0o644); err != nil {
		t.Fatalf("write replacement source file: %v", err)
	}

	if err := unlock(); err != nil {
		t.Fatalf("release project lock: %v", err)
	}

	lockHeld = false

	select {
	case copyOutcome := <-result:
		if copyOutcome.err != nil {
			t.Fatalf("copy source snapshot: %v", copyOutcome.err)
		}

		if !copyOutcome.copied {
			t.Fatal("CopyProjectTreeIfExists reported that the source was absent")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("project snapshot did not complete after releasing the lock")
	}

	content, err := os.ReadFile(filepath.Join(destinationProject, "user.go"))
	if err != nil {
		t.Fatalf("read copied source file: %v", err)
	}

	if string(content) != "after\n" {
		t.Fatalf("copied source file = %q, want latest contents", content)
	}
}

func TestApplyLocksBeforeScanningTarget(t *testing.T) {
	t.Parallel()

	request := createApplyLockFixture(t)
	targetProject := request.TargetProject

	unlock, err := acquireProjectLock(targetProject)
	if err != nil {
		t.Fatalf("acquire project lock: %v", err)
	}

	lockHeld := true
	defer func() {
		if lockHeld {
			if err := unlock(); err != nil {
				t.Errorf("release project lock during cleanup: %v", err)
			}
		}
	}()

	result := make(chan error, 1)

	go func() {
		_, err := Apply(request)
		result <- err
	}()

	select {
	case err := <-result:
		t.Fatalf("Apply scanned the target before acquiring its lock: %v", err)
	case <-time.After(100 * time.Millisecond):
	}

	if err := unlock(); err != nil {
		t.Fatalf("release project lock: %v", err)
	}

	lockHeld = false

	select {
	case err := <-result:
		if err == nil {
			t.Fatal("Apply succeeded despite the malformed target manifest")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Apply did not inspect the target after acquiring its lock")
	}
}

func createApplyLockFixture(t *testing.T) Request {
	t.Helper()

	projectRoot := t.TempDir()
	stagedProject := filepath.Join(projectRoot, "staged")
	targetProject := filepath.Join(projectRoot, "target")

	if err := os.MkdirAll(stagedProject, 0o755); err != nil {
		t.Fatalf("create staged project: %v", err)
	}

	if err := os.MkdirAll(targetProject, 0o755); err != nil {
		t.Fatalf("create target project: %v", err)
	}

	manifestPath := filepath.Join(targetProject, ManifestFileName)
	if err := os.WriteFile(manifestPath, []byte("schemaVersion: invalid\n"), 0o644); err != nil {
		t.Fatalf("write malformed manifest: %v", err)
	}

	return Request{
		StagedProject:    stagedProject,
		TargetProject:    targetProject,
		GeneratorVersion: "test",
		Profile:          "standard",
		Policy:           PolicyManaged,
	}
}
