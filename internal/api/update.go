package api

import (
	"context"
	"net/http"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/cptn73m0/openvpn-panel/internal/db"
	"github.com/cptn73m0/openvpn-panel/internal/update"
	"github.com/gin-gonic/gin"
)

// updatePaths locates the request/state files shared with the root update unit (tests replace it).
var updatePaths = update.DefaultPaths

// SetupUpdateRoutes exposes the update check and a REQUEST to install. The web process never
// replaces its own binary: it drops a request file that a root unit (installed on purpose with
// `-install-updater`) acts on with the installer's own verification and rollback.
func SetupUpdateRoutes(r *gin.RouterGroup, store *db.Store, ch *update.Checker) {
	r.GET("/", func(c *gin.Context) {
		c.JSON(http.StatusOK, ch.Last())
	})

	r.POST("/check", func(c *gin.Context) {
		if ch == nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "update checks are not configured"})
			return
		}
		ctx, cancel := context.WithTimeout(c.Request.Context(), 15*time.Second)
		defer cancel()
		st := ch.Check(ctx)
		result := "ok"
		if st.Error != "" {
			result = "failed"
		}
		audit(c, store, "update_check", st.Latest, result)
		c.JSON(http.StatusOK, st)
	})

	r.GET("/install", func(c *gin.Context) {
		st, _ := updatePaths.ReadStatus()
		c.Header("Cache-Control", "no-store")
		c.JSON(http.StatusOK, gin.H{
			"installed": updatePaths.Installed(),
			"pending":   updatePaths.Pending(),
			"status":    st,
		})
	})

	r.POST("/install", func(c *gin.Context) {
		var req struct {
			Password      string `json:"password"`
			AllowUnsigned bool   `json:"allow_unsigned"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "bad request"})
			return
		}
		admin, err := store.AdminGet(c.GetInt("user_id"))
		if err != nil || bcrypt.CompareHashAndPassword([]byte(admin.PasswordHash), []byte(req.Password)) != nil {
			audit(c, store, "update_install", "", "denied")
			c.JSON(http.StatusForbidden, gin.H{"error": "wrong password"})
			return
		}
		if !updatePaths.Installed() {
			c.JSON(http.StatusConflict, gin.H{"error": "one-click updates are not enabled on this server: run `sudo ovpn-panel -install-updater` once"})
			return
		}
		if last := ch.Last(); ch == nil || !(last.Available || (!last.Comparable && last.Latest != "")) {
			c.JSON(http.StatusConflict, gin.H{"error": "no newer release is known: check for updates first"})
			return
		}
		if st, _ := updatePaths.ReadStatus(); st != nil && st.State == "running" && time.Since(st.Started) < 20*time.Minute {
			c.JSON(http.StatusConflict, gin.H{"error": "an update is already running"})
			return
		}
		if err := updatePaths.WriteRequest(update.Request{AllowUnsigned: req.AllowUnsigned, By: admin.Username, At: time.Now().UTC()}); err != nil {
			audit(c, store, "update_install", ch.Last().Latest, "failed")
			c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
			return
		}
		audit(c, store, "update_install", ch.Last().Latest, "requested")
		c.JSON(http.StatusAccepted, gin.H{"ok": true})
	})
}
