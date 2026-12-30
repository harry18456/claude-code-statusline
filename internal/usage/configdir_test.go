package usage

import (
	"path/filepath"
	"runtime"
	"testing"
)

func TestConfigDir(t *testing.T) {
	root := t.TempDir() // absolute on every platform
	cfg := filepath.Join(root, "cfg")
	sep := string(filepath.Separator)

	tests := []struct {
		name string
		path string
		want string // "" means rejected
	}{
		{name: "valid shape", path: filepath.Join(cfg, "projects", "p", "s.jsonl"), want: cfg},
		{name: "dot-dot is cleaned first", path: cfg + sep + "projects" + sep + "x" + sep + ".." + sep + "p" + sep + "s.jsonl", want: cfg},
		{name: "dot-dot leaves projects", path: cfg + sep + "projects" + sep + "p" + sep + ".." + sep + "s.jsonl"},
		{name: "empty", path: ""},
		{name: "relative", path: filepath.Join("cfg", "projects", "p", "s.jsonl")},
		{name: "too shallow", path: filepath.Join(cfg, "projects", "s.jsonl")},
		{name: "too deep", path: filepath.Join(cfg, "projects", "p", "sub", "s.jsonl")},
		{name: "wrong extension", path: filepath.Join(cfg, "projects", "p", "s.json")},
		{name: "no extension", path: filepath.Join(cfg, "projects", "p", "s")},
		{name: "projects in another case", path: filepath.Join(cfg, "Projects", "p", "s.jsonl")},
		{name: "nested projects uses the nearest", path: filepath.Join(cfg, "projects", "projects", "p", "s.jsonl"), want: filepath.Join(cfg, "projects")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := ConfigDir(tt.path)
			if got != tt.want || ok != (tt.want != "") {
				t.Fatalf("ConfigDir(%q) = %q, %v; want %q", tt.path, got, ok, tt.want)
			}
		})
	}
}

func TestConfigDirWindowsPaths(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows path syntax")
	}
	tests := []struct{ path, want string }{
		{`\\server\share\home\.claude\projects\p\s.jsonl`, `\\server\share\home\.claude`},
		{`C:/cfg/projects/p/s.jsonl`, `C:\cfg`},
		{`C:cfg\projects\p\s.jsonl`, ""},
		{`\cfg\projects\p\s.jsonl`, ""},
	}
	for _, tt := range tests {
		if got, ok := ConfigDir(tt.path); got != tt.want || ok != (tt.want != "") {
			t.Errorf("ConfigDir(%q) = %q, %v; want %q", tt.path, got, ok, tt.want)
		}
	}
}
