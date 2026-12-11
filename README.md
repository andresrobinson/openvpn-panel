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

## Quick install

On a Linux VPS (systemd, root) that already runs OpenVPN Community with Easy-RSA, the guided
installer adds the panel as its **own service**. It does not replace OpenVPN, restart it, edit
`server.conf`, or touch the port, certificates, CRL or existing firewall rules, and the CA
private key is never made available to the panel.

```
wget -O install.sh https://raw.githubusercontent.com/andresrobinson/openvpn-panel/master/install.sh
less install.sh            # read it before you run it
sudo bash install.sh
```

The script needs nothing installed up front. It will:

1. Install `git`/`curl` if missing, and fetch a **temporary** Go and Node toolchain
   (checksum-verified, deleted when done); an existing Go 1.22+ or Node 18+ is used as is.
2. Download the source (latest release tag, else `master`) and build the web UI and the panel.
3. Start the **guided installer** (see [Installation](docs/installation.md)). Nothing on your system is changed until you approve
   its plan, and OpenVPN is never restarted.

Options: `--detect` (build, print the read-only detection report, change nothing),
`--ref <tag|branch>`, `--repo owner/name`, `--keep-build`. To see what it finds first:

```
sudo bash install.sh --detect
```

What the installer asks and does, the other ways to run the panel (Windows, Docker, from source)
and how to undo it are in [Installation](docs/installation.md).

**Open the panel.** By default it listens on `127.0.0.1:8080` only. Use an SSH tunnel:

```
ssh -L 8080:127.0.0.1:8080 you@server
```

then browse to http://localhost:8080, sign in, and turn on two-factor authentication in
**Settings**. The panel starts read-only; to issue and revoke certificates from it, see
[Certificates](docs/certificates.md).

## Documentation

| Page | What is in it |
|---|---|
| [Installation](docs/installation.md) | What the guided installer does, access modes, rollback, Docker, from source |
| [Windows Server](docs/windows.md) | The setup.exe installer and building it yourself |
| [Certificates](docs/certificates.md) | From read-only to issuing, revoking and renewing; CRL renewal |
| [Security](docs/security.md) | Security model and the public-access security gate |
| [Updates and releases](docs/updates.md) | Update check, verified updates, publishing releases |
| [Configuration](docs/configuration.md) | Flags, environment variables and config keys |
| [Architecture](docs/architecture.md) | Stack, how it works, project layout |
| [Troubleshooting](docs/troubleshooting.md) | Symptoms and what to check |
| [Development](docs/development.md) | Building, testing, roadmap |

## License

MIT
