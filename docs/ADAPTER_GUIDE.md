# Adapter Development Guide

LinkLab separates platform integration behind four small Go interfaces in [`internal/adapter/registry.go`](../internal/adapter/registry.go):

| Interface | Purpose | Existing Implementations |
| --- | --- | --- |
| `GatewayAdapter` | Host CPU/mem/disk/NIC telemetry, LAN client discovery, safe isolated firewall/QoS controls | `linux-debian`, `openwrt` |
| `APAdapter` | Read-only wireless radio & station telemetry (no blind mutations) | `immortalwrt_ssh`, `generic_readonly` |
| `ProtocolAdapter` | Active exit status, dynamic node probing, verified exit switching, config parsing | `yamabiko-tsubasa`, `wireguard`, `mihomo`, `sing-box` |
| `RemoteServerMetrics` / `AgentClient` | Independent per-VPS resource metrics and verified atomic updates | `linklab-agent` |

## Adding a Community Adapter

1. Implement the relevant interface under `internal/adapter/<category>/<name>.go`.
2. **Respect truthfulness**: return `model.Unsupported(...)` or `model.Unbound(...)` whenever hardware or permissions do not support a metric — never invent defaults or zero values.
3. **Protect credentials**: strip secrets inside `ParseConfig` and scrub errors with `config.RedactError`.
4. **Verify mutations**: every control or switch method must read back kernel/daemon state before reporting success.
5. **Add isolated integration tests**: test against a local Unix socket, `httptest.Server`, or fixture command output (e.g., `ParseIwinfoOutput`, `ParseStationDump`).
