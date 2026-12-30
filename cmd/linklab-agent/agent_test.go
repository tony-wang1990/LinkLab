package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/tony-wang1990/LinkLab/internal/adapter"
)

func TestAgentMetricsWithTsubasaControlSocket(t *testing.T) {
	sock := filepath.Join(t.TempDir(), "tsubasa-tun.sock")
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()

	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/users", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode([]map[string]any{
			{"name": "gw-home", "bytes_from_client": 12000, "bytes_to_client": 48000},
		})
	})
	mux.HandleFunc("GET /v1/flows", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode([]map[string]any{
			{"user": "gw-home", "kind": "tcp", "to": "example.org:443"},
			{"user": "gw-home", "kind": "udp", "to": "1.1.1.1:53"},
		})
	})
	srv := &http.Server{Handler: mux}
	go srv.Serve(ln)
	defer srv.Close()

	token := "agent-secret-token-123"
	sum := sha256.Sum256([]byte(token))
	agent := &AgentServer{
		TokenHash:       hex.EncodeToString(sum[:]),
		TsubasaSockPath: sock,
	}
	h := agent.Handler()

	// Unauthenticated request rejected
	req0 := httptest.NewRequest(http.MethodGet, "/agent/v1/metrics", nil)
	rec0 := httptest.NewRecorder()
	h.ServeHTTP(rec0, req0)
	if rec0.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without token, got %d", rec0.Code)
	}

	// Authenticated request collects real /proc + mock tsubasa control socket data
	req := httptest.NewRequest(http.MethodGet, "/agent/v1/metrics", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 metrics, got %d: %s", rec.Code, rec.Body.String())
	}
	var m adapter.RemoteServerMetrics
	if err := json.Unmarshal(rec.Body.Bytes(), &m); err != nil {
		t.Fatal(err)
	}
	if m.MemTotalMB <= 0 || m.UsersCount == nil || *m.UsersCount != 1 || m.FlowsCount == nil || *m.FlowsCount != 2 || *m.ControlUpB != 12000 || *m.ControlDownB != 48000 {
		t.Fatalf("unexpected agent metrics: %+v", m)
	}
}
