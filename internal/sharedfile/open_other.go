//go:build !windows

package sharedfile

import (
	"os"
	"syscall"
)

// Open opens path read-only. On non-Windows systems an open file never
// blocks another process from renaming over or deleting it. O_NONBLOCK has
// no effect on regular files; it keeps the open from waiting for a writer
// when path is a named pipe.
func Open(path string) (*os.File, error) {
	return os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK, 0)
}
