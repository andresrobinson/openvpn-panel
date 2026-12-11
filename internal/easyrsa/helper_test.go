package easyrsa

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// fakeEasyRSA behaves like the parts of Easy-RSA 3 the helper uses, writing real
// certificates, an OpenSSL-style index.txt and a real signed CRL.
type fakeEasyRSA struct {
	t        *testing.T
	pkiDir   string
	caKey    *ecdsa.PrivateKey
	ca       *x509.Certificate
	serial   int64
	revoked  []x509.RevocationListEntry
	failOn   string // command name to fail
	calls    []string
	crlStale bool // gen-crl does nothing (simulates a failure to refresh)
}

func (f *fakeEasyRSA) run(ctx context.Context, env []string, dir, name string, args ...string) ([]byte, error) {
	if !strings.HasSuffix(name, "easyrsa") {
		return nil, errors.New("unexpected command " + name)
	}
	var pki string
	for _, e := range env {
		if v, ok := strings.CutPrefix(e, "EASYRSA_PKI="); ok {
			pki = v
		}
	}
	f.pkiDir = pki
	args = args[1:] // drop --batch
	f.calls = append(f.calls, strings.Join(args, " "))
	if f.failOn == args[0] {
		return []byte("boom"), errors.New("exit status 1")
	}
	switch args[0] {
	case "init-pki":
		for _, d := range []string{"issued", "private", "reqs"} {
			os.MkdirAll(filepath.Join(pki, d), 0o700)
		}
		os.WriteFile(filepath.Join(pki, "index.txt"), nil, 0o600)
	case "build-ca":
		f.caKey, _ = ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		tpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "test-ca"},
			NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(10 * 365 * 24 * time.Hour),
			IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageCRLSign}
		der, _ := x509.CreateCertificate(rand.Reader, tpl, tpl, &f.caKey.PublicKey, f.caKey)
		f.ca, _ = x509.ParseCertificate(der)
		os.WriteFile(filepath.Join(pki, "ca.crt"), pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o644)
		os.WriteFile(filepath.Join(pki, "private", "ca.key"), []byte("fake key"), 0o600)
	case "build-client-full":
		cn := args[1]
		if _, err := os.Stat(filepath.Join(pki, "issued", cn+".crt")); err == nil {
			return []byte("file exists"), errors.New("exists")
		}
		f.serial++
		key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		tpl := &x509.Certificate{SerialNumber: big.NewInt(0xA00 + f.serial), Subject: pkix.Name{CommonName: cn},
			NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(365 * 24 * time.Hour),
			ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth}}
		der, _ := x509.CreateCertificate(rand.Reader, tpl, f.ca, &key.PublicKey, f.caKey)
		os.WriteFile(filepath.Join(pki, "issued", cn+".crt"), pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o644)
		kb, _ := x509.MarshalECPrivateKey(key)
		os.WriteFile(filepath.Join(pki, "private", cn+".key"), pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: kb}), 0o600)
		line := fmt.Sprintf("V\t%s\t\t%X\tunknown\t/CN=%s\n", tpl.NotAfter.UTC().Format("060102150405Z"), 0xA00+f.serial, cn)
		fh, _ := os.OpenFile(filepath.Join(pki, "index.txt"), os.O_APPEND|os.O_WRONLY, 0o600)
		fh.WriteString(line)
		fh.Close()
	case "revoke":
		cn := args[1]
		data, _ := os.ReadFile(filepath.Join(pki, "index.txt"))
		lines := strings.Split(strings.TrimRight(string(data), "\n"), "\n")
		found := false
		for i, l := range lines {
			p := strings.Split(l, "\t")
			if len(p) == 6 && p[5] == "/CN="+cn && p[0] == "V" {
				p[0], p[2] = "R", time.Now().UTC().Format("060102150405Z")
				lines[i] = strings.Join(p, "\t")
				n, _ := new(big.Int).SetString(p[3], 16)
				f.revoked = append(f.revoked, x509.RevocationListEntry{SerialNumber: n, RevocationTime: time.Now()})
				found = true
			}
		}
		if !found {
			return []byte("not found"), errors.New("not found")
		}
		os.WriteFile(filepath.Join(pki, "index.txt"), []byte(strings.Join(lines, "\n")+"\n"), 0o600)
	case "gen-crl":
		if f.crlStale {
			return nil, nil
		}
		tpl := &x509.RevocationList{Number: big.NewInt(int64(len(f.revoked) + 1)), ThisUpdate: time.Now().Add(-time.Minute),
			NextUpdate: time.Now().Add(180 * 24 * time.Hour), RevokedCertificateEntries: f.revoked}
		der, err := x509.CreateRevocationList(rand.Reader, tpl, f.ca, f.caKey)
		if err != nil {
			return nil, err
		}
		os.WriteFile(filepath.Join(pki, "crl.pem"), pem.EncodeToMemory(&pem.Block{Type: "X509 CRL", Bytes: der}), 0o644)
	default:
		return nil, errors.New("unsupported " + args[0])
	}
	return nil, nil
}

func newTestHelper(t *testing.T) (*Helper, *fakeEasyRSA) {
	tmp := t.TempDir()
	os.WriteFile(filepath.Join(tmp, "easyrsa"), []byte("#!/bin/sh\n"), 0o755)
	f := &fakeEasyRSA{t: t}
	h := NewHelper(Config{EasyRSADir: tmp, PKIDir: filepath.Join(tmp, "pki"), CRLPath: filepath.Join(tmp, "live", "crl.pem"),
		BackupDir: filepath.Join(tmp, "backups"), PanelUID: -1})
	h.Run = f.run
	if _, err := h.easy(context.Background(), "init-pki"); err != nil {
		t.Fatal(err)
	}
	f.run(context.Background(), append(h.env(), "EASYRSA_REQ_CN=x"), tmp, "easyrsa", "--batch", "build-ca", "nopass")
	os.MkdirAll(filepath.Dir(h.Cfg.CRLPath), 0o755)
	if _, err := h.publishCRL(context.Background(), ""); err != nil {
		t.Fatal(err)
	}
	return h, f
}

func TestSelftestPassesAgainstAWellBehavedEasyRSA(t *testing.T) {
	tmp := t.TempDir()
	os.WriteFile(filepath.Join(tmp, "easyrsa"), []byte("x"), 0o755)
	f := &fakeEasyRSA{t: t}
	checks, err := Selftest(tmp, f.run)
	if err != nil {
		for _, c := range checks {
			t.Logf("%v", c)
		}
		t.Fatal(err)
	}
	if len(checks) < 10 {
		t.Fatalf("expected the full set of checks, got %d", len(checks))
	}
}

func TestSelftestFailsWhenTheCRLIsNotRefreshed(t *testing.T) {
	tmp := t.TempDir()
	os.WriteFile(filepath.Join(tmp, "easyrsa"), []byte("x"), 0o755)
	f := &fakeEasyRSA{t: t}
	run := func(ctx context.Context, env []string, dir, name string, args ...string) ([]byte, error) {
		if len(f.calls) > 3 && args[len(args)-1] == "gen-crl" {
			f.crlStale = true
		}
		return f.run(ctx, env, dir, name, args...)
	}
	if _, err := Selftest(tmp, run); err == nil {
		t.Fatal("a CRL that does not list the revoked certificate must fail the self-test")
	}
}

func TestRevokeUpdatesTheCRLInUseAndConfirmsIt(t *testing.T) {
	h, _ := newTestHelper(t)
	ctx := context.Background()
	a := h.Handle(ctx, Request{Action: ActionIssue, CN: "alice"})
	b := h.Handle(ctx, Request{Action: ActionIssue, CN: "bob"})
	if !a.OK || !b.OK {
		t.Fatal(a.Error, b.Error)
	}
	r := h.Handle(ctx, Request{Action: ActionRevoke, CN: "alice"})
	if !r.OK || r.Serial != a.Serial {
		t.Fatalf("%+v", r)
	}
	if err := verifyCRL(h.pki("ca.crt"), h.Cfg.CRLPath, a.Serial, time.Now()); err != nil {
		t.Fatalf("CRL in use must list alice: %v", err)
	}
	if err := verifyCRL(h.pki("ca.crt"), h.Cfg.CRLPath, b.Serial, time.Now()); err == nil {
		t.Fatal("bob must not be revoked")
	}
	entries, _ := os.ReadDir(h.Cfg.BackupDir)
	if len(entries) != 1 {
		t.Fatal("state must be backed up before revoking")
	}
}

func TestRevokeReportsWhenTheCRLInUseWasNotUpdated(t *testing.T) {
	h, f := newTestHelper(t)
	ctx := context.Background()
	a := h.Handle(ctx, Request{Action: ActionIssue, CN: "alice"})
	f.crlStale = true // easyrsa "succeeds" but the CRL does not change
	r := h.Handle(ctx, Request{Action: ActionRevoke, CN: "alice"})
	if r.OK {
		t.Fatal("success must not be reported when the CRL in use does not list the serial")
	}
	if !strings.Contains(r.Error, "IS revoked in the PKI") || r.Serial != a.Serial {
		t.Fatalf("the person must be told the exact state: %q", r.Error)
	}
}

func TestRevokeFailsSafelyBeforeChangingAnythingWhenPreflightFails(t *testing.T) {
	h, f := newTestHelper(t)
	ctx := context.Background()
	h.Handle(ctx, Request{Action: ActionIssue, CN: "alice"})
	os.Remove(h.pki("private", "ca.key"))
	before := len(f.calls)
	r := h.Handle(ctx, Request{Action: ActionRevoke, CN: "alice"})
	if r.OK || !strings.Contains(r.Error, "pre-flight") {
		t.Fatalf("%+v", r)
	}
	if len(f.calls) != before {
		t.Fatal("easyrsa must not be run when pre-flight fails")
	}
}

func TestRevokeRepairsAStaleCRLForAnAlreadyRevokedCert(t *testing.T) {
	h, f := newTestHelper(t)
	ctx := context.Background()
	h.Handle(ctx, Request{Action: ActionIssue, CN: "alice"})
	f.crlStale = true
	h.Handle(ctx, Request{Action: ActionRevoke, CN: "alice"}) // revoked, CRL stale
	f.crlStale = false
	r := h.Handle(ctx, Request{Action: ActionRevoke, CN: "alice"})
	if !r.OK || !r.Already {
		t.Fatalf("a retry must refresh and confirm the CRL: %+v", r)
	}
}

func TestRefusesBadNamesServerCertsAndUnknownActions(t *testing.T) {
	h, _ := newTestHelper(t)
	ctx := context.Background()
	for _, cn := range []string{"../x", "a b", "", "a;rm -rf /", strings.Repeat("a", 200)} {
		for _, act := range []string{ActionIssue, ActionRevoke, ActionProfile} {
			if h.Handle(ctx, Request{Action: act, CN: cn, Host: "h.test", Port: 1}).OK {
				t.Errorf("%s %q must be refused", act, cn)
			}
		}
	}
	if h.Handle(ctx, Request{Action: "shell"}).OK {
		t.Error("unknown action must be refused")
	}
	if h.Handle(ctx, Request{Action: ActionRevoke, CN: "nobody"}).OK {
		t.Error("revoking something that does not exist must fail")
	}
}

func TestProfileContainsWhatTheServerRequiresAndRejectsBadHosts(t *testing.T) {
	h, _ := newTestHelper(t)
	ctx := context.Background()
	h.Handle(ctx, Request{Action: ActionIssue, CN: "alice"})
	conf := filepath.Join(t.TempDir(), "server.conf")
	os.WriteFile(filepath.Join(filepath.Dir(conf), "ta.key"), []byte("-----BEGIN OpenVPN Static key V1-----\nabc\n-----END OpenVPN Static key V1-----\n"), 0o600)
	os.WriteFile(conf, []byte("port 1194\ncipher AES-256-GCM\nauth SHA256\ntls-auth ta.key 0\n"), 0o600)
	h.Cfg.ServerConf = conf

	r := h.Handle(ctx, Request{Action: ActionProfile, CN: "alice", Host: "vpn.example.com", Port: 57890, Proto: "udp6"})
	if !r.OK {
		t.Fatal(r.Error)
	}
	for _, want := range []string{"remote vpn.example.com 57890", "proto udp\n", "cipher AES-256-GCM", "auth SHA256",
		"key-direction 1", "<tls-auth>", "<ca>", "<cert>", "<key>"} {
		if !strings.Contains(r.Profile, want) {
			t.Errorf("profile lacks %q", want)
		}
	}
	for _, host := range []string{"", "a b", "x;reboot", "http://x"} {
		if h.Handle(ctx, Request{Action: ActionProfile, CN: "alice", Host: host, Port: 1194}).OK {
			t.Errorf("host %q must be refused", host)
		}
	}
}

func TestIssueRefusesDuplicatesAndReportsFailures(t *testing.T) {
	h, f := newTestHelper(t)
	ctx := context.Background()
	if r := h.Handle(ctx, Request{Action: ActionIssue, CN: "alice"}); !r.OK || r.Serial == "" || r.Fingerprint == "" {
		t.Fatalf("%+v", r)
	}
	if h.Handle(ctx, Request{Action: ActionIssue, CN: "alice"}).OK {
		t.Fatal("duplicate")
	}
	f.failOn = "build-client-full"
	if h.Handle(ctx, Request{Action: ActionIssue, CN: "carol"}).OK {
		t.Fatal("an easyrsa failure must be reported")
	}
}

func TestStatusFlagsAnExpiringCRL(t *testing.T) {
	h, _ := newTestHelper(t)
	for _, c := range h.Status() {
		if !c.OK {
			t.Errorf("healthy setup reported a problem: %+v", c)
		}
	}
	os.Remove(h.Cfg.CRLPath)
	bad := false
	for _, c := range h.Status() {
		if c.Name == "crl_in_use" && !c.OK {
			bad = true
		}
	}
	if !bad {
		t.Error("a missing CRL must be reported")
	}
}

func TestLoadConfigFailsClosedWithoutPanelUID(t *testing.T) {
	p := filepath.Join(t.TempDir(), "h.conf")
	os.WriteFile(p, []byte("easyrsa_dir=/a\npki_dir=/b\ncrl_path=/c\nbackup_dir=/d\nsocket=/e\n"), 0o600)
	if _, err := LoadConfig(p); err == nil {
		t.Fatal("without panel_uid anyone could connect")
	}
	os.WriteFile(p, []byte("easyrsa_dir=/a\npki_dir=/b\ncrl_path=/c\nbackup_dir=/d\nsocket=/e\npanel_uid=998\n"), 0o600)
	if c, err := LoadConfig(p); err != nil || c.PanelUID != 998 {
		t.Fatal(err)
	}
}

func TestCRLAutoRefreshOnlyWhenExpiringAndKeepsRevocations(t *testing.T) {
	h, f := newTestHelper(t)
	ctx := context.Background()
	a := h.Handle(ctx, Request{Action: ActionIssue, CN: "alice"})
	h.Handle(ctx, Request{Action: ActionRevoke, CN: "alice"})

	// fresh CRL (180 days): nothing to do, easyrsa is not even run
	before := len(f.calls)
	did, _, err := h.RefreshIfDue(ctx, 45*24*time.Hour)
	if err != nil || did || len(f.calls) != before {
		t.Fatalf("a fresh CRL must be left alone: did=%v err=%v", did, err)
	}

	// replace the CRL in use with one that expires in 10 days
	short := &x509.RevocationList{Number: big.NewInt(99), ThisUpdate: time.Now().Add(-time.Hour),
		NextUpdate: time.Now().Add(10 * 24 * time.Hour), RevokedCertificateEntries: f.revoked}
	der, _ := x509.CreateRevocationList(rand.Reader, short, f.ca, f.caKey)
	os.WriteFile(h.Cfg.CRLPath, pem.EncodeToMemory(&pem.Block{Type: "X509 CRL", Bytes: der}), 0o644)

	did, notes, err := h.RefreshIfDue(ctx, 45*24*time.Hour)
	if err != nil || !did {
		t.Fatalf("an expiring CRL must be renewed: did=%v err=%v notes=%v", did, err, notes)
	}
	crl, _ := readCRL(h.Cfg.CRLPath)
	if time.Until(crl.NextUpdate) < 100*24*time.Hour {
		t.Error("the renewed CRL must be valid for long again")
	}
	if err := verifyCRL(h.pki("ca.crt"), h.Cfg.CRLPath, a.Serial, time.Now()); err != nil {
		t.Errorf("the renewed CRL must still list the revoked certificate: %v", err)
	}
}

func TestCRLAutoRefreshRepairsAMissingOrExpiredCRL(t *testing.T) {
	h, _ := newTestHelper(t)
	os.Remove(h.Cfg.CRLPath)
	if did, _, err := h.RefreshIfDue(context.Background(), 45*24*time.Hour); err != nil || !did {
		t.Fatalf("a missing CRL must be recreated: did=%v err=%v", did, err)
	}
}

func TestCRLAutoRefreshDoesNothingWhenThePKIIsBroken(t *testing.T) {
	h, f := newTestHelper(t)
	os.Remove(h.pki("private", "ca.key"))
	os.Remove(h.Cfg.CRLPath)
	before := len(f.calls)
	if _, _, err := h.RefreshIfDue(context.Background(), 45*24*time.Hour); err == nil || len(f.calls) != before {
		t.Fatal("must not run easyrsa when pre-flight fails")
	}
}
