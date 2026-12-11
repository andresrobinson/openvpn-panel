//go:build !linux

package installer

func goos() string { return "other" }
