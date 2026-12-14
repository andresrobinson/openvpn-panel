package api

import (
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/cptn73m0/openvpn-panel/internal/db"
	"github.com/cptn73m0/openvpn-panel/internal/detect"
	"github.com/gin-gonic/gin"
)

type ServerAPI struct {
	Store    *db.Store
	MgmtAddr string
	Version  string

	mu    sync.Mutex
	rep   *detect.Report
	repAt time.Time
}

func SetupServerRoutes(r *gin.RouterGroup, store *db.Store, mgmtAddr, version string) {
	a := &ServerAPI{Store: store, MgmtAddr: mgmtAddr, Version: version}

	r.GET("/info", func(c *gin.Context) {
		hostname, _ := os.Hostname()
		d := a.detected()

		info := gin.H{
			"version":     version,
			"hostname":    hostname,
			"openvpn":     orDash(d.Version.Value),
			"status":      orDash(d.Service.Active.Value),
			"service":     d.Service.Name,
			"port":        d.Config.Port.Value,
			"proto":       d.Config.Proto.Value,
			"status_file": d.Config.StatusFile.Value,
			"crl":         d.PKI.EffectCRL.Value,
			"pki_dir":     d.PKI.Dir.Value,
			"os":          d.OS.Value,
			"managed":     false, // this panel never reloads or restarts OpenVPN
		}
		// A fully qualified hostname is a reasonable guess for the address clients use.
		if strings.Contains(hostname, ".") {
			info["suggested_host"] = hostname
		}
		if a.MgmtAddr != "" {
			info["management"] = a.MgmtAddr
		}
		info["ipv6"] = a.ipv6Info(d)
		c.JSON(http.StatusOK, info)
	})

	// The panel never reloads or restarts OpenVPN. Doing so needs a maintenance window and a
	// rollback plan, so these stay disabled instead of pretending to work.
	notSupported := func(c *gin.Context) {
		c.JSON(http.StatusNotImplemented, gin.H{"error": "the panel does not control the OpenVPN service"})
	}
	r.POST("/reload", notSupported)
	r.POST("/restart", notSupported)
}

// ipv6Info is the IPv6 detection result plus ready-to-paste fixes for the chosen policy. The
// panel never applies them: it does not edit OpenVPN's config or restart the service.
func (a *ServerAPI) ipv6Info(d detect.Report) gin.H {
	policy, _ := a.Store.SettingsGet("ipv6_policy")
	if policy == "" {
		policy = detect.IPv6PolicyAuto
	}
	advice := detect.IPv6Advice(d.IPv6, d.Config.Path, policy)
	if advice == nil {
		advice = []detect.Advice{}
	}
	problems := d.IPv6.Problems
	if problems == nil {
		problems = []string{}
	}
	return gin.H{
		"state":    d.IPv6.State,
		"problems": problems,
		"details":  d.IPv6,
		"policy":   policy,
		"resolved": detect.ResolvePolicy(policy, d.IPv6),
		"advice":   advice,
	}
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

// detected returns the read-only detection report, refreshed at most every 30 seconds.
func (a *ServerAPI) detected() detect.Report {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.rep == nil || time.Since(a.repAt) > 30*time.Second {
		r := detect.Run(detect.Options{})
		a.rep, a.repAt = &r, time.Now()
	}
	return *a.rep
}

func SetupLogRoutes(r *gin.RouterGroup, store *db.Store) {
	r.GET("/", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"logs": []string{}})
	})
}

func SetupSettingsRoutes(r *gin.RouterGroup, store *db.Store) {
	r.GET("/", func(c *gin.Context) {
		all, _ := store.SettingsAll()
		vals := map[string]string{}
		for k, v := range all {
			if _, ok := settingsAllowed[k]; ok {
				vals[k] = v
			}
		}
		c.JSON(http.StatusOK, vals)
	})

	r.PUT("/", func(c *gin.Context) {
		var s map[string]string
		if err := c.ShouldBindJSON(&s); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "bad request"})
			return
		}
		for k, v := range s {
			re, ok := settingsAllowed[k]
			if !ok {
				c.JSON(http.StatusBadRequest, gin.H{"error": "unknown or read-only setting: " + k})
				return
			}
			if !re.MatchString(v) {
				c.JSON(http.StatusBadRequest, gin.H{"error": "invalid value for " + k})
				return
			}
			if k == "server_port" {
				if p, err := strconv.Atoi(v); err != nil || p < 1 || p > 65535 {
					c.JSON(http.StatusBadRequest, gin.H{"error": "invalid value for server_port"})
					return
				}
			}
		}
		for k, v := range s {
			if err := store.SettingsSet(k, v); err != nil {
				serverError(c, err)
				return
			}
		}
		audit(c, store, "settings_update", "", "ok")
		c.JSON(http.StatusOK, gin.H{"status": "saved"})
	})
}
