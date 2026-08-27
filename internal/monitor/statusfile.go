package monitor

import (
	"bufio"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/cptn73m0/openvpn-panel/internal/model"
)

type StatusFileWatcher struct {
	path     string
	interval time.Duration
	mu       sync.RWMutex
	clients  []model.ActiveConnection
	version  string
	done     chan struct{}
}

func NewStatusFileWatcher(path string, interval time.Duration) *StatusFileWatcher {
	if interval == 0 {
		interval = 5 * time.Second
	}
	return &StatusFileWatcher{
		path:     path,
		interval: interval,
		done:     make(chan struct{}),
	}
}

func (w *StatusFileWatcher) Start() {
	go w.pollLoop()
}

func (w *StatusFileWatcher) Stop() {
	close(w.done)
}

func (w *StatusFileWatcher) pollLoop() {
	ticker := time.NewTicker(w.interval)
	defer ticker.Stop()

	w.readFile()

	for {
		select {
		case <-ticker.C:
			w.readFile()
		case <-w.done:
			return
		}
	}
}

func (w *StatusFileWatcher) readFile() {
	f, err := os.Open(w.path)
	if err != nil {
		return
	}
	defer f.Close()

	var clients []model.ActiveConnection
	scanner := bufio.NewScanner(f)

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}

		fields := strings.Split(line, "\t")

		if len(fields) >= 14 && fields[0] == "CLIENT_LIST" {
			client := model.ActiveConnection{
				CommonName: fields[1],
				RealAddr:   fields[2],
				VirtualAddr: fields[3],
				ConnectedSince: fields[7],
				Username:   fields[9],
				Cipher:     fields[12],
			}
			client.BytesIn = parseInt64(fields[5])
			client.BytesOut = parseInt64(fields[6])
			client.ClientID = parseInt(fields[10])
			clients = append(clients, client)
		} else if len(fields) >= 2 && fields[0] == "TITLE" {
			w.mu.Lock()
			w.version = fields[1]
			w.mu.Unlock()
		}
	}

	w.mu.Lock()
	w.clients = clients
	w.mu.Unlock()
}

func (w *StatusFileWatcher) GetClients() []model.ActiveConnection {
	w.mu.RLock()
	defer w.mu.RUnlock()
	out := make([]model.ActiveConnection, len(w.clients))
	copy(out, w.clients)
	return out
}

func (w *StatusFileWatcher) SetPath(path string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.path = path
}

func (w *StatusFileWatcher) GetVersion() string {
	w.mu.RLock()
	defer w.mu.RUnlock()
	return w.version
}

func parseInt64(s string) int64 {
	var n int64
	for _, c := range s {
		if c >= '0' && c <= '9' {
			n = n*10 + int64(c-'0')
		}
	}
	return n
}

func parseInt(s string) int {
	var n int
	for _, c := range s {
		if c >= '0' && c <= '9' {
			n = n*10 + int(c-'0')
		}
	}
	return n
}