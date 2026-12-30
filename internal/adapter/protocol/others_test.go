package protocol

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestParseWGDump(t *testing.T) {
	now := time.Unix(1700001000, 0).UTC()
	raw := strings.Join([]string{
		"wg0\tPRIVKEY_SECRET_DO_NOT_EXPOSE\tPUB_IFACE\t51820\toff",
		"wg0\tPEER_ALPHA_PUBKEY1234\tPSK_SECRET_1\t203.0.113.10:51820\t10.9.0.2/32\t1700000950\t10240\t20480\t25",
		"wg0\tPEER_BETA_PUBKEY5678\tPSK_SECRET_2\t[2001:db8::9]:51820\t10.9.0.3/32\t1700000000\t4096\t8192\t0",
	}, "\n")

	st, probes, flows := ParseWGDump(raw, now)
	if !st.Reachable || st.Paths != 2 || st.BytesDown != 14336 || st.BytesUp != 28672 {
		t.Fatalf("unexpected status: %+v", st)
	}
	if st.Active != "wg0:PEER_ALP" {
		t.Fatalf("expected active fresh peer wg0:PEER_ALP, got %q", st.Active)
	}
	if len(probes) != 2 || !probes[0].OK || probes[1].OK {
		t.Fatalf("expected peer0 healthy and peer1 stale: %+v", probes)
	}
	if len(flows) != 2 {
		t.Fatalf("expected 2 flows, got %d", len(flows))
	}
	b, _ := json.Marshal(flows)
	if strings.Contains(string(b), "PSK_SECRET") || strings.Contains(string(b), "PRIVKEY_SECRET") {
		t.Fatalf("secrets leaked into flows: %s", string(b))
	}
}

func TestParseWGConfigStripsSecrets(t *testing.T) {
	cfg := `
[Interface]
PrivateKey = SUPER_SECRET_PRIVATE_KEY
Address = 10.9.0.1/24

# chi-wg
[Peer]
PublicKey = PUB1
PresharedKey = SUPER_SECRET_PSK
Endpoint = 203.0.113.11:51820
AllowedIPs = 0.0.0.0/0

# fra-wg-v6
[Peer]
PublicKey = PUB2
Endpoint = [2001:db8:20::9]:51821
`
	nodes, err := ParseWGConfig(cfg)
	if err != nil {
		t.Fatalf("ParseWGConfig failed: %v", err)
	}
	if len(nodes) != 2 {
		t.Fatalf("expected 2 peers, got %d", len(nodes))
	}
	if nodes[0].Name != "chi-wg" || nodes[0].Host != "203.0.113.11" || nodes[0].Port != 51820 || nodes[0].IPv6Primary {
		t.Fatalf("unexpected node[0]: %+v", nodes[0])
	}
	if nodes[1].Name != "fra-wg-v6" || nodes[1].Host != "2001:db8:20::9" || nodes[1].Port != 51821 || !nodes[1].IPv6Primary {
		t.Fatalf("unexpected node[1]: %+v", nodes[1])
	}
	b, _ := json.Marshal(nodes)
	if strings.Contains(string(b), "SUPER_SECRET") {
		t.Fatalf("secrets leaked: %s", string(b))
	}
}

func TestClashAPIAdapterStatusProbeSwitchAndFlows(t *testing.T) {
	activeNow := "chi-01"
	const bearer = "test-clash-secret"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+bearer {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/version":
			_ = json.NewEncoder(w).Encode(map[string]string{"version": "v1.19.0"})
		case r.Method == http.MethodGet && r.URL.Path == "/proxies":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"proxies": map[string]any{
					"GLOBAL": map[string]any{"name": "GLOBAL", "type": "Selector", "now": activeNow, "all": []string{"DIRECT", "chi-01", "lax-01"}},
					"chi-01": map[string]any{"name": "chi-01", "type": "Shadowsocks", "history": []map[string]any{{"delay": 140}}},
					"lax-01": map[string]any{"name": "lax-01", "type": "VMess", "history": []map[string]any{}},
				},
			})
		case r.Method == http.MethodGet && r.URL.Path == "/proxies/lax-01/delay":
			_ = json.NewEncoder(w).Encode(map[string]int{"delay": 122})
		case r.Method == http.MethodPut && r.URL.Path == "/proxies/GLOBAL":
			var body struct {
				Name string `json:"name"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			activeNow = body.Name
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodGet && r.URL.Path == "/proxies/GLOBAL":
			_ = json.NewEncoder(w).Encode(map[string]any{"name": "GLOBAL", "type": "Selector", "now": activeNow, "all": []string{"DIRECT", "chi-01", "lax-01"}})
		case r.Method == http.MethodGet && r.URL.Path == "/connections":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"uploadTotal":   12345,
				"downloadTotal": 67890,
				"connections": []map[string]any{
					{"id": "c1", "upload": 100, "download": 500, "start": "2026-12-30T00:00:00Z", "chains": []string{"chi-01"}, "metadata": map[string]string{"network": "tcp", "host": "example.org"}},
				},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	for _, a := range []*ClashAPIAdapter{NewMihomoAdapter(srv.URL, bearer, "GLOBAL"), NewSingBoxAdapter(srv.URL, bearer, "GLOBAL")} {
		activeNow = "chi-01"
		st, err := a.Status(context.Background())
		if err != nil {
			t.Fatalf("%s Status error: %v", a.Name(), err)
		}
		if !st.Reachable || st.Version != "v1.19.0" || st.Active != "chi-01" || len(st.Exits) != 2 || st.BytesDown != 67890 || st.Flows != 1 {
			t.Fatalf("%s unexpected status: %+v", a.Name(), st)
		}

		probes, err := a.ProbeNodes(context.Background())
		if err != nil || len(probes) != 2 {
			t.Fatalf("%s ProbeNodes failed: %v %+v", a.Name(), err, probes)
		}
		if probes[0].RTTMs != 140 || probes[1].RTTMs != 122 || !probes[1].OK {
			t.Fatalf("%s unexpected probes: %+v", a.Name(), probes)
		}

		verified, _, err := a.SwitchExit(context.Background(), "lax-01")
		if err != nil || verified != "lax-01" {
			t.Fatalf("%s SwitchExit failed: %v %q", a.Name(), err, verified)
		}

		flows, err := a.ActiveFlows(context.Background())
		if err != nil || len(flows) != 1 || flows[0]["host"] != "example.org" {
			t.Fatalf("%s ActiveFlows failed: %v %+v", a.Name(), err, flows)
		}
	}
}

func TestParseMihomoYAMLAndSingBoxJSON(t *testing.T) {
	ym := `
proxies:
  - name: chi-m
    type: vless
    server: 203.0.113.15
    port: 443
    uuid: SECRET_UUID_ALPHA
    network: grpc
  - name: fra-m-v6
    type: trojan
    server: "2001:db8:20::15"
    port: 8443
    password: SECRET_PASSWORD_BETA
`
	mNodes, err := ParseMihomoYAML(ym)
	if err != nil || len(mNodes) != 2 {
		t.Fatalf("ParseMihomoYAML failed: %v %+v", err, mNodes)
	}
	if mNodes[0].Protocol != "mihomo" || mNodes[0].Transport != "grpc" || mNodes[0].IPv6Primary {
		t.Fatalf("unexpected mNodes[0]: %+v", mNodes[0])
	}
	if !mNodes[1].IPv6Primary || mNodes[1].Port != 8443 {
		t.Fatalf("unexpected mNodes[1]: %+v", mNodes[1])
	}
	mb, _ := json.Marshal(mNodes)
	if strings.Contains(string(mb), "SECRET_") {
		t.Fatalf("mihomo secrets leaked: %s", string(mb))
	}

	sb := `{
  "outbounds": [
    {"type": "direct", "tag": "direct"},
    {"type": "selector", "tag": "auto", "outbounds": ["phx-sb"]},
    {"type": "shadowsocks", "tag": "phx-sb", "server": "203.0.113.19", "server_port": 9000, "password": "SECRET_SB_PASS"},
    {"type": "vless", "tag": "fra-sb-v6", "server": "2001:db8:20::19", "server_port": 443, "uuid": "SECRET_SB_UUID"}
  ]
}`
	sNodes, err := ParseSingBoxJSON(sb)
	if err != nil || len(sNodes) != 2 {
		t.Fatalf("ParseSingBoxJSON failed: %v %+v", err, sNodes)
	}
	if sNodes[0].Name != "phx-sb" || sNodes[0].Protocol != "sing-box" || sNodes[0].Port != 9000 || sNodes[0].IPv6Primary {
		t.Fatalf("unexpected sNodes[0]: %+v", sNodes[0])
	}
	if sNodes[1].Name != "fra-sb-v6" || !sNodes[1].IPv6Primary {
		t.Fatalf("unexpected sNodes[1]: %+v", sNodes[1])
	}
	sbBytes, _ := json.Marshal(sNodes)
	if strings.Contains(string(sbBytes), "SECRET_SB_") {
		t.Fatalf("sing-box secrets leaked: %s", string(sbBytes))
	}
}
