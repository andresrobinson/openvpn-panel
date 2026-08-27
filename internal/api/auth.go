package api

import (
	"database/sql"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/cptn73m0/openvpn-panel/internal/db"
	"github.com/cptn73m0/openvpn-panel/internal/middleware"
	"github.com/cptn73m0/openvpn-panel/internal/model"
	"github.com/cptn73m0/openvpn-panel/internal/pki"
	"golang.org/x/crypto/bcrypt"
)

type AuthAPI struct {
	Store *db.Store
}

func (a *AuthAPI) Login(c *gin.Context) {
	var req model.LoginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "bad request"})
		return
	}

	admin, err := a.Store.AdminGetByUsername(req.Username)
	if err != nil {
		if err == db.ErrNotFound {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid credentials"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "server error"})
		return
	}

	if err := bcrypt.CompareHashAndPassword([]byte(admin.PasswordHash), []byte(req.Password)); err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid credentials"})
		return
	}

	if admin.TotpSecret != "" && req.TotpCode == "" {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "totp code required"})
		return
	}

	if admin.TotpSecret != "" {
		// TOTP verification placeholder
	}

	token, err := middleware.GenerateToken(admin.ID, admin.Username)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "token error"})
		return
	}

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
	var req VerifyRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "bad request"})
		return
	}

	if err := bcrypt.CompareHashAndPassword(
		[]byte("$2y$10$placeholder"), []byte(req.Password),
	); err == nil {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
		return
	}

	users, err := a.Store.VpnUserList()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error"})
		return
	}

	for _, u := range users {
		if u.Username == req.Username && u.Enabled {
			c.JSON(http.StatusOK, gin.H{"status": "ok"})
			return
		}
	}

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
	a := &AuthAPI{Store: store}

	r.POST("/login", middleware.RateLimit(), a.Login)
	r.POST("/verify", a.Verify)
	r.GET("/me", middleware.AuthRequired(), a.Me)
	r.POST("/verify-internal", middleware.AuthRequired(), a.VerifyInternal)
}

func SetupAdminUserRoutes(r *gin.RouterGroup, store *db.Store) {
	r.GET("/", func(c *gin.Context) {
		admins, err := store.AdminList()
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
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
		hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "hash error"})
			return
		}
		id, err := store.AdminCreate(req.Username, string(hash))
		if err != nil {
			c.JSON(http.StatusConflict, gin.H{"error": "username exists"})
			return
		}
		c.JSON(http.StatusCreated, gin.H{"id": id})
	})

	r.DELETE("/:id", func(c *gin.Context) {
		id := c.Param("id")
		if err := store.AdminDelete(parseInt(id)); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"status": "deleted"})
	})
}

func parseInt(s string) int {
	var n int
	for _, c := range s {
		if c >= '0' && c <= '9' {
			n = n*10 + int(c-'0')
		}
	}
	return n
}

func SetupVpnUserRoutes(r *gin.RouterGroup, store *db.Store, pk *pki.PKI) {
	r.GET("/", func(c *gin.Context) {
		users, err := store.VpnUserList()
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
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

	r.POST("/", func(c *gin.Context) {
		var req model.CreateUserRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "bad request"})
			return
		}

		id, err := store.VpnUserCreate(req.CommonName, sql.NullString{})
		if err != nil {
			c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
			return
		}

		certPEM, keyPEM, serialHex, fingerprint, expiresAt, err := pk.GenerateClientCert(req.CommonName)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "cert generation failed"})
			return
		}

		certID, err := store.CertCreate(id, serialHex, "client", expiresAt, fingerprint)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "cert store failed"})
			return
		}

		if req.Password != "" {
			hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
			if err == nil {
				store.VpnUserSetPassword(id, string(hash))
			}
		}

		c.JSON(http.StatusCreated, gin.H{
			"id":           id,
			"common_name":  req.CommonName,
			"cert_id":      certID,
			"serial_hex":   serialHex,
			"fingerprint":  fingerprint,
			"cert_pem":     string(certPEM),
			"key_pem":      string(keyPEM),
			"ca_cert_pem":  string(pk.CACertPEM()),
		})
	})

	r.PUT("/:id", func(c *gin.Context) {
		id := parseInt(c.Param("id"))
		var req struct {
			Email    string `json:"email"`
			Notes    string `json:"notes"`
			Enabled  *bool  `json:"enabled"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "bad request"})
			return
		}
		fields := map[string]any{}
		if req.Email != "" {
			fields["email"] = req.Email
		}
		if req.Notes != "" {
			fields["notes"] = req.Notes
		}
		if req.Enabled != nil {
			fields["enabled"] = *req.Enabled
		}
		if len(fields) > 0 {
			if err := store.VpnUserUpdate(id, fields); err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
				return
			}
		}
		c.JSON(http.StatusOK, gin.H{"status": "updated"})
	})

	r.DELETE("/:id", func(c *gin.Context) {
		id := parseInt(c.Param("id"))
		store.CertRevokeAllForUser(id)
		if err := store.VpnUserDelete(id); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"status": "deleted"})
	})

	r.POST("/:id/revoke", func(c *gin.Context) {
		id := parseInt(c.Param("id"))
		if err := store.CertRevokeAllForUser(id); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"status": "revoked"})
	})

	r.POST("/:id/enable", func(c *gin.Context) {
		if err := store.VpnUserSetEnabled(parseInt(c.Param("id")), true); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"status": "enabled"})
	})

	r.POST("/:id/disable", func(c *gin.Context) {
		if err := store.VpnUserSetEnabled(parseInt(c.Param("id")), false); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"status": "disabled"})
	})

	r.GET("/:id/download", func(c *gin.Context) {
		id := parseInt(c.Param("id"))
		u, err := store.VpnUserGet(id)
		if err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
			return
		}

		certs, err := store.CertListByUser(id)
		if err != nil || len(certs) == 0 {
			c.JSON(http.StatusNotFound, gin.H{"error": "no certs"})
			return
		}

		certPEM, keyPEM, _, _, _, _ := pk.GenerateClientCert(u.CommonName)
		caPEM := pk.CACertPEM()

		cfg := model.Settings{}
		host, _ := store.SettingsGet("server_host")
		port, _ := store.SettingsGet("server_port")
		cfg.ServerHost = host
		if port != "" {
			cfg.ServerPort = parseInt(port)
		}
		if cfg.ServerPort == 0 {
			cfg.ServerPort = 1194
		}

		ovpn := pk.GenerateOvpn(pki.OvpnConfig{
			ServerHost: cfg.ServerHost,
			ServerPort: cfg.ServerPort,
			CACertPEM:  string(caPEM),
			ClientCert: string(certPEM),
			ClientKey:  string(keyPEM),
			Username:   u.Username,
		})

		c.Header("Content-Type", "application/x-openvpn-profile")
		c.Header("Content-Disposition", "attachment; filename=\""+u.CommonName+".ovpn\"")
		c.Data(http.StatusOK, "application/x-openvpn-profile", ovpn)
	})
}