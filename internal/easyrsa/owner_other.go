//go:build !linux

package easyrsa

import "os"

func copyOwner(os.FileInfo, string) {}
