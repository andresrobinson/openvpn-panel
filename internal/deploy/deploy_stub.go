//go:build !windows

package deploy

import "errors"

type Config struct {
	ConfigDir  string
	ServerHost string
	ServerPort int
	Protocol   string
	DnsServers string
	CaCertPEM  string
	ServerCert string
	ServerKey  string
	OpenVPNExe string
}

func Deploy(cfg Config, log *LogBuffer) error {
	return errors.New("deploy is only supported on Windows")
}