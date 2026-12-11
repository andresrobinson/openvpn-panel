package monitor

import (
	"context"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/cptn73m0/openvpn-panel/internal/db"
	"github.com/cptn73m0/openvpn-panel/internal/model"
)

// ClientSource is what the recorder watches (the status-file watcher).
type ClientSource interface {
	GetClients() []model.ActiveConnection
	Health() Health
}

// Recorder turns the live client list into history: one row per session and, every few
// minutes, one traffic sample per session (the bytes moved since the previous sample).
// It only reads the status information and writes to the panel's own database.
type Recorder struct {
	Store *db.Store
	Src   ClientSource

	PollEvery  time.Duration
	FlushEvery time.Duration
	Keep       int // days of history to keep

	mu        sync.Mutex
	sessions  map[string]*session
	adopt     map[string]int // open rows left from a previous run, by name|address
	started   bool
	lastFlush time.Time
}

type session struct {
	connID, userID  int
	lastIn, lastOut int64 // counters as last seen
	pendIn, pendOut int64 // not yet written as a sample
}

func NewRecorder(store *db.Store, src ClientSource) *Recorder {
	return &Recorder{Store: store, Src: src, PollEvery: 30 * time.Second, FlushEvery: 5 * time.Minute, Keep: 90,
		sessions: map[string]*session{}, adopt: map[string]int{}}
}

func (r *Recorder) Run(ctx context.Context) {
	t := time.NewTicker(r.PollEvery)
	defer t.Stop()
	purge := time.NewTicker(24 * time.Hour)
	defer purge.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-t.C:
			r.Tick(now)
		case <-purge.C:
			if err := r.Store.UsagePurge(r.Keep); err != nil {
				log.Printf("usage purge: %v", err)
			}
		}
	}
}

func key(c model.ActiveConnection) string {
	return c.CommonName + "|" + c.RealAddr + "|" + c.ConnectedSince
}

func parseSince(s string, fallback time.Time) time.Time {
	if t, err := time.ParseInLocation("2006-01-02 15:04:05", strings.TrimSpace(s), time.Local); err == nil {
		return t
	}
	return fallback
}

// Tick takes one snapshot. If the status file could not be read it does nothing, so a
// temporary read error never closes sessions that are in fact still connected.
func (r *Recorder) Tick(now time.Time) {
	if h := r.Src.Health(); !h.OK {
		return
	}
	clients := r.Src.GetClients()

	r.mu.Lock()
	defer r.mu.Unlock()

	if !r.started {
		r.started = true
		r.lastFlush = now
		if open, err := r.Store.ConnectionsOpen(); err == nil {
			for _, o := range open {
				r.adopt[o.CommonName+"|"+o.RealAddr] = o.ID
			}
		}
	}

	seen := map[string]bool{}
	for _, c := range clients {
		k := key(c)
		seen[k] = true
		s := r.sessions[k]
		if s == nil {
			s = &session{lastIn: c.BytesIn, lastOut: c.BytesOut}
			if u, err := r.Store.VpnUserGetByCommonName(c.CommonName); err == nil {
				s.userID = u.ID
			}
			if id, ok := r.adopt[c.CommonName+"|"+c.RealAddr]; ok {
				s.connID = id // the panel restarted while this client stayed connected
				delete(r.adopt, c.CommonName+"|"+c.RealAddr)
			} else if id, err := r.Store.ConnectionStart(c.CommonName, s.userID, c.VirtualAddr, c.RealAddr, parseSince(c.ConnectedSince, now)); err == nil {
				s.connID = id
				s.pendIn, s.pendOut = c.BytesIn, c.BytesOut // everything so far belongs to this new session
			} else {
				log.Printf("usage: start session: %v", err)
				continue
			}
			r.sessions[k] = s
			continue
		}
		s.pendIn += delta(c.BytesIn, s.lastIn)
		s.pendOut += delta(c.BytesOut, s.lastOut)
		s.lastIn, s.lastOut = c.BytesIn, c.BytesOut
	}

	// Sessions that are gone: write what is left and close them.
	for k, s := range r.sessions {
		if seen[k] {
			continue
		}
		r.flushOne(s, now)
		if err := r.Store.ConnectionFinish(s.connID, s.lastIn, s.lastOut, now); err != nil {
			log.Printf("usage: end session: %v", err)
		}
		delete(r.sessions, k)
	}
	// Rows from before a restart that did not come back are closed without counters.
	if len(r.adopt) > 0 && now.Sub(r.lastFlush) >= 0 && len(clients) >= 0 {
		for k, id := range r.adopt {
			r.Store.ConnectionAbandon(id, now)
			delete(r.adopt, k)
		}
	}

	if now.Sub(r.lastFlush) >= r.FlushEvery {
		for _, s := range r.sessions {
			r.flushOne(s, now)
		}
		r.lastFlush = now
	}
}

// delta is the bytes added since the last reading; a counter that went down means the
// session restarted its counters, so the new value is all new traffic.
func delta(cur, last int64) int64 {
	if cur >= last {
		return cur - last
	}
	return cur
}

func (r *Recorder) flushOne(s *session, now time.Time) {
	if s.pendIn == 0 && s.pendOut == 0 {
		return
	}
	if err := r.Store.TrafficSampleAdd(s.connID, s.userID, s.pendIn, s.pendOut, now); err != nil {
		log.Printf("usage: write sample: %v", err)
		return
	}
	r.Store.ConnectionTouch(s.connID, s.lastIn, s.lastOut)
	s.pendIn, s.pendOut = 0, 0
}
