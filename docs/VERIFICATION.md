# Verification Report (`v0.1.0`)

Date: 2026-12-30  
Environment: Ubuntu 24.04.5 LTS (`x86_64`, Linux VM), Go 1.24.3, Node.js v22.23.5, pnpm 12.21.0, Playwright 1.65.2 / Google Chrome 158.

This report strictly separates **real local execution**, **isolated integration tests**, and **real-hardware verification still pending**. No untested hardware or live network mutation is claimed as verified.

---

## A. Real Local Linux Execution

### Static Analysis, Unit Tests & Race Detector
- `go vet ./...` — **PASS** (0 issues)
- `go test -race ./...` — **PASS** (**16** test functions across **11** packages):
  - `cmd/linklab-agent` (1)
  - `internal/adapter/ap` (2)
  - `internal/adapter/protocol` (2)
  - `internal/api` (1)
  - `internal/auth` (2)
  - `internal/backup` (1)
  - `internal/capability` (1)
  - `internal/failover` (1)
  - `internal/policy` (1)
  - `internal/store` (2)
  - `internal/updater` (2)
- Frontend `pnpm run test` (Vitest v3.2.7) — **PASS** (3/3 in `web/src/format.test.ts`)
- Frontend `pnpm run typecheck` (`tsc --noEmit`) — **PASS** (0 errors)
- Frontend `pnpm run build` (`vite build`) — **PASS** (embedded into `internal/api/webdist/` via `//go:embed`)

### Reproducible Static Packaging (`make package`, `CGO_ENABLED=0`)
| Archive | Size | Unpacked Binaries | ELF Verification | SHA-256 |
| --- | --- | --- | --- | --- |
| `linklab-0.1.0-linux-amd64.tar.gz` | 9.7 MB | `linklab` (13.4 MB), `linklab-agent` (10.7 MB) | Static stripped `x86-64` | `97a925748210aa77df1d1444a21d8bd79431bcb49b478077eb436632b135bff4` |
| `linklab-0.1.0-linux-arm64.tar.gz` | 8.9 MB | `linklab` (12.7 MB), `linklab-agent` (10.2 MB) | Static stripped `ARM aarch64` | `2184d155d6c05a21f86433aa8e350a86b7130ee0c33516e57322a6a099e2a119` |

`sha256sum -c SHA256SUMS` — **PASS** (`OK` for both archives).

### Live Production Mode on Local Linux Host (`linklab serve`)
- Verified against real `/proc`, `/sys`, `iproute2`, and `statfs` on Ubuntu 24.04.5 LTS (`devbox`).
- Displayed genuine host data (`enp0s3` `192.168.0.2/30`, `sit0`, real CPU, RAM `1626 / 16010 MB`, Disk `14.7 / 97.9 GB`, neighbor MAC) while rendering **all absent/unbound fields as `—`** (temperature, IPv6 WAN, egress IPs, traffic totals, remote exits). Zero simulated or fabricated numbers injected.
- Measured runtime footprint (prior benchmark on this VM):
  - `linklab` idle RSS: **14.2 MB** (0.6% CPU); rises temporarily to **83.8 MB** post-login due to Argon2id `m=64MB` password KDF.
  - `linklab-agent` idle RSS: **7.5 MB** (0.0% CPU).

### Headless Chromium UI & Visual Verification (Playwright)
- **0 console errors, 0 page errors, 0 horizontal overflow** across:
  - Desktop `1440×900`: Overview (light/dark/ZH), Topology, Devices, Nodes & VPS, Quality & Failover, Policies, Updates & Ops, History & Audit, Settings & Backup, Production Overview.
  - Tablet `1194×834`: `doc 1194/1194`, `main 978/978`.
  - Mobile `390×844`: `doc 390/390`, `main 390/390` (demo pill moved below topbar with zero icon overlap; bottom navigation dock verified).
- Remembered persistent session cookie (`HttpOnly; SameSite=Lax`) survived full browser reload.
- `viewer` RBAC account enforced read-only access live.
- Interactive demo rollback drill verified visually on `UpdatesPage`: standby #1 (`fra-v6`) updated to `314.03`, standby #2 (`lax-01`) failed health check and automatically rolled back to `313.90`, remaining standbys (`phx-01`, `zrh-01`) and active primary (`chi-01`) halted untouched.
- Privacy audit confirmed zero real public IPs, personal MAC addresses, or secrets/private keys committed (only RFC 5737/3849 documentation ranges, `02:00:5e:*` synthetic MACs, dummy test passwords inside unit tests, and the public AFK-in-RL Ed25519 release verification key).

### Screenshots Captured (`docs/images/`)
- `overview-light.png`, `overview-dark.png`, `overview-zh.png`, `overview-mobile.png`
- `topology-light.png`, `devices-light.png`, `nodes-light.png`, `updates-light.png`

---

## B. Isolated Integration Tests (Loopback / Unix Sockets / Temp Dirs)

- **Yamabiko control plane (`TestYamabikoUnixSocketSwitchAndReadBack`)**: Mock HTTP-over-Unix-socket server serving `/status`, `/nodes`, `/switch`; verified active exit switch and read-back verification.
- **Yamabiko config importer (`TestParseYamabikoTOMLStripsSecrets`)**: Verified `tsubasa://` credentials are stripped during import.
- **`linklab-agent` + Tsubasa control plane (`TestAgentMetricsWithTsubasaControlSocket`)**: Verified Bearer-token authentication, host metrics collection, and `tsubasa-tun` Unix-socket `/v1/users` + `/v1/flows` reading.
- **Cryptographic updater (`TestVerifiedAtomicInstallAndRollback`, `TestFleetRolloutStandbyFirstAndFailFastHalt`)**: Ephemeral Ed25519 keypair signing `SHA256SUMS`, tamper rejection, ELF arch check, `-version` smoke test, backup + atomic replacement + automatic rollback, idempotency, and standby-first / active-last fleet halt on failure.
- **SQLite WAL & migrations (`TestMigrationPreservesExistingRows`, `TestNodeTrafficLedgerCounterResetSafe`)**: Forward-safe schema upgrades and counter-reset-safe delta accumulation.
- **Auth, RBAC, CSRF & backup (`TestAPIAuthRBACCSRFAndProductionTruthfulness`, `TestPersistentRememberedSessionAndRevocation`, `TestSecretRedaction`, `TestCreateDiffAndRestoreBackupWithSafetySnapshot`)**: Verified end-to-end against real `httptest` server and SQLite DB.
- **Failover & policy engines (`TestFailoverHysteresisCooldownAndPinnedProtection`, `TestAnalyzeDetectsInvalidCIDRAndUnsupportedCapability`)**: Verified explainable scoring, hysteresis, cooldown, pinned-primary protection, CIDR conflict detection, and capability gating.
- **OpenWrt wireless parsers (`TestParseIwinfoOutput`, `TestParseStationDump`)**: Verified against captured-format fixture outputs.

---

## C. Hardware & Real-Network Verification Pending

The following require explicit user confirmation and real target hardware/network access — **none were touched during development**:

1. **NanoPi R76S (`linux/arm64`, RK3576, 3 GB RAM, dual 2.5G NICs, Debian 13)**: Deployment, thermal sensors (`/sys/class/thermal`), dual-2.5G link speeds, and real `yamabiko` Unix-socket integration.
2. **ImmortalWrt AX3000T AP**: Live pinned-host-key SSH polling of `iwinfo` / `iw station dump`, roaming event timing, and real RSSI telemetry.
3. **Stock Xiaomi AX3000T Main Router**: Confirmation of read-only / `unsupported` behavior in live topology.
4. **Live Multi-VPS Tsubasa Fleet (incl. IPv6-primary / shared-IPv4 node)**: Pairing `linklab-agent` over TLS/private tunnel, per-node billing ledger validation, and live staged update rollout + `SIGHUP` reload.
5. **Kernel `nftables` Enforcement (`table inet linklab_guard`)**: Live packet-dropping pause/resume, rate-limiting, and `CAP_NET_ADMIN` admin-MAC lockout safeguard on a real forwarding gateway.
6. **Live GitHub Release Fetch**: Downloading signed `AFK-in-RL/yamabiko` and `AFK-in-RL/tsubasa` releases over the internet and verifying against the upstream Ed25519 key in production.
7. **Other Hardware Families**: NanoPi R2S/R3S/R4S/R5S/R6S/R7/R8, x86 soft routers, OpenWrt main-router deployments, WireGuard / Mihomo / sing-box live control sockets.
