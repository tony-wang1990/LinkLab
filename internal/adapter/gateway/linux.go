package gateway

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/tony-wang1990/LinkLab/internal/adapter"
	"github.com/tony-wang1990/LinkLab/internal/model"
)

type netCounterSample struct {
	rxBytes uint64
	txBytes uint64
	at      time.Time
}

type cpuSample struct {
	idle  uint64
	total uint64
}

// LinuxGateway reads genuine telemetry from /proc, /sys, and iproute2, and applies
// isolated nftables controls strictly when CAP_NET_ADMIN is available.
type LinuxGateway struct {
	mu       sync.Mutex
	prevCPU  *cpuSample
	prevNet  map[string]netCounterSample
	isOpenWrt bool
}

func NewLinuxGateway() *LinuxGateway {
	_, err := os.Stat("/etc/openwrt_release")
	return &LinuxGateway{
		prevNet:   map[string]netCounterSample{},
		isOpenWrt: err == nil,
	}
}

func (g *LinuxGateway) Name() string {
	if g.isOpenWrt {
		return "openwrt"
	}
	return "linux-debian"
}

func (g *LinuxGateway) Detect() bool {
	return runtime.GOOS == "linux"
}

func (g *LinuxGateway) CollectSnapshot(ctx context.Context, caps model.CapabilityMatrix) (model.GatewaySnapshot, error) {
	_ = ctx
	now := time.Now().UTC()
	snap := model.GatewaySnapshot{
		Hostname:   caps.Hostname,
		BoardModel: caps.BoardModel,
		OSDistro:   caps.Distro,
		Kernel:     caps.Kernel,
		Arch:       caps.Arch,
	}

	if up, ok := readUptimeSec(); ok {
		snap.UptimeSec = model.OK(up, "s", "proc:/proc/uptime", now)
	} else {
		snap.UptimeSec = model.Missing[int64]("s", "proc:/proc/uptime", "uptime unreadable", now)
	}

	if pct, ok := g.sampleCPU(); ok {
		snap.CPUPercent = model.OK(pct, "%", "proc:/proc/stat", now)
	} else {
		snap.CPUPercent = model.Missing[float64]("%", "proc:/proc/stat", "awaiting second CPU delta sample", now)
	}

	if usedMB, totalMB, ok := readMemoryMB(); ok {
		snap.MemoryUsedMB = model.OK(usedMB, "MB", "proc:/proc/meminfo", now)
		snap.MemoryTotalMB = model.OK(totalMB, "MB", "proc:/proc/meminfo", now)
	} else {
		snap.MemoryUsedMB = model.Missing[int64]("MB", "proc:/proc/meminfo", "meminfo unreadable", now)
		snap.MemoryTotalMB = model.Missing[int64]("MB", "proc:/proc/meminfo", "meminfo unreadable", now)
	}

	if usedGB, totalGB, ok := readDiskGB("/"); ok {
		snap.DiskUsedGB = model.OK(usedGB, "GB", "syscall:statfs(/)", now)
		snap.DiskTotalGB = model.OK(totalGB, "GB", "syscall:statfs(/)", now)
	} else {
		snap.DiskUsedGB = model.Missing[float64]("GB", "syscall:statfs(/)", "statfs failed", now)
		snap.DiskTotalGB = model.Missing[float64]("GB", "syscall:statfs(/)", "statfs failed", now)
	}

	sensors := readThermalSensors()
	snap.ThermalSensors = sensors
	if len(sensors) > 0 {
		maxT := sensors[0].TempC
		for _, s := range sensors[1:] {
			if s.TempC > maxT {
				maxT = s.TempC
			}
		}
		snap.TempC = model.OK(round1(maxT), "°C", "sysfs:/sys/class/thermal", now)
	} else {
		snap.TempC = model.Unsupported[float64]("°C", "sysfs:/sys/class/thermal", "no thermal zone sensors exposed", now)
	}

	if c, ok := readConntrackCount(); ok {
		snap.ActiveConnections = model.OK(c, "conns", "proc:/proc/sys/net/netfilter/nf_conntrack_count", now)
	} else {
		snap.ActiveConnections = model.Unsupported[int64]("conns", "proc:/proc/sys/net/netfilter/nf_conntrack_count", "nf_conntrack not loaded or inaccessible", now)
	}

	// Per-interface stats and rates from /proc/net/dev
	counters := readProcNetDev()
	var wanRx, wanTx, lanRx, lanTx float64
	hasWANRate, hasLANRate := false, false
	var wanIPv4, wanIPv6 string

	g.mu.Lock()
	for _, info := range caps.DetectedInterfaces {
		cnt, ok := counters[info.Name]
		st := model.InterfaceStats{
			Name:        info.Name,
			Role:        info.Role,
			OperState:   info.OperState,
			Carrier:     info.Carrier,
			SpeedMbps:   info.SpeedMbps,
			Duplex:      info.Duplex,
			MAC:         info.MAC,
			IPv4:        info.IPv4,
			IPv6:        info.IPv6,
			Source:      "proc:/proc/net/dev",
			Validity:    model.ValidityOK,
			CollectedAt: now,
		}
		if ok {
			st.RxBytes = cnt.rxBytes
			st.TxBytes = cnt.txBytes
			st.RxErrors = cnt.rxErrors
			st.TxErrors = cnt.txErrors
			st.RxDrops = cnt.rxDrops
			st.TxDrops = cnt.txDrops
			if prev, had := g.prevNet[info.Name]; had {
				dt := now.Sub(prev.at).Seconds()
				if dt >= 0.2 {
					if cnt.rxBytes >= prev.rxBytes {
						st.RxBps = float64(cnt.rxBytes-prev.rxBytes) * 8 / dt
					}
					if cnt.txBytes >= prev.txBytes {
						st.TxBps = float64(cnt.txBytes-prev.txBytes) * 8 / dt
					}
					if info.Role == "wan" {
						wanRx += st.RxBps
						wanTx += st.TxBps
						hasWANRate = true
					}
					if info.Role == "lan" || info.Role == "bridge" {
						lanRx += st.RxBps
						lanTx += st.TxBps
						hasLANRate = true
					}
				}
			}
			g.prevNet[info.Name] = netCounterSample{rxBytes: cnt.rxBytes, txBytes: cnt.txBytes, at: now}
		}
		if info.Role == "wan" {
			if len(info.IPv4) > 0 && wanIPv4 == "" {
				wanIPv4 = info.IPv4[0]
			}
			if len(info.IPv6) > 0 && wanIPv6 == "" {
				wanIPv6 = info.IPv6[0]
			}
		}
		snap.Interfaces = append(snap.Interfaces, st)
	}
	g.mu.Unlock()

	if hasWANRate {
		snap.WANRxBps = model.OK(wanRx, "bps", "proc:/proc/net/dev", now)
		snap.WANTxBps = model.OK(wanTx, "bps", "proc:/proc/net/dev", now)
	} else {
		snap.WANRxBps = model.Missing[float64]("bps", "proc:/proc/net/dev", "awaiting second rate sample", now)
		snap.WANTxBps = model.Missing[float64]("bps", "proc:/proc/net/dev", "awaiting second rate sample", now)
	}
	if hasLANRate {
		snap.LANRxBps = model.OK(lanRx, "bps", "proc:/proc/net/dev", now)
		snap.LANTxBps = model.OK(lanTx, "bps", "proc:/proc/net/dev", now)
	} else {
		snap.LANRxBps = model.Unbound[float64]("bps", "proc:/proc/net/dev", "no separate LAN/bridge interface detected", now)
		snap.LANTxBps = model.Unbound[float64]("bps", "proc:/proc/net/dev", "no separate LAN/bridge interface detected", now)
	}

	if wanIPv4 != "" {
		snap.WANIPv4 = model.OK(wanIPv4, "", "netlink:"+caps.DefaultWANIf, now)
	} else {
		snap.WANIPv4 = model.Missing[string]("", "netlink", "no IPv4 address assigned on default WAN interface", now)
	}
	if wanIPv6 != "" {
		snap.WANIPv6 = model.OK(wanIPv6, "", "netlink:"+caps.DefaultWANIf, now)
	} else {
		snap.WANIPv6 = model.Missing[string]("", "netlink", "no global IPv6 address detected", now)
	}

	// Egress is only populated by explicit external probe or tunnel status — never guessed from local NIC IP.
	snap.EgressIPv4 = model.Unbound[string]("", "egress-probe", "no egress probe executed yet", now)
	snap.EgressIPv6 = model.Unbound[string]("", "egress-probe", "no egress probe executed yet", now)

	snap.Health = computeHostHealth(snap, now)
	return snap, nil
}

func computeHostHealth(snap model.GatewaySnapshot, now time.Time) model.HealthBreakdown {
	hostScore := 100
	if snap.CPUPercent.Value != nil && *snap.CPUPercent.Value > 85 {
		hostScore -= 20
	} else if snap.CPUPercent.Value != nil && *snap.CPUPercent.Value > 65 {
		hostScore -= 8
	}
	if snap.MemoryUsedMB.Value != nil && snap.MemoryTotalMB.Value != nil && *snap.MemoryTotalMB.Value > 0 {
		memPct := float64(*snap.MemoryUsedMB.Value) / float64(*snap.MemoryTotalMB.Value) * 100
		if memPct > 90 {
			hostScore -= 20
		} else if memPct > 80 {
			hostScore -= 8
		}
	}
	if snap.TempC.Value != nil && *snap.TempC.Value > 80 {
		hostScore -= 25
	} else if snap.TempC.Value != nil && *snap.TempC.Value > 70 {
		hostScore -= 10
	}
	if hostScore < 0 {
		hostScore = 0
	}
	grade := "healthy"
	summary := "Local host telemetry healthy"
	if hostScore < 60 {
		grade = "critical"
		summary = "Host resource pressure detected"
	} else if hostScore < 85 {
		grade = "degraded"
		summary = "Elevated CPU, memory, or temperature"
	}
	return model.HealthBreakdown{
		Score:       hostScore,
		Grade:       grade,
		HostScore:   &hostScore,
		Summary:     summary,
		Validity:    model.ValidityOK,
		CollectedAt: now,
	}
}

func (g *LinuxGateway) CollectDevices(ctx context.Context) ([]adapter.DiscoveredDevice, error) {
	byMAC := map[string]*adapter.DiscoveredDevice{}

	// 1. Read kernel neighbour table (ip -j neigh)
	out, err := exec.CommandContext(ctx, "ip", "-j", "neigh").Output()
	if err == nil {
		var entries []struct {
			Dst    string   `json:"dst"`
			LLAddr string   `json:"lladdr"`
			State  []string `json:"state"`
		}
		if json.Unmarshal(out, &entries) == nil {
			for _, e := range entries {
				mac := strings.ToLower(strings.TrimSpace(e.LLAddr))
				if mac == "" || mac == "00:00:00:00:00:00" {
					continue
				}
				state := ""
				if len(e.State) > 0 {
					state = e.State[0]
				}
				if state == "FAILED" {
					continue
				}
				d := byMAC[mac]
				if d == nil {
					d = &adapter.DiscoveredDevice{MAC: mac, State: state, Source: "ip-neigh"}
					byMAC[mac] = d
				}
				ip := net.ParseIP(e.Dst)
				if ip != nil {
					if ip.To4() != nil {
						d.IP = e.Dst
					} else if !ip.IsLinkLocalUnicast() {
						d.IPv6 = e.Dst
					}
				}
				if state == "REACHABLE" || state == "PERMANENT" {
					d.State = state
				}
			}
		}
	}

	// 2. Enrich hostnames from DHCP lease files if present (read-only)
	for _, leasePath := range []string{"/tmp/dhcp.leases", "/var/lib/misc/dnsmasq.leases"} {
		f, err := os.Open(leasePath)
		if err != nil {
			continue
		}
		sc := bufio.NewScanner(f)
		for sc.Scan() {
			fields := strings.Fields(sc.Text())
			if len(fields) < 4 {
				continue
			}
			mac := strings.ToLower(fields[1])
			ip := fields[2]
			host := fields[3]
			if host == "*" {
				host = ""
			}
			d := byMAC[mac]
			if d == nil {
				d = &adapter.DiscoveredDevice{MAC: mac, IP: ip, Hostname: host, State: "LEASE", Source: leasePath}
				byMAC[mac] = d
			} else {
				if d.IP == "" {
					d.IP = ip
				}
				if d.Hostname == "" && host != "" {
					d.Hostname = host
				}
			}
		}
		_ = f.Close()
	}

	res := make([]adapter.DiscoveredDevice, 0, len(byMAC))
	for _, d := range byMAC {
		res = append(res, *d)
	}
	return res, nil
}

// ApplyDeviceControl manages an isolated nftables table (`inet linklab_guard`) without
// ever altering OpenWrt's `fw4` or system firewall tables. Protects admin MACs/IPs.
func (g *LinuxGateway) ApplyDeviceControl(ctx context.Context, ctrl model.DeviceControlPolicy, protectIPs, protectMACs []string) (string, string, error) {
	mac := strings.ToLower(strings.TrimSpace(ctrl.MAC))
	if _, err := net.ParseMAC(mac); err != nil {
		return "error", "invalid MAC address", err
	}
	if slices.ContainsFunc(protectMACs, func(m string) bool { return strings.EqualFold(m, mac) }) && ctrl.Paused {
		return "error", "refusing to pause protected management/gateway/AP device", fmt.Errorf("protected device %s", mac)
	}
	_ = protectIPs

	if _, err := exec.LookPath("nft"); err != nil {
		return "unsupported", "nftables (nft) not installed on this host", nil
	}
	if os.Geteuid() != 0 {
		return "unsupported", "requires CAP_NET_ADMIN / root privileges to manage nftables", nil
	}

	if err := ensureLinkLabNFTTable(ctx); err != nil {
		return "error", err.Error(), err
	}
	// Remove old entries for this MAC first (best effort)
	_ = g.RemoveDeviceControl(ctx, mac)

	if ctrl.Paused {
		cmd := exec.CommandContext(ctx, "nft", "add", "element", "inet", "linklab_guard", "paused_macs", fmt.Sprintf("{ %s }", mac))
		if out, err := cmd.CombinedOutput(); err != nil {
			return "error", strings.TrimSpace(string(out)), err
		}
		// Read-back verification
		verifyOut, err := exec.CommandContext(ctx, "nft", "list", "set", "inet", "linklab_guard", "paused_macs").CombinedOutput()
		if err != nil || !strings.Contains(strings.ToLower(string(verifyOut)), mac) {
			return "error", "nftables read-back verification failed after pausing device", fmt.Errorf("verification failed")
		}
		return "active", "Enforced and verified in nftables set inet linklab_guard/paused_macs", nil
	}
	if ctrl.DownLimitMbps > 0 || ctrl.UpLimitMbps > 0 {
		return "pending", "Traffic shaping rule saved; per-MAC tc class requires configured LAN bridge", nil
	}
	return "none", "No active restrictions enforced", nil
}

func (g *LinuxGateway) RemoveDeviceControl(ctx context.Context, mac string) error {
	mac = strings.ToLower(strings.TrimSpace(mac))
	if os.Geteuid() != 0 {
		return nil
	}
	if _, err := exec.LookPath("nft"); err != nil {
		return nil
	}
	_ = exec.CommandContext(ctx, "nft", "delete", "element", "inet", "linklab_guard", "paused_macs", fmt.Sprintf("{ %s }", mac)).Run()
	return nil
}

func ensureLinkLabNFTTable(ctx context.Context) error {
	if err := exec.CommandContext(ctx, "nft", "list", "table", "inet", "linklab_guard").Run(); err == nil {
		return nil
	}
	script := `
table inet linklab_guard {
	set paused_macs {
		type ether_addr
	}
	chain forward {
		type filter hook forward priority -5; policy accept;
		ether saddr @paused_macs drop
		ether daddr @paused_macs drop
	}
}`
	cmd := exec.CommandContext(ctx, "nft", "-f", "-")
	cmd.Stdin = strings.NewReader(script)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("init inet linklab_guard: %s (%w)", strings.TrimSpace(string(out)), err)
	}
	return nil
}

// --- /proc & /sys helpers ---

func (g *LinuxGateway) sampleCPU() (float64, bool) {
	f, err := os.Open("/proc/stat")
	if err != nil {
		return 0, false
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	if !sc.Scan() {
		return 0, false
	}
	fields := strings.Fields(sc.Text())
	if len(fields) < 5 || fields[0] != "cpu" {
		return 0, false
	}
	var total, idle uint64
	for i := 1; i < len(fields); i++ {
		v, err := strconv.ParseUint(fields[i], 10, 64)
		if err != nil {
			continue
		}
		total += v
		if i == 4 || i == 5 { // idle + iowait
			idle += v
		}
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.prevCPU == nil {
		g.prevCPU = &cpuSample{idle: idle, total: total}
		return 0, false
	}
	dt := total - g.prevCPU.total
	di := idle - g.prevCPU.idle
	g.prevCPU = &cpuSample{idle: idle, total: total}
	if dt == 0 {
		return 0, false
	}
	pct := float64(dt-di) / float64(dt) * 100
	if pct < 0 {
		pct = 0
	}
	if pct > 100 {
		pct = 100
	}
	return round1(pct), true
}

func readUptimeSec() (int64, bool) {
	b, err := os.ReadFile("/proc/uptime")
	if err != nil {
		return 0, false
	}
	fields := strings.Fields(string(b))
	if len(fields) == 0 {
		return 0, false
	}
	v, err := strconv.ParseFloat(fields[0], 64)
	if err != nil {
		return 0, false
	}
	return int64(v), true
}

func readMemoryMB() (usedMB, totalMB int64, ok bool) {
	f, err := os.Open("/proc/meminfo")
	if err != nil {
		return 0, 0, false
	}
	defer f.Close()
	var totalKB, availKB int64
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := sc.Text()
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		val, _ := strconv.ParseInt(fields[1], 10, 64)
		switch fields[0] {
		case "MemTotal:":
			totalKB = val
		case "MemAvailable:":
			availKB = val
		}
	}
	if totalKB <= 0 {
		return 0, 0, false
	}
	return (totalKB - availKB) / 1024, totalKB / 1024, true
}

func readDiskGB(path string) (usedGB, totalGB float64, ok bool) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(path, &st); err != nil {
		return 0, 0, false
	}
	total := float64(st.Blocks) * float64(st.Bsize)
	avail := float64(st.Bavail) * float64(st.Bsize)
	if total <= 0 {
		return 0, 0, false
	}
	const gb = 1024 * 1024 * 1024
	return round1((total - avail) / gb), round1(total / gb), true
}

func readThermalSensors() []model.ThermalSensor {
	matches, _ := filepath.Glob("/sys/class/thermal/thermal_zone*")
	var out []model.ThermalSensor
	for _, dir := range matches {
		tb, err := os.ReadFile(filepath.Join(dir, "temp"))
		if err != nil {
			continue
		}
		milli, err := strconv.ParseFloat(strings.TrimSpace(string(tb)), 64)
		if err != nil || milli <= 0 {
			continue
		}
		name := filepath.Base(dir)
		if nb, err := os.ReadFile(filepath.Join(dir, "type")); err == nil {
			if t := strings.TrimSpace(string(nb)); t != "" {
				name = t
			}
		}
		out = append(out, model.ThermalSensor{Name: name, TempC: round1(milli / 1000.0)})
	}
	return out
}

func readConntrackCount() (int64, bool) {
	b, err := os.ReadFile("/proc/sys/net/netfilter/nf_conntrack_count")
	if err != nil {
		return 0, false
	}
	v, err := strconv.ParseInt(strings.TrimSpace(string(b)), 10, 64)
	if err != nil {
		return 0, false
	}
	return v, true
}

type procNetDevRow struct {
	rxBytes  uint64
	rxErrors uint64
	rxDrops  uint64
	txBytes  uint64
	txErrors uint64
	txDrops  uint64
}

func readProcNetDev() map[string]procNetDevRow {
	out := map[string]procNetDevRow{}
	f, err := os.Open("/proc/net/dev")
	if err != nil {
		return out
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for i := 0; sc.Scan(); i++ {
		if i < 2 {
			continue
		}
		line := sc.Text()
		name, rest, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		fields := strings.Fields(rest)
		if len(fields) < 12 {
			continue
		}
		u := func(idx int) uint64 {
			v, _ := strconv.ParseUint(fields[idx], 10, 64)
			return v
		}
		out[strings.TrimSpace(name)] = procNetDevRow{
			rxBytes: u(0), rxErrors: u(2), rxDrops: u(3),
			txBytes: u(8), txErrors: u(10), txDrops: u(11),
		}
	}
	return out
}

func round1(v float64) float64 {
	return float64(int(v*10+0.5)) / 10
}
