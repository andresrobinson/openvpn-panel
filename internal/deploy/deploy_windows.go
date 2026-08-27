//go:build windows

package deploy

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const (
	ServiceName = "OVPNPanelServer"
	ConfigSub   = "OVPN Panel\\server"
)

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
	log.Add("=== OVPN Panel Deploy ===")

	openvpnExe, err := detectOpenVPN(log)
	if err != nil {
		return err
	}
	cfg.OpenVPNExe = openvpnExe
	log.Add("OpenVPN binary: %s", openvpnExe)

	programData := os.Getenv("ProgramData")
	if programData == "" {
		programData = "C:\\ProgramData"
	}
	if cfg.ConfigDir == "" {
		cfg.ConfigDir = filepath.Join(programData, ConfigSub)
	}
	log.Add("Config directory: %s", cfg.ConfigDir)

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

	configPath := filepath.Join(cfg.ConfigDir, "server.ovpn")
	config := buildConfig(cfg)
	os.WriteFile(configPath, []byte(config), 0644)
	log.Add("Config written: %s", configPath)

	installResult := installService(log, cfg.OpenVPNExe, configPath)
	if installResult != "" {
		log.Add("Service install: %s", installResult)
	}

	fwResult := openFirewall(log, cfg.ServerPort, cfg.Protocol)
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
			return p, nil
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
			return p, nil
		}
	}

	return "", fmt.Errorf("OpenVPN installed but binary not found")
}

func buildConfig(cfg Config) string {
	var b strings.Builder
	b.WriteString(fmt.Sprintf("port %d\n", cfg.ServerPort))
	b.WriteString(fmt.Sprintf("proto %s\n", cfg.Protocol))
	b.WriteString("dev tun\n")
	b.WriteString(fmt.Sprintf("ca \"%s\\ca.crt\"\n", cfg.ConfigDir))
	b.WriteString(fmt.Sprintf("cert \"%s\\server.crt\"\n", cfg.ConfigDir))
	b.WriteString(fmt.Sprintf("key \"%s\\server.key\"\n", cfg.ConfigDir))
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
	b.WriteString(fmt.Sprintf("status \"%s\\openvpn-status.log\"\n", cfg.ConfigDir))
	b.WriteString("status-version 3\n")
	b.WriteString("verb 3\n")
	b.WriteString("explicit-exit-notify 1\n")
	b.WriteString("management 127.0.0.1 7505\n")

	return b.String()
}

func installService(log *LogBuffer, openvpnExe, configPath string) string {
	stopService := exec.Command("sc", "stop", ServiceName)
	stopService.Run()

	deleteService := exec.Command("sc", "delete", ServiceName)
	deleteService.Run()

	binPath := fmt.Sprintf("\"%s\" --config \"%s\"", openvpnExe, configPath)
	cmd := exec.Command("sc", "create", ServiceName,
		fmt.Sprintf("binPath=%s", binPath),
		"start=auto",
		"DisplayName=OVPN Panel Server",
		"type=own",
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Sprintf("sc create: %v - %s", err, string(out))
	}
	return "service created"
}

func openFirewall(log *LogBuffer, port int, protocol string) string {
	if protocol == "" {
		protocol = "udp"
	}
	ruleName := fmt.Sprintf("OVPN Panel Server (%s/%d)", protocol, port)

	cmd := exec.Command("netsh", "advfirewall", "firewall", "add", "rule",
		"name="+ruleName, "dir=in", "action=allow",
		fmt.Sprintf("protocol=%s", protocol),
		fmt.Sprintf("localport=%d", port),
		"profile=any", "description=OpenVPN server deployed by OVPN Panel")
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
	cmd := exec.Command("sc", "start", ServiceName)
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