//go:build !windows

package sharedfile

import (
	"errors"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// TestReadRegularDoesNotWaitForAPipe: opening a named pipe normally blocks
// until another process opens it for writing.
func TestReadRegularDoesNotWaitForAPipe(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pipe")
	if err := syscall.Mkfifo(path, 0o600); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := ReadRegular(path, 10)
		done <- err
	}()
	select {
	case err := <-done:
		if !errors.Is(err, ErrNotRegular) {
			t.Fatalf("ReadRegular(pipe) error = %v, want ErrNotRegular", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("ReadRegular(pipe) still waits after 5 s")
	}
}
