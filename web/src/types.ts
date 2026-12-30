export type Validity = "ok" | "missing" | "stale" | "unsupported" | "unbound" | "simulated";

export interface Metric<T> {
  value: T | null;
  unit?: string;
  source: string;
  collected_at: string;
  validity: Validity;
  note?: string;
}

export interface CapabilityItem {
  key: string;
  supported: boolean;
  mode: string;
  backend?: string;
  reason?: string;
}

export interface NetInterfaceInfo {
  name: string;
  role: string;
  mac?: string;
  ipv4?: string[];
  ipv6?: string[];
  oper_state: string;
  carrier: boolean;
  speed_mbps?: number;
  duplex?: string;
  mtu: number;
  driver?: string;
  is_wireless: boolean;
  source: string;
}

export interface CapabilityMatrix {
  os: string;
  distro: string;
  kernel: string;
  arch: string;
  hostname: string;
  board_model: string;
  cpu_model: string;
  cpu_cores: number;
  memory_total_mb: number;
  init_system: string;
  network_role: string;
  firewall_backend: string;
  qos_backend: string;
  dns_backend: string;
  dhcp_backend: string;
  can_manage_net: boolean;
  has_ipv4: boolean;
  has_ipv6: boolean;
  default_wan_if?: string;
  default_lan_if?: string;
  detected_interfaces: NetInterfaceInfo[];
  capabilities: Record<string, CapabilityItem>;
  detected_at: string;
  simulated?: boolean;
}

export interface InterfaceStats {
  name: string;
  role: string;
  oper_state: string;
  carrier: boolean;
  speed_mbps?: number;
  duplex?: string;
  mac?: string;
  ipv4?: string[];
  ipv6?: string[];
  rx_bps: number;
  tx_bps: number;
  rx_bytes: number;
  tx_bytes: number;
  rx_errors: number;
  tx_errors: number;
  rx_drops: number;
  tx_drops: number;
  source: string;
  validity: Validity;
  collected_at: string;
}

export interface GatewaySnapshot {
  hostname: string;
  board_model: string;
  os_distro: string;
  kernel: string;
  arch: string;
  uptime_sec: Metric<number>;
  cpu_percent: Metric<number>;
  memory_used_mb: Metric<number>;
  memory_total_mb: Metric<number>;
  disk_used_gb: Metric<number>;
  disk_total_gb: Metric<number>;
  temp_c: Metric<number>;
  thermal_sensors?: Array<{ name: string; temp_c: number }>;
  active_connections: Metric<number>;
  wan_rx_bps: Metric<number>;
  wan_tx_bps: Metric<number>;
  lan_rx_bps: Metric<number>;
  lan_tx_bps: Metric<number>;
  wan_ipv4: Metric<string>;
  wan_ipv6: Metric<string>;
  egress_ipv4: Metric<string>;
  egress_ipv6: Metric<string>;
  interfaces: InterfaceStats[];
  health: {
    score: number;
    grade: string;
    wan_score?: number;
    tunnel_score?: number;
    host_score?: number;
    wifi_score?: number;
    summary: string;
    validity: Validity;
    collected_at: string;
  };
}

export interface TrafficTotals {
  today_rx_bytes: Metric<number>;
  today_tx_bytes: Metric<number>;
  week_rx_bytes: Metric<number>;
  week_tx_bytes: Metric<number>;
  month_rx_bytes: Metric<number>;
  month_tx_bytes: Metric<number>;
  peak_rx_bps: Metric<number>;
  peak_tx_bps: Metric<number>;
}

export interface ThroughputPoint {
  ts: string;
  wan_rx_bps: number;
  wan_tx_bps: number;
  lan_rx_bps: number;
  lan_tx_bps: number;
  active_conns?: number;
  cpu_pct?: number;
  temp_c?: number;
  health_score?: number;
  source: string;
  validity: Validity;
}

export interface NodeRecord {
  id: string;
  name: string;
  region: string;
  host: string;
  port: number;
  protocol: string;
  ipv4?: string;
  ipv6?: string;
  ipv6_primary: boolean;
  shared_ipv4: boolean;
  enabled: boolean;
  role: "active" | "standby" | "disabled";
  pinned: boolean;
  agent_endpoint?: string;
  has_agent_token: boolean;
  version?: string;
  protocol_gen?: string;
  streams_mode?: boolean;
  notes?: string;
  created_at: string;
  updated_at: string;
}

export interface NodeTrafficLedger {
  node_id: string;
  period: "day" | "week" | "month";
  measurement_basis: string;
  upload_bytes: Metric<number>;
  download_bytes: Metric<number>;
  sampled_at: string;
}

export interface NodeView {
  node: NodeRecord;
  gateway_stats: {
    source: string;
    collected_at: string;
    active: boolean;
    rtt_ms: Metric<number>;
    min_rtt_ms: Metric<number>;
    loss_pct: Metric<number>;
    btlbw_mbps: Metric<number>;
    delivered: Metric<number>;
    recovered: Metric<number>;
    bytes_up: Metric<number>;
    bytes_down: Metric<number>;
    secured?: boolean;
    paths_count?: number;
    active_flows: Metric<number>;
  };
  server_stats: {
    source: string;
    collected_at: string;
    agent_bound: boolean;
    cpu_percent: Metric<number>;
    memory_pct: Metric<number>;
    memory_used_mb: Metric<number>;
    memory_total_mb: Metric<number>;
    disk_pct: Metric<number>;
    load1: Metric<number>;
    uptime_sec: Metric<number>;
    nic_rx_bps: Metric<number>;
    nic_tx_bps: Metric<number>;
    service_name?: string;
    service_state?: string;
    version?: string;
    streams_mode?: boolean;
    users_count: Metric<number>;
    flows_count: Metric<number>;
  };
  probe_stats: {
    source: string;
    collected_at: string;
    reachable: Metric<boolean>;
    rtt_ms: Metric<number>;
    jitter_ms: Metric<number>;
    loss_pct: Metric<number>;
    availability_24h: Metric<number>;
    availability_7d: Metric<number>;
    egress_ipv4: Metric<string>;
    egress_ipv6: Metric<string>;
    health_score?: number;
    consecutive_fails: number;
  };
  ledger: NodeTrafficLedger[];
}

export interface NodeHistoryPoint {
  sampled_at: string;
  source_kind: string;
  rtt_ms?: number;
  jitter_ms?: number;
  loss_pct?: number;
  reachable?: boolean;
  cpu_pct?: number;
  mem_pct?: number;
}

export interface DeviceControlPolicy {
  mac: string;
  paused: boolean;
  down_limit_mbps: number;
  up_limit_mbps: number;
  schedule_json?: string;
  daily_quota_mb: number;
  enforced_state: string;
  enforced_reason?: string;
  updated_at: string;
}

export interface DeviceRecord {
  mac: string;
  ip: string;
  ipv6?: string;
  hostname: string;
  alias?: string;
  group_name: string;
  device_type: string;
  vendor?: string;
  conn_type: string;
  ap_name?: string;
  ssid?: string;
  rssi_dbm?: number;
  tx_rate_mbps?: number;
  rx_rate_mbps?: number;
  online: boolean;
  first_seen: string;
  last_seen: string;
  notes?: string;
  live_rx_bps: Metric<number>;
  live_tx_bps: Metric<number>;
  sparkline?: number[];
  today_rx_bytes: Metric<number>;
  today_tx_bytes: Metric<number>;
  week_bytes: Metric<number>;
  month_bytes: Metric<number>;
  control: DeviceControlPolicy;
  source: string;
  validity: Validity;
}

export interface AccessPointInfo {
  id: string;
  name: string;
  adapter_type: string;
  host: string;
  model?: string;
  firmware?: string;
  status: string;
  uplink_speed_mbps?: number;
  radios?: Array<{
    band: string;
    channel: number;
    width_mhz: number;
    ssid: string;
    tx_power_dbm?: number;
    noise_dbm?: number;
    clients_count: number;
  }>;
  source: string;
  reason?: string;
  collected_at: string;
  simulated?: boolean;
}

export interface TopoNode {
  id: string;
  kind: string;
  label: string;
  subtitle?: string;
  status: string;
  origin: "auto_discovered" | "user_confirmed" | "planned";
  x?: number;
  y?: number;
  parent_id?: string;
  device_type?: string;
  conn_type?: string;
  ip?: string;
  mac?: string;
  node_id?: string;
  rssi_dbm?: number;
  live_rx_bps?: number;
  live_tx_bps?: number;
  provenance_note: string;
}

export interface TopoEdge {
  id: string;
  source: string;
  target: string;
  origin: "auto_discovered" | "user_confirmed" | "planned";
  medium: string;
  link_speed_mbps?: number;
  live_rx_bps?: number;
  live_tx_bps?: number;
  label?: string;
  status: string;
  provenance_note: string;
}

export interface TopologyGraph {
  nodes: TopoNode[];
  edges: TopoEdge[];
  has_floorplan: boolean;
  collected_at: string;
  simulated?: boolean;
}

export interface FailoverConfig {
  mode: "manual" | "auto";
  consecutive_failures_threshold: number;
  degraded_score_threshold: number;
  hysteresis_margin: number;
  cooldown_seconds: number;
  sample_window_size: number;
  recovery_streak_threshold: number;
  protect_pinned_primary: boolean;
  min_standby_reserve: number;
  management_cidr_guard: string;
  max_allowed_loss_pct: number;
}

export interface NodeScoreBreakdown {
  node_id: string;
  node_name: string;
  role: string;
  pinned: boolean;
  reachable: boolean;
  rtt_ms: number;
  jitter_ms: number;
  loss_pct: number;
  availability_pct: number;
  latency_score: number;
  loss_score: number;
  jitter_score: number;
  stability_score: number;
  total_score: number;
  consecutive_fails: number;
  eligible: boolean;
  disqualify_reason?: string;
}

export interface FailoverEvaluation {
  evaluated_at: string;
  active_node_id: string;
  active_node_name: string;
  recommended_node_id?: string;
  should_switch: boolean;
  in_cooldown: boolean;
  cooldown_remaining_sec: number;
  healthy_standbys: number;
  reason: string;
  recommended_action: string;
  candidates: NodeScoreBreakdown[];
}

export interface FailoverDecision {
  id: string;
  created_at: string;
  trigger_type: string;
  from_node_id: string;
  from_node_name?: string;
  to_node_id: string;
  to_node_name?: string;
  reason: string;
  new_conn_verified: boolean;
  old_conn_note: string;
  egress_before?: string;
  egress_after?: string;
  outcome: string;
  recommended_action?: string;
}

export interface DiagnosticCheck {
  key: string;
  label: string;
  status: string;
  summary: string;
  latency_ms?: number;
  suggestion?: string;
  source: string;
}

export interface DiagnosticReport {
  run_at: string;
  overall: string;
  checks: DiagnosticCheck[];
  simulated?: boolean;
}

export interface SpeedtestResult {
  id: string;
  started_at: string;
  finished_at?: string;
  mode: string;
  target_label: string;
  download_mbps?: number;
  upload_mbps?: number;
  latency_ms?: number;
  jitter_ms?: number;
  loss_pct?: number;
  egress_ip?: string;
  status: string;
  error_msg?: string;
  simulated?: boolean;
}

export interface PolicyRule {
  id: string;
  kind: string;
  name: string;
  enabled: boolean;
  priority: number;
  spec: Record<string, unknown>;
  status: "active" | "draft";
}

export interface PolicyPreview {
  has_changes: boolean;
  can_commit: boolean;
  conflicts: Array<{ severity: string; rule_name?: string; code: string; message: string }>;
  diffs: Array<{ action: string; rule_id: string; kind: string; name: string }>;
}

export interface TimelineEvent {
  id: number;
  ts: string;
  category: string;
  severity: string;
  actor: string;
  device_mac?: string;
  node_id?: string;
  title: string;
  summary: string;
  source: string;
  details_json?: string;
  acked: boolean;
}

export interface ComponentUpdateInfo {
  component: string;
  repo: string;
  current_version: string;
  latest_version: string;
  update_available: boolean;
  protocol_gen_ok: boolean;
  protocol_gen_note?: string;
  arch: string;
  asset_name?: string;
  signature_present: boolean;
  checksum_present: boolean;
  release_notes?: string;
  release_url?: string;
  published_at?: string;
  checked_at: string;
  error?: string;
  auto_install: boolean;
}

export interface UpdateJobStep {
  id: number;
  job_id: string;
  seq: number;
  node_id?: string;
  node_name: string;
  role_at_start: string;
  step_status: string;
  prev_version: string;
  new_version: string;
  sig_verified: boolean;
  sha256_verified: boolean;
  arch_verified: boolean;
  backup_path?: string;
  rollback_done: boolean;
  error_msg?: string;
  log_text?: string;
}

export interface UpdateJob {
  id: string;
  idempotency_key: string;
  target_scope: string;
  component: string;
  target_version: string;
  status: string;
  started_by: string;
  started_at: string;
  finished_at?: string;
  summary: string;
  steps: UpdateJobStep[];
}

export interface BackupMeta {
  id: string;
  created_at: string;
  created_by: string;
  label: string;
  trigger: string;
  redacted: boolean;
  size_bytes: number;
  sha256: string;
}

export interface SessionInfo {
  id: string;
  user_id: number;
  username: string;
  device_label: string;
  user_agent: string;
  ip_addr: string;
  remember_device: boolean;
  expires_at: string;
  last_seen_at: string;
  created_at: string;
  current: boolean;
}

export interface OverviewPayload {
  demo_mode: boolean;
  gateway: GatewaySnapshot;
  traffic: TrafficTotals;
  throughput: ThroughputPoint[];
  nodes: NodeView[];
  active_exit_id: string;
  active_exit_name: string;
  healthy_standbys: number;
  online_devices: number;
  total_devices: number;
  controlled_count: number;
  top_devices: DeviceRecord[];
  aps: AccessPointInfo[];
  recent_events: TimelineEvent[];
  unread_alerts: number;
  updates_available: number;
  capabilities: CapabilityMatrix;
  collected_at: string;
}

export interface AuthMe {
  user: { id: number; username: string; role: "admin" | "viewer" };
  session_id: string;
  csrf_token: string;
  remember_device: boolean;
  expires_at: string;
  demo_mode: boolean;
  version: string;
}
