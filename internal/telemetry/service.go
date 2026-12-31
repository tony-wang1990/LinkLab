package telemetry

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/tony-wang1990/LinkLab/internal/adapter"
	"github.com/tony-wang1990/LinkLab/internal/adapter/ap"
	"github.com/tony-wang1990/LinkLab/internal/adapter/gateway"
	"github.com/tony-wang1990/LinkLab/internal/adapter/protocol"
	"github.com/tony-wang1990/LinkLab/internal/adapter/remote"
	"github.com/tony-wang1990/LinkLab/internal/capability"
	"github.com/tony-wang1990/LinkLab/internal/config"
	"github.com/tony-wang1990/LinkLab/internal/failover"
	"github.com/tony-wang1990/LinkLab/internal/model"
	"github.com/tony-wang1990/LinkLab/internal/store"
)

// SSEHub fans out live telemetry updates to connected browsers with clean disconnect handling.
type SSEHub struct {
	mu      sync.Mutex
	clients map[chan []byte]struct{}
}

func NewSSEHub() *SSEHub {
	return &SSEHub{clients: map[chan []byte]struct{}{}}
}

func (h *SSEHub) Subscribe() (chan []byte, func()) {
	ch := make(chan []byte, 8)
	h.mu.Lock()
	h.clients[ch] = struct{}{}
	h.mu.Unlock()
	return ch, func() {
		h.mu.Lock()
		delete(h.clients, ch)
		close(ch)
		h.mu.Unlock()
	}
}

func (h *SSEHub) ClientCount() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.clients)
}

func (h *SSEHub) Broadcast(event string, payload any) {
	b, err := json.Marshal(payload)
	if err != nil {
		return
	}
	msg := []byte(fmt.Sprintf("event: %s\ndata: %s\n\n", event, b))
	h.mu.Lock()
	defer h.mu.Unlock()
	for ch := range h.clients {
		select {
		case ch <- msg:
		default:
			// drop stale frame rather than stalling collector
		}
	}
}

type devRateSample struct {
	rx uint64
	tx uint64
	at time.Time
}

// Service manages genuine production telemetry collection, SQLite storage, and SSE publishing.
// It NEVER synthesizes fake/simulated values.
type Service struct {
	cfg      config.Config
	st       *store.Store
	gw       *gateway.LinuxGateway
	yamabiko *protocol.YamabikoAdapter
	proto    adapter.ProtocolAdapter
	agentCli *remote.AgentClient
	hub      *SSEHub

	mu              sync.RWMutex
	caps            model.CapabilityMatrix
	snap            model.GatewaySnapshot
	protoStatus     adapter.ProtocolStatus
	nodeProbes      map[string]adapter.ProtocolNodeProbe
	nodeServer      map[string]adapter.RemoteServerMetrics
	aps             []model.AccessPointInfo
	stations        map[string]adapter.WirelessStation // keyed by lower(mac)
	prevAPByMAC     map[string]string
	prevOnline      map[string]bool
	failStreak      map[string]int
	enforcedPause   map[string]bool
	prevDevCounters map[string]devRateSample
	devLiveRate     map[string][2]float64
	lastSwitchAt    time.Time
	todayPeakRx     float64
	todayPeakTx     float64
}

func NewService(cfg config.Config, st *store.Store, hub *SSEHub) *Service {
	var y *protocol.YamabikoAdapter
	if cfg.YamabikoSocket != "" || cfg.YamabikoConfig != "" {
		y = protocol.NewYamabikoAdapter(cfg.YamabikoSocket, cfg.YamabikoConfig)
	}
	var proto adapter.ProtocolAdapter
	switch strings.ToLower(strings.TrimSpace(cfg.ProtocolCore)) {
	case "yamabiko", "yamabiko-tsubasa":
		if y != nil {
			proto = y
		}
	case "mihomo":
		if cfg.MihomoAPIURL != "" {
			proto = protocol.NewMihomoAdapter(cfg.MihomoAPIURL, cfg.MihomoSecret, cfg.ProxyGroup)
		}
	case "sing-box", "singbox":
		if cfg.SingBoxAPIURL != "" {
			proto = protocol.NewSingBoxAdapter(cfg.SingBoxAPIURL, cfg.SingBoxSecret, cfg.ProxyGroup)
		} else if cfg.MihomoAPIURL != "" {
			proto = protocol.NewSingBoxAdapter(cfg.MihomoAPIURL, cfg.MihomoSecret, cfg.ProxyGroup)
		}
	case "wireguard", "wg":
		proto = protocol.NewWireGuardAdapter()
	default:
		if y != nil {
			proto = y
		} else if cfg.MihomoAPIURL != "" {
			proto = protocol.NewMihomoAdapter(cfg.MihomoAPIURL, cfg.MihomoSecret, cfg.ProxyGroup)
		} else if cfg.SingBoxAPIURL != "" {
			proto = protocol.NewSingBoxAdapter(cfg.SingBoxAPIURL, cfg.SingBoxSecret, cfg.ProxyGroup)
		}
	}
	s := &Service{
		cfg:             cfg,
		st:              st,
		gw:              gateway.NewLinuxGateway(),
		yamabiko:        y,
		proto:           proto,
		agentCli:        remote.NewAgentClient(),
		hub:             hub,
		nodeProbes:      map[string]adapter.ProtocolNodeProbe{},
		nodeServer:      map[string]adapter.RemoteServerMetrics{},
		stations:        map[string]adapter.WirelessStation{},
		prevAPByMAC:     map[string]string{},
		prevOnline:      map[string]bool{},
		failStreak:      map[string]int{},
		enforcedPause:   map[string]bool{},
		prevDevCounters: map[string]devRateSample{},
		devLiveRate:     map[string][2]float64{},
	}
	s.refreshCaps()
	return s
}

func (s *Service) Gateway() *gateway.LinuxGateway       { return s.gw }
func (s *Service) Yamabiko() *protocol.YamabikoAdapter { return s.yamabiko }

func (s *Service) Protocol() adapter.ProtocolAdapter {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.proto
}

func (s *Service) SetProtocol(p adapter.ProtocolAdapter) {
	s.mu.Lock()
	s.proto = p
	s.mu.Unlock()
}

func (s *Service) LastSwitchAt() time.Time {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.lastSwitchAt
}

func (s *Service) SetLastSwitchAt(t time.Time) {
	s.mu.Lock()
	s.lastSwitchAt = t.UTC()
	s.mu.Unlock()
}

func (s *Service) refreshCaps() model.CapabilityMatrix {
	aps, _ := s.st.ListAPConfigs()
	nodes, _ := s.st.ListNodes()
	boundVPS := 0
	for _, n := range nodes {
		if n.AgentEndpoint != "" {
			boundVPS++
		}
	}
	s.mu.RLock()
	yReach := s.protoStatus.Reachable
	s.mu.RUnlock()
	c := capability.Probe(capability.ProbeOptions{
		YamabikoSocketConfigured: s.yamabiko != nil && s.yamabiko.Configured(),
		YamabikoReachable:        yReach,
		APConfiguredCount:        len(aps),
		VPSAgentBoundCount:       boundVPS,
	})
	s.mu.Lock()
	s.caps = c
	s.mu.Unlock()
	return c
}

func (s *Service) Capabilities() model.CapabilityMatrix {
	s.mu.RLock()
	c := s.caps
	s.mu.RUnlock()
	return c
}

func (s *Service) CollectOnce(ctx context.Context) {
	caps := s.refreshCaps()
	now := time.Now().UTC()
	snap, err := s.gw.CollectSnapshot(ctx, caps)
	if err == nil {
		s.mu.Lock()
		if snap.WANRxBps.Value != nil && *snap.WANRxBps.Value > s.todayPeakRx {
			s.todayPeakRx = *snap.WANRxBps.Value
		}
		if snap.WANTxBps.Value != nil && *snap.WANTxBps.Value > s.todayPeakTx {
			s.todayPeakTx = *snap.WANTxBps.Value
		}
		s.snap = snap
		s.mu.Unlock()

		var wanRxBytes, wanTxBytes uint64
		hasWANCounters := false
		for _, ifc := range snap.Interfaces {
			if ifc.Role == "wan" {
				wanRxBytes += ifc.RxBytes
				wanTxBytes += ifc.TxBytes
				hasWANCounters = true
			}
		}
		if hasWANCounters {
			_ = s.st.RecordGatewayTrafficCounter(wanTxBytes, wanRxBytes, now)
		}

		pt := model.ThroughputPoint{
			Timestamp:   now,
			CPUPct:      snap.CPUPercent.Value,
			TempC:       snap.TempC.Value,
			ActiveConns: snap.ActiveConnections.Value,
			HealthScore: &snap.Health.Score,
			Source:      "proc:/proc/net/dev",
			Validity:    model.ValidityOK,
		}
		if snap.WANRxBps.Value != nil {
			pt.WanRxBps = *snap.WANRxBps.Value
		}
		if snap.WANTxBps.Value != nil {
			pt.WanTxBps = *snap.WANTxBps.Value
		}
		if snap.LANRxBps.Value != nil {
			pt.LanRxBps = *snap.LANRxBps.Value
		}
		if snap.LANTxBps.Value != nil {
			pt.LanTxBps = *snap.LANTxBps.Value
		}
		_ = s.st.InsertThroughput(pt)
	}

	// Devices from kernel neigh / DHCP
	if devs, err := s.gw.CollectDevices(ctx); err == nil {
		s.mu.RLock()
		stations := make(map[string]adapter.WirelessStation, len(s.stations))
		for k, v := range s.stations {
			stations[k] = v
		}
		s.mu.RUnlock()
		var macs []string
		for _, d := range devs {
			mac := strings.ToLower(d.MAC)
			macs = append(macs, mac)
			online := d.State == "REACHABLE" || d.State == "DELAY" || d.State == "STALE" || d.State == "PERMANENT" || d.State == "LEASE"
			connType, apName, ssid := "unknown", "", ""
			var rssi *int
			if st, ok := stations[mac]; ok {
				connType = mapBandToConn(st.Band)
				apName = st.APName
				ssid = st.SSID
				v := st.RSSIdBm
				rssi = &v
				if prev, had := s.prevAPByMAC[mac]; had && prev != "" && prev != apName {
					_, _ = s.st.AppendEvent(model.TimelineEvent{
						Timestamp: now, Category: "wireless", Severity: "info", Actor: "collector",
						DeviceMAC: mac, Title: "Client roamed AP",
						Summary: fmt.Sprintf("%s roamed from %s to %s (%d dBm)", mac, prev, apName, st.RSSIdBm),
						Source:  st.Source,
					})
				}
				s.prevAPByMAC[mac] = apName
			}
			_ = s.st.UpsertDeviceMeta(mac, d.IP, d.IPv6, d.Hostname, "", "default", "unknown", "", connType, apName, ssid, rssi, online, "", now)
			if prev, had := s.prevOnline[mac]; had && prev != online {
				evt := "Device went offline"
				if online {
					evt = "Device came online"
				}
				_, _ = s.st.AppendEvent(model.TimelineEvent{
					Timestamp: now, Category: "device", Severity: "info", Actor: "collector",
					DeviceMAC: mac, Title: evt,
					Summary: fmt.Sprintf("%s (%s)", d.Hostname, d.IP),
					Source:  d.Source,
				})
			}
			s.prevOnline[mac] = online
		}

		// Per-device nftables byte-counter accounting (only when CAP_NET_ADMIN / root is active).
		if caps.CanManageNet && len(macs) > 0 {
			_ = s.gw.SyncDeviceAccounting(ctx, macs)
			if counters, ok := s.gw.CollectDeviceCounters(ctx); ok {
				s.mu.Lock()
				for mac, c := range counters {
					if prev, had := s.prevDevCounters[mac]; had {
						dt := now.Sub(prev.at).Seconds()
						if dt >= 0.2 {
							var rxBps, txBps float64
							if c.RxBytes >= prev.rx {
								rxBps = float64(c.RxBytes-prev.rx) * 8 / dt
							}
							if c.TxBytes >= prev.tx {
								txBps = float64(c.TxBytes-prev.tx) * 8 / dt
							}
							s.devLiveRate[mac] = [2]float64{rxBps, txBps}
						}
					}
					s.prevDevCounters[mac] = devRateSample{rx: c.RxBytes, tx: c.TxBytes, at: now}
				}
				s.mu.Unlock()
				for mac, c := range counters {
					_ = s.st.RecordDeviceTrafficCounter(mac, c.RxBytes, c.TxBytes, now)
				}
			}
		}
	}

	s.hub.Broadcast("tick", map[string]any{
		"ts":         time.Now().UTC(),
		"cpu_pct":    snap.CPUPercent.Value,
		"wan_rx_bps": snap.WANRxBps.Value,
		"wan_tx_bps": snap.WANTxBps.Value,
		"health":     snap.Health.Score,
	})
}

func (s *Service) CollectExternalOnce(ctx context.Context) {
	now := time.Now().UTC()
	nodes, _ := s.st.ListNodes()
	probedNodeIDs := map[string]bool{}

	// 1. Local protocol adapter control plane (Yamabiko, Mihomo, sing-box, or WireGuard)
	proto := s.Protocol()
	if proto != nil {
		shouldPoll := true
		if y, ok := proto.(*protocol.YamabikoAdapter); ok && !y.Configured() {
			shouldPoll = false
		}
		if shouldPoll {
			if st, err := proto.Status(ctx); err == nil {
				s.mu.Lock()
				s.protoStatus = st
				s.mu.Unlock()
				if st.Active != "" {
					for _, n := range nodes {
						if n.Name == st.Active || n.ID == st.Active {
							_ = s.st.RecordNodeTrafficCounter(n.ID, "gateway_tunnel", st.BytesUp, st.BytesDown, now)
							rtt := st.RTTMs
							loss := st.LossPct
							ok := true
							_ = s.st.InsertNodeSample(n.ID, "gateway", model.NodeHistoryPoint{
								SampledAt: now, SourceKind: "gateway", RTTMs: &rtt, LossPct: &loss, Reachable: &ok,
							}, "", "", "")
						}
					}
				}
			} else {
				src := proto.Name()
				if y, ok := proto.(*protocol.YamabikoAdapter); ok {
					src = y.ControlAddr
				}
				s.mu.Lock()
				s.protoStatus = adapter.ProtocolStatus{Adapter: proto.Name(), Reachable: false, Error: config.RedactError(err), Source: src, At: now}
				s.mu.Unlock()
			}

			if probes, err := proto.ProbeNodes(ctx); err == nil {
				for _, p := range probes {
					s.mu.Lock()
					s.nodeProbes[p.Name] = p
					s.mu.Unlock()
					for _, n := range nodes {
						if n.Name == p.Name || n.ID == p.Name {
							probedNodeIDs[n.ID] = true
							s.mu.Lock()
							if p.OK {
								s.failStreak[n.ID] = 0
							} else {
								s.failStreak[n.ID]++
							}
							s.mu.Unlock()
							okVal := p.OK
							var rttPtr *float64
							if p.OK {
								v := float64(p.RTTMs)
								rttPtr = &v
							}
							_ = s.st.InsertNodeSample(n.ID, "probe", model.NodeHistoryPoint{
								SampledAt: p.At, SourceKind: "probe", RTTMs: rttPtr, Reachable: &okVal,
							}, "", "", "")
						}
					}
				}
			}
		}
	}

	// 2. Remote VPS nodes paired with linklab-agent
	for _, n := range nodes {
		if !n.Enabled || n.AgentEndpoint == "" {
			continue
		}
		tok, _ := s.st.GetNodeAgentToken(n.ID)
		m, err := s.agentCli.CollectMetrics(ctx, n, tok)
		if err != nil {
			reach := false
			_ = s.st.InsertNodeSample(n.ID, "server", model.NodeHistoryPoint{SampledAt: now, SourceKind: "server", Reachable: &reach}, "", "", "")
			continue
		}
		s.mu.Lock()
		s.nodeServer[n.ID] = m
		s.mu.Unlock()

		// Update dynamic metadata on node record
		if m.Version != "" || m.StreamsMode != nil {
			n.Version = m.Version
			n.StreamsMode = m.StreamsMode
			_ = s.st.UpsertNode(n, "", "")
		}

		// Record independent traffic ledger basis separately!
		_ = s.st.RecordNodeTrafficCounter(n.ID, "vps_agent_nic", m.NICTxBytes, m.NICRxBytes, m.CollectedAt)
		if m.ControlUpB != nil && m.ControlDownB != nil {
			_ = s.st.RecordNodeTrafficCounter(n.ID, "tsubasa_control", *m.ControlUpB, *m.ControlDownB, m.CollectedAt)
		}
		cpu, memPct := m.CPUPct, 0.0
		if m.MemTotalMB > 0 {
			memPct = float64(m.MemUsedMB) / float64(m.MemTotalMB) * 100
		}
		rx, tx := m.NICRxBps, m.NICTxBps
		reach := true
		_ = s.st.InsertNodeSample(n.ID, "server", model.NodeHistoryPoint{
			SampledAt: m.CollectedAt, SourceKind: "server", CPUPct: &cpu, MemPct: &memPct, RxBps: &rx, TxBps: &tx, Reachable: &reach,
		}, m.IPv4, m.IPv6, "")
	}

	// 3. Lightweight TCP fallback probe for enabled nodes without a protocol probe this tick.
	dialer := net.Dialer{Timeout: 2 * time.Second}
	for _, n := range nodes {
		if !n.Enabled || probedNodeIDs[n.ID] || n.Host == "" || n.Port <= 0 {
			continue
		}
		addr := net.JoinHostPort(n.Host, strconv.Itoa(n.Port))
		t0 := time.Now()
		conn, err := dialer.DialContext(ctx, "tcp", addr)
		rttMs := time.Since(t0).Milliseconds()
		ok := err == nil
		if conn != nil {
			_ = conn.Close()
		}
		p := adapter.ProtocolNodeProbe{
			Name: n.Name, Server: addr, Transport: "tcp", RTTMs: rttMs, OK: ok, Source: "probe:tcp", At: now,
		}
		s.mu.Lock()
		s.nodeProbes[n.Name] = p
		if ok {
			s.failStreak[n.ID] = 0
		} else {
			s.failStreak[n.ID]++
		}
		s.mu.Unlock()
		var rttPtr *float64
		if ok {
			v := float64(rttMs)
			rttPtr = &v
		}
		_ = s.st.InsertNodeSample(n.ID, "probe", model.NodeHistoryPoint{
			SampledAt: now, SourceKind: "probe", RTTMs: rttPtr, Reachable: &ok,
		}, "", "", "")
	}

	// 4. Configured AP adapters (read-only)
	apCfgs, _ := s.st.ListAPConfigs()
	var apInfos []model.AccessPointInfo
	newStations := map[string]adapter.WirelessStation{}
	for _, ac := range apCfgs {
		if !ac.Enabled {
			continue
		}
		var drv adapter.APAdapter
		if ac.AdapterType == "generic_readonly" {
			drv = ap.GenericReadOnlyAP{Cfg: ac}
		} else {
			drv = ap.OpenWrtSSHAP{Cfg: ac}
		}
		info, stList, _ := drv.Collect(ctx)
		apInfos = append(apInfos, info)
		for _, st := range stList {
			newStations[strings.ToLower(st.MAC)] = st
		}
	}
	s.mu.Lock()
	s.aps = apInfos
	s.stations = newStations
	s.mu.Unlock()
	s.refreshCaps()
}

func (s *Service) StartLoops(ctx context.Context) {
	// Prime two fast CPU/rate samples so the initial UI renders real rates instead of awaiting delta.
	s.CollectOnce(ctx)
	time.Sleep(400 * time.Millisecond)
	s.CollectOnce(ctx)
	s.CollectExternalOnce(ctx)

	go func() {
		pruneTick := time.NewTicker(10 * time.Minute)
		extTick := time.NewTicker(15 * time.Second)
		autoTick := time.NewTicker(30 * time.Second)
		defer pruneTick.Stop()
		defer extTick.Stop()
		defer autoTick.Stop()
		for {
			wait := 10 * time.Second
			if s.hub.ClientCount() > 0 {
				wait = 2 * time.Second
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(wait):
				s.CollectOnce(ctx)
			case <-extTick.C:
				s.CollectExternalOnce(ctx)
			case <-autoTick.C:
				now := time.Now().UTC()
				s.ReconcileDeviceControls(ctx, now)
				_, _ = s.EvaluateAndApplyFailover(ctx, now)
			case <-pruneTick.C:
				_ = s.st.PruneOldSamples(s.cfg.RetentionDays)
			}
		}
	}()
}

// --- Read Views (strictly genuine, never fabricated) ---

func (s *Service) Snapshot() model.GatewaySnapshot {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.snap.Hostname == "" {
		now := time.Now().UTC()
		return model.GatewaySnapshot{
			Hostname:          s.caps.Hostname,
			BoardModel:        s.caps.BoardModel,
			OSDistro:          s.caps.Distro,
			Kernel:            s.caps.Kernel,
			Arch:              s.caps.Arch,
			UptimeSec:         model.Missing[int64]("s", "proc", "initializing", now),
			CPUPercent:        model.Missing[float64]("%", "proc", "initializing", now),
			MemoryUsedMB:      model.Missing[int64]("MB", "proc", "initializing", now),
			MemoryTotalMB:     model.Missing[int64]("MB", "proc", "initializing", now),
			DiskUsedGB:        model.Missing[float64]("GB", "statfs", "initializing", now),
			DiskTotalGB:       model.Missing[float64]("GB", "statfs", "initializing", now),
			TempC:             model.Missing[float64]("°C", "sysfs", "initializing", now),
			ActiveConnections: model.Missing[int64]("conns", "conntrack", "initializing", now),
			WANRxBps:          model.Missing[float64]("bps", "proc", "initializing", now),
			WANTxBps:          model.Missing[float64]("bps", "proc", "initializing", now),
			LANRxBps:          model.Missing[float64]("bps", "proc", "initializing", now),
			LANTxBps:          model.Missing[float64]("bps", "proc", "initializing", now),
			WANIPv4:           model.Missing[string]("", "netlink", "initializing", now),
			WANIPv6:           model.Missing[string]("", "netlink", "initializing", now),
			EgressIPv4:        model.Unbound[string]("", "egress-probe", "unbound", now),
			EgressIPv6:        model.Unbound[string]("", "egress-probe", "unbound", now),
			Health:            model.HealthBreakdown{Score: 0, Grade: "unknown", Summary: "Initializing telemetry", Validity: model.ValidityMissing, CollectedAt: now},
		}
	}
	return s.snap
}

func (s *Service) ProtocolStatus() adapter.ProtocolStatus {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.protoStatus
}

func (s *Service) APs() []model.AccessPointInfo {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.aps == nil {
		return []model.AccessPointInfo{}
	}
	return append([]model.AccessPointInfo{}, s.aps...)
}

func (s *Service) BuildNodeViews() ([]model.NodeView, error) {
	nodes, err := s.st.ListNodes()
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	foCfg := failover.DefaultConfig()
	_, _ = s.st.GetSetting("failover_config", &foCfg)

	s.mu.RLock()
	ps := s.protoStatus
	probes := make(map[string]adapter.ProtocolNodeProbe, len(s.nodeProbes))
	for k, v := range s.nodeProbes {
		probes[k] = v
	}
	servers := make(map[string]adapter.RemoteServerMetrics, len(s.nodeServer))
	for k, v := range s.nodeServer {
		servers[k] = v
	}
	streaks := make(map[string]int, len(s.failStreak))
	for k, v := range s.failStreak {
		streaks[k] = v
	}
	s.mu.RUnlock()

	views := make([]model.NodeView, 0, len(nodes))
	for _, n := range nodes {
		// 1. Gateway stats strictly for active/matching node
		gw := model.NodeGatewayStats{
			Source:      "protocol-adapter",
			CollectedAt: now,
			Active:      n.Role == "active" || (ps.Reachable && ps.Active == n.Name),
		}
		if ps.Reachable && ps.Active == n.Name {
			gw.Source = ps.Source
			gw.CollectedAt = ps.At
			gw.RTTMs = model.OK(ps.RTTMs, "ms", ps.Source, ps.At)
			gw.MinRTTMs = model.OK(ps.MinRTTMs, "ms", ps.Source, ps.At)
			gw.LossPct = model.OK(ps.LossPct, "%", ps.Source, ps.At)
			gw.BtlBwMbps = model.OK(ps.BtlBwMbps, "Mbps", ps.Source, ps.At)
			gw.Delivered = model.OK(ps.Delivered, "pkts", ps.Source, ps.At)
			gw.Recovered = model.OK(ps.Recovered, "pkts", ps.Source, ps.At)
			gw.BytesUp = model.OK(ps.BytesUp, "bytes", ps.Source, ps.At)
			gw.BytesDown = model.OK(ps.BytesDown, "bytes", ps.Source, ps.At)
			sec := ps.Secured
			gw.Secured = &sec
			pc := ps.Paths
			gw.PathsCount = &pc
			gw.ActiveFlows = model.OK(int64(ps.Flows), "flows", ps.Source, ps.At)
		} else {
			note := "Not currently active tunnel exit"
			if !ps.Reachable {
				note = "Protocol control socket not connected"
			}
			gw.RTTMs = model.Unbound[float64]("ms", "protocol-adapter", note, now)
			gw.MinRTTMs = model.Unbound[float64]("ms", "protocol-adapter", note, now)
			gw.LossPct = model.Unbound[float64]("%", "protocol-adapter", note, now)
			gw.BtlBwMbps = model.Unbound[float64]("Mbps", "protocol-adapter", note, now)
			gw.Delivered = model.Unbound[uint64]("pkts", "protocol-adapter", note, now)
			gw.Recovered = model.Unbound[uint64]("pkts", "protocol-adapter", note, now)
			gw.BytesUp = model.Unbound[uint64]("bytes", "protocol-adapter", note, now)
			gw.BytesDown = model.Unbound[uint64]("bytes", "protocol-adapter", note, now)
			gw.ActiveFlows = model.Unbound[int64]("flows", "protocol-adapter", note, now)
		}

		// 2. Server stats strictly from this node's own linklab-agent
		sv := model.NodeServerStats{
			Source:      "vps_agent:" + n.ID,
			CollectedAt: now,
			AgentBound:  n.AgentEndpoint != "",
		}
		if m, ok := servers[n.ID]; ok {
			sv.Source = m.Source
			sv.CollectedAt = m.CollectedAt
			sv.CPUPercent = model.OK(m.CPUPct, "%", m.Source, m.CollectedAt)
			memPct := 0.0
			if m.MemTotalMB > 0 {
				memPct = float64(m.MemUsedMB) / float64(m.MemTotalMB) * 100
			}
			sv.MemoryPct = model.OK(memPct, "%", m.Source, m.CollectedAt)
			sv.MemoryUsedMB = model.OK(m.MemUsedMB, "MB", m.Source, m.CollectedAt)
			sv.MemoryTotalMB = model.OK(m.MemTotalMB, "MB", m.Source, m.CollectedAt)
			sv.DiskPct = model.OK(m.DiskPct, "%", m.Source, m.CollectedAt)
			sv.Load1 = model.OK(m.Load1, "", m.Source, m.CollectedAt)
			sv.UptimeSec = model.OK(m.UptimeSec, "s", m.Source, m.CollectedAt)
			sv.NICRxBps = model.OK(m.NICRxBps, "bps", m.Source, m.CollectedAt)
			sv.NICTxBps = model.OK(m.NICTxBps, "bps", m.Source, m.CollectedAt)
			sv.ServiceName = m.ServiceName
			sv.ServiceState = m.ServiceState
			sv.Version = m.Version
			sv.StreamsMode = m.StreamsMode
			if m.UsersCount != nil {
				sv.UsersCount = model.OK(*m.UsersCount, "users", m.Source, m.CollectedAt)
			} else {
				sv.UsersCount = model.Unsupported[int64]("users", m.Source, "tsubasa-tun control socket not bound", m.CollectedAt)
			}
			if m.FlowsCount != nil {
				sv.FlowsCount = model.OK(*m.FlowsCount, "flows", m.Source, m.CollectedAt)
			} else {
				sv.FlowsCount = model.Unsupported[int64]("flows", m.Source, "tsubasa-tun control socket not bound", m.CollectedAt)
			}
		} else {
			note := "linklab-agent not paired on this VPS"
			if n.AgentEndpoint != "" {
				note = "awaiting first successful poll from linklab-agent"
			}
			sv.CPUPercent = model.Unbound[float64]("%", sv.Source, note, now)
			sv.MemoryPct = model.Unbound[float64]("%", sv.Source, note, now)
			sv.MemoryUsedMB = model.Unbound[int64]("MB", sv.Source, note, now)
			sv.MemoryTotalMB = model.Unbound[int64]("MB", sv.Source, note, now)
			sv.DiskPct = model.Unbound[float64]("%", sv.Source, note, now)
			sv.Load1 = model.Unbound[float64]("", sv.Source, note, now)
			sv.UptimeSec = model.Unbound[int64]("s", sv.Source, note, now)
			sv.NICRxBps = model.Unbound[float64]("bps", sv.Source, note, now)
			sv.NICTxBps = model.Unbound[float64]("bps", sv.Source, note, now)
			sv.UsersCount = model.Unbound[int64]("users", sv.Source, note, now)
			sv.FlowsCount = model.Unbound[int64]("flows", sv.Source, note, now)
			sv.ServiceState = "unknown"
		}

		// 3. Independent probe stats with genuine SQLite window computation
		pr := model.NodeProbeStats{
			Source:           "probe",
			CollectedAt:      now,
			ConsecutiveFails: streaks[n.ID],
		}
		if p, ok := probes[n.Name]; ok {
			pr.Source = p.Source
			pr.CollectedAt = p.At
			pr.Reachable = model.OK(p.OK, "", p.Source, p.At)
			if p.OK {
				pr.RTTMs = model.OK(float64(p.RTTMs), "ms", p.Source, p.At)
			} else {
				pr.RTTMs = model.Missing[float64]("ms", p.Source, "probe failed", p.At)
			}
		} else {
			pr.Reachable = model.Missing[bool]("", "probe", "no probe sample recorded yet", now)
			pr.RTTMs = model.Missing[float64]("ms", "probe", "no probe sample recorded yet", now)
		}

		recent, avail24h, avail7d, _ := s.st.ComputeNodeProbeWindow(n.ID, now)
		if len(recent) > 0 {
			// Restore latest reachability/RTT from persisted samples after restart or direct DB seed.
			last := recent[len(recent)-1]
			if pr.Reachable.Validity != model.ValidityOK && last.Reachable != nil {
				pr.Reachable = model.OK(*last.Reachable, "", "probe:sqlite", last.SampledAt)
				pr.CollectedAt = last.SampledAt
				pr.Source = "probe:sqlite"
				if *last.Reachable && last.RTTMs != nil {
					pr.RTTMs = model.OK(*last.RTTMs, "ms", "probe:sqlite", last.SampledAt)
				}
			}
			// Derive consecutive fails from persisted tail if in-memory streak is 0.
			if pr.ConsecutiveFails == 0 {
				streak := 0
				for i := len(recent) - 1; i >= 0; i-- {
					if recent[i].Reachable != nil && !*recent[i].Reachable {
						streak++
					} else {
						break
					}
				}
				pr.ConsecutiveFails = streak
			}
			var totalProbes, failedProbes int
			var okRTTs []float64
			for _, pt := range recent {
				if pt.Reachable != nil {
					totalProbes++
					if !*pt.Reachable {
						failedProbes++
					} else if pt.RTTMs != nil {
						okRTTs = append(okRTTs, *pt.RTTMs)
					}
				}
			}
			if totalProbes > 0 {
				loss := round1(float64(failedProbes) * 100.0 / float64(totalProbes))
				pr.LossPct = model.OK(loss, "%", "probe:window", now)
			} else {
				pr.LossPct = model.Missing[float64]("%", "probe", "requires active probe series", now)
			}
			if len(okRTTs) >= 2 {
				var sumDiff float64
				for i := 1; i < len(okRTTs); i++ {
					sumDiff += math.Abs(okRTTs[i] - okRTTs[i-1])
				}
				jit := round1(sumDiff / float64(len(okRTTs)-1))
				pr.JitterMs = model.OK(jit, "ms", "probe:window", now)
			} else {
				pr.JitterMs = model.Missing[float64]("ms", "probe", "insufficient multi-sample jitter window", now)
			}
		} else {
			pr.JitterMs = model.Missing[float64]("ms", "probe", "insufficient multi-sample jitter window", now)
			pr.LossPct = model.Missing[float64]("%", "probe", "requires active probe series", now)
		}
		if avail24h != nil {
			pr.Availability24h = model.OK(*avail24h, "%", "probe:window-24h", now)
		} else {
			pr.Availability24h = model.Missing[float64]("%", "probe", "insufficient 24h probe history", now)
		}
		if avail7d != nil {
			pr.Availability7d = model.OK(*avail7d, "%", "probe:window-7d", now)
		} else {
			pr.Availability7d = model.Missing[float64]("%", "probe", "insufficient 7d probe history", now)
		}
		pr.EgressIPv4 = model.Unbound[string]("", "egress-probe", "egress IP probe not executed", now)
		pr.EgressIPv6 = model.Unbound[string]("", "egress-probe", "egress IP probe not executed", now)

		if pr.Reachable.Validity == model.ValidityOK {
			sc := failover.ScoreNode(model.NodeView{Node: n, ProbeStats: pr}, foCfg.MaxAllowedLossPct)
			hs := int(math.Round(sc.TotalScore))
			pr.HealthScore = &hs
		}

		ledger, _ := s.st.GetNodeTrafficLedger(n.ID, now)
		views = append(views, model.NodeView{
			Node:         n,
			GatewayStats: gw,
			ServerStats:  sv,
			ProbeStats:   pr,
			Ledger:       ledger,
		})
	}
	return views, nil
}

func (s *Service) BuildDevices() ([]model.DeviceRecord, error) {
	stored, err := s.st.ListStoredDevices()
	if err != nil {
		return nil, err
	}
	ctrls, _ := s.st.ListDeviceControls()
	ctrlByMAC := map[string]model.DeviceControlPolicy{}
	for _, c := range ctrls {
		ctrlByMAC[strings.ToLower(c.MAC)] = c
	}
	now := time.Now().UTC()
	summaries, _ := s.st.GetDeviceTrafficSummary(now)

	s.mu.RLock()
	rates := make(map[string][2]float64, len(s.devLiveRate))
	for k, v := range s.devLiveRate {
		rates[k] = v
	}
	s.mu.RUnlock()

	for i := range stored {
		mac := strings.ToLower(stored[i].MAC)
		if c, ok := ctrlByMAC[mac]; ok {
			stored[i].Control = c
		} else {
			stored[i].Control = model.DeviceControlPolicy{MAC: stored[i].MAC, EnforcedState: "none"}
		}
		if r, ok := rates[mac]; ok {
			stored[i].LiveRxBps = model.OK(r[0], "bps", "nft:inet/linklab_guard", now)
			stored[i].LiveTxBps = model.OK(r[1], "bps", "nft:inet/linklab_guard", now)
		} else {
			stored[i].LiveRxBps = model.Unsupported[float64]("bps", "per-device-acct", "per-client rate accounting requires gateway flow/nftables counter hook", now)
			stored[i].LiveTxBps = model.Unsupported[float64]("bps", "per-device-acct", "per-client rate accounting requires gateway flow/nftables counter hook", now)
		}
		if sm, ok := summaries[mac]; ok {
			stored[i].TodayRxBytes = model.OK(sm.TodayRx, "bytes", "nft:inet/linklab_guard", now)
			stored[i].TodayTxBytes = model.OK(sm.TodayTx, "bytes", "nft:inet/linklab_guard", now)
			stored[i].WeekBytes = model.OK(sm.WeekTotal, "bytes", "nft:inet/linklab_guard", now)
			stored[i].MonthBytes = model.OK(sm.MonthTotal, "bytes", "nft:inet/linklab_guard", now)
		} else {
			stored[i].TodayRxBytes = model.Unsupported[uint64]("bytes", "per-device-acct", "awaiting counter hook", now)
			stored[i].TodayTxBytes = model.Unsupported[uint64]("bytes", "per-device-acct", "awaiting counter hook", now)
			stored[i].WeekBytes = model.Unsupported[uint64]("bytes", "per-device-acct", "awaiting counter hook", now)
			stored[i].MonthBytes = model.Unsupported[uint64]("bytes", "per-device-acct", "awaiting counter hook", now)
		}
	}
	return stored, nil
}

func (s *Service) BuildTopology() (model.TopologyGraph, error) {
	now := time.Now().UTC()
	snap := s.Snapshot()
	caps := s.Capabilities()
	devices, _ := s.BuildDevices()
	nodes, _ := s.st.ListNodes()
	aps := s.APs()
	overrides, _ := s.st.ListTopologyOverrides()
	ovByKey := map[string]store.TopologyOverride{}
	for _, o := range overrides {
		ovByKey[o.EntityKey] = o
	}

	g := model.TopologyGraph{
		Nodes:       []model.TopoNode{},
		Edges:       []model.TopoEdge{},
		CollectedAt: now,
	}

	gwID := "gw:local"
	gwNode := model.TopoNode{
		ID: gwID, Kind: "gateway", Label: snap.Hostname, Subtitle: snap.BoardModel,
		Status: "online", Origin: "auto_discovered", IP: firstVal(snap.WANIPv4.Value),
		ProvenanceNote: "Auto-detected local Linux host via /proc and /sys",
	}
	if ov, ok := ovByKey[gwID]; ok {
		gwNode.X, gwNode.Y = ov.X, ov.Y
	}
	g.Nodes = append(g.Nodes, gwNode)

	for _, apInfo := range aps {
		apID := "ap:" + apInfo.ID
		g.Nodes = append(g.Nodes, model.TopoNode{
			ID: apID, Kind: "ap", Label: apInfo.Name, Subtitle: apInfo.AdapterType,
			Status: apInfo.Status, Origin: "user_confirmed", IP: apInfo.Host, ParentID: gwID,
			ProvenanceNote: apInfo.Source,
		})
		g.Edges = append(g.Edges, model.TopoEdge{
			ID: "e:" + gwID + "->" + apID, Source: gwID, Target: apID,
			Origin: "user_confirmed", Medium: "ethernet", LinkSpeedMbps: apInfo.UplinkSpeed,
			Status: "active", ProvenanceNote: "Configured AP adapter link",
		})
	}

	for _, d := range devices {
		did := "dev:" + d.MAC
		label := d.Alias
		if label == "" {
			label = d.Hostname
		}
		if label == "" {
			label = d.IP
		}
		if label == "" {
			label = d.MAC
		}
		parent := gwID
		medium := "unknown"
		if d.APName != "" {
			for _, apInfo := range aps {
				if apInfo.Name == d.APName {
					parent = "ap:" + apInfo.ID
					break
				}
			}
			medium = d.ConnType
		}
		status := "offline"
		if d.Online {
			status = "online"
		}
		tn := model.TopoNode{
			ID: did, Kind: "client", Label: label, Subtitle: d.IP, Status: status,
			Origin: "auto_discovered", ParentID: parent, DeviceType: d.DeviceType,
			ConnType: d.ConnType, IP: d.IP, MAC: d.MAC, RSSIdBm: d.RSSIdBm,
			ProvenanceNote: "Discovered via kernel neighbor table / DHCP leases",
		}
		if ov, ok := ovByKey[did]; ok {
			tn.X, tn.Y = ov.X, ov.Y
		}
		g.Nodes = append(g.Nodes, tn)
		g.Edges = append(g.Edges, model.TopoEdge{
			ID: "e:" + parent + "->" + did, Source: parent, Target: did,
			Origin: "auto_discovered", Medium: medium, Status: status,
			ProvenanceNote: "Inferred from neighbor/wireless table (intermediate unmanaged switches cannot be observed)",
		})
	}

	for _, n := range nodes {
		nid := "vps:" + n.ID
		st := "unknown"
		if !n.Enabled {
			st = "offline"
		} else if n.Role == "active" {
			st = "online"
		} else {
			st = "online"
		}
		sub := n.Region
		if n.IPv6Primary {
			sub += " · IPv6 Primary"
		}
		tn := model.TopoNode{
			ID: nid, Kind: "vps", Label: n.Name, Subtitle: sub, Status: st,
			Origin: "user_confirmed", ParentID: gwID, IP: n.Host, NodeID: n.ID,
			ProvenanceNote: "Registered remote node in LinkLab database",
		}
		if ov, ok := ovByKey[nid]; ok {
			tn.X, tn.Y = ov.X, ov.Y
		}
		g.Nodes = append(g.Nodes, tn)
		edgeStatus := "standby"
		if n.Role == "active" {
			edgeStatus = "active"
		}
		g.Edges = append(g.Edges, model.TopoEdge{
			ID: "e:" + gwID + "->" + nid, Source: gwID, Target: nid,
			Origin: "user_confirmed", Medium: "tunnel", Label: n.Protocol, Status: edgeStatus,
			ProvenanceNote: "Registered tunnel exit relationship",
		})
	}

	// Apply custom user_confirmed / planned edges
	for _, ov := range overrides {
		if ov.Kind == "edge" {
			var meta map[string]string
			_ = json.Unmarshal([]byte(ov.MetaJSON), &meta)
			g.Edges = append(g.Edges, model.TopoEdge{
				ID: ov.EntityKey, Source: ov.ParentKey, Target: meta["target"],
				Origin: ov.Origin, Medium: meta["medium"], Label: meta["label"], Status: ov.Origin,
				ProvenanceNote: "Manually added (" + ov.Origin + ")",
			})
		}
	}

	var fp any
	if found, _ := s.st.GetSetting("floorplan_json", &fp); found && fp != nil {
		g.HasFloorplan = true
	}
	_ = caps
	return g, nil
}

func (s *Service) BuildTrafficTotals() model.TrafficTotals {
	now := time.Now().UTC()
	s.mu.RLock()
	peakRx := s.todayPeakRx
	peakTx := s.todayPeakTx
	s.mu.RUnlock()

	todayRx, todayTx, weekRx, weekTx, monthRx, monthTx, hasData, err := s.st.GetGatewayTrafficTotals(now)
	if err == nil && hasData {
		return model.TrafficTotals{
			TodayRxBytes: model.OK(todayRx, "bytes", "proc:/proc/net/dev", now),
			TodayTxBytes: model.OK(todayTx, "bytes", "proc:/proc/net/dev", now),
			WeekRxBytes:  model.OK(weekRx, "bytes", "proc:/proc/net/dev", now),
			WeekTxBytes:  model.OK(weekTx, "bytes", "proc:/proc/net/dev", now),
			MonthRxBytes: model.OK(monthRx, "bytes", "proc:/proc/net/dev", now),
			MonthTxBytes: model.OK(monthTx, "bytes", "proc:/proc/net/dev", now),
			PeakRxBps:    model.OK(peakRx, "bps", "proc:/proc/net/dev", now),
			PeakTxBps:    model.OK(peakTx, "bps", "proc:/proc/net/dev", now),
		}
	}
	return model.TrafficTotals{
		TodayRxBytes: model.Missing[uint64]("bytes", "proc:/proc/net/dev", "awaiting gateway WAN counter baseline", now),
		TodayTxBytes: model.Missing[uint64]("bytes", "proc:/proc/net/dev", "awaiting gateway WAN counter baseline", now),
		WeekRxBytes:  model.Missing[uint64]("bytes", "proc:/proc/net/dev", "awaiting gateway WAN counter baseline", now),
		WeekTxBytes:  model.Missing[uint64]("bytes", "proc:/proc/net/dev", "awaiting gateway WAN counter baseline", now),
		MonthRxBytes: model.Missing[uint64]("bytes", "proc:/proc/net/dev", "awaiting gateway WAN counter baseline", now),
		MonthTxBytes: model.Missing[uint64]("bytes", "proc:/proc/net/dev", "awaiting gateway WAN counter baseline", now),
		PeakRxBps:    model.OK(peakRx, "bps", "proc:/proc/net/dev", now),
		PeakTxBps:    model.OK(peakTx, "bps", "proc:/proc/net/dev", now),
	}
}

// RecordEnforcedPause updates the scheduler's in-memory view after a manual device control change.
func (s *Service) RecordEnforcedPause(mac string, paused bool) {
	mac = strings.ToLower(strings.TrimSpace(mac))
	if mac == "" {
		return
	}
	s.mu.Lock()
	s.enforcedPause[mac] = paused
	s.mu.Unlock()
}

// ReconcileDeviceControls enforces quiet-hours schedules and daily traffic quotas via nftables
// strictly when CanManageNet is true, only applying on effective state transitions.
func (s *Service) ReconcileDeviceControls(ctx context.Context, now time.Time) {
	caps := s.Capabilities()
	if !caps.CanManageNet {
		return
	}
	ctrls, err := s.st.ListDeviceControls()
	if err != nil || len(ctrls) == 0 {
		return
	}
	summaries, _ := s.st.GetDeviceTrafficSummary(now)
	var protectMACs []string
	protectSet := map[string]bool{}
	for _, ifc := range caps.DetectedInterfaces {
		if ifc.MAC != "" {
			m := strings.ToLower(ifc.MAC)
			protectMACs = append(protectMACs, m)
			protectSet[m] = true
		}
	}

	localNow := now.Local()
	for _, c := range ctrls {
		mac := strings.ToLower(strings.TrimSpace(c.MAC))
		if mac == "" || protectSet[mac] {
			continue
		}
		var todayBytes uint64
		if sm, ok := summaries[mac]; ok {
			todayBytes = sm.TodayRx + sm.TodayTx
		}
		shouldPause, reason := EffectiveDevicePaused(c, todayBytes, localNow)

		s.mu.RLock()
		prev, known := s.enforcedPause[mac]
		s.mu.RUnlock()
		if known && prev == shouldPause {
			continue
		}
		// Skip needless nftables calls when no pause or rate limit is configured and nothing changed.
		if !known && !shouldPause && c.DownLimitMbps <= 0 && c.UpLimitMbps <= 0 {
			s.mu.Lock()
			s.enforcedPause[mac] = false
			s.mu.Unlock()
			continue
		}

		applyCtrl := c
		applyCtrl.Paused = shouldPause
		enforced, enfReason, appErr := s.gw.ApplyDeviceControl(ctx, applyCtrl, nil, protectMACs)
		if appErr == nil {
			s.mu.Lock()
			s.enforcedPause[mac] = shouldPause
			s.mu.Unlock()
		}
		// Preserve user's saved manual c.Paused flag while updating enforcement status/reason.
		c.EnforcedState = enforced
		if reason != "" && appErr == nil {
			c.EnforcedReason = fmt.Sprintf("%s (%s)", reason, enfReason)
		} else {
			c.EnforcedReason = enfReason
		}
		_ = s.st.UpsertDeviceControl(c)

		if (known && prev != shouldPause) || (!known && shouldPause && !c.Paused) {
			title := "Device auto-resumed by schedule"
			if shouldPause {
				title = "Device auto-paused by policy"
			}
			sev := "info"
			if appErr != nil {
				sev = "error"
				title = "Scheduled device control failed"
			}
			_, _ = s.st.AppendEvent(model.TimelineEvent{
				Timestamp: now.UTC(), Category: "policy", Severity: sev, Actor: "scheduler",
				DeviceMAC: mac, Title: title, Summary: c.EnforcedReason, Source: "telemetry:scheduler",
			})
		}
	}
}

// EvaluateAndApplyFailover evaluates candidate nodes and executes a verified exit switch ONLY
// when failover_config.mode == "auto" and the configured protocol adapter is reachable/bound.
func (s *Service) EvaluateAndApplyFailover(ctx context.Context, now time.Time) (model.FailoverEvaluation, *model.FailoverDecision) {
	cfg := failover.DefaultConfig()
	_, _ = s.st.GetSetting("failover_config", &cfg)

	views, err := s.BuildNodeViews()
	if err != nil {
		return model.FailoverEvaluation{EvaluatedAt: now.UTC(), Reason: "Failed to load nodes: " + err.Error()}, nil
	}
	ev := failover.Evaluate(cfg, views, s.LastSwitchAt(), now.UTC())
	if cfg.Mode != "auto" || !ev.ShouldSwitch || ev.RecommendedNodeID == "" {
		return ev, nil
	}
	proto := s.Protocol()
	if proto == nil {
		return ev, nil
	}
	if y, ok := proto.(*protocol.YamabikoAdapter); ok && !y.Configured() {
		return ev, nil
	}

	var target *model.NodeRecord
	for i := range views {
		if views[i].Node.ID == ev.RecommendedNodeID {
			cp := views[i].Node
			target = &cp
			break
		}
	}
	if target == nil {
		return ev, nil
	}

	verifiedActive, oldNote, swErr := proto.SwitchExit(ctx, target.Name)
	dec := model.FailoverDecision{
		ID:              failover.NewDecisionID(),
		CreatedAt:       now.UTC(),
		TriggerType:     "auto",
		FromNodeID:      ev.ActiveNodeID,
		FromNodeName:    ev.ActiveNodeName,
		ToNodeID:        target.ID,
		ToNodeName:      target.Name,
		Reason:          ev.Reason,
		Scores:          ev.Candidates,
		NewConnVerified: swErr == nil && verifiedActive == target.Name,
		OldConnNote:     oldNote,
		Outcome:         "switched",
	}
	if swErr != nil || !dec.NewConnVerified {
		dec.Outcome = "failed"
		if swErr != nil {
			dec.RecommendedAction = "Inspect protocol control plane and target reachability: " + config.RedactError(swErr)
		} else {
			dec.RecommendedAction = fmt.Sprintf("Read-back verification mismatch: active=%q expected=%q", verifiedActive, target.Name)
		}
		_ = s.st.InsertFailoverDecision(dec)
		_, _ = s.st.AppendEvent(model.TimelineEvent{
			Timestamp: now.UTC(), Category: "failover", Severity: "error", Actor: "auto-failover",
			NodeID: target.ID, Title: "Auto-failover switch failed for " + target.Name,
			Summary: dec.RecommendedAction, Source: proto.Name() + "-control",
		})
		return ev, &dec
	}

	_ = s.st.SetActiveNode(target.ID)
	s.SetLastSwitchAt(now.UTC())
	_ = s.st.InsertFailoverDecision(dec)
	_, _ = s.st.AppendEvent(model.TimelineEvent{
		Timestamp: now.UTC(), Category: "failover", Severity: "info", Actor: "auto-failover",
		NodeID: target.ID, Title: "Auto-failover switched exit to " + target.Name,
		Summary: fmt.Sprintf("%s; %s", ev.Reason, oldNote), Source: proto.Name() + "-control",
	})
	return ev, &dec
}

func round1(v float64) float64 {
	return math.Round(v*10) / 10
}

func mapBandToConn(band string) string {
	switch strings.ToUpper(band) {
	case "5G":
		return "wifi_5g"
	case "2.4G":
		return "wifi_24g"
	case "6G":
		return "wifi_6g"
	default:
		return "unknown"
	}
}

func firstVal(p *string) string {
	if p == nil {
		return ""
	}
	ip, _, err := net.ParseCIDR(*p)
	if err == nil {
		return ip.String()
	}
	return *p
}
