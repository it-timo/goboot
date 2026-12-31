//go:build !unix && !windows

package regeneration

import (
	"fmt"
	"os"
	"runtime"
)

const projectLockOpenFlags = os.O_CREATE | os.O_RDWR

func lockFileExclusive(_ *os.File) (func() error, error) {
	return nil, fmt.Errorf("project locking is unsupported on %s", runtime.GOOS)
}
