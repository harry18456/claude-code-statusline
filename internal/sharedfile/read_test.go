package sharedfile

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func writeTemp(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "file.json")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestReadRegularSizeLimit(t *testing.T) {
	const limit = 100
	tests := []struct {
		name    string
		size    int
		wantErr error
	}{
		{name: "empty file", size: 0},
		{name: "exactly at the limit", size: limit},
		{name: "one byte over the limit", size: limit + 1, wantErr: ErrTooLarge},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			content := strings.Repeat("x", tt.size)
			got, err := ReadRegular(writeTemp(t, content), limit)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("ReadRegular() error = %v, want %v", err, tt.wantErr)
			}
			if tt.wantErr != nil {
				if got != nil {
					t.Fatalf("ReadRegular() returned %d bytes with an error", len(got))
				}
				return
			}
			if string(got) != content {
				t.Fatalf("ReadRegular() returned %d bytes, want %d", len(got), tt.size)
			}
		})
	}
}

func TestReadRegularMissingFile(t *testing.T) {
	_, err := ReadRegular(filepath.Join(t.TempDir(), "none.json"), 10)
	if !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("ReadRegular(missing) error = %v, want fs.ErrNotExist", err)
	}
}

func TestReadRegularRejectsDirectory(t *testing.T) {
	_, err := ReadRegular(t.TempDir(), 10)
	if !errors.Is(err, ErrNotRegular) {
		t.Fatalf("ReadRegular(directory) error = %v, want ErrNotRegular", err)
	}
}

// TestReadRegularClosesTheFile relies on Windows refusing to rename over an
// open file; elsewhere the rename always succeeds.
func TestReadRegularClosesTheFile(t *testing.T) {
	path := writeTemp(t, "old")
	if _, err := ReadRegular(path, 10); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadRegular(path, 1); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("error = %v, want ErrTooLarge", err)
	}
	replacement := path + ".new"
	if err := os.WriteFile(replacement, []byte("new"), 0o600); err != nil {
		t.Fatal(err)
	}
	// Windows sometimes refuses a rename for a moment although nothing here
	// has the file open, for example while a virus scanner looks at it.
	err := os.Rename(replacement, path)
	for try := 0; err != nil && try < 50; try++ {
		time.Sleep(20 * time.Millisecond)
		err = os.Rename(replacement, path)
	}
	if err != nil {
		t.Fatalf("rename over a file ReadRegular has returned from: %v", err)
	}
}
