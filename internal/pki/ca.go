package pki

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"sync"
	"time"
)

const (
	DefaultKeySize = 2048
	CADays         = 3650
	ServerDays     = 1825
	ClientDays     = 1095
)

type PKI struct {
	BaseDir string
	CAKey   *rsa.PrivateKey
	CACert  *x509.Certificate

	mu   sync.RWMutex // guards CAKey, CACert, mode and ext
	mode Mode
	ext  External // set in Easy-RSA mode

	// HelperSocket is where the certificate helper listens (empty = not installed).
	HelperSocket string
}

func NewPKI(baseDir string) *PKI {
	return &PKI{BaseDir: baseDir}
}

func (p *PKI) LoadOrCreateCA(passphrase string) error {
	certPath := filepath.Join(p.BaseDir, "ca.crt")
	keyPath := filepath.Join(p.BaseDir, "ca.key")

	if _, err := os.Stat(certPath); err == nil && p.CACert == nil {
		return p.LoadCA(passphrase)
	}

	return p.CreateCA(certPath, keyPath, passphrase)
}

func (p *PKI) LoadCA(passphrase string) error {
	certPath := filepath.Join(p.BaseDir, "ca.crt")
	keyPath := filepath.Join(p.BaseDir, "ca.key")

	certBytes, err := os.ReadFile(certPath)
	if err != nil {
		return fmt.Errorf("read ca.crt: %w", err)
	}
	block, _ := pem.Decode(certBytes)
	if block == nil {
		return fmt.Errorf("decode ca.crt pem")
	}
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return fmt.Errorf("parse ca.crt: %w", err)
	}

	keyBytes, err := os.ReadFile(keyPath)
	if err != nil {
		return fmt.Errorf("read ca.key: %w", err)
	}
	keyBlock, _ := pem.Decode(keyBytes)
	if keyBlock == nil {
		return fmt.Errorf("decode ca.key pem")
	}

	var keyBytesDec []byte
	if x509.IsEncryptedPEMBlock(keyBlock) {
		keyBytesDec, err = x509.DecryptPEMBlock(keyBlock, []byte(passphrase))
		if err != nil {
			return fmt.Errorf("decrypt ca.key: %w", err)
		}
	} else {
		keyBytesDec = keyBlock.Bytes
	}

	key, err := x509.ParsePKCS1PrivateKey(keyBytesDec)
	if err != nil {
		return fmt.Errorf("parse ca.key: %w", err)
	}
	p.mu.Lock()
	p.CACert, p.CAKey = cert, key
	p.mu.Unlock()
	return nil
}

func (p *PKI) CreateCA(certPath, keyPath, passphrase string) error {
	key, err := rsa.GenerateKey(rand.Reader, DefaultKeySize)
	if err != nil {
		return fmt.Errorf("generate ca key: %w", err)
	}
	serial, err := randomSerial()
	if err != nil {
		return err
	}

	tpl := &x509.Certificate{
		SerialNumber: serial,
		Subject: pkix.Name{
			CommonName:   "OpenVPN Panel CA",
			Organization: []string{"OVPN Panel"},
		},
		NotBefore:             time.Now(),
		NotAfter:              time.Now().AddDate(0, 0, CADays),
		IsCA:                  true,
		BasicConstraintsValid: true,
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
	}

	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, &key.PublicKey, key)
	if err != nil {
		return fmt.Errorf("create ca cert: %w", err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		return err
	}

	if err := os.MkdirAll(p.BaseDir, 0700); err != nil {
		return err
	}

	certOut, _ := os.Create(certPath)
	defer certOut.Close()
	pem.Encode(certOut, &pem.Block{Type: "CERTIFICATE", Bytes: der})

	keyBlock := &pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)}
	if passphrase != "" {
		encBlock, err := x509.EncryptPEMBlock(rand.Reader, keyBlock.Type, keyBlock.Bytes,
			[]byte(passphrase), x509.PEMCipherAES256)
		if err != nil {
			return fmt.Errorf("encrypt ca key: %w", err)
		}
		keyBlock = encBlock
	}
	keyOut, _ := os.Create(keyPath)
	defer keyOut.Close()
	pem.Encode(keyOut, keyBlock)

	p.mu.Lock()
	p.CAKey, p.CACert = key, cert
	p.mu.Unlock()
	return nil
}

func (p *PKI) GenerateClientCert(cn string) (certPEM, keyPEM []byte, serialHex string, fingerprint string, expiresAt string, err error) {
	p.mu.RLock()
	defer p.mu.RUnlock()
	if p.CACert == nil || p.CAKey == nil {
		return nil, nil, "", "", "", ErrNoCA
	}
	key, err := rsa.GenerateKey(rand.Reader, DefaultKeySize)
	if err != nil {
		return nil, nil, "", "", "", fmt.Errorf("generate client key: %w", err)
	}
	serial, err := randomSerial()
	if err != nil {
		return nil, nil, "", "", "", err
	}
	expires := time.Now().AddDate(0, 0, ClientDays)

	tpl := &x509.Certificate{
		SerialNumber: serial,
		Subject: pkix.Name{
			CommonName: cn,
		},
		NotBefore:             time.Now(),
		NotAfter:              expires,
		KeyUsage:              x509.KeyUsageDigitalSignature,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth},
		BasicConstraintsValid: true,
	}

	der, err := x509.CreateCertificate(rand.Reader, tpl, p.CACert, &key.PublicKey, p.CAKey)
	if err != nil {
		return nil, nil, "", "", "", fmt.Errorf("create client cert: %w", err)
	}

	certPEM = pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyPEM = pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)})

	serialHex = fmt.Sprintf("%X", serial)
	expiresAt = expires.Format("2006-01-02 15:04:05")

	h := sha256.Sum256(der)
	fingerprint = fmt.Sprintf("%X", h)

	return certPEM, keyPEM, serialHex, fingerprint, expiresAt, nil
}

func (p *PKI) GenerateServerCert(cn string) (certPEM, keyPEM []byte, serialHex string, expiresAt string, err error) {
	p.mu.RLock()
	defer p.mu.RUnlock()
	if p.CACert == nil || p.CAKey == nil {
		return nil, nil, "", "", ErrNoCA
	}
	key, err := rsa.GenerateKey(rand.Reader, DefaultKeySize)
	if err != nil {
		return nil, nil, "", "", fmt.Errorf("generate server key: %w", err)
	}
	serial, err := randomSerial()
	if err != nil {
		return nil, nil, "", "", err
	}
	expires := time.Now().AddDate(0, 0, ServerDays)

	tpl := &x509.Certificate{
		SerialNumber: serial,
		Subject: pkix.Name{
			CommonName: cn,
		},
		NotBefore:             time.Now(),
		NotAfter:              expires,
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		DNSNames:              []string{cn},
	}

	der, err := x509.CreateCertificate(rand.Reader, tpl, p.CACert, &key.PublicKey, p.CAKey)
	if err != nil {
		return nil, nil, "", "", fmt.Errorf("create server cert: %w", err)
	}

	certPEM = pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyPEM = pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)})

	serialHex = fmt.Sprintf("%X", serial)
	expiresAt = expires.Format("2006-01-02 15:04:05")

	return certPEM, keyPEM, serialHex, expiresAt, nil
}

func (p *PKI) GenerateCRL(revokedCertSerials []*big.Int) ([]byte, error) {
	p.mu.RLock()
	defer p.mu.RUnlock()
	if p.CACert == nil || p.CAKey == nil {
		return nil, ErrNoCA
	}
	var revokedList []pkix.RevokedCertificate
	now := time.Now()

	for _, serial := range revokedCertSerials {
		revokedList = append(revokedList, pkix.RevokedCertificate{
			SerialNumber:   serial,
			RevocationTime: now,
		})
	}

	crl, err := p.CACert.CreateCRL(rand.Reader, p.CAKey, revokedList, now, now.AddDate(0, 0, 30))
	if err != nil {
		return nil, fmt.Errorf("create crl: %w", err)
	}

	return pem.EncodeToMemory(&pem.Block{Type: "X509 CRL", Bytes: crl}), nil
}

func (p *PKI) CAWrappedKey() ([]byte, error) {
	p.mu.RLock()
	defer p.mu.RUnlock()
	if p.CAKey == nil {
		return nil, ErrNoCA
	}
	return x509.MarshalPKCS8PrivateKey(p.CAKey)
}

// CACertPEM returns the CA certificate in PEM form, or nil when no CA is loaded.
func (p *PKI) CACertPEM() []byte {
	p.mu.RLock()
	defer p.mu.RUnlock()
	if p.CACert == nil {
		return nil
	}
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: p.CACert.Raw})
}

func randomSerial() (*big.Int, error) {
	limit := new(big.Int).Lsh(big.NewInt(1), 128)
	s, err := rand.Int(rand.Reader, limit)
	return s, err
}

func ParseSerialHex(h string) (*big.Int, bool) {
	s := new(big.Int)
	s, ok := s.SetString(h, 16)
	return s, ok
}

func WriteCert(dir, cn string, certPEM, keyPEM []byte) error {
	if err := os.MkdirAll(filepath.Join(dir, "issued"), 0700); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Join(dir, "private"), 0700); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "issued", cn+".crt"), certPEM, 0644); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "private", cn+".key"), keyPEM, 0600); err != nil {
		return err
	}
	return nil
}

var RevokedSerialStrings []string

func RevokeSerial(h string) error {
	RevokedSerialStrings = append(RevokedSerialStrings, h)
	return nil
}

func LoadRevoked(certs []struct{ SerialHex string }) []*big.Int {
	var out []*big.Int
	for _, c := range certs {
		s, ok := ParseSerialHex(c.SerialHex)
		if ok {
			out = append(out, s)
		}
	}
	return out
}

func CAKeyEncrypt(key crypto.PrivateKey, passphrase string) ([]byte, error) {
	keyBytes, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return nil, err
	}
	block := &pem.Block{Type: "RSA PRIVATE KEY", Bytes: keyBytes}
	encBlock, err := x509.EncryptPEMBlock(rand.Reader, block.Type, block.Bytes,
		[]byte(passphrase), x509.PEMCipherAES256)
	if err != nil {
		return nil, err
	}
	return pem.EncodeToMemory(encBlock), nil
}

func ParsePrivateKeyPEM(pemData []byte, passphrase string) (*rsa.PrivateKey, error) {
	block, _ := pem.Decode(pemData)
	if block == nil {
		return nil, fmt.Errorf("decode pem")
	}
	keyBytes := block.Bytes
	if x509.IsEncryptedPEMBlock(block) {
		dec, err := x509.DecryptPEMBlock(block, []byte(passphrase))
		if err != nil {
			return nil, fmt.Errorf("decrypt key: %w", err)
		}
		keyBytes = dec
	}
	if key, err := x509.ParsePKCS1PrivateKey(keyBytes); err == nil {
		return key, nil
	}
	if key, err := x509.ParsePKCS8PrivateKey(keyBytes); err == nil {
		if rsaKey, ok := key.(*rsa.PrivateKey); ok {
			return rsaKey, nil
		}
		return nil, fmt.Errorf("key is not RSA")
	}
	return nil, fmt.Errorf("parse private key: unsupported format")
}

func (p *PKI) ImportCA(certPEM, keyPEM []byte, passphrase string) error {
	if !p.CanSign() {
		return fmt.Errorf("importing a CA key is disabled in read-only PKI mode")
	}
	key, err := ParsePrivateKeyPEM(keyPEM, passphrase)
	if err != nil {
		return fmt.Errorf("import ca key: %w", err)
	}
	block, _ := pem.Decode(certPEM)
	if block == nil {
		return fmt.Errorf("decode ca cert pem")
	}
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return fmt.Errorf("parse ca cert: %w", err)
	}

	oldCert := p.CACertPEM()
	p.mu.RLock()
	oldKey := p.CAKey
	p.mu.RUnlock()

	backup := filepath.Join(p.BaseDir, "ca.crt.bak")
	os.WriteFile(backup, oldCert, 0644)
	backupKey := filepath.Join(p.BaseDir, "ca.key.bak")
	keyBytes := x509.MarshalPKCS1PrivateKey(oldKey)
	os.WriteFile(backupKey, pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: keyBytes}), 0600)

	if err := os.WriteFile(filepath.Join(p.BaseDir, "ca.crt"), certPEM, 0644); err != nil {
		return fmt.Errorf("write ca.crt: %w", err)
	}
	if err := os.WriteFile(filepath.Join(p.BaseDir, "ca.key"), keyPEM, 0600); err != nil {
		return fmt.Errorf("write ca.key: %w", err)
	}

	p.mu.Lock()
	p.CAKey, p.CACert = key, cert
	p.mu.Unlock()
	return nil
}
