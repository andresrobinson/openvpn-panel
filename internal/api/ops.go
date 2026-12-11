package api

import (
	"bufio"
	"encoding/csv"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/cptn73m0/openvpn-panel/internal/db"
	"github.com/cptn73m0/openvpn-panel/internal/easyrsa"
	"github.com/cptn73m0/openvpn-panel/internal/monitor"
	"github.com/cptn73m0/openvpn-panel/internal/pki"
	"github.com/cptn73m0/openvpn-panel/internal/security"
	"github.com/cptn73m0/openvpn-panel/internal/update"
	"github.com/gin-gonic/gin"
	"golang.org/x/crypto/bcrypt"
)

// ---- disconnect a connected client ---------------------------------------------------

// KillClient asks OpenVPN's management interface to drop a connected client. It needs the
// management interface without a password (as on a loopback-only setup) and only sends
// "kill <name>" for a validated common name.
func KillClient(addr, cn string) (string, error) {
	if !security.ValidName(cn) {
		return "", fmt.Errorf("invalid common name")
	}
	conn, err := net.DialTimeout("tcp", addr, 3*time.Second)
	if err != nil {
		return "", fmt.Errorf("the OpenVPN management interface is not reachable at %s (enable it with `management 127.0.0.1 7505` in server.conf)", addr)
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(8 * time.Second))
	r := bufio.NewReader(conn)
	// OpenVPN's password prompt has no trailing newline, so wait only briefly for a line
	// and then look at whatever has arrived.
	conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	greeting, _ := r.ReadString('\n')
	if buffered, _ := r.Peek(r.Buffered()); len(buffered) > 0 {
		greeting += string(buffered)
	}
	conn.SetReadDeadline(time.Now().Add(8 * time.Second))
	if strings.Contains(strings.ToUpper(greeting), "PASSWORD") {
		return "", fmt.Errorf("the management interface asks for a password, which the panel does not support")
	}
	fmt.Fprintf(conn, "kill %s\n", cn)
	for {
		line, err := r.ReadString('\n')
		line = strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(line, "SUCCESS:"):
			fmt.Fprint(conn, "quit\n")
			return line, nil
		case strings.HasPrefix(line, "ERROR:"):
			fmt.Fprint(conn, "quit\n")
			return "", fmt.Errorf("%s", line)
		}
		if err != nil {
			return "", fmt.Errorf("no answer from the management interface")
		}
	}
}

// kickAfterRevoke drops a revoked client's live session (OpenVPN only checks the revocation
// list when a client connects). Best effort: it returns a note for the UI, or "" if the
// client was not connected.
func (d OpsDeps) kickAfterRevoke(cn string) string {
	connected := false
	for _, cl := range d.Watcher.GetClients() {
		if cl.CommonName == cn {
			connected = true
		}
	}
	if !connected {
		return ""
	}
	if _, err := KillClient(d.mgmtAddr(), cn); err != nil {
		return "The client is still connected and could not be disconnected automatically: " + err.Error()
	}
	return "The client's active session was disconnected."
}

// ---- health summary ------------------------------------------------------------------

type OpsDeps struct {
	Store   *db.Store
	PKI     *pki.PKI
	Watcher *monitor.StatusFileWatcher
	Updates *update.Checker
	Mgmt    string
}

func (d OpsDeps) mgmtAddr() string {
	if v, _ := d.Store.SettingsGet("mgmt_addr"); v != "" {
		return v
	}
	return d.Mgmt
}

func SetupOpsRoutes(r *gin.RouterGroup, d OpsDeps) {
	store := d.Store
	kick = d.kickAfterRevoke

	r.GET("/health/summary", func(c *gin.Context) {
		rep := cachedReport()
		out := gin.H{
			"openvpn": gin.H{"service": rep.Service.Name, "state": rep.Service.Active.Value, "version": rep.Version.Value},
		}
		out["status_file"] = d.Watcher.Health()

		helper := gin.H{"configured": d.PKI.HelperSocket != "", "active": d.PKI.External() != nil}
		if d.PKI.External() != nil {
			checks, next, err := easyrsa.NewClient(d.PKI.HelperSocket).StatusInfo()
			ok := err == nil
			for _, ch := range checks {
				if !ch.OK {
					ok = false
				}
			}
			helper["ok"] = ok
			if err != nil {
				helper["error"] = err.Error()
			}
			if next != nil {
				helper["crl_days_left"] = int(time.Until(*next).Hours() / 24)
			}
		}
		out["helper"] = helper

		// certificate expiry (from the panel's inventory)
		soon, expired := 0, 0
		var serverDays any
		if certs, err := store.CertList(); err == nil {
			now := time.Now().UTC()
			for _, ct := range certs {
				exp, err := time.ParseInLocation("2006-01-02 15:04:05", ct.ExpiresAt, time.UTC)
				if err != nil || ct.Status == "revoked" {
					continue
				}
				days := int(exp.Sub(now).Hours() / 24)
				if ct.Type == "server" {
					if serverDays == nil || days < serverDays.(int) {
						serverDays = days
					}
					continue
				}
				if days < 0 {
					expired++
				} else if days <= 30 {
					soon++
				}
			}
		}
		out["certs"] = gin.H{"expiring_30_days": soon, "expired": expired, "server_days_left": serverDays}

		if d.Updates != nil {
			out["update"] = d.Updates.Last()
		}

		// first-run checklist
		id := c.GetInt("user_id")
		admin, _ := store.AdminGet(id)
		host, _ := store.SettingsGet("server_host")
		users, _ := store.VpnUserList()
		backup, _ := store.SettingsGet("last_backup")
		out["checklist"] = []gin.H{
			{"key": "host", "done": host != ""},
			{"key": "totp", "done": admin.TotpSecret != ""},
			{"key": "certs", "done": d.PKI.CanSign()},
			{"key": "users", "done": len(users) > 0},
			{"key": "backup", "done": backup != ""},
		}
		c.JSON(http.StatusOK, out)
	})

	r.POST("/connections/disconnect", func(c *gin.Context) {
		var req struct {
			CommonName string `json:"common_name"`
		}
		if err := c.ShouldBindJSON(&req); err != nil || !security.ValidName(req.CommonName) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "bad request"})
			return
		}
		connected := false
		for _, cl := range d.Watcher.GetClients() {
			if cl.CommonName == req.CommonName {
				connected = true
			}
		}
		if !connected {
			c.JSON(http.StatusConflict, gin.H{"error": "that client is not connected right now"})
			return
		}
		msg, err := KillClient(d.mgmtAddr(), req.CommonName)
		if err != nil {
			audit(c, store, "client_disconnect", req.CommonName, "failed")
			c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
			return
		}
		audit(c, store, "client_disconnect", req.CommonName, "ok")
		c.JSON(http.StatusOK, gin.H{"status": "disconnected", "detail": msg})
	})

	r.GET("/usage/last-seen", func(c *gin.Context) {
		m, err := store.LastSeen()
		if err != nil {
			serverError(c, err)
			return
		}
		c.JSON(http.StatusOK, m)
	})

	// A copy of the panel's database. It contains password hashes and two-factor secrets, so
	// it needs the admin's password again and is recorded in the audit log.
	r.POST("/backup", func(c *gin.Context) {
		var req struct {
			Password string `json:"password"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "bad request"})
			return
		}
		admin, err := store.AdminGet(c.GetInt("user_id"))
		if err != nil || bcrypt.CompareHashAndPassword([]byte(admin.PasswordHash), []byte(req.Password)) != nil {
			audit(c, store, "backup", "", "denied")
			c.JSON(http.StatusForbidden, gin.H{"error": "wrong password"})
			return
		}
		dir, err := os.MkdirTemp("", "ovpn-panel-backup-")
		if err != nil {
			serverError(c, err)
			return
		}
		defer os.RemoveAll(dir)
		file := filepath.Join(dir, "panel-backup.db")
		if _, err := store.DB.Exec(`VACUUM INTO ?`, file); err != nil {
			serverError(c, err)
			return
		}
		store.SettingsSet("last_backup", time.Now().UTC().Format(time.RFC3339))
		audit(c, store, "backup", "", "ok")
		c.Header("Content-Disposition", `attachment; filename="ovpn-panel-`+time.Now().Format("20060102-150405")+`.db"`)
		c.Header("Cache-Control", "no-store")
		c.File(file)
	})
}

// ---- audit log: filters and CSV export -------------------------------------------------

func SetupAuditRoutes(r *gin.RouterGroup, store *db.Store) {
	filter := func(c *gin.Context) db.AuditFilter {
		limit, _ := strconv.Atoi(c.DefaultQuery("limit", "500"))
		clip := func(s string) string {
			if len(s) > 100 {
				return s[:100]
			}
			return s
		}
		return db.AuditFilter{Actor: clip(c.Query("actor")), Action: clip(c.Query("action")), Result: clip(c.Query("result")),
			Text: clip(c.Query("q")), From: dateOnly(c.Query("from")), To: dateOnly(c.Query("to")), Limit: limit}
	}
	r.GET("/", func(c *gin.Context) {
		entries, err := store.AuditQuery(filter(c))
		if err != nil {
			serverError(c, err)
			return
		}
		if entries == nil {
			entries = []db.AuditEntry{}
		}
		c.JSON(http.StatusOK, entries)
	})
	r.GET("/actions", func(c *gin.Context) {
		a, err := store.AuditActions()
		if err != nil {
			serverError(c, err)
			return
		}
		if a == nil {
			a = []string{}
		}
		c.JSON(http.StatusOK, a)
	})
	r.GET("/export", func(c *gin.Context) {
		f := filter(c)
		f.Limit = 10000
		entries, err := store.AuditQuery(f)
		if err != nil {
			serverError(c, err)
			return
		}
		audit(c, store, "audit_export", strconv.Itoa(len(entries)), "ok")
		c.Header("Content-Type", "text/csv; charset=utf-8")
		c.Header("Content-Disposition", `attachment; filename="ovpn-panel-audit.csv"`)
		w := csv.NewWriter(c.Writer)
		w.Write([]string{"time_utc", "actor", "action", "target", "ip", "result"})
		for _, e := range entries {
			w.Write([]string{csvSafe(e.TS), csvSafe(e.Actor), csvSafe(e.Action), csvSafe(e.Target), csvSafe(e.IP), csvSafe(e.Result)})
		}
		w.Flush()
	})
}

// csvSafe stops spreadsheet programs treating a cell as a formula.
func csvSafe(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		return "'" + s
	}
	return s
}

func dateOnly(s string) string {
	if _, err := time.Parse("2006-01-02", s); err != nil {
		return ""
	}
	return s
}
