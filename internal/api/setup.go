package api

import (
	"fmt"
	"net/http"
	"sync"

	"github.com/gin-gonic/gin"
	"github.com/cptn73m0/openvpn-panel/internal/db"
	"github.com/cptn73m0/openvpn-panel/internal/deploy"
	"github.com/cptn73m0/openvpn-panel/internal/middleware"
	"github.com/cptn73m0/openvpn-panel/internal/monitor"
	"github.com/cptn73m0/openvpn-panel/internal/pki"
)

type SetupAPI struct {
	Store   *db.Store
	PKI     *pki.PKI
	Watcher *monitor.StatusFileWatcher
	MgmtAddr string

	mu       sync.Mutex
	deployLog *deploy.LogBuffer
	deployErr error
	deployDone bool
}

func SetupSetupRoutes(r *gin.RouterGroup, store *db.Store, pk *pki.PKI, watcher *monitor.StatusFileWatcher, mgmtAddr string) {
	a := &SetupAPI{Store: store, PKI: pk, Watcher: watcher, MgmtAddr: mgmtAddr}

	r.GET("/status", middleware.AuthRequired(), func(c *gin.Context) {
		st, err := store.SetupGet()
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, st)
	})

	r.POST("/connect", middleware.AuthRequired(), func(c *gin.Context) {
		var req struct {
			MgmtAddr     string `json:"mgmt_addr" binding:"required"`
			StatusFile   string `json:"status_file"`
			ServerHost   string `json:"server_host"`
			ServerPort   int    `json:"server_port"`
			Protocol     string `json:"protocol"`
			CaCertPEM    string `json:"ca_cert_pem"`
			CaKeyPEM     string `json:"ca_key_pem"`
			CaPassphrase string `json:"ca_passphrase"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "mgmt_addr is required"})
			return
		}

		if req.CaCertPEM != "" && req.CaKeyPEM != "" {
			if err := a.PKI.ImportCA([]byte(req.CaCertPEM), []byte(req.CaKeyPEM), req.CaPassphrase); err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": fmt.Sprintf("import CA: %v", err)})
				return
			}
		}

		store.SettingsSet("mgmt_addr", req.MgmtAddr)
		if req.StatusFile != "" {
			store.SettingsSet("status_file", req.StatusFile)
			if a.Watcher != nil {
				a.Watcher.SetPath(req.StatusFile)
				a.Watcher.Stop()
				a.Watcher.Start()
			}
		}
		if req.ServerHost != "" {
			store.SettingsSet("server_host", req.ServerHost)
		}
		if req.ServerPort > 0 {
			store.SettingsSet("server_port", fmt.Sprintf("%d", req.ServerPort))
		}
		if req.Protocol != "" {
			store.SettingsSet("protocol", req.Protocol)
		}

		if err := store.SetupSetFinished("connect", map[string]any{
			"mgmt_addr":   req.MgmtAddr,
			"status_file": req.StatusFile,
			"server_host": req.ServerHost,
			"server_port": req.ServerPort,
			"protocol":    req.Protocol,
		}); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}

		c.JSON(http.StatusOK, gin.H{"status": "ok", "message": "connected to existing server"})
	})

	r.POST("/deploy", middleware.AuthRequired(), func(c *gin.Context) {
		var req struct {
			ServerHost string `json:"server_host" binding:"required"`
			ServerPort int    `json:"server_port"`
			Protocol   string `json:"protocol"`
			DnsServers string `json:"dns_servers"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "server_host is required"})
			return
		}
		if req.ServerPort == 0 {
			req.ServerPort = 1194
		}
		if req.Protocol == "" {
			req.Protocol = "udp"
		}

		caPEM := a.PKI.CACertPEM()
		certPEM, keyPEM, _, _, err := a.PKI.GenerateServerCert(req.ServerHost)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("generate cert: %v", err)})
			return
		}

		store.SettingsSet("server_host", req.ServerHost)
		store.SettingsSet("server_port", fmt.Sprintf("%d", req.ServerPort))
		store.SettingsSet("protocol", req.Protocol)
		store.SettingsSet("mgmt_addr", "127.0.0.1:7505")
		if req.DnsServers != "" {
			store.SettingsSet("dns_servers", req.DnsServers)
		}

		logBuf := deploy.NewLogBuffer()
		a.mu.Lock()
		a.deployLog = logBuf
		a.deployErr = nil
		a.deployDone = false
		a.mu.Unlock()

		go func() {
			err := deploy.Deploy(deploy.Config{
				ServerHost: req.ServerHost,
				ServerPort: req.ServerPort,
				Protocol:   req.Protocol,
				DnsServers: req.DnsServers,
				CaCertPEM:  string(caPEM),
				ServerCert: string(certPEM),
				ServerKey:  string(keyPEM),
			}, logBuf)

			a.mu.Lock()
			a.deployErr = err
			a.deployDone = true
			a.mu.Unlock()

			if err == nil {
				a.Store.SetupSetFinished("deploy", map[string]any{
					"server_host": req.ServerHost,
					"server_port": req.ServerPort,
					"protocol":    req.Protocol,
					"dns_servers": req.DnsServers,
				})
			}
		}()

		c.JSON(http.StatusOK, gin.H{
			"status": "deploying",
		})
	})

	r.GET("/deploy/logs", middleware.AuthRequired(), func(c *gin.Context) {
		since := 0
		fmt.Sscanf(c.Query("since"), "%d", &since)

		a.mu.Lock()
		logBuf := a.deployLog
		done := a.deployDone
		deployErr := a.deployErr
		a.mu.Unlock()

		if logBuf == nil {
			c.JSON(http.StatusOK, gin.H{"lines": []string{}, "total": 0, "done": false})
			return
		}

		lines, total := logBuf.Lines(since)
		c.JSON(http.StatusOK, gin.H{
			"lines": lines,
			"total": total,
			"done":  done,
			"error": errStr(deployErr),
		})
	})

	r.POST("/reset", middleware.AuthRequired(), func(c *gin.Context) {
		if err := store.SetupReset(); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"status": "reset"})
	})
}

func errStr(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}