// Package ufw reads UFW state and adds or removes only the rules this panel proposes.
// It never enables the firewall, never changes default policies and never removes a
// rule it did not create.
package ufw

import (
	"errors"
	"fmt"
	"net"
	"regexp"
	"strconv"
	"strings"
)

// TagPrefix marks every rule created by the installer so it can be identified later.
const TagPrefix = "ovpn-panel:"

type Runner func(name string, args ...string) (string, error)

type Rule struct {
	Num     int    `json:"num"`
	To      string `json:"to"`
	Action  string `json:"action"`
	From    string `json:"from"`
	Comment string `json:"comment,omitempty"`
	Raw     string `json:"raw"`
}

type State struct {
	Installed bool   `json:"installed"`
	Active    bool   `json:"active"`
	Rules     []Rule `json:"rules"`
	// Uncertain is set when the state could not be read reliably. Callers must pause
	// and ask a person rather than guess.
	Uncertain string `json:"uncertain,omitempty"`
}

var ruleRe = regexp.MustCompile(`^\[\s*(\d+)\]\s+(.+?)\s+(ALLOW|DENY|REJECT|LIMIT)(?:\s+(?:IN|OUT|FWD))?\s+(.+?)(?:\s+#\s*(.*))?$`)

// ParseNumbered parses `ufw status numbered` output.
func ParseNumbered(out string) (active bool, rules []Rule, ok bool) {
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if rest, found := strings.CutPrefix(line, "Status:"); found {
			active = strings.TrimSpace(rest) == "active"
			ok = true
			continue
		}
		m := ruleRe.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		n, _ := strconv.Atoi(m[1])
		rules = append(rules, Rule{Num: n, To: m[2], Action: m[3], From: strings.TrimSpace(m[4]), Comment: m[5], Raw: line})
	}
	return active, rules, ok
}

// Read returns the current firewall state without changing anything.
func Read(run Runner) State {
	if _, err := run("sh", "-c", "command -v ufw"); err != nil {
		return State{}
	}
	st := State{Installed: true}
	out, err := run("ufw", "status", "numbered")
	if err != nil {
		st.Uncertain = "could not read UFW status (root is required): " + strings.TrimSpace(out)
		return st
	}
	active, rules, ok := ParseNumbered(out)
	if !ok {
		st.Uncertain = "unrecognised output from `ufw status`"
		return st
	}
	st.Active, st.Rules = active, rules
	return st
}

// Proposed is one allow rule the installer wants to add.
type Proposed struct {
	Port   int    `json:"port"`
	Proto  string `json:"proto"`
	From   string `json:"from"` // "any", an IP or a CIDR
	Reason string `json:"reason"`
}

var safeReason = regexp.MustCompile(`^[A-Za-z0-9 ._:-]{1,60}$`)

func (p Proposed) Validate() error {
	if p.Port < 1 || p.Port > 65535 {
		return fmt.Errorf("invalid port %d", p.Port)
	}
	if p.Proto != "tcp" && p.Proto != "udp" {
		return fmt.Errorf("protocol must be tcp or udp")
	}
	if p.From != "any" {
		if net.ParseIP(p.From) == nil {
			if _, _, err := net.ParseCIDR(p.From); err != nil {
				return fmt.Errorf("source must be 'any', an IP address or a CIDR")
			}
		}
	}
	if !safeReason.MatchString(p.Reason) {
		return fmt.Errorf("invalid reason text")
	}
	return nil
}

// Comment is the tag stored with the rule.
func (p Proposed) Comment() string { return TagPrefix + " " + p.Reason }

// Describe is shown to the person before anything is applied.
func (p Proposed) Describe() string {
	return fmt.Sprintf("ALLOW IN  source=%s  destination=this server  port=%d  protocol=%s  (%s)",
		p.From, p.Port, strings.ToUpper(p.Proto), p.Comment())
}

func (p Proposed) spec() []string {
	return []string{"from", p.From, "to", "any", "port", strconv.Itoa(p.Port), "proto", p.Proto}
}

// Covered reports whether an existing allow rule already opens this port for this source.
func Covered(st State, p Proposed) bool {
	port := strconv.Itoa(p.Port)
	for _, r := range st.Rules {
		if r.Action != "ALLOW" {
			continue
		}
		to := strings.Fields(r.To)
		if len(to) == 0 {
			continue
		}
		match := to[0] == port || to[0] == port+"/"+p.Proto
		src := strings.EqualFold(r.From, "Anywhere") || strings.EqualFold(r.From, "Anywhere (v6)") || r.From == p.From
		if match && src {
			return true
		}
	}
	return false
}

var ErrUncertain = errors.New("firewall state is uncertain: review it manually first")

// Apply adds one rule. It refuses when the state is uncertain, and never enables UFW.
func Apply(run Runner, p Proposed) error {
	if err := p.Validate(); err != nil {
		return err
	}
	st := Read(run)
	if !st.Installed {
		return errors.New("ufw is not installed")
	}
	if st.Uncertain != "" {
		return fmt.Errorf("%w (%s)", ErrUncertain, st.Uncertain)
	}
	if Covered(st, p) {
		return nil // already allowed: nothing to add, nothing to roll back
	}
	args := append([]string{"allow"}, p.spec()...)
	args = append(args, "comment", p.Comment())
	if out, err := run("ufw", args...); err != nil {
		return fmt.Errorf("ufw allow: %v: %s", err, strings.TrimSpace(out))
	}
	return nil
}

// Remove deletes exactly the rule described by p (used for rollback).
func Remove(run Runner, p Proposed) error {
	if err := p.Validate(); err != nil {
		return err
	}
	args := append([]string{"--force", "delete", "allow"}, p.spec()...)
	if out, err := run("ufw", args...); err != nil {
		return fmt.Errorf("ufw delete: %v: %s", err, strings.TrimSpace(out))
	}
	return nil
}

// ProposePublic returns the rules for public HTTPS access.
func ProposePublic(httpsPort int, from string) []Proposed {
	return []Proposed{{Port: httpsPort, Proto: "tcp", From: from, Reason: "panel https"}}
}

// ProposeDirect returns the rule for direct (non-proxied) access from one source.
func ProposeDirect(port int, from string) ([]Proposed, error) {
	if from == "" {
		return nil, errors.New("direct access needs an explicit allowed source")
	}
	p := Proposed{Port: port, Proto: "tcp", From: from, Reason: "panel direct"}
	return []Proposed{p}, p.Validate()
}
