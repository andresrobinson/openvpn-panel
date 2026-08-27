//go:build !windows

package service

import "errors"

func Install(configPath string) error {
	return errors.New("windows service management is supported only on Windows")
}

func Remove() error {
	return errors.New("windows service management is supported only on Windows")
}