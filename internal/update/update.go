// Package update checks for new releases and verifies downloaded binaries.
//
// The check sends one plain GET to the release API with a generic User-Agent; it sends no
// version, hostname or any other information about the installation. Installing an update
// is never done by the web process: it is a deliberate root action (see the installer).
package update

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// PublicKey is the base64 Ed25519 key that release checksums must be signed with. It is
// set at build time (-ldflags "-X .../internal/update.PublicKey=..."). When empty, releases
// cannot be authenticated and the installer says so and asks for explicit confirmation.
var PublicKey = ""

const (
	DefaultRepo   = "andresrobinson/openvpn-panel"
	DefaultAPI    = "https://api.github.com"
	maxAPIBody    = 1 << 20
	maxBinaryBody = 200 << 20
)

var repoRe = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,100}/[A-Za-z0-9_.-]{1,100}$`)

// ValidRepo reports whether s looks like "owner/name".
func ValidRepo(s string) bool { return repoRe.MatchString(s) }

type Asset struct {
	Name string `json:"name"`
	URL  string `json:"browser_download_url"`
	Size int64  `json:"size"`
}

type Release struct {
	Tag    string  `json:"tag_name"`
	Name   string  `json:"name"`
	URL    string  `json:"html_url"`
	Notes  string  `json:"body"`
	Draft  bool    `json:"draft"`
	Pre    bool    `json:"prerelease"`
	Assets []Asset `json:"assets"`
}

// Asset finds a release file by exact name.
func (r Release) Asset(name string) (Asset, bool) {
	for _, a := range r.Assets {
		if a.Name == name {
			return a, true
		}
	}
	return Asset{}, false
}

// Status is what the UI shows.
type Status struct {
	Current    string    `json:"current"`
	Latest     string    `json:"latest,omitempty"`
	Available  bool      `json:"available"`
	Comparable bool      `json:"comparable"` // false for dev builds: we cannot tell
	URL        string    `json:"url,omitempty"`
	Notes      string    `json:"notes,omitempty"`
	CheckedAt  time.Time `json:"checked_at"`
	Signed     bool      `json:"signed"` // this build can authenticate releases
	Error      string    `json:"error,omitempty"`
}

// Checker fetches the latest release and remembers the last result.
type Checker struct {
	Repo    string
	APIBase string
	Current string
	Client  *http.Client

	mu   sync.Mutex
	last Status
}

func NewChecker(repo, current string) *Checker {
	if repo == "" {
		repo = DefaultRepo
	}
	return &Checker{Repo: repo, APIBase: DefaultAPI, Current: current,
		Client: &http.Client{Timeout: 10 * time.Second}}
}

// Last returns the most recent result without any network access.
func (c *Checker) Last() Status {
	if c == nil {
		return Status{Error: "update checks are not configured"}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	s := c.last
	s.Current, s.Signed = c.Current, PublicKey != ""
	_, s.Comparable = ParseVersion(c.Current)
	return s
}

// Check asks the release API for the newest non-draft, non-prerelease version.
func (c *Checker) Check(ctx context.Context) Status {
	st := Status{Current: c.Current, CheckedAt: time.Now().UTC(), Signed: PublicKey != ""}
	_, st.Comparable = ParseVersion(c.Current)

	rel, err := c.Latest(ctx)
	if errors.Is(err, ErrNoRelease) {
		// No published release: for a build made from source, compare with the newest commit.
		if sha, cerr := c.latestCommit(ctx); cerr == nil {
			st.Latest = "dev-" + sha
			st.Comparable = strings.HasPrefix(c.Current, "dev-")
			st.Available = st.Comparable && c.Current != st.Latest
			st.Notes = "No release has been published yet; comparing with the newest source commit."
			err = nil
			c.mu.Lock()
			c.last = st
			c.mu.Unlock()
			return st
		}
		st.Error = "No release has been published for this project yet, so there is nothing to compare with."
	} else if err != nil {
		st.Error = err.Error()
	} else {
		st.Latest, st.URL, st.Notes = rel.Tag, rel.URL, truncate(rel.Notes, 2000)
		if cmp, ok := Compare(c.Current, rel.Tag); ok {
			st.Available = cmp < 0
		}
	}
	c.mu.Lock()
	c.last = st
	c.mu.Unlock()
	return st
}

// ErrNoRelease means the repository has no published release.
var ErrNoRelease = errors.New("no published release found")

// latestCommit returns the short SHA of the newest commit on the default branch.
func (c *Checker) latestCommit(ctx context.Context) (string, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", c.APIBase+"/repos/"+c.Repo+"/commits/HEAD", nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "ovpn-panel-update-check")
	resp, err := c.Client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("release server answered %d", resp.StatusCode)
	}
	var v struct {
		SHA string `json:"sha"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxAPIBody)).Decode(&v); err != nil || len(v.SHA) < 7 {
		return "", errors.New("unreadable commit data")
	}
	return v.SHA[:7], nil
}

// Latest returns the latest published release.
func (c *Checker) Latest(ctx context.Context) (Release, error) {
	if !ValidRepo(c.Repo) {
		return Release{}, errors.New("invalid update repository")
	}
	req, err := http.NewRequestWithContext(ctx, "GET", c.APIBase+"/repos/"+c.Repo+"/releases/latest", nil)
	if err != nil {
		return Release{}, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "ovpn-panel-update-check") // generic: no version, no host
	resp, err := c.Client.Do(req)
	if err != nil {
		return Release{}, fmt.Errorf("could not reach the release server: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return Release{}, ErrNoRelease
	}
	if resp.StatusCode != http.StatusOK {
		return Release{}, fmt.Errorf("release server answered %d", resp.StatusCode)
	}
	var rel Release
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxAPIBody)).Decode(&rel); err != nil {
		return Release{}, errors.New("unreadable release data")
	}
	if rel.Draft || rel.Pre || rel.Tag == "" {
		return Release{}, errors.New("latest release is a draft or pre-release")
	}
	return rel, nil
}

func truncate(s string, n int) string {
	if len(s) > n {
		return s[:n] + "…"
	}
	return s
}

// ---- versions -------------------------------------------------------------------

// ParseVersion reads "v1.2.3" or "1.2.3" (a "-suffix" is ignored). "dev" and anything
// else is not comparable.
func ParseVersion(s string) ([3]int, bool) {
	s = strings.TrimPrefix(strings.TrimSpace(s), "v")
	if i := strings.IndexAny(s, "-+"); i >= 0 {
		s = s[:i]
	}
	parts := strings.Split(s, ".")
	if len(parts) < 2 || len(parts) > 3 {
		return [3]int{}, false
	}
	var v [3]int
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return [3]int{}, false
		}
		v[i] = n
	}
	return v, true
}

// Compare returns -1, 0 or 1 (a older, equal, newer than b); ok is false if either side
// is not a version number (for example a development build).
func Compare(a, b string) (int, bool) {
	va, ok1 := ParseVersion(a)
	vb, ok2 := ParseVersion(b)
	if !ok1 || !ok2 {
		return 0, false
	}
	for i := 0; i < 3; i++ {
		if va[i] != vb[i] {
			if va[i] < vb[i] {
				return -1, true
			}
			return 1, true
		}
	}
	return 0, true
}

// NormalizeTag strips a leading "v" and surrounding space so "v1.2.3" equals "1.2.3".
func NormalizeTag(s string) string { return strings.TrimPrefix(strings.TrimSpace(s), "v") }

// ---- verification ---------------------------------------------------------------

// AssetName is the release file name for this platform, e.g. ovpn-panel-linux-amd64.
func AssetName(goos, goarch string) string { return "ovpn-panel-" + goos + "-" + goarch }

// ChecksumFor finds the SHA-256 for name in a "sha256sum"-style file.
func ChecksumFor(sums, name string) (string, error) {
	for _, line := range strings.Split(sums, "\n") {
		f := strings.Fields(strings.TrimSpace(line))
		if len(f) == 2 && strings.TrimPrefix(f[1], "*") == name && len(f[0]) == 64 {
			return strings.ToLower(f[0]), nil
		}
	}
	return "", fmt.Errorf("no checksum listed for %s", name)
}

// VerifyChecksum compares data against an expected hex SHA-256.
func VerifyChecksum(data []byte, wantHex string) error {
	sum := sha256.Sum256(data)
	got := hex.EncodeToString(sum[:])
	if !strings.EqualFold(got, strings.TrimSpace(wantHex)) {
		return fmt.Errorf("checksum mismatch: expected %s, got %s", wantHex, got)
	}
	return nil
}

// VerifySignature checks an Ed25519 signature (base64) over msg with the embedded key.
func VerifySignature(msg []byte, sigB64 string) error {
	return VerifySignatureWith(PublicKey, msg, sigB64)
}

func VerifySignatureWith(pubB64 string, msg []byte, sigB64 string) error {
	if pubB64 == "" {
		return errors.New("this build has no release signing key")
	}
	pub, err := base64.StdEncoding.DecodeString(strings.TrimSpace(pubB64))
	if err != nil || len(pub) != ed25519.PublicKeySize {
		return errors.New("the embedded signing key is invalid")
	}
	sig, err := base64.StdEncoding.DecodeString(strings.TrimSpace(sigB64))
	if err != nil || len(sig) != ed25519.SignatureSize {
		return errors.New("the signature is malformed")
	}
	if !ed25519.Verify(pub, msg, sig) {
		return errors.New("signature does not match: the release was not signed with the trusted key")
	}
	return nil
}

// Fetch downloads a URL over HTTPS with a size cap.
func Fetch(ctx context.Context, client *http.Client, url string, max int64) ([]byte, error) {
	if !strings.HasPrefix(url, "https://") {
		return nil, errors.New("refusing a non-HTTPS download URL")
	}
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "ovpn-panel-update-check")
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("download answered %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, max+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > max {
		return nil, errors.New("download is larger than allowed")
	}
	return data, nil
}

// MaxBinary is the largest binary the installer will accept.
const MaxBinary = maxBinaryBody
