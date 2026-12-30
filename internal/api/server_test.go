package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/tony-wang1990/LinkLab/internal/auth"
	"github.com/tony-wang1990/LinkLab/internal/config"
	"github.com/tony-wang1990/LinkLab/internal/model"
	"github.com/tony-wang1990/LinkLab/internal/store"
	"github.com/tony-wang1990/LinkLab/internal/telemetry"
)

func TestAPIAuthRBACCSRFAndProductionTruthfulness(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "api.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	cfg := config.Default()
	cfg.Demo = false // Production mode: ZERO simulated values permitted!
	hub := telemetry.NewSSEHub()
	tel := telemetry.NewService(cfg, st, hub)
	authMgr := auth.NewManager(st, false)
	srv := NewServer(cfg, st, authMgr, tel, hub)
	h := srv.Handler()

	// 1. Unauthenticated access must return 401
	req := httptest.NewRequest(http.MethodGet, "/api/v1/overview", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 unauthenticated, got %d", rec.Code)
	}

	// 2. First-run setup creates admin
	setupBody := `{"username":"admin","password":"admin-password-1","remember_device":true}`
	req = httptest.NewRequest(http.MethodPost, "/api/v1/auth/setup", bytes.NewBufferString(setupBody))
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201 setup, got %d: %s", rec.Code, rec.Body.String())
	}
	adminCookies := rec.Result().Cookies()
	var setupResp struct {
		CSRFToken string `json:"csrf_token"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &setupResp)

	// 3. Mutating request without CSRF token must return 403
	req = httptest.NewRequest(http.MethodPost, "/api/v1/backups", bytes.NewBufferString(`{"label":"test"}`))
	for _, c := range adminCookies {
		req.AddCookie(c)
	}
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 missing CSRF, got %d", rec.Code)
	}

	// 4. Create viewer user and verify viewer gets 403 on admin mutation
	_, err = authMgr.CreateUser("viewer", "viewer-password-1", "viewer")
	if err != nil {
		t.Fatal(err)
	}
	loginReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewBufferString(`{"username":"viewer","password":"viewer-password-1"}`))
	loginRec := httptest.NewRecorder()
	h.ServeHTTP(loginRec, loginReq)
	if loginRec.Code != http.StatusOK {
		t.Fatalf("viewer login failed: %d", loginRec.Code)
	}
	var vResp struct {
		CSRFToken string `json:"csrf_token"`
	}
	_ = json.Unmarshal(loginRec.Body.Bytes(), &vResp)

	mutReq := httptest.NewRequest(http.MethodPost, "/api/v1/backups", bytes.NewBufferString(`{"label":"blocked"}`))
	mutReq.Header.Set(auth.CSRFHeaderName, vResp.CSRFToken)
	for _, c := range loginRec.Result().Cookies() {
		mutReq.AddCookie(c)
	}
	mutRec := httptest.NewRecorder()
	h.ServeHTTP(mutRec, mutReq)
	if mutRec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for viewer attempting admin mutation, got %d", mutRec.Code)
	}

	// 5. Production mode overview must NEVER emit ValiditySimulated!
	ovReq := httptest.NewRequest(http.MethodGet, "/api/v1/overview", nil)
	for _, c := range adminCookies {
		ovReq.AddCookie(c)
	}
	ovRec := httptest.NewRecorder()
	h.ServeHTTP(ovRec, ovReq)
	if ovRec.Code != http.StatusOK {
		t.Fatalf("overview failed: %d", ovRec.Code)
	}
	var ov model.OverviewPayload
	if err := json.Unmarshal(ovRec.Body.Bytes(), &ov); err != nil {
		t.Fatal(err)
	}
	if ov.DemoMode || ov.Gateway.EgressIPv4.Validity == model.ValiditySimulated || ov.Traffic.TodayRxBytes.Validity == model.ValiditySimulated {
		t.Fatalf("production overview leaked simulated data! demo=%v egress=%s today=%s", ov.DemoMode, ov.Gateway.EgressIPv4.Validity, ov.Traffic.TodayRxBytes.Validity)
	}
}

func TestAPINodesAPsImportEventsAndSettings(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "api2.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	cfg := config.Default()
	cfg.Demo = false
	hub := telemetry.NewSSEHub()
	tel := telemetry.NewService(cfg, st, hub)
	authMgr := auth.NewManager(st, false)
	srv := NewServer(cfg, st, authMgr, tel, hub)
	h := srv.Handler()

	// Setup admin
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/setup", bytes.NewBufferString(`{"username":"admin","password":"admin-password-1"}`))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	cookies := rec.Result().Cookies()
	var sResp struct {
		CSRFToken string `json:"csrf_token"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &sResp)

	doReq := func(method, path, body string) *httptest.ResponseRecorder {
		var r *http.Request
		if body != "" {
			r = httptest.NewRequest(method, path, bytes.NewBufferString(body))
		} else {
			r = httptest.NewRequest(method, path, nil)
		}
		for _, c := range cookies {
			r.AddCookie(c)
		}
		if method != http.MethodGet {
			r.Header.Set(auth.CSRFHeaderName, sResp.CSRFToken)
		}
		out := httptest.NewRecorder()
		h.ServeHTTP(out, r)
		return out
	}

	// 1. Multi-format import: wireguard, mihomo, sing-box
	wgImport := doReq(http.MethodPost, "/api/v1/nodes/import-yamabiko", `{"format":"wireguard","content":"# wg-test\n[Peer]\nEndpoint = 203.0.113.50:51820\nPrivateKey = DROP_ME\n"}`)
	if wgImport.Code != http.StatusCreated {
		t.Fatalf("wireguard import failed: %d %s", wgImport.Code, wgImport.Body.String())
	}
	mihomoImport := doReq(http.MethodPost, "/api/v1/nodes/import-yamabiko", `{"format":"mihomo","content":"proxies:\n  - name: m-test\n    type: vless\n    server: 203.0.113.51\n    port: 443\n"}`)
	if mihomoImport.Code != http.StatusCreated {
		t.Fatalf("mihomo import failed: %d %s", mihomoImport.Code, mihomoImport.Body.String())
	}
	sbImport := doReq(http.MethodPost, "/api/v1/nodes/import-yamabiko", `{"format":"sing-box","content":"{\"outbounds\":[{\"type\":\"shadowsocks\",\"tag\":\"sb-test\",\"server\":\"2001:db8:20::52\",\"server_port\":8388}]}"}`)
	if sbImport.Code != http.StatusCreated {
		t.Fatalf("sing-box import failed: %d %s", sbImport.Code, sbImport.Body.String())
	}

	// 2. PATCH /api/v1/nodes/{id}
	var created struct {
		Nodes []model.NodeRecord `json:"nodes"`
	}
	_ = json.Unmarshal(wgImport.Body.Bytes(), &created)
	if len(created.Nodes) != 1 {
		t.Fatalf("expected 1 imported wg node, got %d", len(created.Nodes))
	}
	nodeID := created.Nodes[0].ID
	patchRec := doReq(http.MethodPatch, "/api/v1/nodes/"+nodeID, `{"region":"Tokyo, JP","pinned":true,"agent_endpoint":"https://203.0.113.50:8421"}`)
	if patchRec.Code != http.StatusOK {
		t.Fatalf("node patch failed: %d %s", patchRec.Code, patchRec.Body.String())
	}
	var pNode struct {
		Node model.NodeRecord `json:"node"`
	}
	_ = json.Unmarshal(patchRec.Body.Bytes(), &pNode)
	if pNode.Node.Region != "Tokyo, JP" || !pNode.Node.Pinned || pNode.Node.AgentEndpoint == "" {
		t.Fatalf("unexpected patched node: %+v", pNode.Node)
	}

	// 3. AP add & delete
	apAdd := doReq(http.MethodPost, "/api/v1/wireless/aps", `{"id":"ap-test","name":"Lab AP","adapter_type":"generic_readonly","host":"192.0.2.50"}`)
	if apAdd.Code != http.StatusCreated {
		t.Fatalf("ap add failed: %d %s", apAdd.Code, apAdd.Body.String())
	}
	apDel := doReq(http.MethodDelete, "/api/v1/wireless/aps/ap-test", "")
	if apDel.Code != http.StatusOK {
		t.Fatalf("ap delete failed: %d %s", apDel.Code, apDel.Body.String())
	}

	// 4. Events since=24h
	evRec := doReq(http.MethodGet, "/api/v1/events?since=24h", "")
	if evRec.Code != http.StatusOK {
		t.Fatalf("events since=24h failed: %d %s", evRec.Code, evRec.Body.String())
	}
	var evResp struct {
		Total int `json:"total"`
	}
	_ = json.Unmarshal(evRec.Body.Bytes(), &evResp)
	if evResp.Total == 0 {
		t.Fatalf("expected events within 24h, got 0")
	}

	// 5. GET/PUT settings retention_days
	putSet := doReq(http.MethodPut, "/api/v1/settings", `{"retention_days":90}`)
	if putSet.Code != http.StatusOK {
		t.Fatalf("put settings failed: %d %s", putSet.Code, putSet.Body.String())
	}
	getSet := doReq(http.MethodGet, "/api/v1/settings", "")
	if getSet.Code != http.StatusOK {
		t.Fatalf("get settings failed: %d %s", getSet.Code, getSet.Body.String())
	}
	var setResp struct {
		RetentionDays int    `json:"retention_days"`
		ProtoAdapter  string `json:"protocol_adapter"`
	}
	_ = json.Unmarshal(getSet.Body.Bytes(), &setResp)
	if setResp.RetentionDays != 90 || setResp.ProtoAdapter == "" {
		t.Fatalf("unexpected settings response: %+v", setResp)
	}
}
