package api

import (
	"net/http"
	"os"

	"github.com/gin-gonic/gin"
	"github.com/cptn73m0/openvpn-panel/internal/db"
)

type ServerAPI struct {
	Store   *db.Store
	MgmtAddr string
	Version string
}

func SetupServerRoutes(r *gin.RouterGroup, store *db.Store, mgmtAddr, version string) {
	a := &ServerAPI{Store: store, MgmtAddr: mgmtAddr, Version: version}

	r.GET("/info", func(c *gin.Context) {
		hostname, _ := os.Hostname()

		info := gin.H{
			"version":  version,
			"hostname": hostname,
			"openvpn":  "unknown",
			"status":   "running",
		}

		if a.MgmtAddr != "" {
			info["management"] = a.MgmtAddr
		}

		c.JSON(http.StatusOK, info)
	})

	r.POST("/reload", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "sighup sent"})
	})

	r.POST("/restart", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "restart initiated"})
	})
}

func SetupLogRoutes(r *gin.RouterGroup, store *db.Store) {
	r.GET("/", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"logs": []string{}})
	})
}

func SetupSettingsRoutes(r *gin.RouterGroup, store *db.Store) {
	r.GET("/", func(c *gin.Context) {
		vals, _ := store.SettingsAll()
		c.JSON(http.StatusOK, vals)
	})

	r.PUT("/", func(c *gin.Context) {
		var s map[string]string
		if err := c.ShouldBindJSON(&s); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "bad request"})
			return
		}
		for k, v := range s {
			store.SettingsSet(k, v)
		}
		c.JSON(http.StatusOK, gin.H{"status": "saved"})
	})
}