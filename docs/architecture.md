# Architecture

The stack, how the pieces fit together and where the code lives.

## Stack

| Layer | Tech |
|---|---|
| Backend | Go (Gin) |
| Frontend | Vue 3, Vite, Tailwind CSS |
| Database | SQLite (pure Go driver, no CGo) |
| Real-time | WebSocket (gorilla/websocket) |
| PKI | crypto/x509 (built into Go) |

## How It Works

- A watcher reads the OpenVPN **status file** (format 2 or 3, read-only) for current clients and
  byte counters. The management interface is not required.
- A **recorder** turns that into history: one row per session and a traffic sample every
  5 minutes per client, kept for 90 days. It only starts recording when this version first runs,
  so the Usage graphs fill in over time. Reading errors never close sessions.
- **Certificates have four modes:** *read-only* (default: inventory only), *easyrsa* (issue and
  revoke through the root helper in your existing Easy-RSA PKI), and for a brand-new VPN
  server *managed* (load a CA in the panel's own directory) and *new* (create one, only when
  none exists). A CA is never created unless you choose it.
- **Revocation** (easyrsa mode) backs up the PKI state, revokes in Easy-RSA, regenerates the CRL,
  copies it to the file OpenVPN reads and reads that back to confirm the serial is listed and the
  CRL is signed and current. OpenVPN re-reads the CRL on each new connection, so no restart is
  needed; an already-connected session is not cut off.
- **Detection** resolves relative paths the way systemd starts OpenVPN (`--cd`) and marks
  anything it cannot confirm, so the installer can ask you instead of guessing.

## Project Layout

```
install.sh          one-file bootstrap: fetch source, build, run the guided installer
cmd/server          panel entry point, installer commands, certificate helper service
cmd/auth-verify     auth-user-pass-verify helper (optional)
cmd/release-sign    keygen and signing tool for releases
internal/api        HTTP handlers (Gin)
internal/db         SQLite access, schema, migrations, usage queries
internal/detect     read-only detection of the OpenVPN installation
internal/installer  guided install, update, access, certificate-management and rollback
internal/easyrsa    root helper: issue, profile, revoke, CRL publishing, self-test
internal/gate       public-access security gate
internal/pki        PKI modes, inventory (index.txt), built-in CA
internal/ufw        firewall assistant
internal/update     release check, checksum and signature verification
internal/monitor    status file watcher, session/traffic recorder
internal/middleware auth, rate limiting, security headers, TOTP
internal/security   password and name policy
internal/ws         WebSocket hub
web/                Vue 3 frontend
hack/               sample status file for development
```
