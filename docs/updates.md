# Updates and releases

Checking for, installing and publishing updates.

## Updating

The panel can tell you a new release exists, and (once you enable it) start the install for you.
The web process itself never replaces its own binary.

- **Check:** *Settings → Updates → Check for updates* (or tick "check automatically once a day").
  A check is one anonymous request to the release server (GitHub); it sends no version, hostname or
  any detail about your server. It is off until you use it. Development builds cannot be compared.
- **Install from the panel (optional, enable once):** run this on the server one time:

  ```
  sudo ovpn-panel -install-updater
  ```

  It installs two small systemd units (`ovpn-panel-update.path` / `.service`). After that,
  *Settings → Maintenance → Updates* shows an **Install update** button when a newer release exists.
  It asks for your password again and is recorded in the audit log. Clicking it only drops a request
  file; the root unit then runs exactly the same verified update as `-install-update` (below) and
  reports progress back to the page, which reloads when it is done. The request names no file, URL
  or version, so a compromised web process cannot choose what gets installed. A build without an
  embedded release key can only install after you tick "accept a checksum-only update". The button
  installs published GitHub **releases** (a tag `vX.Y.Z`), not the latest source commit; to build from
  source use `install.sh --update`. Undo with `sudo ovpn-panel -install-rollback`.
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
