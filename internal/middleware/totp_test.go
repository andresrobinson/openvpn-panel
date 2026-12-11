package middleware

import (
	"testing"
	"time"
)

func TestVerifyTOTP(t *testing.T) {
	secret := "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ" // RFC 6238 test key
	if !VerifyTOTP(secret, "287082", time.Unix(59, 0)) {
		t.Fatal("valid code rejected")
	}
	if VerifyTOTP(secret, "000000", time.Unix(59, 0)) {
		t.Fatal("invalid code accepted")
	}
}
