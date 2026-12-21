//go:build !unix

package olm

import "os"

// openLocalFile falls back to a plain open where O_NONBLOCK has no
// portable representation; kind-ocp's supported platforms (Linux,
// macOS) are unix and open non-blocking.
func openLocalFile(path string) (*os.File, error) {
	return os.Open(path)
}
