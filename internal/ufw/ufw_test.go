package ufw

import (
	"errors"
	"strings"
	"testing"
)

const sample = `Status: active

     To                         Action      From
     --                         ------      ----
[ 1] 22/tcp                     ALLOW IN    Anywhere
[ 2] 57890/udp                  ALLOW IN    Anywhere                   # openvpn
[ 3] 8080                       DENY IN     10.0.0.0/8
[ 4] 22/tcp (v6)                ALLOW IN    Anywhere (v6)
`

func TestParseNumbered(t *testing.T) {
	active, rules, ok := ParseNumbered(sample)
	if !ok || !active || len(rules) != 4 {
		t.Fatalf("active=%v ok=%v rules=%d", active, ok, len(rules))
	}
	if rules[1].To != "57890/udp" || rules[1].Comment != "openvpn" || rules[2].Action != "DENY" || rules[2].From != "10.0.0.0/8" {
		t.Errorf("bad rules: %+v", rules)
	}
}

type fake struct {
	calls  []string
	status string
	err    error
}

func (f *fake) run(name string, args ...string) (string, error) {
	cmd := name + " " + strings.Join(args, " ")
	f.calls = append(f.calls, cmd)
	switch {
	case strings.HasPrefix(cmd, "sh -c"):
		return "/usr/sbin/ufw", nil
	case cmd == "ufw status numbered":
		return f.status, f.err
	}
	return "Rule added", nil
}

func TestApplyNeverEnablesAndTagsRule(t *testing.T) {
	f := &fake{status: sample}
	p := Proposed{Port: 443, Proto: "tcp", From: "203.0.113.5", Reason: "panel https"}
	if err := Apply(f.run, p); err != nil {
		t.Fatal(err)
	}
	last := f.calls[len(f.calls)-1]
	if !strings.Contains(last, "allow from 203.0.113.5 to any port 443 proto tcp comment ovpn-panel: panel https") {
		t.Errorf("unexpected command: %s", last)
	}
	for _, c := range f.calls {
		if strings.Contains(c, "enable") || strings.Contains(c, "default") || strings.Contains(c, "reset") {
			t.Errorf("forbidden command run: %s", c)
		}
	}
}

func TestApplySkipsWhenAlreadyCoveredAndPausesWhenUncertain(t *testing.T) {
	f := &fake{status: sample}
	if err := Apply(f.run, Proposed{Port: 22, Proto: "tcp", From: "any", Reason: "x"}); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(f.calls[len(f.calls)-1], "allow") {
		t.Error("an already-open port must not be added again")
	}

	u := &fake{err: errors.New("exit 1"), status: "ERROR: You need to be root"}
	err := Apply(u.run, Proposed{Port: 443, Proto: "tcp", From: "any", Reason: "x"})
	if !errors.Is(err, ErrUncertain) {
		t.Fatalf("want ErrUncertain, got %v", err)
	}
}

func TestValidateRejectsInjection(t *testing.T) {
	bad := []Proposed{
		{Port: 0, Proto: "tcp", From: "any", Reason: "x"},
		{Port: 443, Proto: "icmp", From: "any", Reason: "x"},
		{Port: 443, Proto: "tcp", From: "1.2.3.4; rm -rf /", Reason: "x"},
		{Port: 443, Proto: "tcp", From: "any", Reason: "x'; reboot"},
	}
	for _, p := range bad {
		if p.Validate() == nil {
			t.Errorf("should be rejected: %+v", p)
		}
	}
	if _, err := ProposeDirect(8080, ""); err == nil {
		t.Error("direct access must require a source")
	}
}
