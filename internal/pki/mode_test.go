package pki

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestReadOnlyByDefaultCreatesNothing(t *testing.T) {
	dir := t.TempDir()
	p := NewPKI(dir)
	if err := p.Apply(ModeReadOnly, ""); err != nil {
		t.Fatal(err)
	}
	if p.CanSign() || p.Mode() != ModeReadOnly {
		t.Fatal("expected read-only without signing")
	}
	if _, err := os.Stat(filepath.Join(dir, "ca.crt")); err == nil {
		t.Fatal("read-only mode must not create a CA")
	}
	if _, _, _, _, _, err := p.GenerateClientCert("x"); !errors.Is(err, ErrNoCA) {
		t.Fatalf("want ErrNoCA, got %v", err)
	}
	if p.CACertPEM() != nil {
		t.Fatal("no CA cert expected")
	}
}

func TestNewThenManagedAndNewRefusedWhenCAExists(t *testing.T) {
	dir := t.TempDir()
	p := NewPKI(dir)
	if err := p.Apply(ModeManaged, "pw"); err == nil {
		t.Fatal("managed must fail without a CA")
	}
	if err := p.Apply(ModeNew, "pw"); err != nil {
		t.Fatal(err)
	}
	if !p.CanSign() {
		t.Fatal("new CA should be able to sign")
	}

	p2 := NewPKI(dir)
	if err := p2.Apply(ModeNew, "pw"); err == nil {
		t.Fatal("new must refuse when a CA exists")
	}
	if err := p2.Apply(ModeManaged, "wrong"); err == nil {
		t.Fatal("wrong passphrase must fail")
	}
	if err := p2.Apply(ModeManaged, "pw"); err != nil || !p2.CanSign() {
		t.Fatalf("managed load failed: %v", err)
	}
	if err := p2.Apply(ModeReadOnly, ""); err != nil || p2.CanSign() {
		t.Fatal("switch back to read-only should drop the key")
	}
}
