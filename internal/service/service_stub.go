//go:build !windows

package service

import "errors"

func Install(configPath string) error {
	return errors.New("windows service management is supported only on Windows")
}

func Remove() error {
	return errors.New("windows service management is supported only on Windows")
}

func IsWindowsService() bool {
	return false
}

func DiscoverConfigPath() string {
	return ""
}

func RunAsService(serviceName string, start func() error, stop func()) {}