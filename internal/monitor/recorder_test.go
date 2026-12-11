package monitor

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/cptn73m0/openvpn-panel/internal/db"
	"github.com/cptn73m0/openvpn-panel/internal/model"
)

type fakeSrc struct {
	ok      bool
	clients []model.ActiveConnection
}

func (f *fakeSrc) GetClients() []model.ActiveConnection { return f.clients }
func (f *fakeSrc) Health() Health                       { return Health{OK: f.ok} }

func newRec(t *testing.T) (*Recorder, *fakeSrc, *db.Store) {
	st, err := db.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	src := &fakeSrc{ok: true}
	r := NewRecorder(st, src)
	r.FlushEvery = time.Minute
	return r, src, st
}

func client(cn string, in, out int64) model.ActiveConnection {
	return model.ActiveConnection{CommonName: cn, RealAddr: "1.2.3.4:5", VirtualAddr: "10.8.0.2", BytesIn: in, BytesOut: out, ConnectedSince: "2026-12-11 10:00:00"}
}

func TestRecorderStoresSessionTrafficAndEnd(t *testing.T) {
	r, src, st := newRec(t)
	t0 := time.Date(2026, 12, 11, 13, 0, 0, 0, time.UTC)

	src.clients = []model.ActiveConnection{client("alice", 100, 1000)}
	r.Tick(t0)
	src.clients = []model.ActiveConnection{client("alice", 400, 5000)}
	r.Tick(t0.Add(2 * time.Minute)) // past the flush interval: sample written
	src.clients = nil
	r.Tick(t0.Add(3 * time.Minute)) // disconnected

	conns, err := st.ConnectionList(10)
	if err != nil || len(conns) != 1 {
		t.Fatalf("history must be readable: %v %d", err, len(conns))
	}
	c := conns[0]
	if c.CommonName != "alice" || c.DisconnectedAt == "" || c.BytesIn != 400 || c.BytesOut != 5000 {
		t.Errorf("%+v", c)
	}
	b, _ := st.TrafficBuckets(t0.Add(-time.Hour), "%Y-%m-%dT%H:00:00Z")
	var in, out int64
	for _, x := range b {
		in += x.In
		out += x.Out
	}
	if in != 400 || out != 5000 {
		t.Errorf("samples must add up to the session total: in=%d out=%d", in, out)
	}
}

func TestRecorderIgnoresUnreadableStatusAndRestartedCounters(t *testing.T) {
	r, src, st := newRec(t)
	t0 := time.Date(2026, 12, 11, 13, 0, 0, 0, time.UTC)
	src.clients = []model.ActiveConnection{client("bob", 10, 10)}
	r.Tick(t0)

	src.ok, src.clients = false, nil // the status file could not be read
	r.Tick(t0.Add(time.Minute))
	if open, _ := st.ConnectionsOpen(); len(open) != 1 {
		t.Fatal("a read error must not end sessions")
	}

	src.ok, src.clients = true, []model.ActiveConnection{client("bob", 5, 5)} // counters went down
	r.Tick(t0.Add(2 * time.Minute))
	if delta(5, 10) != 5 || delta(10, 5) != 5 {
		t.Error("delta")
	}
}

func TestRecorderAdoptsSessionsAfterRestartAndClosesTheRest(t *testing.T) {
	r1, src, st := newRec(t)
	t0 := time.Date(2026, 12, 11, 13, 0, 0, 0, time.UTC)
	src.clients = []model.ActiveConnection{client("alice", 1, 1), client("gone", 1, 1)}
	r1.Tick(t0)

	// the panel restarts: new recorder, same database; only alice is still connected
	r2 := NewRecorder(st, src)
	src.clients = []model.ActiveConnection{client("alice", 50, 50)}
	r2.Tick(t0.Add(time.Hour))

	conns, _ := st.ConnectionList(10)
	if len(conns) != 2 {
		t.Fatalf("a restart must not duplicate the running session: %d rows", len(conns))
	}
	for _, c := range conns {
		if c.CommonName == "gone" && c.DisconnectedAt == "" {
			t.Error("a session that did not come back must be closed")
		}
		if c.CommonName == "alice" && c.DisconnectedAt != "" {
			t.Error("alice is still connected")
		}
	}
}
