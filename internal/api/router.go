package api

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/cptn73m0/openvpn-panel/internal/db"
	"github.com/cptn73m0/openvpn-panel/internal/middleware"
	"github.com/cptn73m0/openvpn-panel/internal/monitor"
	"github.com/cptn73m0/openvpn-panel/internal/pki"
	"github.com/cptn73m0/openvpn-panel/internal/update"
	"github.com/cptn73m0/openvpn-panel/internal/ws"
)

// RouterOptions carries deployment facts the router needs.
type RouterOptions struct {
	TLS     bool            // the panel itself terminates TLS (enables HSTS)
	Updates *update.Checker // optional: release checker (nil disables the endpoints' network use)
}

func SetupRouter(store *db.Store, pk *pki.PKI, watcher *monitor.StatusFileWatcher, hub *ws.Hub, mgmtAddr, version string, opts RouterOptions) *gin.Engine {
	gin.SetMode(gin.ReleaseMode)
	r := gin.New()
	// Only a local reverse proxy may supply X-Forwarded-For; direct clients cannot spoof their address.
	r.SetTrustedProxies([]string{"127.0.0.1", "::1"})
	r.Use(gin.Recovery())
	r.Use(middleware.SecurityHeaders(opts.TLS))
	r.Use(middleware.BodyLimit(1 << 20))
	r.Use(middleware.CORSMiddleware())
	r.Use(middleware.SessionMiddleware(func(c middleware.Claims) bool {
		return store.AdminExists(c.UserID) && !store.TokenIsRevoked(c.ID)
	}))

	r.GET("/healthz", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})

	api := r.Group("/api")
	{
		auth := api.Group("/auth")
		SetupAuthRoutes(auth, store)
		SetupSessionRoutes(auth, store)

		auditG := api.Group("/audit")
		auditG.Use(middleware.AuthRequired())
		SetupAuditRoutes(auditG, store)

		usage := api.Group("/usage")
		usage.Use(middleware.AuthRequired())
		SetupUsageRoutes(usage, store, watcher)

		upd := api.Group("/update")
		upd.Use(middleware.AuthRequired())
		SetupUpdateRoutes(upd, store, opts.Updates)

		ops := api.Group("")
		ops.Use(middleware.AuthRequired())
		SetupOpsRoutes(ops, OpsDeps{Store: store, PKI: pk, Watcher: watcher, Updates: opts.Updates, Mgmt: mgmtAddr})

		inv := api.Group("/inventory")
		inv.Use(middleware.AuthRequired())
		SetupInventoryRoutes(inv, store)

		setup := api.Group("/setup")
		SetupSetupRoutes(setup, store, pk, watcher, mgmtAddr)

		admin := api.Group("/admin/users")
		admin.Use(middleware.AuthRequired())
		SetupAdminUserRoutes(admin, store)

		vpn := api.Group("/vpn/users")
		vpn.Use(middleware.AuthRequired())
		SetupVpnUserRoutes(vpn, store, pk)
		SetupShareRoutes(vpn, api.Group("/share"), store, pk)
		SetupRenewRoute(vpn, store, pk)

		certs := api.Group("/certificates")
		certs.Use(middleware.AuthRequired())
		SetupCertRoutes(certs, store, pk)

		conns := api.Group("/connections")
		conns.Use(middleware.AuthRequired())
		SetupConnectionRoutes(conns, store, watcher)

		traffic := api.Group("/traffic")
		traffic.Use(middleware.AuthRequired())
		SetupTrafficRoutes(traffic, store)

		server := api.Group("/server")
		server.Use(middleware.AuthRequired())
		SetupServerRoutes(server, store, mgmtAddr, version)

		logs := api.Group("/logs")
		logs.Use(middleware.AuthRequired())
		SetupLogRoutes(logs, store)

		settings := api.Group("/settings")
		settings.Use(middleware.AuthRequired())
		SetupSettingsRoutes(settings, store)
	}

	return r
}