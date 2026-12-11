package api

import (
	"fmt"
	"net/http"

	"github.com/cptn73m0/openvpn-panel/internal/db"
	"github.com/cptn73m0/openvpn-panel/internal/pki"
	"github.com/gin-gonic/gin"
)

// SyncInventory mirrors an Easy-RSA PKI (index.txt and issued/) into the panel database.
// It only reads the PKI; the CA key is never opened.
func SyncInventory(store *db.Store, pkiDir string) (added, updated int, err error) {
	entries, err := pki.ReadIndex(pkiDir)
	if err != nil {
		return 0, 0, err
	}
	return SyncEntries(store, entries)
}

// SyncEntries mirrors already-read PKI entries (from the files, or from the certificate
// helper) into the panel database.
func SyncEntries(store *db.Store, entries []pki.IndexEntry) (added, updated int, err error) {
	serverCN, _ := store.SettingsGet("server_cert_name")

	inv := make([]db.InventoryEntry, 0, len(entries))
	for _, e := range entries {
		typ := "client"
		if e.IsServer || (serverCN != "" && e.CommonName == serverCN) {
			typ = "server"
		}
		inv = append(inv, db.InventoryEntry{
			SerialHex: e.SerialHex, CommonName: e.CommonName, Status: e.Status, Type: typ,
			IssuedAt: e.IssuedAt, ExpiresAt: e.Expires, Fingerprint: e.Fingerprint,
		})
	}
	return store.InventorySync(inv)
}

func SetupInventoryRoutes(r *gin.RouterGroup, store *db.Store) {
	r.POST("/sync", func(c *gin.Context) {
		dir, _ := store.SettingsGet("easyrsa_pki_dir")
		if dir == "" {
			c.JSON(http.StatusConflict, gin.H{"error": "no PKI directory configured; run detection and confirm it in setup first"})
			return
		}
		added, updated, err := SyncInventory(store, dir)
		if err != nil {
			audit(c, store, "inventory_sync", "", "failed")
			c.JSON(http.StatusBadGateway, gin.H{"error": fmt.Sprintf("cannot read the PKI inventory: %v", err)})
			return
		}
		audit(c, store, "inventory_sync", "", "ok")
		c.JSON(http.StatusOK, gin.H{"added": added, "updated": updated})
	})
}
