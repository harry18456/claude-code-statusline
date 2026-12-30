package sharedfile

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestOpenLongPath guards the Windows fallback for paths longer than
// MAX_PATH when long-path support is disabled system-wide.
func TestOpenLongPath(t *testing.T) {
	dir := t.TempDir()
	for i := 0; i < 6; i++ {
		dir = filepath.Join(dir, strings.Repeat(string(rune('a'+i)), 50))
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "1.json")
	if len(path) <= 260 {
		t.Fatalf("test path is only %d characters; want more than 260", len(path))
	}
	if err := os.WriteFile(path, []byte(`{"v":1}`), 0o600); err != nil {
		t.Fatal(err)
	}

	f, err := Open(path)
	if err != nil {
		t.Fatalf("Open(long path) error = %v", err)
	}
	f.Close()
}

// TestOpenAllowsRewriteAndDeleteWhileOpen guards the Windows share mode:
// Claude Code must still be able to rewrite or delete its own file while the
// statusline holds it open. A plain os.Open handle on Windows makes the
// delete fail with a sharing violation.
func TestOpenAllowsRewriteAndDeleteWhileOpen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "1.json")
	if err := os.WriteFile(path, []byte(`{"v":1}`), 0o600); err != nil {
		t.Fatal(err)
	}

	f, err := Open(path)
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	defer f.Close()

	if err := os.WriteFile(path, []byte(`{"v":2}`), 0o600); err != nil {
		t.Fatalf("rewrite of an open file failed: %v", err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatalf("delete of an open file failed: %v", err)
	}
}
