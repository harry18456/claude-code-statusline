//go:build windows

package usage

import "os"

// privateDir accepts every directory. File modes do not describe access on
// Windows, and the system already limits who can write to %LocalAppData%.
func privateDir(os.FileInfo) bool { return true }
