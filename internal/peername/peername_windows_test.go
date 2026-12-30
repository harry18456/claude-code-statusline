//go:build windows

package peername

import (
	"os"
	"strconv"
	"syscall"
	"testing"
	"time"
	"unsafe"
)

// TestReadEntrySkipsNamedPipe proves readEntry checks the open handle before
// reading. A registry entry swapped for a named pipe between ReadDir and
// open would otherwise block the statusline until the pipe server writes.
func TestReadEntrySkipsNamedPipe(t *testing.T) {
	const (
		pipeAccessOutbound = 0x00000002
		pipeTypeByteWait   = 0x00000000
	)
	name := `\\.\pipe\peername-test-` + strconv.Itoa(os.Getpid())
	namePtr, err := syscall.UTF16PtrFromString(name)
	if err != nil {
		t.Fatal(err)
	}
	createNamedPipe := syscall.NewLazyDLL("kernel32.dll").NewProc("CreateNamedPipeW")
	h, _, callErr := createNamedPipe.Call(
		uintptr(unsafe.Pointer(namePtr)),
		pipeAccessOutbound,
		pipeTypeByteWait,
		1,    // max instances
		4096, // out buffer
		4096, // in buffer
		0,    // default timeout
		0,    // security attributes
	)
	if syscall.Handle(h) == syscall.InvalidHandle {
		t.Skipf("CreateNamedPipeW failed: %v", callErr)
	}
	defer syscall.CloseHandle(syscall.Handle(h))

	done := make(chan bool, 1)
	go func() {
		_, ok := readEntry(name)
		done <- ok
	}()

	select {
	case ok := <-done:
		if ok {
			t.Fatal("readEntry() on a named pipe reported success")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("readEntry() blocked on a named pipe")
	}
}
