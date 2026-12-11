# OpenVPN Panel

A self-hosted web panel for managing an OpenVPN server. Create users, hand out
.ovpn configs, watch live connections, and keep an eye on traffic — all from a
browser, without paying for the commercial Access Server.

## Why

OpenVPN Access Server does the job but costs per user per year. The community
edition is free and capable, but you manage certificates and users over SSH
with Easy-RSA by hand. Existing open-source panels are either abandoned or too
rough for daily use. This project tries to fill that gap.

## Features

- **User management** — create, edit, enable/disable and delete VPN users
- **Works next to your existing OpenVPN** — a guided Linux installer detects your
  server and adds the panel as a separate service, read-only by default; it never
  restarts OpenVPN or touches its certificates
- **Certificate inventory from Easy-RSA** — reads `index.txt` and `issued/` without
  ever opening the CA key (or let the panel run its own CA, if you choose to)
- **One-click .ovpn download** — configs are built on the fly with the
  certificate and key embedded, ready to import into any OpenVPN client
- **Live connection monitoring** — active sessions with real and virtual
  addresses, byte counters and cipher info
- **Connection history** — every session is logged with duration and transfer
- **Certificate inventory** — serials, fingerprints, expiry dates and status
- **Admin auth** — own user database, TOTP two-factor, server-side logout, audit log

## Stack

| Layer | Tech |
|---|---|
| Backend | Go (Gin) |
| Frontend | Vue 3, Vite, Tailwind CSS |
| Database | SQLite (pure Go driver, no CGo) |
| Real-time | WebSocket (gorilla/websocket) |
| PKI | crypto/x509 (built into Go) |

## Installation

Pick the path that matches your setup:

| You have | Use |
|---|---|
| A Linux VPS already running OpenVPN Community (Easy-RSA) | [A. Linux, next to an existing server](#a-linux-next-to-an-existing-openvpn-server) (recommended) |
| Windows Server | [B. Windows Server](#b-windows-server) |
| Docker | [C. Docker](#c-docker) |
| You want to hack on it | [D. From source](#d-from-source-development) |

### A. Linux, next to an existing OpenVPN server

The guided installer adds the panel as its **own systemd service**. It does not replace
OpenVPN, restart it, edit `server.conf`, or touch the port, certificates, CRL or existing
firewall rules, and the CA private key is never made available to the panel.

**Before you start**

- Linux with systemd, and root access (the installer creates a user, files and a unit).
- OpenVPN must write a status file in format 2 or 3 (`status /var/log/openvpn/status.log`
  plus `status-version 3`). The panel only *reads* it. If yours is missing, adding it means
  editing `server.conf` and restarting OpenVPN: do that yourself in a maintenance window
  with a backup of the config. The installer will not do it for you.
- The management interface is **not** needed for monitoring.
- Optional: UFW, if you want help with firewall rules.

**1. Build the binary** (on any machine with Go 1.22+ and Node 20+; the web UI is embedded):

```
make linux          # writes bin/ovpn-panel-linux-amd64
```

Copy it to the server, for example `scp bin/ovpn-panel-linux-amd64 you@server:/tmp/ovpn-panel`,
and make it executable (`chmod +x /tmp/ovpn-panel`).

**2. Look before you change anything** (read-only, safe to run any time):

```
sudo /tmp/ovpn-panel -detect
```

It prints what it found: OpenVPN version and service, port and protocol, status file,
`crl-verify`, the Easy-RSA PKI and UFW. Anything it could not confirm is flagged.
Relative paths such as `crl-verify crl.pem` are resolved the way systemd starts OpenVPN.

**3. Run the installer**

```
sudo /tmp/ovpn-panel -install
```

It walks through these steps and asks before each change:

1. Detects the installation and shows the result. **You confirm it** (or stop; nothing is
   changed until you approve the plan).
2. **Certificate mode:** read-only with inventory from the detected PKI (default),
   read-only monitoring only, or a *new* PKI (only offered when none exists).
3. **Access mode:** local only (default), direct from one allowed source, or public over HTTPS.
4. Shows the full plan, then creates the `ovpn-panel` user, `/etc/ovpn-panel`,
   `/var/lib/ovpn-panel`, a sandboxed systemd unit and a config with a random session secret.
   Read access to the status file and to `index.txt` / `issued/` is granted with ACLs only if
   needed, each command shown first. `private/` and `ca.key` are never granted.
5. Creates your first administrator (password: at least 12 characters).
6. **Firewall:** shows the current UFW rules and the exact rule it proposes (source,
   destination, port, protocol). It never enables UFW or changes default policies. Its rules
   carry the comment `ovpn-panel:`.
7. **Validates:** service running, panel answering, status file readable and understood,
   PKI index readable, and the CA key still closed to the service.

Everything it changes is recorded in `/etc/ovpn-panel/install-changes.json`.

**4. Open the panel**

By default it listens on `127.0.0.1:8080` only. Reach it through an SSH tunnel:

```
ssh -L 8080:127.0.0.1:8080 you@server
```

then browse to http://localhost:8080 and sign in. Go to **Settings** and turn on two-factor
authentication. If you chose a PKI, the Certificates page lists the certificates from
Easy-RSA (it refreshes every 5 minutes), shown as inventory only.

**5. Change who can reach the panel later (optional)**

```
sudo ovpn-panel -install-access
```

- **Local only:** nothing to expose; use the SSH tunnel or a local reverse proxy.
- **Direct:** plain HTTP on a chosen address. Restrict it to one allowed source with a
  firewall rule; never leave it open to the internet.
- **Public over HTTPS:** requires a TLS certificate you provide (the installer validates it
  but does not obtain one; certbot or your own CA both work) and passes the security gate below.

**Public access and the security gate**

Public access is only released when a self-assessment passes; otherwise the panel keeps
listening on `127.0.0.1` and lists what is missing (`sudo ovpn-panel -config
/etc/ovpn-panel/panel.conf -security-gate` prints it). It exercises the real app with a
throwaway database and checks: a valid TLS certificate, a strong session secret, two-factor
enabled for **every** admin, a session required on every API route, login throttling and
lockout, server-side logout, password policy, input validation, audit logging, request size
limits, security headers and no cross-origin access. It covers the OWASP ASVS Level 2 areas
that matter for this panel (authentication and MFA, access control, sessions, input
validation, logging, secure configuration, TLS) but is a self-assessment, **not a
certification**, and does not replace patching or hardening the host.

**Undo**

```
sudo ovpn-panel -install-rollback
```

Lists every recorded change; undo all of them or pick individual ones (for example a single
firewall rule). Only what the installer did is reverted. The database in
`/var/lib/ovpn-panel` is kept; delete it yourself if you no longer need it.

**Updating:** build a new binary, stop the service (`sudo systemctl stop ovpn-panel`),
copy it over `/usr/local/bin/ovpn-panel`, then `sudo systemctl start ovpn-panel`.

**Troubleshooting**

| Symptom | Check |
|---|---|
| Dashboard shows no connections | `sudo -u ovpn-panel test -r <status file> && echo ok`; the status file needs `status-version 2` or `3`; see the log below |
| Certificates page empty | the PKI directory was not confirmed in step 3, or `index.txt` is not readable by the service |
| Panel refuses public access | run `-security-gate` (see above): it names each failed requirement |
| Service will not start | `journalctl -u ovpn-panel -e` |
| Locked out of a bad 2FA setup | create another admin: `sudo -u ovpn-panel env ADMIN_PASSWORD=... /usr/local/bin/ovpn-panel -config /etc/ovpn-panel/panel.conf -create-admin NAME` |

### B. Windows Server

See [Windows Server](#windows-server) below for the ready-made setup.exe. The panel listens on
`127.0.0.1:8080` by default; change `addr` and `access` in `panel.conf` only if you need to.

### C. Docker

```
export JWT_SECRET="$(openssl rand -hex 32)"
docker compose up -d
```

`docker-compose.yml` starts an OpenVPN container and the panel. The panel runs with
`-access direct` on port 8080 so the published port works; put it behind a firewall or a
reverse proxy. Open http://localhost:8080, create the admin with
`docker compose exec -e ADMIN_PASSWORD='a-strong-passphrase' panel /opt/ovpn-panel/bin/server -db data/panel.db -create-admin NAME`,
then choose the certificate mode in the setup wizard.

### D. From source (development)

```
make web                    # frontend
make build                  # panel + auth-verify binaries in bin/
export JWT_SECRET="pick-a-long-random-string-of-at-least-32-characters"
ADMIN_PASSWORD='a-strong-passphrase' bin/ovpn-panel-server -create-admin admin
bin/ovpn-panel-server -status hack/status-example.txt        # listens on 127.0.0.1:8080
```

On first login the setup wizard asks how to treat certificates (read-only / use an existing CA /
create a new CA). **No CA is ever created unless you choose it.** For frontend work:
`cd web && npm install && npm run dev`.

## Configuration Reference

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
| `-pki-mode` | | *(auto)* | `readonly`, `managed` or `new`. Default: the saved setup choice, else `managed` if a CA already exists in `-pki`, else `readonly` |
| `-status` | | *(empty)* | Path to the OpenVPN status file |
| `-mgmt` | | `127.0.0.1:7505` | OpenVPN management interface (not required) |
| `-jwt-secret` | `JWT_SECRET` | *(required)* | Secret for signing sessions (use 32+ characters) |
| `-ca-pass` | `CA_PASSPHRASE` | *(empty)* | Passphrase protecting the panel's own CA key |
| `-create-admin` | `ADMIN_PASSWORD` | | `name` (password from `ADMIN_PASSWORD`) or `name:password`, then exit |
| `-detect` | | | Print the read-only detection report and exit |
| `-security-gate` | | | Print the public-access gate result; exit code 1 if it fails |
| `-install`, `-install-access`, `-install-rollback` | | | Guided Linux installer; `-yes` takes recommended answers (never risky ones) |

Config-file only: `easyrsa_pki_dir` (existing PKI to read for inventory) and `server_cert_name`
(its server certificate's common name, so it is not listed as a user).

## How It Works

- The backend opens one persistent connection to the OpenVPN management
  interface and routes commands through a single queue. This sidesteps the
  limitation that the management interface accepts only one client at a time.
- A watcher polls the OpenVPN status file (v3 format) for current clients and
  byte counters. Even if the management interface is unreachable, monitoring
  keeps working.
- Certificates have three modes, chosen during setup: **read-only** (default; the
  CA key is never loaded, certificates are listed from an existing Easy-RSA PKI),
  **managed** (load a CA that lives in the panel's own `pki/` directory) and
  **new** (create a CA, only when none exists). Issuing and revoking against an
  existing Easy-RSA PKI is not implemented yet.
- Client connection/disconnection can be hooked via the `client-connect` /
  `client-disconnect` scripts if you want per-session history on top of what
  the status file provides.

## Project Layout

```
cmd/server          panel entry point
cmd/auth-verify     auth-user-pass-verify helper (optional)
internal/api        HTTP handlers (Gin)
internal/db         SQLite access, schema, migrations
internal/pki        CA + certificate + CRL logic
internal/mgmt       management interface gateway
internal/monitor    status file watcher, traffic aggregation
internal/ws         WebSocket hub
internal/model      shared types
web/                Vue 3 frontend
hack/               sample status file for development
```

## Development

```
make build          # builds panel + auth-verify binaries
make run-with-status # runs the panel pointed at a local status file
make test
go vet ./...
```

To test status-file parsing without a live VPN, use the sample file:

```
./server -status hack/status-example.txt -jwt-secret "dev-secret-of-at-least-32-characters"
```

## Roadmap

- [x] User CRUD, PKI, .ovpn generation
- [x] Status file monitoring, connection history
- [ ] auth-user-pass-verify integration with fallback cache
- [ ] Server reload/restart via management interface
- [x] Audit log viewer
- [x] TOTP 2FA for admin login
- [x] Guided Linux installer, UFW assistant, gated public access
- [ ] Issue/revoke through an existing Easy-RSA PKI (updates the CRL OpenVPN uses)
- [x] Docker Compose deployment
- [ ] Multi-server support

## Windows Server

A ready-made **setup.exe** installer for Windows Server is built automatically
by GitHub Actions on every push (and on manual `workflow_dispatch` runs).
Grab the artifact from the latest build or from a tagged release.

### What the installer does

- Installs `ovpn-panel.exe` (with the web UI embedded — a single self-contained
  binary) and `auth-verify.exe` to `C:\Program Files\OVPN Panel\`
- Generates a random JWT secret and writes `panel.conf`
- Registers and starts a **Windows service** named `OVPNPanel` (auto start)
- Creates the first admin account during the wizard
- Uninstall removes everything, including the service

### Building it yourself

```
# from a Windows machine with Go 1.22+ and Node 20+
cd web && npm ci && npm run build
mkdir -p ../cmd/server/webdist
copy /Y web\dist\* ..\cmd\server\webdist\
cd ..
go build -o bin\ovpn-panel.exe ./cmd/server
go build -o bin\auth-verify.exe ./cmd/auth-verify
# then compile install\panel.iss with Inno Setup 6
```

### Service commands

```
ovpn-panel.exe -service install -config "C:\Program Files\OVPN Panel\panel.conf"
ovpn-panel.exe -service remove
```

### First start

Once installed, open `http://localhost:8080` (the panel listens on loopback by default) and log in with the admin
credentials you picked during setup. Point the panel at your OpenVPN server in
Settings. For auth-user-pass support, reference the installed `auth-verify.exe`
in the OpenVPN config.

## License

MIT
