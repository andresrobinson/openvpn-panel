package gate

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/cptn73m0/openvpn-panel/internal/db"
	"github.com/cptn73m0/openvpn-panel/internal/middleware"
)

func writeCert(t *testing.T, dir string, notAfter time.Time) (string, string) {
	t.Helper()
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	tpl := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "panel.example.com"},
		DNSNames: []string{"panel.example.com"}, NotBefore: time.Now().Add(-time.Hour), NotAfter: notAfter,
	}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	kb, _ := x509.MarshalECPrivateKey(key)
	cp, kp := filepath.Join(dir, "c.pem"), filepath.Join(dir, "k.pem")
	os.WriteFile(cp, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o600)
	os.WriteFile(kp, pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: kb}), 0o600)
	return cp, kp
}

func find(r Result, id string) Check {
	for _, c := range r.Checks {
		if c.ID == id {
			return c
		}
	}
	return Check{}
}

func TestGateBehaviouralChecksPass(t *testing.T) {
	middleware.SetJWTSecret(strings.Repeat("s", 40))
	res := Evaluate(Inputs{})
	for _, id := range []string{"route_auth", "verify_local", "rate_limit", "lockout", "session_revoke",
		"password_policy", "input_validation", "audit", "body_limit", "headers", "cors", "jwt_secret"} {
		if c := find(res, id); !c.Pass {
			t.Errorf("%s failed: %+v", id, c)
		}
	}
	if res.Pass {
		t.Error("without TLS the gate must not pass")
	}
	if c := find(res, "tls"); c.Pass {
		t.Errorf("tls should fail when not configured: %+v", c)
	}
}

func TestGateBlocksUntilEveryAdminHasMFAAndTLSIsValid(t *testing.T) {
	middleware.SetJWTSecret(strings.Repeat("s", 40))
	dir := t.TempDir()
	st, err := db.Open(filepath.Join(dir, "p.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	id, _ := st.AdminCreate("root", "hash")
	cert, key := writeCert(t, dir, time.Now().Add(90*24*time.Hour))

	res := Evaluate(Inputs{Store: st, TLSCertPath: cert, TLSKeyPath: key, Hostname: "panel.example.com"})
	if res.Pass || find(res, "mfa").Pass {
		t.Fatalf("must fail without MFA: %+v", res.Missing)
	}
	if !find(res, "tls").Pass {
		t.Fatalf("tls: %+v", find(res, "tls"))
	}

	st.AdminEnableTotp(id, "JBSWY3DPEHPK3PXP")
	res = Evaluate(Inputs{Store: st, TLSCertPath: cert, TLSKeyPath: key, Hostname: "panel.example.com"})
	if !res.Pass {
		t.Fatalf("expected pass, missing: %v", res.Missing)
	}

	res = Evaluate(Inputs{Store: st, TLSCertPath: cert, TLSKeyPath: key, Hostname: "other.example.com"})
	if res.Pass || find(res, "tls").Pass {
		t.Fatal("wrong hostname must fail")
	}

	expired, ekey := writeCert(t, dir, time.Now().Add(48*time.Hour))
	if res = Evaluate(Inputs{Store: st, TLSCertPath: expired, TLSKeyPath: ekey}); find(res, "tls").Pass {
		t.Fatal("certificate expiring within 7 days must fail")
	}
}

func TestWeakSecretFails(t *testing.T) {
	middleware.SetJWTSecret("short")
	if c := find(Evaluate(Inputs{}), "jwt_secret"); c.Pass {
		t.Fatal("short secret must fail")
	}
	middleware.SetJWTSecret(strings.Repeat("s", 40))
}
