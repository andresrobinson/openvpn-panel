package api

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/cptn73m0/openvpn-panel/internal/db"
	"github.com/cptn73m0/openvpn-panel/internal/model"
	"github.com/cptn73m0/openvpn-panel/internal/monitor"
)

type ConnectionsAPI struct {
	Store     *db.Store
	Watcher   *monitor.StatusFileWatcher
}

func SetupConnectionRoutes(r *gin.RouterGroup, store *db.Store, watcher *monitor.StatusFileWatcher) {

	r.GET("/active", func(c *gin.Context) {
		if watcher == nil {
			c.JSON(http.StatusOK, []model.ActiveConnection{})
			return
		}
		clients := watcher.GetClients()
		c.JSON(http.StatusOK, clients)
	})

	r.GET("/history", func(c *gin.Context) {
		conns, err := store.ConnectionList(100)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, conns)
	})

	r.GET("/stats", func(c *gin.Context) {
		totalConns, err := store.ConnectionCount()
		if err != nil {
			totalConns = 0
		}

		traffic, err := store.TrafficGet("1 day")
		totalIn, totalOut := int64(0), int64(0)
		if err == nil {
			for _, t := range traffic {
				totalIn += t.BytesIn
				totalOut += t.BytesOut
			}
		}

		active := 0
		if watcher != nil {
			active = len(watcher.GetClients())
		}

		c.JSON(http.StatusOK, gin.H{
			"active_connections": active,
			"total_connections":  totalConns,
			"traffic_in":         totalIn,
			"traffic_out":        totalOut,
			"traffic_in_human":   monitor.FormatBytes(totalIn),
			"traffic_out_human":  monitor.FormatBytes(totalOut),
		})
	})
}

func SetupTrafficRoutes(r *gin.RouterGroup, store *db.Store) {
	r.GET("/", func(c *gin.Context) {
		period := c.DefaultQuery("period", "24 hours")

		samples, err := store.TrafficGet(period)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}

		type point struct {
			Ts       string `json:"ts"`
			BytesIn  int64  `json:"bytes_in"`
			BytesOut int64  `json:"bytes_out"`
		}

		points := make([]model.TrafficSample, len(samples))
		copy(points, samples)

		c.JSON(http.StatusOK, points)
	})
}