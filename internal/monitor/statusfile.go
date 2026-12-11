package monitor

import (
	"bufio"
	"io"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/cptn73m0/openvpn-panel/internal/model"
)

// StatusFileWatcher polls an OpenVPN status file (status-version 2 or 3) read-only.
// All methods are safe to call on a nil watcher.
type StatusFileWatcher struct {
	mu       sync.RWMutex
	path     string
	interval time.Duration
	clients  []model.ActiveConnection
	version  string
	lastRead time.Time
	lastErr  string
	done     chan struct{}
	running  bool
}

// Health describes the last attempt to read the status file.
type Health struct {
	Path     string    `json:"path"`
	OK       bool      `json:"ok"`
	Error    string    `json:"error,omitempty"`
	LastRead time.Time `json:"last_read"`
	Clients  int       `json:"clients"`
	Version  string    `json:"version,omitempty"`
}

func NewStatusFileWatcher(path string, interval time.Duration) *StatusFileWatcher {
	if interval <= 0 {
		interval = 5 * time.Second
	}
	return &StatusFileWatcher{path: path, interval: interval}
}

// Start begins polling. Calling it while already running is a no-op.
func (w *StatusFileWatcher) Start() {
	if w == nil {
		return
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.running {
		return
	}
	w.done = make(chan struct{})
	w.running = true
	go w.pollLoop(w.done)
}

// Stop halts polling. It is safe to call repeatedly.
func (w *StatusFileWatcher) Stop() {
	if w == nil {
		return
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if !w.running {
		return
	}
	close(w.done)
	w.running = false
}

// Restart points the watcher at a new file and (re)starts polling.
func (w *StatusFileWatcher) Restart(path string) {
	if w == nil {
		return
	}
	w.Stop()
	w.SetPath(path)
	w.Start()
}

func (w *StatusFileWatcher) pollLoop(done chan struct{}) {
	ticker := time.NewTicker(w.interval)
	defer ticker.Stop()

	w.readFile()
	for {
		select {
		case <-ticker.C:
			w.readFile()
		case <-done:
			return
		}
	}
}

func (w *StatusFileWatcher) readFile() {
	w.mu.RLock()
	path := w.path
	w.mu.RUnlock()

	f, err := os.Open(path)
	if err != nil {
		w.mu.Lock()
		w.lastErr = err.Error()
		w.mu.Unlock()
		return
	}
	defer f.Close()

	clients, version := ParseStatus(f)

	w.mu.Lock()
	w.clients = clients
	if version != "" {
		w.version = version
	}
	w.lastRead = time.Now()
	w.lastErr = ""
	w.mu.Unlock()
}

// ParseStatus reads an OpenVPN status file. Both formats are handled:
// status-version 3 (tab separated) and status-version 2 (comma separated).
// Columns are located through the HEADER line, so files from different OpenVPN
// versions (with or without the IPv6 or cipher columns) parse correctly.
func ParseStatus(r io.Reader) ([]model.ActiveConnection, string) {
	var (
		clients []model.ActiveConnection
		version string
		cols    map[string]int
	)

	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for sc.Scan() {
		line := strings.TrimRight(sc.Text(), "\r\n")
		if strings.TrimSpace(line) == "" {
			continue
		}
		sep := "\t"
		if !strings.Contains(line, "\t") {
			sep = ","
		}
		fields := strings.Split(line, sep)

		switch fields[0] {
		case "TITLE":
			if len(fields) >= 2 {
				version = fields[1]
			}
		case "OpenVPN CLIENT LIST":
			// status-version 1/2 title line; nothing to record
		case "HEADER":
			if len(fields) >= 2 && fields[1] == "CLIENT_LIST" {
				cols = map[string]int{}
				for i, name := range fields[2:] {
					cols[name] = i + 1 // index within a CLIENT_LIST row (row[0] is the tag)
				}
			}
		case "CLIENT_LIST":
			c, ok := parseClientRow(fields, cols)
			if ok {
				clients = append(clients, c)
			}
		}
	}
	return clients, version
}

// defaultCols is the status-version 3 layout used when a file has no HEADER line.
var defaultCols = map[string]int{
	"Common Name": 1, "Real Address": 2, "Virtual Address": 3, "Virtual IPv6 Address": 4,
	"Bytes Received": 5, "Bytes Sent": 6, "Connected Since": 7, "Connected Since (time_t)": 8,
	"Username": 9, "Client ID": 10, "Peer ID": 11, "Data Channel Cipher": 12,
}

func parseClientRow(fields []string, cols map[string]int) (model.ActiveConnection, bool) {
	if cols == nil {
		cols = defaultCols
	}
	get := func(name string) string {
		i, ok := cols[name]
		if !ok || i >= len(fields) {
			return ""
		}
		return fields[i]
	}

	cn := get("Common Name")
	if cn == "" {
		return model.ActiveConnection{}, false
	}
	user := get("Username")
	if user == "UNDEF" {
		user = ""
	}
	return model.ActiveConnection{
		CommonName:     cn,
		RealAddr:       get("Real Address"),
		VirtualAddr:    get("Virtual Address"),
		BytesIn:        parseInt64(get("Bytes Received")),
		BytesOut:       parseInt64(get("Bytes Sent")),
		ConnectedSince: get("Connected Since"),
		Username:       user,
		ClientID:       int(parseInt64(get("Client ID"))),
		Cipher:         get("Data Channel Cipher"),
	}, true
}

func (w *StatusFileWatcher) GetClients() []model.ActiveConnection {
	if w == nil {
		return nil
	}
	w.mu.RLock()
	defer w.mu.RUnlock()
	out := make([]model.ActiveConnection, len(w.clients))
	copy(out, w.clients)
	return out
}

func (w *StatusFileWatcher) SetPath(path string) {
	if w == nil {
		return
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	w.path = path
}

func (w *StatusFileWatcher) GetVersion() string {
	if w == nil {
		return ""
	}
	w.mu.RLock()
	defer w.mu.RUnlock()
	return w.version
}

// Health reports whether the status file could be read.
func (w *StatusFileWatcher) Health() Health {
	if w == nil {
		return Health{Error: "no status file configured"}
	}
	w.mu.RLock()
	defer w.mu.RUnlock()
	return Health{
		Path: w.path, OK: w.lastErr == "" && !w.lastRead.IsZero(), Error: w.lastErr,
		LastRead: w.lastRead, Clients: len(w.clients), Version: w.version,
	}
}

func parseInt64(s string) int64 {
	n, err := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
	if err != nil || n < 0 {
		return 0
	}
	return n
}
