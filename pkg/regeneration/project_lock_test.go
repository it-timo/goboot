//nolint:testpackage // This test must exercise the package-private lock primitive.
package regeneration

import (
	"path/filepath"
	"testing"
	"time"
)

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
