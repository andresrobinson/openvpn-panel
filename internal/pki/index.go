package pki

import (
	"bufio"
	"crypto/sha256"
	"crypto/x509"
	"encoding/pem"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// IndexEntry is one line of an Easy-RSA/OpenSSL CA database (index.txt).
type IndexEntry struct {
	Status      string // "valid", "revoked" or "expired"
	Expires     time.Time
	RevokedAt   time.Time
	SerialHex   string
	CommonName  string
	Fingerprint string // SHA-256 of issued/<CN>.crt when readable
	IsServer    bool   // issued certificate has the serverAuth usage
	IssuedAt    time.Time
}

// ReadIndex reads <pkiDir>/index.txt and, when readable, enriches each entry from
// <pkiDir>/issued/<CN>.crt. It only reads files: the CA key is never touched.
func ReadIndex(pkiDir string) ([]IndexEntry, error) {
	f, err := os.Open(filepath.Join(pkiDir, "index.txt"))
	if err != nil {
		return nil, fmt.Errorf("open index.txt: %w", err)
	}
	defer f.Close()

	var out []IndexEntry
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		e, ok := parseIndexLine(sc.Text())
		if !ok {
			continue
		}
		enrichFromIssued(pkiDir, &e)
		out = append(out, e)
	}
	return out, sc.Err()
}

// parseIndexLine parses: flag \t expiry \t [revocation] \t serial \t file \t /CN=name
func parseIndexLine(line string) (IndexEntry, bool) {
	f := strings.Split(strings.TrimRight(line, "\r\n"), "\t")
	if len(f) < 6 {
		return IndexEntry{}, false
	}
	var e IndexEntry
	switch f[0] {
	case "V":
		e.Status = "valid"
	case "R":
		e.Status = "revoked"
	case "E":
		e.Status = "expired"
	default:
		return IndexEntry{}, false
	}
	exp, ok := parseIndexTime(f[1])
	if !ok {
		return IndexEntry{}, false
	}
	e.Expires = exp
	if f[2] != "" {
		// revocation field: time[,reason]
		ts, _, _ := strings.Cut(f[2], ",")
		if t, ok := parseIndexTime(ts); ok {
			e.RevokedAt = t
		}
	}
	e.SerialHex = strings.ToUpper(strings.TrimLeft(f[3], "0"))
	if e.SerialHex == "" {
		e.SerialHex = "0"
	}
	e.CommonName = commonNameFromSubject(f[5])
	if e.CommonName == "" {
		return IndexEntry{}, false
	}
	// An entry still marked V but past its expiry is effectively expired.
	if e.Status == "valid" && time.Now().After(e.Expires) {
		e.Status = "expired"
	}
	return e, true
}

func parseIndexTime(s string) (time.Time, bool) {
	// OpenSSL writes UTCTime (YYMMDDHHMMSSZ); X.509 maps YY >= 50 to 19YY, otherwise 20YY.
	if len(s) == 13 && s[12] == 'Z' {
		yy, err := strconv.Atoi(s[:2])
		if err != nil {
			return time.Time{}, false
		}
		century := "20"
		if yy >= 50 {
			century = "19"
		}
		s = century + s
	}
	t, err := time.ParseInLocation("20060102150405Z", s, time.UTC)
	return t, err == nil
}

func commonNameFromSubject(subj string) string {
	for _, part := range strings.Split(subj, "/") {
		if v, ok := strings.CutPrefix(part, "CN="); ok {
			return v
		}
	}
	return ""
}

func enrichFromIssued(pkiDir string, e *IndexEntry) {
	// Easy-RSA 3 stores issued/<CN>.crt (older versions use <serial>.pem).
	for _, name := range []string{e.CommonName + ".crt", e.SerialHex + ".pem"} {
		// A CN is untrusted input: never let it escape the issued/ directory.
		if strings.ContainsAny(name, `/\`) || strings.Contains(name, "..") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(pkiDir, "issued", name))
		if err != nil {
			continue
		}
		rest := data
		for {
			var block *pem.Block
			block, rest = pem.Decode(rest)
			if block == nil {
				return
			}
			if block.Type != "CERTIFICATE" {
				continue
			}
			cert, err := x509.ParseCertificate(block.Bytes)
			if err != nil {
				return
			}
			if !strings.EqualFold(fmt.Sprintf("%X", cert.SerialNumber), e.SerialHex) {
				return // file belongs to a different (renewed) certificate
			}
			sum := sha256.Sum256(block.Bytes)
			e.Fingerprint = fmt.Sprintf("%X", sum)
			e.IssuedAt = cert.NotBefore
			for _, u := range cert.ExtKeyUsage {
				if u == x509.ExtKeyUsageServerAuth {
					e.IsServer = true
				}
			}
			return
		}
	}
}
