package middleware

import (
	"crypto/hmac"
	"crypto/sha1"
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"fmt"
	"strings"
	"sync"
	"time"
)

// VerifyTOTP checks an RFC 6238 code (SHA-1, 6 digits, 30s step) allowing ±1 step of clock skew.
func VerifyTOTP(secret, code string, now time.Time) bool {
	_, ok := VerifyTOTPStep(secret, code, now)
	return ok
}

// VerifyTOTPStep also returns the 30-second step the code belongs to, so callers can
// refuse a code that was already used (replay).
func VerifyTOTPStep(secret, code string, now time.Time) (int64, bool) {
	key, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(
		strings.ToUpper(strings.ReplaceAll(strings.TrimRight(secret, "="), " ", "")))
	if err != nil || len(code) != 6 {
		return 0, false
	}
	counter := now.Unix() / 30
	for d := int64(-1); d <= 1; d++ {
		if subtle.ConstantTimeCompare([]byte(totpCode(key, counter+d)), []byte(code)) == 1 {
			return counter + d, true
		}
	}
	return 0, false
}

var (
	usedMu   sync.Mutex
	lastUsed = map[int]int64{}
)

// ConsumeTOTP verifies a code for an admin and rejects one that was already accepted
// (or an older one), so an observed code cannot be replayed within its window.
func ConsumeTOTP(adminID int, secret, code string, now time.Time) bool {
	step, ok := VerifyTOTPStep(secret, code, now)
	if !ok {
		return false
	}
	usedMu.Lock()
	defer usedMu.Unlock()
	if last, seen := lastUsed[adminID]; seen && step <= last {
		return false
	}
	lastUsed[adminID] = step
	return true
}

func totpCode(key []byte, counter int64) string {
	var buf [8]byte
	binary.BigEndian.PutUint64(buf[:], uint64(counter))
	h := hmac.New(sha1.New, key)
	h.Write(buf[:])
	sum := h.Sum(nil)
	off := sum[len(sum)-1] & 0x0f
	v := (binary.BigEndian.Uint32(sum[off:off+4]) & 0x7fffffff) % 1000000
	return fmt.Sprintf("%06d", v)
}
