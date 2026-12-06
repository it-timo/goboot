//go:build unix

package regeneration

import (
	"fmt"
	"os"

	"golang.org/x/sys/unix"
)

func lockFileExclusive(file *os.File) (func() error, error) {
	err := unix.Flock(int(file.Fd()), unix.LOCK_EX)
	if err != nil {
		return nil, fmt.Errorf("failed to lock project file: %w", err)
	}

	return func() error {
		err := unix.Flock(int(file.Fd()), unix.LOCK_UN)
		if err != nil {
			return fmt.Errorf("failed to unlock project file: %w", err)
		}

		return nil
	}, nil
}
