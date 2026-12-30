//go:build windows

package sharedfile

import (
	"os"
	"syscall"
	"testing"
)

// TestOpenFallsBackToOSOpen proves the os.Open fallback runs when CreateFile
// fails. CreateFile without FILE_FLAG_BACKUP_SEMANTICS cannot open a
// directory while os.Open can, so a directory exercises the fallback on
// every machine, whatever its long-path setting.
func TestOpenFallsBackToOSOpen(t *testing.T) {
	dir := t.TempDir()
	if f, err := createFileShared(dir); err == nil {
		f.Close()
		t.Fatal("createFileShared(directory) succeeded; the test no longer exercises the fallback")
	}
	f, err := Open(dir)
	if err != nil {
		t.Fatalf("Open(directory) error = %v; want the os.Open fallback to succeed", err)
	}
	f.Close()
}

// TestReadRegularSharesDelete proves that ReadRegular uses Open. A program
// that is about to delete or rename its file holds it with DELETE access, and
// then an open without FILE_SHARE_DELETE fails.
func TestReadRegularSharesDelete(t *testing.T) {
	path := writeTemp(t, "x")
	p, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		t.Fatal(err)
	}
	const deleteAccess = 0x00010000
	owner, err := syscall.CreateFile(p, deleteAccess,
		syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE|syscall.FILE_SHARE_DELETE,
		nil, syscall.OPEN_EXISTING, syscall.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer syscall.CloseHandle(owner)
	if f, err := os.Open(path); err == nil {
		f.Close()
		t.Skip("os.Open grants FILE_SHARE_DELETE itself in this Go version")
	}
	if _, err := ReadRegular(path, 10); err != nil {
		t.Fatalf("ReadRegular() error = %v while the owner holds DELETE access", err)
	}
}
