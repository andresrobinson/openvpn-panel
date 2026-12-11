package api

import (
	"net/http"
	"time"

	"github.com/cptn73m0/openvpn-panel/internal/db"
	"github.com/cptn73m0/openvpn-panel/internal/monitor"
	"github.com/gin-gonic/gin"
)

type usagePoint struct {
	T        time.Time `json:"t"`
	In       int64     `json:"in"`
	Out      int64     `json:"out"`
	Users    int       `json:"users"`
	Sessions int       `json:"sessions"`
}

// SetupUsageRoutes serves the data behind the usage graphs.
func SetupUsageRoutes(r *gin.RouterGroup, store *db.Store, watcher *monitor.StatusFileWatcher) {
	r.GET("/", func(c *gin.Context) {
		var span, step time.Duration
		var format, bucket string
		switch c.DefaultQuery("range", "24h") {
		case "24h":
			span, step, format, bucket = 24*time.Hour, time.Hour, "%Y-%m-%dT%H:00:00Z", "hour"
		case "7d":
			span, step, format, bucket = 7*24*time.Hour, 24*time.Hour, "%Y-%m-%dT00:00:00Z", "day"
		case "30d":
			span, step, format, bucket = 30*24*time.Hour, 24*time.Hour, "%Y-%m-%dT00:00:00Z", "day"
		default:
			c.JSON(http.StatusBadRequest, gin.H{"error": "range must be 24h, 7d or 30d"})
			return
		}
		now := time.Now().UTC()
		end := now.Truncate(step).Add(step)
		start := end.Add(-span)

		points := make([]usagePoint, 0, int(span/step))
		index := map[string]int{}
		for t := start; t.Before(end); t = t.Add(step) {
			index[t.Format("2006-01-02T15:04:05Z")] = len(points)
			points = append(points, usagePoint{T: t})
		}

		var totalIn, totalOut int64
		buckets, err := store.TrafficBuckets(start, format)
		if err != nil {
			serverError(c, err)
			return
		}
		for _, b := range buckets {
			if i, ok := index[b.Bucket]; ok {
				points[i].In, points[i].Out = b.In, b.Out
				totalIn += b.In
				totalOut += b.Out
			}
		}

		sessions, err := store.SessionsSince(start)
		if err != nil {
			serverError(c, err)
			return
		}
		users := make([]map[string]bool, len(points))
		unique := map[string]bool{}
		for _, s := range sessions {
			unique[s.CommonName] = true
			for i := range points {
				bs, be := points[i].T, points[i].T.Add(step)
				if s.Start.Before(be) && !s.End.Before(bs) {
					points[i].Sessions++
					if users[i] == nil {
						users[i] = map[string]bool{}
					}
					users[i][s.CommonName] = true
				}
			}
		}
		peak := 0
		for i := range points {
			points[i].Users = len(users[i])
			if points[i].Users > peak {
				peak = points[i].Users
			}
		}

		top, err := store.TopUsers(start, 10)
		if err != nil {
			serverError(c, err)
			return
		}
		topOut := make([]gin.H, 0, len(top))
		for _, u := range top {
			topOut = append(topOut, gin.H{"name": u.Name, "in": u.In, "out": u.Out, "sessions": u.Sessions})
		}

		active := 0
		if watcher != nil {
			active = len(watcher.GetClients())
		}
		c.JSON(http.StatusOK, gin.H{
			"range":  c.DefaultQuery("range", "24h"),
			"bucket": bucket,
			"points": points,
			"top":    topOut,
			"totals": gin.H{"in": totalIn, "out": totalOut, "sessions": len(sessions),
				"unique_users": len(unique), "peak_users": peak, "active_now": active},
		})
	})
}
