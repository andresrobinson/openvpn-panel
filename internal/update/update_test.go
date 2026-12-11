package update

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCompareVersions(t *testing.T) {
	cases := []struct {
		a, b string
		want int
		ok   bool
	}{
		{"v0.2.0", "v0.3.0", -1, true},
		{"1.10.0", "1.9.9", 1, true},
		{"v1.0.0", "1.0.0", 0, true},
		{"0.2.0-3-gabc123", "0.2.1", -1, true},
		{"dev", "v1.0.0", 0, false},
		{"v1.0.0", "latest", 0, false},
	}
	for _, c := range cases {
		got, ok := Compare(c.a, c.b)
		if got != c.want || ok != c.ok {
			t.Errorf("Compare(%q,%q) = %d,%v want %d,%v", c.a, c.b, got, ok, c.want, c.ok)
		}
	}
}

func TestCheckerReportsAvailableAndSendsNothingAboutTheInstall(t *testing.T) {
	var gotUA, gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotUA, gotPath = r.UserAgent(), r.URL.Path
		if len(r.URL.RawQuery) != 0 || r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" {
			t.Errorf("request must carry no query, auth or cookies")
		}
		w.Write([]byte(`{"tag_name":"v0.3.0","html_url":"https://example.test/r","body":"notes","assets":[{"name":"ovpn-panel-linux-amd64","browser_download_url":"https://example.test/b"}]}`))
	}))
	defer srv.Close()

	c := NewChecker("owner/repo", "v0.2.0")
	c.APIBase = srv.URL
	st := c.Check(context.Background())
	if st.Error != "" || !st.Available || st.Latest != "v0.3.0" {
		t.Fatalf("status: %+v", st)
	}
	if gotUA != "ovpn-panel-update-check" || gotPath != "/repos/owner/repo/releases/latest" {
		t.Errorf("ua=%q path=%q", gotUA, gotPath)
	}
	if c.Last().Latest != "v0.3.0" {
		t.Error("last result not remembered")
	}
}

func TestDevBuildIsNeverToldAnUpdateIsAvailable(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"tag_name":"v9.9.9"}`))
	}))
	defer srv.Close()
	c := NewChecker("owner/repo", "dev")
	c.APIBase = srv.URL
	st := c.Check(context.Background())
	if st.Available || st.Comparable || st.Latest != "v9.9.9" {
		t.Errorf("%+v", st)
	}
}

func TestCheckerRejectsBadRepoDraftsAndErrors(t *testing.T) {
	c := NewChecker("../../etc", "v1.0.0")
	if st := c.Check(context.Background()); st.Error == "" {
		t.Error("invalid repo must fail")
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"tag_name":"v2.0.0","prerelease":true}`))
	}))
	defer srv.Close()
	c = NewChecker("o/r", "v1.0.0")
	c.APIBase = srv.URL
	if st := c.Check(context.Background()); st.Available || st.Error == "" {
		t.Errorf("pre-release must be ignored: %+v", st)
	}
}

func TestChecksumAndSignature(t *testing.T) {
	data := []byte("binary-bytes")
	sums := "deadbeef  other\n" + "5bfb3c1a1e2a4e8d1b3a6b2c4f3a0b7a9d1c2e3f4a5b6c7d8e9f0a1b2c3d4e5f  ovpn-panel-linux-amd64\n"
	if _, err := ChecksumFor(sums, "ovpn-panel-linux-amd64"); err != nil {
		t.Fatal(err)
	}
	if _, err := ChecksumFor(sums, "missing"); err == nil {
		t.Fatal("missing name must error")
	}
	if VerifyChecksum(data, strings.Repeat("0", 64)) == nil {
		t.Fatal("wrong checksum must fail")
	}

	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	pubB64 := base64.StdEncoding.EncodeToString(pub)
	sig := base64.StdEncoding.EncodeToString(ed25519.Sign(priv, []byte(sums)))
	if err := VerifySignatureWith(pubB64, []byte(sums), sig); err != nil {
		t.Fatal(err)
	}
	if VerifySignatureWith(pubB64, []byte(sums+"tampered"), sig) == nil {
		t.Fatal("tampered checksums must fail")
	}
	if VerifySignatureWith("", []byte(sums), sig) == nil {
		t.Fatal("no key must not verify")
	}
	otherPub, _, _ := ed25519.GenerateKey(rand.Reader)
	if VerifySignatureWith(base64.StdEncoding.EncodeToString(otherPub), []byte(sums), sig) == nil {
		t.Fatal("wrong key must fail")
	}
}

func TestFetchRefusesHTTPAndOversize(t *testing.T) {
	if _, err := Fetch(context.Background(), http.DefaultClient, "http://example.test/x", 10); err == nil {
		t.Fatal("plain http must be refused")
	}
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(strings.Repeat("a", 100)))
	}))
	defer srv.Close()
	if _, err := Fetch(context.Background(), srv.Client(), srv.URL, 10); err == nil {
		t.Fatal("oversize download must be refused")
	}
	if b, err := Fetch(context.Background(), srv.Client(), srv.URL, 1000); err != nil || len(b) != 100 {
		t.Fatalf("%v %d", err, len(b))
	}
}

func TestNoReleaseFallsBackToNewestCommitForSourceBuilds(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/releases/latest") {
			http.NotFound(w, r)
			return
		}
		w.Write([]byte(`{"sha":"abcdef1234567890"}`))
	}))
	defer srv.Close()

	c := NewChecker("o/r", "dev-c91b199")
	c.APIBase = srv.URL
	if st := c.Check(context.Background()); !st.Available || st.Latest != "dev-abcdef1" || st.Error != "" {
		t.Errorf("newer commit must be offered: %+v", st)
	}
	c = NewChecker("o/r", "dev-abcdef1")
	c.APIBase = srv.URL
	if st := c.Check(context.Background()); st.Available || !st.Comparable {
		t.Errorf("same commit must be up to date: %+v", st)
	}
	c = NewChecker("o/r", "dev")
	c.APIBase = srv.URL
	if st := c.Check(context.Background()); st.Available {
		t.Errorf("an unknown build is never told an update exists: %+v", st)
	}
}
