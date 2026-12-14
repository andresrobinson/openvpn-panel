package detect

import (
	"strings"
	"testing"
)

// vps1IPv6Conf is the IPv6 part of the real server's config.
const vps1IPv6Conf = `port 57890
proto udp6
dev tun
push "dhcp-option DNS 94.140.14.14"
push "dhcp-option DNS 94.140.15.15"
push "redirect-gateway def1 bypass-dhcp"
server-ipv6 fd42:42:42:42::/112
tun-ipv6
push tun-ipv6
push "route-ipv6 2000::/3"
push "redirect-gateway ipv6"
`

const ipAddrOut = `2: ens3: <BROADCAST,MULTICAST,UP,LOWER_UP> mtu 1500 state UP qlen 1000
    inet6 2607:5300:201:3100::9187/56 scope global
       valid_lft forever preferred_lft forever
237: tun0: <POINTOPOINT,MULTICAST,NOARP,UP,LOWER_UP> mtu 1500 state UNKNOWN qlen 500
    inet6 fd42:42:42:42::1/112 scope global
       valid_lft forever preferred_lft forever
`

func ipv6Run(extra map[string]string) Runner {
	m := map[string]string{
		"ip -6 addr show scope global": ipAddrOut,
		"ip -6 route show default":     "default via 2607:5300:201:3100::1 dev ens3 proto static metric 1024\n",
		"ip6tables -t nat -S POSTROUTING": "-P POSTROUTING ACCEPT\n" +
			"-A POSTROUTING -s fd42:42:42:42::/112 -o ens3 -j MASQUERADE\n",
	}
	for k, v := range extra {
		m[k] = v
	}
	return fakeRun(m)
}

func ipv6Tree(t *testing.T, conf, forwarding, disabled string) string {
	root := t.TempDir()
	write(t, root, "/etc/openvpn/server.conf", conf)
	write(t, root, "/proc/sys/net/ipv6/conf/all/forwarding", forwarding)
	write(t, root, "/proc/sys/net/ipv6/conf/all/disable_ipv6", disabled)
	return root
}

func hasWarning(r Report, sub string) bool {
	for _, w := range r.Warnings {
		if strings.Contains(w, sub) {
			return true
		}
	}
	return false
}

func TestIPv6TunneledVPS1(t *testing.T) {
	root := ipv6Tree(t, vps1IPv6Conf, "1\n", "0\n")
	r := Run(Options{Root: root, Run: ipv6Run(nil)})
	v := r.IPv6

	if v.State.Value != IPv6Tunneled || !v.State.Confirmed {
		t.Fatalf("state: %+v", v.State)
	}
	if v.ServerSubnet.Value != "fd42:42:42:42::/112" {
		t.Errorf("subnet: %+v", v.ServerSubnet)
	}
	if !strings.Contains(v.ClientRouting.Value, "route-ipv6 2000::/3") || !strings.Contains(v.ClientRouting.Value, "redirect-gateway ipv6") {
		t.Errorf("routing: %+v", v.ClientRouting)
	}
	if v.ClientBlock.Value != "" {
		t.Errorf("block: %+v", v.ClientBlock)
	}
	if v.DNS6.Value != "" {
		t.Errorf("no DNS6 is pushed: %+v", v.DNS6)
	}
	if !strings.Contains(v.Listener.Note, "IPv6") || v.Listener.Value != "udp6" {
		t.Errorf("listener: %+v", v.Listener)
	}
	if v.Forwarding.Value != "enabled" || v.Disabled.Value != "no" {
		t.Errorf("sysctl: %+v %+v", v.Forwarding, v.Disabled)
	}
	if v.GlobalAddr.Value != "2607:5300:201:3100::9187/56" {
		t.Errorf("global addr must skip the ULA tun0 address: %+v", v.GlobalAddr)
	}
	if v.NAT66.Value != "present" {
		t.Errorf("nat66: %+v", v.NAT66)
	}
	if hasWarning(r, "IPv6") {
		t.Errorf("a healthy setup must not warn: %v", r.Warnings)
	}
}

func TestIPv6NATFoundViaNftWhenIp6tablesMissing(t *testing.T) {
	root := ipv6Tree(t, vps1IPv6Conf, "1", "0")
	r := Run(Options{Root: root, Run: fakeRun(map[string]string{
		"ip -6 addr show scope global": ipAddrOut,
		"ip -6 route show default":     "default via fe80::1 dev ens3\n",
		"nft list ruleset": "table ip6 nat {\n  chain POSTROUTING {\n" +
			"    oifname \"ens3\" ip6 saddr fd42:42:42:42::/112 counter packets 5 bytes 9 xt target \"MASQUERADE\"\n  }\n}\n",
	})})
	if r.IPv6.NAT66.Value != "present" || r.IPv6.State.Value != IPv6Tunneled {
		t.Errorf("nft fallback: %+v / %+v", r.IPv6.NAT66, r.IPv6.State)
	}
}

func TestIPv6MissingNATWarns(t *testing.T) {
	root := ipv6Tree(t, vps1IPv6Conf, "1", "0")
	r := Run(Options{Root: root, Run: ipv6Run(map[string]string{
		"ip6tables -t nat -S POSTROUTING": "-P POSTROUTING ACCEPT\n",
		"nft list ruleset":                "table inet filter {\n}\n",
	})})
	if r.IPv6.State.Value != IPv6Incomplete || r.IPv6.NAT66.Value != "missing" {
		t.Fatalf("state/nat: %+v / %+v", r.IPv6.State, r.IPv6.NAT66)
	}
	if !hasWarning(r, "NAT66") {
		t.Errorf("expected NAT66 warning: %v", r.Warnings)
	}
}

func TestIPv6ForwardingOffWarns(t *testing.T) {
	root := ipv6Tree(t, vps1IPv6Conf, "0", "0")
	r := Run(Options{Root: root, Run: ipv6Run(nil)})
	if r.IPv6.State.Value != IPv6Incomplete || !hasWarning(r, "forwarding is off") {
		t.Errorf("state %+v warnings %v", r.IPv6.State, r.Warnings)
	}
}

func TestIPv6NoUplinkWarns(t *testing.T) {
	root := ipv6Tree(t, vps1IPv6Conf, "1", "0")
	r := Run(Options{Root: root, Run: ipv6Run(map[string]string{
		"ip -6 addr show scope global": "237: tun0: <UP>\n    inet6 fd42:42:42:42::1/112 scope global\n",
		"ip -6 route show default":     "",
	})})
	if r.IPv6.State.Value != IPv6Incomplete || !hasWarning(r, "no usable public IPv6") {
		t.Errorf("state %+v warnings %v", r.IPv6.State, r.Warnings)
	}
}

func TestIPv6LeakRiskWhenNothingConfigured(t *testing.T) {
	conf := "port 1194\nproto udp\nserver 10.8.0.0 255.255.255.0\npush \"redirect-gateway def1\"\n"
	root := ipv6Tree(t, conf, "0", "0")
	r := Run(Options{Root: root, Run: ipv6Run(nil)})
	if r.IPv6.State.Value != IPv6LeakRisk || !hasWarning(r, "IPv6 leak risk") {
		t.Errorf("state %+v warnings %v", r.IPv6.State, r.Warnings)
	}
	if r.IPv6.Listener.Note != "listens on IPv4 only" {
		t.Errorf("listener: %+v", r.IPv6.Listener)
	}
}

func TestIPv6BlockedIsSafe(t *testing.T) {
	conf := "proto udp\nserver 10.8.0.0 255.255.255.0\npush \"block-ipv6\"\n"
	root := ipv6Tree(t, conf, "0", "0")
	r := Run(Options{Root: root, Run: ipv6Run(nil)})
	if r.IPv6.State.Value != IPv6Blocked || hasWarning(r, "IPv6") {
		t.Errorf("state %+v warnings %v", r.IPv6.State, r.Warnings)
	}
}

func TestIPv6SubnetWithoutClientRoutesWarns(t *testing.T) {
	conf := "proto udp6\nserver-ipv6 fd42:42:42:42::/112\n"
	root := ipv6Tree(t, conf, "1", "0")
	r := Run(Options{Root: root, Run: ipv6Run(nil)})
	if r.IPv6.State.Value != IPv6Incomplete || !hasWarning(r, "no route-ipv6") {
		t.Errorf("state %+v warnings %v", r.IPv6.State, r.Warnings)
	}
}

func TestIPv6UnverifiableHostIsNotAFailure(t *testing.T) {
	// Not root: no firewall access and no /proc files in the tree. The config still tunnels IPv6,
	// so the state is tunneled but unconfirmed, and no host warnings are invented.
	root := t.TempDir()
	write(t, root, "/etc/openvpn/server.conf", vps1IPv6Conf)
	r := Run(Options{Root: root, Run: fakeRun(nil)})
	if r.IPv6.State.Value != IPv6Tunneled || r.IPv6.State.Confirmed {
		t.Errorf("state: %+v", r.IPv6.State)
	}
	if hasWarning(r, "IPv6") {
		t.Errorf("unverifiable must not warn: %v", r.Warnings)
	}
	found := false
	for _, u := range r.Unconfirmed {
		if u == "IPv6 host readiness" {
			found = true
		}
	}
	if !found {
		t.Errorf("expected IPv6 host readiness in unconfirmed: %v", r.Unconfirmed)
	}
}

func TestIPv6DNS6AndGlobalPrefixNeedsNoNAT(t *testing.T) {
	conf := "proto udp6\nserver-ipv6 2001:db8:1::/64\n" +
		"push \"route-ipv6 2000::/3\"\npush \"dhcp-option DNS6 2606:4700:4700::1111\"\n"
	root := ipv6Tree(t, conf, "1", "0")
	r := Run(Options{Root: root, Run: ipv6Run(map[string]string{"ip6tables -t nat -S POSTROUTING": "-P POSTROUTING ACCEPT\n"})})
	if r.IPv6.NAT66.Value != "not needed" || r.IPv6.State.Value != IPv6Tunneled {
		t.Errorf("nat/state: %+v / %+v", r.IPv6.NAT66, r.IPv6.State)
	}
	if !strings.Contains(r.IPv6.DNS6.Value, "2606:4700:4700::1111") {
		t.Errorf("dns6: %+v", r.IPv6.DNS6)
	}
}

func TestParseAllDirectivesKeepsRepeatedPushes(t *testing.T) {
	ds := parseAllDirectives("push \"a 1\"\n# push \"skip\"\n; push \"skip\"\nPush   \"b   2\"\npush c\n")
	got := pushed(ds)
	want := []string{"a 1", "b 2", "c"}
	if len(got) != len(want) {
		t.Fatalf("got %v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("push %d: %q want %q", i, got[i], want[i])
		}
	}
}
