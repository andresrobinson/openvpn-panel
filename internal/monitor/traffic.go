package monitor

import (
	"github.com/cptn73m0/openvpn-panel/internal/db"
	"github.com/cptn73m0/openvpn-panel/internal/model"
)

type TrafficCollector struct {
	store *db.Store
	buf   []model.TrafficSample
}

func NewTrafficCollector(store *db.Store) *TrafficCollector {
	return &TrafficCollector{store: store}
}

func (t *TrafficCollector) Record(connectionID, userID int, bytesIn, bytesOut int64) {
	sample := model.TrafficSample{
		ConnectionID: connectionID,
		UserID:       userID,
		BytesIn:      bytesIn,
		BytesOut:     bytesOut,
	}
	t.store.TrafficAdd(sample)
}

func (t *TrafficCollector) GetTraffic(period string) ([]model.TrafficSample, error) {
	return t.store.TrafficGet(period)
}

func (t *TrafficCollector) Flush() {}

func AggregateTraffic(samples []model.TrafficSample) (totalIn, totalOut int64) {
	for _, s := range samples {
		totalIn += s.BytesIn
		totalOut += s.BytesOut
	}
	return
}

func FormatBytes(b int64) string {
	if b < 1024 {
		return itoa64(b) + " B"
	} else if b < 1024*1024 {
		return itoa64(b/1024) + " KB"
	} else if b < 1024*1024*1024 {
		return itoa64(b/(1024*1024)) + " MB"
	}
	return itoa64(b/(1024*1024*1024)) + " GB"
}

func itoa64(n int64) string {
	if n == 0 {
		return "0"
	}
	r := ""
	for n > 0 {
		r = string(rune('0'+n%10)) + r
		n /= 10
	}
	return r
}