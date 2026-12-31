//go:build windows

package regeneration

import (
	"fmt"
	"os"

	"golang.org/x/sys/windows"
)

const projectLockOpenFlags = os.O_CREATE | os.O_RDWR

func lockFileExclusive(file *os.File) (func() error, error) {
	var overlapped windows.Overlapped
	err := windows.LockFileEx(
		windows.Handle(file.Fd()),
		windows.LOCKFILE_EXCLUSIVE_LOCK,
		0,
		1,
		0,
		&overlapped,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to lock project file: %w", err)
	}

	return func() error {
		err := windows.UnlockFileEx(windows.Handle(file.Fd()), 0, 1, 0, &overlapped)
		if err != nil {
			return fmt.Errorf("failed to unlock project file: %w", err)
		}

		return nil
	}, nil
}
