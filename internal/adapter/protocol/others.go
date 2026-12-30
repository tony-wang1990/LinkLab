package protocol

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/tony-wang1990/LinkLab/internal/adapter"
)

// WireGuardAdapter provides read-only visibility into Linux WireGuard interfaces via `wg show all dump`.
type WireGuardAdapter struct{}

func (w *WireGuardAdapter) Name() string { return "wireguard" }

func (w *WireGuardAdapter) Status(ctx context.Context) (adapter.ProtocolStatus, error) {
	now := time.Now().UTC()
	st := adapter.ProtocolStatus{Adapter: "wireguard", Source: "cmd:wg", At: now}
	if _, err := exec.LookPath("wg"); err != nil {
		st.Error = "wireguard-tools (wg) not installed"
		return st, errors.New(st.Error)
	}
	out, err := exec.CommandContext(ctx, "wg", "show", "all", "dump").Output()
	if err != nil {
		st.Error = err.Error()
		return st, err
	}
	var rx, tx uint64
	peers := 0
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		fields := strings.Split(line, "\t")
		if len(fields) == 9 { // peer line
			peers++
			r, _ := strconv.ParseUint(fields[6], 10, 64)
			t, _ := strconv.ParseUint(fields[7], 10, 64)
			rx += r
			tx += t
			st.Exits = append(st.Exits, fields[0]+":"+fields[1][:min(8, len(fields[1]))])
		}
	}
	st.Reachable = true
	st.BytesDown = rx
	st.BytesUp = tx
	st.Paths = peers
	return st, nil
}

func (w *WireGuardAdapter) ProbeNodes(ctx context.Context) ([]adapter.ProtocolNodeProbe, error) {
	_, err := w.Status(ctx)
	if err != nil {
		return nil, err
	}
	return nil, nil
}

func (w *WireGuardAdapter) SwitchExit(_ context.Context, _ string) (string, string, error) {
	return "", "", errors.New("WireGuard adapter is read-only; exit switching requires policy-routing configuration")
}

func (w *WireGuardAdapter) ActiveFlows(_ context.Context) ([]map[string]any, error) { return nil, nil }
func (w *WireGuardAdapter) ParseConfig(_ string) ([]adapter.ParsedNodeConfig, error) {
	return nil, errors.New("use wg-quick config import for WireGuard")
}

// ClashAPIAdapter supports Mihomo and sing-box Clash-compatible REST APIs.
type ClashAPIAdapter struct {
	name   string
	apiURL string
	secret string
	group  string
}

func NewMihomoAdapter(apiURL, secret string) *ClashAPIAdapter {
	return &ClashAPIAdapter{name: "mihomo", apiURL: strings.TrimRight(apiURL, "/"), secret: secret, group: "GLOBAL"}
}

func NewSingBoxAdapter(apiURL, secret string) *ClashAPIAdapter {
	return &ClashAPIAdapter{name: "sing-box", apiURL: strings.TrimRight(apiURL, "/"), secret: secret, group: "GLOBAL"}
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
	return (&http.Client{Timeout: 8 * time.Second}).Do(req)
}

func (c *ClashAPIAdapter) Status(ctx context.Context) (adapter.ProtocolStatus, error) {
	st := adapter.ProtocolStatus{Adapter: c.name, Source: "clash-api:" + c.apiURL, At: time.Now().UTC()}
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
	return st, nil
}

func (c *ClashAPIAdapter) ProbeNodes(_ context.Context) ([]adapter.ProtocolNodeProbe, error) {
	return nil, errors.New(c.name + " probe requires active proxy group selector")
}

func (c *ClashAPIAdapter) SwitchExit(ctx context.Context, targetName string) (string, string, error) {
	payload, _ := json.Marshal(map[string]string{"name": targetName})
	resp, err := c.do(ctx, http.MethodPut, "/proxies/"+c.group, strings.NewReader(string(payload)))
	if err != nil {
		return "", "", err
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent && resp.StatusCode != http.StatusOK {
		return "", "", fmt.Errorf("%s switch returned %d", c.name, resp.StatusCode)
	}
	return targetName, "Switched selector group " + c.group + "; existing connections may reset depending on core behavior.", nil
}

func (c *ClashAPIAdapter) ActiveFlows(_ context.Context) ([]map[string]any, error) { return nil, nil }
func (c *ClashAPIAdapter) ParseConfig(_ string) ([]adapter.ParsedNodeConfig, error) {
	return nil, errors.New("config import not implemented for " + c.name)
}
