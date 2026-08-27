package mgmt

import "strings"

func ParseStatusLine(line string) map[string]string {
	fields := strings.Split(line, "\t")
	if len(fields) < 2 {
		return nil
	}
	out := make(map[string]string, len(fields))

	switch fields[0] {
	case "CLIENT_LIST":
		if len(fields) >= 14 {
			out["type"] = "client"
			out["common_name"] = fields[1]
			out["real_addr"] = fields[2]
			out["virtual_addr"] = fields[3]
			out["virtual_ipv6"] = fields[4]
			out["bytes_in"] = fields[5]
			out["bytes_sent"] = fields[6]
			out["connected_since"] = fields[7]
			out["connected_since_ts"] = fields[8]
			out["username"] = fields[9]
			out["client_id"] = fields[10]
			out["peer_id"] = fields[11]
			out["cipher"] = fields[12]
		}
	case "ROUTING_TABLE":
		if len(fields) >= 6 {
			out["type"] = "route"
			out["virtual_addr"] = fields[1]
			out["common_name"] = fields[2]
			out["real_addr"] = fields[3]
			out["last_ref"] = fields[4]
			out["last_ref_ts"] = fields[5]
		}
	case "GLOBAL_STATS":
		if len(fields) >= 3 {
			out["type"] = "global"
			out["name"] = fields[1]
			out["value"] = fields[2]
		}
	case "TITLE":
		out["type"] = "title"
		out["version"] = fields[1]
	case "TIME":
		out["type"] = "time"
		out["human"] = fields[1]
		out["ts"] = fields[2]
	case "HEADER":
		out["type"] = "header"
		out["table"] = fields[1]
	}

	return out
}

func ParseStatusResponse(resp string) []map[string]string {
	var out []map[string]string
	for _, line := range strings.Split(resp, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || line == "END" {
			continue
		}
		p := ParseStatusLine(line)
		if p != nil {
			out = append(out, p)
		}
	}
	return out
}