# LinkLab Architecture

LinkLab uses a **generic core + dynamic capability prober + pluggable adapter** architecture so no hardware model, interface name, IP range, node count, or protocol path is ever hardcoded.

```mermaid
flowchart LR
  UI["Web Console (React 19 + Vanilla CSS)<br/>Desktop / Tablet / Mobile"] -->|HTTPS + Cookie Auth + CSRF + SSE| API["LinkLab API Server (Go 1.24)<br/>cmd/linklab"]
  API --> DB[("Embedded SQLite<br/>WAL + Versioned Migrations")]
  API --> CAP["Capability Prober<br/>/proc · /sys · ip · nft · tc · CAP_NET_ADMIN"]
  API --> CORE["Core Operational Engines<br/>Failover · Policy · Diagnostics · Backup · Updater"]
  CORE --> GW["Gateway Adapter<br/>Linux/Debian · OpenWrt/ImmortalWrt"]
  CORE --> AP["AP Adapter (Read-Only)<br/>ImmortalWrt SSH · Generic Read-Only"]
  CORE --> PROTO["Protocol Adapter<br/>Yamabiko · WireGuard · Mihomo · sing-box"]
  CORE --> AGENT["Remote VPS Adapter<br/>linklab-agent (HTTP/TLS Bearer)"]
  AGENT -->|Unix Socket| TSU["tsubasa-tun<br/>/v1/users · /v1/flows · SIGHUP"]
  PROTO -->|Unix Socket| YAM["yamabiko<br/>/status · /nodes · /switch"]
```

## Key Design Decisions

1. **Zero CGO Static Binaries**: Pure-Go `modernc.org/sqlite` enables single-command cross-compilation (`CGO_ENABLED=0`) for `linux/arm64` and `linux/amd64`.
2. **Data Provenance Contract (`Metric[T]`)**: Every telemetry value includes `value`, `unit`, `source`, `collected_at`, and `validity` (`ok | missing | stale | unsupported | unbound | simulated`). Production mode never fabricates or substitutes zeros for unavailable values.
3. **Isolated Enforcement**: Device pause controls operate strictly inside `table inet linklab_guard` rather than rewriting OpenWrt `fw4` or host firewall tables, with read-back verification and admin/gateway MAC protection.
4. **Separated Multi-Layer Node Telemetry**: Each VPS node maintains three strictly distinct data layers — `GatewayStats` (client-side tunnel), `ServerStats` (remote host via `linklab-agent`), and `ProbeStats` (active reachability/jitter/loss) — plus an independent per-node `node_traffic_ledger` keyed by `(node_id, day_utc, measurement_basis)`.
5. **Cryptographic Staged Updates**: `internal/updater` verifies Ed25519 signatures over `SHA256SUMS-<ver>`, validates SHA-256 digests, checks ELF `e_machine`, smoke-tests `-version`, backs up binaries, swaps atomically, and enforces **standby-first / active-last** rollout with automatic rollback and fail-fast halting.
