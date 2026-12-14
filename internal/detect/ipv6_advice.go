package detect

import (
	"regexp"
	"strings"
)

// IPv6 policies a person can choose in the panel.
const (
	IPv6PolicyAuto   = "auto"   // block when the host has no IPv6 uplink, otherwise tunnel
	IPv6PolicyTunnel = "tunnel" // carry clients' IPv6 traffic through the VPN
	IPv6PolicyBlock  = "block"  // stop clients' IPv6 traffic (no IPv6 through or around the VPN)
)

// defaultULA is the private IPv6 subnet suggested for the tunnel when none is configured.
const defaultULA = "fd42:42:42:42::/112"

// Advice is a set of lines to paste somewhere. The panel never applies them itself: it does
// not edit OpenVPN's config or restart the service.
type Advice struct {
	Title string   `json:"title"`
	Where string   `json:"where"` // a file path, or "shell"
	Lines []string `json:"lines"`
	Note  string   `json:"note,omitempty"`
}

var ifaceRe = regexp.MustCompile(`^[A-Za-z0-9_.:-]{1,15}$`)

// ResolvePolicy turns "auto" (or an empty/unknown value) into tunnel or block.
func ResolvePolicy(policy string, v6 IPv6Info) string {
	switch policy {
	case IPv6PolicyTunnel, IPv6PolicyBlock:
		return policy
	}
	// Without a usable public IPv6 uplink the tunnel has nowhere to send IPv6.
	if v6.GlobalAddr.Confirmed && v6.GlobalAddr.Value == "" {
		return IPv6PolicyBlock
	}
	if strings.Contains(v6.GlobalAddr.Note, "no IPv6 default route") {
		return IPv6PolicyBlock
	}
	return IPv6PolicyTunnel
}

// IPv6Advice lists what to change to reach the chosen policy. It is empty when the server is
// already in the wanted state. Everything is derived from what detection found.
func IPv6Advice(v6 IPv6Info, confPath, policy string) []Advice {
	var out []Advice
	if v6.State.Value == IPv6Unknown || v6.State.Value == "" {
		return nil
	}
	policy = ResolvePolicy(policy, v6)
	conf := confPath
	if conf == "" {
		conf = "server.conf"
	}
	subnet := v6.ServerSubnet.Value
	if subnet == "" {
		subnet = defaultULA
	}
	hasRouting := v6.ClientRouting.Value != ""

	switch policy {
	case IPv6PolicyBlock:
		if v6.State.Value == IPv6Blocked {
			break
		}
		var lines []string
		if v6.ServerSubnet.Value == "" {
			lines = append(lines, "server-ipv6 "+subnet)
		}
		if !hasRouting {
			lines = append(lines, `push "route-ipv6 2000::/3"`)
		}
		lines = append(lines, `push "block-ipv6"`)
		out = append(out, Advice{
			Title: "Stop clients' IPv6 traffic",
			Where: conf,
			Lines: lines,
			Note:  "Needs OpenVPN 2.5 or newer on the server and clients, and an OpenVPN restart. Check on a connected client that IPv6 no longer works (for example `curl -6 https://api64.ipify.org` must fail), and that your home IPv6 address does not appear.",
		})

	default: // tunnel
		var lines []string
		if v6.ServerSubnet.Value == "" {
			lines = append(lines, "server-ipv6 "+subnet)
		}
		if !hasRouting {
			lines = append(lines, `push "route-ipv6 2000::/3"`)
		}
		if len(lines) > 0 {
			out = append(out, Advice{
				Title: "Carry clients' IPv6 traffic through the VPN",
				Where: conf,
				Lines: lines,
				Note:  "Restart OpenVPN afterwards.",
			})
		}
		if v6.DNS6.Value == "" {
			out = append(out, Advice{
				Title: "Push an IPv6 DNS server (optional)",
				Where: conf,
				Lines: []string{`push "dhcp-option DNS6 2606:4700:4700::1111"`, `push "dhcp-option DNS6 2606:4700:4700::1001"`},
				Note:  "Stops Windows clients from asking a DNS server on their own network over IPv6. These are Cloudflare's resolvers; use your own if you prefer.",
			})
		}

		// With no server-ipv6 yet, the suggested private subnet will need NAT too.
		needNAT := v6.NAT66.Value == "missing" || v6.ServerSubnet.Value == ""
		if !isGlobalV6(subnet) && (needNAT || v6.Forwarding.Value == "disabled") {
			var sh []string
			if v6.Forwarding.Value == "disabled" {
				sh = append(sh,
					"sudo sysctl -w net.ipv6.conf.all.forwarding=1",
					`echo "net.ipv6.conf.all.forwarding=1" | sudo tee /etc/sysctl.d/99-openvpn-ipv6.conf`)
			}
			if needNAT {
				iface := v6.EgressIf
				if !ifaceRe.MatchString(iface) {
					iface = "<uplink-interface>"
				}
				sh = append(sh,
					"sudo ip6tables -t nat -C POSTROUTING -s "+subnet+" -o "+iface+" -j MASQUERADE 2>/dev/null || sudo ip6tables -t nat -A POSTROUTING -s "+subnet+" -o "+iface+" -j MASQUERADE",
					"sudo ip6tables -C FORWARD -i tun0 -o "+iface+" -j ACCEPT 2>/dev/null || sudo ip6tables -A FORWARD -i tun0 -o "+iface+" -j ACCEPT",
					"sudo ip6tables -C FORWARD -i "+iface+" -o tun0 -m state --state RELATED,ESTABLISHED -j ACCEPT 2>/dev/null || sudo ip6tables -A FORWARD -i "+iface+" -o tun0 -m state --state RELATED,ESTABLISHED -j ACCEPT")
			}
			out = append(out, Advice{
				Title: "Let the host forward and NAT the tunnel's IPv6",
				Where: "shell",
				Lines: sh,
				Note:  "These rules are lost on reboot unless something re-applies them (netfilter-persistent, or the script your OpenVPN setup already uses). The checks (-C) make them safe to run twice.",
			})
		}
	}

	if v6.RedirectPushes > 1 {
		repl := `push "redirect-gateway def1 bypass-dhcp"`
		if policy == IPv6PolicyTunnel {
			repl = `push "redirect-gateway def1 ipv6 bypass-dhcp"`
		}
		out = append(out, Advice{
			Title: "Merge the redirect-gateway lines into one",
			Where: conf,
			Lines: []string{repl},
			Note:  "The config pushes redirect-gateway more than once. Depending on the client version a later line can replace the flags of an earlier one, so keep a single line and delete the others.",
		})
	}
	return out
}
