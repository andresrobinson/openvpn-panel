package api

import (
	"fmt"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/cptn73m0/openvpn-panel/internal/db"
	"github.com/cptn73m0/openvpn-panel/internal/monitor"
	"github.com/cptn73m0/openvpn-panel/internal/pki"
)

type SetupAPI struct {
	Store    *db.Store
	PKI      *pki.PKI
	Watcher  *monitor.StatusFileWatcher
	MgmtAddr string
}

func SetupSetupRoutes(r *gin.RouterGroup, store *db.Store, pk *pki.PKI, watcher *monitor.StatusFileWatcher, mgmtAddr string) {
	a := &SetupAPI{Store: store, PKI: pk, Watcher: watcher, MgmtAddr: mgmtAddr}

	r.GET("/status", func(c *gin.Context) {
		st, err := store.SetupGet()
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, st)
	})

	r.POST("/connect", func(c *gin.Context) {
		var req struct {
			MgmtAddr      string `json:"mgmt_addr" binding:"required"`
			StatusFile    string `json:"status_file"`
			ServerHost    string `json:"server_host"`
			ServerPort    int    `json:"server_port"`
			Protocol      string `json:"protocol"`
			CaCertPEM     string `json:"ca_cert_pem"`
			CaKeyPEM      string `json:"ca_key_pem"`
			CaPassphrase  string `json:"ca_passphrase"`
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

	r.POST("/deploy", func(c *gin.Context) {
		var req struct {
			ServerHost   string `json:"server_host" binding:"required"`
			ServerPort   int    `json:"server_port"`
			Protocol     string `json:"protocol"`
			DnsServers   string `json:"dns_servers"`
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

		serverCN := req.ServerHost
		certPEM, keyPEM, serialHex, expiresAt, err := a.PKI.GenerateServerCert(serverCN)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("generate server cert: %v", err)})
			return
		}

		caPEM := a.PKI.CACertPEM()

		config := fmt.Sprintf(`port %d
proto %s
dev tun
ca ca.crt
cert server.crt
key server.key
dh none
server 10.8.0.0 255.255.255.0
ifconfig-pool-persist ipp.txt
push "route 0.0.0.0 0.0.0.0"
push "redirect-gateway def1"
`, req.ServerPort, req.Protocol)

		if req.DnsServers != "" {
			for _, dns := range splitComma(req.DnsServers) {
				config += fmt.Sprintf(`push "dhcp-option DNS %s"`+"\n", dns)
			}
		}

		config += `keepalive 10 120
cipher AES-256-GCM
data-ciphers AES-256-GCM:AES-128-GCM
user nobody
group nogroup
persist-key
persist-tun
status openvpn-status.log
status-version 3
verb 3
explicit-exit-notify 1
management 127.0.0.1 7505
`

		store.SettingsSet("server_host", req.ServerHost)
		store.SettingsSet("server_port", fmt.Sprintf("%d", req.ServerPort))
		store.SettingsSet("protocol", req.Protocol)
		store.SettingsSet("mgmt_addr", "127.0.0.1:7505")
		if req.DnsServers != "" {
			store.SettingsSet("dns_servers", req.DnsServers)
		}

		if err := store.SetupSetFinished("deploy", map[string]any{
			"server_host": req.ServerHost,
			"server_port": req.ServerPort,
			"protocol":    req.Protocol,
			"dns_servers": req.DnsServers,
		}); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}

		c.JSON(http.StatusOK, gin.H{
			"status":     "ok",
			"message":    "server config generated",
			"config":     config,
			"ca_cert":    string(caPEM),
			"server_cert": string(certPEM),
			"server_key": string(keyPEM),
			"serial_hex": serialHex,
			"expires_at": expiresAt,
		})
	})

	r.POST("/reset", func(c *gin.Context) {
		if err := store.SetupReset(); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"status": "reset"})
	})
}

func splitComma(s string) []string {
	var out []string
	start := 0
	for i := 0; i < len(s); i++ {
		if s[i] == ',' {
			if i > start {
				out = append(out, s[start:i])
			}
			start = i + 1
		}
	}
	if start < len(s) {
		out = append(out, s[start:])
	}
	return out
}