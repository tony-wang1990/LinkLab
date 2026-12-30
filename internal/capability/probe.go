package capability

import (
	"bufio"
	"encoding/json"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/tony-wang1990/LinkLab/internal/model"
)

// ProbeOptions lets callers pass optional adapter availability hints.
type ProbeOptions struct {
	YamabikoSocketConfigured bool
	YamabikoReachable        bool
	APConfiguredCount        int
	VPSAgentBoundCount       int
}

// Probe inspects the live host OS, hardware, interfaces, routing, tools, and privileges
// without modifying any system configuration.
func Probe(opts ProbeOptions) model.CapabilityMatrix {
	now := time.Now().UTC()
	m := model.CapabilityMatrix{
		OS:              runtime.GOOS,
		Arch:            runtime.GOARCH,
		CPUCores:        runtime.NumCPU(),
		InitSystem:      detectInitSystem(),
		NetworkRole:     "host",
		FirewallBackend: "none",
		QoSBackend:      "none",
		DNSBackend:      "unknown",
		DHCPBackend:     "unknown",
		Capabilities:    map[string]model.CapabilityItem{},
		DetectedAt:      now,
	}

	m.Hostname, _ = os.Hostname()
	m.Distro = readOSRelease()
	m.Kernel = readTrim("/proc/sys/kernel/osrelease")
	m.BoardModel = readBoardModel()
	m.CPUModel = readCPUModel()
	m.MemoryTotalMB = readMemTotalMB()
	m.CanManageNet = hasCapNetAdmin()

	if _, err := exec.LookPath("nft"); err == nil {
		m.FirewallBackend = "nftables"
	} else if _, err := exec.LookPath("iptables"); err == nil {
		m.FirewallBackend = "iptables"
	}

	if tcPath, err := exec.LookPath("tc"); err == nil && tcPath != "" {
		m.QoSBackend = detectQoSBackend()
	}

	m.DNSBackend = detectDNSBackend()
	m.DHCPBackend = detectDHCPBackend()

	defaultWAN := detectDefaultRouteInterface()
	m.DefaultWANIf = defaultWAN

	ifaces := discoverInterfaces(defaultWAN)
	m.DetectedInterfaces = ifaces
	nonLoCount := 0
	for _, iface := range ifaces {
		if iface.Role == "loopback" || iface.Role == "virtual" {
			continue
		}
		if len(iface.IPv4) > 0 {
			m.HasIPv4 = true
		}
		if len(iface.IPv6) > 0 {
			m.HasIPv6 = true
		}
		if iface.Role != "tunnel" {
			nonLoCount++
		}
		if m.DefaultLANIf == "" && (iface.Role == "lan" || iface.Role == "bridge") {
			m.DefaultLANIf = iface.Name
		}
	}

	ipForward := readTrim("/proc/sys/net/ipv4/ip_forward")
	if ipForward == "1" && nonLoCount >= 2 {
		m.NetworkRole = "gateway"
	} else if nonLoCount >= 1 {
		m.NetworkRole = "host"
	}

	buildCapabilities(&m, opts)
	return m
}

func buildCapabilities(m *model.CapabilityMatrix, opts ProbeOptions) {
	caps := m.Capabilities

	fwAvail := m.FirewallBackend == "nftables"
	canEnforce := fwAvail && m.CanManageNet
	if canEnforce {
		caps[model.CapDevicePause] = model.CapabilityItem{
			Key: model.CapDevicePause, Supported: true, Mode: "read_write", Backend: "nftables (inet linklab_guard)",
		}
		caps[model.CapDeviceSchedule] = model.CapabilityItem{
			Key: model.CapDeviceSchedule, Supported: true, Mode: "read_write", Backend: "nftables + scheduler",
		}
		caps[model.CapDeviceQuota] = model.CapabilityItem{
			Key: model.CapDeviceQuota, Supported: true, Mode: "read_write", Backend: "nftables counters",
		}
	} else {
		reason := "Requires CAP_NET_ADMIN / root privileges"
		if !fwAvail {
			reason = "nftables (nft) not found on host"
		}
		for _, k := range []string{model.CapDevicePause, model.CapDeviceSchedule, model.CapDeviceQuota} {
			caps[k] = model.CapabilityItem{Key: k, Supported: false, Mode: "none", Backend: m.FirewallBackend, Reason: reason}
		}
	}

	if m.QoSBackend != "none" && m.CanManageNet {
		caps[model.CapDeviceRateLimit] = model.CapabilityItem{
			Key: model.CapDeviceRateLimit, Supported: true, Mode: "read_write", Backend: m.QoSBackend,
		}
		caps[model.CapQoSSQM] = model.CapabilityItem{
			Key: model.CapQoSSQM, Supported: true, Mode: "read_write", Backend: m.QoSBackend,
		}
	} else {
		reason := "Requires CAP_NET_ADMIN / root privileges"
		if m.QoSBackend == "none" {
			reason = "iproute2 tc utility not available"
		}
		caps[model.CapDeviceRateLimit] = model.CapabilityItem{Key: model.CapDeviceRateLimit, Supported: false, Mode: "none", Backend: m.QoSBackend, Reason: reason}
		caps[model.CapQoSSQM] = model.CapabilityItem{Key: model.CapQoSSQM, Supported: false, Mode: "none", Backend: m.QoSBackend, Reason: reason}
	}

	if opts.APConfiguredCount > 0 {
		caps[model.CapWirelessTelemetry] = model.CapabilityItem{
			Key: model.CapWirelessTelemetry, Supported: true, Mode: "read_only", Backend: "ap-adapter",
		}
	} else {
		caps[model.CapWirelessTelemetry] = model.CapabilityItem{
			Key: model.CapWirelessTelemetry, Supported: false, Mode: "none",
			Reason: "No managed AP adapter (ImmortalWrt/OpenWrt SSH or Xiaomi SSH) configured",
		}
	}

	if opts.YamabikoReachable {
		caps[model.CapProtocolSwitch] = model.CapabilityItem{
			Key: model.CapProtocolSwitch, Supported: true, Mode: "read_write", Backend: "yamabiko-control",
		}
		caps[model.CapPolicyRouting] = model.CapabilityItem{
			Key: model.CapPolicyRouting, Supported: true, Mode: "read_only", Backend: "yamabiko-toml",
			Reason: "Rule editing requires gateway config reload; preview/draft supported",
		}
	} else if opts.YamabikoSocketConfigured {
		caps[model.CapProtocolSwitch] = model.CapabilityItem{
			Key: model.CapProtocolSwitch, Supported: false, Mode: "none", Backend: "yamabiko-control",
			Reason: "Yamabiko control socket is configured but unreachable",
		}
		caps[model.CapPolicyRouting] = model.CapabilityItem{
			Key: model.CapPolicyRouting, Supported: false, Mode: "none", Backend: "yamabiko-control",
			Reason: "Protocol control socket unreachable",
		}
	} else {
		caps[model.CapProtocolSwitch] = model.CapabilityItem{
			Key: model.CapProtocolSwitch, Supported: false, Mode: "none",
			Reason: "No protocol adapter (Yamabiko/Mihomo/sing-box/WireGuard) bound",
		}
		caps[model.CapPolicyRouting] = model.CapabilityItem{
			Key: model.CapPolicyRouting, Supported: false, Mode: "none",
			Reason: "No routing policy backend bound",
		}
	}

	if m.DHCPBackend != "unknown" {
		caps[model.CapDHCPLeases] = model.CapabilityItem{
			Key: model.CapDHCPLeases, Supported: true, Mode: "read_only", Backend: m.DHCPBackend,
		}
	} else {
		caps[model.CapDHCPLeases] = model.CapabilityItem{
			Key: model.CapDHCPLeases, Supported: false, Mode: "none",
			Reason: "No DHCP lease file (dnsmasq / odhcpd) detected on this host",
		}
	}

	if m.DNSBackend == "dnsmasq" && m.CanManageNet {
		caps[model.CapDNSRewrite] = model.CapabilityItem{
			Key: model.CapDNSRewrite, Supported: true, Mode: "read_write", Backend: "dnsmasq",
		}
	} else {
		caps[model.CapDNSRewrite] = model.CapabilityItem{
			Key: model.CapDNSRewrite, Supported: false, Mode: "none", Backend: m.DNSBackend,
			Reason: "Managed DNS rewrite requires dnsmasq + write privileges",
		}
	}

	if m.InitSystem == "procd" || (m.NetworkRole == "gateway" && m.CanManageNet) {
		caps[model.CapVLAN] = model.CapabilityItem{
			Key: model.CapVLAN, Supported: false, Mode: "read_only", Backend: "ip-link",
			Reason: "VLAN mutation disabled by default to protect active network trunking",
		}
	} else {
		caps[model.CapVLAN] = model.CapabilityItem{
			Key: model.CapVLAN, Supported: false, Mode: "none",
			Reason: "Host is not acting as a VLAN-aware gateway",
		}
	}

	if opts.VPSAgentBoundCount > 0 {
		caps[model.CapRemoteVPSOps] = model.CapabilityItem{
			Key: model.CapRemoteVPSOps, Supported: true, Mode: "read_write", Backend: "linklab-agent",
		}
	} else {
		caps[model.CapRemoteVPSOps] = model.CapabilityItem{
			Key: model.CapRemoteVPSOps, Supported: false, Mode: "none",
			Reason: "No remote VPS paired with linklab-agent yet",
		}
	}

	caps[model.CapVerifiedUpdates] = model.CapabilityItem{
		Key: model.CapVerifiedUpdates, Supported: true, Mode: "read_write", Backend: "ed25519+sha256",
	}
}

func detectInitSystem() string {
	if _, err := os.Stat("/etc/openwrt_release"); err == nil {
		return "procd"
	}
	if _, err := os.Stat("/run/systemd/system"); err == nil {
		return "systemd"
	}
	return "unknown"
}

func detectQoSBackend() string {
	out, err := exec.Command("tc", "qdisc", "show").CombinedOutput()
	if err == nil {
		s := string(out)
		if strings.Contains(s, "cake") {
			return "tc-cake"
		}
		if strings.Contains(s, "fq_codel") {
			return "tc-fq_codel"
		}
	}
	return "tc"
}

func detectDNSBackend() string {
	if _, err := os.Stat("/etc/dnsmasq.conf"); err == nil {
		return "dnsmasq"
	}
	if _, err := os.Stat("/run/systemd/resolve/stub-resolv.conf"); err == nil {
		return "systemd-resolved"
	}
	if _, err := exec.LookPath("unbound"); err == nil {
		return "unbound"
	}
	return "unknown"
}

func detectDHCPBackend() string {
	for _, p := range []string{"/tmp/dhcp.leases", "/var/lib/misc/dnsmasq.leases"} {
		if _, err := os.Stat(p); err == nil {
			return "dnsmasq"
		}
	}
	if _, err := os.Stat("/tmp/hosts/odhcpd"); err == nil {
		return "odhcpd"
	}
	return "unknown"
}

func readOSRelease() string {
	for _, path := range []string{"/etc/os-release", "/etc/openwrt_release"} {
		f, err := os.Open(path)
		if err != nil {
			continue
		}
		defer f.Close()
		sc := bufio.NewScanner(f)
		for sc.Scan() {
			line := sc.Text()
			if k, v, ok := strings.Cut(line, "="); ok {
				if k == "PRETTY_NAME" || k == "DISTRIB_DESCRIPTION" {
					return strings.Trim(v, `"'`)
				}
			}
		}
	}
	return runtime.GOOS + "/" + runtime.GOARCH
}

func readBoardModel() string {
	for _, p := range []string{"/proc/device-tree/model", "/sys/class/dmi/id/product_name", "/tmp/sysinfo/model"} {
		if s := readTrim(p); s != "" {
			return strings.TrimRight(s, "\x00")
		}
	}
	return "Generic Linux (" + runtime.GOARCH + ")"
}

func readCPUModel() string {
	f, err := os.Open("/proc/cpuinfo")
	if err != nil {
		return runtime.GOARCH
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := sc.Text()
		if k, v, ok := strings.Cut(line, ":"); ok {
			lk := strings.TrimSpace(strings.ToLower(k))
			if lk == "model name" || lk == "hardware" || lk == "processor" {
				val := strings.TrimSpace(v)
				if val != "" && val != "0" {
					return val
				}
			}
		}
	}
	return runtime.GOARCH
}

func readMemTotalMB() int64 {
	f, err := os.Open("/proc/meminfo")
	if err != nil {
		return 0
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		if strings.HasPrefix(sc.Text(), "MemTotal:") {
			fields := strings.Fields(sc.Text())
			if len(fields) >= 2 {
				kb, err := strconv.ParseInt(fields[1], 10, 64)
				if err == nil {
					return kb / 1024
				}
			}
		}
	}
	return 0
}

func hasCapNetAdmin() bool {
	if os.Geteuid() == 0 {
		return true
	}
	f, err := os.Open("/proc/self/status")
	if err != nil {
		return false
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		if strings.HasPrefix(sc.Text(), "CapEff:") {
			fields := strings.Fields(sc.Text())
			if len(fields) >= 2 {
				val, err := strconv.ParseUint(fields[1], 16, 64)
				if err == nil {
					return (val & (1 << 12)) != 0 // CAP_NET_ADMIN = bit 12
				}
			}
		}
	}
	return false
}

func detectDefaultRouteInterface() string {
	out, err := exec.Command("ip", "-j", "route", "show", "default").Output()
	if err == nil {
		var routes []struct {
			Dev string `json:"dev"`
		}
		if json.Unmarshal(out, &routes) == nil && len(routes) > 0 {
			return routes[0].Dev
		}
	}
	// Fallback: parse /proc/net/route
	f, err := os.Open("/proc/net/route")
	if err != nil {
		return ""
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Scan() // header
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) >= 2 && fields[1] == "00000000" {
			return fields[0]
		}
	}
	return ""
}

func discoverInterfaces(defaultWAN string) []model.NetInterfaceInfo {
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil
	}
	out := make([]model.NetInterfaceInfo, 0, len(ifaces))
	for _, ifc := range ifaces {
		sysDir := filepath.Join("/sys/class/net", ifc.Name)
		info := model.NetInterfaceInfo{
			Name:      ifc.Name,
			MAC:       ifc.HardwareAddr.String(),
			MTU:       ifc.MTU,
			OperState: readTrim(filepath.Join(sysDir, "operstate")),
			Carrier:   readTrim(filepath.Join(sysDir, "carrier")) == "1",
			Duplex:    readTrim(filepath.Join(sysDir, "duplex")),
			Source:    "sysfs:/sys/class/net/" + ifc.Name,
		}
		if info.OperState == "" {
			if ifc.Flags&net.FlagUp != 0 {
				info.OperState = "up"
			} else {
				info.OperState = "down"
			}
		}
		if sp := readTrim(filepath.Join(sysDir, "speed")); sp != "" {
			if v, err := strconv.Atoi(sp); err == nil && v > 0 {
				info.SpeedMbps = &v
			}
		}
		if drv, err := os.Readlink(filepath.Join(sysDir, "device/driver")); err == nil {
			info.Driver = filepath.Base(drv)
		}
		if _, err := os.Stat(filepath.Join(sysDir, "wireless")); err == nil {
			info.IsWireless = true
		}
		addrs, _ := ifc.Addrs()
		for _, a := range addrs {
			ipNet, ok := a.(*net.IPNet)
			if !ok {
				continue
			}
			if v4 := ipNet.IP.To4(); v4 != nil {
				info.IPv4 = append(info.IPv4, a.String())
			} else if !ipNet.IP.IsLinkLocalUnicast() {
				info.IPv6 = append(info.IPv6, a.String())
			}
		}
		info.Role = classifyInterface(ifc.Name, ifc.Flags, sysDir, defaultWAN)
		out = append(out, info)
	}
	return out
}

func classifyInterface(name string, flags net.Flags, sysDir, defaultWAN string) string {
	switch {
	case flags&net.FlagLoopback != 0 || name == "lo":
		return "loopback"
	case name == defaultWAN:
		return "wan"
	case strings.HasPrefix(name, "tun") || strings.HasPrefix(name, "wg") || strings.HasPrefix(name, "yamabiko") || strings.HasPrefix(name, "tsubasa") || strings.HasPrefix(name, "tailscale") || strings.HasPrefix(name, "ppp"):
		return "tunnel"
	case strings.HasPrefix(name, "docker") || strings.HasPrefix(name, "veth") || strings.HasPrefix(name, "sit") || strings.HasPrefix(name, "ip6tnl"):
		return "virtual"
	}
	if _, err := os.Stat(filepath.Join(sysDir, "bridge")); err == nil {
		return "bridge"
	}
	if strings.HasPrefix(name, "br-") || strings.HasPrefix(name, "lan") {
		return "lan"
	}
	if strings.HasPrefix(name, "eth") || strings.HasPrefix(name, "en") || strings.HasPrefix(name, "wl") {
		if defaultWAN == "" {
			return "wan"
		}
		return "lan"
	}
	return "unknown"
}

func readTrim(path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}
