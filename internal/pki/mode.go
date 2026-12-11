package pki

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// Mode says what the panel may do with the certificate authority.
type Mode string

const (
	// ModeReadOnly never loads or creates a CA: inventory and monitoring only.
	ModeReadOnly Mode = "readonly"
	// ModeManaged loads an existing CA (cert + key) from the PKI directory.
	ModeManaged Mode = "managed"
	// ModeNew creates a brand-new CA; refused when one already exists.
	ModeNew Mode = "new"
)

var ErrNoCA = errors.New("PKI is read-only: no CA is loaded")

func ParseMode(s string) (Mode, bool) {
	switch Mode(s) {
	case ModeReadOnly, ModeManaged, ModeNew, ModeEasyRSA:
		return Mode(s), true
	}
	return "", false
}

// Mode returns the active mode (read-only until a CA is loaded or created).
func (p *PKI) Mode() Mode {
	p.mu.RLock()
	defer p.mu.RUnlock()
	if p.mode == "" {
		return ModeReadOnly
	}
	return p.mode
}

// CanSign reports whether a CA key is loaded and certificates can be issued.
func (p *PKI) CanSign() bool {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.ext != nil || (p.CACert != nil && p.CAKey != nil)
}

// CAExists reports whether ca.crt is already present in the PKI directory.
func (p *PKI) CAExists() bool {
	_, err := os.Stat(filepath.Join(p.BaseDir, "ca.crt"))
	return err == nil
}

// Apply switches the PKI to the given mode. It never touches an existing CA unless
// the mode is managed (read only), and creates one only for ModeNew.
func (p *PKI) Apply(mode Mode, passphrase string) error {
	if mode == ModeEasyRSA {
		return errors.New("easyrsa mode needs a helper connection: use UseExternal")
	}
	p.mu.Lock()
	p.ext = nil
	p.mu.Unlock()
	switch mode {
	case ModeReadOnly:
		p.mu.Lock()
		p.CACert, p.CAKey, p.mode = nil, nil, ModeReadOnly
		p.mu.Unlock()
		return nil
	case ModeManaged:
		if !p.CAExists() {
			return fmt.Errorf("no CA found in %s", p.BaseDir)
		}
		if err := p.LoadCA(passphrase); err != nil {
			return err
		}
	case ModeNew:
		if p.CAExists() {
			return fmt.Errorf("a CA already exists in %s: refusing to create a new one", p.BaseDir)
		}
		if err := p.CreateCA(filepath.Join(p.BaseDir, "ca.crt"), filepath.Join(p.BaseDir, "ca.key"), passphrase); err != nil {
			return err
		}
	default:
		return fmt.Errorf("unknown pki mode %q", mode)
	}
	p.mu.Lock()
	p.mode = mode
	p.mu.Unlock()
	return nil
}
