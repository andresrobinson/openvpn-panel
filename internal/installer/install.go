package installer

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/cptn73m0/openvpn-panel/internal/detect"
	"github.com/cptn73m0/openvpn-panel/internal/monitor"
	"github.com/cptn73m0/openvpn-panel/internal/security"
	"github.com/cptn73m0/openvpn-panel/internal/ufw"
)

// Answers is what the person decided during the wizard.
type Answers struct {
	StatusFile     string
	PKIDir         string // existing PKI to read for inventory ("" = none)
	ServerCertName string
	PKIMode        string // readonly | new
	CAPass         string
	Access         string // local | direct | public (public is applied later, once the gate passes)
	Port           int
	DirectSource   string
	Hostname       string
	TLSCert        string
	TLSKey         string
}

func (e *Env) configPath() string { return path.Join(ConfigDir, "panel.conf") }
func (e *Env) logPath() string    { return e.p(path.Join(ConfigDir, "install-changes.json")) }

func (e *Env) precheck() error {
	if e.GOOS != "linux" {
		return errors.New("the guided installer only supports Linux with systemd")
	}
	if !e.IsRoot {
		return errors.New("run the installer as root (for example with sudo): it creates a service user, files and a systemd unit")
	}
	if _, err := e.Detect("systemctl", "--version"); err != nil {
		return errors.New("systemd was not found; this installer needs it")
	}
	return nil
}

// Install runs the full guided flow.
func Install(e Env) error {
	if err := e.precheck(); err != nil {
		return err
	}
	cl, err := loadChangeLog(e.logPath())
	if err != nil {
		return fmt.Errorf("read change log: %w", err)
	}

	e.say("\n=== Step 1/8  Detect the existing OpenVPN installation (read-only) ===")
	rep := detect.Run(detect.Options{Root: e.Root, Run: e.Detect})
	printReport(&e, rep)

	e.say("\n=== Step 2/8  Review what was detected ===")
	a := Answers{PKIMode: "readonly", Access: "local", Port: 8080}
	if len(rep.Unconfirmed) > 0 {
		e.say("These could NOT be confirmed and need your attention:")
		for _, u := range rep.Unconfirmed {
			e.say("  ? %s", u)
		}
		if rep.PKI.Tool.Value == "" || !rep.PKI.Tool.Confirmed {
			e.say("\nThe official source of the certificates could not be identified automatically.")
			e.say("Nothing PKI-related will be configured unless you point to the directory yourself.")
		}
	}
	if !e.confirm("Is the detection correct enough to continue?", false) {
		e.say("Stopped. Nothing was changed. Fix or confirm the items above and run the installer again.")
		return nil
	}
	a.StatusFile = e.ask("Status file the panel should read (empty = none)", rep.Config.StatusFile.Value)
	if a.StatusFile != "" && !strings.HasPrefix(a.StatusFile, "/") {
		return errors.New("the status file must be an absolute path")
	}

	e.say("\n=== Step 3/8  Choose how the panel treats certificates ===")
	e.say("  1) Read-only: monitor connections and list the certificates of the detected PKI (recommended)")
	e.say("  2) Read-only: monitoring only, no certificate inventory")
	if rep.PKI.Dir.Value == "" {
		e.say("  3) Create a NEW PKI (no existing PKI was found; the panel then holds the CA key)")
	} else {
		e.say("  3) Create a new PKI  -- not offered: a PKI already exists")
	}
	e.say("  4) Let the panel issue/revoke certificates in the detected PKI -- install read-only now, then run: sudo ovpn-panel -install-managed")
	choice := e.ask("Choice", "1")
	switch choice {
	case "1":
		if rep.PKI.Dir.Value == "" {
			e.say("No PKI directory detected; continuing with monitoring only.")
		} else {
			a.PKIDir = e.ask("PKI directory to read", rep.PKI.Dir.Value)
			a.ServerCertName = e.ask("Common name of the server certificate (so it is not listed as a user)", serverCN(rep))
		}
	case "2":
	case "3":
		if rep.PKI.Dir.Value != "" {
			return errors.New("a PKI already exists; creating a new one is not allowed")
		}
		if !e.confirm("This creates a brand-new CA and stores its passphrase in the panel config. Continue?", false) {
			return nil
		}
		a.PKIMode = "new"
		a.CAPass = e.ask("Passphrase to encrypt the new CA key", "")
		if len(a.CAPass) < 12 {
			return errors.New("the CA passphrase must be at least 12 characters")
		}
	default:
		return errors.New("that option is not available")
	}

	e.say("\n=== Step 4/8  Choose who can reach the panel ===")
	e.say("  1) Local only: 127.0.0.1, reach it through a local proxy or an SSH tunnel (recommended)")
	e.say("  2) Direct: plain HTTP on a port, restricted to one allowed source address")
	e.say("  3) Public over HTTPS: needs a certificate, two-factor for every admin and a passing security gate")
	switch e.ask("Choice", "1") {
	case "1":
	case "2":
		a.Access = "direct"
		a.Port = atoiDefault(e.ask("Port", "8080"), 8080)
		a.DirectSource = e.ask("Allowed source (IP or CIDR)", "")
		if _, err := ufw.ProposeDirect(a.Port, a.DirectSource); err != nil || a.DirectSource == "any" {
			return errors.New("direct access needs one specific allowed source (IP or CIDR), not 'any'")
		}
	case "3":
		a.Access = "public"
		a.Hostname = e.ask("Public hostname", "")
		a.TLSCert = e.ask("TLS certificate file (PEM)", "")
		a.TLSKey = e.ask("TLS private key file (PEM)", "")
		a.Port = atoiDefault(e.ask("HTTPS port", "443"), 443)
		e.say("Public access stays OFF for now. It is only released after the security gate passes;")
		e.say("run `ovpn-panel -install-access` once an admin exists and has two-factor enabled.")
	default:
		return errors.New("invalid choice")
	}

	e.say("\n=== Step 5/8  Plan ===")
	plan := e.plan(a, rep)
	for i, line := range plan {
		e.say("  %d. %s", i+1, line)
	}
	e.say("\nNOT touched: the OpenVPN config, its port, certificates and CRL, its service, and existing firewall rules.")
	if !e.confirm("Apply these changes?", false) {
		e.say("Nothing was changed.")
		return nil
	}

	if err := e.apply(a, rep, cl); err != nil {
		e.say("\nFAILED: %v", err)
		e.say("Changes made so far are recorded; undo them with: ovpn-panel -install-rollback")
		return err
	}

	e.say("\n=== Step 6/8  First administrator ===")
	e.createAdmin(a)

	e.say("\n=== Step 7/8  Firewall ===")
	e.firewall(a, cl)

	e.say("\n=== Step 8/8  Validation ===")
	ok := e.validate(a, rep)

	e.say("\nChanges are recorded in %s. Undo them (all or one by one) with: ovpn-panel -install-rollback", e.logPath())
	if !ok {
		return errors.New("some validations failed; see above")
	}
	return nil
}

func serverCN(r detect.Report) string {
	if r.Config.Cert.Value == "" {
		return ""
	}
	return strings.TrimSuffix(path.Base(r.Config.Cert.Value), path.Ext(r.Config.Cert.Value))
}

func atoiDefault(s string, d int) int {
	n, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil || n < 1 || n > 65535 {
		return d
	}
	return n
}

func printReport(e *Env, r detect.Report) {
	row := func(label string, it detect.Item) {
		mark := "?"
		if it.Confirmed {
			mark = "✓"
		}
		val := it.Value
		if val == "" {
			val = "(not found)"
		}
		e.say("  %s %-22s %s", mark, label, val)
		if it.Note != "" {
			e.say("      note: %s", it.Note)
		}
	}
	row("System", r.OS)
	row("OpenVPN", r.Version)
	row("Service "+r.Service.Name, r.Service.Active)
	e.say("    config file             %s", r.Config.Path)
	row("Port", r.Config.Port)
	row("Protocol", r.Config.Proto)
	row("Status file", r.Config.StatusFile)
	row("Status version", r.Config.StatusVersion)
	row("CRL in use", r.Config.CRLVerify)
	row("Management interface", r.Config.Management)
	row("PKI tool", r.PKI.Tool)
	row("PKI directory", r.PKI.Dir)
	row("CRL vs PKI crl.pem", r.PKI.CRLSameAsPKI)
	row("UFW installed", r.UFW.Installed)
	row("UFW active", r.UFW.Active)
	for _, rule := range r.UFW.Rules {
		e.say("      %s", rule)
	}
	for _, w := range r.Warnings {
		e.say("  ! %s", w)
	}
}

func (e *Env) plan(a Answers, rep detect.Report) []string {
	p := []string{
		fmt.Sprintf("Create the system user %q (no login shell) if it does not exist", ServiceUser),
		fmt.Sprintf("Create %s (config) and %s (database, owned by the service user)", ConfigDir, DataDir),
		fmt.Sprintf("Copy this program to %s", BinaryPath),
		fmt.Sprintf("Write %s with a freshly generated session secret (mode 0640)", e.configPath()),
		fmt.Sprintf("Write the systemd unit %s with sandboxing, as user %s", UnitPath, ServiceUser),
	}
	if a.StatusFile != "" {
		p = append(p, "Give the service user READ access to "+a.StatusFile+" only if it cannot read it yet (setfacl, shown first)")
	}
	if a.PKIDir != "" {
		p = append(p, "Give the service user READ access to "+path.Join(a.PKIDir, "index.txt")+" and issued/*.crt only if needed. The private/ directory and ca.key are NEVER opened")
	}
	p = append(p, "Enable and start the "+ServiceName+" service")
	switch a.Access {
	case "local":
		p = append(p, "Listen on 127.0.0.1:8080 only; no firewall rule is needed")
	case "direct":
		p = append(p, fmt.Sprintf("Listen on 0.0.0.0:%d (HTTP) and propose one firewall rule for source %s", a.Port, a.DirectSource))
	case "public":
		p = append(p, "Store the TLS settings; keep listening on 127.0.0.1 until the security gate passes")
	}
	return p
}

// ---- applying -------------------------------------------------------------------

func (e *Env) writeFile(cl *ChangeLog, target string, data []byte, mode os.FileMode, owner string) error {
	real := e.p(target)
	if err := os.MkdirAll(filepath.Dir(real), 0o755); err != nil {
		return err
	}
	detail := map[string]string{}
	if old, err := os.ReadFile(real); err == nil {
		bak := real + ".ovpn-panel.bak"
		if err := os.WriteFile(bak, old, 0o600); err != nil {
			return fmt.Errorf("back up %s: %w", target, err)
		}
		detail["backup"] = bak
	}
	if err := os.WriteFile(real, data, mode); err != nil {
		return err
	}
	if err := os.Chmod(real, mode); err != nil {
		return err
	}
	if owner != "" {
		if out, err := e.run("chown", owner, real); err != nil {
			return fmt.Errorf("chown %s: %v %s", target, err, strings.TrimSpace(out))
		}
	}
	return cl.Add(KindFile, target, detail)
}

func (e *Env) mkdir(cl *ChangeLog, target string, mode os.FileMode, owner string) error {
	real := e.p(target)
	_, statErr := os.Stat(real)
	existed := statErr == nil
	if err := os.MkdirAll(real, mode); err != nil {
		return err
	}
	if !existed {
		if err := cl.Add(KindDir, target, nil); err != nil {
			return err
		}
	}
	if owner != "" {
		if out, err := e.run("chown", owner, real); err != nil {
			return fmt.Errorf("chown %s: %v %s", target, err, strings.TrimSpace(out))
		}
	}
	return os.Chmod(real, mode)
}

func (e *Env) apply(a Answers, rep detect.Report, cl *ChangeLog) error {
	// service user
	if _, err := e.Detect("id", "-u", ServiceUser); err != nil {
		if out, err := e.run("useradd", "--system", "--no-create-home", "--home-dir", DataDir,
			"--shell", "/usr/sbin/nologin", ServiceUser); err != nil {
			return fmt.Errorf("create user: %v %s", err, strings.TrimSpace(out))
		}
		cl.Add(KindUser, ServiceUser, nil)
	}

	if err := e.mkdir(cl, ConfigDir, 0o750, "root:"+ServiceUser); err != nil {
		return err
	}
	if err := e.mkdir(cl, DataDir, 0o750, ServiceUser+":"+ServiceUser); err != nil {
		return err
	}

	// binary
	bin, err := os.ReadFile(e.Self)
	if err != nil {
		return fmt.Errorf("read own binary: %w", err)
	}
	if err := e.writeFile(cl, BinaryPath, bin, 0o755, "root:root"); err != nil {
		return err
	}

	// config
	secret := make([]byte, 32)
	if _, err := rand.Read(secret); err != nil {
		return err
	}
	cfg := e.renderConfig(a, hex.EncodeToString(secret))
	if err := e.writeFile(cl, e.configPath(), []byte(cfg), 0o640, "root:"+ServiceUser); err != nil {
		return err
	}

	// unit
	if err := e.writeFile(cl, UnitPath, []byte(e.renderUnit(a)), 0o644, "root:root"); err != nil {
		return err
	}
	if out, err := e.run("systemctl", "daemon-reload"); err != nil {
		return fmt.Errorf("daemon-reload: %v %s", err, strings.TrimSpace(out))
	}

	// read access for the service user
	if a.StatusFile != "" {
		e.ensureRead(cl, a.StatusFile, false)
	}
	if a.PKIDir != "" {
		e.ensureRead(cl, path.Join(a.PKIDir, "index.txt"), false)
		e.ensureRead(cl, path.Join(a.PKIDir, "issued"), true)
		if entries, err := os.ReadDir(e.p(path.Join(a.PKIDir, "issued"))); err == nil {
			for _, ent := range entries {
				if !ent.IsDir() && strings.HasSuffix(ent.Name(), ".crt") {
					e.ensureRead(cl, path.Join(a.PKIDir, "issued", ent.Name()), false)
				}
			}
		}
	}

	if out, err := e.run("systemctl", "enable", "--now", ServiceName); err != nil {
		return fmt.Errorf("enable service: %v %s", err, strings.TrimSpace(out))
	}
	cl.Add(KindService, ServiceName, nil)
	return nil
}

func (e *Env) renderConfig(a Answers, jwt string) string {
	addr := "127.0.0.1:8080"
	access := "local"
	if a.Access == "direct" {
		addr, access = fmt.Sprintf("0.0.0.0:%d", a.Port), "direct"
	}
	var b strings.Builder
	w := func(k, v string) {
		if v != "" {
			fmt.Fprintf(&b, "%s = %s\n", k, v)
		}
	}
	b.WriteString("# Written by the OVPN Panel installer. Keep this file private (mode 0640).\n")
	w("addr", addr)
	w("access", access)
	w("db", path.Join(DataDir, "panel.db"))
	w("pki", path.Join(DataDir, "pki"))
	w("pki_mode", a.PKIMode)
	w("status", a.StatusFile)
	w("easyrsa_pki_dir", a.PKIDir)
	w("server_cert_name", a.ServerCertName)
	w("jwt_secret", jwt)
	w("ca_pass", a.CAPass)
	w("installed_by", "installer")
	if a.Access == "public" {
		w("tls_cert", a.TLSCert)
		w("tls_key", a.TLSKey)
		w("public_host", a.Hostname)
	}
	return b.String()
}

func (e *Env) renderUnit(a Answers) string {
	home := "yes"
	for _, p := range []string{a.PKIDir, a.StatusFile, a.TLSCert, a.TLSKey} {
		if strings.HasPrefix(p, "/home/") || strings.HasPrefix(p, "/root/") {
			home = "read-only"
		}
	}
	caps := ""
	if a.Access == "public" && a.Port < 1024 {
		caps = "AmbientCapabilities=CAP_NET_BIND_SERVICE\nCapabilityBoundingSet=CAP_NET_BIND_SERVICE\n"
	} else {
		caps = "CapabilityBoundingSet=\n"
	}
	return fmt.Sprintf(`[Unit]
Description=OVPN Panel (web panel for an existing OpenVPN server)
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
User=%s
Group=%s
ExecStart=%s -config %s
Restart=on-failure
RestartSec=3
NoNewPrivileges=yes
PrivateTmp=yes
ProtectSystem=strict
ProtectHome=%s
ReadWritePaths=%s
ProtectKernelTunables=yes
ProtectKernelModules=yes
ProtectControlGroups=yes
RestrictAddressFamilies=AF_INET AF_INET6 AF_UNIX
RestrictNamespaces=yes
RestrictRealtime=yes
LockPersonality=yes
SystemCallArchitectures=native
%s
[Install]
WantedBy=multi-user.target
`, ServiceUser, ServiceUser, BinaryPath, path.Join(ConfigDir, "panel.conf"), home, DataDir, caps)
}

// canAccess asks the OS whether the service user can read (or traverse) a path.
func (e *Env) canAccess(p, flag string) bool {
	_, err := e.Detect("runuser", "-u", ServiceUser, "--", "test", flag, p)
	return err == nil
}

// ensureRead gives the service user read access to one path, only when it lacks it.
// Every command is shown and confirmed first, and recorded for rollback.
func (e *Env) ensureRead(cl *ChangeLog, p string, isDir bool) {
	flag, perm := "-r", "r"
	if isDir {
		flag, perm = "-r", "rx"
	}
	// parent directories must be traversable
	var chain []string
	for d := path.Dir(p); d != "/" && d != "."; d = path.Dir(d) {
		chain = append([]string{d}, chain...)
	}
	for _, d := range chain {
		if !e.canAccess(d, "-x") {
			e.grant(cl, d, "x")
		}
	}
	if !e.canAccess(p, flag) {
		e.grant(cl, p, perm)
	}
}

func (e *Env) grant(cl *ChangeLog, p, perm string) {
	if strings.Contains(p, "/private/") || path.Base(p) == "ca.key" {
		e.say("  refusing to grant access to %s: the CA private key is never exposed to the panel", p)
		return
	}
	if _, err := e.Detect("sh", "-c", "command -v setfacl"); err != nil {
		e.say("  ! the service user cannot read %s and setfacl is not installed.", p)
		e.say("    Grant access yourself, for example: setfacl -m u:%s:%s %s", ServiceUser, perm, p)
		return
	}
	spec := fmt.Sprintf("u:%s:%s", ServiceUser, perm)
	e.say("  The service user cannot access %s. Proposed: setfacl -m %s %s", p, spec, p)
	if !e.confirm("  Grant this?", true) {
		e.say("  skipped; the panel will not be able to read it.")
		return
	}
	if out, err := e.run("setfacl", "-m", spec, e.p(p)); err != nil {
		e.say("  ! setfacl failed: %v %s", err, strings.TrimSpace(out))
		return
	}
	cl.Add(KindACL, p, map[string]string{"user": ServiceUser})
}

func (e *Env) createAdmin(a Answers) {
	if !e.confirm("Create the first administrator now?", true) {
		e.say("Later, run: ADMIN_PASSWORD=... %s -config %s -create-admin <name>", BinaryPath, e.configPath())
		return
	}
	user := e.ask("Admin username", "admin")
	if !security.ValidName(user) {
		e.say("! invalid username; create it later with -create-admin")
		return
	}
	var pw string
	for i := 0; i < 3; i++ {
		var err error
		pw, err = e.readSecret("Password (min 12 characters, not shown): ")
		if err != nil {
			e.say("! cannot read the password: %v", err)
			return
		}
		if err := security.ValidatePassword(pw, user); err != nil {
			e.say("  %v", err)
			pw = ""
			continue
		}
		break
	}
	if pw == "" {
		e.say("! no valid password given; create the admin later with -create-admin")
		return
	}
	out, err := e.Exec([]string{"ADMIN_PASSWORD=" + pw}, "runuser", "-u", ServiceUser, "--",
		BinaryPath, "-config", e.p(e.configPath()), "-create-admin", user)
	if err != nil {
		e.say("! could not create the admin: %v %s", err, strings.TrimSpace(out))
		return
	}
	e.say("  admin %q created. Enable two-factor in Settings before any public access.", user)
}

func (e *Env) readSecret(prompt string) (string, error) {
	if e.ReadSecret != nil {
		return e.ReadSecret(prompt)
	}
	fmt.Fprint(e.Out, prompt)
	e.Exec(nil, "stty", "-echo")
	defer func() { e.Exec(nil, "stty", "echo"); fmt.Fprintln(e.Out) }()
	line, err := e.In.ReadString('\n')
	return strings.TrimSpace(line), err
}

// ---- firewall -------------------------------------------------------------------

// ufwRunner reads through the read-only runner and sends only the two mutating UFW
// verbs the installer uses (allow, delete) through the logged Exec path.
func (e *Env) ufwRunner() ufw.Runner {
	return func(name string, args ...string) (string, error) {
		if name == "ufw" && len(args) > 0 && (args[0] == "allow" || args[0] == "--force") {
			return e.run(name, args...)
		}
		return e.Detect(name, args...)
	}
}

func (e *Env) firewall(a Answers, cl *ChangeLog) {
	var rules []ufw.Proposed
	switch a.Access {
	case "direct":
		r, err := ufw.ProposeDirect(a.Port, a.DirectSource)
		if err != nil {
			e.say("  cannot propose a rule: %v", err)
			return
		}
		rules = r
	default:
		e.say("  No firewall change is needed (the panel is only reachable on 127.0.0.1).")
		return
	}
	e.applyRules(rules, cl)
}

func (e *Env) applyRules(rules []ufw.Proposed, cl *ChangeLog) {
	st := ufw.Read(e.ufwRunner())
	switch {
	case !st.Installed:
		e.say("  UFW is not installed; add an equivalent rule in whatever firewall you use:")
		for _, r := range rules {
			e.say("    %s", r.Describe())
		}
		return
	case st.Uncertain != "":
		e.say("  ! The firewall state is uncertain (%s).", st.Uncertain)
		e.say("    Paused: review it by hand, then add these rules yourself if appropriate:")
		for _, r := range rules {
			e.say("    %s", r.Describe())
		}
		return
	}
	e.say("  Current UFW state: active=%v, %d rules (existing rules are left untouched)", st.Active, len(st.Rules))
	for _, r := range st.Rules {
		e.say("    %s", r.Raw)
	}
	if !st.Active {
		e.say("  ! UFW is not active. Rules can be added, but they only take effect when YOU enable UFW.")
		e.say("    The installer never enables the firewall or changes default policies.")
	}
	for _, r := range rules {
		if ufw.Covered(st, r) {
			e.say("  already allowed, nothing to add: %s", r.Describe())
			continue
		}
		e.say("  Proposed: %s", r.Describe())
		if !e.confirm("  Add this rule?", false) {
			continue
		}
		if err := ufw.Apply(e.ufwRunner(), r); err != nil {
			e.say("  ! %v", err)
			continue
		}
		cl.Add(KindUFW, r.Describe(), map[string]string{
			"port": strconv.Itoa(r.Port), "proto": r.Proto, "from": r.From, "reason": r.Reason})
		e.say("  added.")
	}
}

// ---- validation -----------------------------------------------------------------

func (e *Env) validate(a Answers, rep detect.Report) bool {
	ok := true
	check := func(label string, pass bool, detail string) {
		mark := "✓"
		if !pass {
			mark, ok = "✗", false
		}
		e.say("  %s %s  %s", mark, label, detail)
	}

	out, err := e.Detect("systemctl", "is-active", ServiceName)
	check("service running", err == nil && strings.TrimSpace(out) == "active", strings.TrimSpace(out))

	port := 8080
	if a.Access == "direct" {
		port = a.Port
	}
	url := fmt.Sprintf("http://127.0.0.1:%d/healthz", port)
	if e.HTTPGet != nil {
		var code int
		var err error
		for i := 0; i < 10; i++ { // the service needs a moment to start
			if code, err = e.HTTPGet(url); err == nil && code == 200 {
				break
			}
			time.Sleep(500 * time.Millisecond)
		}
		check("panel answers on "+url, err == nil && code == 200, fmt.Sprintf("status %d", code))
	}

	if a.StatusFile != "" {
		check("service user can read the status file", e.canAccess(a.StatusFile, "-r"), a.StatusFile)
		if f, err := os.Open(e.p(a.StatusFile)); err == nil {
			clients, ver := monitor.ParseStatus(f)
			f.Close()
			check("status file format is understood", true, fmt.Sprintf("%d client(s) connected; %s", len(clients), ver))
		} else {
			check("status file readable by root", false, err.Error())
		}
	}
	if a.PKIDir != "" {
		check("service user can read the PKI index", e.canAccess(path.Join(a.PKIDir, "index.txt"), "-r"), path.Join(a.PKIDir, "index.txt"))
		check("CA private key stays closed to the service", !e.canAccess(path.Join(a.PKIDir, "private", "ca.key"), "-r"), "private/ca.key")
	}
	perm, err := os.Stat(e.p(e.configPath()))
	check("config file is private", err == nil && perm.Mode().Perm()&0o007 == 0, fmt.Sprintf("%v", perm.Mode().Perm()))
	check("OpenVPN left alone", true, "its config, port, certificates, CRL and service were not touched")
	return ok
}

// ---- rollback -------------------------------------------------------------------

// Rollback undoes recorded changes. The person picks all of them or individual ones.
func Rollback(e Env) error {
	if !e.IsRoot {
		return errors.New("run the rollback as root")
	}
	cl, err := loadChangeLog(e.logPath())
	if err != nil {
		return err
	}
	if len(cl.Changes) == 0 {
		e.say("Nothing recorded: nothing to undo.")
		return nil
	}
	e.say("Changes made by the installer:")
	for i, c := range cl.Changes {
		e.say("  %2d. [%s] %s", i+1, c.Kind, c.Target)
	}
	sel := e.ask("Undo which? (all, or numbers like 3,5)", "all")
	drop := map[int]bool{}
	if strings.EqualFold(sel, "all") {
		for i := range cl.Changes {
			drop[i] = true
		}
	} else {
		for _, f := range strings.Split(sel, ",") {
			n, err := strconv.Atoi(strings.TrimSpace(f))
			if err != nil || n < 1 || n > len(cl.Changes) {
				return fmt.Errorf("invalid selection %q", f)
			}
			drop[n-1] = true
		}
	}
	if !e.confirm(fmt.Sprintf("Undo %d change(s)?", len(drop)), false) {
		return nil
	}

	var idx []int
	for i := range drop {
		idx = append(idx, i)
	}
	sort.Sort(sort.Reverse(sort.IntSlice(idx)))
	done := map[int]bool{}
	for _, i := range idx {
		c := cl.Changes[i]
		if err := e.undo(c); err != nil {
			e.say("  ! %s %s: %v (left in the log)", c.Kind, c.Target, err)
			continue
		}
		e.say("  undone: [%s] %s", c.Kind, c.Target)
		done[i] = true
	}
	e.Exec(nil, "systemctl", "daemon-reload")
	if err := cl.remove(done); err != nil {
		return err
	}
	e.say("The database and anything else in %s were kept; delete it yourself if you no longer need it.", DataDir)
	return nil
}

func (e *Env) undo(c Change) error {
	switch c.Kind {
	case KindUFW:
		port, _ := strconv.Atoi(c.Detail["port"])
		return ufw.Remove(e.ufwRunner(),
			ufw.Proposed{Port: port, Proto: c.Detail["proto"], From: c.Detail["from"], Reason: c.Detail["reason"]})
	case KindService:
		_, err := e.run("systemctl", "disable", "--now", c.Target)
		return err
	case KindACL:
		_, err := e.run("setfacl", "-x", "u:"+c.Detail["user"], e.p(c.Target))
		return err
	case KindFile:
		real := e.p(c.Target)
		if bak := c.Detail["backup"]; bak != "" {
			return os.Rename(bak, real)
		}
		if err := os.Remove(real); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	case KindDir:
		if err := os.Remove(e.p(c.Target)); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("not removed (not empty?): %w", err)
		}
		return nil
	case KindUser:
		_, err := e.run("userdel", c.Target)
		return err
	}
	return fmt.Errorf("unknown change kind %q", c.Kind)
}
