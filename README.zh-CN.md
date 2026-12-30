# LinkLab

**开源、自托管的家庭网络与轻量级基础设施管理平台。**  
*看得清 · 管得动 · 修得好 · 用得省心*

[English](README.md) | 简体中文

LinkLab 将家庭网关健康、交互式拓扑、局域网与无线终端、多台远端 VPS 独立监测、可解释故障切换、策略草稿与自动回滚、历史时间轴，以及**基于 Ed25519 签名的分批一键更新**整合进一个轻量级静态 Go 程序与内置 Web 控制台。

> **数据真实与演示说明**：生产模式（`linklab serve`）**绝不伪造数据**——缺测、不支持或未绑定的字段一律显示为 `—` 并附带来源与采集时间说明。下方截图来自显式开启的 `--demo` 演示模式，全部使用 **RFC 5737 / RFC 3849 文档保留地址**（`192.0.2.x`、`198.51.100.x`、`203.0.113.x`、`2001:db8::/32`）。

![LinkLab 中文总览](docs/images/overview-zh.png)

## 核心特性

- **通用核心与能力探测**：不写死任何硬件型号、网口名称、IP、地区或节点数量。自动探测 `/proc`、`/sys`、`iproute2`、`nftables`、`tc` 与 `CAP_NET_ADMIN` 权限，支持什么就显示什么。
- **多节点独立监测与流量账本**：支持无限动态增删 VPS 节点（包含 **IPv6 为主 / 共享 IPv4 出口**节点）。严格区分「网关隧道统计」「VPS 服务端统计（`linklab-agent`）」「独立探针统计」以及按口径分离的日/周/月流量账本。
- **签名校验一键更新（核心亮点）**：默认仅自动发现新版本（`auto_install: false`），经管理员确认后验证 Ed25519 签名（`SHA256SUMS-<ver>.sig`）、SHA-256 哈希、ELF 架构与 `-version` 冒烟检测，备份原程序并原子替换。**集群更新严格遵循「备用节点优先逐台更新 → 主用节点最后」**，任意节点失败立即自动回滚并停止后续步骤。
- **可解释自动故障切换**：透明的 0–100 综合评分（延迟 40 + 丢包 35 + 抖动 15 + 24h 稳定性 10），内置迟滞、冷却窗口、固定主用保护及切换后新连接校验与旧连接连续性说明。
- **安全与轻量**：无外部数据库依赖、无强制云账号、`CGO_ENABLED=0` 零依赖静态二进制，内置 Argon2id + HttpOnly 持久化会话（可选记住设备 30 天）+ CSRF + 管理员/只读权限分离。

## 架构总览

```mermaid
flowchart LR
  UI["React 19 控制台<br/>浅色/深色 · 中/英文 · 移动端底栏"] -->|HTTPS + HttpOnly 会话 + CSRF + SSE| API["LinkLab 服务端 (Go 1.24)<br/>单静态二进制"]
  API --> DB[("SQLite WAL<br/>前向安全迁移")]
  API --> CAP["能力探测"]
  API --> CORE["故障切换 · 策略 · 诊断 · 备份 · 更新"]
  CORE --> GW["网关适配器<br/>Linux/Debian · OpenWrt"]
  CORE --> AP["AP 适配器（只读）<br/>ImmortalWrt SSH · 通用只读"]
  CORE --> PROTO["协议适配器<br/>Yamabiko · WireGuard · Mihomo · sing-box"]
  CORE --> AGENT["linklab-agent（远端 VPS）<br/>Bearer 认证 · 签名原子更新"]
```

## 3 分钟快速开始

### 1. 本地体验演示模式（模拟数据）
```bash
git clone https://github.com/tony-wang1990/LinkLab.git
cd LinkLab
make demo
# 浏览器打开 http://127.0.0.1:8420
# 演示管理员：admin / linklab-demo   |   只读账号：viewer / linklab-viewer
```

### 2. 使用预编译静态发布包（生产环境）
```bash
tar -xzf linklab-0.1.0-linux-arm64.tar.gz   # x86 设备使用 linux-amd64
cd linklab-0.1.0-linux-arm64
sudo ./deploy/install.sh
sudo LINKLAB_ADMIN_PASSWORD='your-strong-password' /usr/local/bin/linklab init --data-dir /var/lib/linklab
sudo systemctl enable --now linklab
```

### 3. Docker Compose
```bash
docker compose -f deploy/docker/docker-compose.yml up -d
```

## 界面预览

| 深色模式总览 | 交互式网络拓扑 |
| --- | --- |
| ![深色总览](docs/images/overview-dark.png) | ![网络拓扑](docs/images/topology-light.png) |

| 节点与 VPS 三层独立统计 | 签名校验与分批更新 |
| --- | --- |
| ![节点管理](docs/images/nodes-light.png) | ![一键更新](docs/images/updates-light.png) |

| 终端与管控 | 手机端适配 (`390×844`) |
| --- | --- |
| ![终端管理](docs/images/devices-light.png) | ![手机端总览](docs/images/overview-mobile.png) |

## 文档导航

- [架构说明](docs/ARCHITECTURE.md)
- [兼容性矩阵](docs/COMPATIBILITY.md)（如实列出已验证与待实机验证项）
- [适配器开发指南](docs/ADAPTER_GUIDE.md)
- [安全设计](docs/SECURITY.md)
- [升级、回滚与灾难恢复](docs/UPGRADE_ROLLBACK.md)
- [验证与测试报告](docs/VERIFICATION.md)
- [参与贡献](CONTRIBUTING.md) · [第三方许可说明](THIRD_PARTY_NOTICES.md)

## 开源许可

本项目采用 [MIT License](LICENSE)。`AFK-in-RL/yamabiko` 与 `AFK-in-RL/tsubasa`（PolyForm Noncommercial 许可）仅作为外部二进制与控制接口协同运行，不包含其源码；详见 [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md)。
