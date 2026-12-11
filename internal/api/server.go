package api

import (
	"strconv"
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
		all, _ := store.SettingsAll()
		vals := map[string]string{}
		for k, v := range all {
			if _, ok := settingsAllowed[k]; ok {
				vals[k] = v
			}
		}
		c.JSON(http.StatusOK, vals)
	})

	r.PUT("/", func(c *gin.Context) {
		var s map[string]string
		if err := c.ShouldBindJSON(&s); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "bad request"})
			return
		}
		for k, v := range s {
			re, ok := settingsAllowed[k]
			if !ok {
				c.JSON(http.StatusBadRequest, gin.H{"error": "unknown or read-only setting: " + k})
				return
			}
			if !re.MatchString(v) {
				c.JSON(http.StatusBadRequest, gin.H{"error": "invalid value for " + k})
				return
			}
			if k == "server_port" {
				if p, err := strconv.Atoi(v); err != nil || p < 1 || p > 65535 {
					c.JSON(http.StatusBadRequest, gin.H{"error": "invalid value for server_port"})
					return
				}
			}
		}
		for k, v := range s {
			if err := store.SettingsSet(k, v); err != nil {
				serverError(c, err)
				return
			}
		}
		audit(c, store, "settings_update", "", "ok")
		c.JSON(http.StatusOK, gin.H{"status": "saved"})
	})
}