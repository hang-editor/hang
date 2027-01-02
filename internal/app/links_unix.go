//go:build !windows && !js

package app

import (
	"io/fs"
	"syscall"
)

// linkCount is how many names the file has: more than one for a hard
// link.
func linkCount(info fs.FileInfo) int {
	if st, ok := info.Sys().(*syscall.Stat_t); ok {
		return int(st.Nlink)
	}
	return 1
}
