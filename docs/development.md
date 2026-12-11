# Development and roadmap

Building and testing the panel, and what is planned.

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
