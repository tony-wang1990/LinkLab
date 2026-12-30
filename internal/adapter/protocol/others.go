package protocol

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/tony-wang1990/LinkLab/internal/adapter"
	"gopkg.in/yaml.v3"
)

// WireGuardAdapter provides read-only visibility into Linux WireGuard interfaces via `wg show all dump`
// and secret-stripping wg-quick config import.
type WireGuardAdapter struct{}

func NewWireGuardAdapter() *WireGuardAdapter { return &WireGuardAdapter{} }

func (w *WireGuardAdapter) Name() string { return "wireguard" }

// ParseWGDump parses `wg show all dump` output into protocol status, peer probes, and sanitized peer flows.
// Interface lines have 5 tab-separated fields; peer lines have 9 fields (preshared key field [2] is always dropped).
func ParseWGDump(raw string, now time.Time) (adapter.ProtocolStatus, []adapter.ProtocolNodeProbe, []map[string]any) {
	st := adapter.ProtocolStatus{Adapter: "wireguard", Source: "cmd:wg", At: now, Reachable: true}
	var probes []adapter.ProtocolNodeProbe
	var flows []map[string]any
	var totalRx, totalTx uint64
	activePeer := ""
	var latestHS int64

	for _, line := range strings.Split(strings.TrimSpace(raw), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		fields := strings.Split(line, "\t")
		if len(fields) == 5 {
			// iface\tprivate_key\tpublic_key\tlisten_port\tfwmark
			continue
		}
		if len(fields) != 9 {
			continue
		}
		iface := fields[0]
		pubKey := fields[1]
		endpoint := fields[3]
		allowedIPs := fields[4]
		hsUnix, _ := strconv.ParseInt(fields[5], 10, 64)
		rx, _ := strconv.ParseUint(fields[6], 10, 64)
		tx, _ := strconv.ParseUint(fields[7], 10, 64)
		totalRx += rx
		totalTx += tx

		shortKey := pubKey
		if len(shortKey) > 8 {
			shortKey = shortKey[:8]
		}
		peerName := iface + ":" + shortKey
		st.Exits = append(st.Exits, peerName)
		st.Paths++

		ok := false
		if hsUnix > 0 {
			age := now.Unix() - hsUnix
			ok = age >= -30 && age < 180
			if ok && hsUnix >= latestHS {
				latestHS = hsUnix
				activePeer = peerName
			}
		}
		probes = append(probes, adapter.ProtocolNodeProbe{
			Name:      peerName,
			Server:    endpoint,
			Transport: "wireguard-udp",
			OK:        ok,
			Source:    "cmd:wg",
			At:        now,
		})
		if ok || rx > 0 || tx > 0 {
			flows = append(flows, map[string]any{
				"id":          peerName,
				"interface":   iface,
				"endpoint":    endpoint,
				"allowed_ips": allowedIPs,
				"rx_bytes":    rx,
				"tx_bytes":    tx,
				"handshake":   hsUnix,
				"healthy":     ok,
			})
		}
	}
	st.BytesDown = totalRx
	st.BytesUp = totalTx
	st.Active = activePeer
	st.Flows = len(flows)
	st.Secured = st.Paths > 0
	return st, probes, flows
}

// ParseWGConfig parses a wg-quick INI configuration string into node metadata, stripping all private/preshared keys.
func ParseWGConfig(content string) ([]adapter.ParsedNodeConfig, error) {
	var out []adapter.ParsedNodeConfig
	inPeer := false
	lastComment := ""
	var cur adapter.ParsedNodeConfig

	flush := func() {
		if inPeer && cur.Host != "" {
			if cur.Name == "" {
				cur.Name = fmt.Sprintf("wg-%d", len(out)+1)
			}
			cur.Protocol = "wireguard"
			cur.Transport = "udp"
			if cur.Port <= 0 {
				cur.Port = 51820
			}
			out = append(out, cur)
		}
		cur = adapter.ParsedNodeConfig{}
	}

	sc := bufio.NewScanner(strings.NewReader(content))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") {
			c := strings.TrimSpace(strings.TrimLeft(line, "#;"))
			if c != "" {
				lastComment = c
			}
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			flush()
			sec := strings.ToLower(strings.TrimSpace(line[1 : len(line)-1]))
			inPeer = sec == "peer"
			if inPeer && lastComment != "" {
				cur.Name = lastComment
			}
			lastComment = ""
			continue
		}
		if !inPeer {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key := strings.ToLower(strings.TrimSpace(k))
		val := strings.TrimSpace(v)
		switch key {
		case "privatekey", "presharedkey":
			// Deliberately discarded for secret hygiene.
			continue
		case "endpoint":
			host, portStr, err := net.SplitHostPort(val)
			if err != nil {
				cur.Host = strings.Trim(val, "[]")
			} else {
				cur.Host = host
				cur.Port, _ = strconv.Atoi(portStr)
			}
			if ip := net.ParseIP(cur.Host); ip != nil && ip.To4() == nil {
				cur.IPv6Primary = true
			}
		}
	}
	flush()
	if len(out) == 0 {
		return nil, errors.New("no WireGuard [Peer] entries with Endpoint found")
	}
	return out, nil
}

func (w *WireGuardAdapter) readDump(ctx context.Context) (string, error) {
	if _, err := exec.LookPath("wg"); err != nil {
		return "", errors.New("wireguard-tools (wg) not installed")
	}
	out, err := exec.CommandContext(ctx, "wg", "show", "all", "dump").Output()
	if err != nil {
		return "", err
	}
	return string(out), nil
}

func (w *WireGuardAdapter) Status(ctx context.Context) (adapter.ProtocolStatus, error) {
	now := time.Now().UTC()
	raw, err := w.readDump(ctx)
	if err != nil {
		return adapter.ProtocolStatus{Adapter: "wireguard", Source: "cmd:wg", At: now, Error: err.Error()}, err
	}
	st, _, _ := ParseWGDump(raw, now)
	return st, nil
}

func (w *WireGuardAdapter) ProbeNodes(ctx context.Context) ([]adapter.ProtocolNodeProbe, error) {
	raw, err := w.readDump(ctx)
	if err != nil {
		return nil, err
	}
	_, probes, _ := ParseWGDump(raw, time.Now().UTC())
	return probes, nil
}

func (w *WireGuardAdapter) SwitchExit(_ context.Context, _ string) (string, string, error) {
	return "", "", errors.New("WireGuard adapter is read-only; exit switching requires policy-routing configuration")
}

func (w *WireGuardAdapter) ActiveFlows(ctx context.Context) ([]map[string]any, error) {
	raw, err := w.readDump(ctx)
	if err != nil {
		return nil, err
	}
	_, _, flows := ParseWGDump(raw, time.Now().UTC())
	return flows, nil
}

func (w *WireGuardAdapter) ParseConfig(path string) ([]adapter.ParsedNodeConfig, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return ParseWGConfig(string(b))
}

// ClashAPIAdapter supports Mihomo and sing-box Clash-compatible REST APIs.
type ClashAPIAdapter struct {
	name   string
	apiURL string
	secret string
	group  string
	client *http.Client
}

func NewMihomoAdapter(apiURL, secret string, groups ...string) *ClashAPIAdapter {
	g := "GLOBAL"
	if len(groups) > 0 && strings.TrimSpace(groups[0]) != "" {
		g = strings.TrimSpace(groups[0])
	}
	return &ClashAPIAdapter{
		name:   "mihomo",
		apiURL: strings.TrimRight(apiURL, "/"),
		secret: secret,
		group:  g,
		client: &http.Client{Timeout: 8 * time.Second},
	}
}

func NewSingBoxAdapter(apiURL, secret string, groups ...string) *ClashAPIAdapter {
	g := "GLOBAL"
	if len(groups) > 0 && strings.TrimSpace(groups[0]) != "" {
		g = strings.TrimSpace(groups[0])
	}
	return &ClashAPIAdapter{
		name:   "sing-box",
		apiURL: strings.TrimRight(apiURL, "/"),
		secret: secret,
		group:  g,
		client: &http.Client{Timeout: 8 * time.Second},
	}
}

func (c *ClashAPIAdapter) Name() string { return c.name }

func (c *ClashAPIAdapter) do(ctx context.Context, method, path string, body io.Reader) (*http.Response, error) {
	if c.apiURL == "" {
		return nil, errors.New(c.name + " API URL not configured")
	}
	req, err := http.NewRequestWithContext(ctx, method, c.apiURL+path, body)
	if err != nil {
		return nil, err
	}
	if c.secret != "" {
		req.Header.Set("Authorization", "Bearer "+c.secret)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	cli := c.client
	if cli == nil {
		cli = &http.Client{Timeout: 8 * time.Second}
	}
	return cli.Do(req)
}

type clashProxyEntry struct {
	Name    string   `json:"name"`
	Type    string   `json:"type"`
	Now     string   `json:"now"`
	All     []string `json:"all"`
	History []struct {
		Time  string `json:"time"`
		Delay int64  `json:"delay"`
	} `json:"history"`
}

func (c *ClashAPIAdapter) fetchProxies(ctx context.Context) (map[string]clashProxyEntry, error) {
	resp, err := c.do(ctx, http.MethodGet, "/proxies", nil)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s /proxies returned HTTP %d", c.name, resp.StatusCode)
	}
	var payload struct {
		Proxies map[string]clashProxyEntry `json:"proxies"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return nil, err
	}
	return payload.Proxies, nil
}

func (c *ClashAPIAdapter) pickSelectorGroup(proxies map[string]clashProxyEntry) (string, clashProxyEntry, bool) {
	if p, ok := proxies[c.group]; ok && len(p.All) > 0 {
		return c.group, p, true
	}
	var names []string
	for name, p := range proxies {
		if strings.EqualFold(p.Type, "Selector") && len(p.All) > 0 {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	if len(names) > 0 {
		return names[0], proxies[names[0]], true
	}
	return "", clashProxyEntry{}, false
}

type clashConnectionsPayload struct {
	DownloadTotal uint64 `json:"downloadTotal"`
	UploadTotal   uint64 `json:"uploadTotal"`
	Connections   []struct {
		ID       string `json:"id"`
		Upload   uint64 `json:"upload"`
		Download uint64 `json:"download"`
		Start    string `json:"start"`
		Chains   []string `json:"chains"`
		Metadata struct {
			Network string `json:"network"`
			Host    string `json:"host"`
			DestIP  string `json:"destinationIP"`
		} `json:"metadata"`
	} `json:"connections"`
}

func (c *ClashAPIAdapter) fetchConnections(ctx context.Context) (clashConnectionsPayload, error) {
	resp, err := c.do(ctx, http.MethodGet, "/connections", nil)
	if err != nil {
		return clashConnectionsPayload{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return clashConnectionsPayload{}, fmt.Errorf("%s /connections returned HTTP %d", c.name, resp.StatusCode)
	}
	var payload clashConnectionsPayload
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return clashConnectionsPayload{}, err
	}
	return payload, nil
}

func (c *ClashAPIAdapter) Status(ctx context.Context) (adapter.ProtocolStatus, error) {
	now := time.Now().UTC()
	st := adapter.ProtocolStatus{Adapter: c.name, Source: "clash-api:" + c.apiURL, At: now}
	resp, err := c.do(ctx, http.MethodGet, "/version", nil)
	if err != nil {
		st.Error = err.Error()
		return st, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		st.Error = fmt.Sprintf("HTTP %d", resp.StatusCode)
		return st, errors.New(st.Error)
	}
	var v struct {
		Version string `json:"version"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&v)
	st.Reachable = true
	st.Version = v.Version

	if proxies, err := c.fetchProxies(ctx); err == nil {
		if _, grp, ok := c.pickSelectorGroup(proxies); ok {
			st.Active = grp.Now
			for _, member := range grp.All {
				if isMetaProxyName(member) {
					continue
				}
				st.Exits = append(st.Exits, member)
			}
			st.Paths = len(st.Exits)
		}
	}
	if conns, err := c.fetchConnections(ctx); err == nil {
		st.BytesUp = conns.UploadTotal
		st.BytesDown = conns.DownloadTotal
		st.Flows = len(conns.Connections)
	}
	return st, nil
}

func isMetaProxyName(name string) bool {
	u := strings.ToUpper(strings.TrimSpace(name))
	return u == "DIRECT" || u == "REJECT" || u == "BLOCK"
}

func (c *ClashAPIAdapter) ProbeNodes(ctx context.Context) ([]adapter.ProtocolNodeProbe, error) {
	proxies, err := c.fetchProxies(ctx)
	if err != nil {
		return nil, err
	}
	_, grp, ok := c.pickSelectorGroup(proxies)
	if !ok {
		return nil, errors.New(c.name + " has no selector proxy group with members")
	}
	now := time.Now().UTC()
	var probes []adapter.ProtocolNodeProbe
	for _, member := range grp.All {
		if isMetaProxyName(member) {
			continue
		}
		p := proxies[member]
		probe := adapter.ProtocolNodeProbe{
			Name:      member,
			Transport: strings.ToLower(p.Type),
			Source:    "clash-api:" + c.apiURL,
			At:        now,
		}
		if n := len(p.History); n > 0 && p.History[n-1].Delay > 0 {
			probe.RTTMs = p.History[n-1].Delay
			probe.OK = true
		} else {
			dURL := fmt.Sprintf("/proxies/%s/delay?timeout=3000&url=%s", url.PathEscape(member), url.QueryEscape("http://www.gstatic.com/generate_204"))
			resp, err := c.do(ctx, http.MethodGet, dURL, nil)
			if err == nil {
				var dResp struct {
					Delay int64 `json:"delay"`
				}
				if resp.StatusCode == http.StatusOK && json.NewDecoder(resp.Body).Decode(&dResp) == nil && dResp.Delay > 0 {
					probe.RTTMs = dResp.Delay
					probe.OK = true
				}
				_ = resp.Body.Close()
			}
		}
		probes = append(probes, probe)
	}
	return probes, nil
}

func (c *ClashAPIAdapter) SwitchExit(ctx context.Context, targetName string) (string, string, error) {
	groupName := c.group
	if proxies, err := c.fetchProxies(ctx); err == nil {
		if g, _, ok := c.pickSelectorGroup(proxies); ok {
			groupName = g
		}
	}
	escGroup := url.PathEscape(groupName)
	payload, _ := json.Marshal(map[string]string{"name": targetName})
	resp, err := c.do(ctx, http.MethodPut, "/proxies/"+escGroup, strings.NewReader(string(payload)))
	if err != nil {
		return "", "", err
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent && resp.StatusCode != http.StatusOK {
		return "", "", fmt.Errorf("%s switch returned HTTP %d", c.name, resp.StatusCode)
	}

	// Read back selector state to verify switch genuinely took effect.
	rbResp, err := c.do(ctx, http.MethodGet, "/proxies/"+escGroup, nil)
	if err != nil {
		return "", "", fmt.Errorf("%s switch read-back failed: %w", c.name, err)
	}
	defer rbResp.Body.Close()
	if rbResp.StatusCode != http.StatusOK {
		return "", "", fmt.Errorf("%s switch read-back returned HTTP %d", c.name, rbResp.StatusCode)
	}
	var rb clashProxyEntry
	if err := json.NewDecoder(rbResp.Body).Decode(&rb); err != nil {
		return "", "", fmt.Errorf("%s switch read-back decode failed: %w", c.name, err)
	}
	if rb.Now != targetName {
		return rb.Now, "", fmt.Errorf("%s switch verification mismatch: expected %q, active is %q", c.name, targetName, rb.Now)
	}
	return rb.Now, fmt.Sprintf("Verified selector group %s switched to %s; existing flows follow core drain behavior.", groupName, rb.Now), nil
}

func (c *ClashAPIAdapter) ActiveFlows(ctx context.Context) ([]map[string]any, error) {
	conns, err := c.fetchConnections(ctx)
	if err != nil {
		return nil, err
	}
	flows := make([]map[string]any, 0, len(conns.Connections))
	for _, cn := range conns.Connections {
		host := cn.Metadata.Host
		if host == "" {
			host = cn.Metadata.DestIP
		}
		flows = append(flows, map[string]any{
			"id":       cn.ID,
			"network":  cn.Metadata.Network,
			"host":     host,
			"chains":   cn.Chains,
			"upload":   cn.Upload,
			"download": cn.Download,
			"start":    cn.Start,
		})
	}
	return flows, nil
}

func (c *ClashAPIAdapter) ParseConfig(path string) ([]adapter.ParsedNodeConfig, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if c.name == "sing-box" {
		return ParseSingBoxJSON(string(b))
	}
	return ParseMihomoYAML(string(b))
}

// ParseMihomoYAML parses a Mihomo/Clash YAML document (`proxies:`) into sanitized node configs (stripping all secrets).
func ParseMihomoYAML(content string) ([]adapter.ParsedNodeConfig, error) {
	var doc struct {
		Proxies []map[string]any `yaml:"proxies"`
	}
	if err := yaml.Unmarshal([]byte(content), &doc); err != nil {
		return nil, fmt.Errorf("parse mihomo yaml: %w", err)
	}
	var out []adapter.ParsedNodeConfig
	for _, p := range doc.Proxies {
		name, _ := p["name"].(string)
		server, _ := p["server"].(string)
		typ, _ := p["type"].(string)
		if strings.TrimSpace(server) == "" {
			continue
		}
		if name == "" {
			name = fmt.Sprintf("mihomo-%d", len(out)+1)
		}
		port := 0
		switch pv := p["port"].(type) {
		case int:
			port = pv
		case int64:
			port = int(pv)
		case float64:
			port = int(pv)
		case string:
			port, _ = strconv.Atoi(pv)
		}
		cleanHost := strings.Trim(strings.TrimSpace(server), "[]")
		ipV6 := false
		if ip := net.ParseIP(cleanHost); ip != nil && ip.To4() == nil {
			ipV6 = true
		}
		transport, _ := p["network"].(string)
		if transport == "" {
			transport = strings.ToLower(typ)
		}
		out = append(out, adapter.ParsedNodeConfig{
			Name:        name,
			Host:        cleanHost,
			Port:        port,
			Protocol:    "mihomo",
			Transport:   transport,
			IPv6Primary: ipV6,
		})
	}
	if len(out) == 0 {
		return nil, errors.New("no proxies entries with server found in Mihomo YAML")
	}
	return out, nil
}

// ParseSingBoxJSON parses a sing-box JSON config (`outbounds:`) into sanitized node configs (stripping all secrets).
func ParseSingBoxJSON(content string) ([]adapter.ParsedNodeConfig, error) {
	var doc struct {
		Outbounds []map[string]any `json:"outbounds"`
	}
	if err := json.Unmarshal([]byte(content), &doc); err != nil {
		return nil, fmt.Errorf("parse sing-box json: %w", err)
	}
	skipTypes := map[string]bool{
		"direct": true, "block": true, "dns": true, "selector": true, "urltest": true,
	}
	var out []adapter.ParsedNodeConfig
	for _, ob := range doc.Outbounds {
		typ, _ := ob["type"].(string)
		if skipTypes[strings.ToLower(typ)] {
			continue
		}
		server, _ := ob["server"].(string)
		if strings.TrimSpace(server) == "" {
			continue
		}
		tag, _ := ob["tag"].(string)
		if tag == "" {
			tag = fmt.Sprintf("sing-box-%d", len(out)+1)
		}
		port := 0
		switch pv := ob["server_port"].(type) {
		case float64:
			port = int(pv)
		case int:
			port = pv
		case string:
			port, _ = strconv.Atoi(pv)
		}
		cleanHost := strings.Trim(strings.TrimSpace(server), "[]")
		ipV6 := false
		if ip := net.ParseIP(cleanHost); ip != nil && ip.To4() == nil {
			ipV6 = true
		}
		out = append(out, adapter.ParsedNodeConfig{
			Name:        tag,
			Host:        cleanHost,
			Port:        port,
			Protocol:    "sing-box",
			Transport:   strings.ToLower(typ),
			IPv6Primary: ipV6,
		})
	}
	if len(out) == 0 {
		return nil, errors.New("no outbound server entries found in sing-box JSON")
	}
	return out, nil
}
