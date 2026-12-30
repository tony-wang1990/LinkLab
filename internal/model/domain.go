package model

import "time"

// HealthBreakdown summarizes the composite health score transparently.
type HealthBreakdown struct {
	Score        int            `json:"score"` // 0..100
	Grade        string         `json:"grade"` // healthy | degraded | critical | unknown
	WANScore     *int           `json:"wan_score,omitempty"`
	TunnelScore  *int           `json:"tunnel_score,omitempty"`
	HostScore    *int           `json:"host_score,omitempty"`
	WiFiScore    *int           `json:"wifi_score,omitempty"`
	Summary      string         `json:"summary"`
	Validity     Validity       `json:"validity"`
	CollectedAt  time.Time      `json:"collected_at"`
}

// InterfaceStats captures real-time traffic and link state for one NIC.
type InterfaceStats struct {
	Name        string   `json:"name"`
	Role        string   `json:"role"`
	OperState   string   `json:"oper_state"`
	Carrier     bool     `json:"carrier"`
	SpeedMbps   *int     `json:"speed_mbps,omitempty"`
	Duplex      string   `json:"duplex,omitempty"`
	MAC         string   `json:"mac,omitempty"`
	IPv4        []string `json:"ipv4,omitempty"`
	IPv6        []string `json:"ipv6,omitempty"`
	RxBps       float64  `json:"rx_bps"`
	TxBps       float64  `json:"tx_bps"`
	RxBytes     uint64   `json:"rx_bytes"`
	TxBytes     uint64   `json:"tx_bytes"`
	RxErrors    uint64   `json:"rx_errors"`
	TxErrors    uint64   `json:"tx_errors"`
	RxDrops     uint64   `json:"rx_drops"`
	TxDrops     uint64   `json:"tx_drops"`
	Source      string   `json:"source"`
	Validity    Validity `json:"validity"`
	CollectedAt time.Time `json:"collected_at"`
}

// ThermalSensor represents a single hardware temperature zone.
type ThermalSensor struct {
	Name  string  `json:"name"`
	TempC float64 `json:"temp_c"`
}

// GatewaySnapshot represents the live host & network status of the local gateway.
type GatewaySnapshot struct {
	Hostname          string           `json:"hostname"`
	BoardModel        string           `json:"board_model"`
	OSDistro          string           `json:"os_distro"`
	Kernel            string           `json:"kernel"`
	Arch              string           `json:"arch"`
	UptimeSec         Metric[int64]    `json:"uptime_sec"`
	CPUPercent        Metric[float64]  `json:"cpu_percent"`
	MemoryUsedMB      Metric[int64]    `json:"memory_used_mb"`
	MemoryTotalMB     Metric[int64]    `json:"memory_total_mb"`
	DiskUsedGB        Metric[float64]  `json:"disk_used_gb"`
	DiskTotalGB       Metric[float64]  `json:"disk_total_gb"`
	TempC             Metric[float64]  `json:"temp_c"`
	ThermalSensors    []ThermalSensor  `json:"thermal_sensors,omitempty"`
	ActiveConnections Metric[int64]    `json:"active_connections"`
	WANRxBps          Metric[float64]  `json:"wan_rx_bps"`
	WANTxBps          Metric[float64]  `json:"wan_tx_bps"`
	LANRxBps          Metric[float64]  `json:"lan_rx_bps"`
	LANTxBps          Metric[float64]  `json:"lan_tx_bps"`
	WANIPv4           Metric[string]   `json:"wan_ipv4"`
	WANIPv6           Metric[string]   `json:"wan_ipv6"`
	EgressIPv4        Metric[string]   `json:"egress_ipv4"`
	EgressIPv6        Metric[string]   `json:"egress_ipv6"`
	Interfaces        []InterfaceStats `json:"interfaces"`
	Health            HealthBreakdown  `json:"health"`
}

// TrafficTotals aggregates real measured traffic over calendar windows.
type TrafficTotals struct {
	TodayRxBytes Metric[uint64] `json:"today_rx_bytes"`
	TodayTxBytes Metric[uint64] `json:"today_tx_bytes"`
	WeekRxBytes  Metric[uint64] `json:"week_rx_bytes"`
	WeekTxBytes  Metric[uint64] `json:"week_tx_bytes"`
	MonthRxBytes Metric[uint64] `json:"month_rx_bytes"`
	MonthTxBytes Metric[uint64] `json:"month_tx_bytes"`
	PeakRxBps    Metric[float64] `json:"peak_rx_bps"`
	PeakTxBps    Metric[float64] `json:"peak_tx_bps"`
}

// ThroughputPoint is one time-series sample for the bidirectional chart.
type ThroughputPoint struct {
	Timestamp   time.Time `json:"ts"`
	WanRxBps    float64   `json:"wan_rx_bps"`
	WanTxBps    float64   `json:"wan_tx_bps"`
	LanRxBps    float64   `json:"lan_rx_bps"`
	LanTxBps    float64   `json:"lan_tx_bps"`
	ActiveConns *int64    `json:"active_conns,omitempty"`
	CPUPct      *float64  `json:"cpu_pct,omitempty"`
	TempC       *float64  `json:"temp_c,omitempty"`
	HealthScore *int      `json:"health_score,omitempty"`
	Source      string    `json:"source"`
	Validity    Validity  `json:"validity"`
}

// NodeRecord describes a dynamically registered remote VPS / exit node.
// Zero fixed count, region, or IP assumptions.
type NodeRecord struct {
	ID                 string    `json:"id"`
	Name               string    `json:"name"`
	Region             string    `json:"region"`
	Host               string    `json:"host"`
	Port               int       `json:"port"`
	Protocol           string    `json:"protocol"` // yamabiko-tsubasa | wireguard | mihomo | sing-box
	IPv4               string    `json:"ipv4,omitempty"`
	IPv6               string    `json:"ipv6,omitempty"`
	IPv6Primary        bool      `json:"ipv6_primary"`
	SharedIPv4         bool      `json:"shared_ipv4"`
	Enabled            bool      `json:"enabled"`
	Role               string    `json:"role"` // active | standby | disabled
	Pinned             bool      `json:"pinned"`
	AgentEndpoint      string    `json:"agent_endpoint,omitempty"`
	HasAgentToken      bool      `json:"has_agent_token"`
	SSHHost            string    `json:"ssh_host,omitempty"`
	SSHPort            int       `json:"ssh_port,omitempty"`
	SSHUser            string    `json:"ssh_user,omitempty"`
	SSHKeyPath         string    `json:"ssh_key_path,omitempty"`
	SSHHostKeyFP       string    `json:"ssh_host_key_fp,omitempty"`
	TsubasaControlSock string    `json:"tsubasa_control_sock,omitempty"`
	Version            string    `json:"version,omitempty"`
	ProtocolGen        string    `json:"protocol_gen,omitempty"`
	StreamsMode        *bool     `json:"streams_mode,omitempty"`
	Notes              string    `json:"notes,omitempty"`
	CreatedAt          time.Time `json:"created_at"`
	UpdatedAt          time.Time `json:"updated_at"`
}

// NodeGatewayStats captures what the local tunnel client (e.g. yamabiko) measures toward one node.
type NodeGatewayStats struct {
	Source         string          `json:"source"`
	CollectedAt    time.Time       `json:"collected_at"`
	Active         bool            `json:"active"`
	RTTMs          Metric[float64] `json:"rtt_ms"`
	MinRTTMs       Metric[float64] `json:"min_rtt_ms"`
	LossPct        Metric[float64] `json:"loss_pct"`
	BtlBwMbps      Metric[float64] `json:"btlbw_mbps"`
	Delivered      Metric[uint64]  `json:"delivered"`
	Recovered      Metric[uint64]  `json:"recovered"`
	BytesUp        Metric[uint64]  `json:"bytes_up"`
	BytesDown      Metric[uint64]  `json:"bytes_down"`
	Secured        *bool           `json:"secured,omitempty"`
	PathsCount     *int            `json:"paths_count,omitempty"`
	ActiveFlows    Metric[int64]   `json:"active_flows"`
}

// NodeServerStats captures independent telemetry collected directly from the remote VPS.
type NodeServerStats struct {
	Source        string          `json:"source"`
	CollectedAt   time.Time       `json:"collected_at"`
	AgentBound    bool            `json:"agent_bound"`
	CPUPercent    Metric[float64] `json:"cpu_percent"`
	MemoryPct     Metric[float64] `json:"memory_pct"`
	MemoryUsedMB  Metric[int64]   `json:"memory_used_mb"`
	MemoryTotalMB Metric[int64]   `json:"memory_total_mb"`
	DiskPct       Metric[float64] `json:"disk_pct"`
	Load1         Metric[float64] `json:"load1"`
	UptimeSec     Metric[int64]   `json:"uptime_sec"`
	NICRxBps      Metric[float64] `json:"nic_rx_bps"`
	NICTxBps      Metric[float64] `json:"nic_tx_bps"`
	ServiceName   string          `json:"service_name,omitempty"`
	ServiceState  string          `json:"service_state,omitempty"` // active | inactive | failed | unknown
	Version       string          `json:"version,omitempty"`
	StreamsMode   *bool           `json:"streams_mode,omitempty"`
	UsersCount    Metric[int64]   `json:"users_count"`
	FlowsCount    Metric[int64]   `json:"flows_count"`
}

// NodeProbeStats captures independent active probe results for one node.
type NodeProbeStats struct {
	Source            string          `json:"source"`
	CollectedAt       time.Time       `json:"collected_at"`
	Reachable         Metric[bool]    `json:"reachable"`
	RTTMs             Metric[float64] `json:"rtt_ms"`
	JitterMs          Metric[float64] `json:"jitter_ms"`
	LossPct           Metric[float64] `json:"loss_pct"`
	Availability24h   Metric[float64] `json:"availability_24h"`
	Availability7d    Metric[float64] `json:"availability_7d"`
	EgressIPv4        Metric[string]  `json:"egress_ipv4"`
	EgressIPv6        Metric[string]  `json:"egress_ipv6"`
	HealthScore       *int            `json:"health_score,omitempty"`
	ConsecutiveFails  int             `json:"consecutive_fails"`
}

// NodeTrafficLedger reports independent per-node upload/download accounting with explicit basis.
type NodeTrafficLedger struct {
	NodeID           string         `json:"node_id"`
	Period           string         `json:"period"` // day | week | month
	MeasurementBasis string         `json:"measurement_basis"` // vps_agent_nic | tsubasa_control | gateway_tunnel
	UploadBytes      Metric[uint64] `json:"upload_bytes"`
	DownloadBytes    Metric[uint64] `json:"download_bytes"`
	SampledAt        time.Time      `json:"sampled_at"`
}

// NodeView combines static registry info with strictly separated telemetry layers.
type NodeView struct {
	Node         NodeRecord          `json:"node"`
	GatewayStats NodeGatewayStats    `json:"gateway_stats"`
	ServerStats  NodeServerStats     `json:"server_stats"`
	ProbeStats   NodeProbeStats      `json:"probe_stats"`
	Ledger       []NodeTrafficLedger `json:"ledger"`
}

// NodeHistoryPoint holds one historical sample strictly tied to a node and source kind.
type NodeHistoryPoint struct {
	SampledAt  time.Time `json:"sampled_at"`
	SourceKind string    `json:"source_kind"` // gateway | server | probe
	RTTMs      *float64  `json:"rtt_ms,omitempty"`
	JitterMs   *float64  `json:"jitter_ms,omitempty"`
	LossPct    *float64  `json:"loss_pct,omitempty"`
	Reachable  *bool     `json:"reachable,omitempty"`
	CPUPct     *float64  `json:"cpu_pct,omitempty"`
	MemPct     *float64  `json:"mem_pct,omitempty"`
	RxBps      *float64  `json:"rx_bps,omitempty"`
	TxBps      *float64  `json:"tx_bps,omitempty"`
}

// DeviceControlPolicy tracks per-MAC network control settings and actual kernel enforcement state.
type DeviceControlPolicy struct {
	MAC            string    `json:"mac"`
	Paused         bool      `json:"paused"`
	DownLimitMbps  float64   `json:"down_limit_mbps"`
	UpLimitMbps    float64   `json:"up_limit_mbps"`
	ScheduleJSON   string    `json:"schedule_json,omitempty"` // JSON array of {days:[0..6], start:"22:00", end:"07:00", action:"pause"}
	DailyQuotaMB   int64     `json:"daily_quota_mb"`
	EnforcedState  string    `json:"enforced_state"` // active | pending | unsupported | error | none
	EnforcedReason string    `json:"enforced_reason,omitempty"`
	UpdatedAt      time.Time `json:"updated_at"`
}

// DeviceRecord represents a discovered LAN client.
type DeviceRecord struct {
	MAC          string              `json:"mac"`
	IP           string              `json:"ip"`
	IPv6         string              `json:"ipv6,omitempty"`
	Hostname     string              `json:"hostname"`
	Alias        string              `json:"alias,omitempty"`
	GroupName    string              `json:"group_name"`
	DeviceType   string              `json:"device_type"` // computer | phone | tablet | server | media | iot | router | ap | unknown
	Vendor       string              `json:"vendor,omitempty"`
	ConnType     string              `json:"conn_type"` // wired | wifi_5g | wifi_24g | wifi_6g | unknown
	APName       string              `json:"ap_name,omitempty"`
	SSID         string              `json:"ssid,omitempty"`
	RSSIdBm      *int                `json:"rssi_dbm,omitempty"`
	TxRateMbps   *int                `json:"tx_rate_mbps,omitempty"`
	RxRateMbps   *int                `json:"rx_rate_mbps,omitempty"`
	Online       bool                `json:"online"`
	FirstSeen    time.Time           `json:"first_seen"`
	LastSeen     time.Time           `json:"last_seen"`
	Notes        string              `json:"notes,omitempty"`
	LiveRxBps    Metric[float64]     `json:"live_rx_bps"`
	LiveTxBps    Metric[float64]     `json:"live_tx_bps"`
	Sparkline    []float64           `json:"sparkline,omitempty"` // net up/down history preview
	TodayRxBytes Metric[uint64]      `json:"today_rx_bytes"`
	TodayTxBytes Metric[uint64]      `json:"today_tx_bytes"`
	WeekBytes    Metric[uint64]      `json:"week_bytes"`
	MonthBytes   Metric[uint64]      `json:"month_bytes"`
	Control      DeviceControlPolicy `json:"control"`
	Source       string              `json:"source"`
	Validity     Validity            `json:"validity"`
}

// AccessPointRadio captures radio telemetry reported by an AP adapter.
type AccessPointRadio struct {
	Band          string `json:"band"` // 2.4G | 5G | 6G
	Channel       int    `json:"channel"`
	WidthMHz      int    `json:"width_mhz"`
	SSID          string `json:"ssid"`
	BSSID         string `json:"bssid,omitempty"`
	TxPowerDbm    *int   `json:"tx_power_dbm,omitempty"`
	NoiseDbm      *int   `json:"noise_dbm,omitempty"`
	ClientsCount  int    `json:"clients_count"`
}

// AccessPointInfo represents one AP/router managed or monitored via an AP adapter.
type AccessPointInfo struct {
	ID          string             `json:"id"`
	Name        string             `json:"name"`
	AdapterType string             `json:"adapter_type"` // immortalwrt_ssh | xiaomi_ssh | generic_readonly
	Host        string             `json:"host"`
	Model       string             `json:"model,omitempty"`
	Firmware    string             `json:"firmware,omitempty"`
	Status      string             `json:"status"` // online | offline | unsupported | error
	UplinkSpeed *int               `json:"uplink_speed_mbps,omitempty"`
	Radios      []AccessPointRadio `json:"radios,omitempty"`
	Source      string             `json:"source"`
	Reason      string             `json:"reason,omitempty"`
	CollectedAt time.Time          `json:"collected_at"`
	Simulated   bool               `json:"simulated,omitempty"`
}

// TopoNode is a node in the interactive topology graph.
type TopoNode struct {
	ID             string            `json:"id"`
	Kind           string            `json:"kind"` // modem | router | gateway | switch | ap | client | vps | exit
	Label          string            `json:"label"`
	Subtitle       string            `json:"subtitle,omitempty"`
	Status         string            `json:"status"` // online | degraded | offline | unknown | planned
	Origin         string            `json:"origin"` // auto_discovered | user_confirmed | planned
	X              *float64          `json:"x,omitempty"`
	Y              *float64          `json:"y,omitempty"`
	ParentID       string            `json:"parent_id,omitempty"`
	DeviceType     string            `json:"device_type,omitempty"`
	ConnType       string            `json:"conn_type,omitempty"`
	Band           string            `json:"band,omitempty"`
	IP             string            `json:"ip,omitempty"`
	MAC            string            `json:"mac,omitempty"`
	NodeID         string            `json:"node_id,omitempty"`
	RSSIdBm        *int              `json:"rssi_dbm,omitempty"`
	LiveRxBps      *float64          `json:"live_rx_bps,omitempty"`
	LiveTxBps      *float64          `json:"live_tx_bps,omitempty"`
	Meta           map[string]string `json:"meta,omitempty"`
	ProvenanceNote string            `json:"provenance_note"`
}

// TopoEdge connects two nodes in the topology graph with explicit origin.
type TopoEdge struct {
	ID             string   `json:"id"`
	Source         string   `json:"source"`
	Target         string   `json:"target"`
	Origin         string   `json:"origin"` // auto_discovered | user_confirmed | planned
	Medium         string   `json:"medium"` // ethernet | wifi_5g | wifi_24g | tunnel | unknown
	LinkSpeedMbps  *int     `json:"link_speed_mbps,omitempty"`
	LiveRxBps      *float64 `json:"live_rx_bps,omitempty"`
	LiveTxBps      *float64 `json:"live_tx_bps,omitempty"`
	Label          string   `json:"label,omitempty"`
	Status         string   `json:"status"` // active | standby | degraded | down | unknown
	ProvenanceNote string   `json:"provenance_note"`
}

// TopologyGraph is the canonical graph returned to the UI.
type TopologyGraph struct {
	Nodes       []TopoNode `json:"nodes"`
	Edges       []TopoEdge `json:"edges"`
	HasFloorplan bool      `json:"has_floorplan"`
	CollectedAt time.Time  `json:"collected_at"`
	Simulated   bool       `json:"simulated,omitempty"`
}

// FailoverConfig controls the explainable, anti-flapping primary/standby selector.
type FailoverConfig struct {
	Mode                         string  `json:"mode"` // manual | auto
	ConsecutiveFailuresThreshold int     `json:"consecutive_failures_threshold"`
	DegradedScoreThreshold       int     `json:"degraded_score_threshold"`
	HysteresisMargin             int     `json:"hysteresis_margin"`
	CooldownSeconds              int     `json:"cooldown_seconds"`
	SampleWindowSize             int     `json:"sample_window_size"`
	RecoveryStreakThreshold      int     `json:"recovery_streak_threshold"`
	ProtectPinnedPrimary         bool    `json:"protect_pinned_primary"`
	MinStandbyReserve            int     `json:"min_standby_reserve"`
	ManagementCIDRGuard          string  `json:"management_cidr_guard"`
	MaxAllowedLossPct            float64 `json:"max_allowed_loss_pct"`
}

// NodeScoreBreakdown shows the exact arithmetic explaining why a candidate scored as it did.
type NodeScoreBreakdown struct {
	NodeID             string  `json:"node_id"`
	NodeName           string  `json:"node_name"`
	Role               string  `json:"role"`
	Pinned             bool    `json:"pinned"`
	Reachable          bool    `json:"reachable"`
	RTTMs              float64 `json:"rtt_ms"`
	JitterMs           float64 `json:"jitter_ms"`
	LossPct            float64 `json:"loss_pct"`
	AvailabilityPct    float64 `json:"availability_pct"`
	LatencyScore       float64 `json:"latency_score"`       // max 40
	LossScore          float64 `json:"loss_score"`          // max 35
	JitterScore        float64 `json:"jitter_score"`        // max 15
	StabilityScore     float64 `json:"stability_score"`     // max 10
	TotalScore         float64 `json:"total_score"`         // 0..100
	ConsecutiveFails   int     `json:"consecutive_fails"`
	Eligible           bool    `json:"eligible"`
	DisqualifyReason   string  `json:"disqualify_reason,omitempty"`
}

// FailoverEvaluation is returned by dry-run evaluate and live failover ticks.
type FailoverEvaluation struct {
	EvaluatedAt       time.Time            `json:"evaluated_at"`
	ActiveNodeID      string               `json:"active_node_id"`
	ActiveNodeName    string               `json:"active_node_name"`
	RecommendedNodeID string               `json:"recommended_node_id,omitempty"`
	ShouldSwitch      bool                 `json:"should_switch"`
	InCooldown        bool                 `json:"in_cooldown"`
	CooldownRemSec    int                  `json:"cooldown_remaining_sec"`
	HealthyStandbys   int                  `json:"healthy_standbys"`
	Reason            string               `json:"reason"`
	RecommendedAction string               `json:"recommended_action"`
	Candidates        []NodeScoreBreakdown `json:"candidates"`
}

// FailoverDecision records every attempted or completed exit switch with post-switch verification.
type FailoverDecision struct {
	ID                string               `json:"id"`
	CreatedAt         time.Time            `json:"created_at"`
	TriggerType       string               `json:"trigger_type"` // auto | manual
	FromNodeID        string               `json:"from_node_id"`
	FromNodeName      string               `json:"from_node_name,omitempty"`
	ToNodeID          string               `json:"to_node_id"`
	ToNodeName        string               `json:"to_node_name,omitempty"`
	Reason            string               `json:"reason"`
	Scores            []NodeScoreBreakdown `json:"scores"`
	NewConnVerified   bool                 `json:"new_conn_verified"`
	OldConnNote       string               `json:"old_conn_note"`
	EgressBefore      string               `json:"egress_before,omitempty"`
	EgressAfter       string               `json:"egress_after,omitempty"`
	Outcome           string               `json:"outcome"` // switched | failed | blocked | no_change
	RecommendedAction string               `json:"recommended_action,omitempty"`
}

// DiagnosticCheck is one step of a controlled network diagnostic run.
type DiagnosticCheck struct {
	Key        string   `json:"key"`
	Label      string   `json:"label"`
	Status     string   `json:"status"` // pass | warn | fail | unsupported
	Summary    string   `json:"summary"`
	LatencyMs  *float64 `json:"latency_ms,omitempty"`
	Detail     string   `json:"detail,omitempty"`
	Suggestion string   `json:"suggestion,omitempty"`
	Source     string   `json:"source"`
}

// DiagnosticReport aggregates a diagnostic run.
type DiagnosticReport struct {
	RunAt     time.Time         `json:"run_at"`
	Overall   string            `json:"overall"` // pass | warn | fail
	Checks    []DiagnosticCheck `json:"checks"`
	Simulated bool              `json:"simulated,omitempty"`
}

// SpeedtestResult records one controlled on-demand speedtest.
type SpeedtestResult struct {
	ID           string    `json:"id"`
	StartedAt    time.Time `json:"started_at"`
	FinishedAt   *time.Time `json:"finished_at,omitempty"`
	Mode         string    `json:"mode"` // lan | wan | exit
	TargetNodeID string    `json:"target_node_id,omitempty"`
	TargetLabel  string    `json:"target_label"`
	DownloadMbps *float64  `json:"download_mbps,omitempty"`
	UploadMbps   *float64  `json:"upload_mbps,omitempty"`
	LatencyMs    *float64  `json:"latency_ms,omitempty"`
	JitterMs     *float64  `json:"jitter_ms,omitempty"`
	LossPct      *float64  `json:"loss_pct,omitempty"`
	EgressIP     string    `json:"egress_ip,omitempty"`
	Status       string    `json:"status"` // running | completed | cancelled | failed | unsupported
	ErrorMsg     string    `json:"error_msg,omitempty"`
	Simulated    bool      `json:"simulated,omitempty"`
}

// PolicyRule represents an active or draft network policy item.
type PolicyRule struct {
	ID        string            `json:"id"`
	Kind      string            `json:"kind"` // routing | dns | dhcp | vlan | qos
	Name      string            `json:"name"`
	Enabled   bool              `json:"enabled"`
	Priority  int               `json:"priority"`
	Spec      map[string]any    `json:"spec"`
	Status    string            `json:"status"` // active | draft
	CreatedAt time.Time         `json:"created_at"`
	UpdatedAt time.Time         `json:"updated_at"`
}

// PolicyConflict flags errors or warnings found during pre-commit analysis.
type PolicyConflict struct {
	Severity string `json:"severity"` // error | warning
	RuleID   string `json:"rule_id,omitempty"`
	RuleName string `json:"rule_name,omitempty"`
	Code     string `json:"code"`
	Message  string `json:"message"`
}

// PolicyDiffEntry summarizes a single change between active and draft state.
type PolicyDiffEntry struct {
	Action string      `json:"action"` // add | modify | remove
	RuleID string      `json:"rule_id"`
	Kind   string      `json:"kind"`
	Name   string      `json:"name"`
	Before *PolicyRule `json:"before,omitempty"`
	After  *PolicyRule `json:"after,omitempty"`
}

// PolicyPreview is returned before committing policy drafts.
type PolicyPreview struct {
	HasChanges bool              `json:"has_changes"`
	CanCommit  bool              `json:"can_commit"`
	Conflicts  []PolicyConflict  `json:"conflicts"`
	Diffs      []PolicyDiffEntry `json:"diffs"`
}

// TimelineEvent is the unified event, alert, and audit log entry.
type TimelineEvent struct {
	ID          int64     `json:"id"`
	Timestamp   time.Time `json:"ts"`
	Category    string    `json:"category"` // device | wireless | wan | failover | update | policy | auth | system | backup
	Severity    string    `json:"severity"` // info | warn | error | critical
	Actor       string    `json:"actor"`
	DeviceMAC   string    `json:"device_mac,omitempty"`
	NodeID      string    `json:"node_id,omitempty"`
	Title       string    `json:"title"`
	Summary     string    `json:"summary"`
	Source      string    `json:"source"`
	DetailsJSON string    `json:"details_json,omitempty"`
	Acked       bool      `json:"acked"`
}

// ComponentUpdateInfo reports discovered upstream version and verification metadata.
type ComponentUpdateInfo struct {
	Component        string    `json:"component"` // linklab | yamabiko | tsubasa
	Repo             string    `json:"repo"`
	CurrentVersion   string    `json:"current_version"`
	LatestVersion    string    `json:"latest_version"`
	UpdateAvailable  bool      `json:"update_available"`
	ProtocolGenOK    bool      `json:"protocol_gen_ok"`
	ProtocolGenNote  string    `json:"protocol_gen_note,omitempty"`
	Arch             string    `json:"arch"`
	AssetName        string    `json:"asset_name,omitempty"`
	SignaturePresent bool      `json:"signature_present"`
	ChecksumPresent  bool      `json:"checksum_present"`
	ReleaseNotes     string    `json:"release_notes,omitempty"`
	ReleaseURL       string    `json:"release_url,omitempty"`
	PublishedAt      string    `json:"published_at,omitempty"`
	CheckedAt        time.Time `json:"checked_at"`
	Error            string    `json:"error,omitempty"`
	AutoInstall      bool      `json:"auto_install"` // always false by default
}

// UpdateJobStep tracks one host's execution inside a staged update rollout.
type UpdateJobStep struct {
	ID               int64     `json:"id"`
	JobID            string    `json:"job_id"`
	Seq              int       `json:"seq"`
	NodeID           string    `json:"node_id,omitempty"`
	NodeName         string    `json:"node_name"`
	RoleAtStart      string    `json:"role_at_start"` // gateway | standby | active
	StepStatus       string    `json:"step_status"`   // pending | downloading | verifying | backing_up | installing | restarting | health_checking | succeeded | rolled_back | failed | halted
	PrevVersion      string    `json:"prev_version"`
	NewVersion       string    `json:"new_version"`
	SigVerified      bool      `json:"sig_verified"`
	SHA256Verified   bool      `json:"sha256_verified"`
	ArchVerified     bool      `json:"arch_verified"`
	BackupPath       string    `json:"backup_path,omitempty"`
	VerificationJSON string    `json:"verification_json,omitempty"`
	RollbackDone     bool      `json:"rollback_done"`
	ErrorMsg         string    `json:"error_msg,omitempty"`
	LogText          string    `json:"log_text,omitempty"`
	StartedAt        time.Time `json:"started_at"`
	FinishedAt       *time.Time `json:"finished_at,omitempty"`
}

// UpdateJob tracks an idempotent single-host or standby-first fleet update operation.
type UpdateJob struct {
	ID             string          `json:"id"`
	IdempotencyKey string          `json:"idempotency_key"`
	TargetScope    string          `json:"target_scope"` // gateway | node | fleet | linklab
	Component      string          `json:"component"`    // yamabiko | tsubasa | linklab
	TargetVersion  string          `json:"target_version"`
	Status         string          `json:"status"` // pending | running | completed | failed | rolled_back | halted
	StartedBy      string          `json:"started_by"`
	StartedAt      time.Time       `json:"started_at"`
	FinishedAt     *time.Time      `json:"finished_at,omitempty"`
	Summary        string          `json:"summary"`
	Steps          []UpdateJobStep `json:"steps"`
}

// BackupMeta describes a stored configuration snapshot.
type BackupMeta struct {
	ID        string    `json:"id"`
	CreatedAt time.Time `json:"created_at"`
	CreatedBy string    `json:"created_by"`
	Label     string    `json:"label"`
	Trigger   string    `json:"trigger"` // manual | pre_policy | pre_update | pre_restore
	Redacted  bool      `json:"redacted"`
	SizeBytes int64     `json:"size_bytes"`
	SHA256    string    `json:"sha256"`
}

// BackupDiffEntry describes a difference between current config and a snapshot.
type BackupDiffEntry struct {
	Section string `json:"section"`
	Key     string `json:"key"`
	Change  string `json:"change"` // add | modify | remove
	Before  string `json:"before,omitempty"`
	After   string `json:"after,omitempty"`
}

// UserAccount omits PasswordHash from JSON responses.
type UserAccount struct {
	ID        int64     `json:"id"`
	Username  string    `json:"username"`
	Role      string    `json:"role"` // admin | viewer
	Disabled  bool      `json:"disabled"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// SessionInfo describes an active session for the remembered-devices panel.
type SessionInfo struct {
	ID             string    `json:"id"`
	UserID         int64     `json:"user_id"`
	Username       string    `json:"username"`
	DeviceLabel    string    `json:"device_label"`
	UserAgent      string    `json:"user_agent"`
	IPAddr         string    `json:"ip_addr"`
	RememberDevice bool      `json:"remember_device"`
	ExpiresAt      time.Time `json:"expires_at"`
	LastSeenAt     time.Time `json:"last_seen_at"`
	CreatedAt      time.Time `json:"created_at"`
	Current        bool      `json:"current"`
}

// OverviewPayload is the unified snapshot consumed by the Overview page.
type OverviewPayload struct {
	DemoMode        bool              `json:"demo_mode"`
	Gateway         GatewaySnapshot   `json:"gateway"`
	Traffic         TrafficTotals     `json:"traffic"`
	Throughput      []ThroughputPoint `json:"throughput"`
	Nodes           []NodeView        `json:"nodes"`
	ActiveExitID    string            `json:"active_exit_id"`
	ActiveExitName  string            `json:"active_exit_name"`
	HealthyStandbys int               `json:"healthy_standbys"`
	OnlineDevices   int               `json:"online_devices"`
	TotalDevices    int               `json:"total_devices"`
	ControlledCount int               `json:"controlled_count"`
	TopDevices      []DeviceRecord    `json:"top_devices"`
	APs             []AccessPointInfo `json:"aps"`
	RecentEvents    []TimelineEvent   `json:"recent_events"`
	UnreadAlerts    int               `json:"unread_alerts"`
	UpdatesAvail    int               `json:"updates_available"`
	Capabilities    CapabilityMatrix  `json:"capabilities"`
	CollectedAt     time.Time         `json:"collected_at"`
}
