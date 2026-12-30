// Package sharedfile reads small files that another program owns and may
// rewrite at any moment. It holds each file open as briefly as possible and,
// on Windows, with a share mode that lets the owner delete or rewrite it.
package sharedfile

import (
	"errors"
	"io"
	"os"
)

var (
	// ErrTooLarge reports a file with more bytes than the caller allows.
	ErrTooLarge = errors.New("file is too large")
	// ErrNotRegular reports a directory, pipe, device or similar.
	ErrNotRegular = errors.New("not a regular file")
)

// ReadRegular returns the content of the regular file at path. It fails with
// ErrTooLarge when the file holds more than maxSize bytes and with
// ErrNotRegular when path is anything but a regular file. A missing file
// satisfies errors.Is(err, fs.ErrNotExist). The file is closed on return.
func ReadRegular(path string, maxSize int64) ([]byte, error) {
	f, err := Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return readHandle(f, maxSize)
}

func readHandle(f *os.File, maxSize int64) ([]byte, error) {
	// Check the open handle, not the path: the path can be swapped for a pipe
	// or device after any earlier check, and reading one can block.
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, ErrNotRegular
	}
	data, err := io.ReadAll(io.LimitReader(f, maxSize+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > maxSize {
		return nil, ErrTooLarge
	}
	return data, nil
}
