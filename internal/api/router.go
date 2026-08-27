package api

import (
	"github.com/gin-gonic/gin"
	"github.com/cptn73m0/openvpn-panel/internal/db"
	"github.com/cptn73m0/openvpn-panel/internal/middleware"
	"github.com/cptn73m0/openvpn-panel/internal/monitor"
	"github.com/cptn73m0/openvpn-panel/internal/pki"
	"github.com/cptn73m0/openvpn-panel/internal/ws"
)

func SetupRouter(store *db.Store, pk *pki.PKI, watcher *monitor.StatusFileWatcher, hub *ws.Hub, mgmtAddr, version string) *gin.Engine {
	gin.SetMode(gin.ReleaseMode)
	r := gin.New()
	r.Use(gin.Recovery())
	r.Use(middleware.CORSMiddleware())

	api := r.Group("/api")
	{
		auth := api.Group("/auth")
		SetupAuthRoutes(auth, store)

		setup := api.Group("/setup")
		SetupSetupRoutes(setup, store, pk, watcher, mgmtAddr)

		admin := api.Group("/admin/users")
		admin.Use(middleware.AuthRequired())
		SetupAdminUserRoutes(admin, store)

		vpn := api.Group("/vpn/users")
		vpn.Use(middleware.AuthRequired())
		SetupVpnUserRoutes(vpn, store, pk)

		certs := api.Group("/certificates")
		certs.Use(middleware.AuthRequired())
		SetupCertRoutes(certs, store)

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