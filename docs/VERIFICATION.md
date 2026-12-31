# Verification Report (`v0.2.0`)

Date: 2026-12-30  
Environment: Ubuntu 24.04.5 LTS (`x86_64`, Linux VM), Go 1.24.3, Node.js v22.23.5, pnpm 12.21.0, Playwright (Python) / headless Chromium.

This report strictly separates **real local execution**, **isolated integration tests**, and **real-hardware verification still pending**. No untested hardware or live network mutation is claimed as verified.

---

## A. Real Local Linux Execution

### Static Analysis, Unit Tests & Race Detector
- `go vet ./...` — **PASS** (0 issues)
- `go test -count=1 -race ./...` — **PASS** (**33** test functions across **14** packages):
  - `cmd/linklab-agent` (1)
  - `internal/adapter/ap` (2)
  - `internal/adapter/gateway` (3 — `nftables` rate-limit rule builder & handle parser, JSON accounting parser, protected-MAC pause refusal)
  - `internal/adapter/protocol` (6 — Yamabiko, WireGuard dump/config, Mihomo & sing-box Clash API & importers)
  - `internal/api` (2 — Auth/RBAC/CSRF/truthfulness + node patch, AP add/delete, multi-format import, events `since`, settings persistence)
  - `internal/auth` (3 — persistent remembered sessions & revocation, secret redaction, `X-Forwarded-Host` / `X-Forwarded-Proto` & demo-only `SameSite=None` cookies)
  - `internal/backup` (1)
  - `internal/capability` (1)
  - `internal/diagnostics` (3 — host diagnostics, explicit `egress_check_url` pass/warn validation, controlled loopback speedtest)
  - `internal/failover` (1)
  - `internal/policy` (1)
  - `internal/store` (3 — forward migrations preserving rows, node traffic ledger reset safety, gateway & device counter-reset-safe accounting)
  - `internal/telemetry` (4 — quiet-hours same-day/overnight/weekend windows, effective pause/quota evaluation, gateway traffic totals + probe window `JitterMs`/`LossPct`/`Availability24h`/`HealthScore`, auto-failover manual vs auto vs cooldown loop)
  - `internal/updater` (2)
- Frontend `pnpm --dir web run test` (Vitest v3.2.7) — **PASS** (3/3 in `web/src/format.test.ts`)
- Frontend `pnpm --dir web run typecheck` (`tsc --noEmit`) — **PASS** (0 errors)
- Frontend `pnpm --dir web run build` (`vite build`) — **PASS** (`index-BdWk7WXF.js` 398.06 kB / 110.47 kB gzip, `index-CiNb_Akc.css` 16.13 kB / 3.61 kB gzip, embedded into `internal/api/webdist/` via `//go:embed`)

### Reproducible Static Packaging (`make package`, `CGO_ENABLED=0`)
| Archive | Size | Unpacked Binaries | ELF Verification | Local SHA-256 |
| --- | --- | --- | --- | --- |
| `linklab-0.2.0-linux-amd64.tar.gz` | 9.7 MB | `linklab` (13,615,288 B), `linklab-agent` (10,670,264 B) | Static stripped `x86-64` | `9f209e95abc049787d1e9be6ba11435aa9b28ba7bad5dc11e0ba1a8524767df4` |
| `linklab-0.2.0-linux-arm64.tar.gz` | 9.0 MB | `linklab` (12,910,776 B), `linklab-agent` (10,158,264 B) | Static stripped `ARM aarch64` | `6eb00d997722900ec2c90e1e5f81446616f8378a40a9690dd68d6401114a3e0f` |

`sha256sum -c SHA256SUMS` — **PASS** (`OK` for both archives).  
*(GitHub Release downloadable archives are rebuilt and attached by `.github/workflows/release.yml`; verify downloads against the `SHA256SUMS` file attached to the Release.)*

### Live Production Mode on Local Linux Host (`linklab serve`)
- Verified against real `/proc`, `/sys`, `iproute2`, and `statfs` on Ubuntu 24.04.5 LTS (`devbox`).
- Initialized genuine `gateway_traffic_daily` WAN counter baseline from `enp0s3` `/proc/net/dev` (`Today Traffic` / `7-Day Traffic` / `Month Traffic` report `0 B` cleanly rather than fabricating traffic), while keeping **all absent/unbound/unsupported fields as `—`** (temperature, IPv6 WAN, egress IPs, remote exits, per-client rate/totals without `CAP_NET_ADMIN` + `nft`). Zero simulated or fabricated numbers injected.
- Verified HTTP security header posture: production sets `X-Frame-Options: DENY` (`PROD_X_FRAME_OPTIONS='DENY'`); explicit `--demo` mode omits `X-Frame-Options` to support live preview framing (`DEMO_X_FRAME_OPTIONS=''`).

### Headless Chromium UI & Full Interactive Regression (Playwright)
- **0 unexpected console errors, 0 page errors, 0 horizontal overflow** across:
  - Desktop `1440×900`: Overview (light/dark/ZH), Topology, Devices, Nodes & VPS, Quality & Failover, Policies, Updates & Ops, History & Audit, Settings & Backup, Production Overview.
  - Tablet `1194×834` and Mobile `390×844`: `QA_OVERFLOWS=0`, mobile bottom navigation dock verified, screenshots visually inspected (`overview-light.png`, `overview-dark.png`, `overview-mobile.png`, `prod-overview.png`).
- Remembered persistent session cookie (`HttpOnly; SameSite=Lax`) survived full browser reload; API confirmed `version: "0.2.0"` and `demo_mode: true`/`false`.
- `viewer` RBAC account enforced read-only access live (`POST /api/v1/nodes` returned expected `403 Forbidden` — the sole console log emitted during the test run).
- Privacy audit scanned **113** repository files — **0 findings** (no private keys, tokens, real public IPs, or personal MAC addresses).

---

## B. Isolated Integration Tests (Loopback / Unix Sockets / Temp Dirs)

- **Gateway WAN & per-device traffic accounting (`TestGatewayAndDeviceTrafficCountersResetSafe`, `TestBuildTrafficTotalsAndNodeProbeWindow`)**: Verified SQLite migration v3 (`gateway_traffic_daily`, `device_traffic_counters`), 0-delta baseline rows on first observation, counter-reset/reboot safety, and live aggregation into `TrafficTotals`.
- **`nftables` rate-limiting, accounting & `CAP_NET_ADMIN` (`TestBuildRateLimitRulesAndHandleParser`, `TestParseNFTAccountingJSON`, `TestProtectedMACRefusesPause`)**: Verified Mbps-to-`kbytes/second` rule generation, `# handle N` deletion parsing, `nft -j` byte counter parsing, `HasCapNetAdmin()` capability check (supports non-root `AmbientCapabilities=CAP_NET_ADMIN`), and gateway/AP MAC lockout refusal. `CapDeviceRateLimit` is gated on `nftables` + `CAP_NET_ADMIN`.
- **Quiet-hours schedule, daily quota & auto-failover loop (`TestIsInQuietWindow`, `TestEffectiveDevicePaused`, `TestEvaluateAndApplyFailover`)**: Verified same-day, overnight wrap-around, weekday/weekend schedules, daily quota triggers, real probe window metrics (`JitterMs`, `LossPct`, `Availability24h`, `Availability7d`, `HealthScore`), `manual` recommend-only default, `auto` verified exit switch with DB read-back & shared cooldown clock.
- **Reverse-proxy auth & framing hardening (`TestSameOriginForwardedHostAndCookies`)**: Verified `X-Forwarded-Host` origin checks, `X-Forwarded-Proto: https` `Secure` cookie flag, and `SameSite=None` restricted strictly to `--demo` + HTTPS (`Lax` in production).
- **Explicit egress IP diagnostics (`TestRunHostDiagnosticsWithEgress`)**: Verified 3s outbound IP-echo check runs only when `egress_check_url` is configured, validating plain-text IP (`pass`) vs non-IP responses (`warn`).
- **Yamabiko / WireGuard / Mihomo / sing-box adapters**: Verified Unix-socket exit switch & read-back, `wg show all dump` & `wg-quick` secret-stripping import, Clash-compatible REST API w/ `GET` read-back verification, and YAML/JSON secret-stripping importers.
- **`linklab-agent` + Tsubasa control plane, cryptographic updater, SQLite WAL, Auth/RBAC/CSRF, backup & failover/policy engines**: All passing under `-race`.

---

## C. Hardware & Real-Network Verification Pending

The following require user-managed target hardware/network deployment — **none were touched during development**:

1. **NanoPi R76S (`linux/arm64`, RK3576, 3 GB RAM, dual 2.5G NICs, Debian 13)**: Deployment, thermal sensors (`/sys/class/thermal`), dual-2.5G link speeds, and real `yamabiko` Unix-socket integration.
2. **ImmortalWrt AX3000T AP**: Live pinned-host-key SSH polling of `iwinfo` / `iw station dump`, roaming event timing, and real RSSI telemetry.
3. **Stock Xiaomi AX3000T Main Router**: Confirmation of read-only / `unsupported` behavior in live topology.
4. **Live Multi-VPS Tsubasa Fleet (incl. IPv6-primary / shared-IPv4 node)**: Pairing `linklab-agent` over TLS/private tunnel, per-node billing ledger validation, and live staged update rollout + `SIGHUP` reload.
5. **Kernel `nftables` Enforcement (`table inet linklab_guard`)**: Live packet-dropping pause/resume, `rate_limit` chain enforcement, `accounting` byte counters, quiet-hours/quota transitions, and `CAP_NET_ADMIN` admin-MAC lockout safeguard on a real forwarding gateway.
6. **Live GitHub Release Fetch & `egress_check_url`**: Downloading signed `AFK-in-RL/yamabiko` and `AFK-in-RL/tsubasa` releases over the internet and verifying against the upstream Ed25519 key in production.
7. **Other Hardware & Live Protocol Daemons**: NanoPi R2S/R3S/R4S/R5S/R6S/R7/R8, x86 soft routers, OpenWrt main-router deployments, and live WireGuard / Mihomo / sing-box daemons.
