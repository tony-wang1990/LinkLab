package protocol

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestYamabikoUnixSocketSwitchAndReadBack(t *testing.T) {
	sockPath := filepath.Join(t.TempDir(), "yamabiko.sock")
	ln, err := net.Listen("unix", sockPath)
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()

	var mu sync.Mutex
	active := "chi-01"
	mux := http.NewServeMux()
	mux.HandleFunc("/status", func(w http.ResponseWriter, _ *http.Request) {
		mu.Lock()
		cur := active
		mu.Unlock()
		_ = json.NewEncoder(w).Encode(map[string]any{
			"active":  cur,
			"version": "313.90",
			"exits":   []string{"chi-01", "lax-01"},
			"stats":   map[string]any{"rtt_ms": 141.2, "loss_pct": 0.1, "bytes_up": 1200, "bytes_down": 9800, "secured": true},
		})
	})
	mux.HandleFunc("/nodes", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode([]map[string]any{
			{"name": "chi-01", "server": "203.0.113.11:15300", "transport": "udp", "rtt_ms": 141, "ok": true},
			{"name": "lax-01", "server": "203.0.113.12:15300", "transport": "udp", "rtt_ms": 128, "ok": true},
		})
	})
	mux.HandleFunc("/switch", func(w http.ResponseWriter, r *http.Request) {
		tgt := r.URL.Query().Get("exit")
		mu.Lock()
		active = tgt
		mu.Unlock()
		w.WriteHeader(http.StatusOK)
	})
	srv := &http.Server{Handler: mux}
	go srv.Serve(ln)
	defer srv.Close()

	adp := NewYamabikoAdapter("unix:"+sockPath, "")
	st, err := adp.Status(context.Background())
	if err != nil || !st.Reachable || st.Active != "chi-01" || st.Version != "313.90" {
		t.Fatalf("unexpected status: %+v err=%v", st, err)
	}
	probes, err := adp.ProbeNodes(context.Background())
	if err != nil || len(probes) != 2 {
		t.Fatalf("expected 2 probes, got %+v err=%v", probes, err)
	}
	verified, note, err := adp.SwitchExit(context.Background(), "lax-01")
	if err != nil || verified != "lax-01" || !strings.Contains(note, "lax-01") {
		t.Fatalf("switch verification failed: verified=%q err=%v", verified, err)
	}
}

func TestParseYamabikoTOMLStripsSecrets(t *testing.T) {
	cfg := `
nodes = [
  "tsubasa://secret-alpha@203.0.113.11:15300?obfs=tls&via=hop-secret#chi-01",
  "tsubasa://secret-beta@[2001:db8:20::15]:15300?obfs=tls#fra-v6"
]
exits = ["lax-01=203.0.113.12:15300"]
`
	nodes, err := ParseYamabikoTOML(cfg)
	if err != nil || len(nodes) != 3 {
		t.Fatalf("expected 3 nodes, got %+v err=%v", nodes, err)
	}
	raw, _ := json.Marshal(nodes)
	if strings.Contains(string(raw), "secret-alpha") || strings.Contains(string(raw), "hop-secret") {
		t.Fatalf("parsed output leaked credentials: %s", raw)
	}
	if !nodes[1].IPv6Primary {
		t.Fatalf("expected fra-v6 to be detected as IPv6Primary")
	}
}
