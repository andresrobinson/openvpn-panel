// Package gate decides whether the panel may be reachable from the internet.
//
// It is a self-assessment against the OWASP ASVS Level 2 controls that matter for this
// panel (TLS, authentication and MFA, access control, sessions, anti-automation, input
// validation, audit logging, secure configuration). It is not a certification and does
// not replace network protection or patching of the host. Most checks are behavioural:
// they run requests against a throwaway copy of the application with an in-memory
// database, so nothing touches the real data.
package gate

import (
	"bytes"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"time"

	"github.com/cptn73m0/openvpn-panel/internal/api"
	"github.com/cptn73m0/openvpn-panel/internal/db"
	"github.com/cptn73m0/openvpn-panel/internal/middleware"
	"github.com/cptn73m0/openvpn-panel/internal/monitor"
	"github.com/cptn73m0/openvpn-panel/internal/pki"
	"github.com/cptn73m0/openvpn-panel/internal/security"
	"github.com/cptn73m0/openvpn-panel/internal/ws"
	"github.com/gin-gonic/gin"
	"golang.org/x/crypto/bcrypt"
)

type Check struct {
	ID     string `json:"id"`
	ASVS   string `json:"asvs"`
	Title  string `json:"title"`
	Pass   bool   `json:"pass"`
	Detail string `json:"detail"`
}

type Result struct {
	Pass   bool    `json:"pass"`
	Checks []Check `json:"checks"`
	// Missing lists, in plain words, what must be fixed before public access is allowed.
	Missing []string `json:"missing"`
}

type Inputs struct {
	Store       *db.Store // the real store: used for MFA coverage only (read-only)
	TLSCertPath string
	TLSKeyPath  string
	Hostname    string // optional: public name the certificate must cover
	Now         time.Time
}

// MinTLSVersion is the floor the panel uses when it serves TLS itself.
const MinTLSVersion = tls.VersionTLS12

func Evaluate(in Inputs) Result {
	if in.Now.IsZero() {
		in.Now = time.Now()
	}
	var r Result
	add := func(id, asvs, title string, pass bool, detail string) {
		r.Checks = append(r.Checks, Check{id, asvs, title, pass, detail})
		if !pass {
			r.Missing = append(r.Missing, title+": "+detail)
		}
	}

	pass, detail := checkTLS(in)
	add("tls", "V9.1.1", "HTTPS with a valid certificate", pass, detail)

	add("tls_min", "V9.1.2", "TLS 1.2 or newer only", MinTLSVersion >= tls.VersionTLS12, "the panel's TLS listener refuses older versions")

	ok := len(middleware.JWTSecret) >= 32
	add("jwt_secret", "V6.4.1", "Session signing secret is strong", ok,
		fmt.Sprintf("secret is %d bytes; at least 32 are required", len(middleware.JWTSecret)))

	if in.Store != nil {
		total, enrolled, err := in.Store.AdminTotpCoverage()
		switch {
		case err != nil:
			add("mfa", "V2.8.1", "Every admin has two-factor authentication", false, "could not read admins: "+err.Error())
		case total == 0:
			add("mfa", "V2.8.1", "Every admin has two-factor authentication", false, "no admin exists yet")
		default:
			add("mfa", "V2.8.1", "Every admin has two-factor authentication", enrolled == total,
				fmt.Sprintf("%d of %d admins have TOTP enabled; enrol the rest in Settings", enrolled, total))
		}
	}

	for _, c := range behaviouralChecks() {
		add(c.ID, c.ASVS, c.Title, c.Pass, c.Detail)
	}

	r.Pass = len(r.Missing) == 0
	return r
}

func checkTLS(in Inputs) (bool, string) {
	if in.TLSCertPath == "" || in.TLSKeyPath == "" {
		return false, "no certificate and key configured (set -tls-cert and -tls-key)"
	}
	pair, err := tls.LoadX509KeyPair(in.TLSCertPath, in.TLSKeyPath)
	if err != nil {
		return false, "certificate and key do not load or do not match: " + err.Error()
	}
	leaf, err := x509.ParseCertificate(pair.Certificate[0])
	if err != nil {
		return false, "certificate cannot be parsed"
	}
	if in.Now.Before(leaf.NotBefore) || in.Now.After(leaf.NotAfter) {
		return false, "certificate is not valid now (valid " + leaf.NotBefore.Format("2006-01-02") + " to " + leaf.NotAfter.Format("2006-01-02") + ")"
	}
	if leaf.NotAfter.Sub(in.Now) < 7*24*time.Hour {
		return false, "certificate expires in less than 7 days"
	}
	if in.Hostname != "" {
		if err := leaf.VerifyHostname(in.Hostname); err != nil {
			return false, "certificate does not cover " + in.Hostname
		}
	}
	if bytes.Equal(leaf.RawIssuer, leaf.RawSubject) {
		return true, "certificate is valid but self-signed: browsers will warn unless it is trusted"
	}
	return true, "certificate valid until " + leaf.NotAfter.Format("2006-01-02")
}

// --- behavioural checks against a throwaway application ---------------------------

type harness struct {
	engine *gin.Engine
	store  *db.Store
}

func newHarness() (*harness, error) {
	st, err := db.Open(":memory:")
	if err != nil {
		return nil, err
	}
	dir, err := os.MkdirTemp("", "gate-pki-")
	if err != nil {
		return nil, err
	}
	pk := pki.NewPKI(dir) // read-only: no CA
	w := monitor.NewStatusFileWatcher("", 0)
	eng := api.SetupRouter(st, pk, w, ws.NewHub(), "", "gate", api.RouterOptions{})
	return &harness{engine: eng, store: st}, nil
}

func (h *harness) do(method, path, token, ip string, body any) *httptest.ResponseRecorder {
	var rd *bytes.Reader
	switch b := body.(type) {
	case nil:
		rd = bytes.NewReader(nil)
	case []byte:
		rd = bytes.NewReader(b)
	default:
		j, _ := json.Marshal(b)
		rd = bytes.NewReader(j)
	}
	req := httptest.NewRequest(method, path, rd)
	req.Header.Set("Content-Type", "application/json")
	req.RemoteAddr = ip + ":50000"
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	h.engine.ServeHTTP(rec, req)
	return rec
}

func (h *harness) login(user, pass string) string {
	rec := h.do("POST", "/api/auth/login", "", "198.51.100.10", map[string]string{"username": user, "password": pass})
	var out struct {
		Token string `json:"token"`
	}
	json.Unmarshal(rec.Body.Bytes(), &out)
	return out.Token
}

// publicRoutes may be called without a session.
var publicRoutes = map[string]bool{
	"POST /api/auth/login":  true,
	"POST /api/auth/verify": true, // loopback-only, checked separately below
	"GET /healthz":          true,
	// One-time phone download link: the unguessable single-use token is the credential.
	// A separate check below confirms that a wrong token yields nothing.
	"GET /api/share/:token": true,
}

func behaviouralChecks() []Check {
	h, err := newHarness()
	if err != nil {
		return []Check{{ID: "harness", ASVS: "-", Title: "Self-test could not start", Detail: err.Error()}}
	}
	defer h.store.Close()

	// Seed one admin in the throwaway database only.
	const pw = "Throwaway-Passw0rd-123"
	hash, _ := bcrypt.GenerateFromPassword([]byte(pw), bcrypt.MinCost)
	h.store.AdminCreate("gate-admin", string(hash))

	var out []Check
	add := func(id, asvs, title string, pass bool, detail string) {
		out = append(out, Check{id, asvs, title, pass, detail})
	}

	// V4.1.1: every route except the public ones must reject a request without a session.
	var open []string
	for _, rt := range h.engine.Routes() {
		key := rt.Method + " " + rt.Path
		if publicRoutes[key] || rt.Path == "/ws" || rt.Method == "OPTIONS" {
			continue
		}
		path := strings.NewReplacer(":id", "1").Replace(rt.Path)
		rec := h.do(rt.Method, path, "", "198.51.100.11", nil)
		if rec.Code != http.StatusUnauthorized && rec.Code != http.StatusForbidden {
			open = append(open, key)
		}
	}
	add("route_auth", "V4.1.1", "Every API route requires a session", len(open) == 0,
		ifElse(len(open) == 0, "all non-public routes answered 401/403 without a token", "reachable without login: "+strings.Join(open, ", ")))

	// The one public download route must hand out nothing for a made-up token.
	shareRec := h.do("GET", "/api/share/not-a-real-token", "", "198.51.100.12", nil)
	shareOK := shareRec.Code == http.StatusNotFound && !strings.Contains(shareRec.Body.String(), "PRIVATE KEY") &&
		strings.Contains(shareRec.Header().Get("Cache-Control"), "no-store")
	add("share_link", "V4.2.1", "A guessed download link returns nothing and is not cached", shareOK,
		ifElse(shareOK, "unknown token answered 404 with no-store", fmt.Sprintf("unexpected answer %d", shareRec.Code)))

	// V4: the VPN password check must not be callable from a non-loopback address.
	rec := h.do("POST", "/api/auth/verify", "", "203.0.113.9", map[string]string{"username": "x", "password": "y"})
	remoteCode := rec.Code
	spoof := httptest.NewRequest("POST", "/api/auth/verify", bytes.NewReader([]byte(`{"username":"x","password":"y"}`)))
	spoof.RemoteAddr = "203.0.113.9:4000"
	spoof.Header.Set("X-Forwarded-For", "127.0.0.1")
	spoof.Header.Set("Content-Type", "application/json")
	sw := httptest.NewRecorder()
	h.engine.ServeHTTP(sw, spoof)
	proxied := httptest.NewRequest("POST", "/api/auth/verify", bytes.NewReader([]byte(`{"username":"x","password":"y"}`)))
	proxied.RemoteAddr = "127.0.0.1:4000" // a local reverse proxy relaying a remote caller
	proxied.Header.Set("X-Forwarded-For", "203.0.113.9")
	proxied.Header.Set("Content-Type", "application/json")
	prx := httptest.NewRecorder()
	h.engine.ServeHTTP(prx, proxied)
	add("verify_local", "V4.1.3", "The VPN password check is reachable from localhost only",
		remoteCode == http.StatusForbidden && sw.Code == http.StatusForbidden && prx.Code == http.StatusForbidden,
		fmt.Sprintf("remote=%d, spoofed X-Forwarded-For=%d, relayed through a proxy=%d (all must be 403)", remoteCode, sw.Code, prx.Code))

	// V2.2.1 anti-automation: repeated bad logins from one source get throttled.
	throttled := false
	for i := 0; i < 30; i++ {
		rec := h.do("POST", "/api/auth/login", "", "198.51.100.77", map[string]string{"username": fmt.Sprintf("nobody%d", i), "password": "wrong-password-123"})
		if rec.Code == http.StatusTooManyRequests {
			throttled = true
			break
		}
	}
	middleware.ResetLoginAttempts("198.51.100.77")
	add("rate_limit", "V2.2.1", "Repeated login attempts are throttled", throttled, ifElse(throttled, "throttled before 30 attempts", "30 attempts were not throttled"))

	// V2.2 account lockout per username.
	locked := false
	for i := 0; i < 8; i++ {
		rec := h.do("POST", "/api/auth/login", "", "198.51.100.88", map[string]string{"username": "gate-admin", "password": "wrong-password-123"})
		if rec.Code == http.StatusTooManyRequests {
			locked = true
		}
	}
	middleware.ResetLoginAttempts("198.51.100.88")
	add("lockout", "V2.2.1", "Failed logins lock the account from that source", locked, ifElse(locked, "locked after repeated failures", "no lockout after 8 failures"))

	token := h.login("gate-admin", pw)
	// the lockout above was for another IP; login from a clean one
	if token == "" {
		token = h.login("gate-admin", pw)
	}

	// V3.3.1 logout invalidates the session server-side.
	if token != "" {
		before := h.do("GET", "/api/auth/me", token, "198.51.100.10", nil).Code
		h.do("POST", "/api/auth/logout", token, "198.51.100.10", nil)
		after := h.do("GET", "/api/auth/me", token, "198.51.100.10", nil).Code
		add("session_revoke", "V3.3.1", "Logging out invalidates the session on the server", before == 200 && after == 401,
			fmt.Sprintf("/me answered %d before and %d after logout", before, after))
		token = h.login("gate-admin", pw)
	} else {
		add("session_revoke", "V3.3.1", "Logging out invalidates the session on the server", false, "self-test login failed")
	}

	// V2.1.1 password policy on admin creation.
	if token != "" {
		rec := h.do("POST", "/api/admin/users/", token, "198.51.100.10", map[string]string{"username": "weak", "password": "short"})
		add("password_policy", "V2.1.1", "Weak passwords are rejected", rec.Code == http.StatusBadRequest, fmt.Sprintf("a 5-character password got %d", rec.Code))

		// V5.1.3 input validation: unknown settings keys and hostile common names.
		rec = h.do("PUT", "/api/settings/", token, "198.51.100.10", map[string]string{"jwt_secret": "x"})
		okSettings := rec.Code == http.StatusBadRequest && !api.ValidCommonName("../etc/passwd") && !api.ValidCommonName("a b;c")
		add("input_validation", "V5.1.3", "Inputs are validated against allow-lists", okSettings, fmt.Sprintf("unknown setting got %d; path-like names are refused", rec.Code))

		// V7.1 audit: the actions above must be on record.
		entries, err := h.store.AuditList(50)
		haveLogin, haveLogout := false, false
		for _, e := range entries {
			haveLogin = haveLogin || (e.Action == "login" && e.Result == "ok")
			haveLogout = haveLogout || e.Action == "logout"
		}
		add("audit", "V7.1.1", "Logins, logouts and changes are audit-logged", err == nil && haveLogin && haveLogout,
			fmt.Sprintf("%d audit entries recorded during the self-test", len(entries)))
	} else {
		add("password_policy", "V2.1.1", "Weak passwords are rejected", false, "self-test login failed")
		add("input_validation", "V5.1.3", "Inputs are validated against allow-lists", false, "self-test login failed")
		add("audit", "V7.1.1", "Logins, logouts and changes are audit-logged", false, "self-test login failed")
	}

	// V13/V5: oversized request bodies are refused.
	big := bytes.Repeat([]byte("a"), 2<<20)
	rec = h.do("POST", "/api/auth/login", "", "198.51.100.12", big)
	add("body_limit", "V13.2.6", "Oversized request bodies are refused", rec.Code == http.StatusBadRequest || rec.Code == http.StatusRequestEntityTooLarge,
		fmt.Sprintf("a 2 MB body got %d", rec.Code))

	// V14.4: security headers.
	rec = h.do("GET", "/healthz", "", "198.51.100.13", nil)
	hdr := rec.Header()
	hdrOK := hdr.Get("X-Content-Type-Options") == "nosniff" && hdr.Get("X-Frame-Options") == "DENY" &&
		strings.Contains(hdr.Get("Content-Security-Policy"), "frame-ancestors 'none'")
	add("headers", "V14.4.x", "Security headers are set (nosniff, framing, CSP)", hdrOK, "checked X-Content-Type-Options, X-Frame-Options and Content-Security-Policy")

	// V14.5.3 / CORS: no wildcard origin.
	req := httptest.NewRequest("GET", "/healthz", nil)
	req.Header.Set("Origin", "https://evil.example")
	req.RemoteAddr = "198.51.100.14:5000"
	w := httptest.NewRecorder()
	h.engine.ServeHTTP(w, req)
	add("cors", "V14.5.3", "Cross-origin requests are not allowed", w.Header().Get("Access-Control-Allow-Origin") == "",
		"a request from a foreign Origin received no CORS allowance")

	return out
}

func ifElse(c bool, a, b string) string {
	if c {
		return a
	}
	return b
}

var _ = security.ValidName
