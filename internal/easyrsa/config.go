package easyrsa

import (
	"bufio"
	"errors"
	"os"
	"strconv"
	"strings"
)

// LoadConfig reads the helper's root-owned "key = value" file.
func LoadConfig(path string) (Config, error) {
	f, err := os.Open(path)
	if err != nil {
		return Config{}, err
	}
	defer f.Close()
	c := Config{PanelUID: -2}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || line[0] == '#' {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		k, v = strings.TrimSpace(k), strings.TrimSpace(v)
		switch k {
		case "easyrsa_dir":
			c.EasyRSADir = v
		case "pki_dir":
			c.PKIDir = v
		case "crl_path":
			c.CRLPath = v
		case "server_conf":
			c.ServerConf = v
		case "ca_passphrase_file":
			c.PassFile = v
		case "backup_dir":
			c.BackupDir = v
		case "socket":
			c.SocketPath = v
		case "panel_uid":
			n, err := strconv.Atoi(v)
			if err != nil || n < 0 {
				return Config{}, errors.New("panel_uid must be a user id")
			}
			c.PanelUID = n
		}
	}
	if c.EasyRSADir == "" || c.PKIDir == "" || c.CRLPath == "" || c.SocketPath == "" || c.BackupDir == "" {
		return Config{}, errors.New("helper config needs easyrsa_dir, pki_dir, crl_path, backup_dir and socket")
	}
	if c.PanelUID < 0 {
		// Fail closed: without a user id nobody is allowed to talk to the socket.
		return Config{}, errors.New("helper config needs panel_uid (the panel service user's id)")
	}
	return c, sc.Err()
}
