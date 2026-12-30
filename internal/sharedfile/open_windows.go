//go:build windows

package sharedfile

import (
	"os"
	"syscall"
)

// Open opens path read-only. Unlike os.Open, it first asks for
// FILE_SHARE_DELETE, so the owner of the file can still delete or rewrite it
// while the statusline holds it open. Windows can still refuse to rename
// another file over it during that window, so callers must close it quickly.
//
// If CreateFile fails, Open retries with os.Open. That covers paths longer
// than MAX_PATH on systems without long-path support, which os.Open handles
// by adding the \\?\ prefix. A handle from this fallback does not grant
// FILE_SHARE_DELETE: until it is closed, the owner cannot delete the file.
func Open(path string) (*os.File, error) {
	if f, err := createFileShared(path); err == nil {
		return f, nil
	}
	return os.Open(path)
}

func createFileShared(path string) (*os.File, error) {
	p, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	h, err := syscall.CreateFile(
		p,
		syscall.GENERIC_READ,
		syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE|syscall.FILE_SHARE_DELETE,
		nil,
		syscall.OPEN_EXISTING,
		syscall.FILE_ATTRIBUTE_NORMAL,
		0,
	)
	if err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(h), path), nil
}
