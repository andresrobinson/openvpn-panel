package api

import (
	"database/sql"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/cptn73m0/openvpn-panel/internal/db"
	"github.com/cptn73m0/openvpn-panel/internal/middleware"
	"github.com/cptn73m0/openvpn-panel/internal/model"
	"github.com/cptn73m0/openvpn-panel/internal/pki"
	"github.com/cptn73m0/openvpn-panel/internal/security"
	"golang.org/x/crypto/bcrypt"
)

type AuthAPI struct {
	Store *db.Store
	Guard *middleware.LoginGuard
}

func (a *AuthAPI) Login(c *gin.Context) {
	var req model.LoginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "bad request"})
		return
	}
	ip := c.ClientIP()

	if a.Guard.Locked(req.Username, ip) {
		a.Store.Audit(req.Username, "login", "", ip, "locked")
		c.JSON(http.StatusTooManyRequests, gin.H{"error": "too many failed attempts, try again later"})
		return
	}
	deny := func(reason string) {
		a.Guard.Fail(req.Username, ip)
		a.Store.Audit(req.Username, "login", "", ip, reason)
		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid credentials"})
	}

	admin, err := a.Store.AdminGetByUsername(req.Username)
	if err != nil {
		if err == db.ErrNotFound {
			bcrypt.CompareHashAndPassword(dummyHash, []byte(req.Password)) // equalise timing
			deny("denied")
			return
		}
		serverError(c, err)
		return
	}

	if err := bcrypt.CompareHashAndPassword([]byte(admin.PasswordHash), []byte(req.Password)); err != nil {
		deny("denied")
		return
	}

	if admin.TotpSecret != "" {
		if req.TotpCode == "" {
			// Password was right; this is not a failed attempt yet.
			c.JSON(http.StatusUnauthorized, gin.H{"error": "totp code required", "totp_required": true})
			return
		}
		if !middleware.ConsumeTOTP(admin.ID, admin.TotpSecret, req.TotpCode, time.Now()) {
			deny("denied_totp")
			return
		}
	}

	token, err := middleware.GenerateToken(admin.ID, admin.Username)
	if err != nil {
		serverError(c, err)
		return
	}
	a.Guard.Reset(req.Username, ip)
	middleware.ResetLoginAttempts(ip)
	a.Store.Audit(admin.Username, "login", "", ip, "ok")

	c.JSON(http.StatusOK, gin.H{"token": token, "user": admin})
}

func (a *AuthAPI) Me(c *gin.Context) {
	userID := c.GetInt("user_id")
	username := c.GetString("username")

	c.JSON(http.StatusOK, gin.H{
		"id": userID, "username": username,
	})
}

type VerifyRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

func (a *AuthAPI) Verify(c *gin.Context) {
	// Called only by the local OpenVPN auth-user-pass-verify script. Use the real TCP peer,
	// and refuse anything that came through a proxy: a local reverse proxy would otherwise
	// make every remote caller look like loopback.
	host, _, _ := net.SplitHostPort(c.Request.RemoteAddr)
	peer := net.ParseIP(host)
	h := c.Request.Header
	if peer == nil || !peer.IsLoopback() || h.Get("X-Forwarded-For") != "" || h.Get("X-Real-Ip") != "" || h.Get("Forwarded") != "" {
		c.JSON(http.StatusForbidden, gin.H{"status": "denied"})
		return
	}

	var req VerifyRequest
	if err := c.ShouldBindJSON(&req); err != nil || req.Username == "" || req.Password == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "bad request"})
		return
	}

	users, err := a.Store.VpnUserList()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error"})
		return
	}

	for _, u := range users {
		if !u.Enabled || (u.Username != req.Username && u.CommonName != req.Username) {
			continue
		}
		hash, err := a.Store.VpnUserPasswordHash(u.ID)
		if err != nil || hash == "" {
			continue
		}
		if bcrypt.CompareHashAndPassword([]byte(hash), []byte(req.Password)) == nil {
			a.Store.Audit(req.Username, "vpn_auth", "", c.ClientIP(), "ok")
			c.JSON(http.StatusOK, gin.H{"status": "ok"})
			return
		}
	}

	a.Store.Audit(req.Username, "vpn_auth", "", c.ClientIP(), "denied")
	c.JSON(http.StatusUnauthorized, gin.H{"status": "denied"})
}

func (a *AuthAPI) VerifyInternal(c *gin.Context) {
	var req struct {
		Username string `json:"username"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "bad request"})
		return
	}

	u, err := a.Store.VpnUserGetByCommonName(req.Username)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"status": "not found"})
		return
	}
	if !u.Enabled {
		c.JSON(http.StatusForbidden, gin.H{"status": "disabled"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "ok", "user": u})
}

func SetupAuthRoutes(r *gin.RouterGroup, store *db.Store) {
	a := &AuthAPI{Store: store, Guard: middleware.NewLoginGuard()}

	r.POST("/login", middleware.RateLimit(), a.Login)
	r.POST("/verify", a.Verify)
	r.GET("/me", middleware.AuthRequired(), a.Me)
	r.POST("/verify-internal", middleware.AuthRequired(), a.VerifyInternal)
}

func SetupAdminUserRoutes(r *gin.RouterGroup, store *db.Store) {
	r.GET("/", func(c *gin.Context) {
		admins, err := store.AdminList()
		if err != nil {
			serverError(c, err)
			return
		}
		c.JSON(http.StatusOK, admins)
	})

	r.POST("/", func(c *gin.Context) {
		var req model.LoginRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "bad request"})
			return
		}
		if !security.ValidName(req.Username) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "username may only contain letters, digits and . _ @ - (max 64)"})
			return
		}
		if err := security.ValidatePassword(req.Password, req.Username); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
		if err != nil {
			serverError(c, err)
			return
		}
		id, err := store.AdminCreate(req.Username, string(hash))
		if err != nil {
			c.JSON(http.StatusConflict, gin.H{"error": "username exists"})
			return
		}
		audit(c, store, "admin_create", req.Username, "ok")
		c.JSON(http.StatusCreated, gin.H{"id": id})
	})

	r.DELETE("/:id", func(c *gin.Context) {
		id := parseInt(c.Param("id"))
		if id == 0 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "bad id"})
			return
		}
		if id == c.GetInt("user_id") {
			c.JSON(http.StatusConflict, gin.H{"error": "cannot delete your own account"})
			return
		}
		admins, err := store.AdminList()
		if err != nil {
			serverError(c, err)
			return
		}
		if len(admins) <= 1 {
			c.JSON(http.StatusConflict, gin.H{"error": "cannot delete the last admin"})
			return
		}
		if err := store.AdminDelete(id); err != nil {
			serverError(c, err)
			return
		}
		audit(c, store, "admin_delete", strconv.Itoa(id), "ok")
		c.JSON(http.StatusOK, gin.H{"status": "deleted"})
	})
}

// parseInt parses a strictly numeric string; invalid input yields 0 (no row has id 0).
func parseInt(s string) int {
	n, err := strconv.Atoi(s)
	if err != nil || n < 0 {
		return 0
	}
	return n
}

// requireCA blocks actions that issue or revoke certificates while the PKI is read-only.
// A revoke that cannot update the CA and CRL must fail rather than pretend to succeed.
func requireCA(pk *pki.PKI) gin.HandlerFunc {
	return func(c *gin.Context) {
		if !pk.CanSign() {
			c.AbortWithStatusJSON(http.StatusConflict, gin.H{
				"error": "PKI is read-only: issuing, revoking and exporting certificates is disabled",
				"code":  "pki_readonly",
			})
		}
	}
}

func SetupVpnUserRoutes(r *gin.RouterGroup, store *db.Store, pk *pki.PKI) {
	needsCA := requireCA(pk)

	r.GET("/", func(c *gin.Context) {
		users, err := store.VpnUserList()
		if err != nil {
			serverError(c, err)
			return
		}
		c.JSON(http.StatusOK, users)
	})

	r.GET("/:id", func(c *gin.Context) {
		u, err := store.VpnUserGet(parseInt(c.Param("id")))
		if err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
			return
		}
		certs, _ := store.CertListByUser(u.ID)
		c.JSON(http.StatusOK, gin.H{"user": u, "certificates": certs})
	})

	r.POST("/", needsCA, func(c *gin.Context) {
		var req model.CreateUserRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "bad request"})
			return
		}

		if !security.ValidName(req.CommonName) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "common name may only contain letters, digits and . _ @ - (max 64)"})
			return
		}
		if req.Username != "" && !security.ValidName(req.Username) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid username"})
			return
		}
		if len(req.Email) > 254 || len(req.Notes) > 1000 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "email or notes too long"})
			return
		}
		if req.Password != "" {
			if err := security.ValidatePassword(req.Password, req.CommonName); err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
				return
			}
		}
		var passHash sql.NullString
		if req.Password != "" {
			hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
			if err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": "hash error"})
				return
			}
			passHash = sql.NullString{String: string(hash), Valid: true}
		}

		id, err := store.VpnUserCreate(req.CommonName, passHash)
		if err != nil {
			c.JSON(http.StatusConflict, gin.H{"error": "user already exists"})
			return
		}
		fail := func(msg string) {
			store.VpnUserDelete(id)
			c.JSON(http.StatusInternalServerError, gin.H{"error": msg})
		}

		extra := map[string]any{}
		if req.Username != "" {
			extra["username"] = req.Username
		}
		if req.Email != "" {
			extra["email"] = req.Email
		}
		if req.Notes != "" {
			extra["notes"] = req.Notes
		}
		if req.ExpiresAt != "" {
			extra["expires_at"] = req.ExpiresAt
		}
		if len(extra) > 0 {
			if err := store.VpnUserUpdate(id, extra); err != nil {
				fail("user update failed")
				return
			}
		}

		if ext := pk.External(); ext != nil {
			// Easy-RSA mode: the helper issues the certificate; the key stays on the server
			// and is only ever delivered inside the .ovpn profile.
			cc, err := ext.Issue(req.CommonName)
			if err != nil {
				store.VpnUserDelete(id)
				audit(c, store, "vpn_user_create", req.CommonName, "failed")
				helperError(c, err)
				return
			}
			syncFromHelper(store, ext)
			audit(c, store, "vpn_user_create", req.CommonName, "ok")
			c.JSON(http.StatusCreated, gin.H{
				"id": id, "common_name": req.CommonName, "serial_hex": cc.SerialHex, "fingerprint": cc.Fingerprint,
			})
			return
		}

		certPEM, keyPEM, serialHex, fingerprint, expiresAt, err := pk.GenerateClientCert(req.CommonName)
		if err != nil {
			fail("cert generation failed")
			return
		}

		certID, err := store.CertCreate(id, serialHex, "client", expiresAt, fingerprint)
		if err != nil {
			fail("cert store failed")
			return
		}

		audit(c, store, "vpn_user_create", req.CommonName, "ok")
		c.JSON(http.StatusCreated, gin.H{
			"id":          id,
			"common_name": req.CommonName,
			"cert_id":     certID,
			"serial_hex":  serialHex,
			"fingerprint": fingerprint,
			"cert_pem":    string(certPEM),
			"key_pem":     string(keyPEM),
			"ca_cert_pem": string(pk.CACertPEM()),
		})
	})

	r.PUT("/:id", func(c *gin.Context) {
		id := parseInt(c.Param("id"))
		var req struct {
			Email   *string `json:"email"`
			Notes   *string `json:"notes"`
			Enabled *bool   `json:"enabled"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "bad request"})
			return
		}
		fields := map[string]any{}
		if req.Email != nil {
			fields["email"] = *req.Email
		}
		if req.Notes != nil {
			fields["notes"] = *req.Notes
		}
		if req.Enabled != nil {
			fields["enabled"] = *req.Enabled
		}
		if len(fields) > 0 {
			if err := store.VpnUserUpdate(id, fields); err != nil {
				serverError(c, err)
				return
			}
		}
		audit(c, store, "vpn_user_update", strconv.Itoa(id), "ok")
		c.JSON(http.StatusOK, gin.H{"status": "updated"})
	})

	r.DELETE("/:id", needsCA, func(c *gin.Context) {
		id := parseInt(c.Param("id"))
		if ok, _ := revokeUserInPKI(c, store, pk, id, "vpn_user_delete"); !ok {
			return
		}
		if err := store.CertRevokeAllForUser(id); err != nil {
			serverError(c, err)
			return
		}
		if err := store.VpnUserDelete(id); err != nil {
			serverError(c, err)
			return
		}
		audit(c, store, "vpn_user_delete", strconv.Itoa(id), "ok")
		c.JSON(http.StatusOK, gin.H{"status": "deleted"})
	})

	r.POST("/:id/revoke", needsCA, func(c *gin.Context) {
		id := parseInt(c.Param("id"))
		ok, notes := revokeUserInPKI(c, store, pk, id, "vpn_user_revoke")
		if !ok {
			return
		}
		if err := store.CertRevokeAllForUser(id); err != nil {
			serverError(c, err)
			return
		}
		audit(c, store, "vpn_user_revoke", strconv.Itoa(id), "ok")
		u, _ := store.VpnUserGet(id)
		if n := kick(u.CommonName); n != "" {
			notes = append(notes, n)
		}
		c.JSON(http.StatusOK, gin.H{"status": "revoked", "notes": notes, "common_name": u.CommonName})
	})

	r.POST("/:id/enable", func(c *gin.Context) {
		if err := store.VpnUserSetEnabled(parseInt(c.Param("id")), true); err != nil {
			serverError(c, err)
			return
		}
		c.JSON(http.StatusOK, gin.H{"status": "enabled"})
	})

	r.POST("/:id/disable", func(c *gin.Context) {
		if err := store.VpnUserSetEnabled(parseInt(c.Param("id")), false); err != nil {
			serverError(c, err)
			return
		}
		c.JSON(http.StatusOK, gin.H{"status": "disabled"})
	})

	r.GET("/:id/download", needsCA, func(c *gin.Context) {
		serveProfile(c, store, pk, parseInt(c.Param("id")))
	})
}

func safeFileName(s string) string {
	return strings.Map(func(r rune) rune {
		if r == '"' || r == '\\' || r < 32 {
			return '_'
		}
		return r
	}, s)
}

// serveProfile writes the .ovpn for a VPN user as a download (or a JSON error).
func serveProfile(c *gin.Context, store *db.Store, pk *pki.PKI, id int) {
	u, err := store.VpnUserGet(id)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
		return
	}

	if !u.Enabled {
		c.JSON(http.StatusForbidden, gin.H{"error": "user disabled"})
		return
	}

	if ext := pk.External(); ext != nil {
		host, _ := store.SettingsGet("server_host")
		portStr, _ := store.SettingsGet("server_port")
		proto, _ := store.SettingsGet("protocol")
		port := parseInt(portStr)
		if port == 0 {
			if d := detectedServerPort(); d != 0 {
				port = d
			} else {
				port = 1194
			}
		}
		if proto == "" {
			proto = detectedServerProto()
		}
		profile, err := ext.Profile(u.CommonName, pki.ProfileOptions{Host: host, Port: port, Proto: proto})
		if err != nil {
			audit(c, store, "ovpn_download", strconv.Itoa(id), "failed")
			helperError(c, err)
			return
		}
		audit(c, store, "ovpn_download", strconv.Itoa(id), "ok")
		c.Header("Content-Type", "application/x-openvpn-profile")
		c.Header("Content-Disposition", "attachment; filename=\""+safeFileName(u.CommonName)+".ovpn\"")
		c.Data(http.StatusOK, "application/x-openvpn-profile", profile)
		return
	}

	// Private keys are never stored, so each profile download gets a fresh
	// client certificate, which is recorded so it can be listed and revoked.
	certPEM, keyPEM, serialHex, fingerprint, expiresAt, err := pk.GenerateClientCert(u.CommonName)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "cert generation failed"})
		return
	}
	if _, err := store.CertCreate(id, serialHex, "client", expiresAt, fingerprint); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "cert store failed"})
		return
	}

	host, _ := store.SettingsGet("server_host")
	portStr, _ := store.SettingsGet("server_port")
	proto, _ := store.SettingsGet("protocol")
	port := parseInt(portStr)
	if port == 0 {
		port = 1194
	}

	ovpn := pk.GenerateOvpn(pki.OvpnConfig{
		ServerHost: host,
		ServerPort: port,
		Protocol:   proto,
		CACertPEM:  string(pk.CACertPEM()),
		ClientCert: string(certPEM),
		ClientKey:  string(keyPEM),
	})

	name := strings.Map(func(r rune) rune {
		if r == '"' || r == '\\' || r < 32 {
			return '_'
		}
		return r
	}, u.CommonName)
	audit(c, store, "ovpn_download", strconv.Itoa(id), "ok")
	c.Header("Content-Type", "application/x-openvpn-profile")
	c.Header("Content-Disposition", "attachment; filename=\""+name+".ovpn\"")
	c.Data(http.StatusOK, "application/x-openvpn-profile", ovpn)
}
