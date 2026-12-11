package api

import (
	"strconv"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/cptn73m0/openvpn-panel/internal/db"
	"github.com/cptn73m0/openvpn-panel/internal/pki"
)

func SetupCertRoutes(r *gin.RouterGroup, store *db.Store, pk *pki.PKI) {

	r.GET("/", func(c *gin.Context) {
		certs, err := store.CertList()
		if err != nil {
			serverError(c, err)
			return
		}
		c.JSON(http.StatusOK, certs)
	})

	r.GET("/:id", func(c *gin.Context) {
		cert, err := store.CertGet(parseInt(c.Param("id")))
		if err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
			return
		}
		c.JSON(http.StatusOK, cert)
	})

	r.POST("/:id/revoke", requireCA(pk), func(c *gin.Context) {
		id := parseInt(c.Param("id"))
		if err := store.CertRevoke(id); err != nil {
			serverError(c, err)
			return
		}
		audit(c, store, "cert_revoke", strconv.Itoa(id), "ok")
		c.JSON(http.StatusOK, gin.H{"status": "revoked"})
	})
}