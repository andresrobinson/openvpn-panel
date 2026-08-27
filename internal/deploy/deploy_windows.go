//go:build windows

package deploy

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

type Config struct {
	ConfigDir  string // where to write server.ovpn, ca.crt, server.crt, server.key
	ServerHost string
	ServerPort int
	Protocol   string
	DnsServers string
	CaCertPEM  string
	ServerCert string
	ServerKey  string
}

func Deploy(cfg Config, log *LogBuffer) error {
	log.Add("=== OVPN Panel Deploy ===")

	openvpnDir, err := detectOpenVPN(log)
	if err != nil {
		return err
	}
	log.Add("OpenVPN found at: %s", openvpnDir)

	if cfg.ConfigDir == "" {
		cfg.ConfigDir = filepath.Join(openvpnDir, "config")
	}
	log.Add("Config directory: %s", cfg.ConfigDir)

	configPath := filepath.Join(cfg.ConfigDir, "server.ovpn")
	log.Add("Writing config: %s", configPath)

	os.MkdirAll(cfg.ConfigDir, 0755)

	caPath := filepath.Join(cfg.ConfigDir, "ca.crt")
	os.WriteFile(caPath, []byte(cfg.CaCertPEM), 0644)
	log.Add("CA written: %s", caPath)

	certPath := filepath.Join(cfg.ConfigDir, "server.crt")
	os.WriteFile(certPath, []byte(cfg.ServerCert), 0644)
	log.Add("Server cert written: %s", certPath)

	keyPath := filepath.Join(cfg.ConfigDir, "server.key")
	os.WriteFile(keyPath, []byte(cfg.ServerKey), 0600)
	log.Add("Server key written: %s", keyPath)

	config := buildConfig(cfg, configPath)
	os.WriteFile(configPath, []byte(config), 0644)
	log.Add("Config written to: %s", configPath)

	installResult := installService(log, configPath)
	if installResult != "" {
		log.Add("Service install: %s", installResult)
	}

	fwResult := openFirewall(log)
	if fwResult != "" {
		log.Add("Firewall: %s", fwResult)
	}

	startResult := startService(log)
	if startResult != "" {
		log.Add("Service start: %s", startResult)
	}

	log.Add("=== Deploy complete ===")
	return nil
}

func detectOpenVPN(log *LogBuffer) (string, error) {
	paths := []string{
		filepath.Join(os.Getenv("ProgramFiles"), "OpenVPN", "bin", "openvpn.exe"),
		filepath.Join(os.Getenv("ProgramFiles(x86)"), "OpenVPN", "bin", "openvpn.exe"),
		"C:\\Program Files\\OpenVPN\\bin\\openvpn.exe",
		"C:\\Program Files\\OpenVPN Connect\\ovpnconnector.exe",
	}

	for _, p := range paths {
		if _, err := os.Stat(p); err == nil {
			return filepath.Dir(filepath.Dir(p)), nil
		}
	}

	log.Add("OpenVPN not found, installing via winget...")
	cmd := exec.Command("winget", "install", "OpenVPN.OpenVPN", "--accept-source-agreements", "--accept-package-agreements")
	cmd.Stdout = nil
	cmd.Stderr = nil
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("winget install OpenVPN failed: %w", err)
	}

	for _, p := range paths {
		if _, err := os.Stat(p); err == nil {
			return filepath.Dir(filepath.Dir(p)), nil
		}
	}

	return "", fmt.Errorf("OpenVPN installed but binary not found")
}

func buildConfig(cfg Config, configPath string) string {
	rel := func(name string) string {
		return filepath.Base(name)
	}

	var b strings.Builder
	b.WriteString(fmt.Sprintf("port %d\n", cfg.ServerPort))
	b.WriteString(fmt.Sprintf("proto %s\n", cfg.Protocol))
	b.WriteString("dev tun\n")
	b.WriteString(fmt.Sprintf("ca %s\n", rel(cfg.ConfigDir+"/ca.crt")))
	b.WriteString(fmt.Sprintf("cert %s\n", rel(cfg.ConfigDir+"/server.crt")))
	b.WriteString(fmt.Sprintf("key %s\n", rel(cfg.ConfigDir+"/server.key")))
	b.WriteString("dh none\n")
	b.WriteString("server 10.8.0.0 255.255.255.0\n")
	b.WriteString("ifconfig-pool-persist ipp.txt\n")
	b.WriteString("push \"route 0.0.0.0 0.0.0.0\"\n")
	b.WriteString("push \"redirect-gateway def1\"\n")

	if cfg.DnsServers != "" {
		for _, dns := range strings.Split(cfg.DnsServers, ",") {
			dns = strings.TrimSpace(dns)
			if dns != "" {
				b.WriteString(fmt.Sprintf("push \"dhcp-option DNS %s\"\n", dns))
			}
		}
	}

	b.WriteString("keepalive 10 120\n")
	b.WriteString("cipher AES-256-GCM\n")
	b.WriteString("data-ciphers AES-256-GCM:AES-128-GCM\n")
	b.WriteString("persist-key\n")
	b.WriteString("persist-tun\n")
	b.WriteString("status openvpn-status.log\n")
	b.WriteString("status-version 3\n")
	b.WriteString("verb 3\n")
	b.WriteString("explicit-exit-notify 1\n")
	b.WriteString("management 127.0.0.1 7505\n")

	return b.String()
}

func installService(log *LogBuffer, configPath string) string {
	cmd := exec.Command("sc", "create", "OpenVPNService", fmt.Sprintf("binPath=\"%s\"", configPath), "start=auto")
	out, err := cmd.CombinedOutput()
	if err != nil {
		if strings.Contains(string(out), "already exists") ||
			strings.Contains(string(out), "SERVICE_EXISTS") {
			return "service already exists"
		}
		return fmt.Sprintf("sc create: %v - %s", err, string(out))
	}
	return "service created"
}

func openFirewall(log *LogBuffer) string {
	cmd := exec.Command("netsh", "advfirewall", "firewall", "add", "rule",
		"name=OVPN Panel", "dir=in", "action=allow", "protocol=udp",
		"localport=1194", "profile=any", "description=OpenVPN server port")
	out, err := cmd.CombinedOutput()
	if err != nil {
		if strings.Contains(string(out), "already exists") {
			return "rule already exists"
		}
		return fmt.Sprintf("netsh: %v - %s", err, string(out))
	}
	return "firewall rule added"
}

func startService(log *LogBuffer) string {
	cmd := exec.Command("sc", "start", "OpenVPNService")
	out, err := cmd.CombinedOutput()
	if err != nil {
		if strings.Contains(string(out), "already running") ||
			strings.Contains(string(out), "SERVICE_RUNNING") {
			return "already running"
		}
		return fmt.Sprintf("sc start: %v - %s", err, string(out))
	}
	return "service started"
}