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

- **Works next to your existing OpenVPN.** A guided Linux installer (`install.sh`) detects your
  server and adds the panel as its own service. It never edits or restarts OpenVPN and starts
  read-only; every step asks first, and everything it changes can be rolled back.
- **Certificate inventory** from your Easy-RSA PKI (`index.txt`, `issued/`): serials,
  fingerprints, expiry dates and status, without ever opening the CA key.
- **Issue and revoke certificates (optional).** Create users, download ready-to-import `.ovpn`
  files and revoke from the browser. The CA key stays with a separate root helper; every
  revocation is checked against the CRL OpenVPN actually reads, and the CRL renews itself. Proved
  on a throwaway PKI before it is enabled.
- **Live monitoring and graphs.** Connected clients with addresses and byte counters, plus a
  Usage page: traffic over time, users connected, top users, for 24 hours, 7 days or 30 days.
  Connection history with duration and transfer.
- **Secure by default.** Listens on `127.0.0.1` only. Two-factor (TOTP), password policy,
  login lockout, server-side logout, audit log, security headers. Public HTTPS access is
  released only when a security gate (based on OWASP ASVS Level 2 areas) passes.
- **Firewall assistant (UFW).** Shows the current rules and proposes tagged ones; never enables
  UFW or changes default policies.
- **Updates.** An opt-in update check, and a verified update command (checksum, optional
  signature) that backs up first and restores automatically if the new version fails.
- **Day-to-day tools.** A dashboard health strip (OpenVPN, status file, certificate manager,
  days left on the revocation list and server certificate, expiring client certificates), a
  first-run checklist, search/filter and bulk actions for users and certificates, "last seen" per
  user, expiry warnings at 30 and 7 days, and a plain account of what a revoke did.
- **Disconnect, phone setup, backup.** Disconnect a connected client through OpenVPN's management
  interface; a QR code that opens a one-time, 10-minute download link for a phone; a password-gated
  download of the panel database; a QR code for two-factor setup.
- **Audit log tools.** Filter by text, action, result and date, and export to CSV.
- **Light and dark theme**, a mobile layout, and an update banner on every page.
- **English and Russian interface.**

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

**Quick install (one script does the download, build and setup)**

```
wget -O install.sh https://raw.githubusercontent.com/andresrobinson/openvpn-panel/master/install.sh
less install.sh            # read it before you run it
sudo bash install.sh
```

The script needs nothing installed up front. It will:

1. Install `git`/`curl` if missing, and fetch a **temporary** Go and Node toolchain
   (checksum-verified, deleted when done); an existing Go 1.22+ or Node 18+ is used as is.
2. Download the source (latest release tag, else `master`) and build the web UI and the panel.
3. Start the **guided installer** (below). Nothing on your system is changed until you approve
   its plan, and OpenVPN is never restarted.

Options: `--detect` (build, print the read-only detection report, change nothing),
`--ref <tag|branch>`, `--repo owner/name`, `--keep-build`. To see what it finds first:

```
sudo bash install.sh --detect
```

**What the guided installer does** (asks before each change):

1. Detects the installation (OpenVPN version/service, port and protocol, status file,
   `crl-verify`, the Easy-RSA PKI, UFW) and shows it. **You confirm it** or stop. Relative paths
   such as `crl-verify crl.pem` are resolved the way systemd starts OpenVPN.
2. **Certificate mode:** read-only with inventory from the detected PKI (default), read-only
   monitoring only, or a *new* PKI (only offered when none exists).
3. **Access mode:** local only (default), direct from one allowed source, or public over HTTPS.
4. Shows the full plan, then creates the `ovpn-panel` user, `/etc/ovpn-panel`,
   `/var/lib/ovpn-panel`, a sandboxed systemd unit and a config with a random session secret.
   Read access to the status file and to `index.txt` / `issued/` is granted with ACLs only if
   needed, each command shown first. `private/` and `ca.key` are never granted.
5. Creates your first administrator (password: at least 12 characters).
6. **Firewall:** shows the current UFW rules and the exact rule it proposes. It never enables UFW
   or changes default policies. Its rules carry the comment `ovpn-panel:`.
7. **Validates:** service running, panel answering, status file readable and understood, PKI
   index readable, CA key still closed to the service.

Everything it changes is recorded in `/etc/ovpn-panel/install-changes.json`.

**Requirements:** Linux with systemd and root. OpenVPN must write a status file in format 2 or 3
(`status /var/log/openvpn/status.log` and `status-version 3`); the panel only *reads* it. If yours
is missing, adding it means editing `server.conf` and restarting OpenVPN, which you do yourself in
a maintenance window. The management interface is not needed.

**Open the panel.** By default it listens on `127.0.0.1:8080` only. Use an SSH tunnel:

```
ssh -L 8080:127.0.0.1:8080 you@server
```

then browse to http://localhost:8080, sign in, and turn on two-factor authentication in
**Settings**. The Certificates page lists the Easy-RSA certificates (refreshed every 5 minutes) as
inventory only.

<details><summary>Manual build instead of install.sh</summary>

```
make linux                                  # needs Go 1.22+ and Node 18+; writes bin/ovpn-panel-linux-amd64
scp bin/ovpn-panel-linux-amd64 you@server:/tmp/ovpn-panel
ssh you@server 'chmod +x /tmp/ovpn-panel && sudo /tmp/ovpn-panel -install'
```

</details>

**Change who can reach the panel later (optional)**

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

**Updating**

The panel can *tell* you a new release exists, but it never installs anything by itself.

- **Check:** *Settings → Updates → Check for updates* (or tick "check automatically once a day").
  A check is one anonymous request to the release server (GitHub); it sends no version, hostname or
  any detail about your server. It is off until you use it. Development builds cannot be compared.
- **Install (deliberate, as root):** re-run the bootstrap with `--update`, which builds the latest
  source and runs the guided update:

  ```
  sudo bash install.sh --update
  ```

  or, if you downloaded a release binary yourself:

  ```
  sudo ovpn-panel -install-update                                  # latest published release
  sudo ovpn-panel -install-update -update-file ./ovpn-panel-linux-amd64 -update-sha256 <hash>
  ```

  The update verifies the SHA-256 (and the Ed25519 signature when the build embeds a release key;
  otherwise it clearly says the release is unauthenticated and asks), shows a plan, then stops only
  the panel service, backs up the binary and the database under `/var/lib/ovpn-panel/backups/`,
  swaps the binary, starts it and checks `/healthz`. **If the new version does not answer, the old
  binary and database are restored automatically.** OpenVPN is not touched and VPN clients stay
  connected. Use `-update-force` to reinstall or downgrade.
- **Publishing releases (maintainers):** tag `vX.Y.Z`; `.github/workflows/release-linux.yml`
  uploads `ovpn-panel-linux-{amd64,arm64}` and `checksums.txt`. For signed releases run
  `go run ./cmd/release-sign keygen`, save the private key as the `RELEASE_SIGNING_KEY` secret and
  the public key as the `RELEASE_PUBLIC_KEY` variable; it is built into the binaries.

**Troubleshooting**

| Symptom | Check |
|---|---|
| Dashboard shows no connections | `sudo -u ovpn-panel test -r <status file> && echo ok`; the status file needs `status-version 2` or `3`; see the log below |
| Certificates page empty | the PKI directory was not confirmed in step 3, or `index.txt` is not readable by the service |
| Panel refuses public access | run `-security-gate` (see above): it names each failed requirement |
| Service will not start | `journalctl -u ovpn-panel -e` |
| Usage graphs are empty | history is recorded from the first run of this version; connect a client and wait for the next 5-minute sample |
| Certificate actions fail | `journalctl -u ovpn-panel-pki -e`, and *Settings → Certificate management* lists each failed check |
| Revoked client still connected | revoking blocks the next connection; disconnect the current session on the server |
| `install.sh` fails while building | re-run with `--keep-build` and check the output; needs outbound HTTPS to github.com, go.dev and nodejs.org |
| Locked out of a bad 2FA setup | create another admin: `sudo -u ovpn-panel env ADMIN_PASSWORD=... /usr/local/bin/ovpn-panel -config /etc/ovpn-panel/panel.conf -create-admin NAME` |

**From read-only to production**

A fresh install is deliberately conservative: local-only access, certificates read-only. Moving
on is a set of separate, reversible choices, not one switch:

| Goal | What to do |
|---|---|
| Use the panel safely from anywhere | Keep local access and use an SSH tunnel (recommended), or go public: turn on two-factor for **every** admin in *Settings*, put a TLS certificate on the server, then `sudo ovpn-panel -install-access`. It is released only when the security gate passes. |
| Keep the data safe | Back up `/var/lib/ovpn-panel/panel.db`; `sudo bash install.sh --update` also backs it up automatically. |
| Create or revoke certificates from the panel | `sudo ovpn-panel -install-managed` (see below). Optional; the panel stays read-only until you do it. |
| Let the panel run its own PKI | Only for a *new* VPN server with no PKI: choose "new PKI" in the installer. It is not meant for a server that already has Easy-RSA. |

**Issuing and revoking certificates (optional)**

```
sudo ovpn-panel -install-managed
```

This lets the panel create client certificates, hand out `.ovpn` files and revoke users **in your
existing Easy-RSA PKI**, without ever giving the web panel the CA key:

- A small **root service** (`ovpn-panel-pki`) does the Easy-RSA work. The panel talks to it over a
  local socket that only the panel's own user may open. The helper accepts a fixed set of actions
  (issue, profile, revoke, inventory, refresh CRL), validates every name, and never uses a shell.
- **Before anything changes it runs a self-test** on a brand-new throwaway PKI in a temp folder:
  issue, build a profile, revoke, publish the CRL, and check the revoked certificate is listed in
  the CRL *and* a valid one is not. If it fails, nothing is enabled. Your real PKI is not touched.
- **Revoking** backs up `index.txt`, `serial`, `crlnumber` and the CRLs, revokes in Easy-RSA,
  regenerates the CRL, copies it to the file OpenVPN reads (`crl-verify`, keeping its owner and
  permissions), then **reads that file back** and checks it is signed by your CA, not expired, and
  lists the serial. If any step fails, the panel says exactly what state things are in; it never
  reports success it did not confirm. A retry repairs a stale CRL.
- **OpenVPN is not restarted or edited.** Existing clients and `.ovpn` files keep working. OpenVPN
  reads the CRL on new connections, so a revoked client is refused when it next connects; an
  already-connected session is not cut off (disconnect it yourself if needed).
- Server certificates cannot be revoked from the panel. A CA key protected by a passphrase needs a
  root-only passphrase file; the installer asks first and warns what that means.
- Set the **server host** in *Settings* first: it is written into client files.
- Turn it off any time in *Settings → Certificate management*, or undo everything with
  `sudo ovpn-panel -install-rollback`.

**CRL renewal is automatic.** Easy-RSA CRLs are valid for 180 days by default, and OpenVPN rejects
every client once its CRL expires. While certificate management is on, the helper checks every
6 hours and, when the CRL OpenVPN reads has under 45 days left (or is missing), regenerates it,
copies it into place and verifies it, after backing up the PKI state. It never touches OpenVPN.
Results appear in `journalctl -u ovpn-panel-pki`; a failure is logged as `crl auto-refresh FAILED`
and the panel's status check turns red when under 14 days remain.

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

## Security model

- The web panel runs as an unprivileged, sandboxed service user (`ovpn-panel`). It cannot read
  `private/` or `ca.key`.
- Certificate work is done by a separate root service reachable only through a local socket whose
  peer user id is checked by the kernel. It accepts a fixed set of actions with validated names,
  never uses a shell, and runs sandboxed (`ProtectSystem=strict`, no network).
- Sessions use server-side revocable tokens; logins are rate-limited and locked out after repeated
  failures; TOTP codes cannot be replayed; every sensitive action is written to the audit log.
- Public access needs HTTPS (TLS 1.2+) and a passing security gate, including two-factor for
  every admin. The gate is a self-assessment of this panel's controls, **not a certification**,
  and does not replace patching or hardening the host.
- The one-time phone link is the only route that works without a login. Its token is 256 random
  bits, valid once and for 10 minutes, kept in memory only as a hash. The security gate tests that
  a guessed link returns nothing. The panel must be reachable from the phone to use it.
- Disconnect talks to the management interface only when it is on a loopback address without a
  password, and sends nothing but `kill <validated name>`.
- Database backups require the admin's password again, are audited, and contain password hashes and
  2FA secrets, so keep them private. They hold no certificates or keys.
- Updates are verified by checksum and, when the build embeds a release key, an Ed25519 signature.
  The web UI never installs software.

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

- [x] User management, `.ovpn` generation, status-file monitoring, connection history
- [x] Guided Linux installer with detection, UFW assistant and rollback
- [x] TOTP 2FA, audit log, gated public HTTPS access
- [x] Update check and verified update with automatic rollback
- [x] Issue/revoke through an existing Easy-RSA PKI, with CRL confirmation and auto-renewal
- [x] Usage graphs (traffic, users, top users)
- [x] Docker Compose deployment
- [x] Disconnect a client immediately (management interface)
- [x] Certificate expiry warnings; dashboard health strip; first-run checklist
- [x] QR codes for 2FA setup and one-time phone download links
- [x] Audit log filters and CSV export; panel database backup; light/dark theme
- [x] Certificate renewal (issues a successor under a dated name such as `alice-r20261211`, then revokes the old one)
- [ ] Server reload/restart (needs a maintenance-window design; not done on purpose)
- [ ] auth-user-pass-verify integration with fallback cache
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
