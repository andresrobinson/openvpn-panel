// Package security holds input and credential policy shared by the API and the
// public-access gate.
package security

import (
	"crypto/rand"
	"encoding/base32"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"
)

var (
	nameRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._@-]{0,63}$`)
	// A small list of passwords that are never acceptable regardless of length rules.
	common = map[string]bool{
		"password1234": true, "123456789012": true, "qwertyuiop12": true,
		"administrator": true, "changemechangeme": true, "passwordpassword": true,
	}
)

// ValidName checks common names and usernames (no path or shell metacharacters).
func ValidName(s string) bool { return nameRe.MatchString(s) }

// ValidatePassword enforces a minimum policy (ASVS 2.1): length 12-128, not trivially
// repetitive, not equal to the username, and not on a short deny list.
func ValidatePassword(pw, username string) error {
	if n := len([]rune(pw)); n < 12 {
		return errors.New("password must be at least 12 characters")
	} else if n > 128 {
		return errors.New("password must be at most 128 characters")
	}
	if strings.Count(pw, string([]rune(pw)[0])) == len([]rune(pw)) {
		return errors.New("password must not be one repeated character")
	}
	lower := strings.ToLower(pw)
	if username != "" && strings.Contains(lower, strings.ToLower(username)) {
		return errors.New("password must not contain the username")
	}
	if common[lower] {
		return errors.New("password is too common")
	}
	return nil
}

// NewTOTPSecret returns a random base32 secret (160 bits, no padding).
func NewTOTPSecret() (string, error) {
	b := make([]byte, 20)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(b), nil
}

// TOTPURI builds the otpauth:// URI that authenticator apps import.
func TOTPURI(issuer, account, secret string) string {
	label := url.PathEscape(issuer + ":" + account)
	return fmt.Sprintf("otpauth://totp/%s?secret=%s&issuer=%s&algorithm=SHA1&digits=6&period=30",
		label, secret, url.QueryEscape(issuer))
}
