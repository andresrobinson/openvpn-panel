package pki

import "bytes"

type OvpnConfig struct {
	ServerHost string
	ServerPort int
	Protocol   string
	CACertPEM  string
	ClientCert string
	ClientKey  string
	Username   string
	Password   string
}

func (p *PKI) GenerateOvpn(c OvpnConfig) []byte {
	var buf bytes.Buffer

	buf.WriteString("client\n")
	buf.WriteString("dev tun\n")
	buf.WriteString("proto ")
	if c.Protocol == "" {
		buf.WriteString("udp")
	} else {
		buf.WriteString(c.Protocol)
	}
	buf.WriteString("\n")

	host := c.ServerHost
	if host == "" {
		host = "localhost"
	}
	port := c.ServerPort
	if port == 0 {
		port = 1194
	}
	buf.WriteString("remote ")
	buf.WriteString(host)
	buf.WriteString(" ")
	buf.WriteString(itob(port))
	buf.WriteString("\n")

	buf.WriteString(`resolv-retry infinite
nobind
persist-key
persist-tun
remote-cert-tls server
cipher AES-256-GCM
data-ciphers AES-256-GCM:AES-128-GCM
verb 3
sndbuf 0
rcvbuf 0
mute 20`)

	buf.WriteString("\n<ca>\n")
	buf.WriteString(c.CACertPEM)
	buf.WriteString("</ca>\n")

	buf.WriteString("<cert>\n")
	buf.WriteString(c.ClientCert)
	buf.WriteString("</cert>\n")

	buf.WriteString("<key>\n")
	buf.WriteString(c.ClientKey)
	buf.WriteString("</key>\n")

	if c.Username != "" && c.Password != "" {
		buf.WriteString("\n<auth-user-pass>\n")
		buf.WriteString(c.Username)
		buf.WriteString("\n")
		buf.WriteString(c.Password)
		buf.WriteString("\n</auth-user-pass>\n")
	}

	buf.WriteString("\n")
	return buf.Bytes()
}

func itob(i int) string {
	if i == 0 {
		return "0"
	}
	d := []byte{}
	for i > 0 {
		d = append(d, byte('0'+i%10))
		i /= 10
	}
	for a, b := 0, len(d)-1; a < b; a, b = a+1, b-1 {
		d[a], d[b] = d[b], d[a]
	}
	return string(d)
}
