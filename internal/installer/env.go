// Package installer is the guided, reversible Linux installer. It installs the panel as
// its own systemd service next to an existing OpenVPN server. It never edits the OpenVPN
// configuration, never restarts OpenVPN, never touches the CA key and never enables or
// reconfigures the firewall; it records every change it does make so it can undo them.
package installer

import (
	"bufio"
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/cptn73m0/openvpn-panel/internal/detect"
	"github.com/cptn73m0/openvpn-panel/internal/update"
)

const (
	ServiceUser = "ovpn-panel"
	ServiceName = "ovpn-panel"
	ConfigDir   = "/etc/ovpn-panel"
	DataDir     = "/var/lib/ovpn-panel"
	BinaryPath  = "/usr/local/bin/ovpn-panel"
	UnitPath    = "/etc/systemd/system/ovpn-panel.service"
)

// Env is everything the installer touches, so tests can replace it.
type Env struct {
	Root   string // filesystem prefix; "" for the real system
	Detect detect.Runner
	// Exec runs a state-changing command. extraEnv is appended to the environment
	// (used to pass a password without putting it in the process list).
	Exec    func(extraEnv []string, name string, args ...string) (string, error)
	In      *bufio.Reader
	Out     io.Writer
	Self    string // path of the running binary, copied to BinaryPath
	Assume  bool   // -yes: take the recommended answer to every question
	IsRoot  bool
	GOOS    string
	HTTPGet func(url string) (int, error)
	GOARCH  string
	PubKey  string // release-signing key; empty = releases cannot be authenticated
	Fetch   func(ctx context.Context, url string, max int64) ([]byte, error)
	Latest  func(ctx context.Context) (update.Release, error)
	// Answer, when set, supplies answers instead of the terminal (used by tests).
	Answer func(prompt, def string, yesNo bool) string
	// ReadSecret reads a password without echo; nil uses stty.
	ReadSecret func(prompt string) (string, error)
}

// NewEnv builds the real environment.
func NewEnv(assume bool) Env {
	self, _ := os.Executable()
	return Env{
		Detect: detect.DefaultRunner,
		Exec: func(extra []string, name string, args ...string) (string, error) {
			cmd := exec.Command(name, args...)
			cmd.Env = append(os.Environ(), extra...)
			out, err := cmd.CombinedOutput()
			return string(out), err
		},
		In: bufio.NewReader(os.Stdin), Out: os.Stdout, Self: self, Assume: assume,
		IsRoot: os.Geteuid() == 0, GOOS: goos(), GOARCH: runtime.GOARCH, PubKey: update.PublicKey,
		HTTPGet: func(url string) (int, error) {
			c := &http.Client{Timeout: 5 * time.Second}
			if strings.HasPrefix(url, "https://127.0.0.1") {
				// loopback health check only: the certificate names the public host, not 127.0.0.1
				c.Transport = &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}
			}
			resp, err := c.Get(url)
			if err != nil {
				return 0, err
			}
			resp.Body.Close()
			return resp.StatusCode, nil
		},
	}
}

func (e *Env) p(path string) string {
	if e.Root == "" {
		return path
	}
	return filepath.Join(e.Root, filepath.FromSlash(path))
}

func (e *Env) say(format string, a ...any) { fmt.Fprintf(e.Out, format+"\n", a...) }

func (e *Env) ask(prompt, def string) string {
	if e.Answer != nil {
		if v := e.Answer(prompt, def, false); v != "" {
			return v
		}
		return def
	}
	if e.Assume {
		return def
	}
	if def != "" {
		fmt.Fprintf(e.Out, "%s [%s]: ", prompt, def)
	} else {
		fmt.Fprintf(e.Out, "%s: ", prompt)
	}
	line, _ := e.In.ReadString('\n')
	line = strings.TrimSpace(line)
	if line == "" {
		return def
	}
	return line
}

// confirm asks a yes/no question. With -yes the default is taken, so a "no" default
// (anything risky) is never accepted automatically.
func (e *Env) confirm(prompt string, def bool) bool {
	if e.Answer != nil {
		switch e.Answer(prompt, "", true) {
		case "y":
			return true
		case "n":
			return false
		}
		return def
	}
	if e.Assume {
		return def
	}
	d := "y/N"
	if def {
		d = "Y/n"
	}
	fmt.Fprintf(e.Out, "%s [%s]: ", prompt, d)
	line, _ := e.In.ReadString('\n')
	switch strings.ToLower(strings.TrimSpace(line)) {
	case "y", "yes":
		return true
	case "n", "no":
		return false
	}
	return def
}

func (e *Env) run(name string, args ...string) (string, error) {
	e.say("  $ %s %s", name, strings.Join(args, " "))
	return e.Exec(nil, name, args...)
}
