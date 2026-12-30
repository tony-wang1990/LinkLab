package demo

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/tony-wang1990/LinkLab/internal/failover"
	"github.com/tony-wang1990/LinkLab/internal/model"
)

// Provider supplies a richly realistic, strictly RFC 5737/3849 simulated dataset
// when LinkLab is explicitly started with `--demo`. Every metric is marked ValiditySimulated.
type Provider struct {
	mu           sync.Mutex
	activeNodeID string
	nodes        []nodeSeed
	devices      []devSeed
	throughput   []model.ThroughputPoint
	events       []model.TimelineEvent
	nextEventID  int64
	policies     []model.PolicyRule
	drafts       []model.PolicyRule
	decisions    []model.FailoverDecision
	speedtests   []model.SpeedtestResult
	updateJobs   []model.UpdateJob
	backups      []backupItem
	failoverCfg  model.FailoverConfig
	lastSwitchAt time.Time
	layout       map[string][2]float64
	extraEdges   []model.TopoEdge
	extraAPs     []model.AccessPointInfo
	removedAPs   map[string]bool
	hasFloorplan bool
	floorplan    any
	tick         int
	latestVer    string
}

type nodeSeed struct {
	record      model.NodeRecord
	rttMs       float64
	minRttMs    float64
	jitterMs    float64
	lossPct     float64
	avail24     float64
	avail7d     float64
	cpuPct      float64
	memUsedMB   int64
	memTotalMB  int64
	diskPct     float64
	load1       float64
	uptimeSec   int64
	nicRxBps    float64
	nicTxBps    float64
	btlBwMbps   float64
	users       int64
	flows       int64
	dayUpGB     float64
	dayDownGB   float64
	wkUpGB      float64
	wkDownGB    float64
	moUpGB      float64
	moDownGB    float64
	egressV4    string
	egressV6    string
}

type devSeed struct {
	dev     model.DeviceRecord
	rxMbps  float64
	txMbps  float64
	dayRxGB float64
	dayTxGB float64
}

type backupItem struct {
	meta    model.BackupMeta
	payload string
}

func NewProvider() *Provider {
	now := time.Now().UTC()
	tTrue := true
	p := &Provider{
		activeNodeID: "chi-01",
		latestVer:    "314.03",
		failoverCfg:  failover.DefaultConfig(),
		layout:       map[string][2]float64{},
		nodes: []nodeSeed{
			{
				record: model.NodeRecord{
					ID: "chi-01", Name: "chi-01", Region: "Chicago, US", Host: "203.0.113.11", Port: 15300,
					Protocol: "yamabiko-tsubasa", IPv4: "203.0.113.11", IPv6: "2001:db8:20::11",
					Enabled: true, Role: "active", Pinned: true, AgentEndpoint: "https://203.0.113.11:8421",
					HasAgentToken: true, Version: "313.90", ProtocolGen: "gen-31", StreamsMode: &tTrue,
					Notes: "Primary US-Midwest exit (pinned for stable egress)", CreatedAt: now.AddDate(0, -3, 0), UpdatedAt: now,
				},
				rttMs: 142.4, minRttMs: 138.1, jitterMs: 4.8, lossPct: 0.1, avail24: 99.96, avail7d: 99.94,
				cpuPct: 14.2, memUsedMB: 412, memTotalMB: 2048, diskPct: 28.4, load1: 0.24, uptimeSec: 3628800,
				nicRxBps: 42_500_000, nicTxBps: 38_100_000, btlBwMbps: 412.5, users: 1, flows: 84,
				dayUpGB: 3.4, dayDownGB: 14.8, wkUpGB: 24.1, wkDownGB: 109.2, moUpGB: 96.4, moDownGB: 418.7,
				egressV4: "203.0.113.11", egressV6: "2001:db8:20::11",
			},
			{
				record: model.NodeRecord{
					ID: "lax-01", Name: "lax-01", Region: "Los Angeles, US", Host: "203.0.113.12", Port: 15300,
					Protocol: "yamabiko-tsubasa", IPv4: "203.0.113.12", IPv6: "2001:db8:20::12",
					Enabled: true, Role: "standby", Pinned: false, AgentEndpoint: "https://203.0.113.12:8421",
					HasAgentToken: true, Version: "313.90", ProtocolGen: "gen-31", StreamsMode: &tTrue,
					Notes: "Low-latency US-West standby", CreatedAt: now.AddDate(0, -2, -10), UpdatedAt: now,
				},
				rttMs: 128.6, minRttMs: 124.2, jitterMs: 8.4, lossPct: 0.2, avail24: 99.85, avail7d: 99.81,
				cpuPct: 6.1, memUsedMB: 298, memTotalMB: 1024, diskPct: 31.2, load1: 0.08, uptimeSec: 1987200,
				nicRxBps: 1_200_000, nicTxBps: 880_000, btlBwMbps: 368.0, users: 0, flows: 2,
				dayUpGB: 0.4, dayDownGB: 1.9, wkUpGB: 8.3, wkDownGB: 34.7, moUpGB: 38.2, moDownGB: 141.5,
				egressV4: "203.0.113.12", egressV6: "2001:db8:20::12",
			},
			{
				record: model.NodeRecord{
					ID: "phx-01", Name: "phx-01", Region: "Phoenix, US", Host: "203.0.113.13", Port: 15300,
					Protocol: "yamabiko-tsubasa", IPv4: "203.0.113.13", IPv6: "2001:db8:20::13",
					Enabled: true, Role: "standby", Pinned: false, AgentEndpoint: "https://203.0.113.13:8421",
					HasAgentToken: true, Version: "313.90", ProtocolGen: "gen-31", StreamsMode: &tTrue,
					Notes: "Desert backbone clean-path standby", CreatedAt: now.AddDate(0, -2, 0), UpdatedAt: now,
				},
				rttMs: 136.2, minRttMs: 133.9, jitterMs: 3.1, lossPct: 0.0, avail24: 99.94, avail7d: 99.91,
				cpuPct: 4.4, memUsedMB: 256, memTotalMB: 1024, diskPct: 22.8, load1: 0.05, uptimeSec: 4412000,
				nicRxBps: 620_000, nicTxBps: 450_000, btlBwMbps: 390.2, users: 0, flows: 1,
				dayUpGB: 0.2, dayDownGB: 0.8, wkUpGB: 3.2, wkDownGB: 12.1, moUpGB: 14.0, moDownGB: 52.8,
				egressV4: "203.0.113.13", egressV6: "2001:db8:20::13",
			},
			{
				record: model.NodeRecord{
					ID: "zrh-01", Name: "zrh-01", Region: "Zurich, CH", Host: "203.0.113.14", Port: 15300,
					Protocol: "yamabiko-tsubasa", IPv4: "203.0.113.14", IPv6: "2001:db8:20::14",
					Enabled: true, Role: "standby", Pinned: false, AgentEndpoint: "https://203.0.113.14:8421",
					HasAgentToken: true, Version: "313.90", ProtocolGen: "gen-31", StreamsMode: &tTrue,
					Notes: "EU privacy standby node", CreatedAt: now.AddDate(0, -1, -15), UpdatedAt: now,
				},
				rttMs: 189.3, minRttMs: 184.5, jitterMs: 5.9, lossPct: 0.3, avail24: 99.78, avail7d: 99.72,
				cpuPct: 8.7, memUsedMB: 342, memTotalMB: 2048, diskPct: 19.6, load1: 0.11, uptimeSec: 2764800,
				nicRxBps: 310_000, nicTxBps: 290_000, btlBwMbps: 280.4, users: 0, flows: 0,
				dayUpGB: 0.1, dayDownGB: 0.3, wkUpGB: 1.8, wkDownGB: 6.4, moUpGB: 7.2, moDownGB: 29.1,
				egressV4: "203.0.113.14", egressV6: "2001:db8:20::14",
			},
			{
				record: model.NodeRecord{
					ID: "fra-v6", Name: "fra-v6", Region: "Frankfurt, DE", Host: "2001:db8:20::15", Port: 15300,
					Protocol: "yamabiko-tsubasa", IPv4: "198.51.100.220", IPv6: "2001:db8:20::15",
					IPv6Primary: true, SharedIPv4: true,
					Enabled: true, Role: "standby", Pinned: false, AgentEndpoint: "https://[2001:db8:20::15]:8421",
					HasAgentToken: true, Version: "313.90", ProtocolGen: "gen-31", StreamsMode: &tTrue,
					Notes: "IPv6-primary testbed VPS with shared NAT IPv4 egress", CreatedAt: now.AddDate(0, 0, -24), UpdatedAt: now,
				},
				rttMs: 194.8, minRttMs: 188.2, jitterMs: 7.6, lossPct: 0.4, avail24: 99.51, avail7d: 99.45,
				cpuPct: 11.3, memUsedMB: 214, memTotalMB: 1024, diskPct: 44.1, load1: 0.15, uptimeSec: 864000,
				nicRxBps: 240_000, nicTxBps: 180_000, btlBwMbps: 245.0, users: 0, flows: 0,
				dayUpGB: 0.08, dayDownGB: 0.25, wkUpGB: 0.9, wkDownGB: 3.1, moUpGB: 3.8, moDownGB: 12.6,
				egressV4: "198.51.100.220 (shared)", egressV6: "2001:db8:20::15",
			},
		},
	}

	p.seedDevices(now)
	p.seedThroughput(now)
	p.seedEvents(now)
	p.seedPolicies(now)
	p.seedDecisions(now)
	p.seedSpeedtests(now)
	p.seedBackups(now)
	return p
}

func (p *Provider) seedDevices(now time.Time) {
	intp := func(v int) *int { return &v }
	mk := func(mac, ip, host, alias, grp, dtype, vendor, conn, ap, ssid string, rssi, txR, rxR *int, rxM, txM, dayRx, dayTx float64, online, paused bool, limitDown float64) devSeed {
		state := "none"
		reason := ""
		if paused {
			state = "active"
			reason = "Demo: paused in nftables inet linklab_guard"
		} else if limitDown > 0 {
			state = "active"
			reason = fmt.Sprintf("Demo: rate limit %.0f Mbps enforced", limitDown)
		}
		return devSeed{
			rxMbps: rxM, txMbps: txM, dayRxGB: dayRx, dayTxGB: dayTx,
			dev: model.DeviceRecord{
				MAC: mac, IP: ip, IPv6: "2001:db8:10::" + mac[len(mac)-2:], Hostname: host, Alias: alias,
				GroupName: grp, DeviceType: dtype, Vendor: vendor, ConnType: conn, APName: ap, SSID: ssid,
				RSSIdBm: rssi, TxRateMbps: txR, RxRateMbps: rxR, Online: online,
				FirstSeen: now.AddDate(0, -1, -5), LastSeen: now,
				Control:  model.DeviceControlPolicy{MAC: mac, Paused: paused, DownLimitMbps: limitDown, EnforcedState: state, EnforcedReason: reason, UpdatedAt: now},
				Source:   "demo:simulated",
				Validity: model.ValiditySimulated,
			},
		}
	}
	p.devices = []devSeed{
		mk("02:00:5e:10:00:10", "192.0.2.10", "workstation", "Studio Workstation", "work", "computer", "Apple", "wired", "", "", nil, nil, nil, 48.2, 12.4, 18.4, 4.1, true, false, 0),
		mk("02:00:5e:10:00:11", "192.0.2.11", "backup-nas", "Archive NAS", "infra", "server", "Synology", "wired", "", "", nil, nil, nil, 14.5, 22.8, 9.2, 16.5, true, false, 0),
		mk("02:00:5e:10:00:12", "192.0.2.12", "build-runner", "Linux Dev Server", "infra", "server", "Intel", "wired", "", "", nil, nil, nil, 8.6, 5.1, 6.4, 2.9, true, false, 0),
		mk("02:00:5e:10:00:20", "192.0.2.20", "laptop-pro", "MacBook Pro 14", "work", "computer", "Apple", "wifi_5g", "Studio AP", "LinkLab-5G", intp(-44), intp(1200), intp(1080), 21.3, 4.2, 11.2, 1.8, true, false, 0),
		mk("02:00:5e:10:00:21", "192.0.2.21", "phone-primary", "Primary Phone", "personal", "phone", "Apple", "wifi_5g", "Studio AP", "LinkLab-5G", intp(-51), intp(960), intp(864), 6.4, 1.7, 3.8, 0.9, true, false, 0),
		mk("02:00:5e:10:00:22", "192.0.2.22", "tablet-desk", "Desk Tablet", "personal", "tablet", "Apple", "wifi_5g", "Studio AP", "LinkLab-5G", intp(-56), intp(720), intp(680), 3.1, 0.6, 2.4, 0.4, true, false, 0),
		mk("02:00:5e:10:00:23", "192.0.2.23", "living-tv", "Living Room TV", "media", "media", "Sony", "wifi_5g", "Studio AP", "LinkLab-5G", intp(-49), intp(866), intp(780), 19.8, 0.4, 14.9, 0.2, true, false, 0),
		mk("02:00:5e:10:00:24", "192.0.2.24", "console-box", "Game Console", "media", "media", "Sony", "wired", "", "", nil, nil, nil, 0.4, 0.2, 5.1, 0.6, true, false, 150),
		mk("02:00:5e:10:00:30", "192.0.2.30", "speaker-01", "Home Speaker", "iot", "iot", "Sonos", "wifi_24g", "Studio AP", "LinkLab-IoT", intp(-58), intp(144), intp(130), 0.3, 0.1, 0.4, 0.1, true, false, 0),
		mk("02:00:5e:10:00:31", "192.0.2.31", "cam-entry", "Entryway Camera", "iot", "iot", "Generic", "wifi_24g", "Studio AP", "LinkLab-IoT", intp(-64), intp(72), intp(65), 0.1, 2.2, 0.1, 1.9, true, false, 0),
		mk("02:00:5e:10:00:32", "192.0.2.32", "thermostat", "Hall Thermostat", "iot", "iot", "Generic", "wifi_24g", "Studio AP", "LinkLab-IoT", intp(-62), intp(72), intp(72), 0.02, 0.01, 0.02, 0.01, true, false, 0),
		mk("02:00:5e:10:00:33", "192.0.2.33", "guest-laptop", "Guest Laptop", "guest", "computer", "Lenovo", "wifi_5g", "Studio AP", "LinkLab-5G", intp(-68), intp(433), intp(390), 0.0, 0.0, 0.6, 0.1, true, true, 0),
		mk("02:00:5e:10:00:34", "192.0.2.34", "printer-lab", "Laser Printer", "work", "iot", "Brother", "wifi_24g", "Studio AP", "LinkLab-IoT", intp(-55), intp(130), intp(120), 0.01, 0.01, 0.03, 0.01, true, false, 0),
		mk("02:00:5e:10:00:35", "192.0.2.35", "ereader", "E-Reader", "personal", "tablet", "Amazon", "wifi_24g", "Studio AP", "LinkLab-IoT", intp(-72), intp(65), intp(52), 0.0, 0.0, 0.01, 0.0, false, false, 0),
	}
	for i := range p.devices {
		sp := make([]float64, 18)
		for k := range sp {
			wave := 0.55 + 0.45*math.Sin(float64(i*3+k)*0.65)
			sp[k] = round1((p.devices[i].rxMbps + p.devices[i].txMbps) * wave)
		}
		p.devices[i].dev.Sparkline = sp
	}
}

func (p *Provider) seedThroughput(now time.Time) {
	p.throughput = make([]model.ThroughputPoint, 0, 96)
	for i := 95; i >= 0; i-- {
		ts := now.Add(-time.Duration(i*10) * time.Second)
		wave := 0.65 + 0.35*math.Sin(float64(i)*0.27) + 0.18*math.Cos(float64(i)*0.71)
		dl := (78_000_000 + 68_000_000*wave)
		ul := (14_000_000 + 18_000_000*(0.5+0.5*math.Cos(float64(i)*0.33)))
		conns := int64(1420 + 280*math.Sin(float64(i)*0.19))
		cpu := round1(11.5 + 4.5*math.Sin(float64(i)*0.22))
		temp := round1(43.0 + 1.8*math.Sin(float64(i)*0.15))
		sc := 95
		p.throughput = append(p.throughput, model.ThroughputPoint{
			Timestamp: ts, WanRxBps: dl, WanTxBps: ul, LanRxBps: dl * 1.12, LanTxBps: ul * 1.15,
			ActiveConns: &conns, CPUPct: &cpu, TempC: &temp, HealthScore: &sc,
			Source: "demo:simulated", Validity: model.ValiditySimulated,
		})
	}
}

func (p *Provider) seedEvents(now time.Time) {
	add := func(minsAgo int, cat, sev, actor, mac, node, title, summary string, acked bool) {
		p.nextEventID++
		p.events = append(p.events, model.TimelineEvent{
			ID: p.nextEventID, Timestamp: now.Add(-time.Duration(minsAgo) * time.Minute),
			Category: cat, Severity: sev, Actor: actor, DeviceMAC: mac, NodeID: node,
			Title: title, Summary: summary, Source: "demo:simulated", Acked: acked,
		})
	}
	add(12, "update", "warn", "updater", "", "", "Upstream release 314.03 detected", "Yamabiko and Tsubasa v314.03 available (same protocol generation 31, Ed25519 signature present). Notify-only mode — awaiting admin approval.", false)
	add(48, "wireless", "info", "ap-adapter", "02:00:5e:10:00:21", "", "Client connected on 5 GHz", "Primary Phone associated with Studio AP (LinkLab-5G, -51 dBm, HE80).", true)
	add(130, "failover", "info", "failover-engine", "", "chi-01", "Held pinned primary chi-01", "Standby lax-01 scored +3.8 pts higher on RTT, below hysteresis margin (15 pts). Pinned egress preserved.", true)
	add(220, "policy", "info", "admin", "02:00:5e:10:00:33", "", "Guest Laptop paused", "Applied in isolated nftables set inet linklab_guard/paused_macs and verified via read-back.", true)
	add(340, "wan", "info", "collector", "", "", "IPv6 prefix validated", "Global prefix 2001:db8:10::/60 active; IPv6-primary node fra-v6 reachable.", true)
	add(520, "auth", "info", "admin", "", "", "Session started (remember device)", "Demo administrator signed in with 30-day HttpOnly session cookie.", true)
	add(680, "backup", "info", "system", "", "", "Scheduled snapshot saved", "Redacted configuration backup created with SHA256 verification.", true)
	add(940, "device", "warn", "collector", "02:00:5e:10:00:35", "", "Weak Wi-Fi signal detected", "E-Reader measured at -72 dBm on 2.4 GHz (LinkLab-IoT).", false)
}

func (p *Provider) seedPolicies(now time.Time) {
	p.policies = []model.PolicyRule{
		{ID: "pol-r1", Kind: "routing", Name: "Domestic Direct Bypass", Enabled: true, Priority: 10, Spec: map[string]any{"match": "geoip:domestic", "action": "direct"}, Status: "active", CreatedAt: now.AddDate(0, -1, 0), UpdatedAt: now},
		{ID: "pol-r2", Kind: "routing", Name: "Workstations → Pinned US Exit", Enabled: true, Priority: 20, Spec: map[string]any{"group": "work", "action": "exit:chi-01"}, Status: "active", CreatedAt: now.AddDate(0, 0, -20), UpdatedAt: now},
		{ID: "pol-r3", Kind: "routing", Name: "IoT Devices → Direct LAN/WAN", Enabled: true, Priority: 30, Spec: map[string]any{"group": "iot", "action": "direct"}, Status: "active", CreatedAt: now.AddDate(0, 0, -18), UpdatedAt: now},
		{ID: "pol-d1", Kind: "dns", Name: "Split DNS for Internal Domain", Enabled: true, Priority: 10, Spec: map[string]any{"domain": "lab.internal", "upstream": "192.0.2.1"}, Status: "active", CreatedAt: now.AddDate(0, 0, -14), UpdatedAt: now},
		{ID: "pol-q1", Kind: "qos", Name: "Interactive Traffic CAKE Priority", Enabled: true, Priority: 10, Spec: map[string]any{"qdisc": "cake", "bandwidth_mbps": 500}, Status: "active", CreatedAt: now.AddDate(0, 0, -7), UpdatedAt: now},
	}
}

func (p *Provider) seedDecisions(now time.Time) {
	p.decisions = []model.FailoverDecision{
		{
			ID: "fo-demo-001", CreatedAt: now.Add(-6 * time.Hour), TriggerType: "manual",
			FromNodeID: "lax-01", FromNodeName: "lax-01", ToNodeID: "chi-01", ToNodeName: "chi-01",
			Reason: "Operator promoted pinned primary chi-01 for fixed IPv4/IPv6 egress consistency.",
			NewConnVerified: true,
			OldConnNote:     "Yamabiko live-switch: existing flows drained on lax-01; new connections verified on chi-01.",
			EgressBefore:    "203.0.113.12", EgressAfter: "203.0.113.11", Outcome: "switched",
			RecommendedAction: "Keep chi-01 pinned unless sustained packet loss or hard failure occurs.",
		},
	}
}

func (p *Provider) seedSpeedtests(now time.Time) {
	mk := func(id string, minsAgo int, mode, targetID, label string, dl, ul, lat, jit, loss float64, egress string) model.SpeedtestResult {
		fin := now.Add(-time.Duration(minsAgo) * time.Minute)
		st := fin.Add(-12 * time.Second)
		return model.SpeedtestResult{
			ID: id, StartedAt: st, FinishedAt: &fin, Mode: mode, TargetNodeID: targetID, TargetLabel: label,
			DownloadMbps: &dl, UploadMbps: &ul, LatencyMs: &lat, JitterMs: &jit, LossPct: &loss,
			EgressIP: egress, Status: "completed", Simulated: true,
		}
	}
	p.speedtests = []model.SpeedtestResult{
		mk("spd-demo-1", 40, "exit", "chi-01", "chi-01 (Active Exit)", 342.8, 88.4, 141.2, 4.4, 0.1, "203.0.113.11"),
		mk("spd-demo-2", 180, "wan", "", "Direct WAN ISP", 912.4, 118.6, 11.4, 1.2, 0.0, "198.51.100.14"),
		mk("spd-demo-3", 420, "lan", "", "Gateway Loopback / LAN", 2318.0, 2294.5, 0.34, 0.06, 0.0, "192.0.2.1"),
	}
}

func (p *Provider) seedBackups(now time.Time) {
	raw := `{"version":"1","redacted":true,"nodes_count":5,"policies_count":5,"failover_mode":"manual"}`
	p.backups = []backupItem{
		{
			meta: model.BackupMeta{
				ID: "bkp-demo-initial", CreatedAt: now.Add(-11 * time.Hour), CreatedBy: "system",
				Label: "Initial baseline snapshot (redacted)", Trigger: "manual",
				Redacted: true, SizeBytes: int64(len(raw)),
				SHA256: "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855",
			},
			payload: raw,
		},
	}
}

// --- Public Demo Methods ---

func (p *Provider) Capabilities() model.CapabilityMatrix {
	now := time.Now().UTC()
	spd2500 := 2500
	capItem := func(k, backend string) model.CapabilityItem {
		return model.CapabilityItem{Key: k, Supported: true, Mode: "read_write", Backend: backend}
	}
	return model.CapabilityMatrix{
		OS: "linux", Distro: "Debian GNU/Linux 13 (Demo)", Kernel: "6.12.20-arm64", Arch: "arm64",
		Hostname: "linklab-gw-demo", BoardModel: "Demo ARM64 Dual-2.5G Gateway",
		CPUModel: "Octa-core ARMv8 (simulated)", CPUCores: 8, MemoryTotalMB: 3072,
		InitSystem: "systemd", NetworkRole: "gateway", FirewallBackend: "nftables",
		QoSBackend: "tc-cake", DNSBackend: "dnsmasq", DHCPBackend: "dnsmasq",
		CanManageNet: true, HasIPv4: true, HasIPv6: true, DefaultWANIf: "eth0", DefaultLANIf: "br-lan",
		DetectedInterfaces: []model.NetInterfaceInfo{
			{Name: "eth0", Role: "wan", MAC: "02:00:5e:00:01:01", IPv4: []string{"198.51.100.14/24"}, IPv6: []string{"2001:db8:10::1/64"}, OperState: "up", Carrier: true, SpeedMbps: &spd2500, Duplex: "full", MTU: 1500, Source: "demo:simulated"},
			{Name: "eth1", Role: "lan", MAC: "02:00:5e:00:01:02", IPv4: []string{"192.0.2.1/24"}, IPv6: []string{"2001:db8:10::/60"}, OperState: "up", Carrier: true, SpeedMbps: &spd2500, Duplex: "full", MTU: 1500, Source: "demo:simulated"},
			{Name: "yamabiko0", Role: "tunnel", IPv4: []string{"10.9.0.2/24"}, IPv6: []string{"fd09::2/64"}, OperState: "up", Carrier: true, MTU: 1380, Source: "demo:simulated"},
		},
		Capabilities: map[string]model.CapabilityItem{
			model.CapDevicePause:       capItem(model.CapDevicePause, "nftables (inet linklab_guard)"),
			model.CapDeviceRateLimit:   capItem(model.CapDeviceRateLimit, "tc-cake"),
			model.CapDeviceSchedule:    capItem(model.CapDeviceSchedule, "nftables + scheduler"),
			model.CapDeviceQuota:       capItem(model.CapDeviceQuota, "nftables counters"),
			model.CapWirelessTelemetry: {Key: model.CapWirelessTelemetry, Supported: true, Mode: "read_only", Backend: "immortalwrt_ssh"},
			model.CapPolicyRouting:     capItem(model.CapPolicyRouting, "yamabiko-toml"),
			model.CapDNSRewrite:        capItem(model.CapDNSRewrite, "dnsmasq"),
			model.CapDHCPLeases:        {Key: model.CapDHCPLeases, Supported: true, Mode: "read_only", Backend: "dnsmasq"},
			model.CapQoSSQM:            capItem(model.CapQoSSQM, "tc-cake"),
			model.CapVLAN:              {Key: model.CapVLAN, Supported: false, Mode: "read_only", Backend: "ip-link", Reason: "VLAN mutation disabled in safe mode to prevent trunk lockout"},
			model.CapProtocolSwitch:    capItem(model.CapProtocolSwitch, "yamabiko-control"),
			model.CapRemoteVPSOps:      capItem(model.CapRemoteVPSOps, "linklab-agent"),
			model.CapVerifiedUpdates:   capItem(model.CapVerifiedUpdates, "ed25519+sha256"),
		},
		DetectedAt: now,
		Simulated:  true,
	}
}

func (p *Provider) Overview() model.OverviewPayload {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.tick++
	now := time.Now().UTC()
	jit := math.Sin(float64(p.tick) * 0.6)
	wanRx := 118_400_000 + 22_000_000*jit
	wanTx := 21_600_000 + 6_000_000*math.Cos(float64(p.tick)*0.5)
	conns := int64(1540 + int(35*jit))
	cpu := round1(13.8 + 2.4*math.Abs(jit))
	temp := round1(43.2 + 0.9*jit)
	sc := 95
	p.throughput = append(p.throughput, model.ThroughputPoint{
		Timestamp: now, WanRxBps: wanRx, WanTxBps: wanTx, LanRxBps: wanRx * 1.1, LanTxBps: wanTx * 1.1,
		ActiveConns: &conns, CPUPct: &cpu, TempC: &temp, HealthScore: &sc,
		Source: "demo:simulated", Validity: model.ValiditySimulated,
	})
	if len(p.throughput) > 120 {
		p.throughput = p.throughput[len(p.throughput)-120:]
	}

	spd2500 := 2500
	active := p.activeNodeLocked()
	egressV4 := "203.0.113.11"
	egressV6 := "2001:db8:20::11"
	if active != nil {
		egressV4 = active.egressV4
		egressV6 = active.egressV6
	}
	wS, tS, hS, wiS := 98, 94, 96, 91
	gw := model.GatewaySnapshot{
		Hostname: "linklab-gw-demo", BoardModel: "Demo ARM64 Dual-2.5G Gateway",
		OSDistro: "Debian GNU/Linux 13 (Demo)", Kernel: "6.12.20-arm64", Arch: "arm64",
		UptimeSec:         model.Simulated(int64(1842310+p.tick*2), "s", "demo:simulated", now),
		CPUPercent:        model.Simulated(cpu, "%", "demo:simulated", now),
		MemoryUsedMB:      model.Simulated(int64(814), "MB", "demo:simulated", now),
		MemoryTotalMB:     model.Simulated(int64(3072), "MB", "demo:simulated", now),
		DiskUsedGB:        model.Simulated(8.4, "GB", "demo:simulated", now),
		DiskTotalGB:       model.Simulated(28.9, "GB", "demo:simulated", now),
		TempC:             model.Simulated(temp, "°C", "demo:simulated", now),
		ThermalSensors:    []model.ThermalSensor{{Name: "soc-thermal", TempC: temp}, {Name: "nvme", TempC: 37.5}},
		ActiveConnections: model.Simulated(conns, "conns", "demo:simulated", now),
		WANRxBps:          model.Simulated(wanRx, "bps", "demo:simulated", now),
		WANTxBps:          model.Simulated(wanTx, "bps", "demo:simulated", now),
		LANRxBps:          model.Simulated(wanRx*1.1, "bps", "demo:simulated", now),
		LANTxBps:          model.Simulated(wanTx*1.1, "bps", "demo:simulated", now),
		WANIPv4:           model.Simulated("198.51.100.14/24", "", "demo:simulated", now),
		WANIPv6:           model.Simulated("2001:db8:10::1/60", "", "demo:simulated", now),
		EgressIPv4:        model.Simulated(egressV4, "", "demo:simulated", now),
		EgressIPv6:        model.Simulated(egressV6, "", "demo:simulated", now),
		Interfaces: []model.InterfaceStats{
			{Name: "eth0", Role: "wan", OperState: "up", Carrier: true, SpeedMbps: &spd2500, Duplex: "full", IPv4: []string{"198.51.100.14/24"}, RxBps: wanRx, TxBps: wanTx, Source: "demo:simulated", Validity: model.ValiditySimulated, CollectedAt: now},
			{Name: "eth1", Role: "lan", OperState: "up", Carrier: true, SpeedMbps: &spd2500, Duplex: "full", IPv4: []string{"192.0.2.1/24"}, RxBps: wanRx * 1.1, TxBps: wanTx * 1.1, Source: "demo:simulated", Validity: model.ValiditySimulated, CollectedAt: now},
			{Name: "yamabiko0", Role: "tunnel", OperState: "up", Carrier: true, IPv4: []string{"10.9.0.2/24"}, RxBps: wanRx * 0.62, TxBps: wanTx * 0.58, Source: "demo:simulated", Validity: model.ValiditySimulated, CollectedAt: now},
		},
		Health: model.HealthBreakdown{
			Score: sc, Grade: "healthy", WANScore: &wS, TunnelScore: &tS, HostScore: &hS, WiFiScore: &wiS,
			Summary: "All 5 remote exits healthy · update v314.03 available (simulated)", Validity: model.ValiditySimulated, CollectedAt: now,
		},
	}

	const gb = uint64(1024 * 1024 * 1024)
	traffic := model.TrafficTotals{
		TodayRxBytes: model.Simulated(73*gb, "bytes", "demo:simulated", now),
		TodayTxBytes: model.Simulated(29*gb, "bytes", "demo:simulated", now),
		WeekRxBytes:  model.Simulated(482*gb, "bytes", "demo:simulated", now),
		WeekTxBytes:  model.Simulated(184*gb, "bytes", "demo:simulated", now),
		MonthRxBytes: model.Simulated(1940*gb, "bytes", "demo:simulated", now),
		MonthTxBytes: model.Simulated(712*gb, "bytes", "demo:simulated", now),
		PeakRxBps:    model.Simulated(418_000_000.0, "bps", "demo:simulated", now),
		PeakTxBps:    model.Simulated(94_000_000.0, "bps", "demo:simulated", now),
	}

	views := p.nodeViewsLocked(now)
	devs := p.devicesLocked(now)
	online, controlled := 0, 0
	for _, d := range devs {
		if d.Online {
			online++
		}
		if d.Control.Paused || d.Control.DownLimitMbps > 0 {
			controlled++
		}
	}
	standbys := 0
	for _, v := range views {
		if v.Node.Role == "standby" && v.Node.Enabled {
			standbys++
		}
	}
	unread := 0
	for _, e := range p.events {
		if !e.Acked && (e.Severity == "warn" || e.Severity == "error" || e.Severity == "critical") {
			unread++
		}
	}
	updatesAvail := 0
	for _, n := range p.nodes {
		if n.record.Version != p.latestVer {
			updatesAvail++
			break
		}
	}
	if updatesAvail > 0 {
		updatesAvail = 2 // yamabiko + tsubasa
	}

	recent := append([]model.TimelineEvent{}, p.events...)
	if len(recent) > 6 {
		recent = recent[:6]
	}
	top := devs
	if len(top) > 6 {
		top = top[:6]
	}
	activeID, activeName := "", ""
	if active != nil {
		activeID = active.record.ID
		activeName = active.record.Name
	}

	return model.OverviewPayload{
		DemoMode:        true,
		Gateway:         gw,
		Traffic:         traffic,
		Throughput:      append([]model.ThroughputPoint{}, p.throughput...),
		Nodes:           views,
		ActiveExitID:    activeID,
		ActiveExitName:  activeName,
		HealthyStandbys: standbys,
		OnlineDevices:   online,
		TotalDevices:    len(devs),
		ControlledCount: controlled,
		TopDevices:      top,
		APs:             p.apsLocked(now),
		RecentEvents:    recent,
		UnreadAlerts:    unread,
		UpdatesAvail:    updatesAvail,
		Capabilities:    p.Capabilities(),
		CollectedAt:     now,
	}
}

func (p *Provider) activeNodeLocked() *nodeSeed {
	for i := range p.nodes {
		if p.nodes[i].record.ID == p.activeNodeID {
			return &p.nodes[i]
		}
	}
	if len(p.nodes) > 0 {
		return &p.nodes[0]
	}
	return nil
}

func (p *Provider) apsLocked(now time.Time) []model.AccessPointInfo {
	spd2500 := 2500
	noise5, noise2, tx5, tx2 := -94, -89, 24, 20
	base := []model.AccessPointInfo{
		{
			ID: "router-main", Name: "Primary Router (Stock)", AdapterType: "generic_readonly",
			Host: "192.0.2.254", Model: "Stock Dual-Band Router", Status: "unsupported",
			UplinkSpeed: &spd2500, Source: "demo:simulated",
			Reason:      "Read-only upstream router: SSH/API telemetry intentionally disabled",
			CollectedAt: now, Simulated: true,
		},
		{
			ID: "ap-studio", Name: "Studio AP", AdapterType: "immortalwrt_ssh",
			Host: "192.0.2.2", Model: "AX3000-Class (ImmortalWrt)", Firmware: "ImmortalWrt 24.10",
			Status: "online", UplinkSpeed: &spd2500, Source: "demo:simulated",
			Radios: []model.AccessPointRadio{
				{Band: "5G", Channel: 149, WidthMHz: 160, SSID: "LinkLab-5G", TxPowerDbm: &tx5, NoiseDbm: &noise5, ClientsCount: 5},
				{Band: "2.4G", Channel: 6, WidthMHz: 20, SSID: "LinkLab-IoT", TxPowerDbm: &tx2, NoiseDbm: &noise2, ClientsCount: 5},
			},
			CollectedAt: now, Simulated: true,
		},
	}
	var out []model.AccessPointInfo
	for _, a := range base {
		if p.removedAPs != nil && p.removedAPs[a.ID] {
			continue
		}
		out = append(out, a)
	}
	for _, a := range p.extraAPs {
		if p.removedAPs != nil && p.removedAPs[a.ID] {
			continue
		}
		a.CollectedAt = now
		out = append(out, a)
	}
	return out
}

func (p *Provider) Throughput(rng string) []model.ThroughputPoint {
	p.mu.Lock()
	defer p.mu.Unlock()
	if rng == "" || rng == "15m" {
		return append([]model.ThroughputPoint{}, p.throughput...)
	}
	now := time.Now().UTC()
	count := 60
	step := time.Minute
	phase := 1.0
	baseRx := 115_000_000.0
	baseTx := 24_000_000.0
	switch rng {
	case "1h":
		count, step, phase = 60, time.Minute, 1.4
	case "24h":
		count, step, phase, baseRx, baseTx = 48, 30*time.Minute, 2.2, 95_000_000.0, 21_000_000.0
	case "7d":
		count, step, phase, baseRx, baseTx = 56, 3*time.Hour, 3.1, 82_000_000.0, 18_500_000.0
	case "30d":
		count, step, phase, baseRx, baseTx = 60, 12*time.Hour, 4.3, 76_000_000.0, 17_000_000.0
	}
	pts := make([]model.ThroughputPoint, 0, count)
	for i := count - 1; i >= 0; i-- {
		ts := now.Add(-time.Duration(i) * step)
		wave := 0.55 + 0.45*math.Sin(float64(i)*0.28+phase)
		burst := 0.15 * math.Cos(float64(i)*0.73+phase)
		rx := math.Max(4_000_000, baseRx*(wave+burst))
		tx := math.Max(1_500_000, baseTx*(0.65+0.35*math.Cos(float64(i)*0.22+phase)))
		cpu := round1(11.0 + 9.0*wave)
		temp := round1(41.0 + 6.0*wave)
		h := 94
		pts = append(pts, model.ThroughputPoint{
			Timestamp: ts, WanRxBps: rx, WanTxBps: tx, LanRxBps: rx * 0.88, LanTxBps: tx * 0.88,
			CPUPct: &cpu, TempC: &temp, HealthScore: &h, Source: "demo:simulated", Validity: model.ValiditySimulated,
		})
	}
	return pts
}

func (p *Provider) nodeViewsLocked(now time.Time) []model.NodeView {
	const gb = uint64(1024 * 1024 * 1024)
	views := make([]model.NodeView, 0, len(p.nodes))
	for _, n := range p.nodes {
		isActive := n.record.ID == p.activeNodeID
		if isActive {
			n.record.Role = "active"
		} else if n.record.Enabled {
			n.record.Role = "standby"
		}
		jit := math.Sin(float64(p.tick)*0.4 + float64(len(n.record.Name)))
		rtt := round1(n.rttMs + 2.1*jit)
		loss := math.Max(0, round1(n.lossPct+0.05*jit))
		reach := true
		src := "demo:simulated:" + n.record.ID
		sec := true
		paths := 4
		gw := model.NodeGatewayStats{
			Source: "demo:yamabiko-tunnel", CollectedAt: now, Active: isActive,
			RTTMs:     model.Simulated(rtt, "ms", "demo:yamabiko-tunnel", now),
			MinRTTMs:  model.Simulated(n.minRttMs, "ms", "demo:yamabiko-tunnel", now),
			LossPct:   model.Simulated(loss, "%", "demo:yamabiko-tunnel", now),
			BtlBwMbps: model.Simulated(n.btlBwMbps, "Mbps", "demo:yamabiko-tunnel", now),
			Delivered: model.Simulated(uint64(4_820_000+p.tick*120), "pkts", "demo:yamabiko-tunnel", now),
			Recovered: model.Simulated(uint64(12_480), "pkts", "demo:yamabiko-tunnel", now),
			BytesUp:   model.Simulated(uint64(n.dayUpGB*float64(gb)), "bytes", "demo:yamabiko-tunnel", now),
			BytesDown: model.Simulated(uint64(n.dayDownGB*float64(gb)), "bytes", "demo:yamabiko-tunnel", now),
			Secured:   &sec, PathsCount: &paths, ActiveFlows: model.Simulated(n.flows, "flows", "demo:yamabiko-tunnel", now),
		}
		if !isActive {
			gw.ActiveFlows = model.Unbound[int64]("flows", "demo:yamabiko-tunnel", "Standby node — no active gateway tunnel flows", now)
		}
		memPct := round1(float64(n.memUsedMB) / float64(n.memTotalMB) * 100)
		sv := model.NodeServerStats{
			Source: "demo:vps_agent:" + n.record.ID, CollectedAt: now, AgentBound: true,
			CPUPercent:    model.Simulated(round1(n.cpuPct+jit), "%", src, now),
			MemoryPct:     model.Simulated(memPct, "%", src, now),
			MemoryUsedMB:  model.Simulated(n.memUsedMB, "MB", src, now),
			MemoryTotalMB: model.Simulated(n.memTotalMB, "MB", src, now),
			DiskPct:       model.Simulated(n.diskPct, "%", src, now),
			Load1:         model.Simulated(n.load1, "", src, now),
			UptimeSec:     model.Simulated(n.uptimeSec, "s", src, now),
			NICRxBps:      model.Simulated(n.nicRxBps, "bps", src, now),
			NICTxBps:      model.Simulated(n.nicTxBps, "bps", src, now),
			ServiceName:   "tsubasa-tun", ServiceState: "active", Version: n.record.Version,
			StreamsMode: n.record.StreamsMode,
			UsersCount:  model.Simulated(n.users, "users", "demo:tsubasa-control:"+n.record.ID, now),
			FlowsCount:  model.Simulated(n.flows, "flows", "demo:tsubasa-control:"+n.record.ID, now),
		}
		pr := model.NodeProbeStats{
			Source: "demo:independent-probe", CollectedAt: now,
			Reachable:       model.Simulated(reach, "", "demo:independent-probe", now),
			RTTMs:           model.Simulated(rtt, "ms", "demo:independent-probe", now),
			JitterMs:        model.Simulated(round1(n.jitterMs+math.Abs(jit)), "ms", "demo:independent-probe", now),
			LossPct:         model.Simulated(loss, "%", "demo:independent-probe", now),
			Availability24h: model.Simulated(n.avail24, "%", "demo:independent-probe", now),
			Availability7d:  model.Simulated(n.avail7d, "%", "demo:independent-probe", now),
			EgressIPv4:      model.Simulated(n.egressV4, "", "demo:independent-probe", now),
			EgressIPv6:      model.Simulated(n.egressV6, "", "demo:independent-probe", now),
		}
		score := int(math.Round(failover.ScoreNode(model.NodeView{Node: n.record, ProbeStats: pr}, p.failoverCfg.MaxAllowedLossPct).TotalScore))
		pr.HealthScore = &score

		ledger := []model.NodeTrafficLedger{
			{NodeID: n.record.ID, Period: "day", MeasurementBasis: "vps_agent_nic", UploadBytes: model.Simulated(uint64(n.dayUpGB*float64(gb)), "bytes", src, now), DownloadBytes: model.Simulated(uint64(n.dayDownGB*float64(gb)), "bytes", src, now), SampledAt: now},
			{NodeID: n.record.ID, Period: "week", MeasurementBasis: "vps_agent_nic", UploadBytes: model.Simulated(uint64(n.wkUpGB*float64(gb)), "bytes", src, now), DownloadBytes: model.Simulated(uint64(n.wkDownGB*float64(gb)), "bytes", src, now), SampledAt: now},
			{NodeID: n.record.ID, Period: "month", MeasurementBasis: "vps_agent_nic", UploadBytes: model.Simulated(uint64(n.moUpGB*float64(gb)), "bytes", src, now), DownloadBytes: model.Simulated(uint64(n.moDownGB*float64(gb)), "bytes", src, now), SampledAt: now},
			{NodeID: n.record.ID, Period: "day", MeasurementBasis: "tsubasa_control", UploadBytes: model.Simulated(uint64(n.dayUpGB*0.92*float64(gb)), "bytes", "demo:tsubasa-control:"+n.record.ID, now), DownloadBytes: model.Simulated(uint64(n.dayDownGB*0.92*float64(gb)), "bytes", "demo:tsubasa-control:"+n.record.ID, now), SampledAt: now},
		}
		views = append(views, model.NodeView{Node: n.record, GatewayStats: gw, ServerStats: sv, ProbeStats: pr, Ledger: ledger})
	}
	return views
}

func (p *Provider) NodeViews() []model.NodeView {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.nodeViewsLocked(time.Now().UTC())
}

func (p *Provider) NodeHistory(nodeID, rangeKey string) []model.NodeHistoryPoint {
	p.mu.Lock()
	defer p.mu.Unlock()
	var seed *nodeSeed
	for i := range p.nodes {
		if p.nodes[i].record.ID == nodeID {
			seed = &p.nodes[i]
			break
		}
	}
	if seed == nil {
		return []model.NodeHistoryPoint{}
	}
	count := 48
	step := 30 * time.Minute
	switch rangeKey {
	case "7d":
		count = 56
		step = 3 * time.Hour
	case "30d":
		count = 60
		step = 12 * time.Hour
	}
	now := time.Now().UTC()
	out := make([]model.NodeHistoryPoint, 0, count)
	for i := count - 1; i >= 0; i-- {
		ts := now.Add(-time.Duration(i) * step)
		w := math.Sin(float64(i)*0.45 + float64(len(nodeID)))
		rtt := round1(seed.rttMs + 8*w)
		jit := round1(math.Max(1.0, seed.jitterMs+2.2*math.Abs(w)))
		loss := round1(math.Max(0, seed.lossPct+0.25*math.Max(0, w)))
		cpu := round1(math.Max(1, seed.cpuPct+3.5*w))
		reach := true
		out = append(out, model.NodeHistoryPoint{
			SampledAt: ts, SourceKind: "probe", RTTMs: &rtt, JitterMs: &jit, LossPct: &loss, CPUPct: &cpu, Reachable: &reach,
		})
	}
	return out
}

func (p *Provider) AddNode(n model.NodeRecord) model.NodeRecord {
	p.mu.Lock()
	defer p.mu.Unlock()
	now := time.Now().UTC()
	if n.ID == "" {
		b := make([]byte, 4)
		_, _ = rand.Read(b)
		n.ID = "node-" + hex.EncodeToString(b)
	}
	n.Role = "standby"
	n.Enabled = true
	n.CreatedAt = now
	n.UpdatedAt = now
	if n.Version == "" {
		n.Version = "313.90"
	}
	if n.ProtocolGen == "" {
		n.ProtocolGen = "gen-31"
	}
	tTrue := true
	n.StreamsMode = &tTrue
	p.nodes = append(p.nodes, nodeSeed{
		record: n, rttMs: 158, minRttMs: 152, jitterMs: 5.5, lossPct: 0.2,
		avail24: 99.8, avail7d: 99.7, cpuPct: 5.2, memUsedMB: 240, memTotalMB: 1024, diskPct: 18,
		btlBwMbps: 300, egressV4: n.Host, egressV6: n.IPv6,
	})
	p.addEventLocked("system", "info", "admin", "", n.ID, "Added remote node "+n.Name, fmt.Sprintf("Registered %s (%s) dynamically.", n.Host, n.Region))
	return n
}

func (p *Provider) UpdateNode(id string, patch model.NodeRecord) (model.NodeRecord, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for i := range p.nodes {
		if p.nodes[i].record.ID == id {
			r := &p.nodes[i].record
			if patch.Name != "" {
				r.Name = patch.Name
			}
			if patch.Region != "" {
				r.Region = patch.Region
			}
			if patch.Host != "" {
				r.Host = patch.Host
			}
			if patch.Port > 0 {
				r.Port = patch.Port
			}
			if patch.Protocol != "" {
				r.Protocol = patch.Protocol
			}
			if patch.Notes != "" {
				r.Notes = patch.Notes
			}
			r.IPv6Primary = patch.IPv6Primary
			r.SharedIPv4 = patch.SharedIPv4
			r.Pinned = patch.Pinned
			if patch.AgentEndpoint != "" {
				r.AgentEndpoint = patch.AgentEndpoint
			}
			if patch.HasAgentToken {
				r.HasAgentToken = true
			}
			r.UpdatedAt = time.Now().UTC()
			p.addEventLocked("system", "info", "admin", "", id, "Updated node "+r.Name, fmt.Sprintf("Updated metadata for %s (%s).", r.Name, r.Region))
			return *r, true
		}
	}
	return model.NodeRecord{}, false
}

func (p *Provider) DeleteNode(id string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	for i := range p.nodes {
		if p.nodes[i].record.ID == id {
			name := p.nodes[i].record.Name
			p.nodes = append(p.nodes[:i], p.nodes[i+1:]...)
			p.addEventLocked("system", "warn", "admin", "", id, "Removed node "+name, "Node removed from registry.")
			return true
		}
	}
	return false
}

func (p *Provider) SwitchExit(targetID, actor string, triggerType string) (model.FailoverDecision, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	now := time.Now().UTC()
	var prev, target *nodeSeed
	for i := range p.nodes {
		if p.nodes[i].record.ID == p.activeNodeID {
			prev = &p.nodes[i]
		}
		if p.nodes[i].record.ID == targetID || p.nodes[i].record.Name == targetID {
			target = &p.nodes[i]
		}
	}
	if target == nil {
		return model.FailoverDecision{}, fmt.Errorf("target node %q not found", targetID)
	}
	views := p.nodeViewsLocked(now)
	ev := failover.Evaluate(p.failoverCfg, views, p.lastSwitchAt, now)
	fromID, fromName, egBefore := "", "", ""
	if prev != nil {
		fromID, fromName, egBefore = prev.record.ID, prev.record.Name, prev.egressV4
	}
	p.activeNodeID = target.record.ID
	p.lastSwitchAt = now
	for i := range p.nodes {
		if p.nodes[i].record.ID == target.record.ID {
			p.nodes[i].record.Role = "active"
		} else if p.nodes[i].record.Enabled {
			p.nodes[i].record.Role = "standby"
		}
	}
	d := model.FailoverDecision{
		ID: failover.NewDecisionID(), CreatedAt: now, TriggerType: triggerType,
		FromNodeID: fromID, FromNodeName: fromName, ToNodeID: target.record.ID, ToNodeName: target.record.Name,
		Reason:            fmt.Sprintf("%s switched exit from %s to %s (demo verified).", actor, fromName, target.record.Name),
		Scores:            ev.Candidates,
		NewConnVerified:   true,
		OldConnNote:       fmt.Sprintf("Yamabiko live-switch: existing flows drain on %s; new connections verified on %s (simulated).", fromName, target.record.Name),
		EgressBefore:      egBefore,
		EgressAfter:       target.egressV4,
		Outcome:           "switched",
		RecommendedAction: "Monitor packet loss and RTT stability over the next 5 minutes.",
	}
	p.decisions = append([]model.FailoverDecision{d}, p.decisions...)
	p.addEventLocked("failover", "info", actor, "", target.record.ID,
		fmt.Sprintf("Switched exit %s → %s", fromName, target.record.Name), d.OldConnNote)
	return d, nil
}

func (p *Provider) FailoverState() (model.FailoverConfig, model.FailoverEvaluation, []model.FailoverDecision) {
	p.mu.Lock()
	defer p.mu.Unlock()
	now := time.Now().UTC()
	ev := failover.Evaluate(p.failoverCfg, p.nodeViewsLocked(now), p.lastSwitchAt, now)
	return p.failoverCfg, ev, append([]model.FailoverDecision{}, p.decisions...)
}

func (p *Provider) SetFailoverConfig(cfg model.FailoverConfig, actor string) model.FailoverConfig {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.failoverCfg = cfg
	p.addEventLocked("failover", "info", actor, "", "", "Updated failover configuration",
		fmt.Sprintf("Mode=%s, hysteresis=%d, cooldown=%ds, protect_pinned=%v", cfg.Mode, cfg.HysteresisMargin, cfg.CooldownSeconds, cfg.ProtectPinnedPrimary))
	return p.failoverCfg
}

func (p *Provider) devicesLocked(now time.Time) []model.DeviceRecord {
	const gb = uint64(1024 * 1024 * 1024)
	out := make([]model.DeviceRecord, 0, len(p.devices))
	for _, ds := range p.devices {
		d := ds.dev
		jit := 0.85 + 0.3*math.Sin(float64(p.tick)*0.5+float64(len(d.MAC)))
		d.LiveRxBps = model.Simulated(ds.rxMbps*1_000_000*jit, "bps", "demo:simulated", now)
		d.LiveTxBps = model.Simulated(ds.txMbps*1_000_000*jit, "bps", "demo:simulated", now)
		d.TodayRxBytes = model.Simulated(uint64(ds.dayRxGB*float64(gb)), "bytes", "demo:simulated", now)
		d.TodayTxBytes = model.Simulated(uint64(ds.dayTxGB*float64(gb)), "bytes", "demo:simulated", now)
		d.WeekBytes = model.Simulated(uint64((ds.dayRxGB+ds.dayTxGB)*6.2*float64(gb)), "bytes", "demo:simulated", now)
		d.MonthBytes = model.Simulated(uint64((ds.dayRxGB+ds.dayTxGB)*26.5*float64(gb)), "bytes", "demo:simulated", now)
		out = append(out, d)
	}
	return out
}

func (p *Provider) Devices() []model.DeviceRecord {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.devicesLocked(time.Now().UTC())
}

func (p *Provider) UpdateDeviceProfile(mac, alias, groupName, notes string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	for i := range p.devices {
		if strings.EqualFold(p.devices[i].dev.MAC, mac) {
			p.devices[i].dev.Alias = alias
			p.devices[i].dev.GroupName = groupName
			p.devices[i].dev.Notes = notes
			return true
		}
	}
	return false
}

func (p *Provider) UpdateDeviceControl(mac string, ctrl model.DeviceControlPolicy, actor string) (model.DeviceControlPolicy, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for i := range p.devices {
		if strings.EqualFold(p.devices[i].dev.MAC, mac) {
			ctrl.MAC = p.devices[i].dev.MAC
			ctrl.UpdatedAt = time.Now().UTC()
			if ctrl.Paused {
				ctrl.EnforcedState = "active"
				ctrl.EnforcedReason = "Demo: paused & verified in inet linklab_guard/paused_macs"
			} else if ctrl.DownLimitMbps > 0 || ctrl.UpLimitMbps > 0 {
				ctrl.EnforcedState = "active"
				ctrl.EnforcedReason = fmt.Sprintf("Demo: tc-cake rate cap ↓%.0f / ↑%.0f Mbps active", ctrl.DownLimitMbps, ctrl.UpLimitMbps)
			} else {
				ctrl.EnforcedState = "none"
				ctrl.EnforcedReason = "No active restrictions"
			}
			p.devices[i].dev.Control = ctrl
			p.addEventLocked("policy", "info", actor, mac, "", "Updated control for "+p.devices[i].dev.Alias, ctrl.EnforcedReason)
			return ctrl, true
		}
	}
	return model.DeviceControlPolicy{}, false
}

func (p *Provider) APs() []model.AccessPointInfo {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.apsLocked(time.Now().UTC())
}

func (p *Provider) UpsertAP(ap model.AccessPointInfo) model.AccessPointInfo {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.removedAPs == nil {
		p.removedAPs = map[string]bool{}
	}
	delete(p.removedAPs, ap.ID)
	ap.CollectedAt = time.Now().UTC()
	ap.Simulated = true
	if ap.Status == "" {
		if ap.AdapterType == "generic_readonly" {
			ap.Status = "unsupported"
			if ap.Reason == "" {
				ap.Reason = "Generic read-only AP adapter (wireless telemetry disabled)"
			}
		} else {
			ap.Status = "online"
		}
	}
	if ap.Source == "" {
		ap.Source = "demo:simulated"
	}
	for i := range p.extraAPs {
		if p.extraAPs[i].ID == ap.ID {
			p.extraAPs[i] = ap
			return ap
		}
	}
	p.extraAPs = append(p.extraAPs, ap)
	p.addEventLocked("wireless", "info", "admin", "", "", "Configured AP adapter "+ap.Name, fmt.Sprintf("%s (%s)", ap.Host, ap.AdapterType))
	return ap
}

func (p *Provider) DeleteAP(id string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.removedAPs == nil {
		p.removedAPs = map[string]bool{}
	}
	p.removedAPs[id] = true
	for i := range p.extraAPs {
		if p.extraAPs[i].ID == id {
			p.extraAPs = append(p.extraAPs[:i], p.extraAPs[i+1:]...)
			break
		}
	}
	p.addEventLocked("wireless", "info", "admin", "", "", "Removed AP adapter "+id, "Removed from demo registry.")
	return true
}

func (p *Provider) Topology() model.TopologyGraph {
	p.mu.Lock()
	defer p.mu.Unlock()
	now := time.Now().UTC()
	spd2500 := 2500
	g := model.TopologyGraph{
		Nodes: []model.TopoNode{}, Edges: []model.TopoEdge{}, HasFloorplan: p.hasFloorplan,
		CollectedAt: now, Simulated: true,
	}
	addPos := func(n *model.TopoNode, x, y float64) {
		if custom, ok := p.layout[n.ID]; ok {
			cx, cy := custom[0], custom[1]
			n.X, n.Y = &cx, &cy
		} else {
			n.X, n.Y = &x, &y
		}
	}
	modem := model.TopoNode{ID: "modem", Kind: "modem", Label: "Fiber ONT", Subtitle: "Bridge / Optical", Status: "online", Origin: "user_confirmed", ProvenanceNote: "User-confirmed ISP handoff"}
	addPos(&modem, 100, 310)
	mainR := model.TopoNode{ID: "router:main", Kind: "router", Label: "Primary Router", Subtitle: "Stock · Read-Only", Status: "online", Origin: "user_confirmed", IP: "192.0.2.254", ParentID: "modem", ProvenanceNote: "Stock firmware router (no wireless SSH)"}
	addPos(&mainR, 305, 310)
	gw := model.TopoNode{ID: "gw:local", Kind: "gateway", Label: "LinkLab Gateway", Subtitle: "ARM64 · Debian 13", Status: "online", Origin: "auto_discovered", IP: "192.0.2.1", ParentID: "router:main", ProvenanceNote: "Auto-detected gateway host"}
	addPos(&gw, 520, 310)
	ap := model.TopoNode{ID: "ap:studio", Kind: "ap", Label: "Studio AP", Subtitle: "ImmortalWrt AX", Status: "online", Origin: "user_confirmed", IP: "192.0.2.2", ParentID: "gw:local", ProvenanceNote: "SSH adapter (iwinfo / station dump)"}
	addPos(&ap, 780, 410)
	g.Nodes = append(g.Nodes, modem, mainR, gw, ap)
	g.Edges = append(g.Edges,
		model.TopoEdge{ID: "e:m-r", Source: "modem", Target: "router:main", Origin: "user_confirmed", Medium: "ethernet", LinkSpeedMbps: &spd2500, Status: "active", ProvenanceNote: "Confirmed ISP uplink"},
		model.TopoEdge{ID: "e:r-g", Source: "router:main", Target: "gw:local", Origin: "user_confirmed", Medium: "ethernet", LinkSpeedMbps: &spd2500, Status: "active", ProvenanceNote: "Confirmed 2.5G link"},
		model.TopoEdge{ID: "e:g-a", Source: "gw:local", Target: "ap:studio", Origin: "user_confirmed", Medium: "ethernet", LinkSpeedMbps: &spd2500, Status: "active", ProvenanceNote: "Confirmed AP backhaul"},
	)

	// Wired & wireless clients (exact match to device list!)
	wiredIdx, wifiIdx := 0, 0
	for _, ds := range p.devices {
		d := ds.dev
		id := "dev:" + d.MAC
		parent := "gw:local"
		y := 180.0 + float64(wiredIdx)*54
		x := 780.0
		med := "ethernet"
		if d.ConnType == "wifi_5g" || d.ConnType == "wifi_24g" {
			parent = "ap:studio"
			x = 1045.0
			y = 148.0 + float64(wifiIdx)*46
			med = d.ConnType
			wifiIdx++
		} else {
			wiredIdx++
		}
		st := "offline"
		if d.Online {
			st = "online"
		}
		rx, tx := ds.rxMbps*1e6, ds.txMbps*1e6
		tn := model.TopoNode{
			ID: id, Kind: "client", Label: d.Alias, Subtitle: d.IP, Status: st,
			Origin: "auto_discovered", ParentID: parent, DeviceType: d.DeviceType,
			ConnType: d.ConnType, IP: d.IP, MAC: d.MAC, RSSIdBm: d.RSSIdBm,
			LiveRxBps: &rx, LiveTxBps: &tx, ProvenanceNote: "Auto-discovered via neighbor/wireless table",
		}
		addPos(&tn, x, y)
		g.Nodes = append(g.Nodes, tn)
		g.Edges = append(g.Edges, model.TopoEdge{
			ID: "e:" + parent + "->" + id, Source: parent, Target: id, Origin: "auto_discovered",
			Medium: med, LiveRxBps: &rx, LiveTxBps: &tx, Status: st, ProvenanceNote: "Measured link",
		})
	}

	// Remote VPS exits spaced evenly along top row
	for i, n := range p.nodes {
		nid := "vps:" + n.record.ID
		st := "standby"
		if n.record.ID == p.activeNodeID {
			st = "active"
		}
		sub := n.record.Region
		if n.record.IPv6Primary {
			sub = "Frankfurt · IPv6"
		}
		tn := model.TopoNode{
			ID: nid, Kind: "vps", Label: n.record.Name, Subtitle: sub, Status: "online",
			Origin: "user_confirmed", ParentID: "gw:local", IP: n.record.Host, NodeID: n.record.ID,
			ProvenanceNote: "Dynamic VPS exit node",
		}
		addPos(&tn, 120.0+float64(i*200), 62.0)
		g.Nodes = append(g.Nodes, tn)
		g.Edges = append(g.Edges, model.TopoEdge{
			ID: "e:gw->" + nid, Source: "gw:local", Target: nid, Origin: "user_confirmed",
			Medium: "tunnel", Label: fmt.Sprintf("%.0f ms", n.rttMs), Status: st,
			ProvenanceNote: "Tsubasa tunnel exit",
		})
	}
	g.Edges = append(g.Edges, p.extraEdges...)
	return g
}

func (p *Provider) SaveLayout(positions map[string][2]float64) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for k, v := range positions {
		p.layout[k] = v
	}
}

func (p *Provider) AddEdge(e model.TopoEdge) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.extraEdges = append(p.extraEdges, e)
}

func (p *Provider) DeleteEdge(id string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	for i := range p.extraEdges {
		if p.extraEdges[i].ID == id {
			p.extraEdges = append(p.extraEdges[:i], p.extraEdges[i+1:]...)
			return true
		}
	}
	return false
}

func (p *Provider) Events(cat, sev, device, node, search string, since time.Time) []model.TimelineEvent {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := []model.TimelineEvent{}
	q := strings.ToLower(search)
	for _, e := range p.events {
		if cat != "" && e.Category != cat {
			continue
		}
		if sev != "" && e.Severity != sev {
			continue
		}
		if device != "" && !strings.EqualFold(e.DeviceMAC, device) {
			continue
		}
		if node != "" && e.NodeID != node {
			continue
		}
		if !since.IsZero() && e.Timestamp.Before(since) {
			continue
		}
		if q != "" && !strings.Contains(strings.ToLower(e.Title+" "+e.Summary), q) {
			continue
		}
		out = append(out, e)
	}
	return out
}

func (p *Provider) AckEvent(id int64) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	for i := range p.events {
		if p.events[i].ID == id {
			p.events[i].Acked = true
			return true
		}
	}
	return false
}

func (p *Provider) Policies() ([]model.PolicyRule, []model.PolicyRule) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]model.PolicyRule{}, p.policies...), append([]model.PolicyRule{}, p.drafts...)
}

func (p *Provider) SaveDraft(r model.PolicyRule) {
	p.mu.Lock()
	defer p.mu.Unlock()
	r.Status = "draft"
	r.UpdatedAt = time.Now().UTC()
	if r.ID == "" {
		b := make([]byte, 4)
		_, _ = rand.Read(b)
		r.ID = "pol-" + hex.EncodeToString(b)
	}
	for i := range p.drafts {
		if p.drafts[i].ID == r.ID {
			p.drafts[i] = r
			return
		}
	}
	p.drafts = append(p.drafts, r)
}

func (p *Provider) DiscardDrafts() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.drafts = nil
}

func (p *Provider) CommitDrafts(actor string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.drafts) == 0 {
		return
	}
	byID := map[string]model.PolicyRule{}
	for _, a := range p.policies {
		byID[a.ID] = a
	}
	for _, d := range p.drafts {
		if del, _ := d.Spec["_delete"].(bool); del {
			delete(byID, d.ID)
			continue
		}
		d.Status = "active"
		byID[d.ID] = d
	}
	next := make([]model.PolicyRule, 0, len(byID))
	for _, r := range byID {
		next = append(next, r)
	}
	p.policies = next
	count := len(p.drafts)
	p.drafts = nil
	p.addEventLocked("policy", "info", actor, "", "", fmt.Sprintf("Committed %d policy draft(s)", count), "Pre-commit snapshot created and verified (demo).")
}

func (p *Provider) Speedtests() []model.SpeedtestResult {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]model.SpeedtestResult{}, p.speedtests...)
}

func (p *Provider) RunSpeedtest(mode, targetNodeID string) model.SpeedtestResult {
	p.mu.Lock()
	defer p.mu.Unlock()
	now := time.Now().UTC()
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	label, dl, ul, lat, jit, loss, eg := "Direct WAN ISP", 904.2, 116.8, 12.1, 1.4, 0.0, "198.51.100.14"
	switch mode {
	case "lan":
		label, dl, ul, lat, jit, loss, eg = "Gateway Loopback / LAN", 2345.0, 2310.2, 0.31, 0.05, 0.0, "192.0.2.1"
	case "exit":
		n := p.activeNodeLocked()
		for i := range p.nodes {
			if p.nodes[i].record.ID == targetNodeID {
				n = &p.nodes[i]
				break
			}
		}
		if n != nil {
			label = n.record.Name + " (" + n.record.Region + ")"
			dl = round1(n.btlBwMbps * 0.86)
			ul = round1(n.btlBwMbps * 0.24)
			lat = n.rttMs
			jit = n.jitterMs
			loss = n.lossPct
			eg = n.egressV4
		}
	}
	st := now.Add(-4 * time.Second)
	res := model.SpeedtestResult{
		ID: "spd-" + hex.EncodeToString(b), StartedAt: st, FinishedAt: &now, Mode: mode,
		TargetNodeID: targetNodeID, TargetLabel: label, DownloadMbps: &dl, UploadMbps: &ul,
		LatencyMs: &lat, JitterMs: &jit, LossPct: &loss, EgressIP: eg, Status: "completed", Simulated: true,
	}
	p.speedtests = append([]model.SpeedtestResult{res}, p.speedtests...)
	return res
}

func (p *Provider) UpdateComponents() []model.ComponentUpdateInfo {
	p.mu.Lock()
	defer p.mu.Unlock()
	now := time.Now().UTC()
	outdated := false
	curTsubasa := p.latestVer
	for _, n := range p.nodes {
		if n.record.Version != p.latestVer {
			outdated = true
			curTsubasa = n.record.Version
			break
		}
	}
	return []model.ComponentUpdateInfo{
		{
			Component: "linklab", Repo: "tony-wang1990/LinkLab", CurrentVersion: "0.1.0", LatestVersion: "0.1.0",
			UpdateAvailable: false, ProtocolGenOK: true, ProtocolGenNote: "Up to date", Arch: "arm64",
			SignaturePresent: true, ChecksumPresent: true, CheckedAt: now, AutoInstall: false,
		},
		{
			Component: "yamabiko", Repo: "AFK-in-RL/yamabiko", CurrentVersion: "313.90", LatestVersion: p.latestVer,
			UpdateAvailable: true, ProtocolGenOK: true, ProtocolGenNote: "Compatible protocol generation 31",
			Arch: "arm64", AssetName: "yamabiko-" + p.latestVer + "-linux-arm64.tar.gz",
			SignaturePresent: true, ChecksumPresent: true, PublishedAt: "2026-12-30T16:35:00Z",
			ReleaseNotes: "Improved stream pacing, FEC recovery tuning, and updated route probe stability (demo metadata).",
			ReleaseURL:   "https://github.com/AFK-in-RL/yamabiko/releases", CheckedAt: now, AutoInstall: false,
		},
		{
			Component: "tsubasa", Repo: "AFK-in-RL/tsubasa", CurrentVersion: curTsubasa, LatestVersion: p.latestVer,
			UpdateAvailable: outdated, ProtocolGenOK: true, ProtocolGenNote: "Compatible protocol generation 31",
			Arch: "amd64", AssetName: "tsubasa-" + p.latestVer + "-linux-amd64.tar.gz",
			SignaturePresent: true, ChecksumPresent: true, PublishedAt: "2026-12-30T16:35:00Z",
			ReleaseNotes: "Same generation 31 zero-drop SIGHUP reload support with improved loss recovery (demo metadata).",
			ReleaseURL:   "https://github.com/AFK-in-RL/tsubasa/releases", CheckedAt: now, AutoInstall: false,
		},
	}
}

func (p *Provider) RunUpdate(scope, component, targetVer, nodeID, idempKey, actor string, simulateFail bool) model.UpdateJob {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, j := range p.updateJobs {
		if j.IdempotencyKey == idempKey {
			return j
		}
	}
	now := time.Now().UTC()
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	jid := "upd-" + hex.EncodeToString(b)
	if targetVer == "" {
		targetVer = p.latestVer
	}

	var ordered []int
	switch scope {
	case "node":
		for i := range p.nodes {
			if p.nodes[i].record.ID == nodeID {
				ordered = append(ordered, i)
			}
		}
	case "gateway":
		ordered = nil
	default: // fleet: standby first (alphabetical), active last!
		for i := range p.nodes {
			if p.nodes[i].record.Enabled && p.nodes[i].record.ID != p.activeNodeID {
				ordered = append(ordered, i)
			}
		}
		sort.Slice(ordered, func(a, b int) bool {
			return p.nodes[ordered[a]].record.Name < p.nodes[ordered[b]].record.Name
		})
		for i := range p.nodes {
			if p.nodes[i].record.Enabled && p.nodes[i].record.ID == p.activeNodeID {
				ordered = append(ordered, i)
			}
		}
	}

	steps := []model.UpdateJobStep{}
	halted := false
	if scope == "gateway" {
		fin := now.Add(2 * time.Second)
		steps = append(steps, model.UpdateJobStep{
			ID: 1, JobID: jid, Seq: 1, NodeName: "linklab-gw-demo", RoleAtStart: "gateway",
			StepStatus: "succeeded", PrevVersion: "313.90", NewVersion: targetVer,
			SigVerified: true, SHA256Verified: true, ArchVerified: true,
			BackupPath: "/usr/local/bin/.linklab-backups/yamabiko.313.90.bak",
			LogText: "Simulated gateway update: Ed25519 OK -> SHA256 OK -> ELF arm64 OK -> backup saved -> atomic swap -> active tunnel verified.",
			StartedAt: now, FinishedAt: &fin,
		})
	} else {
		for seq, idx := range ordered {
			n := &p.nodes[idx]
			role := "standby"
			if n.record.ID == p.activeNodeID {
				role = "active"
			}
			fin := now.Add(time.Duration(seq+1) * 2 * time.Second)
			if halted {
				steps = append(steps, model.UpdateJobStep{
					ID: int64(seq + 1), JobID: jid, Seq: seq + 1, NodeID: n.record.ID, NodeName: n.record.Name,
					RoleAtStart: role, StepStatus: "halted", PrevVersion: n.record.Version, NewVersion: targetVer,
					ErrorMsg: "Halted immediately after previous node rolled back — node untouched.",
					StartedAt: now, FinishedAt: &fin,
				})
				continue
			}
			if simulateFail && seq == 1 {
				halted = true
				steps = append(steps, model.UpdateJobStep{
					ID: int64(seq + 1), JobID: jid, Seq: seq + 1, NodeID: n.record.ID, NodeName: n.record.Name,
					RoleAtStart: role, StepStatus: "rolled_back", PrevVersion: n.record.Version, NewVersion: targetVer,
					SigVerified: true, SHA256Verified: true, ArchVerified: true, RollbackDone: true,
					BackupPath: "/usr/local/bin/.linklab-backups/tsubasa-tun." + n.record.Version + ".bak",
					ErrorMsg:   "Simulated post-update health check timeout: automatically restored previous binary and verified recovery.",
					LogText:    "Ed25519 OK -> SHA256 OK -> backup created -> swapped -> health check FAILED -> ROLLBACK restored " + n.record.Version + " -> healthy.",
					StartedAt:  now, FinishedAt: &fin,
				})
				continue
			}
			prev := n.record.Version
			n.record.Version = targetVer
			steps = append(steps, model.UpdateJobStep{
				ID: int64(seq + 1), JobID: jid, Seq: seq + 1, NodeID: n.record.ID, NodeName: n.record.Name,
				RoleAtStart: role, StepStatus: "succeeded", PrevVersion: prev, NewVersion: targetVer,
				SigVerified: true, SHA256Verified: true, ArchVerified: true,
				BackupPath: "/usr/local/bin/.linklab-backups/tsubasa-tun." + prev + ".bak",
				LogText:    fmt.Sprintf("Standby-first order #%d (%s): Ed25519 OK -> SHA256 OK -> backup saved -> SIGHUP reload -> version & flows verified.", seq+1, role),
				StartedAt:  now, FinishedAt: &fin,
			})
		}
	}

	status := "completed"
	summary := fmt.Sprintf("Demo staged rollout (%s) completed: %d step(s) verified (standby first, active last).", scope, len(steps))
	if halted {
		status = "rolled_back"
		summary = "Demo failure drill: node #2 failed health check, automatically rolled back, and remaining nodes (incl. active) were halted untouched."
	}
	fin := now.Add(time.Duration(len(steps)+1) * time.Second)
	job := model.UpdateJob{
		ID: jid, IdempotencyKey: idempKey, TargetScope: scope, Component: component,
		TargetVersion: targetVer, Status: status, StartedBy: actor, StartedAt: now, FinishedAt: &fin,
		Summary: summary, Steps: steps,
	}
	p.updateJobs = append([]model.UpdateJob{job}, p.updateJobs...)
	p.addEventLocked("update", map[bool]string{true: "error", false: "info"}[halted], actor, "", "", "Update rollout "+status, summary)
	return job
}

func (p *Provider) UpdateJobs() []model.UpdateJob {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]model.UpdateJob{}, p.updateJobs...)
}

func (p *Provider) ListBackups() []model.BackupMeta {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := make([]model.BackupMeta, 0, len(p.backups))
	for _, b := range p.backups {
		out = append(out, b.meta)
	}
	return out
}

func (p *Provider) CreateBackup(label, actor string) model.BackupMeta {
	p.mu.Lock()
	defer p.mu.Unlock()
	now := time.Now().UTC()
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	raw, _ := json.MarshalIndent(map[string]any{
		"version": "1", "redacted": true, "nodes_count": len(p.nodes), "policies_count": len(p.policies), "failover_mode": p.failoverCfg.Mode,
	}, "", "  ")
	meta := model.BackupMeta{
		ID: "bkp-demo-" + hex.EncodeToString(b), CreatedAt: now, CreatedBy: actor,
		Label: label, Trigger: "manual", Redacted: true, SizeBytes: int64(len(raw)),
		SHA256: "9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08",
	}
	p.backups = append([]backupItem{{meta: meta, payload: string(raw)}}, p.backups...)
	p.addEventLocked("backup", "info", actor, "", "", "Created backup "+meta.ID, label)
	return meta
}

func (p *Provider) DiffBackup(id string) []model.BackupDiffEntry {
	return []model.BackupDiffEntry{
		{Section: "policies", Key: "Active policy count", Change: "modify", Before: "5", After: "5"},
		{Section: "failover", Key: "Mode", Change: "modify", Before: p.failoverCfg.Mode, After: "manual"},
	}
}

func (p *Provider) GetBackupPayload(id string) (model.BackupMeta, string, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, b := range p.backups {
		if b.meta.ID == id {
			return b.meta, b.payload, true
		}
	}
	return model.BackupMeta{}, "", false
}

func (p *Provider) RestoreBackup(id, actor string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	found := false
	for _, b := range p.backups {
		if b.meta.ID == id {
			found = true
			break
		}
	}
	if !found {
		return false
	}
	now := time.Now().UTC()
	rb := make([]byte, 4)
	_, _ = rand.Read(rb)
	raw, _ := json.MarshalIndent(map[string]any{
		"version": "1", "redacted": true, "pre_restore_of": id, "nodes_count": len(p.nodes), "policies_count": len(p.policies),
	}, "", "  ")
	pre := model.BackupMeta{
		ID: "bkp-pre-" + hex.EncodeToString(rb), CreatedAt: now, CreatedBy: actor,
		Label: "Auto pre_restore safety snapshot", Trigger: "pre_restore", Redacted: true, SizeBytes: int64(len(raw)),
		SHA256: "9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08",
	}
	p.backups = append([]backupItem{{meta: pre, payload: string(raw)}}, p.backups...)
	p.addEventLocked("backup", "info", actor, "", "", "Restored backup "+id, "Created pre_restore snapshot "+pre.ID+" before restoring "+id+".")
	return true
}

func (p *Provider) addEventLocked(cat, sev, actor, mac, node, title, summary string) {
	p.nextEventID++
	p.events = append([]model.TimelineEvent{{
		ID: p.nextEventID, Timestamp: time.Now().UTC(), Category: cat, Severity: sev,
		Actor: actor, DeviceMAC: mac, NodeID: node, Title: title, Summary: summary, Source: "demo:simulated",
	}}, p.events...)
}

func round1(v float64) float64 { return math.Round(v*10) / 10 }
