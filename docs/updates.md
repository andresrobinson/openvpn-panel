# Updates and releases

Checking for, installing and publishing updates.

## Updating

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
