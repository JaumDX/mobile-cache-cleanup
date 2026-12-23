//go:build !unix

package diskusage

import "io/fs"

// allocatedSize falls back to the apparent size where block counts are unavailable.
func allocatedSize(info fs.FileInfo) int64 {
	return info.Size()
}
