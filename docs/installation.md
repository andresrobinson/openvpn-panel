# Installation

The one-line install is in the [README](../README.md#quick-install). This page covers what the installer does and the other ways to run the panel. Windows is in [windows.md](windows.md).

## What the guided installer does

It asks before each change:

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

## Requirements

Linux with systemd and root. OpenVPN must write a status file in format 2 or 3
(`status /var/log/openvpn/status.log` and `status-version 3`); the panel only *reads* it. If yours
is missing, adding it means editing `server.conf` and restarting OpenVPN, which you do yourself in
a maintenance window. The management interface is not needed.

## Opening the panel

By default it listens on `127.0.0.1:8080` only. Use an SSH tunnel:

```
ssh -L 8080:127.0.0.1:8080 you@server
```

then browse to http://localhost:8080, sign in, and turn on two-factor authentication in
**Settings**. The Certificates page lists the Easy-RSA certificates (refreshed every 5 minutes) as
inventory only.

## Manual build instead of install.sh

```
make linux                                  # needs Go 1.22+ and Node 18+; writes bin/ovpn-panel-linux-amd64
scp bin/ovpn-panel-linux-amd64 you@server:/tmp/ovpn-panel
ssh you@server 'chmod +x /tmp/ovpn-panel && sudo /tmp/ovpn-panel -install'
```

## Changing who can reach the panel later (optional)

```
sudo ovpn-panel -install-access
```

- **Local only:** nothing to expose; use the SSH tunnel or a local reverse proxy.
- **Direct:** plain HTTP on a chosen address. Restrict it to one allowed source with a
  firewall rule; never leave it open to the internet.
- **Public over HTTPS:** requires a TLS certificate you provide (the installer validates it
  but does not obtain one; certbot or your own CA both work) and passes the [security gate](security.md#public-access-and-the-security-gate).

## Undo

```
sudo ovpn-panel -install-rollback
```

Lists every recorded change; undo all of them or pick individual ones (for example a single
firewall rule). Only what the installer did is reverted. The database in
`/var/lib/ovpn-panel` is kept; delete it yourself if you no longer need it.

## Docker

```
export JWT_SECRET="$(openssl rand -hex 32)"
docker compose up -d
```

`docker-compose.yml` starts an OpenVPN container and the panel. The panel runs with
`-access direct` on port 8080 so the published port works; put it behind a firewall or a
reverse proxy. Open http://localhost:8080, create the admin with
`docker compose exec -e ADMIN_PASSWORD='a-strong-passphrase' panel /opt/ovpn-panel/bin/server -db data/panel.db -create-admin NAME`,
then choose the certificate mode in the setup wizard.

## From source (development)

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
