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
		if ext := pk.External(); ext != nil {
			cert, err := store.CertGet(id)
			if err != nil {
				c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
				return
			}
			if cert.Type == "server" || cert.UserID == 0 {
				c.JSON(http.StatusConflict, gin.H{"error": "server certificates cannot be revoked from the panel"})
				return
			}
			u, err := store.VpnUserGet(cert.UserID)
			if err != nil {
				c.JSON(http.StatusNotFound, gin.H{"error": "certificate owner not found"})
				return
			}
			res, err := ext.Revoke(u.CommonName)
			syncFromHelper(store, ext)
			if err != nil {
				audit(c, store, "cert_revoke", strconv.Itoa(id), "failed")
				helperError(c, err)
				return
			}
			audit(c, store, "cert_revoke", strconv.Itoa(id), "ok")
			c.JSON(http.StatusOK, gin.H{"status": "revoked", "notes": res.Notes})
			return
		}
		if err := store.CertRevoke(id); err != nil {
			serverError(c, err)
			return
		}
		audit(c, store, "cert_revoke", strconv.Itoa(id), "ok")
		c.JSON(http.StatusOK, gin.H{"status": "revoked"})
	})
}