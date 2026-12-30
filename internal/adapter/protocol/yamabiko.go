package protocol

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/BurntSushi/toml"

	"github.com/tony-wang1990/LinkLab/internal/adapter"
)

// YamabikoAdapter integrates cleanly with AFK-in-RL/yamabiko strictly as an external
// binary's local HTTP-over-Unix-socket (or loopback HTTP) control plane.
type YamabikoAdapter struct {
	ControlAddr string // e.g. "unix:/etc/tsubasa/yamabiko.sock" or "http://127.0.0.1:9090"
	ConfigPath  string
}

func NewYamabikoAdapter(controlAddr, configPath string) *YamabikoAdapter {
	return &YamabikoAdapter{
		ControlAddr: strings.TrimSpace(controlAddr),
		ConfigPath:  strings.TrimSpace(configPath),
	}
}

func (y *YamabikoAdapter) Name() string { return "yamabiko-tsubasa" }

func (y *YamabikoAdapter) Configured() bool { return y.ControlAddr != "" }

func (y *YamabikoAdapter) httpClient(timeout time.Duration) (*http.Client, string, error) {
	if y.ControlAddr == "" {
		return nil, "", errors.New("yamabiko control socket not configured")
	}
	if strings.HasPrefix(y.ControlAddr, "unix:") {
		sockPath := strings.TrimPrefix(y.ControlAddr, "unix:")
		tr := &http.Transport{
			DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
				var d net.Dialer
				return d.DialContext(ctx, "unix", sockPath)
			},
		}
		return &http.Client{Transport: tr, Timeout: timeout}, "http://unix", nil
	}
	base := y.ControlAddr
	if !strings.HasPrefix(base, "http://") && !strings.HasPrefix(base, "https://") {
		base = "http://" + base
	}
	return &http.Client{Timeout: timeout}, strings.TrimRight(base, "/"), nil
}

func (y *YamabikoAdapter) Status(ctx context.Context) (adapter.ProtocolStatus, error) {
	now := time.Now().UTC()
	st := adapter.ProtocolStatus{
		Adapter: "yamabiko-tsubasa",
		Source:  "yamabiko:" + y.ControlAddr,
		At:      now,
	}
	client, base, err := y.httpClient(5 * time.Second)
	if err != nil {
		st.Error = err.Error()
		return st, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/status", nil)
	if err != nil {
		st.Error = err.Error()
		return st, err
	}
	resp, err := client.Do(req)
	if err != nil {
		st.Error = err.Error()
		return st, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		err = fmt.Errorf("yamabiko /status returned %d: %s", resp.StatusCode, strings.TrimSpace(string(b)))
		st.Error = err.Error()
		return st, err
	}
	var payload struct {
		Active  string   `json:"active"`
		Version string   `json:"version"`
		Exits   []string `json:"exits"`
		Stats   struct {
			RTTMs     float64 `json:"rtt_ms"`
			MinRTTMs  float64 `json:"min_rtt_ms"`
			BtlBwMbps float64 `json:"btlbw_mbps"`
			LossPct   float64 `json:"loss_pct"`
			Delivered uint64  `json:"delivered"`
			Recovered uint64  `json:"recovered"`
			BytesUp   uint64  `json:"bytes_up"`
			BytesDown uint64  `json:"bytes_down"`
			Secured   bool    `json:"secured"`
		} `json:"stats"`
		Paths []any `json:"paths"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&payload); err != nil {
		st.Error = err.Error()
		return st, err
	}
	st.Reachable = true
	st.Active = payload.Active
	st.Version = payload.Version
	st.Exits = payload.Exits
	st.RTTMs = payload.Stats.RTTMs
	st.MinRTTMs = payload.Stats.MinRTTMs
	st.BtlBwMbps = payload.Stats.BtlBwMbps
	st.LossPct = payload.Stats.LossPct
	st.Delivered = payload.Stats.Delivered
	st.Recovered = payload.Stats.Recovered
	st.BytesUp = payload.Stats.BytesUp
	st.BytesDown = payload.Stats.BytesDown
	st.Secured = payload.Stats.Secured
	st.Paths = len(payload.Paths)
	if st.Paths == 0 {
		st.Paths = 1
	}
	return st, nil
}

func (y *YamabikoAdapter) ProbeNodes(ctx context.Context) ([]adapter.ProtocolNodeProbe, error) {
	client, base, err := y.httpClient(10 * time.Second)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/nodes", nil)
	if err != nil {
		return nil, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("yamabiko /nodes returned %d", resp.StatusCode)
	}
	var raw []struct {
		Name      string `json:"name"`
		Server    string `json:"server"`
		Transport string `json:"transport"`
		RTTms     int64  `json:"rtt_ms"`
		OK        bool   `json:"ok"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&raw); err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	out := make([]adapter.ProtocolNodeProbe, 0, len(raw))
	for _, n := range raw {
		out = append(out, adapter.ProtocolNodeProbe{
			Name:      n.Name,
			Server:    n.Server,
			Transport: n.Transport,
			RTTMs:     n.RTTms,
			OK:        n.OK,
			Source:    "yamabiko:/nodes",
			At:        now,
		})
	}
	return out, nil
}

// SwitchExit calls POST /switch?exit=<name> and re-reads GET /status to confirm the switch.
func (y *YamabikoAdapter) SwitchExit(ctx context.Context, targetName string) (string, string, error) {
	client, base, err := y.httpClient(35 * time.Second)
	if err != nil {
		return "", "", err
	}
	u := base + "/switch?exit=" + url.QueryEscape(targetName)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u, nil)
	if err != nil {
		return "", "", err
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", "", err
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusAccepted {
		return "", "", fmt.Errorf("switch failed (%d): %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	// Honest read-back verification against /status
	st, err := y.Status(ctx)
	if err != nil {
		return "", "", fmt.Errorf("switch sent but read-back verification failed: %w", err)
	}
	note := "Yamabiko live-switch design: new connections route through " + st.Active + "; existing in-flight connections drain on the previous tunnel until idle/closed."
	if st.Active != targetName {
		return st.Active, note, fmt.Errorf("read-back mismatch: expected active=%q, got active=%q", targetName, st.Active)
	}
	return st.Active, note, nil
}

func (y *YamabikoAdapter) ActiveFlows(ctx context.Context) ([]map[string]any, error) {
	client, base, err := y.httpClient(5 * time.Second)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/flows", nil)
	if err != nil {
		return nil, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("yamabiko /flows returned %d", resp.StatusCode)
	}
	var payload struct {
		Flows []map[string]any `json:"flows"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&payload); err != nil {
		return nil, err
	}
	return payload.Flows, nil
}

// ParseConfig extracts nodes dynamically from yamabiko.toml without ever exposing passwords.
func (y *YamabikoAdapter) ParseConfig(path string) ([]adapter.ParsedNodeConfig, error) {
	if path == "" {
		path = y.ConfigPath
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return ParseYamabikoTOML(string(b))
}

// ParseYamabikoTOML parses exits[] and nodes[] (tsubasa:// share links) from TOML text,
// intentionally discarding passwords/via credentials.
func ParseYamabikoTOML(content string) ([]adapter.ParsedNodeConfig, error) {
	var doc struct {
		Exits     []string `toml:"exits"`
		Nodes     []string `toml:"nodes"`
		Transport string   `toml:"transport"`
		Look      string   `toml:"look"`
		Obfs      struct {
			Enabled bool `toml:"enabled"`
		} `toml:"obfs"`
	}
	if _, err := toml.Decode(content, &doc); err != nil {
		return nil, err
	}
	var out []adapter.ParsedNodeConfig
	for _, raw := range doc.Nodes {
		if n, err := ParseTsubasaShareLink(raw); err == nil {
			out = append(out, n)
		}
	}
	for _, ex := range doc.Exits {
		name, addr, ok := strings.Cut(ex, "=")
		if !ok {
			name, addr = ex, ex
		}
		host, portStr, err := net.SplitHostPort(strings.TrimSpace(addr))
		port := 15300
		if err != nil {
			host = strings.Trim(strings.TrimSpace(addr), "[]")
		} else if p, perr := strconv.Atoi(portStr); perr == nil {
			port = p
		}
		ip := net.ParseIP(host)
		isV6 := ip != nil && ip.To4() == nil
		out = append(out, adapter.ParsedNodeConfig{
			Name:        strings.TrimSpace(name),
			Host:        host,
			Port:        port,
			Protocol:    "yamabiko-tsubasa",
			IPv6Primary: isV6,
			Transport:   doc.Transport,
			Obfs:        doc.Obfs.Enabled,
			Look:        doc.Look,
		})
	}
	return out, nil
}

// ParseTsubasaShareLink parses tsubasa://SECRET@host:port?obfs=tls#name without returning SECRET.
func ParseTsubasaShareLink(raw string) (adapter.ParsedNodeConfig, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || !strings.EqualFold(u.Scheme, "tsubasa") {
		return adapter.ParsedNodeConfig{}, errors.New("invalid tsubasa:// link")
	}
	host := u.Hostname()
	port := 15300
	if p := u.Port(); p != "" {
		if parsed, perr := strconv.Atoi(p); perr == nil {
			port = parsed
		}
	}
	name := u.Fragment
	if name == "" {
		name = host
	}
	q := u.Query()
	ip := net.ParseIP(host)
	return adapter.ParsedNodeConfig{
		Name:        name,
		Host:        host,
		Port:        port,
		Protocol:    "yamabiko-tsubasa",
		IPv6Primary: ip != nil && ip.To4() == nil,
		Transport:   q.Get("transport"),
		Obfs:        q.Get("obfs") != "",
		Look:        q.Get("look"),
	}, nil
}
