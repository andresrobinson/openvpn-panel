package api

import (
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"net/http"
	"regexp"
	"sync"
	"time"

	"github.com/cptn73m0/openvpn-panel/internal/db"
	"github.com/cptn73m0/openvpn-panel/internal/pki"
	"github.com/gin-gonic/gin"
)

// shareTTL is how long a download link stays valid. Links work once.
const shareTTL = 10 * time.Minute

type shareEntry struct {
	userID  int
	name    string
	expires time.Time
}

// shareStore keeps one-time links in memory only (they vanish on restart, which is fine).
// Only the SHA-256 of a token is kept, so a memory dump does not reveal usable links.
type shareStore struct {
	mu sync.Mutex
	m  map[string]shareEntry
}

func newShareStore() *shareStore { return &shareStore{m: map[string]shareEntry{}} }

func shareKey(token string) string {
	h := sha256.Sum256([]byte(token))
	return hex.EncodeToString(h[:])
}

func (s *shareStore) create(userID int, name string) (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	for k, e := range s.m {
		if now.After(e.expires) {
			delete(s.m, k)
		}
	}
	if len(s.m) >= 200 {
		return "", false
	}
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", false
	}
	token := base64.RawURLEncoding.EncodeToString(b)
	s.m[shareKey(token)] = shareEntry{userID: userID, name: name, expires: now.Add(shareTTL)}
	return token, true
}

// take consumes a token: it can never be used twice, even when it has expired.
func (s *shareStore) take(token string) (shareEntry, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	k := shareKey(token)
	e, ok := s.m[k]
	delete(s.m, k)
	if !ok || time.Now().After(e.expires) {
		return shareEntry{}, false
	}
	return e, true
}

// SetupShareRoutes registers the admin endpoint that creates a link and the public
// endpoint that redeems it. The public one needs no login by design: the unguessable,
// single-use, 10-minute token is the credential.
func SetupShareRoutes(admin, public *gin.RouterGroup, store *db.Store, pk *pki.PKI) {
	shares := newShareStore()

	admin.POST("/:id/share", requireCA(pk), func(c *gin.Context) {
		id := parseInt(c.Param("id"))
		u, err := store.VpnUserGet(id)
		if err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
			return
		}
		if !u.Enabled {
			c.JSON(http.StatusForbidden, gin.H{"error": "user disabled"})
			return
		}
		token, ok := shares.create(id, u.CommonName)
		if !ok {
			c.JSON(http.StatusTooManyRequests, gin.H{"error": "too many open links, try again in a few minutes"})
			return
		}
		audit(c, store, "ovpn_share_create", u.CommonName, "ok")
		c.JSON(http.StatusOK, gin.H{"path": "/api/share/" + token, "expires_in": int(shareTTL.Seconds())})
	})

	public.GET("/:token", func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		c.Header("Referrer-Policy", "no-referrer")
		e, ok := shares.take(c.Param("token"))
		if !ok {
			// Not audited: this route is public, so misses must not be able to flood the log.
			c.JSON(http.StatusNotFound, gin.H{"error": "this link has expired or was already used"})
			return
		}
		store.Audit("", "ovpn_share_use", e.name, c.ClientIP(), "ok")
		serveProfile(c, store, pk, e.userID)
	})
}

var renewSuffix = regexp.MustCompile(`-r[0-9]{8}$`)

// renewedName names the successor of a certificate: the old name without any earlier
// "-rYYYYMMDD" suffix, plus today's date, kept within the 64-character name limit.
func renewedName(cn string, now time.Time) string {
	base := renewSuffix.ReplaceAllString(cn, "")
	suffix := "-r" + now.UTC().Format("20060102")
	if len(base)+len(suffix) > 64 {
		base = base[:64-len(suffix)]
	}
	return base + suffix
}

// SetupRenewRoute adds POST /:id/renew. Easy-RSA will not issue a second certificate under a
// name it already holds, so a renewal creates a successor user with a dated name, then
// revokes the old certificate. The new one is issued first: a failure never leaves the
// person without a working certificate.
func SetupRenewRoute(r *gin.RouterGroup, store *db.Store, pk *pki.PKI) {
	r.POST("/:id/renew", requireCA(pk), func(c *gin.Context) {
		ext := pk.External()
		if ext == nil {
			c.JSON(http.StatusConflict, gin.H{"error": "renewal needs the Easy-RSA certificate manager"})
			return
		}
		oldID := parseInt(c.Param("id"))
		old, err := store.VpnUserGet(oldID)
		if err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
			return
		}
		if !old.Enabled {
			c.JSON(http.StatusConflict, gin.H{"error": "that user is disabled; enable it first if it should get a new certificate"})
			return
		}
		newCN := renewedName(old.CommonName, time.Now())
		hash, _ := store.VpnUserPasswordHash(oldID)
		newID, err := store.VpnUserCreate(newCN, sql.NullString{String: hash, Valid: hash != ""})
		if err != nil {
			c.JSON(http.StatusConflict, gin.H{"error": "a renewed user named " + newCN + " already exists (renewed today?)"})
			return
		}
		extra := map[string]any{"email": old.Email, "notes": old.Notes}
		if old.ExpiresAt != "" {
			extra["expires_at"] = old.ExpiresAt
		}
		if old.Username != "" {
			extra["username"] = old.Username
		}
		store.VpnUserUpdate(newID, extra)
		if _, err := ext.Issue(newCN); err != nil {
			store.VpnUserDelete(newID)
			audit(c, store, "vpn_user_renew", old.CommonName, "failed")
			helperError(c, err)
			return
		}
		syncFromHelper(store, ext)
		ok, notes := revokeUserInPKI(c, store, pk, oldID, "vpn_user_renew")
		if !ok {
			return // the error was written; the new certificate exists and works
		}
		store.CertRevokeAllForUser(oldID)
		store.VpnUserSetEnabled(oldID, false)
		if n := kick(old.CommonName); n != "" {
			notes = append(notes, n)
		}
		audit(c, store, "vpn_user_renew", old.CommonName+" -> "+newCN, "ok")
		c.JSON(http.StatusOK, gin.H{"status": "renewed", "old": old.CommonName, "new": newCN, "new_id": newID, "notes": notes})
	})
}
