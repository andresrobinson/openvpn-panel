package middleware

import (
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
)

var JWTSecret []byte

// TokenTTL is how long an admin session lasts.
const TokenTTL = 8 * time.Hour

func SetJWTSecret(secret string) {
	JWTSecret = []byte(secret)
}

// Claims is what a valid token carries.
type Claims struct {
	UserID   int
	Username string
	ID       string // jti, used for logout/revocation
	Expires  time.Time
}

// SessionChecker decides whether a signed token is still a live session (not logged
// out, admin still exists).
type SessionChecker func(Claims) bool

const sessionCheckerKey = "session_checker"

// SessionMiddleware attaches the checker to every request of the engine it is used on.
func SessionMiddleware(chk SessionChecker) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Set(sessionCheckerKey, chk)
		c.Next()
	}
}

// CheckerFrom returns the checker attached by SessionMiddleware (nil when none).
func CheckerFrom(c *gin.Context) SessionChecker {
	v, _ := c.Get(sessionCheckerKey)
	chk, _ := v.(SessionChecker)
	return chk
}

func GenerateToken(userID int, username string) (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	now := time.Now()
	claims := jwt.MapClaims{
		"sub":      userID,
		"username": username,
		"jti":      hex.EncodeToString(b[:]),
		"exp":      now.Add(TokenTTL).Unix(),
		"iat":      now.Unix(),
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString(JWTSecret)
}

// ParseToken validates signature, expiry and (when configured) server-side session state.
func ParseToken(tokenStr string, chk SessionChecker) (Claims, bool) {
	token, err := jwt.Parse(tokenStr, func(t *jwt.Token) (any, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, jwt.ErrSignatureInvalid
		}
		return JWTSecret, nil
	}, jwt.WithValidMethods([]string{"HS256"}), jwt.WithExpirationRequired())
	if err != nil || !token.Valid {
		return Claims{}, false
	}
	m, ok := token.Claims.(jwt.MapClaims)
	if !ok {
		return Claims{}, false
	}
	sub, ok1 := m["sub"].(float64)
	uname, ok2 := m["username"].(string)
	jti, ok3 := m["jti"].(string)
	exp, ok4 := m["exp"].(float64)
	if !ok1 || !ok2 || !ok3 || !ok4 || jti == "" {
		return Claims{}, false
	}
	c := Claims{UserID: int(sub), Username: uname, ID: jti, Expires: time.Unix(int64(exp), 0)}
	if chk != nil && !chk(c) {
		return Claims{}, false
	}
	return c, true
}

func AuthRequired() gin.HandlerFunc {
	return func(c *gin.Context) {
		header := c.GetHeader("Authorization")
		if header == "" {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "missing token"})
			return
		}

		tokenStr := strings.TrimPrefix(header, "Bearer ")
		if tokenStr == header {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "bad auth header"})
			return
		}

		claims, ok := ParseToken(tokenStr, CheckerFrom(c))
		if !ok {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "invalid token"})
			return
		}
		c.Set("user_id", claims.UserID)
		c.Set("username", claims.Username)
		c.Set("jti", claims.ID)
		c.Set("token_exp", claims.Expires)
		c.Next()
	}
}

func CORSMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		if origin := c.GetHeader("Origin"); origin != "" {
			if u, err := url.Parse(origin); err == nil && u.Host == c.Request.Host {
				c.Header("Access-Control-Allow-Origin", origin)
				c.Header("Vary", "Origin")
			}
		}
		c.Header("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		c.Header("Access-Control-Allow-Headers", "Authorization, Content-Type")
		c.Header("Access-Control-Max-Age", "86400")

		if c.Request.Method == "OPTIONS" {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}
		c.Next()
	}
}

const (
	maxLoginAttempts = 20
	loginWindow      = 15 * time.Minute
)

type attemptInfo struct {
	count int
	first time.Time
}

var (
	loginMu       sync.Mutex
	loginAttempts = make(map[string]*attemptInfo)
)

func RateLimit() gin.HandlerFunc {
	return func(c *gin.Context) {
		ip := c.ClientIP()
		now := time.Now()

		loginMu.Lock()
		a := loginAttempts[ip]
		if a == nil || now.Sub(a.first) > loginWindow {
			a = &attemptInfo{first: now}
			loginAttempts[ip] = a
		}
		a.count++
		blocked := a.count > maxLoginAttempts
		loginMu.Unlock()

		if blocked {
			c.AbortWithStatusJSON(http.StatusTooManyRequests, gin.H{"error": "too many requests"})
			return
		}
		c.Next()
	}
}

func ResetLoginAttempts(ip string) {
	loginMu.Lock()
	delete(loginAttempts, ip)
	loginMu.Unlock()
}

// SecurityHeaders sets conservative response headers. HSTS is only sent over TLS.
func SecurityHeaders(tls bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		h := c.Writer.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Cross-Origin-Opener-Policy", "same-origin")
		h.Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; connect-src 'self' ws: wss:; frame-ancestors 'none'; base-uri 'self'; form-action 'self'")
		if strings.HasPrefix(c.Request.URL.Path, "/api") {
			h.Set("Cache-Control", "no-store")
		}
		if tls {
			h.Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
		}
		c.Next()
	}
}

// BodyLimit rejects request bodies larger than max bytes.
func BodyLimit(max int64) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, max)
		c.Next()
	}
}

// LoginGuard locks a username+IP pair after repeated failed logins.
type LoginGuard struct {
	mu       sync.Mutex
	failures map[string]*attemptInfo
	Max      int
	Window   time.Duration
}

func NewLoginGuard() *LoginGuard {
	return &LoginGuard{failures: map[string]*attemptInfo{}, Max: 5, Window: 15 * time.Minute}
}

func guardKey(username, ip string) string { return strings.ToLower(username) + "|" + ip }

func (g *LoginGuard) Locked(username, ip string) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	a := g.failures[guardKey(username, ip)]
	if a == nil {
		return false
	}
	if time.Since(a.first) > g.Window {
		delete(g.failures, guardKey(username, ip))
		return false
	}
	return a.count >= g.Max
}

func (g *LoginGuard) Fail(username, ip string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	k := guardKey(username, ip)
	a := g.failures[k]
	if a == nil || time.Since(a.first) > g.Window {
		a = &attemptInfo{first: time.Now()}
		g.failures[k] = a
	}
	a.count++
}

func (g *LoginGuard) Reset(username, ip string) {
	g.mu.Lock()
	delete(g.failures, guardKey(username, ip))
	g.mu.Unlock()
}
