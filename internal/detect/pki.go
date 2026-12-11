package detect

import (
	"path"
	"strings"
)

func detectPKI(o *Options, r *Report) {
	dir, how := findPKIDir(o, r)
	if dir == "" {
		r.PKI.Tool = Item{Note: "no existing PKI found; creating a new one must be chosen explicitly"}
		return
	}
	r.PKI.Dir = Item{Value: dir, Source: how, Confirmed: how == "directory of the 'ca' file in server.conf"}

	index := path.Join(dir, "index.txt")
	issued := path.Join(dir, "issued")
	parent := path.Dir(dir)
	hasEasyRSA := o.exists(index) && o.exists(issued) &&
		(o.exists(path.Join(parent, "easyrsa")) || o.exists(path.Join(parent, "vars")) || o.exists(path.Join(dir, "serial")))

	switch {
	case hasEasyRSA:
		r.PKI.Tool = Item{Value: "easy-rsa", Source: "index.txt + issued/ + easyrsa/vars next to " + dir,
			Confirmed: r.PKI.Dir.Confirmed}
		if !r.PKI.Dir.Confirmed {
			r.PKI.Tool.Note = "found by searching common locations; confirm it is the PKI that signed the server certificate"
		}
	case o.exists(index):
		r.PKI.Tool = Item{Value: "unknown (index.txt present)", Source: dir, Note: "could not identify the tool; confirm manually"}
	default:
		r.PKI.Tool = Item{Note: "directory found but it does not look like an Easy-RSA PKI"}
	}

	if o.exists(index) {
		r.PKI.IndexFile = Item{Value: index, Source: how, Confirmed: true}
	}
	crl := path.Join(dir, "crl.pem")
	if o.exists(crl) {
		r.PKI.PKICRL = Item{Value: crl, Confirmed: true}
	}
	if r.Config.CRLVerify.Value != "" {
		r.PKI.EffectCRL = r.Config.CRLVerify
		r.PKI.CRLSameAsPKI = sameCRL(o, r.Config.CRLVerify.Value, crl)
	}
}

func sameCRL(o *Options, effective, pkiCRL string) Item {
	if path.Clean(effective) == path.Clean(pkiCRL) {
		return Item{Value: "yes", Confirmed: true, Note: "OpenVPN reads the PKI's crl.pem directly"}
	}
	a, errA := o.read(effective)
	b, errB := o.read(pkiCRL)
	if errA != nil || errB != nil {
		return Item{Value: "unknown", Note: "could not read both CRL files to compare them"}
	}
	if a == b {
		return Item{Value: "copy", Confirmed: true, Note: "OpenVPN uses a copy that currently matches the PKI's crl.pem; a copy goes stale unless it is refreshed"}
	}
	return Item{Value: "no", Confirmed: true, Note: "the CRL OpenVPN uses differs from the PKI's crl.pem"}
}

func findPKIDir(o *Options, r *Report) (string, string) {
	// Best evidence: the directory that holds the CA certificate named in server.conf.
	if ca := r.Config.CA.Value; ca != "" {
		d := path.Dir(ca)
		if o.exists(path.Join(d, "index.txt")) {
			return d, "directory of the 'ca' file in server.conf"
		}
		// Some setups copy ca.crt to /etc/openvpn; look for easy-rsa next to it.
		for _, c := range []string{path.Join(d, "easy-rsa/pki"), path.Join(d, "server/easy-rsa/pki")} {
			if o.exists(path.Join(c, "index.txt")) {
				return c, "searched near the 'ca' file"
			}
		}
	}
	for _, c := range []string{
		"/etc/openvpn/easy-rsa/pki",
		"/etc/openvpn/server/easy-rsa/pki",
		"/etc/easy-rsa/pki",
		"/usr/share/easy-rsa/pki",
		"/root/easy-rsa/pki",
		"/root/openvpn-ca/pki",
	} {
		if o.exists(path.Join(c, "index.txt")) {
			return c, "common location " + c
		}
	}
	return "", ""
}

func detectUFW(o *Options, r *Report) {
	if _, err := o.run("sh", "-c", "command -v ufw"); err != nil {
		r.UFW.Installed = Item{Value: "no", Confirmed: true}
		return
	}
	r.UFW.Installed = Item{Value: "yes", Confirmed: true}
	out, err := o.run("ufw", "status", "numbered")
	if err != nil {
		r.UFW.Active = Item{Note: "could not read UFW status (root is required): " + strings.TrimSpace(out)}
		return
	}
	state := "inactive"
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "Status:") {
			state = strings.TrimSpace(strings.TrimPrefix(line, "Status:"))
		}
		if strings.HasPrefix(line, "[") {
			r.UFW.Rules = append(r.UFW.Rules, line)
		}
	}
	r.UFW.Active = Item{Value: state, Source: "ufw status numbered", Confirmed: true}
}
