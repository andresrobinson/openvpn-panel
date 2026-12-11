package installer

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type fakeSys struct {
	t        *testing.T
	root     string
	execs    []string
	granted  map[string]bool
	userMade bool
}

func (f *fakeSys) trim(p string) string {
	return strings.ReplaceAll(strings.TrimPrefix(filepath.ToSlash(p), filepath.ToSlash(f.root)), "//", "/")
}

func (f *fakeSys) detect(name string, args ...string) (string, error) {
	cmd := name + " " + strings.Join(args, " ")
	switch {
	case cmd == "systemctl --version":
		return "systemd 249", nil
	case cmd == "id -u ovpn-panel":
		if f.userMade {
			return "999", nil
		}
		return "", os.ErrNotExist
	case strings.HasPrefix(cmd, "runuser -u ovpn-panel -- test "):
		p := args[len(args)-1]
		if strings.HasSuffix(p, "ca.key") {
			return "", os.ErrPermission // the CA key must stay closed
		}
		if f.granted[p] {
			return "", nil
		}
		return "", os.ErrPermission
	case strings.HasPrefix(cmd, "sh -c command -v"):
		return "/usr/bin/tool", nil
	case cmd == "systemctl is-active ovpn-panel":
		return "active\n", nil
	case cmd == "systemctl is-active openvpn@server":
		return "active\n", nil
	case cmd == "systemctl is-enabled openvpn@server":
		return "enabled\n", nil
	case cmd == "openvpn --version":
		return "OpenVPN 2.5.9 x86_64-pc-linux-gnu\n", nil
	case cmd == "ufw status numbered":
		return "Status: active\n\n[ 1] 22/tcp ALLOW IN Anywhere\n[ 2] 57890/udp ALLOW IN Anywhere\n", nil
	}
	return "", os.ErrNotExist
}

func (f *fakeSys) exec(extra []string, name string, args ...string) (string, error) {
	cmd := name + " " + strings.Join(args, " ")
	f.execs = append(f.execs, cmd)
	if name == "useradd" {
		f.userMade = true
	}
	if name == "setfacl" && len(args) >= 3 && args[0] == "-m" {
		f.granted[f.trim(args[2])] = true
	}
	return "", nil
}

func (f *fakeSys) ran(sub string) bool {
	for _, c := range f.execs {
		if strings.Contains(c, sub) {
			return true
		}
	}
	return false
}

func write(t *testing.T, root, p, content string) {
	t.Helper()
	full := filepath.Join(root, filepath.FromSlash(p))
	os.MkdirAll(filepath.Dir(full), 0o755)
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func fixture(t *testing.T) (*fakeSys, Env, *bytes.Buffer) {
	root := t.TempDir()
	write(t, root, "/etc/os-release", "PRETTY_NAME=\"Ubuntu 22.04\"\n")
	write(t, root, "/etc/openvpn/server.conf", "port 57890\nproto udp\nca /etc/openvpn/easy-rsa/pki/ca.crt\ncert /etc/openvpn/easy-rsa/pki/issued/server.crt\ncrl-verify /etc/openvpn/crl.pem\nstatus /var/log/openvpn/status.log\nstatus-version 3\n")
	write(t, root, "/lib/systemd/system/openvpn@.service", "[Service]\nExecStart=/usr/sbin/openvpn --cd /etc/openvpn --config /etc/openvpn/%i.conf\n")
	write(t, root, "/etc/openvpn/easy-rsa/easyrsa", "x")
	write(t, root, "/etc/openvpn/easy-rsa/pki/index.txt", "")
	write(t, root, "/etc/openvpn/easy-rsa/pki/issued/server.crt", "")
	write(t, root, "/etc/openvpn/easy-rsa/pki/private/ca.key", "SECRET")
	write(t, root, "/etc/openvpn/easy-rsa/pki/crl.pem", "CRL")
	write(t, root, "/etc/openvpn/crl.pem", "CRL")
	write(t, root, "/var/log/openvpn/status.log", "TITLE\tOpenVPN 2.5.9\nHEADER\tCLIENT_LIST\tCommon Name\tReal Address\tVirtual Address\tVirtual IPv6 Address\tBytes Received\tBytes Sent\tConnected Since\tConnected Since (time_t)\tUsername\tClient ID\tPeer ID\nCLIENT_LIST\talice\t1.2.3.4:5\t10.8.0.2\t\t1\t2\tnow\t1\tUNDEF\t0\t0\nEND\n")

	self := filepath.Join(t.TempDir(), "ovpn-panel")
	os.WriteFile(self, []byte("binary"), 0o755)

	f := &fakeSys{t: t, root: root, granted: map[string]bool{}}
	out := &bytes.Buffer{}
	env := Env{
		Root: root, Detect: f.detect, Exec: f.exec, Out: out, Self: self,
		IsRoot: true, GOOS: "linux",
		HTTPGet:    func(string) (int, error) { return 200, nil },
		ReadSecret: func(string) (string, error) { return "a-Long-Strong-Passw0rd", nil },
	}
	return f, env, out
}

func answers(m map[string]string) func(string, string, bool) string {
	return func(prompt, def string, yesNo bool) string {
		for k, v := range m {
			if strings.Contains(prompt, k) {
				return v
			}
		}
		if yesNo {
			return "" // fall back to the safe default
		}
		return ""
	}
}

func TestInstallDirectModeIsReversibleAndNeverTouchesOpenVPN(t *testing.T) {
	f, env, out := fixture(t)
	env.Answer = answers(map[string]string{
		"Is the detection correct": "y",
		"Choice":                   "", // handled below by order
		"Apply these changes":      "y",
		"Grant this":               "y",
		"Add this rule":            "y",
		"Create the first admin":   "y",
		"Admin username":           "boss",
	})
	// "Choice" is asked twice (certificates, access): answer by call order.
	choices := []string{"1", "2"}
	port := "8443"
	base := env.Answer
	env.Answer = func(prompt, def string, yn bool) string {
		switch {
		case strings.HasPrefix(prompt, "Choice"):
			v := choices[0]
			choices = choices[1:]
			return v
		case prompt == "Port":
			return port
		case strings.Contains(prompt, "Allowed source"):
			return "203.0.113.5"
		}
		return base(prompt, def, yn)
	}

	err := Install(env)
	if err != nil && !strings.Contains(err.Error(), "validations failed") { // file modes are not enforced on every OS
		t.Fatalf("install: %v\n%s", err, out)
	}

	// files
	cfg, rerr := os.ReadFile(env.p(env.configPath()))
	if rerr != nil {
		t.Fatalf("config missing\n%s", out)
	}
	c := string(cfg)
	for _, want := range []string{"access = direct", "addr = 0.0.0.0:8443", "status = /var/log/openvpn/status.log",
		"easyrsa_pki_dir = /etc/openvpn/easy-rsa/pki", "pki_mode = readonly", "server_cert_name = server"} {
		if !strings.Contains(c, want) {
			t.Errorf("config lacks %q:\n%s", want, c)
		}
	}
	if strings.Contains(c, "ca_pass") || strings.Contains(c, "ca.key") {
		t.Errorf("config must hold no CA secret:\n%s", c)
	}
	if !strings.Contains(c, "jwt_secret = ") {
		t.Error("session secret missing")
	}
	unit, _ := os.ReadFile(env.p(UnitPath))
	if !strings.Contains(string(unit), "User=ovpn-panel") || !strings.Contains(string(unit), "ProtectSystem=strict") {
		t.Errorf("unit not hardened:\n%s", unit)
	}

	// what must never happen
	for _, bad := range []string{"ufw enable", "ufw default", "ufw reset", "systemctl restart openvpn", "systemctl stop openvpn",
		"systemctl reload openvpn", "openvpn@", "/private/", "ca.key", "easyrsa"} {
		if f.ran(bad) {
			t.Errorf("forbidden command ran (%s): %v", bad, f.execs)
		}
	}
	if !f.ran("ufw allow from 203.0.113.5 to any port 8443 proto tcp comment ovpn-panel: panel direct") {
		t.Errorf("expected the tagged UFW rule: %v", f.execs)
	}
	if !f.ran("setfacl -m u:ovpn-panel:r") {
		t.Errorf("expected read ACL grants: %v", f.execs)
	}
	if !f.ran("-create-admin boss") {
		t.Errorf("expected admin creation: %v", f.execs)
	}
	for _, c := range f.execs {
		if strings.Contains(c, "a-Long-Strong-Passw0rd") {
			t.Errorf("password leaked into a command line: %s", c)
		}
	}

	cl, _ := loadChangeLog(env.logPath())
	kinds := map[string]int{}
	for _, ch := range cl.Changes {
		kinds[ch.Kind]++
	}
	for _, k := range []string{KindUser, KindDir, KindFile, KindACL, KindService, KindUFW} {
		if kinds[k] == 0 {
			t.Errorf("change log lacks %s: %v", k, kinds)
		}
	}

	// rollback everything
	f.execs = nil
	env.Answer = func(prompt, def string, yn bool) string {
		if yn {
			return "y"
		}
		return "all"
	}
	if err := Rollback(env); err != nil {
		t.Fatalf("rollback: %v", err)
	}
	for _, want := range []string{"ufw --force delete allow from 203.0.113.5 to any port 8443 proto tcp", "systemctl disable --now ovpn-panel", "setfacl -x u:ovpn-panel", "userdel ovpn-panel"} {
		if !f.ran(want) {
			t.Errorf("rollback did not run %q: %v", want, f.execs)
		}
	}
	if _, err := os.Stat(env.p(env.configPath())); !os.IsNotExist(err) {
		t.Error("config should be removed by rollback")
	}
	if _, err := os.Stat(env.p(UnitPath)); !os.IsNotExist(err) {
		t.Error("unit should be removed by rollback")
	}
	if _, err := os.Stat(filepath.Join(f.root, "etc/openvpn/easy-rsa/pki/private/ca.key")); err != nil {
		t.Error("the CA key must be untouched")
	}
	cl, _ = loadChangeLog(env.logPath())
	if len(cl.Changes) != 0 {
		t.Errorf("log should be empty after full rollback: %+v", cl.Changes)
	}
}

func TestInstallStopsWhenDetectionNotApproved(t *testing.T) {
	f, env, _ := fixture(t)
	env.Answer = func(prompt, def string, yn bool) string { return "n" }
	if err := Install(env); err != nil {
		t.Fatal(err)
	}
	if len(f.execs) != 0 {
		t.Errorf("nothing may run: %v", f.execs)
	}
	if _, err := os.Stat(env.p(ConfigDir)); !os.IsNotExist(err) {
		t.Error("nothing may be created")
	}
}

func TestInstallRefusesNonRootAndNonLinux(t *testing.T) {
	_, env, _ := fixture(t)
	env.IsRoot = false
	if Install(env) == nil {
		t.Error("must refuse non-root")
	}
	env.IsRoot, env.GOOS = true, "windows"
	if Install(env) == nil {
		t.Error("must refuse non-linux")
	}
}

func TestPublicChoiceOpensNoFirewallRule(t *testing.T) {
	f, env, out := fixture(t)
	choices := []string{"2", "3"} // monitoring only, then public
	env.Answer = func(prompt, def string, yn bool) string {
		switch {
		case strings.HasPrefix(prompt, "Choice"):
			v := choices[0]
			choices = choices[1:]
			return v
		case strings.Contains(prompt, "Is the detection correct"), strings.Contains(prompt, "Apply these"), strings.Contains(prompt, "Grant this"):
			return "y"
		case strings.Contains(prompt, "Create the first admin"):
			return "n"
		case strings.Contains(prompt, "Public hostname"):
			return "panel.example.com"
		case strings.Contains(prompt, "TLS certificate"):
			return "/etc/ssl/panel.crt"
		case strings.Contains(prompt, "TLS private key"):
			return "/etc/ssl/panel.key"
		}
		return ""
	}
	err := Install(env)
	if err != nil && !strings.Contains(err.Error(), "validations failed") {
		t.Fatalf("install: %v\n%s", err, out)
	}
	cfg, _ := os.ReadFile(env.p(env.configPath()))
	if !strings.Contains(string(cfg), "access = local") || !strings.Contains(string(cfg), "addr = 127.0.0.1:8080") {
		t.Errorf("public must stay off until the gate passes:\n%s", cfg)
	}
	if f.ran("ufw allow") {
		t.Error("no firewall rule may be opened before the gate passes")
	}
}

func accessEnv(t *testing.T, gateJSON string) (*fakeSys, Env) {
	f, env, _ := fixture(t)
	write(t, f.root, "/etc/ovpn-panel/panel.conf", "addr = 127.0.0.1:8080\naccess = local\njwt_secret = abc\nstatus = /var/log/openvpn/status.log\n")
	env.Exec = func(extra []string, name string, args ...string) (string, error) {
		f.execs = append(f.execs, name+" "+strings.Join(args, " "))
		if name == "runuser" && strings.Contains(strings.Join(args, " "), "-security-gate") {
			return gateJSON, os.ErrInvalid // the gate exits 1 on failure but still prints JSON
		}
		return "", nil
	}
	env.Answer = func(prompt, def string, yn bool) string {
		switch {
		case strings.HasPrefix(prompt, "Choice"):
			return "2"
		case strings.Contains(prompt, "Public hostname"):
			return "panel.example.com"
		case strings.Contains(prompt, "TLS certificate"):
			return "/etc/ssl/panel.crt"
		case strings.Contains(prompt, "TLS private key"):
			return "/etc/ssl/panel.key"
		case yn:
			return "y"
		}
		return ""
	}
	return f, env
}

func TestSetAccessStaysLocalWhenGateFails(t *testing.T) {
	f, env := accessEnv(t, `{"pass": false, "missing": ["mfa"], "checks": [{"id":"mfa","asvs":"V2.8.1","title":"MFA","pass":false,"detail":"0 of 1 admins"}]}`)
	if err := SetAccess(env); err != nil {
		t.Fatal(err)
	}
	cfg, _ := os.ReadFile(env.p(env.configPath()))
	if strings.Contains(string(cfg), "access = public") || strings.Contains(string(cfg), "0.0.0.0") {
		t.Errorf("must stay local:\n%s", cfg)
	}
	if f.ran("ufw allow") || f.ran("systemctl restart") {
		t.Errorf("no firewall change or restart when the gate fails: %v", f.execs)
	}
}

func TestSetAccessGoesPublicOnlyWhenGatePasses(t *testing.T) {
	f, env := accessEnv(t, `{"pass": true, "checks": [{"id":"tls","asvs":"V9.1.1","title":"HTTPS","pass":true,"detail":"ok"}]}`)
	if err := SetAccess(env); err != nil {
		t.Fatal(err)
	}
	cfg, _ := os.ReadFile(env.p(env.configPath()))
	for _, want := range []string{"access = public", "addr = 0.0.0.0:443", "tls_cert = /etc/ssl/panel.crt"} {
		if !strings.Contains(string(cfg), want) {
			t.Errorf("config lacks %q:\n%s", want, cfg)
		}
	}
	if !f.ran("ufw allow from any to any port 443 proto tcp comment ovpn-panel: panel https") {
		t.Errorf("expected the HTTPS rule: %v", f.execs)
	}
	unit, _ := os.ReadFile(env.p(UnitPath))
	if !strings.Contains(string(unit), "CAP_NET_BIND_SERVICE") {
		t.Errorf("port 443 needs the bind capability:\n%s", unit)
	}
	if f.ran("systemctl restart openvpn") {
		t.Error("OpenVPN must never be restarted")
	}
}
