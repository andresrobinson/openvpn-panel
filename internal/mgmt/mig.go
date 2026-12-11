package mgmt

import (
	"bufio"
	"fmt"
	"net"
	"strings"
	"sync"
	"time"
)

type MIG struct {
	addr     string
	conn     net.Conn
	mu       sync.Mutex
	cmdMu    sync.Mutex // serialises request/response commands
	respMu   sync.Mutex
	pending  chan string
	respBuf  []string
	Events   chan Event
	done     chan struct{}
	readerWg sync.WaitGroup
	connected bool
}

type Event struct {
	Type      string
	Timestamp time.Time
	Payload   map[string]string
}

func NewMIG(addr string) *MIG {
	return &MIG{
		addr:    addr,
		Events:  make(chan Event, 64),
		done:    make(chan struct{}),
	}
}

func (m *MIG) Connect() error {
	m.mu.Lock()
	defer m.mu.Unlock()

	dialer := net.Dialer{Timeout: 5 * time.Second}
	conn, err := dialer.Dial("tcp", m.addr)
	if err != nil {
		return fmt.Errorf("dial mgmt %s: %w", m.addr, err)
	}
	m.conn = conn
	m.connected = true

	go m.readLoop()

	return nil
}

func (m *MIG) readLoop() {
	rd := bufio.NewReader(m.conn)
	for {
		select {
		case <-m.done:
			return
		default:
		}

		m.conn.SetReadDeadline(time.Now().Add(30 * time.Second))
		line, err := rd.ReadString('\n')
		if err != nil {
			m.disconnected()
			return
		}
		line = strings.TrimRight(line, "\r\n")

		if strings.HasPrefix(line, ">") {
			m.handleEvent(line)
		} else {
			m.handleReply(line)
		}
	}
}

// handleReply collects command output until a terminator line (END, SUCCESS:, ERROR:).
func (m *MIG) handleReply(line string) {
	m.respMu.Lock()
	defer m.respMu.Unlock()
	if m.pending == nil {
		return // greeting banner or unsolicited text
	}
	if line == "END" {
		m.pending <- strings.Join(m.respBuf, "\n")
		m.pending, m.respBuf = nil, nil
		return
	}
	if strings.HasPrefix(line, "SUCCESS:") || strings.HasPrefix(line, "ERROR:") {
		m.pending <- strings.Join(append(m.respBuf, line), "\n")
		m.pending, m.respBuf = nil, nil
		return
	}
	m.respBuf = append(m.respBuf, line)
}

func (m *MIG) emit(e Event) {
	e.Timestamp = time.Now()
	select {
	case m.Events <- e:
	default: // consumer too slow: drop rather than stall the reader
	}
}

func (m *MIG) handleEvent(raw string) {
	body := strings.TrimPrefix(raw, ">")
	kind, rest, ok := strings.Cut(body, ":")
	if !ok {
		return
	}

	switch kind {
	case "BYTECOUNT_CLI":
		// >BYTECOUNT_CLI:cid,bytes_in,bytes_out
		parts := strings.SplitN(rest, ",", 3)
		if len(parts) == 3 {
			m.emit(Event{Type: "traffic", Payload: map[string]string{
				"client_id": parts[0], "bytes_in": parts[1], "bytes_out": parts[2],
			}})
		}
	case "CLIENT":
		// >CLIENT:CONNECT,cid,kid  (also ESTABLISHED, DISCONNECT)
		action, args, _ := strings.Cut(rest, ",")
		parts := strings.SplitN(args, ",", 2)
		if len(parts) < 1 || parts[0] == "" {
			return
		}
		var typ string
		switch action {
		case "CONNECT":
			typ = "client_connect"
		case "ESTABLISHED":
			typ = "client_established"
		case "DISCONNECT":
			typ = "client_disconnect"
		default:
			return
		}
		p := map[string]string{"client_id": parts[0]}
		if len(parts) == 2 {
			p["kid"] = parts[1]
		}
		m.emit(Event{Type: typ, Payload: p})
	case "LOG":
		m.emit(Event{Type: "log", Payload: map[string]string{"line": rest}})
	case "STATE":
		// >STATE:timestamp,state,detail,...
		parts := strings.SplitN(rest, ",", 6)
		if len(parts) >= 3 {
			m.emit(Event{Type: "state", Payload: map[string]string{
				"state": parts[1], "detail": parts[2],
			}})
		}
	}
}

// Send writes a command and waits for its full reply (up to END / SUCCESS / ERROR).
func (m *MIG) Send(cmd string) (string, error) {
	m.cmdMu.Lock()
	defer m.cmdMu.Unlock()

	resp := make(chan string, 1)
	m.respMu.Lock()
	m.pending, m.respBuf = resp, nil
	m.respMu.Unlock()

	if _, err := m.SendRaw(cmd); err != nil {
		m.respMu.Lock()
		m.pending = nil
		m.respMu.Unlock()
		return "", err
	}

	select {
	case r := <-resp:
		return r, nil
	case <-time.After(10 * time.Second):
		m.respMu.Lock()
		m.pending = nil
		m.respMu.Unlock()
		return "", fmt.Errorf("mgmt command timeout: %s", cmd)
	}
}

func (m *MIG) SendRaw(cmd string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if !m.connected {
		return "", fmt.Errorf("not connected")
	}

	m.conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
	if _, err := fmt.Fprintf(m.conn, "%s\n", cmd); err != nil {
		m.connected = false
		m.conn.Close()
		return "", fmt.Errorf("write mgmt: %w", err)
	}

	return "", nil
}

func (m *MIG) disconnected() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.connected = false
	if m.conn != nil {
		m.conn.Close()
	}
}

func (m *MIG) Status() (string, error) {
	return m.Send("status 3")
}

func (m *MIG) Kill(cn string) error {
	_, err := m.Send("kill " + cn)
	return err
}

func (m *MIG) ByteCount(interval int) error {
	_, err := m.SendRaw(fmt.Sprintf("bytecount %d", interval))
	return err
}

func (m *MIG) Version() (string, error) {
	return m.Send("version")
}

func (m *MIG) LogOn() error {
	_, err := m.SendRaw("log on")
	return err
}

func (m *MIG) StateOn() error {
	_, err := m.SendRaw("state on")
	return err
}

func (m *MIG) Signal(sig string) error {
	_, err := m.Send("signal " + sig)
	return err
}

func (m *MIG) Close() error {
	select {
	case <-m.done:
	default:
		close(m.done)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.conn != nil {
		return m.conn.Close()
	}
	return nil
}