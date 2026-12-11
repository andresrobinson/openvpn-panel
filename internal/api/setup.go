package api

import (
	"fmt"
	"net/http"
	"sync"

	"github.com/gin-gonic/gin"
	"github.com/cptn73m0/openvpn-panel/internal/db"
	"github.com/cptn73m0/openvpn-panel/internal/detect"
	"github.com/cptn73m0/openvpn-panel/internal/easyrsa"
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
			serverError(c, err)
			return
		}
		c.JSON(http.StatusOK, gin.H{
			"mode":     st.Mode,
			"finished": st.Finished,
			"data":     st.Data,
			"pki": gin.H{
				"mode":       pk.Mode(),
				"ca_present": pk.CAExists(),
				"can_sign":   pk.CanSign(),
			},
			"helper": helperInfo(pk),
		})
	})

	// Read-only detection of the existing OpenVPN installation.
	r.GET("/detect", middleware.AuthRequired(), func(c *gin.Context) {
		c.JSON(http.StatusOK, detect.Run(detect.Options{}))
	})

	// Lets the person choose how the panel handles the CA during setup.
	r.POST("/pki-mode", middleware.AuthRequired(), func(c *gin.Context) {
		var req struct {
			Mode         string `json:"mode" binding:"required"`
			CaPassphrase string `json:"ca_passphrase"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "mode is required"})
			return
		}
		mode, ok := pki.ParseMode(req.Mode)
		if !ok {
			c.JSON(http.StatusBadRequest, gin.H{"error": "mode must be readonly, managed, new or easyrsa"})
			return
		}
		if mode == pki.ModeEasyRSA {
			if pk.HelperSocket == "" {
				c.JSON(http.StatusConflict, gin.H{"error": "the certificate helper is not installed: run `sudo ovpn-panel -install-managed` on the server", "code": "helper_missing"})
				return
			}
			client := easyrsa.NewClient(pk.HelperSocket)
			if err := pk.UseExternal(client); err != nil {
				c.JSON(http.StatusConflict, gin.H{"error": err.Error(), "code": "helper_unavailable"})
				return
			}
			if err := store.SettingsSet("pki_mode", string(pki.ModeEasyRSA)); err != nil {
				serverError(c, err)
				return
			}
			syncFromHelper(store, pk.External())
			audit(c, store, "pki_mode", "easyrsa", "ok")
			c.JSON(http.StatusOK, gin.H{"status": "ok", "mode": mode, "can_sign": pk.CanSign()})
			return
		}
		if mode == pki.ModeNew && pk.CAExists() {
			c.JSON(http.StatusConflict, gin.H{"error": "a CA already exists; refusing to create a new one"})
			return
		}
		if mode == pki.ModeManaged && !pk.CAExists() {
			c.JSON(http.StatusConflict, gin.H{"error": "no CA found in the PKI directory"})
			return
		}
		if err := pk.Apply(mode, req.CaPassphrase); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		// A CA that was just created is simply "managed" on every later start.
		persist := mode
		if mode == pki.ModeNew {
			persist = pki.ModeManaged
		}
		if err := store.SettingsSet("pki_mode", string(persist)); err != nil {
			serverError(c, err)
			return
		}
		audit(c, store, "pki_mode", string(mode), "ok")
		c.JSON(http.StatusOK, gin.H{"status": "ok", "mode": mode, "can_sign": pk.CanSign()})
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
			PkiDir         string `json:"pki_dir"`
			ServerCertName string `json:"server_cert_name"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "mgmt_addr is required"})
			return
		}

		if req.CaCertPEM != "" && req.CaKeyPEM != "" {
			if !a.PKI.CanSign() {
				c.JSON(http.StatusConflict, gin.H{"error": "PKI is read-only: choose managed or new PKI mode before importing a CA"})
				return
			}
			if err := a.PKI.ImportCA([]byte(req.CaCertPEM), []byte(req.CaKeyPEM), req.CaPassphrase); err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": fmt.Sprintf("import CA: %v", err)})
				return
			}
		}

		store.SettingsSet("mgmt_addr", req.MgmtAddr)
		var inventory gin.H
		if req.PkiDir != "" {
			store.SettingsSet("easyrsa_pki_dir", req.PkiDir)
			if req.ServerCertName != "" {
				store.SettingsSet("server_cert_name", req.ServerCertName)
			}
			if added, updated, err := SyncInventory(store, req.PkiDir); err != nil {
				inventory = gin.H{"error": err.Error()}
			} else {
				inventory = gin.H{"added": added, "updated": updated}
			}
		}
		if req.StatusFile != "" {
			store.SettingsSet("status_file", req.StatusFile)
			a.Watcher.Restart(req.StatusFile)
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
			serverError(c, err)
			return
		}

		audit(c, store, "setup_connect", "", "ok")
		c.JSON(http.StatusOK, gin.H{"status": "ok", "message": "connected to existing server", "inventory": inventory})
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

		if !a.PKI.CanSign() {
			c.JSON(http.StatusConflict, gin.H{"error": "deploy needs a CA: choose managed or new PKI mode first"})
			return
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

		audit(c, store, "setup_deploy", req.ServerHost, "started")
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
			serverError(c, err)
			return
		}
		audit(c, store, "setup_reset", "", "ok")
		c.JSON(http.StatusOK, gin.H{"status": "reset"})
	})
}

func errStr(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}
// helperInfo describes the certificate helper for the Settings page.
func helperInfo(pk *pki.PKI) gin.H {
	if pk.HelperSocket == "" {
		return gin.H{"configured": false}
	}
	info := gin.H{"configured": true, "active": pk.External() != nil}
	checks, err := easyrsa.NewClient(pk.HelperSocket).StatusChecks()
	if err != nil {
		info["error"] = err.Error()
	} else {
		info["checks"] = checks
	}
	return info
}
