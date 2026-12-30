//go:build !windows

package usage

import (
	"os"
	"syscall"
)

// privateDir reports whether the directory belongs to this user and nobody
// else may write to it.
func privateDir(dir os.FileInfo) bool {
	st, ok := dir.Sys().(*syscall.Stat_t)
	return ok && int(st.Uid) == os.Geteuid() && dir.Mode().Perm()&0o022 == 0
}
