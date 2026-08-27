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
	cmdChan  chan Command
	Events   chan Event
	done     chan struct{}
	readerWg sync.WaitGroup
	connected bool
}

type Command struct {
	Cmd      string
	Response chan string
}

type Event struct {
	Type      string
	Timestamp time.Time
	Payload   map[string]string
}

func NewMIG(addr string) *MIG {
	return &MIG{
		addr:    addr,
		cmdChan: make(chan Command, 16),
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
		} else if strings.HasPrefix(line, "END") {
			continue
		}
	}
}

func (m *MIG) handleEvent(raw string) {
	if strings.HasPrefix(raw, ">BYTECOUNT_CLI:") {
		parts := strings.SplitN(raw[16:], ",", 3)
		if len(parts) == 3 {
			m.Events <- Event{
				Type: "traffic",
				Payload: map[string]string{
					"client_id": parts[0],
					"bytes_in":  parts[1],
					"bytes_out": parts[2],
				},
			}
		}
	} else if strings.HasPrefix(raw, ">CLIENT:CONNECT,") {
		parts := strings.SplitN(raw[16:], ",", 3)
		if len(parts) >= 2 {
			m.Events <- Event{
				Type: "client_connect",
				Payload: map[string]string{
					"client_id": parts[0],
					"kid":       parts[1],
				},
			}
		}
	} else if strings.HasPrefix(raw, ">CLIENT:ESTABLISHED,") {
		parts := strings.SplitN(raw[20:], ",", 3)
		if len(parts) >= 2 {
			m.Events <- Event{
				Type: "client_established",
				Payload: map[string]string{
					"client_id": parts[0],
					"kid":       parts[1],
				},
			}
		}
	} else if strings.HasPrefix(raw, ">CLIENT:DISCONNECT,") {
		parts := strings.SplitN(raw[20:], ",", 3)
		if len(parts) >= 2 {
			m.Events <- Event{
				Type: "client_disconnect",
				Payload: map[string]string{
					"client_id": parts[0],
					"kid":       parts[1],
				},
			}
		}
	} else if strings.HasPrefix(raw, ">LOG:") {
		m.Events <- Event{
			Type: "log",
			Payload: map[string]string{
				"line": raw[5:],
			},
		}
	} else if strings.HasPrefix(raw, ">STATE:") {
		parts := strings.SplitN(raw[7:], ",", 6)
		if len(parts) >= 3 {
			m.Events <- Event{
				Type: "state",
				Payload: map[string]string{
					"state":  parts[1],
					"detail": parts[2],
				},
			}
		}
	}
}

func (m *MIG) Send(cmd string) (string, error) {
	resp := make(chan string, 1)
	m.cmdChan <- Command{Cmd: cmd, Response: resp}

	select {
	case r := <-resp:
		return r, nil
	case <-time.After(10 * time.Second):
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
		m.disconnected()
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
	close(m.done)
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.conn != nil {
		return m.conn.Close()
	}
	return nil
}