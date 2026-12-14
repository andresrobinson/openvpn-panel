package detect

import (
	"bufio"
	"strings"
)

// IPv6 states reported in IPv6Info.State.
const (
	IPv6Tunneled   = "tunneled"   // IPv6 is carried through the VPN and the host is ready for it
	IPv6Incomplete = "incomplete" // IPv6 is configured but something needed on the server or host is missing
	IPv6Blocked    = "blocked"    // clients are told to drop IPv6 (block-ipv6)
	IPv6LeakRisk   = "leak-risk"  // IPv6 is neither tunneled nor blocked: dual-stack clients bypass the VPN
	IPv6Unknown    = "unknown"    // no readable config
)

// IPv6Info describes how (and whether) the server handles IPv6.
type IPv6Info struct {
	State Item `json:"state"`

	// From the OpenVPN config.
	ServerSubnet  Item `json:"server_subnet"`  // server-ipv6
	ClientRouting Item `json:"client_routing"` // pushed route-ipv6 / redirect-gateway ipv6
	ClientBlock   Item `json:"client_block"`   // pushed block-ipv6
	DNS6          Item `json:"dns6"`           // pushed dhcp-option DNS6 (or dns server with an IPv6 address)
	Listener      Item `json:"listener"`       // proto *6

	// From the host.
	Forwarding Item `json:"forwarding"`  // net.ipv6.conf.all.forwarding
	Disabled   Item `json:"disabled"`    // net.ipv6.conf.all.disable_ipv6
	GlobalAddr Item `json:"global_addr"` // a public IPv6 address and default route
	NAT66      Item `json:"nat66"`       // masquerade/SNAT of the tunnel subnet

	EgressIf       string   `json:"egress_if,omitempty"` // interface of the IPv6 default route
	RedirectPushes int      `json:"redirect_pushes"`     // how many redirect-gateway lines are pushed
	Problems       []string `json:"problems"`            // human-readable findings (also in Report.Warnings)
}

// directive is one config line, with the name lowercased and quotes stripped from the value.
type directive struct{ name, value string }

// parseAllDirectives returns every directive in order. Unlike parseConfig it keeps repeated
// directives, which matters for push, route and similar options.
func parseAllDirectives(data string) []directive {
	var out []directive
	sc := bufio.NewScanner(strings.NewReader(data))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || line[0] == '#' || line[0] == ';' || line[0] == '<' {
			continue
		}
		name, rest, _ := strings.Cut(line, " ")
		if t := strings.IndexByte(name, '\t'); t >= 0 {
			name, rest = name[:t], name[t+1:]+" "+rest
		}
		out = append(out, directive{strings.ToLower(name), strings.TrimSpace(unquote(rest))})
	}
	return out
}

// pushed returns the lowercased, whitespace-normalised value of every "push" directive.
func pushed(ds []directive) []string {
	var out []string
	for _, d := range ds {
		if d.name == "push" {
			out = append(out, strings.ToLower(strings.Join(strings.Fields(unquote(d.value)), " ")))
		}
	}
	return out
}

func hasWord(fields []string, w string) bool {
	for _, f := range fields {
		if f == w {
			return true
		}
	}
	return false
}

// isGlobalV6 reports whether addr is in the global unicast range 2000::/3.
func isGlobalV6(addr string) bool {
	return len(addr) > 0 && (addr[0] == '2' || addr[0] == '3')
}

func detectIPv6(o *Options, r *Report) {
	if r.Config.Path == "" {
		r.IPv6.State = Item{Value: IPv6Unknown, Note: "no readable OpenVPN config"}
		return
	}
	data, err := o.read(r.Config.Path)
	if err != nil {
		r.IPv6.State = Item{Value: IPv6Unknown, Note: "config not readable: " + err.Error()}
		return
	}
	src := r.Config.Path
	v6 := &r.IPv6
	ds := parseAllDirectives(data)

	var subnet, proto string
	for _, d := range ds {
		switch d.name {
		case "server-ipv6":
			if subnet == "" {
				subnet = strings.Fields(d.value + " ")[0]
			}
		case "proto":
			if proto == "" {
				proto = strings.ToLower(d.value)
			}
		}
	}

	if subnet != "" {
		v6.ServerSubnet = Item{Value: subnet, Source: src, Confirmed: true}
	} else {
		v6.ServerSubnet = Item{Source: src, Confirmed: true, Note: "no server-ipv6: the tunnel has no IPv6 addresses"}
	}

	if strings.Contains(proto, "6") {
		v6.Listener = Item{Value: proto, Source: src, Confirmed: true, Note: "listens on IPv6 (normally dual-stack)"}
	} else {
		v6.Listener = Item{Value: proto, Source: src, Confirmed: true, Note: "listens on IPv4 only"}
	}

	var routing, block, dns6 []string
	for _, p := range pushed(ds) {
		f := strings.Fields(p)
		if len(f) == 0 {
			continue
		}
		switch {
		case f[0] == "route-ipv6":
			routing = append(routing, p)
		case f[0] == "redirect-gateway":
			v6.RedirectPushes++
			if hasWord(f, "ipv6") {
				routing = append(routing, p)
			}
		case f[0] == "block-ipv6":
			block = append(block, p)
		case f[0] == "dhcp-option" && len(f) > 1 && f[1] == "dns6":
			dns6 = append(dns6, p)
		case f[0] == "dns" && strings.Contains(p, ":") && strings.Contains(p, "address"):
			dns6 = append(dns6, p)
		}
	}
	v6.ClientRouting = pushItem(routing, src, "no route-ipv6 or redirect-gateway ipv6 is pushed")
	v6.ClientBlock = pushItem(block, src, "block-ipv6 is not pushed")
	v6.DNS6 = pushItem(dns6, src, "no IPv6 DNS server is pushed")

	detectIPv6Host(o, v6, subnet)

	switch {
	case subnet == "" && len(block) > 0:
		v6.State = Item{Value: IPv6Blocked, Source: src, Confirmed: true, Note: "clients are told to drop IPv6"}
	case subnet == "" && len(routing) == 0:
		v6.State = Item{Value: IPv6LeakRisk, Source: src, Confirmed: true,
			Note: "IPv6 is not tunneled and not blocked: clients with IPv6 connectivity bypass the VPN for IPv6"}
	case len(routing) == 0:
		v6.State = Item{Value: IPv6Incomplete, Source: src, Confirmed: true,
			Note: "server-ipv6 is set but clients are not told to route IPv6 through the tunnel"}
	case hostBroken(v6):
		v6.State = Item{Value: IPv6Incomplete, Source: src, Confirmed: true,
			Note: "IPv6 is tunneled but the host cannot forward it (see forwarding, global_addr and nat66)"}
	case !hostConfirmed(v6):
		v6.State = Item{Value: IPv6Tunneled, Source: src, Confirmed: false,
			Note: "config tunnels IPv6; host readiness could not be fully verified (root may be required)"}
	default:
		v6.State = Item{Value: IPv6Tunneled, Source: src, Confirmed: true}
	}
	v6.Problems = ipv6Warnings(v6)
}

func pushItem(matches []string, src, missing string) Item {
	if len(matches) == 0 {
		return Item{Source: src, Confirmed: true, Note: missing}
	}
	return Item{Value: strings.Join(matches, "; "), Source: src, Confirmed: true}
}

// detectIPv6Host inspects the host's ability to forward IPv6. It only matters when the
// config tunnels IPv6, but the facts are always recorded.
func detectIPv6Host(o *Options, v6 *IPv6Info, subnet string) {
	v6.Forwarding = procFlag(o, "/proc/sys/net/ipv6/conf/all/forwarding", "1", "enabled", "disabled")
	v6.Disabled = procFlag(o, "/proc/sys/net/ipv6/conf/all/disable_ipv6", "1", "yes", "no")

	// Global address and default route.
	addrOut, addrErr := o.run("ip", "-6", "addr", "show", "scope", "global")
	routeOut, routeErr := o.run("ip", "-6", "route", "show", "default")
	if addrErr != nil || routeErr != nil {
		v6.GlobalAddr = Item{Note: "could not run ip -6 addr/route"}
	} else {
		var global string
		for _, line := range strings.Split(addrOut, "\n") {
			f := strings.Fields(line)
			if len(f) >= 2 && f[0] == "inet6" && isGlobalV6(f[1]) {
				global = f[1]
				break
			}
		}
		hasRoute := strings.TrimSpace(routeOut) != ""
		if rf := strings.Fields(routeOut); hasRoute {
			for i, w := range rf {
				if w == "dev" && i+1 < len(rf) {
					v6.EgressIf = rf[i+1]
					break
				}
			}
		}
		switch {
		case global != "" && hasRoute:
			v6.GlobalAddr = Item{Value: global, Source: "ip -6 addr/route", Confirmed: true}
		case global == "":
			v6.GlobalAddr = Item{Source: "ip -6 addr", Confirmed: true, Note: "the host has no public IPv6 address"}
		default:
			v6.GlobalAddr = Item{Value: global, Source: "ip -6 route", Confirmed: true, Note: "public address but no IPv6 default route"}
		}
	}

	v6.NAT66 = detectNAT66(o, subnet)
}

// procFlag reads a 0/1 sysctl file. on is the value that maps to yes.
func procFlag(o *Options, p, on, yes, no string) Item {
	b, err := o.read(p)
	if err != nil {
		return Item{Note: "could not read " + p}
	}
	v := no
	if strings.TrimSpace(b) == on {
		v = yes
	}
	return Item{Value: v, Source: p, Confirmed: true}
}

// detectNAT66 looks for a masquerade/SNAT rule covering the tunnel's IPv6 subnet.
func detectNAT66(o *Options, subnet string) Item {
	if subnet == "" {
		return Item{Confirmed: true, Note: "not applicable: no server-ipv6"}
	}
	// A publicly routable tunnel prefix does not need NAT.
	if isGlobalV6(subnet) {
		return Item{Value: "not needed", Confirmed: true, Note: "server-ipv6 uses a global prefix; it must be routed to this host"}
	}
	want := strings.ToLower(subnet)
	ranOK := false

	if out, err := o.run("ip6tables", "-t", "nat", "-S", "POSTROUTING"); err == nil {
		ranOK = true
		if natMatch(out, want) {
			return Item{Value: "present", Source: "ip6tables -t nat -S POSTROUTING", Confirmed: true}
		}
	}
	if out, err := o.run("nft", "list", "ruleset"); err == nil {
		ranOK = true
		if natMatch(out, want) {
			return Item{Value: "present", Source: "nft list ruleset", Confirmed: true}
		}
	}
	if !ranOK {
		return Item{Note: "could not read firewall rules (root is required)"}
	}
	return Item{Value: "missing", Confirmed: true,
		Note: "no masquerade/SNAT rule for " + subnet + ": client IPv6 traffic will be dropped"}
}

// natMatch finds a line that mentions the subnet and a source-NAT action.
func natMatch(rules, subnet string) bool {
	for _, line := range strings.Split(rules, "\n") {
		l := strings.ToLower(line)
		if !strings.Contains(l, subnet) {
			continue
		}
		if strings.Contains(l, "masquerade") || strings.Contains(l, "snat") {
			return true
		}
	}
	return false
}

// hostBroken is true only when a host check ran and confirmed a problem.
func hostBroken(v6 *IPv6Info) bool {
	if v6.Forwarding.Confirmed && v6.Forwarding.Value != "enabled" {
		return true
	}
	if v6.Disabled.Confirmed && v6.Disabled.Value == "yes" {
		return true
	}
	if v6.GlobalAddr.Confirmed && v6.GlobalAddr.Value == "" {
		return true
	}
	if v6.GlobalAddr.Confirmed && strings.Contains(v6.GlobalAddr.Note, "no IPv6 default route") {
		return true
	}
	return v6.NAT66.Confirmed && v6.NAT66.Value == "missing"
}

func hostConfirmed(v6 *IPv6Info) bool {
	return v6.Forwarding.Confirmed && v6.Disabled.Confirmed && v6.GlobalAddr.Confirmed && v6.NAT66.Confirmed
}

// ipv6Warnings turns the findings into messages for Report.Warnings.
func ipv6Warnings(v6 *IPv6Info) []string {
	var w []string
	switch v6.State.Value {
	case IPv6LeakRisk:
		w = append(w, "IPv6 leak risk: the VPN neither tunnels nor blocks IPv6, so clients with IPv6 connectivity bypass it. Push block-ipv6 or enable server-ipv6 with route-ipv6 2000::/3.")
	case IPv6Incomplete:
		if v6.ClientRouting.Value == "" && v6.ServerSubnet.Value != "" {
			w = append(w, "server-ipv6 is set but no route-ipv6 / redirect-gateway ipv6 is pushed: clients keep sending IPv6 outside the tunnel.")
		}
		if v6.Forwarding.Confirmed && v6.Forwarding.Value != "enabled" {
			w = append(w, "IPv6 forwarding is off on the host (net.ipv6.conf.all.forwarding=0): tunneled IPv6 traffic is dropped.")
		}
		if v6.Disabled.Confirmed && v6.Disabled.Value == "yes" {
			w = append(w, "IPv6 is disabled on the host (disable_ipv6=1) but the VPN tunnels IPv6.")
		}
		if v6.GlobalAddr.Confirmed && v6.GlobalAddr.Value == "" || strings.Contains(v6.GlobalAddr.Note, "no IPv6 default route") {
			w = append(w, "The host has no usable public IPv6 connectivity: tunneled IPv6 has nowhere to go. Use block-ipv6 instead.")
		}
		if v6.NAT66.Confirmed && v6.NAT66.Value == "missing" {
			w = append(w, "No NAT66 (masquerade) rule for the tunnel's IPv6 subnet: client IPv6 traffic is dropped, which makes connections slow while clients fall back to IPv4.")
		}
	}
	return w
}
