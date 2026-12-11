package detect

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func write(t *testing.T, root, p, content string) {
	t.Helper()
	full := filepath.Join(root, filepath.FromSlash(p))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// vps1 builds a tree like the server described in the briefing.
func vps1(t *testing.T) string {
	root := t.TempDir()
	write(t, root, "/etc/os-release", "PRETTY_NAME=\"Ubuntu 22.04.4 LTS\"\n")
	write(t, root, "/etc/openvpn/server.conf", `port 57890
proto udp
dev tun
ca /etc/openvpn/easy-rsa/pki/ca.crt
cert /etc/openvpn/easy-rsa/pki/issued/server.crt
key /etc/openvpn/easy-rsa/pki/private/server.key
crl-verify crl.pem
status /var/log/openvpn/status.log
; status-version 3
`)
	write(t, root, "/lib/systemd/system/openvpn@.service", "[Service]\nExecStart=/usr/sbin/openvpn --daemon ovpn-%i --status /run/openvpn/%i.status 10 --cd /etc/openvpn --config /etc/openvpn/%i.conf\n")
	write(t, root, "/etc/openvpn/easy-rsa/easyrsa", "#!/bin/sh\n")
	write(t, root, "/etc/openvpn/easy-rsa/pki/index.txt", "")
	write(t, root, "/etc/openvpn/easy-rsa/pki/issued/server.crt", "")
	write(t, root, "/etc/openvpn/easy-rsa/pki/crl.pem", "CRL-A")
	write(t, root, "/etc/openvpn/crl.pem", "CRL-A")
	return root
}

func fakeRun(outputs map[string]string) Runner {
	return func(name string, args ...string) (string, error) {
		key := name + " " + strings.Join(args, " ")
		if out, ok := outputs[key]; ok {
			if strings.HasPrefix(out, "ERR:") {
				return strings.TrimPrefix(out, "ERR:"), os.ErrPermission
			}
			return out, nil
		}
		return "", os.ErrNotExist
	}
}

func TestDetectVPS1(t *testing.T) {
	root := vps1(t)
	r := Run(Options{Root: root, Run: fakeRun(map[string]string{
		"systemctl is-active openvpn@server":  "active\n",
		"systemctl is-enabled openvpn@server": "enabled\n",
		"openvpn --version":                   "OpenVPN 2.5.9 x86_64-pc-linux-gnu\nbuilt on ...\n",
		"sh -c command -v ufw":                "/usr/sbin/ufw\n",
		"ufw status numbered":                 "Status: active\n\n[ 1] 22/tcp ALLOW IN Anywhere\n[ 2] 57890/udp ALLOW IN Anywhere\n",
	})})

	if r.OS.Value != "Ubuntu 22.04.4 LTS" {
		t.Errorf("os: %+v", r.OS)
	}
	if r.Service.Active.Value != "active" || r.Service.Name != "openvpn@server" {
		t.Errorf("service: %+v", r.Service)
	}
	if r.Config.Port.Value != "57890" || r.Config.Proto.Value != "udp" || !r.Config.Port.Confirmed {
		t.Errorf("port/proto: %+v %+v", r.Config.Port, r.Config.Proto)
	}
	if r.Config.StatusFile.Value != "/var/log/openvpn/status.log" {
		t.Errorf("status: %+v", r.Config.StatusFile)
	}
	// crl-verify is relative: must resolve against --cd /etc/openvpn from the unit file.
	if r.Config.CRLVerify.Value != "/etc/openvpn/crl.pem" || !r.Config.CRLVerify.Confirmed {
		t.Errorf("crl: %+v", r.Config.CRLVerify)
	}
	if r.Config.Management.Value != "disabled" {
		t.Errorf("mgmt: %+v", r.Config.Management)
	}
	if r.Config.StatusVersion.Confirmed {
		t.Errorf("status-version is commented out and must not count as confirmed: %+v", r.Config.StatusVersion)
	}
	if r.PKI.Tool.Value != "easy-rsa" || r.PKI.Dir.Value != "/etc/openvpn/easy-rsa/pki" || !r.PKI.Tool.Confirmed {
		t.Errorf("pki: %+v %+v", r.PKI.Tool, r.PKI.Dir)
	}
	if r.PKI.CRLSameAsPKI.Value != "copy" {
		t.Errorf("crl comparison: %+v", r.PKI.CRLSameAsPKI)
	}
	if r.UFW.Active.Value != "active" || len(r.UFW.Rules) != 2 {
		t.Errorf("ufw: %+v", r.UFW)
	}
}

func TestDetectMissingEverythingIsUnconfirmedNotGuessed(t *testing.T) {
	r := Run(Options{Root: t.TempDir(), Run: fakeRun(nil)})
	if r.PKI.Tool.Value != "" || r.PKI.Tool.Confirmed {
		t.Errorf("must not invent a PKI: %+v", r.PKI.Tool)
	}
	if len(r.Unconfirmed) == 0 {
		t.Error("expected unconfirmed items")
	}
}

func TestRelativePathWithoutUnitIsUnconfirmed(t *testing.T) {
	root := t.TempDir()
	write(t, root, "/etc/openvpn/server.conf", "crl-verify crl.pem\n")
	r := Run(Options{Root: root, Run: fakeRun(nil)})
	if r.Config.CRLVerify.Confirmed {
		t.Errorf("relative path without a readable unit must be flagged: %+v", r.Config.CRLVerify)
	}
}
