# Certificates: read-only to production

How the panel goes from a read-only inventory to issuing, revoking and renewing certificates in your existing Easy-RSA PKI.

## From read-only to production

A fresh install is deliberately conservative: local-only access, certificates read-only. Moving
on is a set of separate, reversible choices, not one switch:

| Goal | What to do |
|---|---|
| Use the panel safely from anywhere | Keep local access and use an SSH tunnel (recommended), or go public: turn on two-factor for **every** admin in *Settings*, put a TLS certificate on the server, then `sudo ovpn-panel -install-access`. It is released only when the security gate passes. |
| Keep the data safe | Back up `/var/lib/ovpn-panel/panel.db`; `sudo bash install.sh --update` also backs it up automatically. |
| Create or revoke certificates from the panel | `sudo ovpn-panel -install-managed` (below). Optional; the panel stays read-only until you do it. |
| Let the panel run its own PKI | Only for a *new* VPN server with no PKI: choose "new PKI" in the installer. It is not meant for a server that already has Easy-RSA. |

## Issuing and revoking certificates (optional)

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
