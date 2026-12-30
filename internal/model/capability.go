package model

import "time"

// CapabilityItem describes whether a specific platform feature is usable on the current host.
type CapabilityItem struct {
	Key       string `json:"key"`
	Supported bool   `json:"supported"`
	Mode      string `json:"mode"` // read_write | read_only | none
	Backend   string `json:"backend,omitempty"`
	Reason    string `json:"reason,omitempty"`
}

// NetInterfaceInfo holds dynamically discovered Linux network interface metadata.
type NetInterfaceInfo struct {
	Name       string   `json:"name"`
	Role       string   `json:"role"` // wan | lan | tunnel | bridge | loopback | virtual | unknown
	MAC        string   `json:"mac,omitempty"`
	IPv4       []string `json:"ipv4,omitempty"`
	IPv6       []string `json:"ipv6,omitempty"`
	OperState  string   `json:"oper_state"`
	Carrier    bool     `json:"carrier"`
	SpeedMbps  *int     `json:"speed_mbps,omitempty"`
	Duplex     string   `json:"duplex,omitempty"`
	MTU        int      `json:"mtu"`
	Driver     string   `json:"driver,omitempty"`
	IsWireless bool     `json:"is_wireless"`
	Source     string   `json:"source"`
}

// CapabilityMatrix is produced dynamically by probing the runtime environment.
type CapabilityMatrix struct {
	OS                 string                    `json:"os"`
	Distro             string                    `json:"distro"`
	Kernel             string                    `json:"kernel"`
	Arch               string                    `json:"arch"`
	Hostname           string                    `json:"hostname"`
	BoardModel         string                    `json:"board_model"`
	CPUModel           string                    `json:"cpu_model"`
	CPUCores           int                       `json:"cpu_cores"`
	MemoryTotalMB      int64                     `json:"memory_total_mb"`
	InitSystem         string                    `json:"init_system"`      // systemd | procd | unknown
	NetworkRole        string                    `json:"network_role"`     // gateway | host | unknown
	FirewallBackend    string                    `json:"firewall_backend"` // nftables | iptables | none
	QoSBackend         string                    `json:"qos_backend"`      // tc-cake | tc-fq_codel | tc | none
	DNSBackend         string                    `json:"dns_backend"`      // dnsmasq | systemd-resolved | unbound | unknown
	DHCPBackend        string                    `json:"dhcp_backend"`     // dnsmasq | odhcpd | unknown
	CanManageNet       bool                      `json:"can_manage_net"`
	HasIPv4            bool                      `json:"has_ipv4"`
	HasIPv6            bool                      `json:"has_ipv6"`
	DefaultWANIf       string                    `json:"default_wan_if,omitempty"`
	DefaultLANIf       string                    `json:"default_lan_if,omitempty"`
	DetectedInterfaces []NetInterfaceInfo        `json:"detected_interfaces"`
	Capabilities       map[string]CapabilityItem `json:"capabilities"`
	DetectedAt         time.Time                 `json:"detected_at"`
	Simulated          bool                      `json:"simulated,omitempty"`
}

// Standard capability keys used consistently across backend and UI.
const (
	CapDevicePause       = "device_pause"
	CapDeviceRateLimit   = "device_rate_limit"
	CapDeviceSchedule    = "device_schedule"
	CapDeviceQuota       = "device_quota"
	CapWirelessTelemetry = "wireless_telemetry"
	CapPolicyRouting     = "policy_routing"
	CapDNSRewrite        = "dns_rewrite"
	CapDHCPLeases        = "dhcp_leases"
	CapQoSSQM            = "qos_sqm"
	CapVLAN              = "vlan"
	CapProtocolSwitch    = "protocol_switch"
	CapRemoteVPSOps      = "remote_vps_ops"
	CapVerifiedUpdates   = "verified_updates"
)
