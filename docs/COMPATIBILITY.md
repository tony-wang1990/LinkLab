# Compatibility Matrix

LinkLab dynamically probes runtime capabilities on startup. Unsupported features are honestly disabled in the UI with exact reasons.

| Target Environment | Architecture | Telemetry & UI | Device Controls | Wireless Telemetry | Protocol Control | Verification Status |
| --- | --- | --- | --- | --- | --- | --- |
| Standard Linux / Debian / Ubuntu | `amd64` | Full (`/proc`, `/sys`, `ip`, WAN calendar traffic totals in `gateway_traffic_daily`) | `nftables` (`inet linklab_guard`) pause, rate-limit, accounting, schedule & quota require `CAP_NET_ADMIN` + `nft` | Via AP adapter | Via socket/API adapter | Verified locally on Linux VM (`amd64`); live `nftables` packet enforcement pending |
| Debian 13 ARM64 SBCs (e.g. NanoPi R76S, R4S, R5S, R6S, R2S/R3S) | `arm64` | Full (static `CGO_ENABLED=0` binary) | `nftables` (`inet linklab_guard`) w/ non-root `AmbientCapabilities=CAP_NET_ADMIN` support | Via AP adapter | Yamabiko / WireGuard / Mihomo / sing-box | Cross-compiled static `aarch64` binary verified; **real hardware pending** |
| OpenWrt / ImmortalWrt Gateway | `arm64` / `amd64` | Read-only `/proc`, `/tmp/dhcp.leases`, `ubus` | Coexists via isolated `inet linklab_guard` (`paused_macs`, `rate_limit`, `accounting` chains) | Native `iwinfo` / SSH adapter | External `yamabiko` / `mihomo` | Parser & rule-builder unit-tested; **real hardware pending** |
| ImmortalWrt / OpenWrt Wireless AP | AP node | Read-only SSH (`iwinfo`, `iw station dump`) | N/A | Band, CH, RSSI, roaming | N/A | Parser implemented; **real AP SSH pending** |
| Stock Vendor Router / AP (no SSH/API) | Any | Marked `generic_readonly` | N/A | Honestly marked `unsupported` | N/A | Design verified |
| Remote Linux VPS (`linklab-agent`) | `amd64` / `arm64` | CPU, Mem, Disk, NIC, `tsubasa-tun` control socket | Least-privilege verified updates only | N/A | Tsubasa v313.x / v314.x (same gen) | Unit + HTTP integration verified; **real VPS pending** |
| IPv6-Primary / Shared-IPv4 VPS | `amd64` / `arm64` | Full dual-stack metadata & badges | Same as above | N/A | Supported | Verified in Demo & model tests |

## Production Runtime Capabilities (`v0.2.0`)

- **Gateway & Per-Device Traffic Accounting**: Counter-reset-safe daily/weekly/monthly WAN totals (`gateway_traffic_daily`, 0-delta baseline on first sample) and optional per-MAC `nftables` byte counters + live bps deltas (`device_traffic_counters`).
- **Automated Device Enforcement Loop**: Quiet-hours schedule (`schedule_json`, same-day/overnight/weekday/weekend windows) and daily quota (`daily_quota_mb`) enforcement via `inet linklab_guard` when `CAP_NET_ADMIN` + `nft` are present; preserves saved manual `paused` flag and refuses protected gateway/AP MACs.
- **Explainable Failover Loop**: Real SQLite probe window stats (`JitterMs`, `LossPct`, `Availability24h`, `Availability7d`, `HealthScore`) with TCP fallback probes for registered enabled nodes. Defaults to `manual` (recommend-only); switching to `auto` executes read-back-verified exit switches sharing a single cooldown clock with manual switches.
- **Reverse-Proxy & Diagnostics Hardening**: `X-Forwarded-Host` origin verification and `X-Forwarded-Proto: https` cookie `Secure` flag (`X-Frame-Options: DENY` and `SameSite=Lax` enforced in production; relaxed only in explicit `--demo` mode). Optional `egress_check_url` enables a 3s plain-text egress IP diagnostic check (empty/disabled by default). Docker Compose binds `0.0.0.0:8420` inside the container while publishing `127.0.0.1:8420:8420` on the host.

## Supported Protocol Cores

- **Yamabiko / Tsubasa** (First-class): HTTP-over-Unix-socket control plane (`/status`, `/nodes`, `/flows`, `/switch` with read-back verification), secret-safe `yamabiko.toml` / `tsubasa://` importer, Ed25519 + SHA-256 verified updates, protocol generation check (`major/10`).
- **WireGuard** (Read-only adapter): `wg show all dump` parser (interface/peer status, handshake freshness, traffic counters, flows) and secret-stripping `wg-quick` INI importer (`ParseWGDump` / `ParseWGConfig` unit-tested; **live daemon pending**).
- **Mihomo / sing-box** (Clash-compatible REST API adapter): `/version`, `/proxies`, `/proxies/{name}/delay`, `/connections`, `PUT /proxies/{group}` with `GET` read-back verification, plus secret-stripping `ParseMihomoYAML` / `ParseSingBoxJSON` importers (mock-API integration tested; **live daemon pending**).
