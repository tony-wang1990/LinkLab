package remote

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/tony-wang1990/LinkLab/internal/adapter"
	"github.com/tony-wang1990/LinkLab/internal/model"
)

// AgentClient communicates with a paired `linklab-agent` daemon running on a remote VPS.
type AgentClient struct {
	http *http.Client
}

func NewAgentClient() *AgentClient {
	return &AgentClient{
		http: &http.Client{Timeout: 10 * time.Second},
	}
}

func (c *AgentClient) CollectMetrics(ctx context.Context, node model.NodeRecord, token string) (adapter.RemoteServerMetrics, error) {
	if node.AgentEndpoint == "" {
		return adapter.RemoteServerMetrics{}, errors.New("agent endpoint not configured")
	}
	url := strings.TrimRight(node.AgentEndpoint, "/") + "/agent/v1/metrics"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return adapter.RemoteServerMetrics{}, err
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return adapter.RemoteServerMetrics{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return adapter.RemoteServerMetrics{}, fmt.Errorf("agent %s returned %d: %s", node.Name, resp.StatusCode, strings.TrimSpace(string(b)))
	}
	var m adapter.RemoteServerMetrics
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&m); err != nil {
		return adapter.RemoteServerMetrics{}, err
	}
	if m.CollectedAt.IsZero() {
		m.CollectedAt = time.Now().UTC()
	}
	if m.Source == "" {
		m.Source = "vps_agent:" + node.ID
	}
	return m, nil
}

func (c *AgentClient) ExecuteUpdate(ctx context.Context, node model.NodeRecord, token string, reqBody adapter.RemoteUpdateRequest) (adapter.RemoteUpdateResult, error) {
	if node.AgentEndpoint == "" {
		return adapter.RemoteUpdateResult{}, errors.New("agent endpoint not configured")
	}
	b, _ := json.Marshal(reqBody)
	url := strings.TrimRight(node.AgentEndpoint, "/") + "/agent/v1/update"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(b))
	if err != nil {
		return adapter.RemoteUpdateResult{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	client := &http.Client{Timeout: 3 * time.Minute}
	resp, err := client.Do(req)
	if err != nil {
		return adapter.RemoteUpdateResult{}, err
	}
	defer resp.Body.Close()
	var res adapter.RemoteUpdateResult
	if err := json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&res); err != nil {
		return adapter.RemoteUpdateResult{}, fmt.Errorf("decode agent update response (%d): %w", resp.StatusCode, err)
	}
	if resp.StatusCode >= 400 && res.ErrorMsg == "" {
		res.ErrorMsg = fmt.Sprintf("agent update HTTP %d", resp.StatusCode)
	}
	return res, nil
}
