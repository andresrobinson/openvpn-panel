# Troubleshooting

Common symptoms and what to check.

| Symptom | Check |
|---|---|
| Dashboard shows no connections | `sudo -u ovpn-panel test -r <status file> && echo ok`; the status file needs `status-version 2` or `3`; see the service log (`journalctl -u ovpn-panel -e`) |
| Certificates page empty | the PKI directory was not confirmed during installation, or `index.txt` is not readable by the service |
| Panel refuses public access | run `-security-gate` ([Security](security.md#public-access-and-the-security-gate)): it names each failed requirement |
| Service will not start | `journalctl -u ovpn-panel -e` |
| Usage graphs are empty | history is recorded from the first run of this version; connect a client and wait for the next 5-minute sample |
| Certificate actions fail | `journalctl -u ovpn-panel-pki -e`, and *Settings → Certificate management* lists each failed check |
| Revoked client still connected | revoking blocks the next connection; disconnect the current session on the server |
| `install.sh` fails while building | re-run with `--keep-build` and check the output; needs outbound HTTPS to github.com, go.dev and nodejs.org |
| Locked out of a bad 2FA setup | create another admin: `sudo -u ovpn-panel env ADMIN_PASSWORD=... /usr/local/bin/ovpn-panel -config /etc/ovpn-panel/panel.conf -create-admin NAME` |
