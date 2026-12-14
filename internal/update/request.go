package update

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// The panel never installs anything itself. To let an admin start an update from the web UI
// it only drops a tiny request file; a root systemd unit (see installer.EnableUpdater) notices
// it, runs the same verified installer as `-install-update` and writes the result to a state
// file in a root-owned directory. The request carries no URL, path or version: the root side
// decides what to install, so a compromised web process cannot choose the code.
type Paths struct {
	Request string // written by the panel (service user), consumed by root
	State   string // written by root, read by the panel
	Unit    string // exists once the updater has been installed
}

var DefaultPaths = Paths{
	Request: "/var/lib/ovpn-panel/update-request",
	State:   "/var/lib/ovpn-panel-updater/status.json",
	Unit:    "/etc/systemd/system/ovpn-panel-update.path",
}

type Request struct {
	AllowUnsigned bool      `json:"allow_unsigned"`
	By            string    `json:"by,omitempty"`
	At            time.Time `json:"at"`
}

type InstallStatus struct {
	State    string    `json:"state"` // running | done | failed
	Message  string    `json:"message,omitempty"`
	From     string    `json:"from,omitempty"`
	To       string    `json:"to,omitempty"`
	Log      []string  `json:"log,omitempty"`
	Started  time.Time `json:"started"`
	Finished time.Time `json:"finished,omitempty"`
}

func (p Paths) Installed() bool {
	_, err := os.Stat(p.Unit)
	return err == nil
}

func (p Paths) Pending() bool {
	_, err := os.Lstat(p.Request)
	return err == nil
}

// WriteRequest creates the request atomically and refuses if one is already waiting.
func (p Paths) WriteRequest(r Request) error {
	b, err := json.Marshal(r)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(p.Request), ".update-request-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(b); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Link(tmp.Name(), p.Request); err != nil {
		if os.IsExist(err) {
			return errors.New("an update is already requested")
		}
		return err
	}
	return nil
}

// TakeRequest is the root side: read the request (never following a symlink) and remove it.
func (p Paths) TakeRequest() (Request, error) {
	var r Request
	fi, err := os.Lstat(p.Request)
	if err != nil {
		return r, err
	}
	defer os.Remove(p.Request) // unlink never follows a symlink
	if !fi.Mode().IsRegular() || fi.Size() > 4096 {
		return r, errors.New("the update request is not a small regular file; ignored")
	}
	b, err := os.ReadFile(p.Request)
	if err != nil {
		return r, err
	}
	if err := json.Unmarshal(b, &r); err != nil {
		return r, fmt.Errorf("unreadable update request: %w", err)
	}
	return r, nil
}

func (p Paths) ReadStatus() (*InstallStatus, error) {
	b, err := os.ReadFile(p.State)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var s InstallStatus
	if err := json.Unmarshal(b, &s); err != nil {
		return nil, err
	}
	return &s, nil
}

func (p Paths) WriteStatus(s InstallStatus) error {
	if err := os.MkdirAll(filepath.Dir(p.State), 0o755); err != nil {
		return err
	}
	b, _ := json.Marshal(s)
	tmp := p.State + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, p.State)
}
