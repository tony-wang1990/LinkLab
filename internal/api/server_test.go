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
