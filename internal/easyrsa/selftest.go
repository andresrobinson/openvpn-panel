package easyrsa

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Selftest proves the whole issue / profile / revoke / CRL path works with THIS Easy-RSA
// on THIS machine, using a brand-new throwaway PKI in a temporary directory. It never reads
// or changes the real PKI. The installer requires it to pass before enabling certificate
// management.
func Selftest(easyrsaDir string, run Runner) ([]Check, error) {
	if run == nil {
		run = DefaultRunner
	}
	var checks []Check
	failed := false
	add := func(name string, ok bool, detail string) {
		checks = append(checks, Check{name, ok, detail})
		if !ok {
			failed = true
		}
	}

	tmp, err := os.MkdirTemp("", "ovpn-panel-selftest-")
	if err != nil {
		return checks, err
	}
	defer os.RemoveAll(tmp)

	h := NewHelper(Config{
		EasyRSADir: easyrsaDir,
		PKIDir:     filepath.Join(tmp, "pki"),
		CRLPath:    filepath.Join(tmp, "live", "crl.pem"), // a separate copy, like on a real server
		BackupDir:  filepath.Join(tmp, "backups"),
		PanelUID:   -1,
	})
	h.Run = run
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	if _, err := os.Stat(h.easyrsa()); err != nil {
		add("easyrsa_found", false, h.easyrsa())
		return checks, errors.New("Easy-RSA was not found")
	}
	if out, err := h.easy(ctx, "init-pki"); err != nil {
		add("init_pki", false, err.Error())
		return checks, errors.New("self-test failed")
	} else {
		_ = out
	}
	add("init_pki", true, "")

	envCA := append(h.env(), "EASYRSA_REQ_CN=ovpn-panel-selftest-ca")
	if out, err := run(ctx, envCA, easyrsaDir, h.easyrsa(), "--batch", "build-ca", "nopass"); err != nil {
		add("build_ca", false, tail(out))
		return checks, errors.New("self-test failed")
	}
	add("build_ca", true, "throwaway CA created")

	os.MkdirAll(filepath.Dir(h.Cfg.CRLPath), 0o755)
	if _, err := h.publishCRL(ctx, ""); err != nil {
		add("initial_crl", false, err.Error())
		return checks, errors.New("self-test failed")
	}
	add("initial_crl", true, "CRL generated, copied and verified")

	a := h.Handle(ctx, Request{Action: ActionIssue, CN: "selftest-a"})
	b := h.Handle(ctx, Request{Action: ActionIssue, CN: "selftest-b"})
	add("issue", a.OK && b.OK && a.Serial != "" && a.Serial != b.Serial, a.Error+b.Error)
	if !a.OK || !b.OK {
		return checks, errors.New("self-test failed")
	}

	dup := h.Handle(ctx, Request{Action: ActionIssue, CN: "selftest-a"})
	add("refuses_duplicate", !dup.OK, "")

	p := h.Handle(ctx, Request{Action: ActionProfile, CN: "selftest-a", Host: "vpn.example.test", Port: 1194, Proto: "udp"})
	add("profile", p.OK && strings.Contains(p.Profile, "<key>") && strings.Contains(p.Profile, "<ca>") &&
		strings.Contains(p.Profile, "remote vpn.example.test 1194"), p.Error)

	bad := h.Handle(ctx, Request{Action: ActionRevoke, CN: "../etc/passwd"})
	add("rejects_bad_name", !bad.OK, "")

	r := h.Handle(ctx, Request{Action: ActionRevoke, CN: "selftest-a"})
	add("revoke", r.OK && !r.Already, r.Error+" "+strings.Join(r.Notes, "; "))
	if !r.OK {
		return checks, errors.New("self-test failed")
	}

	crl, err := readCRL(h.Cfg.CRLPath)
	listed := func(serial string) bool {
		if err != nil {
			return false
		}
		for _, e := range crl.RevokedCertificateEntries {
			if strings.EqualFold(e.SerialNumber.Text(16), strings.TrimLeft(serial, "0")) {
				return true
			}
		}
		return false
	}
	add("crl_in_use_lists_revoked", listed(a.Serial), "")
	add("crl_in_use_keeps_others_valid", !listed(b.Serial), "")

	pkiCRL, _ := os.ReadFile(h.pki("crl.pem"))
	liveCRL, _ := os.ReadFile(h.Cfg.CRLPath)
	add("crl_copy_matches_pki", bytes.Equal(pkiCRL, liveCRL) && len(liveCRL) > 0, "")

	again := h.Handle(ctx, Request{Action: ActionRevoke, CN: "selftest-a"})
	add("revoke_is_idempotent", again.OK && again.Already, again.Error)

	nop := h.Handle(ctx, Request{Action: ActionProfile, CN: "selftest-a", Host: "vpn.example.test", Port: 1194})
	add("no_profile_for_revoked", !nop.OK, "")

	inv := h.Handle(ctx, Request{Action: ActionInventory})
	states := map[string]string{}
	for _, it := range inv.Inventory {
		states[it.CommonName] = it.Status
	}
	add("inventory", inv.OK && states["selftest-a"] == "revoked" && states["selftest-b"] == "valid",
		fmt.Sprintf("%v", states))

	if failed {
		return checks, errors.New("self-test failed")
	}
	return checks, nil
}

func tail(b []byte) string {
	s := strings.TrimSpace(string(b))
	if len(s) > 400 {
		s = s[len(s)-400:]
	}
	return s
}
