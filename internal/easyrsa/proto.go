// Package easyrsa implements the privileged side of certificate management.
//
// The web panel never holds the CA key. Instead a small root service (the "helper") owns the
// Easy-RSA PKI and answers a fixed set of requests over a local Unix socket: issue a client
// certificate, build its .ovpn profile, revoke it (and make sure the CRL OpenVPN really reads
// is updated and checked), and report the inventory. Every input is validated; nothing is
// ever passed through a shell.
package easyrsa

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"time"

	"github.com/cptn73m0/openvpn-panel/internal/pki"
)

const (
	ActionStatus    = "status"
	ActionIssue     = "issue"
	ActionProfile   = "profile"
	ActionRevoke    = "revoke"
	ActionInventory = "inventory"
	ActionRefresh   = "refresh-crl"

	maxMessage = 1 << 20
)

type Request struct {
	Action string `json:"action"`
	CN     string `json:"cn,omitempty"`
	Host   string `json:"host,omitempty"`
	Port   int    `json:"port,omitempty"`
	Proto  string `json:"proto,omitempty"`
}

type Check struct {
	Name   string `json:"name"`
	OK     bool   `json:"ok"`
	Detail string `json:"detail,omitempty"`
}

type InventoryItem struct {
	Status      string    `json:"status"`
	Expires     time.Time `json:"expires"`
	RevokedAt   time.Time `json:"revoked_at"`
	SerialHex   string    `json:"serial"`
	CommonName  string    `json:"cn"`
	Fingerprint string    `json:"fingerprint"`
	IsServer    bool      `json:"is_server"`
	IssuedAt    time.Time `json:"issued_at"`
}

type Response struct {
	OK    bool   `json:"ok"`
	Error string `json:"error,omitempty"`

	Serial      string          `json:"serial,omitempty"`
	Fingerprint string          `json:"fingerprint,omitempty"`
	ExpiresAt   string          `json:"expires_at,omitempty"`
	Profile     string          `json:"profile,omitempty"`
	Already     bool            `json:"already,omitempty"`
	Notes       []string        `json:"notes,omitempty"`
	Checks      []Check         `json:"checks,omitempty"`
	CRLNext     *time.Time      `json:"crl_next_update,omitempty"`
	Inventory   []InventoryItem `json:"inventory,omitempty"`
}

// Client talks to the helper over its Unix socket. It implements pki.External.
type Client struct {
	Socket  string
	Timeout time.Duration
}

func NewClient(socket string) *Client { return &Client{Socket: socket, Timeout: 3 * time.Minute} }

func (c *Client) call(req Request) (Response, error) {
	conn, err := net.DialTimeout("unix", c.Socket, 5*time.Second)
	if err != nil {
		return Response{}, fmt.Errorf("the certificate helper is not reachable: %w", err)
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(c.Timeout))
	b, _ := json.Marshal(req)
	if _, err := conn.Write(append(b, '\n')); err != nil {
		return Response{}, err
	}
	line, err := bufio.NewReaderSize(io.LimitReader(conn, maxMessage), 64*1024).ReadBytes('\n')
	if err != nil && len(line) == 0 {
		return Response{}, errors.New("the certificate helper closed the connection")
	}
	var resp Response
	if err := json.Unmarshal(line, &resp); err != nil {
		return Response{}, errors.New("unreadable answer from the certificate helper")
	}
	if !resp.OK {
		msg := resp.Error
		if msg == "" {
			msg = "the certificate helper refused the request"
		}
		return resp, errors.New(msg)
	}
	return resp, nil
}

func (c *Client) Status() error {
	resp, err := c.call(Request{Action: ActionStatus})
	if err != nil {
		return err
	}
	for _, ch := range resp.Checks {
		if !ch.OK {
			return fmt.Errorf("helper check failed: %s: %s", ch.Name, ch.Detail)
		}
	}
	return nil
}

// StatusChecks returns the helper's self-report for display.
func (c *Client) StatusChecks() ([]Check, error) {
	resp, err := c.call(Request{Action: ActionStatus})
	return resp.Checks, err
}

// StatusInfo is StatusChecks plus when the CRL OpenVPN reads expires (nil if unknown).
func (c *Client) StatusInfo() ([]Check, *time.Time, error) {
	resp, err := c.call(Request{Action: ActionStatus})
	return resp.Checks, resp.CRLNext, err
}

func (c *Client) Issue(cn string) (pki.ClientCert, error) {
	r, err := c.call(Request{Action: ActionIssue, CN: cn})
	if err != nil {
		return pki.ClientCert{}, err
	}
	return pki.ClientCert{SerialHex: r.Serial, Fingerprint: r.Fingerprint, ExpiresAt: r.ExpiresAt}, nil
}

func (c *Client) Profile(cn string, o pki.ProfileOptions) ([]byte, error) {
	r, err := c.call(Request{Action: ActionProfile, CN: cn, Host: o.Host, Port: o.Port, Proto: o.Proto})
	if err != nil {
		return nil, err
	}
	return []byte(r.Profile), nil
}

func (c *Client) Revoke(cn string) (pki.RevokeResult, error) {
	r, err := c.call(Request{Action: ActionRevoke, CN: cn})
	res := pki.RevokeResult{SerialHex: r.Serial, Already: r.Already, Notes: r.Notes}
	return res, err
}

func (c *Client) RefreshCRL() ([]string, error) {
	r, err := c.call(Request{Action: ActionRefresh})
	return r.Notes, err
}

func (c *Client) Inventory() ([]pki.IndexEntry, error) {
	r, err := c.call(Request{Action: ActionInventory})
	if err != nil {
		return nil, err
	}
	out := make([]pki.IndexEntry, 0, len(r.Inventory))
	for _, it := range r.Inventory {
		out = append(out, pki.IndexEntry{Status: it.Status, Expires: it.Expires, RevokedAt: it.RevokedAt,
			SerialHex: it.SerialHex, CommonName: it.CommonName, Fingerprint: it.Fingerprint,
			IsServer: it.IsServer, IssuedAt: it.IssuedAt})
	}
	return out, nil
}

var _ pki.External = (*Client)(nil)
