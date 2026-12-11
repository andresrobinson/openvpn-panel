package api

import (
	"log"
	"net/http"
	"regexp"
	"strconv"
	"time"

	"github.com/cptn73m0/openvpn-panel/internal/db"
	"github.com/cptn73m0/openvpn-panel/internal/middleware"
	"github.com/cptn73m0/openvpn-panel/internal/security"
	"github.com/gin-gonic/gin"
	"golang.org/x/crypto/bcrypt"
)

// serverError logs the real error and returns a generic message (ASVS 7.4.1).
func serverError(c *gin.Context, err error) {
	log.Printf("api error: %s %s: %v", c.Request.Method, c.FullPath(), err)
	c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
}

// audit records a security-relevant event. target must never contain secrets.
func audit(c *gin.Context, store *db.Store, action, target, result string) {
	actor := c.GetString("username")
	store.Audit(actor, action, target, c.ClientIP(), result)
}

// ValidCommonName is exported so the public-access gate can exercise it.
func ValidCommonName(s string) bool { return security.ValidName(s) }

// dummyHash makes unknown-user logins cost the same as known-user logins.
var dummyHash, _ = bcrypt.GenerateFromPassword([]byte("dummy-password-for-timing"), bcrypt.DefaultCost)

func SetupSessionRoutes(r *gin.RouterGroup, store *db.Store) {
	r.POST("/logout", middleware.AuthRequired(), func(c *gin.Context) {
		exp, _ := c.Get("token_exp")
		t, _ := exp.(time.Time)
		if t.IsZero() {
			t = time.Now().Add(middleware.TokenTTL)
		}
		if err := store.TokenRevoke(c.GetString("jti"), t); err != nil {
			serverError(c, err)
			return
		}
		audit(c, store, "logout", "", "ok")
		c.JSON(http.StatusOK, gin.H{"status": "logged out"})
	})

	r.POST("/password", middleware.AuthRequired(), func(c *gin.Context) {
		var req struct {
			Current string `json:"current" binding:"required"`
			New     string `json:"new" binding:"required"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "bad request"})
			return
		}
		id := c.GetInt("user_id")
		admin, err := store.AdminGet(id)
		if err != nil || bcrypt.CompareHashAndPassword([]byte(admin.PasswordHash), []byte(req.Current)) != nil {
			audit(c, store, "password_change", "", "denied")
			c.JSON(http.StatusUnauthorized, gin.H{"error": "current password is wrong"})
			return
		}
		if err := security.ValidatePassword(req.New, admin.Username); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		hash, err := bcrypt.GenerateFromPassword([]byte(req.New), bcrypt.DefaultCost)
		if err != nil {
			serverError(c, err)
			return
		}
		if err := store.AdminSetPassword(id, string(hash)); err != nil {
			serverError(c, err)
			return
		}
		audit(c, store, "password_change", "", "ok")
		c.JSON(http.StatusOK, gin.H{"status": "changed"})
	})

	r.POST("/totp/setup", middleware.AuthRequired(), func(c *gin.Context) {
		var req struct {
			Password string `json:"password" binding:"required"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "bad request"})
			return
		}
		id := c.GetInt("user_id")
		admin, err := store.AdminGet(id)
		if err != nil || bcrypt.CompareHashAndPassword([]byte(admin.PasswordHash), []byte(req.Password)) != nil {
			audit(c, store, "totp_setup", "", "denied")
			c.JSON(http.StatusUnauthorized, gin.H{"error": "password is wrong"})
			return
		}
		if admin.TotpSecret != "" {
			c.JSON(http.StatusConflict, gin.H{"error": "two-factor is already enabled; disable it first"})
			return
		}
		secret, err := security.NewTOTPSecret()
		if err != nil {
			serverError(c, err)
			return
		}
		if err := store.AdminSetTotpPending(id, secret); err != nil {
			serverError(c, err)
			return
		}
		audit(c, store, "totp_setup", "", "pending")
		c.JSON(http.StatusOK, gin.H{
			"secret":      secret,
			"otpauth_uri": security.TOTPURI("OVPN Panel", admin.Username, secret),
		})
	})

	r.POST("/totp/enable", middleware.AuthRequired(), func(c *gin.Context) {
		var req struct {
			Code string `json:"code" binding:"required"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "bad request"})
			return
		}
		id := c.GetInt("user_id")
		pending, err := store.AdminTotpPending(id)
		if err != nil || pending == "" {
			c.JSON(http.StatusConflict, gin.H{"error": "start the setup first"})
			return
		}
		if !middleware.VerifyTOTP(pending, req.Code, time.Now()) {
			audit(c, store, "totp_enable", "", "denied")
			c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid code"})
			return
		}
		if err := store.AdminEnableTotp(id, pending); err != nil {
			serverError(c, err)
			return
		}
		audit(c, store, "totp_enable", "", "ok")
		c.JSON(http.StatusOK, gin.H{"status": "enabled"})
	})

	r.POST("/totp/disable", middleware.AuthRequired(), func(c *gin.Context) {
		var req struct {
			Password string `json:"password" binding:"required"`
			Code     string `json:"code" binding:"required"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "bad request"})
			return
		}
		id := c.GetInt("user_id")
		admin, err := store.AdminGet(id)
		if err != nil || bcrypt.CompareHashAndPassword([]byte(admin.PasswordHash), []byte(req.Password)) != nil ||
			admin.TotpSecret == "" || !middleware.ConsumeTOTP(id, admin.TotpSecret, req.Code, time.Now()) {
			audit(c, store, "totp_disable", "", "denied")
			c.JSON(http.StatusUnauthorized, gin.H{"error": "password or code is wrong"})
			return
		}
		if err := store.AdminDisableTotp(id); err != nil {
			serverError(c, err)
			return
		}
		audit(c, store, "totp_disable", "", "ok")
		c.JSON(http.StatusOK, gin.H{"status": "disabled"})
	})

	r.GET("/me/security", middleware.AuthRequired(), func(c *gin.Context) {
		admin, err := store.AdminGet(c.GetInt("user_id"))
		if err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
			return
		}
		c.JSON(http.StatusOK, gin.H{"totp_enabled": admin.TotpSecret != ""})
	})
}

func SetupAuditRoutes(r *gin.RouterGroup, store *db.Store) {
	r.GET("/", func(c *gin.Context) {
		limit, _ := strconv.Atoi(c.DefaultQuery("limit", "200"))
		entries, err := store.AuditList(limit)
		if err != nil {
			serverError(c, err)
			return
		}
		c.JSON(http.StatusOK, entries)
	})
}

// settingsAllowed lists the keys the settings API may write.
var settingsAllowed = map[string]*regexp.Regexp{
	"server_host":      regexp.MustCompile(`^[A-Za-z0-9.:\-\[\]]{1,253}$`),
	"server_port":      regexp.MustCompile(`^[0-9]{1,5}$`),
	"protocol":         regexp.MustCompile(`^(udp|tcp)$`),
	"dns_servers":      regexp.MustCompile(`^[0-9A-Fa-f.:, ]{0,200}$`),
	"status_file":      regexp.MustCompile(`^[^\x00-\x1f]{0,300}$`),
	"mgmt_addr":        regexp.MustCompile(`^[A-Za-z0-9.\-:\[\]]{0,253}$`),
	"easyrsa_pki_dir":  regexp.MustCompile(`^[^\x00-\x1f]{0,300}$`),
	"server_cert_name": regexp.MustCompile(`^[A-Za-z0-9._@-]{0,64}$`),
	"update_check":     regexp.MustCompile(`^(on|off)$`),
}
