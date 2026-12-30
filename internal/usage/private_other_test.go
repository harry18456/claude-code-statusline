//go:build !windows

package usage

import (
	"os"
	"testing"
	"time"
)

func TestPrivateDir(t *testing.T) {
	dir := t.TempDir()
	for _, tt := range []struct {
		mode os.FileMode
		want bool
	}{
		{0o700, true}, {0o755, true}, {0o555, true},
		{0o720, false}, {0o702, false}, {0o775, false}, {0o777, false}, {os.ModeSticky | 0o777, false},
	} {
		if err := os.Chmod(dir, tt.mode); err != nil {
			t.Fatal(err)
		}
		info, err := os.Stat(dir)
		if err != nil {
			t.Fatal(err)
		}
		if got := privateDir(info); got != tt.want {
			t.Errorf("privateDir(%v) = %v, want %v", tt.mode, got, tt.want)
		}
	}
}

func TestPrivateDirOfAnotherUser(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root owns the directory that this test needs somebody else to own")
	}
	info, err := os.Stat("/")
	if err != nil {
		t.Fatal(err)
	}
	if privateDir(info) {
		t.Fatal("a directory that root owns counts as private")
	}
}

// TestLookupRejectsASharedCacheDir: whoever can write to the cache directory
// can plant numbers, and can remove the state file that limits the requests.
func TestLookupRejectsASharedCacheDir(t *testing.T) {
	const warning = "usage API: cache directory is not private"
	e := newEnv(t, reply(okBody))
	e.wantFable(e.lookup(0), 12) // creates the directory
	if err := os.Chmod(e.client.cacheDir, 0o777); err != nil {
		t.Fatal(err)
	}
	e.wantFable(e.lookup(time.Minute), -1)
	e.wantFable(e.lookup(6*time.Minute), -1) // a request would be due
	e.wantRequests(1)
	e.wantCredReads(1)
	e.wantWarnings(warning, warning)

	if err := os.Chmod(e.client.cacheDir, 0o700); err != nil {
		t.Fatal(err)
	}
	e.wantFable(e.lookup(6*time.Minute), 12)
	e.wantRequests(2)
}
