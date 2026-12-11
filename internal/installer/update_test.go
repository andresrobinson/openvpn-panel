package installer

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cptn73m0/openvpn-panel/internal/update"
)

// updateEnv makes an environment where the panel is "installed" and the new binary reports newVer.
func updateEnv(t *testing.T, curVer, newVer string, healthy bool) (*fakeSys, Env, *bytes.Buffer, string) {
	f, env, out := fixture(t)
	write(t, env.Root, BinaryPath, "OLD-BINARY")
	write(t, env.Root, DataDir+"/panel.db", "DB-CONTENT")
	write(t, env.Root, ConfigDir+"/panel.conf", "addr = 127.0.0.1:8080\naccess = local\n")
	os.Chmod(env.p(BinaryPath), 0o755)
	base := env.Detect
	env.Detect = func(name string, args ...string) (string, error) {
		cmd := name + " " + strings.Join(args, " ")
		switch {
		case cmd == env.p(BinaryPath)+" -version" || cmd == BinaryPath+" -version":
			return curVer + "\n", nil
		case strings.HasPrefix(cmd, "runuser -u ovpn-panel -- ") && strings.HasSuffix(cmd, " -version"):
			return newVer + "\n", nil
		}
		return base(name, args...)
	}
	env.HTTPGet = func(string) (int, error) {
		if healthy {
			return 200, nil
		}
		return 500, nil
	}
	newBin := filepath.Join(t.TempDir(), "new")
	os.WriteFile(newBin, []byte("NEW-BINARY"), 0o755)
	sum := sha256.Sum256([]byte("NEW-BINARY"))
	return f, env, out, newBin + "|" + hex.EncodeToString(sum[:])
}

func split(s string) (string, string) { p := strings.SplitN(s, "|", 2); return p[0], p[1] }

func TestUpdateReplacesBinaryBacksUpAndNeverTouchesOpenVPN(t *testing.T) {
	f, env, _, nb := updateEnv(t, "v0.2.0", "v0.3.0", true)
	file, sum := split(nb)
	env.Answer = answers(map[string]string{"Apply the update": "y"})
	if err := Update(env, UpdateOptions{File: file, SHA256: sum}); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(env.p(BinaryPath)); string(b) != "NEW-BINARY" {
		t.Fatalf("binary not replaced: %q", b)
	}
	if b, _ := os.ReadFile(env.p(BinaryPath + ".prev")); string(b) != "OLD-BINARY" {
		t.Fatal("previous binary not kept")
	}
	matches, _ := filepath.Glob(filepath.Join(env.p(DataDir), "backups", "*", "panel.db"))
	if len(matches) != 1 {
		t.Fatal("database was not backed up")
	}
	for _, c := range f.execs {
		if strings.Contains(c, "openvpn") || strings.Contains(c, "ufw") {
			t.Errorf("update must not touch OpenVPN or the firewall: %s", c)
		}
	}
	if !f.ran("systemctl stop ovpn-panel") || !f.ran("systemctl start ovpn-panel") {
		t.Error("service not restarted")
	}
}

func TestUpdateRestoresEverythingWhenNewVersionIsUnhealthy(t *testing.T) {
	_, env, out, nb := updateEnv(t, "v0.2.0", "v0.3.0", false)
	file, sum := split(nb)
	env.Answer = answers(map[string]string{"Apply the update": "y"})
	err := Update(env, UpdateOptions{File: file, SHA256: sum})
	if err == nil || !strings.Contains(err.Error(), "restored") {
		t.Fatalf("want a restore error, got %v\n%s", err, out)
	}
	if b, _ := os.ReadFile(env.p(BinaryPath)); string(b) != "OLD-BINARY" {
		t.Fatalf("old binary not restored: %q", b)
	}
}

func TestUpdateRefusesBadChecksumOlderVersionAndDecline(t *testing.T) {
	_, env, _, nb := updateEnv(t, "v0.2.0", "v0.3.0", true)
	file, _ := split(nb)
	if err := Update(env, UpdateOptions{File: file, SHA256: strings.Repeat("0", 64)}); err == nil {
		t.Fatal("wrong checksum must be refused")
	}

	_, env, _, nb = updateEnv(t, "v0.3.0", "v0.2.0", true)
	file, sum := split(nb)
	env.Answer = answers(map[string]string{"Apply the update": "y"})
	if err := Update(env, UpdateOptions{File: file, SHA256: sum}); err == nil {
		t.Fatal("a downgrade must need -update-force")
	}

	_, env, _, nb = updateEnv(t, "v0.2.0", "v0.3.0", true)
	file, sum = split(nb)
	env.Answer = answers(map[string]string{"Apply the update": "n"})
	if err := Update(env, UpdateOptions{File: file, SHA256: sum}); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(env.p(BinaryPath)); string(b) != "OLD-BINARY" {
		t.Fatal("declined update must change nothing")
	}
}

func TestUpdateDownloadedReleaseNeedsSignatureWhenKeyEmbedded(t *testing.T) {
	_, env, _, nb := updateEnv(t, "v0.2.0", "v0.3.0", true)
	_, sum := split(nb)
	env.GOARCH = "amd64"
	name := "ovpn-panel-linux-amd64"
	sums := sum + "  " + name + "\n"
	files := map[string][]byte{"https://x/bin": []byte("NEW-BINARY"), "https://x/sums": []byte(sums)}
	env.Fetch = func(_ context.Context, url string, _ int64) ([]byte, error) { return files[url], nil }
	env.Latest = func(context.Context) (update.Release, error) {
		return update.Release{Tag: "v0.3.0", Assets: []update.Asset{
			{Name: name, URL: "https://x/bin"}, {Name: "checksums.txt", URL: "https://x/sums"}}}, nil
	}
	env.Answer = answers(map[string]string{"Apply the update": "y"})

	// signing key embedded but the release has no signature: refuse
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	env.PubKey = base64.StdEncoding.EncodeToString(pub)
	if err := Update(env, UpdateOptions{}); err == nil || !strings.Contains(err.Error(), "not signed") {
		t.Fatalf("unsigned release must be refused: %v", err)
	}
	if b, _ := os.ReadFile(env.p(BinaryPath)); string(b) != "OLD-BINARY" {
		t.Fatal("nothing may change")
	}

	// valid signature: installs
	files["https://x/sig"] = []byte(base64.StdEncoding.EncodeToString(ed25519.Sign(priv, []byte(sums))))
	env.Latest = func(context.Context) (update.Release, error) {
		return update.Release{Tag: "v0.3.0", Assets: []update.Asset{
			{Name: name, URL: "https://x/bin"}, {Name: "checksums.txt", URL: "https://x/sums"},
			{Name: "checksums.txt.sig", URL: "https://x/sig"}}}, nil
	}
	if err := Update(env, UpdateOptions{}); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(env.p(BinaryPath)); string(b) != "NEW-BINARY" {
		t.Fatal("signed release not installed")
	}

	// signature from a different key: refuse
	otherPub, _, _ := ed25519.GenerateKey(rand.Reader)
	env.PubKey = base64.StdEncoding.EncodeToString(otherPub)
	if err := Update(env, UpdateOptions{Force: true}); err == nil {
		t.Fatal("wrong signing key must be refused")
	}
}
