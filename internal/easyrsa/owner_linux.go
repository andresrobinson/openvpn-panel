//go:build linux

package easyrsa

import (
	"os"
	"syscall"
)

// copyOwner gives path the same owner and group as ref (best effort; needs root).
func copyOwner(ref os.FileInfo, path string) {
	if st, ok := ref.Sys().(*syscall.Stat_t); ok {
		os.Chown(path, int(st.Uid), int(st.Gid))
	}
}
