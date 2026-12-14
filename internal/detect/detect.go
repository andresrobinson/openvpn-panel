// Package detect inspects an existing OpenVPN installation. It is strictly read-only:
// it reads files and runs a few fixed, read-only commands, and never changes anything.
package detect

import (
	"bufio"
	"os"
	"os/exec"
	"path"
	"strconv"
	"strings"
	"time"
)

// Runner executes a read-only command and returns its combined output.
type Runner func(name string, args ...string) (string, error)

// DefaultRunner runs commands with a short timeout.
func DefaultRunner(name string, args ...string) (string, error) {
	cmd := exec.Command(name, args...)
	type result struct {
		out []byte
		err error
	}
	ch := make(chan result, 1)
	go func() {
		out, err := cmd.CombinedOutput()
		ch <- result{out, err}
	}()
	select {
	case r := <-ch:
		return string(r.out), r.err
	case <-time.After(8 * time.Second):
		if cmd.Process != nil {
			cmd.Process.Kill()
		}
		return "", os.ErrDeadlineExceeded
	}
}

// Options controls where detection looks. Root lets tests point at a fixture tree.
type Options struct {
	Root       string // filesystem prefix, "" means the real root
	Run        Runner
	ConfigPath string // optional override of the OpenVPN server config
}

// Item is one detected value together with how sure we are about it.
type Item struct {
	Value     string `json:"value"`
	Source    string `json:"source,omitempty"`
	Confirmed bool   `json:"confirmed"`
	Note      string `json:"note,omitempty"`
}

type ServerConfig struct {
	Path          string `json:"path"`
	Port          Item   `json:"port"`
	Proto         Item   `json:"proto"`
	StatusFile    Item   `json:"status_file"`
	StatusVersion Item   `json:"status_version"`
	CRLVerify     Item   `json:"crl_verify"`
	CA            Item   `json:"ca"`
	Cert          Item   `json:"cert"`
	Key           Item   `json:"key"`
	Management    Item   `json:"management"`
	WorkDir       Item   `json:"work_dir"`
}

type Service struct {
	Name    string `json:"name"`
	Active  Item   `json:"active"`
	Enabled Item   `json:"enabled"`
}

type PKI struct {
	Tool         Item `json:"tool"`
	Dir          Item `json:"dir"`
	IndexFile    Item `json:"index_file"`
	PKICRL       Item `json:"pki_crl"`
	EffectCRL    Item `json:"effective_crl"`
	CRLSameAsPKI Item `json:"crl_same_as_pki"`
}

type Report struct {
	OS       Item         `json:"os"`
	Version  Item         `json:"openvpn_version"`
	Service  Service      `json:"service"`
	Config   ServerConfig `json:"config"`
	PKI      PKI          `json:"pki"`
	UFW      UFWInfo      `json:"ufw"`
	IPv6     IPv6Info     `json:"ipv6"`
	Warnings []string     `json:"warnings"`
	// Unconfirmed lists what could not be verified and needs a person to confirm.
	Unconfirmed []string `json:"unconfirmed"`
}

type UFWInfo struct {
	Installed Item     `json:"installed"`
	Active    Item     `json:"active"`
	Rules     []string `json:"rules"`
}

func (o *Options) path(p string) string {
	if o.Root == "" {
		return p
	}
	return path.Join(o.Root, p)
}

func (o *Options) read(p string) (string, error) {
	b, err := os.ReadFile(o.path(p))
	return string(b), err
}

func (o *Options) exists(p string) bool {
	_, err := os.Stat(o.path(p))
	return err == nil
}

func (o *Options) run(name string, args ...string) (string, error) {
	if o.Run == nil {
		return DefaultRunner(name, args...)
	}
	return o.Run(name, args...)
}

// Run builds the full detection report.
func Run(opts Options) Report {
	var r Report

	r.OS = detectOS(&opts)
	detectService(&opts, &r)
	detectConfig(&opts, &r)
	detectIPv6(&opts, &r)
	detectVersion(&opts, &r)
	detectPKI(&opts, &r)
	detectUFW(&opts, &r)
	r.finish()
	return r
}

func detectOS(o *Options) Item {
	data, err := o.read("/etc/os-release")
	if err != nil {
		return Item{Note: "could not read /etc/os-release"}
	}
	vals := parseKV(data)
	name := vals["PRETTY_NAME"]
	if name == "" {
		name = vals["NAME"]
	}
	return Item{Value: name, Source: "/etc/os-release", Confirmed: name != ""}
}

func parseKV(data string) map[string]string {
	out := map[string]string{}
	sc := bufio.NewScanner(strings.NewReader(data))
	for sc.Scan() {
		k, v, ok := strings.Cut(strings.TrimSpace(sc.Text()), "=")
		if !ok {
			continue
		}
		out[k] = strings.Trim(v, `"'`)
	}
	return out
}

func detectService(o *Options, r *Report) {
	candidates := []string{"openvpn@server", "openvpn-server@server"}
	for _, name := range candidates {
		out, err := o.run("systemctl", "is-active", name)
		state := strings.TrimSpace(out)
		if err == nil && state == "active" {
			r.Service.Name = name
			r.Service.Active = Item{Value: state, Source: "systemctl is-active", Confirmed: true}
			en, _ := o.run("systemctl", "is-enabled", name)
			r.Service.Enabled = Item{Value: strings.TrimSpace(en), Source: "systemctl is-enabled", Confirmed: strings.TrimSpace(en) != ""}
			return
		}
	}
	r.Service.Name = candidates[0]
	r.Service.Active = Item{Note: "no active openvpn@server or openvpn-server@server unit found (or systemctl unavailable)"}
}

func detectVersion(o *Options, r *Report) {
	out, err := o.run("openvpn", "--version")
	if err != nil && out == "" {
		r.Version = Item{Note: "openvpn binary not runnable from this user"}
		return
	}
	first, _, _ := strings.Cut(out, "\n")
	r.Version = Item{Value: strings.TrimSpace(first), Source: "openvpn --version", Confirmed: strings.HasPrefix(first, "OpenVPN")}
}

// findConfig returns the config path to read.
func findConfig(o *Options, r *Report) (string, string) {
	if o.ConfigPath != "" {
		return o.ConfigPath, "override"
	}
	name := strings.TrimPrefix(strings.TrimPrefix(r.Service.Name, "openvpn@"), "openvpn-server@")
	if name == "" {
		name = "server"
	}
	for _, p := range []string{
		"/etc/openvpn/" + name + ".conf",
		"/etc/openvpn/server/" + name + ".conf",
		"/etc/openvpn/server.conf",
	} {
		if o.exists(p) {
			return p, "service name"
		}
	}
	return "", ""
}

// workingDir finds the directory OpenVPN resolves relative paths against.
func workingDir(o *Options, svc, confPath string) Item {
	unitName := "openvpn@.service"
	if strings.HasPrefix(svc, "openvpn-server@") {
		unitName = "openvpn-server@.service"
	}
	for _, dir := range []string{"/etc/systemd/system", "/lib/systemd/system", "/usr/lib/systemd/system"} {
		data, err := o.read(path.Join(dir, unitName))
		if err != nil {
			continue
		}
		for _, line := range strings.Split(data, "\n") {
			if !strings.HasPrefix(strings.TrimSpace(line), "ExecStart=") {
				continue
			}
			fields := strings.Fields(line)
			for i, f := range fields {
				if f == "--cd" && i+1 < len(fields) {
					return Item{Value: fields[i+1], Source: path.Join(dir, unitName), Confirmed: true}
				}
			}
		}
	}
	return Item{Value: path.Dir(confPath), Source: "directory of the config file", Confirmed: false,
		Note: "systemd unit not readable; relative paths assumed to resolve from the config directory"}
}

func detectConfig(o *Options, r *Report) {
	confPath, how := findConfig(o, r)
	if confPath == "" {
		r.Config.Port = Item{Note: "no OpenVPN server config found"}
		return
	}
	data, err := o.read(confPath)
	if err != nil {
		r.Config.Path = confPath
		r.Config.Port = Item{Note: "config found but not readable: " + err.Error()}
		return
	}
	r.Config.Path = confPath
	src := confPath + " (" + how + ")"
	r.Config.WorkDir = workingDir(o, r.Service.Name, confPath)

	dirs := parseConfig(data)

	set := func(name string) (string, bool) {
		v, ok := dirs[name]
		return v, ok
	}

	port, ok := set("port")
	if !ok {
		port = "1194"
	}
	r.Config.Port = Item{Value: port, Source: src, Confirmed: ok, Note: noteIf(!ok, "default (not set in config)")}
	proto, ok := set("proto")
	if !ok {
		proto = "udp"
	}
	r.Config.Proto = Item{Value: proto, Source: src, Confirmed: ok, Note: noteIf(!ok, "default (not set in config)")}

	if v, ok := set("status"); ok {
		file, _, _ := strings.Cut(v, " ")
		resolved, certain := resolve(file, r.Config.WorkDir)
		r.Config.StatusFile = Item{Value: resolved, Source: src, Confirmed: certain, Note: relNote(file, resolved)}
	} else {
		r.Config.StatusFile = Item{Note: "no status directive in config"}
	}
	if v, ok := set("status-version"); ok {
		r.Config.StatusVersion = Item{Value: v, Source: src, Confirmed: true}
	} else {
		r.Config.StatusVersion = Item{Value: "1", Source: src, Note: "default; the panel needs status-version 2 or 3"}
	}
	if v, ok := set("crl-verify"); ok {
		file, _, _ := strings.Cut(v, " ")
		resolved, certain := resolve(file, r.Config.WorkDir)
		r.Config.CRLVerify = Item{Value: resolved, Source: src, Confirmed: certain, Note: relNote(file, resolved)}
	} else {
		r.Config.CRLVerify = Item{Note: "no crl-verify directive: revoked certificates are not enforced"}
	}
	for _, f := range []struct {
		name string
		dst  *Item
	}{{"ca", &r.Config.CA}, {"cert", &r.Config.Cert}, {"key", &r.Config.Key}} {
		if v, ok := set(f.name); ok {
			resolved, certain := resolve(v, r.Config.WorkDir)
			*f.dst = Item{Value: resolved, Source: src, Confirmed: certain, Note: relNote(v, resolved)}
		}
	}
	if v, ok := set("management"); ok {
		r.Config.Management = Item{Value: v, Source: src, Confirmed: true}
	} else {
		r.Config.Management = Item{Value: "disabled", Source: src, Confirmed: true,
			Note: "enabling it needs a config change and an OpenVPN restart; not required for monitoring"}
	}
}

func noteIf(cond bool, s string) string {
	if cond {
		return s
	}
	return ""
}

func relNote(orig, resolved string) string {
	if orig != resolved {
		return "relative path '" + orig + "' resolved against the service working directory"
	}
	return ""
}

// parseConfig returns the first value of each directive (comments stripped).
func parseConfig(data string) map[string]string {
	out := map[string]string{}
	sc := bufio.NewScanner(strings.NewReader(data))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || line[0] == '#' || line[0] == ';' {
			continue
		}
		name, rest, _ := strings.Cut(line, " ")
		if t := strings.IndexByte(name, '\t'); t >= 0 {
			name, rest = name[:t], name[t+1:]+" "+rest
		}
		name = strings.ToLower(name)
		if _, seen := out[name]; !seen {
			out[name] = strings.TrimSpace(unquote(rest))
		}
	}
	return out
}

func unquote(s string) string {
	s = strings.TrimSpace(s)
	if len(s) >= 2 && (s[0] == '"' && s[len(s)-1] == '"') {
		return s[1 : len(s)-1]
	}
	return s
}

// resolve makes a path absolute against the working directory.
func resolve(p string, work Item) (string, bool) {
	if strings.HasPrefix(p, "/") {
		return path.Clean(p), true
	}
	base := work.Value
	if base == "" {
		return p, false
	}
	return path.Join(base, p), work.Confirmed
}

func (r *Report) finish() {
	add := func(label string, it Item) {
		if !it.Confirmed {
			r.Unconfirmed = append(r.Unconfirmed, label)
		}
	}
	add("service state", r.Service.Active)
	add("OpenVPN version", r.Version)
	add("config file", Item{Confirmed: r.Config.Path != ""})
	add("port", r.Config.Port)
	add("protocol", r.Config.Proto)
	add("status file", r.Config.StatusFile)
	add("CRL in use", r.Config.CRLVerify)
	add("PKI tool", r.PKI.Tool)
	add("PKI directory", r.PKI.Dir)
	if r.IPv6.State.Value != "" && r.IPv6.State.Value != IPv6Unknown {
		add("IPv6 host readiness", r.IPv6.State)
	}
	r.Warnings = append(r.Warnings, r.IPv6.Problems...)

	if r.Config.StatusFile.Value == "" {
		r.Warnings = append(r.Warnings, "No status file configured: the panel cannot show live connections.")
	}
	if v, err := strconv.Atoi(r.Config.StatusVersion.Value); err == nil && v < 2 && r.Config.StatusFile.Value != "" {
		r.Warnings = append(r.Warnings, "status-version is 1; the panel needs 2 or 3 (changing it requires an OpenVPN restart).")
	}
	if r.Config.CRLVerify.Value == "" {
		r.Warnings = append(r.Warnings, "OpenVPN has no crl-verify: revoked certificates would still be accepted.")
	}
	if r.PKI.CRLSameAsPKI.Value == "no" {
		r.Warnings = append(r.Warnings, "The CRL OpenVPN uses is not the PKI's crl.pem. Revocation must update both (relevant for Phase 6).")
	}
}
