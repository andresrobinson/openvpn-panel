package update

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func testPaths(t *testing.T) Paths {
	d := t.TempDir()
	return Paths{Request: filepath.Join(d, "update-request"), State: filepath.Join(d, "state", "status.json"), Unit: filepath.Join(d, "x.path")}
}

func TestRequestRoundTripAndExclusive(t *testing.T) {
	p := testPaths(t)
	if p.Installed() || p.Pending() {
		t.Fatal("fresh paths must be neither installed nor pending")
	}
	if err := p.WriteRequest(Request{AllowUnsigned: true, By: "a", At: time.Now()}); err != nil {
		t.Fatal(err)
	}
	if !p.Pending() {
		t.Fatal("request should be pending")
	}
	if err := p.WriteRequest(Request{}); err == nil {
		t.Fatal("a second request must be refused while one is waiting")
	}
	r, err := p.TakeRequest()
	if err != nil || !r.AllowUnsigned || r.By != "a" {
		t.Fatalf("take: %+v %v", r, err)
	}
	if p.Pending() {
		t.Fatal("request must be consumed")
	}
	if entries, _ := os.ReadDir(filepath.Dir(p.Request)); len(entries) != 0 {
		t.Fatalf("temporary files left behind: %v", entries)
	}
}

func TestTakeRequestRejectsOversizeAndSymlink(t *testing.T) {
	p := testPaths(t)
	os.WriteFile(p.Request, make([]byte, 5000), 0o600)
	if _, err := p.TakeRequest(); err == nil {
		t.Fatal("an oversize request must be rejected")
	}
	if p.Pending() {
		t.Fatal("a rejected request must still be removed")
	}
	target := filepath.Join(t.TempDir(), "secret")
	os.WriteFile(target, []byte(`{"allow_unsigned":true}`), 0o600)
	if err := os.Symlink(target, p.Request); err != nil {
		t.Skip("symlinks unavailable")
	}
	if _, err := p.TakeRequest(); err == nil {
		t.Fatal("a symlink must not be followed")
	}
	if _, err := os.Stat(target); err != nil {
		t.Fatal("the symlink target must be left alone")
	}
}

func TestStatusRoundTrip(t *testing.T) {
	p := testPaths(t)
	if s, err := p.ReadStatus(); s != nil || err != nil {
		t.Fatalf("no status yet: %v %v", s, err)
	}
	if err := p.WriteStatus(InstallStatus{State: "failed", Message: "boom"}); err != nil {
		t.Fatal(err)
	}
	s, err := p.ReadStatus()
	if err != nil || s.State != "failed" || s.Message != "boom" {
		t.Fatalf("%+v %v", s, err)
	}
}
