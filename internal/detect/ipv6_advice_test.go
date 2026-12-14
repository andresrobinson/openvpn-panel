package detect

import (
	"strings"
	"testing"
)

func adviceText(a []Advice) string {
	var b strings.Builder
	for _, x := range a {
		b.WriteString(x.Title + "\n" + x.Where + "\n" + strings.Join(x.Lines, "\n") + "\n")
	}
	return b.String()
}

func findAdvice(a []Advice, titleSub string) *Advice {
	for i := range a {
		if strings.Contains(a[i].Title, titleSub) {
			return &a[i]
		}
	}
	return nil
}

func TestAdviceForWorkingVPS1OnlySuggestsTidyUps(t *testing.T) {
	root := ipv6Tree(t, vps1IPv6Conf, "1\n", "0\n")
	r := Run(Options{Root: root, Run: ipv6Run(nil)})
	a := IPv6Advice(r.IPv6, r.Config.Path, "auto")

	if findAdvice(a, "Carry clients") != nil || findAdvice(a, "forward and NAT") != nil || findAdvice(a, "Stop clients") != nil {
		t.Errorf("a working setup needs no fix: %s", adviceText(a))
	}
	merge := findAdvice(a, "Merge the redirect-gateway")
	if merge == nil || merge.Lines[0] != `push "redirect-gateway def1 ipv6 bypass-dhcp"` {
		t.Errorf("merge advice: %+v", merge)
	}
	if findAdvice(a, "IPv6 DNS") == nil {
		t.Errorf("DNS6 suggestion missing: %s", adviceText(a))
	}
}

func TestAdviceLeakRiskAutoTunnelsWhenHostHasUplink(t *testing.T) {
	conf := "port 1194\nproto udp\nserver 10.8.0.0 255.255.255.0\npush \"redirect-gateway def1\"\n"
	root := ipv6Tree(t, conf, "0\n", "0\n")
	r := Run(Options{Root: root, Run: ipv6Run(map[string]string{
		"ip6tables -t nat -S POSTROUTING": "-P POSTROUTING ACCEPT\n",
		"nft list ruleset":                "",
	})})
	if r.IPv6.State.Value != IPv6LeakRisk || r.IPv6.EgressIf != "ens3" {
		t.Fatalf("state %+v egress %q", r.IPv6.State, r.IPv6.EgressIf)
	}
	a := IPv6Advice(r.IPv6, r.Config.Path, "auto")
	c := findAdvice(a, "Carry clients")
	if c == nil || !strings.Contains(strings.Join(c.Lines, "\n"), "server-ipv6 fd42:42:42:42::/112") ||
		!strings.Contains(strings.Join(c.Lines, "\n"), `push "route-ipv6 2000::/3"`) {
		t.Fatalf("config advice: %s", adviceText(a))
	}
	sh := findAdvice(a, "forward and NAT")
	if sh == nil {
		t.Fatalf("host advice missing: %s", adviceText(a))
	}
	txt := strings.Join(sh.Lines, "\n")
	if !strings.Contains(txt, "net.ipv6.conf.all.forwarding=1") || !strings.Contains(txt, "-o ens3 -j MASQUERADE") || !strings.Contains(txt, "-C POSTROUTING") {
		t.Errorf("host lines: %s", txt)
	}
}

func TestAdviceBlockPolicyUsesBlockIPv6(t *testing.T) {
	conf := "proto udp\nserver 10.8.0.0 255.255.255.0\n"
	root := ipv6Tree(t, conf, "0\n", "0\n")
	r := Run(Options{Root: root, Run: ipv6Run(nil)})
	a := IPv6Advice(r.IPv6, r.Config.Path, "block")
	b := findAdvice(a, "Stop clients")
	if b == nil || !strings.Contains(strings.Join(b.Lines, "\n"), `push "block-ipv6"`) {
		t.Fatalf("block advice: %s", adviceText(a))
	}
	if findAdvice(a, "forward and NAT") != nil {
		t.Errorf("blocking needs no NAT: %s", adviceText(a))
	}
}

func TestAdviceAutoBlocksWhenHostHasNoIPv6Uplink(t *testing.T) {
	root := ipv6Tree(t, vps1IPv6Conf, "1\n", "0\n")
	r := Run(Options{Root: root, Run: ipv6Run(map[string]string{
		"ip -6 addr show scope global": "237: tun0: <UP>\n    inet6 fd42:42:42:42::1/112 scope global\n",
		"ip -6 route show default":     "",
	})})
	if got := ResolvePolicy("auto", r.IPv6); got != IPv6PolicyBlock {
		t.Errorf("auto should block without an uplink, got %s", got)
	}
	if findAdvice(IPv6Advice(r.IPv6, r.Config.Path, "auto"), "Stop clients") == nil {
		t.Error("expected block advice")
	}
}

func TestAdviceNothingWhenAlreadyBlocked(t *testing.T) {
	conf := "proto udp\nserver 10.8.0.0 255.255.255.0\npush \"block-ipv6\"\n"
	root := ipv6Tree(t, conf, "0\n", "0\n")
	r := Run(Options{Root: root, Run: ipv6Run(nil)})
	if a := IPv6Advice(r.IPv6, r.Config.Path, "block"); len(a) != 0 {
		t.Errorf("already blocked: %s", adviceText(a))
	}
}

func TestAdviceUnknownStateGivesNothing(t *testing.T) {
	if a := IPv6Advice(IPv6Info{}, "", "tunnel"); a != nil {
		t.Errorf("got %v", a)
	}
}
