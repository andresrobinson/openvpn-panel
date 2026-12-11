package installer

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/cptn73m0/openvpn-panel/internal/update"
)

// UpdateOptions are the flags of `-install-update`.
type UpdateOptions struct {
	File          string // install this binary instead of downloading the latest release
	SHA256        string // expected checksum of File (from a source you trust)
	AllowUnsigned bool   // accept a release this build cannot authenticate
	Force         bool   // allow reinstalling the same or an older version
	Repo          string // owner/name; default update.DefaultRepo
}

func (e *Env) fetch(ctx context.Context, url string, max int64) ([]byte, error) {
	if e.Fetch != nil {
		return e.Fetch(ctx, url, max)
	}
	return update.Fetch(ctx, &http.Client{Timeout: 5 * time.Minute}, url, max)
}

func (e *Env) latest(ctx context.Context, repo string) (update.Release, error) {
	if e.Latest != nil {
		return e.Latest(ctx)
	}
	c := update.NewChecker(repo, "")
	return c.Latest(ctx)
}

func (e *Env) binVersion(bin string, asService bool) string {
	var out string
	var err error
	if asService {
		out, err = e.Detect("runuser", "-u", ServiceUser, "--", bin, "-version")
	} else {
		out, err = e.Detect(bin, "-version")
	}
	if err != nil {
		return ""
	}
	return strings.TrimSpace(strings.SplitN(out, "\n", 2)[0])
}

// Update replaces the installed panel binary with a verified newer one. It stops and starts
// only the panel's own service, backs up the binary and database first, and rolls back by
// itself if the new version does not come up. OpenVPN is never touched.
func Update(e Env, o UpdateOptions) error {
	if err := e.precheck(); err != nil {
		return err
	}
	if o.Repo == "" {
		o.Repo = update.DefaultRepo
	}
	if !update.ValidRepo(o.Repo) {
		return errors.New("invalid update repository")
	}
	real := e.p(BinaryPath)
	if _, err := os.Stat(real); err != nil {
		return errors.New("the panel is not installed here: run -install first")
	}
	cl, err := loadChangeLog(e.logPath())
	if err != nil {
		return err
	}
	cur := e.binVersion(BinaryPath, false)
	e.say("Installed version: %s", orUnknown(cur))

	// ---- 1. obtain and verify ------------------------------------------------------
	var data []byte
	var newTag string
	var sigState string
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()

	pub := e.PubKey
	if o.File != "" {
		b, err := os.ReadFile(o.File)
		if err != nil {
			return fmt.Errorf("read %s: %w", o.File, err)
		}
		data = b
		sum := sha256.Sum256(b)
		got := hex.EncodeToString(sum[:])
		if o.SHA256 != "" {
			if err := update.VerifyChecksum(b, o.SHA256); err != nil {
				return err
			}
			sigState = "checksum verified against the value you supplied (no signature)"
		} else {
			e.say("SHA-256 of %s:\n  %s", o.File, got)
			if !e.confirm("Have you compared this with a checksum from a source you trust?", false) {
				return errors.New("not installed: supply -update-sha256 or confirm the checksum")
			}
			sigState = "checksum confirmed by you (no signature)"
		}
	} else {
		rel, err := e.latest(ctx, o.Repo)
		if err != nil {
			return err
		}
		newTag = rel.Tag
		name := update.AssetName("linux", e.GOARCH)
		binAsset, ok := rel.Asset(name)
		sumsAsset, ok2 := rel.Asset("checksums.txt")
		if !ok || !ok2 {
			return fmt.Errorf("release %s has no %s and checksums.txt", rel.Tag, name)
		}
		e.say("Downloading %s %s ...", name, rel.Tag)
		if data, err = e.fetch(ctx, binAsset.URL, update.MaxBinary); err != nil {
			return fmt.Errorf("download: %w", err)
		}
		sums, err := e.fetch(ctx, sumsAsset.URL, 1<<20)
		if err != nil {
			return fmt.Errorf("download checksums: %w", err)
		}
		want, err := update.ChecksumFor(string(sums), name)
		if err != nil {
			return err
		}
		if err := update.VerifyChecksum(data, want); err != nil {
			return err
		}
		if pub != "" {
			sigAsset, okSig := rel.Asset("checksums.txt.sig")
			if !okSig {
				return errors.New("the release is not signed (no checksums.txt.sig) but this build requires signed releases")
			}
			sig, err := e.fetch(ctx, sigAsset.URL, 4096)
			if err != nil {
				return fmt.Errorf("download signature: %w", err)
			}
			if err := update.VerifySignatureWith(pub, sums, string(sig)); err != nil {
				return err
			}
			sigState = "checksum verified and signed by the trusted release key"
		} else {
			e.say("! This build has no release signing key, so the release cannot be authenticated.")
			e.say("  The checksum only protects against a corrupted download, not against a tampered release.")
			if !o.AllowUnsigned && !e.confirm("Install this unsigned release anyway?", false) {
				return errors.New("not installed: the release could not be authenticated")
			}
			sigState = "checksum verified; release NOT authenticated (unsigned)"
		}
	}
	if len(data) == 0 || int64(len(data)) > update.MaxBinary {
		return errors.New("the new binary has an invalid size")
	}

	// ---- 2. stage and sanity-check as the unprivileged service user ----------------
	staged := BinaryPath + ".new"
	stagedReal := e.p(staged)
	if err := os.WriteFile(stagedReal, data, 0o755); err != nil {
		return err
	}
	if err := os.Chmod(stagedReal, 0o755); err != nil {
		return err
	}
	defer os.Remove(stagedReal)
	if out, err := e.run("chown", "root:root", stagedReal); err != nil {
		return fmt.Errorf("chown: %v %s", err, strings.TrimSpace(out))
	}
	newVer := e.binVersion(staged, true)
	if newVer == "" {
		return errors.New("the new binary does not run on this system (no version reported); nothing was changed")
	}
	if newTag != "" && update.NormalizeTag(newVer) != update.NormalizeTag(newTag) {
		return fmt.Errorf("the binary reports version %s but the release is %s; nothing was changed", newVer, newTag)
	}
	e.say("New version:       %s", newVer)

	if c, ok := update.Compare(cur, newVer); ok && c >= 0 && !o.Force {
		return fmt.Errorf("%s is not newer than the installed %s (use -update-force to reinstall or downgrade)", newVer, cur)
	}

	// ---- 3. plan and confirm -------------------------------------------------------
	e.say("\nPlan:")
	e.say("  integrity: %s", sigState)
	e.say("  1. stop %s (OpenVPN keeps running; VPN clients are not affected)", ServiceName)
	e.say("  2. back up the current binary and the database under %s/backups/", DataDir)
	e.say("  3. replace %s and start %s again", BinaryPath, ServiceName)
	e.say("  4. check that the panel answers; if it does not, restore the old binary and database automatically")
	if !e.confirm("Apply the update?", false) {
		e.say("Nothing was changed.")
		return nil
	}

	// ---- 4. apply ------------------------------------------------------------------
	stamp := time.Now().UTC().Format("20060102-150405")
	backupDir := path.Join(DataDir, "backups", stamp)
	backupReal := e.p(backupDir)
	if err := os.MkdirAll(backupReal, 0o700); err != nil {
		return err
	}
	prev := BinaryPath + ".prev"

	if out, err := e.run("systemctl", "stop", ServiceName); err != nil {
		return fmt.Errorf("stop service: %v %s", err, strings.TrimSpace(out))
	}
	restore := func(reason error) error {
		e.say("\n! %v: restoring the previous version", reason)
		e.run("systemctl", "stop", ServiceName)
		if err := os.Rename(e.p(prev), real); err != nil {
			e.say("  could not restore the binary: %v (copy %s back by hand)", err, prev)
		}
		for _, f := range dbFiles() {
			if _, err := os.Stat(filepath.Join(backupReal, f)); err == nil {
				copyFile(filepath.Join(backupReal, f), e.p(path.Join(DataDir, f)), 0o640)
				e.run("chown", ServiceUser+":"+ServiceUser, e.p(path.Join(DataDir, f)))
			}
		}
		e.run("systemctl", "start", ServiceName)
		return fmt.Errorf("%v; the previous version was restored (database backup kept in %s)", reason, backupDir)
	}

	for _, f := range dbFiles() {
		src := e.p(path.Join(DataDir, f))
		if _, err := os.Stat(src); err == nil {
			if err := copyFile(src, filepath.Join(backupReal, f), 0o600); err != nil {
				e.run("systemctl", "start", ServiceName)
				return fmt.Errorf("back up %s: %w (nothing was changed)", f, err)
			}
		}
	}
	if err := copyFile(real, e.p(prev), 0o755); err != nil {
		e.run("systemctl", "start", ServiceName)
		return fmt.Errorf("back up the binary: %w (nothing was changed)", err)
	}
	if err := copyFile(real, filepath.Join(backupReal, "ovpn-panel"), 0o755); err != nil {
		e.say("  note: could not keep a second binary copy: %v", err)
	}
	if err := os.Rename(stagedReal, real); err != nil {
		e.run("systemctl", "start", ServiceName)
		return fmt.Errorf("replace the binary: %w (nothing was changed)", err)
	}
	if out, err := e.run("systemctl", "start", ServiceName); err != nil {
		return restore(fmt.Errorf("start failed: %v %s", err, strings.TrimSpace(out)))
	}

	url := e.healthURL()
	healthy := false
	for i := 0; i < 20 && e.HTTPGet != nil; i++ {
		if code, err := e.HTTPGet(url); err == nil && code == 200 {
			healthy = true
			break
		}
		time.Sleep(500 * time.Millisecond)
	}
	if !healthy {
		return restore(fmt.Errorf("the new version did not answer on %s", url))
	}

	// record it: replaces the previous update entry so the log never points at a stale backup
	var keep []Change
	for _, c := range cl.Changes {
		if !(c.Kind == KindFile && c.Target == BinaryPath && c.Detail["update"] == "1") {
			keep = append(keep, c)
		}
	}
	cl.Changes = keep
	cl.Add(KindFile, BinaryPath, map[string]string{"backup": e.p(prev), "update": "1", "from": cur, "to": newVer})

	e.say("\n✓ Updated %s -> %s and the panel is answering.", orUnknown(cur), newVer)
	e.say("  Previous binary: %s   Database backup: %s", prev, backupDir)
	e.say("  Undo with: sudo ovpn-panel -install-rollback (restores the previous binary; restore the database from the backup yourself if needed).")
	return nil
}

func orUnknown(s string) string {
	if s == "" {
		return "(unknown)"
	}
	return s
}

func dbFiles() []string { return []string{"panel.db", "panel.db-wal", "panel.db-shm"} }

func copyFile(src, dst string, mode os.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	return os.Chmod(dst, mode)
}

// healthURL builds the loopback health URL from the panel's own config.
func (e *Env) healthURL() string {
	data, err := os.ReadFile(e.p(e.configPath()))
	if err != nil {
		return "http://127.0.0.1:8080/healthz"
	}
	lines := parseConfLines(string(data))
	addr := getConf(lines, "addr")
	port := "8080"
	if i := strings.LastIndex(addr, ":"); i >= 0 && i+1 < len(addr) {
		port = addr[i+1:]
	}
	scheme := "http"
	if getConf(lines, "access") == "public" {
		scheme = "https"
	}
	return fmt.Sprintf("%s://127.0.0.1:%s/healthz", scheme, port)
}
