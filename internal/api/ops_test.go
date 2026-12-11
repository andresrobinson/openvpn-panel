package api

import (
	"bufio"
	"github.com/cptn73m0/openvpn-panel/internal/monitor"
	"github.com/cptn73m0/openvpn-panel/internal/pki"
	"github.com/cptn73m0/openvpn-panel/internal/update"
	"github.com/cptn73m0/openvpn-panel/internal/ws"
	"net"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/cptn73m0/openvpn-panel/internal/db"
)

// fakeMgmt is a tiny OpenVPN management interface: it records what it was asked.
func fakeMgmt(t *testing.T, reply string, greeting string) (addr string, got chan string) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	got = make(chan string, 4)
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		conn.Write([]byte(greeting))
		r := bufio.NewReader(conn)
		line, _ := r.ReadString('\n')
		got <- strings.TrimSpace(line)
		conn.Write([]byte(reply))
		r.ReadString('\n')
	}()
	return ln.Addr().String(), got
}

func TestKillClientSendsOnlyAValidatedKill(t *testing.T) {
	addr, got := fakeMgmt(t, "SUCCESS: common name 'alice' found, 1 client(s) killed\n", ">INFO:OpenVPN Management Interface\n")
	msg, err := KillClient(addr, "alice")
	if err != nil || !strings.Contains(msg, "killed") {
		t.Fatalf("%v %q", err, msg)
	}
	if line := <-got; line != "kill alice" {
		t.Fatalf("sent %q", line)
	}
	for _, bad := range []string{"", "a b", "x\nstatus", "a;b", "../x"} {
		if _, err := KillClient(addr, bad); err == nil {
			t.Errorf("%q must be refused before anything is sent", bad)
		}
	}
}

func TestKillClientReportsErrorsAndPasswordPrompts(t *testing.T) {
	addr, _ := fakeMgmt(t, "ERROR: common name 'bob' not found\n", ">INFO:hello\n")
	if _, err := KillClient(addr, "bob"); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("%v", err)
	}
	addr, _ = fakeMgmt(t, "", "ENTER PASSWORD:\n")
	if _, err := KillClient(addr, "bob"); err == nil || !strings.Contains(err.Error(), "password") {
		t.Fatalf("%v", err)
	}
	if _, err := KillClient("127.0.0.1:1", "bob"); err == nil {
		t.Fatal("an unreachable interface must be reported")
	}
}

func TestAuditFilterBindsValuesAndCSVIsSafe(t *testing.T) {
	st, err := db.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	st.Audit("admin", "login", "admin", "1.1.1.1", "ok")
	st.Audit("admin", "vpn_user_revoke", "alice", "1.1.1.1", "ok")
	st.Audit("mallory", "login", "x'; DROP TABLE audit_log;--", "2.2.2.2", "failed")

	got, _ := st.AuditQuery(db.AuditFilter{Action: "login"})
	if len(got) != 2 {
		t.Fatalf("%d", len(got))
	}
	got, _ = st.AuditQuery(db.AuditFilter{Result: "failed"})
	if len(got) != 1 || got[0].Actor != "mallory" {
		t.Fatalf("%+v", got)
	}
	got, _ = st.AuditQuery(db.AuditFilter{Text: "DROP TABLE"})
	if len(got) != 1 {
		t.Fatal("text search must find the entry")
	}
	if all, err := st.AuditQuery(db.AuditFilter{}); err != nil || len(all) != 3 {
		t.Fatal("the table must be intact")
	}
	if got, _ := st.AuditQuery(db.AuditFilter{Text: "%"}); len(got) != 0 {
		t.Error("wildcards in the search text must be literal")
	}

	for in, want := range map[string]string{"=1+1": "'=1+1", "+x": "'+x", "-x": "'-x", "@x": "'@x", "normal": "normal", "": ""} {
		if csvSafe(in) != want {
			t.Errorf("csvSafe(%q)=%q", in, csvSafe(in))
		}
	}
	if dateOnly("2026-12-11") == "" || dateOnly("x'; --") != "" {
		t.Error("date filter must accept only dates")
	}
}

func TestBackupViaVacuumIntoIsAReadableCopy(t *testing.T) {
	st, err := db.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	st.Audit("a", "x", "y", "z", "ok")
	file := filepath.Join(t.TempDir(), "copy.db")
	if _, err := st.DB.Exec(`VACUUM INTO ?`, file); err != nil {
		t.Fatal(err)
	}
	cp, err := db.Open(file)
	if err != nil {
		t.Fatal(err)
	}
	defer cp.Close()
	if e, _ := cp.AuditQuery(db.AuditFilter{}); len(e) != 1 {
		t.Fatal("the backup must contain the data")
	}
	if st, _ := os.Stat(file); st.Size() == 0 {
		t.Fatal("empty backup")
	}
	_ = time.Now
}

// gin panics at start-up on conflicting routes; build the whole router once to catch that.
func TestRouterBuildsWithoutRouteConflicts(t *testing.T) {
	st, err := db.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	pk := pki.NewPKI(t.TempDir())
	w := monitor.NewStatusFileWatcher("", time.Second)
	hub := ws.NewHub()
	r := SetupRouter(st, pk, w, hub, "127.0.0.1:7505", "test", RouterOptions{Updates: update.NewChecker("a/b", "test")})
	for _, path := range []string{"/api/share/nope", "/healthz"} {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
		if path == "/api/share/nope" && rec.Code != 404 {
			t.Errorf("unknown share token: %d", rec.Code)
		}
	}
	for _, path := range []string{"/api/health/summary", "/api/audit/export", "/api/usage/last-seen"} {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
		if rec.Code != 401 {
			t.Errorf("%s must need a login, got %d", path, rec.Code)
		}
	}
}
