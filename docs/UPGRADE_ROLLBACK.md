# Upgrade, Rollback & Disaster Recovery

## LinkLab Server Upgrades

1. Download the new release tarball (`linklab-<ver>-linux-<arch>.tar.gz`) and `SHA256SUMS`.
2. Verify checksum: `sha256sum -c SHA256SUMS --ignore-missing`.
3. Stop `linklab`, back up `/usr/local/bin/linklab` and `/var/lib/linklab/linklab.db`.
4. Replace `/usr/local/bin/linklab` atomically and start `linklab`.
5. Forward-safe transactional SQLite migrations preserve all historical telemetry, users, nodes, policies, and sessions automatically.

## Yamabiko / Tsubasa Verified Fleet Updates

LinkLab checks official GitHub releases in **notify-only** mode by default (`auto_install: false`). When an administrator explicitly triggers and confirms an update:

1. Fetches `SHA256SUMS-<ver>` and `SHA256SUMS-<ver>.sig`.
2. Verifies the detached Ed25519 signature against the published signing key.
3. Downloads the target archive and verifies its SHA-256 digest.
4. Extracts the binary safely (path-traversal guarded), checks ELF `e_machine`, and runs `-version`.
5. Saves a timestamped backup of the previous binary.
6. Replaces the binary atomically via `rename(2)`, reloads the service (`SIGHUP` for zero-drop where supported), and verifies running version & health.
7. For fleet rollouts, **ALL standby nodes run sequentially first; the active exit node runs LAST**. If any step fails, LinkLab immediately restores that node's backup binary, reloads, marks the step `rolled_back`, and **halts all remaining nodes**.

## Uninstall Without Breaking Your Network

Run `deploy/uninstall.sh`. By default it removes only the `linklab` binary and systemd unit while preserving `/etc/linklab` and `/var/lib/linklab` (use `PURGE=1` to delete data). Existing firewall, DNS, DHCP, routing, Yamabiko, and Tsubasa configs are untouched.
