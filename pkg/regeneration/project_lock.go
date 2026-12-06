package regeneration

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

type projectLockEntry struct {
	mutex sync.Mutex
	refs  int
}

const projectLockFileMode os.FileMode = 0o600

var projectLockEntries = struct {
	sync.Mutex
	entries map[string]*projectLockEntry
}{
	entries: make(map[string]*projectLockEntry),
}

func acquireProjectLock(targetProject string) (func() error, error) {
	absoluteTarget, err := filepath.Abs(filepath.Clean(targetProject))
	if err != nil {
		return nil, fmt.Errorf("failed to resolve project lock path: %w", err)
	}

	entry := retainProjectLockEntry(absoluteTarget)
	entry.mutex.Lock()

	lockPath := filepath.Join(
		filepath.Dir(absoluteTarget),
		"."+filepath.Base(absoluteTarget)+".goboot.lock",
	)
	// #nosec G304 -- the lock path is a sibling of the validated target.
	lockFile, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, projectLockFileMode)
	if err != nil {
		releaseProjectLockEntry(absoluteTarget, entry)

		return nil, fmt.Errorf("failed to open project lock: %w", err)
	}

	releaseFileLock, err := lockFileExclusive(lockFile)
	if err != nil {
		closeErr := lockFile.Close()

		releaseProjectLockEntry(absoluteTarget, entry)

		return nil, errors.Join(fmt.Errorf("failed to acquire project lock: %w", err), closeErr)
	}

	return func() error {
		unlockErr := releaseFileLock()
		closeErr := lockFile.Close()

		if unlockErr != nil {
			unlockErr = fmt.Errorf("failed to unlock project: %w", unlockErr)
		}

		if closeErr != nil {
			closeErr = fmt.Errorf("failed to close project lock: %w", closeErr)
		}

		releaseProjectLockEntry(absoluteTarget, entry)

		return errors.Join(unlockErr, closeErr)
	}, nil
}

func retainProjectLockEntry(target string) *projectLockEntry {
	projectLockEntries.Lock()
	defer projectLockEntries.Unlock()

	entry, found := projectLockEntries.entries[target]

	if !found {
		entry = &projectLockEntry{}
		projectLockEntries.entries[target] = entry
	}

	entry.refs++

	return entry
}

func releaseProjectLockEntry(target string, entry *projectLockEntry) {
	entry.mutex.Unlock()

	projectLockEntries.Lock()
	defer projectLockEntries.Unlock()

	entry.refs--
	if entry.refs == 0 {
		delete(projectLockEntries.entries, target)
	}
}
