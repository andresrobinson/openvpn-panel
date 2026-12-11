package installer

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/cptn73m0/openvpn-panel/internal/gate"
	"github.com/cptn73m0/openvpn-panel/internal/ufw"
)

type confLine struct{ key, val, raw string }

func parseConfLines(data string) []confLine {
	var out []confLine
	for _, l := range strings.Split(strings.TrimRight(data, "\n"), "\n") {
		t := strings.TrimSpace(l)
		if k, v, ok := strings.Cut(t, "="); ok && !strings.HasPrefix(t, "#") {
			out = append(out, confLine{strings.ToLower(strings.TrimSpace(k)), strings.TrimSpace(v), l})
			continue
		}
		out = append(out, confLine{raw: l})
	}
	return out
}

func setConf(lines []confLine, key, val string) []confLine {
	for i := range lines {
		if lines[i].key == key {
			lines[i].val, lines[i].raw = val, key+" = "+val
			return lines
		}
	}
	return append(lines, confLine{key, val, key + " = " + val})
}

func getConf(lines []confLine, key string) string {
	for _, l := range lines {
		if l.key == key {
			return l.val
		}
	}
	return ""
}

func renderConf(lines []confLine) string {
	var b strings.Builder
	for _, l := range lines {
		b.WriteString(l.raw + "\n")
	}
	return b.String()
}

// SetAccess reviews and changes who can reach the panel after installation. Public access is
// only released when the security gate passes; otherwise the panel stays local and the
// missing requirements are listed. It restarts only this panel's own service.
func SetAccess(e Env) error {
	if err := e.precheck(); err != nil {
		return err
	}
	cl, err := loadChangeLog(e.logPath())
	if err != nil {
		return err
	}
	data, err := os.ReadFile(e.p(e.configPath()))
	if err != nil {
		return fmt.Errorf("no panel config found (%v): run the installer first", err)
	}
	lines := parseConfLines(string(data))

	e.say("Current access mode: %s (listening on %s)", getConf(lines, "access"), getConf(lines, "addr"))
	e.say("  1) Local only (127.0.0.1)")
	e.say("  2) Public over HTTPS")
	switch e.ask("Choice", "1") {
	case "1":
		lines = setConf(lines, "access", "local")
		lines = setConf(lines, "addr", "127.0.0.1:8080")
		if !e.confirm("Switch to local only and restart the panel service?", false) {
			return nil
		}
		if err := e.writeFile(cl, e.configPath(), []byte(renderConf(lines)), 0o640, "root:"+ServiceUser); err != nil {
			return err
		}
		e.say("Firewall rules created earlier stay in place until you undo them with -install-rollback (pick the ufw_rule entries).")
		_, err := e.run("systemctl", "restart", ServiceName)
		return err
	case "2":
	default:
		return errors.New("invalid choice")
	}

	host := e.ask("Public hostname", getConf(lines, "public_host"))
	cert := e.ask("TLS certificate file (PEM)", getConf(lines, "tls_cert"))
	key := e.ask("TLS private key file (PEM)", getConf(lines, "tls_key"))
	port := atoiDefault(e.ask("HTTPS port", "443"), 443)
	if host == "" || cert == "" || key == "" {
		return errors.New("hostname, certificate and key are required for public access")
	}
	e.say("\nThe panel's TLS key must be readable by the service user. This is the only key it ever receives.")
	e.ensureRead(cl, cert, false)
	e.ensureRead(cl, key, false)

	// Evaluate the gate against the real configuration, exactly as the service will.
	lines = setConf(lines, "tls_cert", cert)
	lines = setConf(lines, "tls_key", key)
	lines = setConf(lines, "public_host", host)
	if err := e.writeFile(cl, e.configPath(), []byte(renderConf(lines)), 0o640, "root:"+ServiceUser); err != nil {
		return err
	}
	e.say("\nRunning the security gate (OWASP ASVS Level 2 self-assessment)...")
	res, err := e.runGate()
	if err != nil {
		return err
	}
	for _, c := range res.Checks {
		mark := "✓"
		if !c.Pass {
			mark = "✗"
		}
		e.say("  %s [%s] %s: %s", mark, c.ASVS, c.Title, c.Detail)
	}
	if !res.Pass {
		e.say("\nPublic access NOT enabled. The panel stays local. Fix the failed items and run this again.")
		return nil
	}

	rules := ufw.ProposePublic(port, "any")
	e.say("\nAll mandatory checks passed. This will:")
	e.say("  - listen on 0.0.0.0:%d with HTTPS (TLS 1.2+)", port)
	for _, r := range rules {
		e.say("  - propose firewall rule: %s", r.Describe())
	}
	if !e.confirm("Enable public access and restart the panel service?", false) {
		return nil
	}
	lines = setConf(lines, "access", "public")
	lines = setConf(lines, "addr", fmt.Sprintf("0.0.0.0:%d", port))
	if err := e.writeFile(cl, e.configPath(), []byte(renderConf(lines)), 0o640, "root:"+ServiceUser); err != nil {
		return err
	}
	a := Answers{Access: "public", Port: port, TLSCert: cert, TLSKey: key, Hostname: host,
		PKIDir: getConf(lines, "easyrsa_pki_dir"), StatusFile: getConf(lines, "status")}
	if err := e.writeFile(cl, UnitPath, []byte(e.renderUnit(a)), 0o644, "root:root"); err != nil {
		return err
	}
	e.run("systemctl", "daemon-reload")
	e.say("\nFirewall:")
	e.applyRules(rules, cl)
	if out, err := e.run("systemctl", "restart", ServiceName); err != nil {
		return fmt.Errorf("restart: %v %s", err, strings.TrimSpace(out))
	}
	if e.HTTPGet != nil {
		code, err := e.HTTPGet(fmt.Sprintf("https://127.0.0.1:%d/healthz", port))
		if err != nil || code != 200 {
			return fmt.Errorf("the panel did not come up on HTTPS (status %d, %v): check `journalctl -u %s`", code, err, ServiceName)
		}
		e.say("✓ the panel answers over HTTPS on port %d", port)
	}
	return nil
}

func (e *Env) runGate() (gate.Result, error) {
	var res gate.Result
	out, err := e.Exec(nil, "runuser", "-u", ServiceUser, "--", BinaryPath, "-config", e.p(e.configPath()), "-security-gate")
	// The gate exits 1 when it fails but still prints the JSON; only a missing result is an error.
	if i := strings.Index(out, "{"); i >= 0 {
		if jerr := json.Unmarshal([]byte(out[i:]), &res); jerr == nil {
			return res, nil
		}
	}
	return res, fmt.Errorf("could not run the security gate: %v %s", err, strings.TrimSpace(out))
}
