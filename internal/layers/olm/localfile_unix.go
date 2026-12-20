//go:build unix

package olm

import (
	"os"
	"syscall"
)

// openLocalFile opens one configured manifest file without blocking:
// without O_NONBLOCK, a FIFO at the path would stall the open until a
// writer appears. On a regular file the flag is a no-op.
func openLocalFile(path string) (*os.File, error) {
	return os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK, 0)
}
