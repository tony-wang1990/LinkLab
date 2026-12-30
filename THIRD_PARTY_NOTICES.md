# Third-Party Notices & Licensing

LinkLab itself is licensed under the [MIT License](LICENSE).

## Clean-Room & Upstream Integration Boundaries

LinkLab does **not** incorporate source code from `AFK-in-RL/yamabiko`, `AFK-in-RL/tsubasa`, or `gnacho/netpulse`:

- **[AFK-in-RL/yamabiko](https://github.com/AFK-in-RL/yamabiko)** — Licensed under **PolyForm Noncommercial License 1.0.0**. Integrated strictly as an external binary via its documented local HTTP/Unix-socket control interface and official release archives.
- **[AFK-in-RL/tsubasa](https://github.com/AFK-in-RL/tsubasa)** — Licensed under **PolyForm Noncommercial License 1.0.0**. Integrated strictly as an external binary via its documented local Unix-socket control interface and signed GitHub Releases (`SHA256SUMS-<ver>` + Ed25519 `.sig`).
- **[gnacho/netpulse](https://github.com/gnacho/netpulse)** — Licensed under **AGPL-3.0**. Studied solely as a high-level UX reference (no source code copied).
- **[imetn/homelab-os](https://github.com/imetn/homelab-os)** — Licensed under **MIT License** (Copyright (c) 2026 HomeLab OS contributors). Product maturity, information-density patterns, bidirectional throughput visualization semantics (upload blue / download green), and porcelain-light / graphite-dark aesthetic discipline informed LinkLab's independent design system.

## Direct Runtime Dependencies

- `modernc.org/sqlite` — BSD-3-Clause
- `golang.org/x/crypto` — BSD-3-Clause
- `gopkg.in/yaml.v3` — MIT / Apache-2.0
- `github.com/BurntSushi/toml` — MIT
- `react`, `react-dom` — MIT
- `lucide-react` — ISC
