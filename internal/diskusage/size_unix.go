//go:build unix

package diskusage

import (
	"io/fs"
	"syscall"
)

// allocatedSize returns the bytes actually allocated on disk for a file.
func allocatedSize(info fs.FileInfo) int64 {
	if st, ok := info.Sys().(*syscall.Stat_t); ok {
		return int64(st.Blocks) * 512
	}
	return info.Size()
}
