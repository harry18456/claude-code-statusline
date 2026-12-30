package usage

import "path/filepath"

// ConfigDir derives the Claude Code config directory from a transcript path
// of the form <config>/projects/<project>/<session>.jsonl. It only looks at
// the shape of the path: nothing has to exist and symlinks are not resolved.
func ConfigDir(transcriptPath string) (string, bool) {
	if transcriptPath == "" {
		return "", false
	}
	path := filepath.Clean(transcriptPath)
	if !filepath.IsAbs(path) || filepath.Ext(path) != ".jsonl" {
		return "", false
	}
	projects := filepath.Dir(filepath.Dir(path))
	if filepath.Base(projects) != "projects" {
		return "", false
	}
	return filepath.Dir(projects), true
}
