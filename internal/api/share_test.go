package api

import (
	"strings"
	"testing"
	"time"
)

func TestShareLinksAreSingleUseAndExpire(t *testing.T) {
	s := newShareStore()
	tok, ok := s.create(7, "alice")
	if !ok || len(tok) < 40 {
		t.Fatalf("token %q", tok)
	}
	if e, ok := s.take(tok); !ok || e.userID != 7 {
		t.Fatal("first use must work")
	}
	if _, ok := s.take(tok); ok {
		t.Fatal("a link must not work twice")
	}
	if _, ok := s.take("guess"); ok {
		t.Fatal("unknown token")
	}

	tok, _ = s.create(8, "bob")
	for k, e := range s.m {
		e.expires = time.Now().Add(-time.Second)
		s.m[k] = e
	}
	if _, ok := s.take(tok); ok {
		t.Fatal("expired link must be refused")
	}
	if len(s.m) != 0 {
		t.Fatal("a refused link must still be consumed")
	}
	for k := range s.m { // tokens are not stored in the clear
		if k == tok {
			t.Fatal("token stored in clear")
		}
	}
}

func TestShareStoreIsBounded(t *testing.T) {
	s := newShareStore()
	for i := 0; i < 200; i++ {
		if _, ok := s.create(1, "x"); !ok {
			t.Fatalf("refused at %d", i)
		}
	}
	if _, ok := s.create(1, "x"); ok {
		t.Fatal("must refuse beyond the cap")
	}
}

func TestRenewedName(t *testing.T) {
	d := time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC)
	if got := renewedName("alice", d); got != "alice-r20261211" {
		t.Fatal(got)
	}
	if got := renewedName("alice-r20250101", d); got != "alice-r20261211" {
		t.Fatal(got)
	}
	long := renewedName(strings.Repeat("a", 64), d)
	if len(long) != 64 || !strings.HasSuffix(long, "-r20261211") {
		t.Fatal(long)
	}
}
