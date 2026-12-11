package api

import (
	"context"
	"net/http"
	"time"

	"github.com/cptn73m0/openvpn-panel/internal/db"
	"github.com/cptn73m0/openvpn-panel/internal/update"
	"github.com/gin-gonic/gin"
)

// SetupUpdateRoutes exposes the update CHECK only. Installing an update is a deliberate
// action done as root with the installer; the web process never replaces its own binary.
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
}
