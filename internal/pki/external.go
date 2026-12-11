package pki

import (
	"errors"
	"time"
)

// ModeEasyRSA means certificates are issued and revoked in an existing Easy-RSA PKI by a
// separate, privileged helper process. The panel itself never holds the CA key.
const ModeEasyRSA Mode = "easyrsa"

// ProfileOptions are the client-visible server settings written into a .ovpn file.
type ProfileOptions struct {
	Host  string
	Port  int
	Proto string
}

// ClientCert describes a freshly issued client certificate (no key material).
type ClientCert struct {
	SerialHex   string
	Fingerprint string
	ExpiresAt   string // "2006-01-02 15:04:05", like the built-in CA
}

// RevokeResult reports what a revocation actually did.
type RevokeResult struct {
	SerialHex string
	Already   bool     // it was revoked before
	Notes     []string // human-readable steps and confirmations
}

// External is the privileged side that owns the CA key (the Easy-RSA helper).
type External interface {
	Status() error
	Issue(cn string) (ClientCert, error)
	Profile(cn string, o ProfileOptions) ([]byte, error)
	Revoke(cn string) (RevokeResult, error)
	Inventory() ([]IndexEntry, error)
}

var ErrNoExternal = errors.New("no certificate helper is connected")

// UseExternal switches to Easy-RSA mode. It refuses unless the helper answers and reports
// itself healthy, so the panel can never claim a capability it does not have.
func (p *PKI) UseExternal(ext External) error {
	if ext == nil {
		return ErrNoExternal
	}
	if err := ext.Status(); err != nil {
		return err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.CACert, p.CAKey = nil, nil
	p.ext, p.mode = ext, ModeEasyRSA
	return nil
}

// External returns the helper client, or nil when the CA is internal or read-only.
func (p *PKI) External() External {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.ext
}

// Time layout shared with the built-in CA.
const ExpiryLayout = "2006-01-02 15:04:05"

func FormatExpiry(t time.Time) string { return t.UTC().Format(ExpiryLayout) }
