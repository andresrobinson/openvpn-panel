package installer

import (
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/cptn73m0/openvpn-panel/internal/detect"
)

const (
	HelperService = "ovpn-panel-pki"
	HelperUnit    = "/etc/systemd/system/ovpn-panel-pki.service"
	HelperConf    = "/etc/ovpn-panel/pki-helper.conf"
	HelperSocket  = "/run/ovpn-panel-pki/pki.sock"
	HelperBackups = "/var/backups/ovpn-panel-pki"
	PassFile      = "/etc/ovpn-panel/ca-passphrase"
)

// EnableManaged lets the panel issue and revoke certificates in the EXISTING Easy-RSA PKI.
//
// It never gives the web process the CA key. Instead it installs a small root service (the
// certificate helper) that does the work, proves the whole path first on a throwaway PKI,
// and switches the panel to use it. OpenVPN is neither edited nor restarted: it keeps
// serving the same certificates and picks up the updated CRL on new connections.
func EnableManaged(e Env) error {
	if err := e.precheck(); err != nil {
		return err
	}
	cl, err := loadChangeLog(e.logPath())
	if err != nil {
		return err
	}
	confData, err := os.ReadFile(e.p(e.configPath()))
	if err != nil {
		return fmt.Errorf("the panel is not installed (%v): run -install first", err)
	}
	lines := parseConfLines(string(confData))

	e.say("=== Step 1/6  Detect the Easy-RSA PKI (read-only) ===")
	rep := detect.Run(detect.Options{Root: e.Root, Run: e.Detect})
	pkiDir := rep.PKI.Dir.Value
	crl := rep.PKI.EffectCRL.Value
	if pkiDir == "" || rep.PKI.Tool.Value != "easy-rsa" {
		return errors.New("no Easy-RSA PKI was detected, so there is nothing to manage")
	}
	easyDir := path.Dir(pkiDir)
	if _, err := os.Stat(e.p(path.Join(easyDir, "easyrsa"))); err != nil {
		return fmt.Errorf("the easyrsa script was not found in %s", easyDir)
	}
	if crl == "" {
		return errors.New("the CRL that OpenVPN uses (crl-verify) was not found; refusing to manage certificates without knowing it")
	}
	e.say("  Easy-RSA directory : %s", easyDir)
	e.say("  PKI directory      : %s", pkiDir)
	e.say("  CRL OpenVPN reads  : %s  (%s)", crl, rep.PKI.CRLSameAsPKI.Value)
	e.say("  OpenVPN service    : %s (%s)", rep.Service.Name, rep.Service.Active.Value)
	if !e.confirm("Is this the PKI that issued your server certificate and clients?", false) {
		e.say("Nothing was changed.")
		return nil
	}

	e.say("\n=== Step 2/6  What this will do ===")
	e.say("  - run a SELF-TEST on a throwaway PKI in a temp folder (your real PKI is not touched)")
	e.say("  - install a small root service %s that holds access to the CA key;", HelperService)
	e.say("    the web panel never sees the key and talks to it only over a local socket")
	e.say("  - switch the panel to use it, restarting ONLY %s", ServiceName)
	e.say("  - from then on the panel can: create client certificates, build .ovpn files, revoke")
	e.say("  - revoking updates the PKI AND %s, then reads that file back to confirm", crl)
	e.say("  - OpenVPN is NOT edited or restarted. Existing clients and .ovpn files keep working;")
	e.say("    a revoked client is refused on its next connection (an already-connected session is not cut)")
	e.say("  - every change is recorded and can be undone with -install-rollback")
	if !e.confirm("Continue?", false) {
		e.say("Nothing was changed.")
		return nil
	}

	e.say("\n=== Step 3/6  Self-test on a throwaway PKI ===")
	if out, err := e.run(BinaryPath, "-pki-selftest", "-easyrsa-dir", easyDir); err != nil {
		e.say("%s", strings.TrimSpace(out))
		return errors.New("the self-test FAILED, so certificate management was not enabled and nothing was changed. " +
			"Send the output above to the maintainer; do not manage certificates from the panel until it passes")
	}
	e.say("  ✓ issue, profile, revoke and CRL publishing all work with this Easy-RSA")

	e.say("\n=== Step 4/6  CA key ===")
	passPath := ""
	if key, err := os.ReadFile(e.p(path.Join(pkiDir, "private", "ca.key"))); err == nil && strings.Contains(string(key), "ENCRYPTED") {
		e.say("  The CA key is protected by a passphrase. The helper can only work unattended if it can read")
		e.say("  that passphrase from a root-only file (%s). Anyone who becomes root on this server could then", PassFile)
		e.say("  use the key, which is also true of an unprotected key.")
		if !e.confirm("Store the passphrase in a root-only file?", false) {
			e.say("Nothing was changed. Remove the passphrase from the CA key, or re-run and accept.")
			return nil
		}
		pw, err := e.readSecret("CA key passphrase: ")
		if err != nil || pw == "" {
			return errors.New("no passphrase given")
		}
		if err := e.writeFile(cl, PassFile, []byte(pw+"\n"), 0o600, "root:root"); err != nil {
			return err
		}
		passPath = PassFile
	} else {
		e.say("  The CA key is not passphrase-protected. It stays readable by root only.")
	}

	e.say("\n=== Step 5/6  Install the certificate helper ===")
	uid := strings.TrimSpace(func() string { o, _ := e.Detect("id", "-u", ServiceUser); return o }())
	if uid == "" {
		return fmt.Errorf("could not determine the id of user %s", ServiceUser)
	}
	conf := fmt.Sprintf(`# Written by the OVPN Panel installer. Root-owned: the web panel cannot change it.
easyrsa_dir = %s
pki_dir = %s
crl_path = %s
server_conf = %s
backup_dir = %s
socket = %s
panel_uid = %s
`, easyDir, pkiDir, crl, rep.Config.Path, HelperBackups, HelperSocket, uid)
	if passPath != "" {
		conf += "ca_passphrase_file = " + passPath + "\n"
	}
	if err := e.writeFile(cl, HelperConf, []byte(conf), 0o600, "root:root"); err != nil {
		return err
	}
	if err := e.mkdir(cl, HelperBackups, 0o700, "root:root"); err != nil {
		return err
	}
	if err := e.writeFile(cl, HelperUnit, []byte(renderHelperUnit(pkiDir, path.Dir(crl))), 0o644, "root:root"); err != nil {
		return err
	}
	e.run("systemctl", "daemon-reload")
	if out, err := e.run("systemctl", "enable", "--now", HelperService); err != nil {
		return fmt.Errorf("start helper: %v %s", err, strings.TrimSpace(out))
	}
	cl.Add(KindService, HelperService, nil)
	if act, _ := e.Detect("systemctl", "is-active", HelperService); !strings.Contains(act, "active") {
		return fmt.Errorf("the helper did not start: check `journalctl -u %s`", HelperService)
	}
	e.say("  ✓ %s is running", HelperService)

	e.say("\n=== Step 6/6  Switch the panel to certificate management ===")
	lines = setConf(lines, "pki_mode", "easyrsa")
	lines = setConf(lines, "pki_helper_socket", HelperSocket)
	if err := e.writeFile(cl, e.configPath(), []byte(renderConf(lines)), 0o640, "root:"+ServiceUser); err != nil {
		return err
	}
	if out, err := e.run("systemctl", "restart", ServiceName); err != nil {
		return fmt.Errorf("restart panel: %v %s", err, strings.TrimSpace(out))
	}
	if e.HTTPGet != nil {
		var code int
		var err error
		for i := 0; i < 30; i++ { // the panel needs a few seconds to start
			if code, err = e.HTTPGet(e.healthURL()); err == nil && code == 200 {
				break
			}
			time.Sleep(time.Second)
		}
		if err != nil || code != 200 {
			return fmt.Errorf("the panel did not come back within 30 seconds (status %d, %v): check `journalctl -u %s`; undo with -install-rollback", code, err, ServiceName)
		}
	}
	e.say("  ✓ the panel is back and uses the helper")
	e.say("\nDone. In the panel: Users → create a user to issue a certificate, download its .ovpn, or revoke it.")
	e.say("Set the server host in Settings first: it is the address written into client files.")
	e.say("Undo everything with: sudo ovpn-panel -install-rollback")
	return nil
}

func renderHelperUnit(pkiDir, crlDir string) string {
	rw := []string{pkiDir, crlDir, HelperBackups}
	seen := map[string]bool{}
	var uniq []string
	for _, p := range rw {
		p = filepath.ToSlash(p)
		if !seen[p] {
			seen[p] = true
			uniq = append(uniq, p)
		}
	}
	return fmt.Sprintf(`[Unit]
Description=OVPN Panel certificate helper (root; local socket only)
After=local-fs.target

[Service]
Type=simple
User=root
Group=%s
ExecStart=%s -pki-helper -pki-helper-config %s
Restart=on-failure
RestartSec=3
RuntimeDirectory=ovpn-panel-pki
RuntimeDirectoryMode=0750
NoNewPrivileges=yes
PrivateTmp=yes
ProtectSystem=strict
ProtectHome=yes
ReadWritePaths=%s
ProtectKernelTunables=yes
ProtectKernelModules=yes
ProtectControlGroups=yes
RestrictAddressFamilies=AF_UNIX
IPAddressDeny=any
RestrictNamespaces=yes
RestrictRealtime=yes
LockPersonality=yes
SystemCallArchitectures=native
CapabilityBoundingSet=CAP_CHOWN CAP_FOWNER CAP_DAC_OVERRIDE

[Install]
WantedBy=multi-user.target
`, ServiceUser, BinaryPath, HelperConf, strings.Join(uniq, " "))
}
