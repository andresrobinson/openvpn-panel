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
- **PKI handled automatically** — CA, client certificates and CRL are generated
  in Go, no Easy-RSA scripts, no OpenSSL fiddling on the command line
- **One-click .ovpn download** — configs are built on the fly with the
  certificate and key embedded, ready to import into any OpenVPN client
- **Live connection monitoring** — active sessions with real and virtual
  addresses, byte counters and cipher info
- **Connection history** — every session is logged with duration and transfer
- **Certificate inventory** — serials, fingerprints, expiry dates, revoke in one click
- **Admin auth with JWT** — the panel itself has its own user database

## Stack

| Layer | Tech |
|---|---|
| Backend | Go (Gin) |
| Frontend | Vue 3, Vite, Tailwind CSS |
| Database | SQLite (pure Go driver, no CGo) |
| Real-time | WebSocket (gorilla/websocket) |
| PKI | crypto/x509 (built into Go) |

## Quick Start

### 1. Install OpenVPN and enable the management interface

Add this to your server config and restart OpenVPN:

```
management 127.0.0.1 7505
status /var/log/openvpn/status.log 5
status-version 3
```

### 2. Run the panel

```
go build ./cmd/server
export JWT_SECRET="pick-a-long-random-string"
export CA_PASSPHRASE="protects-the-ca-key"
./server -addr :8080 -db panel.db -pki pki \
  -mgmt 127.0.0.1:7505 -status /var/log/openvpn/status.log
```

The first run creates the CA and a brand-new `pki/` directory. The CA key is
encrypted with the passphrase you provided.

### 3. Frontend

```
cd web
npm install
npm run dev
```

Open http://localhost:8080 (frontend proxies to :8080 in dev mode).

### 4. First admin account

On the first start the panel has no admin users. The quickest way to create
one is to insert it directly into SQLite:

```
sqlite3 panel.db "INSERT INTO admin_users (username, password_hash) VALUES ('admin', '\$2y\$05\$...');"
```

A `make create-admin` helper is planned. (Better: use the web UI once it's up.)

## Configuration Reference

| Flag | Env var | Default | Description |
|---|---|---|---|
| `-addr` | | `:8080` | Panel listen address |
| `-db` | | `panel.db` | SQLite database path |
| `-pki` | | `pki` | PKI directory (CA + issued certs) |
| `-mgmt` | | `127.0.0.1:7505` | OpenVPN management interface |
| `-status` | | *(empty)* | Path to OpenVPN status file |
| `-jwt-secret` | `JWT_SECRET` | *(required)* | Secret for signing panel JWTs |
| `-ca-pass` | `CA_PASSPHRASE` | *(empty)* | Passphrase protecting the CA key |

## How It Works

- The backend opens one persistent connection to the OpenVPN management
  interface and routes commands through a single queue. This sidesteps the
  limitation that the management interface accepts only one client at a time.
- A watcher polls the OpenVPN status file (v3 format) for current clients and
  byte counters. Even if the management interface is unreachable, monitoring
  keeps working.
- PKI is done with Go's crypto/x509: the panel is its own CA. Certificates use
  the key usages OpenVPN expects (server: `serverAuth` + key encipherment,
  client: `clientAuth`), which means no Easy-RSA anywhere in the chain.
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
./server -addr :8080 -db panel.db -pki pki -status hack/status-example.txt \
  -jwt-secret "dev-secret"
```

## Roadmap

- [x] User CRUD, PKI, .ovpn generation
- [x] Status file monitoring, connection history
- [ ] auth-user-pass-verify integration with fallback cache
- [ ] Server reload/restart via management interface
- [ ] Log viewer
- [ ] TOTP 2FA for admin login
- [ ] Docker Compose deployment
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

Once installed, open `http://localhost:8080` and log in with the admin
credentials you picked during setup. Point the panel at your OpenVPN server in
Settings. For auth-user-pass support, reference the installed `auth-verify.exe`
in the OpenVPN config.

## License

MIT