package adapter

import (
	"context"
	"time"

	"github.com/tony-wang1990/LinkLab/internal/model"
)

// GatewayAdapter collects host/interface/LAN telemetry and safely applies local controls.
type GatewayAdapter interface {
	Name() string
	Detect() bool
	CollectSnapshot(ctx context.Context, caps model.CapabilityMatrix) (model.GatewaySnapshot, error)
	CollectDevices(ctx context.Context) ([]DiscoveredDevice, error)
	ApplyDeviceControl(ctx context.Context, ctrl model.DeviceControlPolicy, protectIPs, protectMACs []string) (enforcedState, reason string, err error)
	RemoveDeviceControl(ctx context.Context, mac string) error
}

// DiscoveredDevice is raw LAN client metadata before traffic/control merging.
type DiscoveredDevice struct {
	MAC      string
	IP       string
	IPv6     string
	Hostname string
	State    string // REACHABLE | STALE | DELAY | PERMANENT | ...
	Source   string
}

// WirelessStation represents one associated Wi-Fi client reported by an AP adapter.
type WirelessStation struct {
	MAC        string
	APID       string
	APName     string
	SSID       string
	BSSID      string
	Band       string // 2.4G | 5G | 6G
	RSSIdBm    int
	TxRateMbps int
	RxRateMbps int
	Source     string
	At         time.Time
}

// APAdapter provides read-only wireless visibility without blind modifications.
type APAdapter interface {
	Name() string
	Collect(ctx context.Context) (model.AccessPointInfo, []WirelessStation, error)
}

// ProtocolStatus summarizes the local tunnel/proxy client state.
type ProtocolStatus struct {
	Adapter   string
	Reachable bool
	Version   string
	Active    string
	Exits     []string
	Stats     map[string]any
	RTTMs     float64
	MinRTTMs  float64
	LossPct   float64
	BtlBwMbps float64
	BytesUp   uint64
	BytesDown uint64
	Delivered uint64
	Recovered uint64
	Secured   bool
	Paths     int
	Flows     int
	Source    string
	At        time.Time
	Error     string
}

// ProtocolNodeProbe is one node probe returned by the protocol adapter.
type ProtocolNodeProbe struct {
	Name      string
	Server    string
	Transport string
	RTTMs     int64
	OK        bool
	Source    string
	At        time.Time
}

// ParsedNodeConfig represents a node extracted from a protocol config file (no secrets logged).
type ParsedNodeConfig struct {
	Name        string
	Host        string
	Port        int
	Protocol    string
	IPv6Primary bool
	Transport   string
	Obfs        bool
	Look        string
}

// ProtocolAdapter abstracts Yamabiko/Tsubasa, WireGuard, Mihomo, and sing-box.
type ProtocolAdapter interface {
	Name() string
	Status(ctx context.Context) (ProtocolStatus, error)
	ProbeNodes(ctx context.Context) ([]ProtocolNodeProbe, error)
	SwitchExit(ctx context.Context, targetName string) (verifiedActive string, oldConnNote string, err error)
	ActiveFlows(ctx context.Context) ([]map[string]any, error)
	ParseConfig(path string) ([]ParsedNodeConfig, error)
}

// RemoteServerMetrics is returned by linklab-agent or allowlisted SSH collectors.
type RemoteServerMetrics struct {
	OS            string
	Arch          string
	UptimeSec     int64
	CPUPct        float64
	MemUsedMB     int64
	MemTotalMB    int64
	DiskPct       float64
	Load1         float64
	NICRxBytes    uint64
	NICTxBytes    uint64
	NICRxBps      float64
	NICTxBps      float64
	IPv4          string
	IPv6          string
	ServiceName   string
	ServiceState  string
	Version       string
	StreamsMode   *bool
	UsersCount    *int64
	FlowsCount    *int64
	ControlUpB    *uint64
	ControlDownB  *uint64
	Source        string
	CollectedAt   time.Time
}

// RemoteUpdateRequest instructs a paired VPS agent to run a verified atomic update.
type RemoteUpdateRequest struct {
	Component          string `json:"component"` // tsubasa
	TargetVersion      string `json:"target_version"`
	ReleaseBaseURL     string `json:"release_base_url,omitempty"`
	PubKeyBase64       string `json:"pubkey_base64,omitempty"`
	SimulateFail       bool   `json:"simulate_fail,omitempty"` // isolated test harness only
	IdempotencyKey     string `json:"idempotency_key"`
}

// RemoteUpdateResult reports forensic evidence of an atomic update + verification/rollback.
type RemoteUpdateResult struct {
	Success          bool   `json:"success"`
	PrevVersion      string `json:"prev_version"`
	NewVersion       string `json:"new_version"`
	SigVerified      bool   `json:"sig_verified"`
	SHA256Verified   bool   `json:"sha256_verified"`
	ArchVerified     bool   `json:"arch_verified"`
	BackupPath       string `json:"backup_path"`
	RollbackDone     bool   `json:"rollback_done"`
	ServiceHealthy   bool   `json:"service_healthy"`
	VersionVerified  bool   `json:"version_verified"`
	VerificationJSON string `json:"verification_json"`
	ErrorMsg         string `json:"error_msg,omitempty"`
	LogText          string `json:"log_text"`
}

// Registry holds registered community/core adapters for discovery.
type Registry struct {
	Gateways  []GatewayAdapter
	Protocols map[string]ProtocolAdapter
	APs       []APAdapter
}

func NewRegistry() *Registry {
	return &Registry{
		Protocols: map[string]ProtocolAdapter{},
	}
}
