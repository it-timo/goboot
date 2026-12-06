//go:build !unix && !windows

package regeneration

import (
	"fmt"
	"os"
	"runtime"
)

func lockFileExclusive(_ *os.File) (func() error, error) {
	return nil, fmt.Errorf("project locking is unsupported on %s", runtime.GOOS)
}
