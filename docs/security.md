# Security

What protects the panel, and the checks that gate public access.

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

## Public access and the security gate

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
