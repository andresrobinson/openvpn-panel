package api

import (
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/cptn73m0/openvpn-panel/internal/db"
	"github.com/cptn73m0/openvpn-panel/internal/detect"
	"github.com/cptn73m0/openvpn-panel/internal/pki"
	"github.com/gin-gonic/gin"
)

// helperError reports a failure of the certificate helper. The message is meant for the
// signed-in administrator; it never contains the CA key or its passphrase.
func helperError(c *gin.Context, err error) {
	msg := err.Error()
	if len(msg) > 800 {
		msg = msg[:800] + "..."
	}
	c.JSON(http.StatusBadGateway, gin.H{"error": msg, "code": "helper_error"})
}

// syncFromHelper refreshes the panel's copy of the certificate inventory from the helper,
// so the UI reflects what really is in the PKI after every change.
func syncFromHelper(store *db.Store, ext pki.External) {
	entries, err := ext.Inventory()
	if err != nil {
		return
	}
	SyncEntries(store, entries)
}

// revokeUserInPKI revokes every valid certificate of a user in the real PKI (Easy-RSA mode)
// and confirms the CRL in use. It returns false after writing the error response. In the
// built-in or read-only modes it does nothing and returns true.
func revokeUserInPKI(c *gin.Context, store *db.Store, pk *pki.PKI, userID int, auditAction string) (bool, []string) {
	ext := pk.External()
	if ext == nil {
		return true, nil
	}
	u, err := store.VpnUserGet(userID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
		return false, nil
	}
	certs, _ := store.CertListByUser(userID)
	hasValid := false
	for _, ct := range certs {
		if ct.Status == "valid" {
			hasValid = true
		}
	}
	if !hasValid {
		return true, nil // nothing in the PKI to revoke
	}
	res, err := ext.Revoke(u.CommonName)
	if err != nil {
		syncFromHelper(store, ext)
		audit(c, store, auditAction, strconv.Itoa(userID), "failed")
		helperError(c, err)
		return false, nil
	}
	syncFromHelper(store, ext)
	return true, res.Notes
}

// detectedServerPort is the port of the local OpenVPN server, used as the default for
// client profiles when none was configured.
// kick is set by the router; it ends a revoked client's live session and describes the result.
var kick = func(string) string { return "" }

var (
	reportMu   sync.Mutex
	reportAt   time.Time
	reportLast detect.Report
)

// cachedReport avoids re-running detection on every dashboard poll.
func cachedReport() detect.Report {
	reportMu.Lock()
	defer reportMu.Unlock()
	if time.Since(reportAt) > 30*time.Second {
		reportLast, reportAt = detect.Run(detect.Options{}), time.Now()
	}
	return reportLast
}

func detectedServerPort() int {
	r := detect.Run(detect.Options{})
	n, _ := strconv.Atoi(r.Config.Port.Value)
	return n
}

// detectedServerProto is the protocol of the local OpenVPN server ("udp" or "tcp").
func detectedServerProto() string {
	p := detect.Run(detect.Options{}).Config.Proto.Value
	return strings.TrimSuffix(strings.ToLower(p), "6")
}
