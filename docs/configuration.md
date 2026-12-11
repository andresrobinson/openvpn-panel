# Configuration reference

Flags, environment variables and config keys.

Settings come from flags, or from a config file given with `-config` (`key = value` lines;
the installer writes `/etc/ovpn-panel/panel.conf`).

| Flag | Env var | Default | Description |
|---|---|---|---|
| `-addr` | | `127.0.0.1:8080` | Listen address |
| `-access` | | `local` | `local` (loopback only), `direct` (plain HTTP, restrict with a firewall) or `public` (HTTPS, must pass the security gate) |
| `-tls-cert`, `-tls-key` | | | TLS certificate and key (PEM) for `public` |
| `-public-host` | | | Hostname the certificate must cover |
| `-db` | | `panel.db` | SQLite database path |
| `-pki` | | `pki` | The panel's own PKI directory (only used in managed/new modes) |
| `-pki-mode` | | *(auto)* | `readonly`, `managed`, `new` or `easyrsa` (certificates managed through the root helper). Default: the saved setup choice, else `managed` if a CA already exists in `-pki`, else `readonly` |
| `-status` | | *(empty)* | Path to the OpenVPN status file |
| `-mgmt` | | `127.0.0.1:7505` | OpenVPN management interface (not required) |
| `-jwt-secret` | `JWT_SECRET` | *(required)* | Secret for signing sessions (use 32+ characters) |
| `-ca-pass` | `CA_PASSPHRASE` | *(empty)* | Passphrase protecting the panel's own CA key |
| `-create-admin` | `ADMIN_PASSWORD` | | `name` (password from `ADMIN_PASSWORD`) or `name:password`, then exit |
| `-detect` | | | Print the read-only detection report and exit |
| `-security-gate` | | | Print the public-access gate result; exit code 1 if it fails |
| `-install`, `-install-access`, `-install-update`, `-install-rollback` | | | Guided Linux installer; `-yes` takes recommended answers (never risky ones) |
| `-update-file`, `-update-sha256`, `-update-force`, `-update-repo` | | | Options of `-install-update` |
| `-version` | | | Print the version and exit |
| `-install-managed`, `-pki-selftest`, `-pki-helper` | | | Certificate management: enable it, prove it on a throwaway PKI, or run the root helper service (started by systemd) |

Config-file only: `easyrsa_pki_dir` (existing PKI to read for inventory) and `server_cert_name`
(its server certificate's common name, so it is not listed as a user).
