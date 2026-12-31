# LinkLab

**Open-source, self-hosted home network & lightweight infrastructure console.**  
*See clearly. Control safely. Recover fast. Run everywhere.*

English | [简体中文](README.zh-CN.md)

LinkLab unifies local gateway health, interactive topology, LAN & Wi-Fi clients, independent multi-VPS monitoring, explainable exit failover, policy drafts/rollbacks, event timelines, and **cryptographically verified standby-first updates** into a single lightweight static Go binary with an embedded React console.

> **Honest Scope & Demo Notice:** Production mode (`linklab serve`) **never** fabricates metrics — unsupported, unbound, or missing values always display as `—` with explicit source provenance. Screenshots below are captured from `--demo` mode using **RFC 5737 / RFC 3849 simulated documentation data** (`192.0.2.x`, `198.51.100.x`, `203.0.113.x`, `2001:db8::/32`).

![LinkLab Overview Light](docs/images/overview-light.png)

## Why LinkLab?

| Feature | LinkLab |
| --- | --- |
| **Generic Core + Capability Probing** | Zero hardcoded hardware, NICs, IPs, or node counts. Dynamically probes `/proc`, `/sys`, `iproute2`, `nftables`, `tc`, and `CAP_NET_ADMIN` — shows only what the host genuinely supports. |
| **Independent Multi-Node Telemetry** | Unlimited dynamic VPS registry (including **IPv6-primary / shared-IPv4** nodes). Strictly separates *Gateway Tunnel Stats*, *VPS Server Stats* (`linklab-agent`), *Independent Probes*, and *Per-Node Traffic Ledgers* (`day/week/month`). |
| **Verified One-Click Fleet Updates** | Ed25519 signature check over `SHA256SUMS-<ver>`, SHA-256 verification, ELF `e_machine` check, `-version` smoke test, atomic swap, **standby-first / active-last** rollout, automatic rollback & fail-fast halting. Notify-only by default. |
| **Explainable Failover** | Deterministic 0–100 scoring (`RTT 40 + Loss 35 + Jitter 15 + 24h Stability 10`) with hysteresis, cooldown, pinned-primary protection, and post-switch verification. |
| **Local-First & Tiny Footprint** | Zero external DB, zero cloud account, zero CGO (`modernc.org/sqlite` WAL). Single ~13 MB static binary for `linux/amd64` and `linux/arm64`. |

## Architecture

```mermaid
flowchart LR
  UI["React 19 Web Console<br/>Light/Dark · EN/中文 · Mobile Dock"] -->|HTTPS + HttpOnly Cookie + CSRF + SSE| API["LinkLab Server (Go 1.24)<br/>Single Static Binary"]
  API --> DB[("SQLite WAL<br/>Forward-Safe Migrations")]
  API --> CAP["Capability Prober"]
  API --> CORE["Failover · Policy · Diagnostics · Backup · Updater"]
  CORE --> GW["Gateway Adapters<br/>Linux/Debian · OpenWrt"]
  CORE --> AP["AP Adapters (Read-Only)<br/>ImmortalWrt SSH · Generic"]
  CORE --> PROTO["Protocol Adapters<br/>Yamabiko · WireGuard · Mihomo · sing-box"]
  CORE --> AGENT["linklab-agent (Remote VPS)<br/>Bearer Auth · Verified Updates"]
```

## Quick Start (3 Minutes)

### Option 1: Try Demo Mode Immediately
```bash
git clone https://github.com/tony-wang1990/LinkLab.git
cd LinkLab
make demo
# Open http://127.0.0.1:8420
# Demo Admin: admin / linklab-demo   |   Read-Only: viewer / linklab-viewer
```

### Option 2: Prebuilt Release Binary (Production)
```bash
tar -xzf linklab-0.2.0-linux-arm64.tar.gz   # or linux-amd64
cd linklab-0.2.0-linux-arm64
sudo ./deploy/install.sh
sudo LINKLAB_ADMIN_PASSWORD='your-strong-password' /usr/local/bin/linklab init --data-dir /var/lib/linklab
sudo systemctl enable --now linklab
```

### Option 3: Docker Compose
```bash
docker compose -f deploy/docker/docker-compose.yml up -d
```

## Screenshots

| Dark Mode Overview | Interactive Topology |
| --- | --- |
| ![Overview Dark](docs/images/overview-dark.png) | ![Topology](docs/images/topology-light.png) |

| Nodes & VPS (3-Layer Stats) | Verified Updates (Standby-First) |
| --- | --- |
| ![Nodes](docs/images/nodes-light.png) | ![Updates](docs/images/updates-light.png) |

| Devices & Controls | Mobile (`390×844`) |
| --- | --- |
| ![Devices](docs/images/devices-light.png) | ![Mobile Overview](docs/images/overview-mobile.png) |

## Documentation

- [Architecture](docs/ARCHITECTURE.md)
- [Compatibility Matrix](docs/COMPATIBILITY.md) (honestly separates verified vs real-hardware pending)
- [Adapter Development Guide](docs/ADAPTER_GUIDE.md)
- [Security Model](docs/SECURITY.md)
- [Upgrade, Rollback & Disaster Recovery](docs/UPGRADE_ROLLBACK.md)
- [Verification Report](docs/VERIFICATION.md)
- [Contributing](CONTRIBUTING.md) · [Third-Party Notices](THIRD_PARTY_NOTICES.md)

## License

MIT License — see [LICENSE](LICENSE). External integrations with `AFK-in-RL/yamabiko` and `AFK-in-RL/tsubasa` (PolyForm Noncommercial) operate strictly across binary/socket/release boundaries; see [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).
