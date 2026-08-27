package api

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/cptn73m0/openvpn-panel/internal/db"
)

func SetupCertRoutes(r *gin.RouterGroup, store *db.Store) {

	r.GET("/", func(c *gin.Context) {
		certs, err := store.CertList()
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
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

	r.POST("/:id/revoke", func(c *gin.Context) {
		id := parseInt(c.Param("id"))
		if err := store.CertRevoke(id); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"status": "revoked"})
	})
}