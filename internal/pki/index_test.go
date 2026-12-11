package pki

import (
	"os"
	"path/filepath"
	"testing"
)

func TestReadIndex(t *testing.T) {
	dir := t.TempDir()
	idx := "V\t491231235959Z\t\t0A1B\tunknown\t/CN=alice\n" +
		"R\t491231235959Z\t260101120000Z,keyCompromise\t0A1C\tunknown\t/CN=bob\n" +
		"V\t200101000000Z\t\t0A1D\tunknown\t/CN=old\n" +
		"garbage line\n"
	if err := os.WriteFile(filepath.Join(dir, "index.txt"), []byte(idx), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := ReadIndex(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 {
		t.Fatalf("want 3 entries, got %d", len(got))
	}
	if got[0].CommonName != "alice" || got[0].Status != "valid" || got[0].SerialHex != "A1B" {
		t.Errorf("alice: %+v", got[0])
	}
	if got[1].Status != "revoked" || got[1].RevokedAt.IsZero() {
		t.Errorf("bob: %+v", got[1])
	}
	if got[2].Status != "expired" {
		t.Errorf("valid-but-past-expiry must read as expired: %+v", got[2])
	}
}

func TestReadIndexIgnoresPathTraversalInCN(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "index.txt"), []byte("V\t491231235959Z\t\t01\tunknown\t/CN=../../etc/passwd\n"), 0o644)
	got, err := ReadIndex(dir)
	if err != nil || len(got) != 1 {
		t.Fatalf("err=%v got=%v", err, got)
	}
	if got[0].Fingerprint != "" {
		t.Fatal("must not read files outside issued/")
	}
}
