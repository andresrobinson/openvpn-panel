package installer

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/cptn73m0/openvpn-panel/internal/update"
)

const (
	UpdaterService  = "ovpn-panel-update"
	UpdaterUnit     = "/etc/systemd/system/ovpn-panel-update.service"
	UpdaterPathUnit = "/etc/systemd/system/ovpn-panel-update.path"
)

// EnableUpdater installs the two small systemd units that let the panel's Settings page start
// a verified update. The web process only creates a request file; the unit below runs as root
// and does exactly what `-install-update` does. Nothing else about the panel changes.
func EnableUpdater(e Env) error {
	if err := e.precheck(); err != nil {
		return err
	}
	cl, err := loadChangeLog(e.logPath())
	if err != nil {
		return err
	}
	e.say("This lets an admin install a newer panel release from Settings → Maintenance.")
	e.say("  - the web panel only drops a small request file in %s", DataDir)
	e.say("  - a root unit (%s) then runs the same verified update as `-install-update`:", UpdaterService)
	e.say("    SHA-256 (and signature, if this build has a release key), backup, swap, health check, automatic rollback")
	e.say("  - it can only install what the release server publishes for this panel; the request names no file or version")
	e.say("  - OpenVPN is not touched. Undo with: sudo ovpn-panel -install-rollback")
	if !e.confirm("Install the update units?", false) {
		e.say("Nothing was changed.")
		return nil
	}
	if err := e.writeFile(cl, UpdaterUnit, []byte(renderUpdaterUnit()), 0o644, "root:root"); err != nil {
		return err
	}
	if err := e.writeFile(cl, UpdaterPathUnit, []byte(renderUpdaterPathUnit()), 0o644, "root:root"); err != nil {
		return err
	}
	e.run("systemctl", "daemon-reload")
	if out, err := e.run("systemctl", "enable", "--now", UpdaterService+".path"); err != nil {
		return fmt.Errorf("enable %s.path: %v %s", UpdaterService, err, strings.TrimSpace(out))
	}
	cl.Add(KindService, UpdaterService+".path", nil)
	e.say("✓ Done. Settings → Maintenance now shows an Install button when an update is available.")
	return nil
}

func renderUpdaterUnit() string {
	return fmt.Sprintf(`[Unit]
Description=OVPN Panel update (root; started only by %s.path)
After=network-online.target

[Service]
Type=oneshot
User=root
ExecStart=%s -update-run-request
TimeoutStartSec=15min
NoNewPrivileges=yes
PrivateTmp=yes
ProtectHome=yes
ProtectKernelTunables=yes
ProtectKernelModules=yes
ProtectControlGroups=yes
RestrictAddressFamilies=AF_UNIX AF_INET AF_INET6
RestrictRealtime=yes
LockPersonality=yes
`, UpdaterService, BinaryPath)
}

func renderUpdaterPathUnit() string {
	return fmt.Sprintf(`[Unit]
Description=OVPN Panel update request

[Path]
PathExists=%s
Unit=%s.service

[Install]
WantedBy=multi-user.target
`, update.DefaultPaths.Request, UpdaterService)
}

// RunUpdateRequest is what the update unit runs: take the request, apply the update with the
// installer's own checks, and record the outcome where the panel can show it.
func RunUpdateRequest(e Env, p update.Paths) error {
	req, err := p.TakeRequest()
	if err != nil {
		return err
	}
	st := update.InstallStatus{State: "running", Started: time.Now().UTC()}
	p.WriteStatus(st)

	var buf bytes.Buffer
	e.Out = &buf
	e.Assume = true
	// the admin's click is the confirmation; unsigned releases additionally need the tick
	e.Answer = func(prompt, def string, yesNo bool) string {
		if yesNo {
			return "y"
		}
		return ""
	}
	finish := func(err error) error {
		st.Finished = time.Now().UTC()
		st.State = "done"
		if err != nil {
			st.State, st.Message = "failed", err.Error()
		}
		st.Log = tail(buf.String(), 40)
		for _, l := range st.Log {
			if strings.HasPrefix(l, "Installed version:") {
				st.From = strings.TrimSpace(strings.TrimPrefix(l, "Installed version:"))
			}
			if strings.HasPrefix(l, "New version:") {
				st.To = strings.TrimSpace(strings.TrimPrefix(l, "New version:"))
			}
		}
		p.WriteStatus(st)
		return err
	}
	if e.PubKey == "" && !req.AllowUnsigned {
		return finish(errors.New("this build cannot verify release signatures; the update was not installed (tick \"allow unsigned\" to accept a checksum-only update)"))
	}
	repo := update.DefaultRepo
	if data, err := os.ReadFile(e.p(e.configPath())); err == nil {
		if r := getConf(parseConfLines(string(data)), "update_repo"); update.ValidRepo(r) {
			repo = r
		}
	}
	return finish(Update(e, UpdateOptions{AllowUnsigned: req.AllowUnsigned, Repo: repo}))
}

func tail(s string, n int) []string {
	lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return lines
}
