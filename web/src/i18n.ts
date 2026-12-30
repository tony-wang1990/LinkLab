export type Lang = "en" | "zh";

const dict: Record<string, { en: string; zh: string }> = {
  // Navigation
  "nav.monitor": { en: "Monitor", zh: "监控" },
  "nav.operate": { en: "Operate", zh: "运维" },
  "nav.overview": { en: "Overview", zh: "网络总览" },
  "nav.topology": { en: "Topology", zh: "网络拓扑" },
  "nav.devices": { en: "Devices", zh: "终端与无线" },
  "nav.nodes": { en: "Nodes & VPS", zh: "节点与 VPS" },
  "nav.diagnostics": { en: "Quality & Failover", zh: "质量与切换" },
  "nav.policies": { en: "Policies", zh: "网络策略" },
  "nav.updates": { en: "Updates & Ops", zh: "一键更新" },
  "nav.history": { en: "History & Audit", zh: "时间轴与审计" },
  "nav.settings": { en: "Settings & Backup", zh: "设置与备份" },

  // Top bar & Auth
  "demo.badge": { en: "Demo Mode · Simulated Data", zh: "演示模式 · 模拟数据" },
  "auth.signin": { en: "Sign in to LinkLab", zh: "登录 LinkLab" },
  "auth.setup": { en: "Initialize Administrator", zh: "初始化管理员账户" },
  "auth.username": { en: "Username", zh: "用户名" },
  "auth.password": { en: "Password", zh: "密码" },
  "auth.remember": { en: "Remember this device (30 days)", zh: "记住此设备（30 天免登录）" },
  "auth.submit.login": { en: "Sign in", zh: "登录" },
  "auth.submit.setup": { en: "Create Admin Account", zh: "创建管理员" },
  "auth.logout": { en: "Sign out", zh: "退出登录" },
  "role.admin": { en: "Admin", zh: "管理员" },
  "role.viewer": { en: "Read-Only", zh: "只读" },
  "search.placeholder": { en: "Search pages, nodes, devices…", zh: "搜索页面、节点、终端…" },

  // Common
  "common.live": { en: "Live", zh: "实时" },
  "common.paused": { en: "Paused", zh: "已暂停" },
  "common.confirm": { en: "Confirm", zh: "确认执行" },
  "common.cancel": { en: "Cancel", zh: "取消" },
  "common.close": { en: "Close", zh: "关闭" },
  "common.save": { en: "Save", zh: "保存" },
  "common.refresh": { en: "Refresh", zh: "刷新" },
  "common.export": { en: "Export", zh: "导出" },
  "common.all": { en: "All", zh: "全部" },
  "common.active": { en: "Active", zh: "主用" },
  "common.standby": { en: "Standby", zh: "备用" },
  "common.online": { en: "Online", zh: "在线" },
  "common.offline": { en: "Offline", zh: "离线" },
  "common.unsupported": { en: "Unsupported", zh: "不支持" },
  "common.unbound": { en: "Unbound", zh: "未绑定" },
  "common.missing": { en: "Missing", zh: "缺测" },
  "common.simulated": { en: "Simulated", zh: "模拟" },
  "common.inspect": { en: "Inspect", zh: "查看详情" },
  "common.manage": { en: "Manage", zh: "管理" },
  "common.add": { en: "Add", zh: "添加" },
  "common.delete": { en: "Delete", zh: "删除" },
  "common.actions": { en: "Actions", zh: "操作" },
  "common.status": { en: "Status", zh: "状态" },
  "common.source": { en: "Source", zh: "来源" },
  "common.viewerLocked": { en: "Read-only account cannot perform this action", zh: "只读账号无权执行此操作" },
  "common.clientsOnline": { en: "clients online", zh: "在线终端" },
  "common.initializing": { en: "Initializing", zh: "初始化中" },
  "common.loading": { en: "Loading telemetry…", zh: "正在加载遥测数据…" },

  // Overview
  "ov.throughput": { en: "Live WAN Throughput", zh: "WAN 实时吞吐" },
  "ov.upload": { en: "Upload", zh: "上行" },
  "ov.download": { en: "Download", zh: "下行" },
  "ov.today": { en: "Today Traffic", zh: "今日流量" },
  "ov.week": { en: "7-Day Traffic", zh: "本周流量" },
  "ov.month": { en: "Month Traffic", zh: "本月流量" },
  "ov.peak": { en: "Peak", zh: "峰值" },
  "ov.connections": { en: "Connections", zh: "活跃连接" },
  "ov.memory": { en: "Memory", zh: "内存" },
  "ov.disk": { en: "Disk (/)", zh: "磁盘 (/)" },
  "ov.health": { en: "Network Health", zh: "网络健康" },
  "ov.gateway": { en: "Gateway System", zh: "网关系统" },
  "ov.activeExit": { en: "Active Exit", zh: "当前出口" },
  "ov.activeEgressV4": { en: "Active Egress IPv4", zh: "实际出口 IPv4" },
  "ov.activeEgressV6": { en: "Active Egress IPv6", zh: "实际出口 IPv6" },
  "ov.standbys": { en: "Healthy Standbys", zh: "可用备用节点" },
  "ov.wireless": { en: "Wireless & AP Status", zh: "无线与 AP 状态" },
  "ov.rssiDensity": { en: "Wi-Fi Signal Density", zh: "无线信号分布" },
  "ov.topDevices": { en: "Top Devices", zh: "流量排行" },
  "ov.recentAlerts": { en: "Recent Events & Alerts", zh: "近期事件与告警" },
  "ov.quickSwitch": { en: "Switch Exit", zh: "切换出口" },
  "ov.checkUpdates": { en: "updates available", zh: "项更新可用" },
  "ov.unackedAlerts": { en: "unacknowledged alert(s) require attention", zh: "条未确认告警待处理" },
  "ov.noNodes": { en: "No remote exits registered yet. Add VPS nodes or import yamabiko.toml.", zh: "尚未添加远端出口节点，可新增 VPS 或导入 yamabiko.toml。" },
  "ov.noAPs": { en: "No AP adapters configured. Stock routers without SSH/ubus remain truthfully marked unsupported.", zh: "未配置 AP 适配器。无 SSH/ubus 的原厂路由将如实标记为不支持。" },
  "ov.noEvents": { en: "No recorded events yet.", zh: "暂无事件记录。" },
  "ov.noDevices": { en: "No LAN neighbors discovered yet.", zh: "暂未发现局域网终端。" },
  "ov.device": { en: "Device", zh: "设备" },
  "ov.connection": { en: "Connection", zh: "连接方式" },
  "ov.liveRate": { en: "Live Rate", zh: "实时速率" },
  "ov.timeline": { en: "Timeline", zh: "时间轴" },
  "ov.clients": { en: "Clients", zh: "终端" },

  // Topology
  "topo.graph": { en: "Interactive Graph", zh: "交互拓扑" },
  "topo.floorplan": { en: "Floor Plan", zh: "户型图" },
  "topo.addLink": { en: "Add Link", zh: "添加连线" },
  "topo.collapseClients": { en: "Collapse Clients", zh: "折叠终端" },
  "topo.expandClients": { en: "Expand Clients", zh: "展开终端" },
  "topo.legendSolid": { en: "Solid · Auto / Confirmed", zh: "实线 · 自动/已确认" },
  "topo.legendDashed": { en: "Dashed · Planned", zh: "虚线 · 规划中" },
  "topo.legendTunnel": { en: "Active Tunnel", zh: "主用隧道" },

  // Devices
  "dev.client": { en: "Client", zh: "终端" },
  "dev.uplink": { en: "Uplink", zh: "接入点" },
  "dev.signal": { en: "Signal", zh: "信号" },
  "dev.liveActivity": { en: "Live Activity", zh: "实时流量" },
  "dev.control": { en: "Control", zh: "管控" },
  "dev.unrestricted": { en: "Unrestricted", zh: "未限制" },

  // Nodes
  "nodes.registered": { en: "registered", zh: "已纳管" },
  "nodes.add": { en: "Add Node", zh: "新增节点" },
  "nodes.import": { en: "Import Yamabiko", zh: "导入 Yamabiko" },
  "nodes.pairing": { en: "Pairing Token", zh: "配对令牌" },
  "nodes.gwStats": { en: "Gateway Tunnel Stats", zh: "网关隧道统计" },
  "nodes.vpsStats": { en: "VPS Server Stats", zh: "VPS 服务端统计" },
  "nodes.probeStats": { en: "Independent Probe", zh: "独立探针统计" },
  "nodes.ledger": { en: "Traffic Ledger", zh: "独立流量账本" },
  "nodes.stabilityCompare": { en: "Stability Comparison (RTT)", zh: "稳定性对比 (RTT)" },

  // Updates
  "upd.title": { en: "Verified Updates & Remote Ops", zh: "签名校验更新与远程运维" },
  "upd.notifyPolicy": { en: "Notify-Only by default: LinkLab never upgrades production devices without explicit confirmation.", zh: "默认仅自动发现：未经管理员明确确认，绝不擅自升级生产设备。" },
  "upd.checkNow": { en: "Check Official Releases", zh: "检查官方新版本" },
  "upd.fleetRollout": { en: "Staged Fleet Update (Standby First)", zh: "分批更新全部 VPS（备用优先）" },
  "upd.failureDrill": { en: "Run Rollback Drill (Demo)", zh: "运行回滚演练（演示）" },
  "upd.updateGw": { en: "Update Gateway", zh: "更新网关客户端" },
  "upd.updateNode": { en: "Update Node", zh: "更新此节点" },
  "upd.rolloutOrder": { en: "Fleet Rollout Order (Standby First → Active Last)", zh: "集群更新顺序（备用优先 → 主用最后）" },
  "upd.jobs": { en: "Rollout History & Verification Logs", zh: "更新任务与校验日志" },

  // Settings
  "set.backups": { en: "Backups", zh: "备份与恢复" },
  "set.sessions": { en: "Sessions & Users", zh: "会话与用户" },
  "set.capabilities": { en: "Capabilities", zh: "能力探测" },
  "set.appearance": { en: "Security & UI", zh: "安全与界面" },
  "set.users": { en: "Users & Roles", zh: "用户与权限" },
};

export function createT(lang: Lang) {
  return (key: string, fallback?: string): string => {
    const entry = dict[key];
    if (!entry) return fallback ?? key;
    return entry[lang] || entry.en;
  };
}
