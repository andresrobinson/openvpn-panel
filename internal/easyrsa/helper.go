package easyrsa

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/cptn73m0/openvpn-panel/internal/pki"
	"github.com/cptn73m0/openvpn-panel/internal/security"
)

// Config is read from a root-owned file; the web panel cannot change it.
type Config struct {
	EasyRSADir string // directory that contains the easyrsa script
	PKIDir     string // the PKI (contains ca.crt, index.txt, issued/, private/)
	CRLPath    string // the CRL file OpenVPN reads (crl-verify); may equal <PKIDir>/crl.pem
	ServerConf string // OpenVPN server config, only read to build client profiles
	PassFile   string // optional file holding the CA key passphrase
	BackupDir  string // where state is copied before each revocation
	SocketPath string
	PanelUID   int // the only user allowed to talk to the socket; -1 disables the check (tests)
}

// Runner executes a command (never through a shell).
type Runner func(ctx context.Context, env []string, dir, name string, args ...string) ([]byte, error)

func DefaultRunner(ctx context.Context, env []string, dir, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	cmd.Env = env
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	err := cmd.Run()
	return out.Bytes(), err
}

type Helper struct {
	Cfg Config
	Run Runner
	Now func() time.Time

	mu sync.Mutex // one change to the PKI at a time
}

func NewHelper(cfg Config) *Helper {
	return &Helper{Cfg: cfg, Run: DefaultRunner, Now: time.Now}
}

var hostRe = regexp.MustCompile(`^[A-Za-z0-9.\-]{1,253}$|^\[[0-9A-Fa-f:]{2,45}\]$`)

func (h *Helper) easyrsa() string { return filepath.Join(h.Cfg.EasyRSADir, "easyrsa") }
func (h *Helper) pki(p ...string) string {
	return filepath.Join(append([]string{h.Cfg.PKIDir}, p...)...)
}

func (h *Helper) env() []string {
	e := []string{
		"PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin",
		"HOME=" + h.Cfg.EasyRSADir,
		"EASYRSA_PKI=" + h.Cfg.PKIDir,
		"EASYRSA_BATCH=1",
		"LC_ALL=C",
	}
	if h.Cfg.PassFile != "" {
		e = append(e, "EASYRSA_PASSIN=file:"+h.Cfg.PassFile, "EASYRSA_PASSOUT=file:"+h.Cfg.PassFile)
	}
	return e
}

func (h *Helper) easy(ctx context.Context, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	out, err := h.Run(ctx, h.env(), h.Cfg.EasyRSADir, h.easyrsa(), append([]string{"--batch"}, args...)...)
	s := strings.TrimSpace(string(out))
	if len(s) > 2000 {
		s = s[len(s)-2000:]
	}
	if err != nil {
		return s, fmt.Errorf("easyrsa %s failed: %v: %s", args[0], err, s)
	}
	return s, nil
}

// Handle answers one request. It is the only entry point of the helper.
func (h *Helper) Handle(ctx context.Context, req Request) Response {
	h.mu.Lock()
	defer h.mu.Unlock()

	fail := func(err error) Response { return Response{OK: false, Error: err.Error()} }
	switch req.Action {
	case ActionStatus:
		r := Response{OK: true, Checks: h.Status()}
		if crl, err := readCRL(h.Cfg.CRLPath); err == nil {
			next := crl.NextUpdate
			r.CRLNext = &next
		}
		return r
	case ActionInventory:
		items, err := h.inventory()
		if err != nil {
			return fail(err)
		}
		return Response{OK: true, Inventory: items}
	case ActionIssue:
		if !security.ValidName(req.CN) {
			return fail(errors.New("invalid common name"))
		}
		return h.issue(ctx, req.CN)
	case ActionProfile:
		if !security.ValidName(req.CN) {
			return fail(errors.New("invalid common name"))
		}
		return h.profile(req)
	case ActionRevoke:
		if !security.ValidName(req.CN) {
			return fail(errors.New("invalid common name"))
		}
		return h.revoke(ctx, req.CN)
	case ActionRefresh:
		return h.refresh(ctx)
	}
	return fail(errors.New("unknown action"))
}

// ---- status ---------------------------------------------------------------------

// Status runs read-only checks and reports each one. Everything must be OK before the
// panel is allowed to use the helper.
func (h *Helper) Status() []Check {
	var cs []Check
	add := func(name string, ok bool, detail string) { cs = append(cs, Check{name, ok, detail}) }

	st, err := os.Stat(h.easyrsa())
	add("easyrsa", err == nil && !st.IsDir() && (runtime.GOOS == "windows" || st.Mode()&0o111 != 0), h.easyrsa())
	_, err = os.Stat(h.pki("ca.crt"))
	add("ca_cert", err == nil, h.pki("ca.crt"))
	key, err := os.ReadFile(h.pki("private", "ca.key"))
	add("ca_key_readable", err == nil, "readable by the helper only")
	if err == nil && bytes.Contains(key, []byte("ENCRYPTED")) {
		_, perr := os.Stat(h.Cfg.PassFile)
		add("ca_key_passphrase", h.Cfg.PassFile != "" && perr == nil, "the CA key is encrypted: a passphrase file is required")
	}
	_, err = os.Stat(h.pki("index.txt"))
	add("index", err == nil, h.pki("index.txt"))

	dir := filepath.Dir(h.Cfg.CRLPath)
	add("crl_dir_writable", writable(dir), dir)
	if c, err := readCRL(h.Cfg.CRLPath); err != nil {
		add("crl_in_use", false, err.Error())
	} else {
		left := time.Until(c.NextUpdate)
		add("crl_in_use", left > 0, fmt.Sprintf("%s, valid for %d more days", h.Cfg.CRLPath, int(left.Hours()/24)))
		if left > 0 && left < 14*24*time.Hour {
			add("crl_expiry", false, "the CRL expires in under 14 days; when it expires OpenVPN rejects every client. Run a CRL refresh.")
		}
	}
	if h.Cfg.BackupDir != "" {
		add("backup_dir", os.MkdirAll(h.Cfg.BackupDir, 0o700) == nil, h.Cfg.BackupDir)
	}
	return cs
}

func writable(dir string) bool {
	f, err := os.CreateTemp(dir, ".ovpn-panel-write-test-*")
	if err != nil {
		return false
	}
	name := f.Name()
	f.Close()
	os.Remove(name)
	return true
}

// ---- inventory ------------------------------------------------------------------

func (h *Helper) inventory() ([]InventoryItem, error) {
	entries, err := pki.ReadIndex(h.Cfg.PKIDir)
	if err != nil {
		return nil, err
	}
	out := make([]InventoryItem, 0, len(entries))
	for _, e := range entries {
		out = append(out, InventoryItem{Status: e.Status, Expires: e.Expires, RevokedAt: e.RevokedAt, SerialHex: e.SerialHex,
			CommonName: e.CommonName, Fingerprint: e.Fingerprint, IsServer: e.IsServer, IssuedAt: e.IssuedAt})
	}
	return out, nil
}

func (h *Helper) find(cn string) (pki.IndexEntry, bool, error) {
	entries, err := pki.ReadIndex(h.Cfg.PKIDir)
	if err != nil {
		return pki.IndexEntry{}, false, err
	}
	var found pki.IndexEntry
	ok := false
	for _, e := range entries {
		if e.CommonName == cn && (!ok || e.Status == "valid") {
			found, ok = e, true
		}
	}
	return found, ok, nil
}

// ---- issue ----------------------------------------------------------------------

func (h *Helper) issue(ctx context.Context, cn string) Response {
	if e, ok, err := h.find(cn); err != nil {
		return Response{Error: err.Error()}
	} else if ok {
		return Response{Error: fmt.Sprintf("a certificate named %q already exists (%s)", cn, e.Status)}
	}
	if _, err := h.easy(ctx, "build-client-full", cn, "nopass"); err != nil {
		return Response{Error: err.Error()}
	}
	e, ok, err := h.find(cn)
	if err != nil || !ok || e.Status != "valid" {
		return Response{Error: "the certificate was created but could not be found in the PKI index"}
	}
	return Response{OK: true, Serial: e.SerialHex, Fingerprint: e.Fingerprint, ExpiresAt: pki.FormatExpiry(e.Expires),
		Notes: []string{"issued " + cn}}
}

// ---- profile --------------------------------------------------------------------

func (h *Helper) profile(req Request) Response {
	e, ok, err := h.find(req.CN)
	if err != nil {
		return Response{Error: err.Error()}
	}
	if !ok || e.Status != "valid" {
		return Response{Error: "no valid certificate with that name"}
	}
	if !hostRe.MatchString(req.Host) {
		return Response{Error: "set the server host in Settings first (the address clients connect to)"}
	}
	if req.Port < 1 || req.Port > 65535 {
		return Response{Error: "invalid server port"}
	}
	proto := strings.TrimSuffix(strings.ToLower(req.Proto), "6")
	if proto == "" {
		proto = "udp"
	}
	if proto != "udp" && proto != "tcp" {
		return Response{Error: "protocol must be udp or tcp"}
	}
	read := func(rel ...string) (string, error) {
		b, err := os.ReadFile(h.pki(rel...))
		return string(b), err
	}
	ca, err1 := read("ca.crt")
	crt, err2 := read("issued", req.CN+".crt")
	key, err3 := read("private", req.CN+".key")
	if err1 != nil || err2 != nil {
		return Response{Error: "could not read the CA or the client certificate"}
	}
	if err3 != nil {
		return Response{Error: "the private key for this certificate is not on this server (it was issued elsewhere), so a profile cannot be built"}
	}

	sc := parseServerConf(h.Cfg.ServerConf)
	var b strings.Builder
	fmt.Fprintf(&b, "client\ndev tun\nproto %s\nremote %s %d\nresolv-retry infinite\nnobind\npersist-key\npersist-tun\nremote-cert-tls server\nverb 3\n",
		proto, req.Host, req.Port)
	for _, k := range []string{"cipher", "data-ciphers", "auth", "compress", "comp-lzo"} {
		if v, ok := sc.opts[k]; ok && safeOpt(v) {
			fmt.Fprintf(&b, "%s %s\n", k, v)
		}
	}
	if sc.keyDirection != "" {
		fmt.Fprintf(&b, "key-direction %s\n", sc.keyDirection)
	}
	fmt.Fprintf(&b, "<ca>\n%s</ca>\n<cert>\n%s</cert>\n<key>\n%s</key>\n", ensureNL(ca), ensureNL(certOnly(crt)), ensureNL(key))
	if sc.tlsTag != "" {
		fmt.Fprintf(&b, "<%s>\n%s</%s>\n", sc.tlsTag, ensureNL(sc.tlsKey), sc.tlsTag)
	}
	return Response{OK: true, Profile: b.String(), Serial: e.SerialHex}
}

func ensureNL(s string) string {
	if !strings.HasSuffix(s, "\n") {
		return s + "\n"
	}
	return s
}

// certOnly drops the human-readable text Easy-RSA/OpenSSL put before the PEM block.
func certOnly(s string) string {
	if i := strings.Index(s, "-----BEGIN CERTIFICATE-----"); i >= 0 {
		return s[i:]
	}
	return s
}

func safeOpt(v string) bool { return regexp.MustCompile(`^[A-Za-z0-9:_\- ]{1,100}$`).MatchString(v) }

type serverConf struct {
	opts         map[string]string
	tlsTag       string // tls-crypt or tls-auth
	tlsKey       string
	keyDirection string
}

// parseServerConf reads only what a client profile must mirror. Unreadable or missing
// config just means those lines are left out.
func parseServerConf(path string) serverConf {
	sc := serverConf{opts: map[string]string{}}
	data, err := os.ReadFile(path)
	if err != nil {
		return sc
	}
	dir := filepath.Dir(path)
	text := string(data)
	serverDir := ""
	for _, tag := range []string{"tls-crypt", "tls-auth"} {
		if i, j := strings.Index(text, "<"+tag+">"), strings.Index(text, "</"+tag+">"); i >= 0 && j > i {
			sc.tlsTag, sc.tlsKey = tag, strings.TrimSpace(text[i+len(tag)+2:j])+"\n"
		}
	}
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || line[0] == '#' || line[0] == ';' || line[0] == '<' {
			continue
		}
		f := strings.Fields(line)
		key, rest := f[0], strings.Join(f[1:], " ")
		switch key {
		case "cipher", "data-ciphers", "auth", "compress", "comp-lzo":
			sc.opts[key] = rest
		case "tls-crypt", "tls-auth":
			if sc.tlsTag == "" && len(f) >= 2 {
				p := f[1]
				if !filepath.IsAbs(p) {
					p = filepath.Join(dir, p)
				}
				if b, err := os.ReadFile(p); err == nil {
					sc.tlsTag, sc.tlsKey = key, string(b)
					if key == "tls-auth" && len(f) >= 3 {
						serverDir = f[2]
					}
				}
			}
		case "key-direction":
			if len(f) >= 2 {
				serverDir = f[1]
			}
		}
	}
	// the client must use the opposite direction from the server
	switch serverDir {
	case "0":
		sc.keyDirection = "1"
	case "1":
		sc.keyDirection = "0"
	}
	return sc
}

// ---- revoke ---------------------------------------------------------------------

func (h *Helper) revoke(ctx context.Context, cn string) Response {
	var notes []string
	say := func(f string, a ...any) { notes = append(notes, fmt.Sprintf(f, a...)) }
	failN := func(err error) Response { return Response{Error: err.Error(), Notes: notes} }

	e, ok, err := h.find(cn)
	if err != nil {
		return failN(err)
	}
	if !ok {
		return failN(fmt.Errorf("no certificate named %q in the PKI", cn))
	}
	if e.IsServer {
		return failN(errors.New("refusing to revoke a server certificate from the panel: that would stop OpenVPN accepting its own identity"))
	}
	serial := e.SerialHex
	already := e.Status == "revoked"

	// 1. everything that can fail without changing anything, before changing anything
	for _, c := range h.Status() {
		if !c.OK && c.Name != "crl_expiry" {
			return failN(fmt.Errorf("not revoking: pre-flight check %s failed: %s", c.Name, c.Detail))
		}
	}
	say("pre-flight checks passed")

	if !already {
		// 2. back up the CA state so a person can restore it by hand
		dir, err := h.backup()
		if err != nil {
			return failN(fmt.Errorf("not revoking: could not back up the PKI state: %w", err))
		}
		say("backed up PKI state to %s", dir)

		// 3. revoke in the official source (Easy-RSA's index.txt)
		if _, err := h.easy(ctx, "revoke", cn); err != nil {
			return failN(fmt.Errorf("%v (state backup: %s)", err, dir))
		}
		say("revoked %s (serial %s) in the PKI", cn, serial)
	} else {
		say("%s was already revoked in the PKI; making sure the CRL in use reflects it", cn)
	}

	// 4. regenerate and distribute the CRL OpenVPN actually reads, then confirm it
	more, err := h.publishCRL(ctx, serial)
	notes = append(notes, more...)
	if err != nil {
		return Response{Error: "the certificate IS revoked in the PKI, but " + err.Error() +
			" Fix the problem and run a CRL refresh; until then OpenVPN still accepts this certificate.", Notes: notes, Serial: serial}
	}
	return Response{OK: true, Serial: serial, Already: already, Notes: notes}
}

// RefreshIfDue regenerates and republishes the CRL when the one OpenVPN reads expires within
// `within` (or cannot be read at all). OpenVPN rejects every client once its CRL expires, so
// this keeps the CRL from lapsing silently. It reports whether it refreshed.
func (h *Helper) RefreshIfDue(ctx context.Context, within time.Duration) (bool, []string, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if crl, err := readCRL(h.Cfg.CRLPath); err == nil && crl.NextUpdate.Sub(h.Now()) > within {
		return false, nil, nil
	}
	for _, c := range h.Status() {
		if !c.OK && !strings.HasPrefix(c.Name, "crl_") {
			return false, nil, fmt.Errorf("not refreshing the CRL: check %s failed: %s", c.Name, c.Detail)
		}
	}
	notes := []string{}
	if dir, err := h.backup(); err == nil {
		notes = append(notes, "backed up PKI state to "+dir)
	}
	more, err := h.publishCRL(ctx, "")
	return err == nil, append(notes, more...), err
}

// Maintain keeps the CRL fresh until ctx ends: it checks shortly after start and then every
// `every`, refreshing when the CRL in use has less than `within` left.
func (h *Helper) Maintain(ctx context.Context, every, within time.Duration, logf func(string, ...any)) {
	check := func() {
		did, notes, err := h.RefreshIfDue(ctx, within)
		switch {
		case err != nil:
			logf("crl auto-refresh FAILED: %v", err)
		case did:
			logf("crl auto-refresh: %s", strings.Join(notes, "; "))
		}
	}
	select {
	case <-time.After(time.Minute):
	case <-ctx.Done():
		return
	}
	check()
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-t.C:
			check()
		case <-ctx.Done():
			return
		}
	}
}

func (h *Helper) refresh(ctx context.Context) Response {
	more, err := h.publishCRL(ctx, "")
	if err != nil {
		return Response{Error: err.Error(), Notes: more}
	}
	return Response{OK: true, Notes: more}
}

// publishCRL generates the CRL from the PKI, puts it where OpenVPN reads it, and then
// reads that file back to confirm the serial is listed and the CRL is current.
func (h *Helper) publishCRL(ctx context.Context, wantSerial string) ([]string, error) {
	var notes []string
	if _, err := h.easy(ctx, "gen-crl"); err != nil {
		return notes, fmt.Errorf("the CRL could not be regenerated: %v.", err)
	}
	notes = append(notes, "regenerated the CRL")
	src := h.pki("crl.pem")
	if !sameFile(src, h.Cfg.CRLPath) {
		if err := replaceFile(src, h.Cfg.CRLPath); err != nil {
			return notes, fmt.Errorf("the new CRL could not be written to %s: %v.", h.Cfg.CRLPath, err)
		}
		notes = append(notes, "copied the CRL to "+h.Cfg.CRLPath)
	}
	if err := verifyCRL(h.pki("ca.crt"), h.Cfg.CRLPath, wantSerial, h.Now()); err != nil {
		return notes, fmt.Errorf("the CRL in use failed verification: %v.", err)
	}
	if wantSerial != "" {
		notes = append(notes, "confirmed: the CRL in use lists serial "+wantSerial+" and is signed by the CA")
	} else {
		notes = append(notes, "confirmed: the CRL in use is signed by the CA and current")
	}
	return notes, nil
}

func (h *Helper) backup() (string, error) {
	if h.Cfg.BackupDir == "" {
		return "", errors.New("no backup directory configured")
	}
	dir := filepath.Join(h.Cfg.BackupDir, h.Now().UTC().Format("20060102-150405"))
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	files := []string{h.pki("index.txt"), h.pki("index.txt.attr"), h.pki("serial"), h.pki("crlnumber"), h.pki("crl.pem"), h.Cfg.CRLPath}
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			continue // optional files (attr, crlnumber) may not exist
		}
		name := strings.NewReplacer("/", "_", "\\", "_", ":", "_").Replace(strings.TrimPrefix(f, "/"))
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o600); err != nil {
			return "", err
		}
	}
	return dir, nil
}

// ---- CRL helpers ----------------------------------------------------------------

func readCRL(path string) (*x509.RevocationList, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	block, _ := pem.Decode(data)
	if block == nil {
		return nil, errors.New("not a PEM CRL: " + path)
	}
	return x509.ParseRevocationList(block.Bytes)
}

// verifyCRL checks the file OpenVPN reads: signed by this PKI's CA, not expired, and (when
// a serial is given) that serial is listed.
func verifyCRL(caPath, crlPath, wantSerial string, now time.Time) error {
	caPEM, err := os.ReadFile(caPath)
	if err != nil {
		return err
	}
	block, _ := pem.Decode(caPEM)
	if block == nil {
		return errors.New("unreadable CA certificate")
	}
	ca, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return err
	}
	crl, err := readCRL(crlPath)
	if err != nil {
		return err
	}
	if err := crl.CheckSignatureFrom(ca); err != nil {
		return fmt.Errorf("signature does not verify against the CA: %w", err)
	}
	if !crl.NextUpdate.After(now) {
		return errors.New("the CRL is already expired")
	}
	if wantSerial == "" {
		return nil
	}
	want, ok := new(big.Int).SetString(strings.TrimSpace(wantSerial), 16)
	if !ok {
		return errors.New("bad serial")
	}
	for _, e := range crl.RevokedCertificateEntries {
		if e.SerialNumber.Cmp(want) == 0 {
			return nil
		}
	}
	return fmt.Errorf("serial %s is not listed", wantSerial)
}

func sameFile(a, b string) bool {
	ia, err1 := os.Stat(a)
	ib, err2 := os.Stat(b)
	return err1 == nil && err2 == nil && os.SameFile(ia, ib)
}

// replaceFile atomically replaces dst with src's content, keeping dst's permissions and
// owner so OpenVPN can still read it.
func replaceFile(src, dst string) error {
	data, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	mode := os.FileMode(0o644)
	old, oerr := os.Stat(dst)
	if oerr == nil {
		mode = old.Mode().Perm()
	}
	tmp, err := os.CreateTemp(filepath.Dir(dst), ".crl-new-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	cleanup := func() { os.Remove(name) }
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		cleanup()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		cleanup()
		return err
	}
	tmp.Close()
	if err := os.Chmod(name, mode); err != nil {
		cleanup()
		return err
	}
	if oerr == nil {
		copyOwner(old, name)
	}
	if err := os.Rename(name, dst); err != nil {
		cleanup()
		return err
	}
	return nil
}

// Fingerprint is exported for tests.
func Fingerprint(der []byte) string {
	s := sha256.Sum256(der)
	return hex.EncodeToString(s[:])
}
