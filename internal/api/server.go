package api

import (
	"context"
	"crypto/rand"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/tony-wang1990/LinkLab/internal/adapter"
	"github.com/tony-wang1990/LinkLab/internal/adapter/protocol"
	"github.com/tony-wang1990/LinkLab/internal/auth"
	"github.com/tony-wang1990/LinkLab/internal/backup"
	"github.com/tony-wang1990/LinkLab/internal/config"
	"github.com/tony-wang1990/LinkLab/internal/demo"
	"github.com/tony-wang1990/LinkLab/internal/diagnostics"
	"github.com/tony-wang1990/LinkLab/internal/failover"
	"github.com/tony-wang1990/LinkLab/internal/model"
	"github.com/tony-wang1990/LinkLab/internal/policy"
	"github.com/tony-wang1990/LinkLab/internal/store"
	"github.com/tony-wang1990/LinkLab/internal/telemetry"
	"github.com/tony-wang1990/LinkLab/internal/updater"
)

const AppVersion = "0.2.0"

// Server exposes the full LinkLab HTTP REST API, SSE live stream, and embedded SPA.
type Server struct {
	cfg        config.Config
	st         *store.Store
	authMgr    *auth.Manager
	tel        *telemetry.Service
	hub        *telemetry.SSEHub
	demo       *demo.Provider
	polEng     *policy.Engine
	bkpMgr     *backup.Manager
	updChecker *updater.Checker
	updOrch    *updater.Orchestrator

	mu            sync.Mutex
	cachedUpdates []model.ComponentUpdateInfo
	runningTests  map[string]context.CancelFunc
}

func NewServer(cfg config.Config, st *store.Store, authMgr *auth.Manager, tel *telemetry.Service, hub *telemetry.SSEHub) *Server {
	var demoProv *demo.Provider
	if cfg.Demo {
		authMgr.SetDemoMode(true)
		demoProv = demo.NewProvider()
		// Seed explicit demo accounts only in --demo mode.
		if needs, err := authMgr.NeedsSetup(); err == nil && needs {
			_, _ = authMgr.CreateUser("admin", "linklab-demo", "admin")
			_, _ = authMgr.CreateUser("viewer", "linklab-viewer", "viewer")
		}
	}
	return &Server{
		cfg:          cfg,
		st:           st,
		authMgr:      authMgr,
		tel:          tel,
		hub:          hub,
		demo:         demoProv,
		polEng:       policy.NewEngine(st),
		bkpMgr:       backup.NewManager(st),
		updChecker:   updater.NewChecker(cfg.UpdateBaseURL),
		updOrch:      updater.NewOrchestrator(st, cfg.UpstreamPubKey, cfg.YamabikoBinary),
		runningTests: map[string]context.CancelFunc{},
	}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	a := s.authMgr.RequireAuth
	ad := s.authMgr.RequireAdmin

	// Security headers wrapper at bottom
	// --- Auth ---
	mux.HandleFunc("GET /api/v1/auth/status", s.handleAuthStatus)
	mux.HandleFunc("POST /api/v1/auth/setup", s.handleAuthSetup)
	mux.HandleFunc("POST /api/v1/auth/login", s.handleAuthLogin)
	mux.HandleFunc("POST /api/v1/auth/logout", a(s.handleAuthLogout))
	mux.HandleFunc("GET /api/v1/auth/me", a(s.handleAuthMe))
	mux.HandleFunc("GET /api/v1/auth/sessions", a(s.handleListSessions))
	mux.HandleFunc("DELETE /api/v1/auth/sessions/{id}", a(s.handleRevokeSession))
	mux.HandleFunc("POST /api/v1/auth/sessions/revoke-all", a(s.handleRevokeAllSessions))
	mux.HandleFunc("GET /api/v1/users", ad(s.handleListUsers))
	mux.HandleFunc("POST /api/v1/users", ad(s.handleCreateUser))
	mux.HandleFunc("PATCH /api/v1/users/{id}", ad(s.handleUpdateUser))
	mux.HandleFunc("DELETE /api/v1/users/{id}", ad(s.handleDeleteUser))

	// --- Overview & Capabilities ---
	mux.HandleFunc("GET /api/v1/capabilities", a(s.handleCapabilities))
	mux.HandleFunc("GET /api/v1/overview", a(s.handleOverview))
	mux.HandleFunc("GET /api/v1/throughput", a(s.handleThroughput))
	mux.HandleFunc("GET /api/v1/stream", a(s.handleSSE))

	// --- Topology ---
	mux.HandleFunc("GET /api/v1/topology", a(s.handleGetTopology))
	mux.HandleFunc("PUT /api/v1/topology/layout", ad(s.handleSaveTopologyLayout))
	mux.HandleFunc("POST /api/v1/topology/confirm-edge", ad(s.handleConfirmEdge))
	mux.HandleFunc("DELETE /api/v1/topology/override/{key}", ad(s.handleDeleteTopoOverride))
	mux.HandleFunc("GET /api/v1/topology/floorplan", a(s.handleGetFloorplan))
	mux.HandleFunc("PUT /api/v1/topology/floorplan", ad(s.handlePutFloorplan))
	mux.HandleFunc("DELETE /api/v1/topology/floorplan", ad(s.handleDeleteFloorplan))

	// --- Devices & Wireless ---
	mux.HandleFunc("GET /api/v1/devices", a(s.handleListDevices))
	mux.HandleFunc("PATCH /api/v1/devices/{mac}", ad(s.handlePatchDevice))
	mux.HandleFunc("PUT /api/v1/devices/{mac}/control", ad(s.handleDeviceControl))
	mux.HandleFunc("GET /api/v1/wireless/aps", a(s.handleListAPs))
	mux.HandleFunc("POST /api/v1/wireless/aps", ad(s.handleUpsertAP))
	mux.HandleFunc("DELETE /api/v1/wireless/aps/{id}", ad(s.handleDeleteAP))

	// --- Nodes & VPS Fleet ---
	mux.HandleFunc("GET /api/v1/nodes", a(s.handleListNodes))
	mux.HandleFunc("POST /api/v1/nodes", ad(s.handleCreateNode))
	mux.HandleFunc("PATCH /api/v1/nodes/{id}", ad(s.handleUpdateNode))
	mux.HandleFunc("DELETE /api/v1/nodes/{id}", ad(s.handleDeleteNode))
	mux.HandleFunc("GET /api/v1/nodes/{id}/history", a(s.handleNodeHistory))
	mux.HandleFunc("GET /api/v1/nodes/{id}/ledger", a(s.handleNodeLedger))
	mux.HandleFunc("POST /api/v1/nodes/{id}/activate", ad(s.handleActivateNode))
	mux.HandleFunc("POST /api/v1/nodes/import-yamabiko", ad(s.handleImportYamabiko))
	mux.HandleFunc("POST /api/v1/nodes/pairing-token", ad(s.handlePairingToken))

	// --- Failover & Diagnostics ---
	mux.HandleFunc("GET /api/v1/failover", a(s.handleGetFailover))
	mux.HandleFunc("PUT /api/v1/failover/config", ad(s.handlePutFailoverConfig))
	mux.HandleFunc("POST /api/v1/failover/evaluate", a(s.handleEvaluateFailover))
	mux.HandleFunc("GET /api/v1/failover/decisions", a(s.handleListDecisions))
	mux.HandleFunc("POST /api/v1/diagnostics/run", a(s.handleRunDiagnostics))
	mux.HandleFunc("GET /api/v1/diagnostics/speedtest", a(s.handleListSpeedtests))
	mux.HandleFunc("POST /api/v1/diagnostics/speedtest", ad(s.handleRunSpeedtest))
	mux.HandleFunc("DELETE /api/v1/diagnostics/speedtest/{id}", ad(s.handleCancelSpeedtest))

	// --- Policies ---
	mux.HandleFunc("GET /api/v1/policies", a(s.handleGetPolicies))
	mux.HandleFunc("POST /api/v1/policies/drafts", ad(s.handleSavePolicyDraft))
	mux.HandleFunc("POST /api/v1/policies/preview", a(s.handlePreviewPolicies))
	mux.HandleFunc("POST /api/v1/policies/commit", ad(s.handleCommitPolicies))
	mux.HandleFunc("POST /api/v1/policies/discard", ad(s.handleDiscardPolicies))

	// --- History / Events / Audit ---
	mux.HandleFunc("GET /api/v1/events", a(s.handleListEvents))
	mux.HandleFunc("POST /api/v1/events/{id}/ack", ad(s.handleAckEvent))
	mux.HandleFunc("GET /api/v1/events/export", ad(s.handleExportEvents))

	// --- Updates & Remote Ops ---
	mux.HandleFunc("GET /api/v1/updates/status", a(s.handleUpdateStatus))
	mux.HandleFunc("POST /api/v1/updates/check", ad(s.handleCheckUpdates))
	mux.HandleFunc("POST /api/v1/updates/execute", ad(s.handleExecuteUpdate))
	mux.HandleFunc("GET /api/v1/updates/jobs", a(s.handleListUpdateJobs))
	mux.HandleFunc("GET /api/v1/updates/jobs/{id}", a(s.handleGetUpdateJob))

	// --- Backups & Settings ---
	mux.HandleFunc("GET /api/v1/backups", a(s.handleListBackups))
	mux.HandleFunc("POST /api/v1/backups", ad(s.handleCreateBackup))
	mux.HandleFunc("GET /api/v1/backups/{id}/diff", a(s.handleDiffBackup))
	mux.HandleFunc("POST /api/v1/backups/{id}/restore", ad(s.handleRestoreBackup))
	mux.HandleFunc("GET /api/v1/backups/{id}/export", ad(s.handleExportBackup))
	mux.HandleFunc("GET /api/v1/settings", a(s.handleGetSettings))
	mux.HandleFunc("PUT /api/v1/settings", ad(s.handlePutSettings))

	// Embedded frontend SPA fallback
	mux.Handle("/", spaHandler())

	return securityHeaders(s.cfg.Demo, mux)
}

func securityHeaders(demo bool, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if !demo {
			w.Header().Set("X-Frame-Options", "DENY")
		}
		w.Header().Set("Referrer-Policy", "same-origin")
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, code, msg string) {
	writeJSON(w, status, map[string]string{"error": config.RedactString(msg), "code": code})
}

func decodeJSON(r *http.Request, dst any) error {
	return json.NewDecoder(io.LimitReader(r.Body, 4<<20)).Decode(dst)
}

// --- Auth Handlers ---

func (s *Server) handleAuthStatus(w http.ResponseWriter, r *http.Request) {
	needs, err := s.authMgr.NeedsSetup()
	if err != nil {
		writeErr(w, 500, "db_error", err.Error())
		return
	}
	_, loggedIn := s.authMgr.ValidateRequest(r)
	writeJSON(w, 200, map[string]any{
		"needs_setup":   needs,
		"authenticated": loggedIn,
		"demo_mode":     s.cfg.Demo,
		"version":       AppVersion,
		"tls":           s.cfg.TLSEnabled(),
	})
}

func (s *Server) handleAuthSetup(w http.ResponseWriter, r *http.Request) {
	if !auth.SameOriginOK(r) {
		writeErr(w, 403, "origin_mismatch", "Cross-origin setup rejected")
		return
	}
	needs, err := s.authMgr.NeedsSetup()
	if err != nil {
		writeErr(w, 500, "db_error", err.Error())
		return
	}
	if !needs {
		writeErr(w, 409, "already_initialized", "Administrator account already exists")
		return
	}
	var req struct {
		Username       string `json:"username"`
		Password       string `json:"password"`
		RememberDevice bool   `json:"remember_device"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, 400, "bad_request", err.Error())
		return
	}
	u, err := s.authMgr.CreateUser(req.Username, req.Password, "admin")
	if err != nil {
		writeErr(w, 400, "invalid_input", err.Error())
		return
	}
	tok, p, err := s.authMgr.CreateSession(u, req.RememberDevice, "", r.UserAgent(), auth.ClientIP(r))
	if err != nil {
		writeErr(w, 500, "session_error", err.Error())
		return
	}
	s.authMgr.SetCookies(w, tok, p, r)
	_, _ = s.st.AppendEvent(model.TimelineEvent{
		Category: "auth", Severity: "info", Actor: u.Username,
		Title: "Initial administrator created", Summary: "First-run setup completed.", Source: "auth",
	})
	writeJSON(w, 201, map[string]any{"user": u, "csrf_token": p.CSRFToken, "expires_at": p.ExpiresAt})
}

func (s *Server) handleAuthLogin(w http.ResponseWriter, r *http.Request) {
	if !auth.SameOriginOK(r) {
		writeErr(w, 403, "origin_mismatch", "Cross-origin login rejected")
		return
	}
	ip := auth.ClientIP(r)
	if ok, retry := s.authMgr.CheckRateLimit(ip); !ok {
		w.Header().Set("Retry-After", strconv.Itoa(retry))
		writeErr(w, 429, "rate_limited", fmt.Sprintf("Too many login attempts; retry in %ds", retry))
		return
	}
	var req struct {
		Username       string `json:"username"`
		Password       string `json:"password"`
		RememberDevice bool   `json:"remember_device"`
		DeviceLabel    string `json:"device_label"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, 400, "bad_request", err.Error())
		return
	}
	u, ok, err := s.authMgr.Authenticate(req.Username, req.Password)
	if err != nil {
		writeErr(w, 500, "auth_error", err.Error())
		return
	}
	if !ok {
		_, _ = s.st.AppendEvent(model.TimelineEvent{
			Category: "auth", Severity: "warn", Actor: req.Username,
			Title: "Failed sign-in attempt", Summary: "Invalid credentials from " + ip, Source: "auth",
		})
		writeErr(w, 401, "invalid_credentials", "Invalid username or password")
		return
	}
	s.authMgr.ResetRateLimit(ip)
	tok, p, err := s.authMgr.CreateSession(u, req.RememberDevice, req.DeviceLabel, r.UserAgent(), ip)
	if err != nil {
		writeErr(w, 500, "session_error", err.Error())
		return
	}
	s.authMgr.SetCookies(w, tok, p, r)
	_, _ = s.st.AppendEvent(model.TimelineEvent{
		Category: "auth", Severity: "info", Actor: u.Username,
		Title: "Signed in", Summary: fmt.Sprintf("role=%s remember=%v ip=%s", u.Role, req.RememberDevice, ip), Source: "auth",
	})
	writeJSON(w, 200, map[string]any{
		"user":            u,
		"csrf_token":      p.CSRFToken,
		"remember_device": p.RememberDevice,
		"expires_at":      p.ExpiresAt,
	})
}

func (s *Server) handleAuthLogout(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFromContext(r.Context())
	_ = s.authMgr.RevokeSession(p.SessionID)
	s.authMgr.ClearCookies(w)
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) handleAuthMe(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFromContext(r.Context())
	writeJSON(w, 200, map[string]any{
		"user": map[string]any{
			"id":       p.UserID,
			"username": p.Username,
			"role":     p.Role,
		},
		"session_id":      p.SessionID,
		"csrf_token":      p.CSRFToken,
		"remember_device": p.RememberDevice,
		"expires_at":      p.ExpiresAt,
		"demo_mode":       s.cfg.Demo,
		"version":         AppVersion,
	})
}

func (s *Server) handleListSessions(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFromContext(r.Context())
	list, err := s.authMgr.ListSessions(p.SessionID, p.UserID, p.Role == "admin")
	if err != nil {
		writeErr(w, 500, "db_error", err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"sessions": list})
}

func (s *Server) handleRevokeSession(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFromContext(r.Context())
	sid := r.PathValue("id")
	if p.Role != "admin" {
		// viewer can only revoke own sessions
		list, _ := s.authMgr.ListSessions(p.SessionID, p.UserID, false)
		owned := false
		for _, si := range list {
			if si.ID == sid {
				owned = true
				break
			}
		}
		if !owned {
			writeErr(w, 403, "forbidden", "Cannot revoke another user's session")
			return
		}
	}
	if err := s.authMgr.RevokeSession(sid); err != nil {
		writeErr(w, 500, "db_error", err.Error())
		return
	}
	if sid == p.SessionID {
		s.authMgr.ClearCookies(w)
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) handleRevokeAllSessions(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFromContext(r.Context())
	_ = s.authMgr.RevokeAllForUser(p.UserID)
	s.authMgr.ClearCookies(w)
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) handleListUsers(w http.ResponseWriter, _ *http.Request) {
	users, err := s.authMgr.ListUsers()
	if err != nil {
		writeErr(w, 500, "db_error", err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"users": users})
}

func (s *Server) handleCreateUser(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
		Role     string `json:"role"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, 400, "bad_request", err.Error())
		return
	}
	u, err := s.authMgr.CreateUser(req.Username, req.Password, req.Role)
	if err != nil {
		writeErr(w, 400, "invalid_input", err.Error())
		return
	}
	writeJSON(w, 201, map[string]any{"user": u})
}

func (s *Server) handleUpdateUser(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, 400, "invalid_id", "invalid user id")
		return
	}
	var req struct {
		Role     *string `json:"role"`
		Disabled *bool   `json:"disabled"`
		Password *string `json:"password"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, 400, "bad_request", err.Error())
		return
	}
	if err := s.authMgr.UpdateUser(id, req.Role, req.Disabled, req.Password); err != nil {
		writeErr(w, 400, "invalid_input", err.Error())
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) handleDeleteUser(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFromContext(r.Context())
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id == p.UserID {
		writeErr(w, 400, "invalid_id", "Cannot delete active user account")
		return
	}
	if err := s.authMgr.DeleteUser(id); err != nil {
		writeErr(w, 500, "db_error", err.Error())
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

// --- Overview, Capabilities & SSE ---

func (s *Server) handleCapabilities(w http.ResponseWriter, _ *http.Request) {
	if s.demo != nil {
		writeJSON(w, 200, s.demo.Capabilities())
		return
	}
	writeJSON(w, 200, s.tel.Capabilities())
}

func (s *Server) handleOverview(w http.ResponseWriter, _ *http.Request) {
	if s.demo != nil {
		writeJSON(w, 200, s.demo.Overview())
		return
	}
	snap := s.tel.Snapshot()
	caps := s.tel.Capabilities()
	nodes, _ := s.tel.BuildNodeViews()
	devs, _ := s.tel.BuildDevices()
	tp, _ := s.st.ListThroughput(time.Now().UTC().Add(-15*time.Minute), 120)
	evts, _, _ := s.st.ListEvents(store.EventFilter{Limit: 8})
	unread, _ := s.st.CountUnreadAlerts()

	online, controlled := 0, 0
	for _, d := range devs {
		if d.Online {
			online++
		}
		if d.Control.Paused || d.Control.DownLimitMbps > 0 || d.Control.UpLimitMbps > 0 || d.Control.DailyQuotaMB > 0 {
			controlled++
		}
	}
	activeID, activeName, standbys := "", "", 0
	for _, v := range nodes {
		if v.Node.Role == "active" {
			activeID, activeName = v.Node.ID, v.Node.Name
		} else if v.Node.Enabled {
			standbys++
		}
	}
	top := devs
	if len(top) > 6 {
		top = top[:6]
	}
	s.mu.Lock()
	updCount := 0
	for _, u := range s.cachedUpdates {
		if u.UpdateAvailable {
			updCount++
		}
	}
	s.mu.Unlock()

	writeJSON(w, 200, model.OverviewPayload{
		DemoMode:        false,
		Gateway:         snap,
		Traffic:         s.tel.BuildTrafficTotals(),
		Throughput:      tp,
		Nodes:           nodes,
		ActiveExitID:    activeID,
		ActiveExitName:  activeName,
		HealthyStandbys: standbys,
		OnlineDevices:   online,
		TotalDevices:    len(devs),
		ControlledCount: controlled,
		TopDevices:      top,
		APs:             s.tel.APs(),
		RecentEvents:    evts,
		UnreadAlerts:    unread,
		UpdatesAvail:    updCount,
		Capabilities:    caps,
		CollectedAt:     time.Now().UTC(),
	})
}

func (s *Server) handleThroughput(w http.ResponseWriter, r *http.Request) {
	rng := r.URL.Query().Get("range")
	if s.demo != nil {
		writeJSON(w, 200, map[string]any{"range": rng, "points": s.demo.Throughput(rng), "demo_mode": true})
		return
	}
	dur := 15 * time.Minute
	switch rng {
	case "1h":
		dur = time.Hour
	case "24h":
		dur = 24 * time.Hour
	case "7d":
		dur = 7 * 24 * time.Hour
	case "30d":
		dur = 30 * 24 * time.Hour
	}
	pts, err := s.st.ListThroughput(time.Now().UTC().Add(-dur), 500)
	if err != nil {
		writeErr(w, 500, "db_error", err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"range": rng, "points": pts})
}

func (s *Server) handleSSE(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeErr(w, 500, "sse_unsupported", "Streaming unsupported")
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")

	ch, unsub := s.hub.Subscribe()
	defer unsub()

	_, _ = fmt.Fprintf(w, "event: ready\ndata: {\"demo_mode\":%v}\n\n", s.cfg.Demo)
	flusher.Flush()

	heartbeat := time.NewTicker(15 * time.Second)
	defer heartbeat.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case msg := <-ch:
			_, _ = w.Write(msg)
			flusher.Flush()
		case <-heartbeat.C:
			if s.demo != nil {
				ov := s.demo.Overview()
				b, _ := json.Marshal(map[string]any{
					"ts":         ov.CollectedAt,
					"cpu_pct":    ov.Gateway.CPUPercent.Value,
					"wan_rx_bps": ov.Gateway.WANRxBps.Value,
					"wan_tx_bps": ov.Gateway.WANTxBps.Value,
					"health":     ov.Gateway.Health.Score,
				})
				_, _ = fmt.Fprintf(w, "event: tick\ndata: %s\n\n", b)
			} else {
				_, _ = fmt.Fprintf(w, ": ping\n\n")
			}
			flusher.Flush()
		}
	}
}

// --- Topology ---

func (s *Server) handleGetTopology(w http.ResponseWriter, _ *http.Request) {
	if s.demo != nil {
		writeJSON(w, 200, s.demo.Topology())
		return
	}
	g, err := s.tel.BuildTopology()
	if err != nil {
		writeErr(w, 500, "db_error", err.Error())
		return
	}
	writeJSON(w, 200, g)
}

func (s *Server) handleSaveTopologyLayout(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Positions map[string][2]float64 `json:"positions"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, 400, "bad_request", err.Error())
		return
	}
	if s.demo != nil {
		s.demo.SaveLayout(req.Positions)
		writeJSON(w, 200, map[string]bool{"ok": true})
		return
	}
	for k, pos := range req.Positions {
		x, y := pos[0], pos[1]
		_ = s.st.UpsertTopologyOverride(store.TopologyOverride{
			EntityKey: k, Kind: "node", Origin: "user_confirmed", X: &x, Y: &y,
		})
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) handleConfirmEdge(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Source string `json:"source"`
		Target string `json:"target"`
		Origin string `json:"origin"` // user_confirmed | planned
		Medium string `json:"medium"`
		Label  string `json:"label"`
	}
	if err := decodeJSON(r, &req); err != nil || req.Source == "" || req.Target == "" {
		writeErr(w, 400, "bad_request", "source and target required")
		return
	}
	if req.Origin != "planned" {
		req.Origin = "user_confirmed"
	}
	edgeID := fmt.Sprintf("custom:%s->%s", req.Source, req.Target)
	if s.demo != nil {
		s.demo.AddEdge(model.TopoEdge{
			ID: edgeID, Source: req.Source, Target: req.Target, Origin: req.Origin,
			Medium: req.Medium, Label: req.Label, Status: req.Origin, ProvenanceNote: "Manually added (" + req.Origin + ")",
		})
		writeJSON(w, 201, map[string]string{"id": edgeID})
		return
	}
	meta, _ := json.Marshal(map[string]string{"target": req.Target, "medium": req.Medium, "label": req.Label})
	_ = s.st.UpsertTopologyOverride(store.TopologyOverride{
		EntityKey: edgeID, Kind: "edge", Origin: req.Origin, ParentKey: req.Source, MetaJSON: string(meta),
	})
	writeJSON(w, 201, map[string]string{"id": edgeID})
}

func (s *Server) handleDeleteTopoOverride(w http.ResponseWriter, r *http.Request) {
	key := r.PathValue("key")
	if s.demo != nil {
		s.demo.DeleteEdge(key)
		writeJSON(w, 200, map[string]bool{"ok": true})
		return
	}
	_ = s.st.DeleteTopologyOverride(key)
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) handleGetFloorplan(w http.ResponseWriter, _ *http.Request) {
	var fp any
	found, _ := s.st.GetSetting("floorplan_json", &fp)
	writeJSON(w, 200, map[string]any{"configured": found && fp != nil, "floorplan": fp})
}

func (s *Server) handlePutFloorplan(w http.ResponseWriter, r *http.Request) {
	var fp any
	if err := decodeJSON(r, &fp); err != nil {
		writeErr(w, 400, "bad_request", err.Error())
		return
	}
	if err := s.st.SetSetting("floorplan_json", fp); err != nil {
		writeErr(w, 500, "db_error", err.Error())
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) handleDeleteFloorplan(w http.ResponseWriter, _ *http.Request) {
	if err := s.st.SetSetting("floorplan_json", nil); err != nil {
		writeErr(w, 500, "db_error", err.Error())
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

// --- Devices & Wireless ---

func (s *Server) handleListDevices(w http.ResponseWriter, _ *http.Request) {
	if s.demo != nil {
		writeJSON(w, 200, map[string]any{"devices": s.demo.Devices(), "demo_mode": true})
		return
	}
	devs, err := s.tel.BuildDevices()
	if err != nil {
		writeErr(w, 500, "db_error", err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"devices": devs})
}

func (s *Server) handlePatchDevice(w http.ResponseWriter, r *http.Request) {
	mac := r.PathValue("mac")
	var req struct {
		Alias     string `json:"alias"`
		GroupName string `json:"group_name"`
		Notes     string `json:"notes"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, 400, "bad_request", err.Error())
		return
	}
	if s.demo != nil {
		if !s.demo.UpdateDeviceProfile(mac, req.Alias, req.GroupName, req.Notes) {
			writeErr(w, 404, "not_found", "device not found")
			return
		}
		writeJSON(w, 200, map[string]bool{"ok": true})
		return
	}
	if err := s.st.UpdateDeviceProfile(mac, req.Alias, req.GroupName, req.Notes); err != nil {
		writeErr(w, 500, "db_error", err.Error())
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) handleDeviceControl(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFromContext(r.Context())
	mac := strings.ToLower(r.PathValue("mac"))
	var req struct {
		Paused        bool    `json:"paused"`
		DownLimitMbps float64 `json:"down_limit_mbps"`
		UpLimitMbps   float64 `json:"up_limit_mbps"`
		ScheduleJSON  string  `json:"schedule_json"`
		DailyQuotaMB  int64   `json:"daily_quota_mb"`
		Confirm       bool    `json:"confirm"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, 400, "bad_request", err.Error())
		return
	}
	if !req.Confirm {
		writeErr(w, 400, "confirmation_required", "Explicit confirmation required before applying device controls")
		return
	}
	ctrl := model.DeviceControlPolicy{
		MAC: mac, Paused: req.Paused, DownLimitMbps: req.DownLimitMbps, UpLimitMbps: req.UpLimitMbps,
		ScheduleJSON: req.ScheduleJSON, DailyQuotaMB: req.DailyQuotaMB,
	}
	if s.demo != nil {
		updated, ok := s.demo.UpdateDeviceControl(mac, ctrl, p.Username)
		if !ok {
			writeErr(w, 404, "not_found", "device not found")
			return
		}
		writeJSON(w, 200, map[string]any{"control": updated})
		return
	}
	caps := s.tel.Capabilities()
	if req.Paused {
		if ci, ok := caps.Capabilities[model.CapDevicePause]; !ok || !ci.Supported {
			ctrl.EnforcedState = "unsupported"
			ctrl.EnforcedReason = ci.Reason
			_ = s.st.UpsertDeviceControl(ctrl)
			writeErr(w, 409, "capability_unsupported", ci.Reason)
			return
		}
	}
	if req.DownLimitMbps > 0 || req.UpLimitMbps > 0 {
		if ci, ok := caps.Capabilities[model.CapDeviceRateLimit]; !ok || !ci.Supported {
			ctrl.EnforcedState = "unsupported"
			ctrl.EnforcedReason = ci.Reason
			_ = s.st.UpsertDeviceControl(ctrl)
			writeErr(w, 409, "capability_unsupported", ci.Reason)
			return
		}
	}
	// Protect gateway/AP MACs from lockout
	var protectMACs []string
	for _, ifc := range caps.DetectedInterfaces {
		if ifc.MAC != "" {
			protectMACs = append(protectMACs, ifc.MAC)
		}
	}
	enforced, reason, err := s.tel.Gateway().ApplyDeviceControl(r.Context(), ctrl, []string{auth.ClientIP(r)}, protectMACs)
	ctrl.EnforcedState = enforced
	ctrl.EnforcedReason = reason
	_ = s.st.UpsertDeviceControl(ctrl)
	if err == nil {
		s.tel.RecordEnforcedPause(mac, ctrl.Paused)
	}
	_, _ = s.st.AppendEvent(model.TimelineEvent{
		Category: "policy", Severity: map[bool]string{true: "error", false: "info"}[err != nil],
		Actor: p.Username, DeviceMAC: mac, Title: "Device control updated",
		Summary: fmt.Sprintf("paused=%v down=%.1fMbps state=%s (%s)", ctrl.Paused, ctrl.DownLimitMbps, enforced, reason), Source: "gateway-adapter",
	})
	if err != nil {
		writeErr(w, 409, "enforcement_failed", reason)
		return
	}
	writeJSON(w, 200, map[string]any{"control": ctrl})
}

func (s *Server) handleListAPs(w http.ResponseWriter, _ *http.Request) {
	if s.demo != nil {
		writeJSON(w, 200, map[string]any{"aps": s.demo.APs(), "demo_mode": true})
		return
	}
	writeJSON(w, 200, map[string]any{"aps": s.tel.APs()})
}

func (s *Server) handleUpsertAP(w http.ResponseWriter, r *http.Request) {
	var cfg store.APConfig
	if err := decodeJSON(r, &cfg); err != nil || cfg.Name == "" || cfg.Host == "" {
		writeErr(w, 400, "bad_request", "name and host required")
		return
	}
	if cfg.ID == "" {
		b := make([]byte, 4)
		_, _ = rand.Read(b)
		cfg.ID = "ap-" + hex.EncodeToString(b)
	}
	if cfg.AdapterType == "" {
		cfg.AdapterType = "generic_readonly"
	}
	cfg.Enabled = true
	if s.demo != nil {
		apInfo := s.demo.UpsertAP(model.AccessPointInfo{
			ID: cfg.ID, Name: cfg.Name, AdapterType: cfg.AdapterType, Host: cfg.Host,
		})
		writeJSON(w, 201, map[string]any{"ap": apInfo})
		return
	}
	if err := s.st.UpsertAPConfig(cfg); err != nil {
		writeErr(w, 500, "db_error", err.Error())
		return
	}
	writeJSON(w, 201, map[string]any{"ap": cfg})
}

func (s *Server) handleDeleteAP(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if s.demo != nil {
		s.demo.DeleteAP(id)
		writeJSON(w, 200, map[string]bool{"ok": true})
		return
	}
	if err := s.st.DeleteAPConfig(id); err != nil {
		writeErr(w, 500, "db_error", err.Error())
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

// --- Nodes & VPS Fleet ---

func (s *Server) handleListNodes(w http.ResponseWriter, _ *http.Request) {
	if s.demo != nil {
		writeJSON(w, 200, map[string]any{"nodes": s.demo.NodeViews(), "demo_mode": true})
		return
	}
	views, err := s.tel.BuildNodeViews()
	if err != nil {
		writeErr(w, 500, "db_error", err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"nodes": views})
}

func (s *Server) handleCreateNode(w http.ResponseWriter, r *http.Request) {
	var req struct {
		model.NodeRecord
		AgentToken string `json:"agent_token"`
	}
	if err := decodeJSON(r, &req); err != nil || req.Name == "" || req.Host == "" {
		writeErr(w, 400, "bad_request", "name and host are required")
		return
	}
	if s.demo != nil {
		created := s.demo.AddNode(req.NodeRecord)
		writeJSON(w, 201, map[string]any{"node": created})
		return
	}
	if req.ID == "" {
		b := make([]byte, 4)
		_, _ = rand.Read(b)
		req.ID = "node-" + hex.EncodeToString(b)
	}
	req.Enabled = true
	if req.Port <= 0 {
		req.Port = 15300
	}
	tokHash := ""
	if req.AgentToken != "" {
		tokHash = auth.HashToken(req.AgentToken)
		req.HasAgentToken = true
	}
	if err := s.st.UpsertNode(req.NodeRecord, tokHash, req.AgentToken); err != nil {
		writeErr(w, 500, "db_error", err.Error())
		return
	}
	p, _ := auth.PrincipalFromContext(r.Context())
	_, _ = s.st.AppendEvent(model.TimelineEvent{
		Category: "system", Severity: "info", Actor: p.Username, NodeID: req.ID,
		Title: "Added remote node " + req.Name, Summary: fmt.Sprintf("%s:%d (%s)", req.Host, req.Port, req.Region), Source: "api",
	})
	writeJSON(w, 201, map[string]any{"node": req.NodeRecord})
}

func (s *Server) handleUpdateNode(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req struct {
		Name          string `json:"name"`
		Region        string `json:"region"`
		Host          string `json:"host"`
		Port          int    `json:"port"`
		Protocol      string `json:"protocol"`
		IPv6Primary   *bool  `json:"ipv6_primary"`
		SharedIPv4    *bool  `json:"shared_ipv4"`
		Pinned        *bool  `json:"pinned"`
		AgentEndpoint string `json:"agent_endpoint"`
		AgentToken    string `json:"agent_token"`
		Notes         string `json:"notes"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, 400, "bad_request", err.Error())
		return
	}
	if s.demo != nil {
		patch := model.NodeRecord{
			Name: req.Name, Region: req.Region, Host: req.Host, Port: req.Port,
			Protocol: req.Protocol, AgentEndpoint: req.AgentEndpoint, Notes: req.Notes,
			HasAgentToken: req.AgentToken != "",
		}
		if req.IPv6Primary != nil {
			patch.IPv6Primary = *req.IPv6Primary
		}
		if req.SharedIPv4 != nil {
			patch.SharedIPv4 = *req.SharedIPv4
		}
		if req.Pinned != nil {
			patch.Pinned = *req.Pinned
		}
		updated, ok := s.demo.UpdateNode(id, patch)
		if !ok {
			writeErr(w, 404, "not_found", "node not found")
			return
		}
		writeJSON(w, 200, map[string]any{"node": updated})
		return
	}
	existing, found, err := s.st.GetNode(id)
	if err != nil || !found {
		writeErr(w, 404, "not_found", "node not found")
		return
	}
	if req.Name != "" {
		existing.Name = req.Name
	}
	if req.Region != "" {
		existing.Region = req.Region
	}
	if req.Host != "" {
		existing.Host = req.Host
	}
	if req.Port > 0 {
		existing.Port = req.Port
	}
	if req.Protocol != "" {
		existing.Protocol = req.Protocol
	}
	if req.IPv6Primary != nil {
		existing.IPv6Primary = *req.IPv6Primary
	}
	if req.SharedIPv4 != nil {
		existing.SharedIPv4 = *req.SharedIPv4
	}
	if req.Pinned != nil {
		existing.Pinned = *req.Pinned
	}
	if req.AgentEndpoint != "" {
		existing.AgentEndpoint = req.AgentEndpoint
	}
	if req.Notes != "" {
		existing.Notes = req.Notes
	}
	tokHash := ""
	if req.AgentToken != "" {
		tokHash = auth.HashToken(req.AgentToken)
		existing.HasAgentToken = true
	}
	if err := s.st.UpsertNode(existing, tokHash, req.AgentToken); err != nil {
		writeErr(w, 500, "db_error", err.Error())
		return
	}
	p, _ := auth.PrincipalFromContext(r.Context())
	_, _ = s.st.AppendEvent(model.TimelineEvent{
		Category: "system", Severity: "info", Actor: p.Username, NodeID: id,
		Title: "Updated remote node " + existing.Name, Summary: fmt.Sprintf("%s:%d (%s)", existing.Host, existing.Port, existing.Region), Source: "api",
	})
	writeJSON(w, 200, map[string]any{"node": existing})
}

func (s *Server) handleDeleteNode(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if s.demo != nil {
		if !s.demo.DeleteNode(id) {
			writeErr(w, 404, "not_found", "node not found")
			return
		}
		writeJSON(w, 200, map[string]bool{"ok": true})
		return
	}
	if err := s.st.DeleteNode(id); err != nil {
		writeErr(w, 500, "db_error", err.Error())
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) handleNodeHistory(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	rng := r.URL.Query().Get("range")
	if s.demo != nil {
		writeJSON(w, 200, map[string]any{"node_id": id, "range": rng, "points": s.demo.NodeHistory(id, rng), "demo_mode": true})
		return
	}
	dur := 24 * time.Hour
	if rng == "7d" {
		dur = 7 * 24 * time.Hour
	} else if rng == "30d" {
		dur = 30 * 24 * time.Hour
	}
	pts, err := s.st.ListNodeHistory(id, time.Now().UTC().Add(-dur), r.URL.Query().Get("source_kind"), 500)
	if err != nil {
		writeErr(w, 500, "db_error", err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"node_id": id, "range": rng, "points": pts})
}

func (s *Server) handleNodeLedger(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if s.demo != nil {
		for _, v := range s.demo.NodeViews() {
			if v.Node.ID == id {
				writeJSON(w, 200, map[string]any{"node_id": id, "ledger": v.Ledger, "demo_mode": true})
				return
			}
		}
		writeErr(w, 404, "not_found", "node not found")
		return
	}
	ledger, err := s.st.GetNodeTrafficLedger(id, time.Now().UTC())
	if err != nil {
		writeErr(w, 500, "db_error", err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"node_id": id, "ledger": ledger})
}

func (s *Server) handleActivateNode(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFromContext(r.Context())
	id := r.PathValue("id")
	var req struct {
		Confirm bool `json:"confirm"`
	}
	_ = decodeJSON(r, &req)
	if !req.Confirm {
		writeErr(w, 400, "confirmation_required", "Explicit confirmation required before switching active exit")
		return
	}
	if s.demo != nil {
		dec, err := s.demo.SwitchExit(id, p.Username, "manual")
		if err != nil {
			writeErr(w, 404, "not_found", err.Error())
			return
		}
		writeJSON(w, 200, map[string]any{"decision": dec})
		return
	}
	target, found, err := s.st.GetNode(id)
	if err != nil || !found {
		writeErr(w, 404, "not_found", "node not found")
		return
	}
	proto := s.tel.Protocol()
	if proto == nil {
		writeErr(w, 409, "adapter_unbound", "No protocol adapter control plane is configured; cannot execute live exit switch")
		return
	}
	if y, ok := proto.(*protocol.YamabikoAdapter); ok && !y.Configured() {
		writeErr(w, 409, "adapter_unbound", "Yamabiko control socket is not configured; cannot execute live exit switch")
		return
	}
	verifiedActive, oldNote, swErr := proto.SwitchExit(r.Context(), target.Name)
	dec := model.FailoverDecision{
		ID: failover.NewDecisionID(), CreatedAt: time.Now().UTC(), TriggerType: "manual",
		ToNodeID: target.ID, ToNodeName: target.Name,
		Reason:          fmt.Sprintf("Operator %s requested exit switch to %s via %s", p.Username, target.Name, proto.Name()),
		NewConnVerified: swErr == nil && verifiedActive == target.Name,
		OldConnNote:     oldNote,
		Outcome:         map[bool]string{true: "failed", false: "switched"}[swErr != nil],
	}
	if swErr != nil {
		dec.RecommendedAction = "Inspect protocol control plane and target reachability: " + config.RedactError(swErr)
		_ = s.st.InsertFailoverDecision(dec)
		writeErr(w, 502, "switch_failed", swErr.Error())
		return
	}
	_ = s.st.SetActiveNode(target.ID)
	s.tel.SetLastSwitchAt(time.Now().UTC())
	_ = s.st.InsertFailoverDecision(dec)
	_, _ = s.st.AppendEvent(model.TimelineEvent{
		Category: "failover", Severity: "info", Actor: p.Username, NodeID: target.ID,
		Title: "Active exit switched to " + target.Name, Summary: oldNote, Source: proto.Name() + "-control",
	})
	writeJSON(w, 200, map[string]any{"decision": dec})
}

func (s *Server) handleImportYamabiko(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Format      string `json:"format"`       // yamabiko | wireguard | mihomo | sing-box
		Content     string `json:"content"`      // generic payload
		TOMLContent string `json:"toml_content"` // backward-compatible field
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, 400, "bad_request", err.Error())
		return
	}
	raw := req.Content
	if strings.TrimSpace(raw) == "" {
		raw = req.TOMLContent
	}
	if strings.TrimSpace(raw) == "" {
		writeErr(w, 400, "bad_request", "content (or toml_content) is required")
		return
	}
	fmtName := strings.ToLower(strings.TrimSpace(req.Format))
	if fmtName == "" {
		fmtName = "yamabiko"
	}
	var (
		parsed []adapter.ParsedNodeConfig
		err    error
	)
	switch fmtName {
	case "yamabiko", "yamabiko-tsubasa":
		parsed, err = protocol.ParseYamabikoTOML(raw)
	case "wireguard", "wg":
		parsed, err = protocol.ParseWGConfig(raw)
	case "mihomo", "clash":
		parsed, err = protocol.ParseMihomoYAML(raw)
	case "sing-box", "singbox":
		parsed, err = protocol.ParseSingBoxJSON(raw)
	default:
		writeErr(w, 400, "unsupported_format", "format must be yamabiko, wireguard, mihomo, or sing-box")
		return
	}
	if err != nil {
		writeErr(w, 400, "parse_error", config.RedactError(err))
		return
	}
	imported := []model.NodeRecord{}
	for _, pc := range parsed {
		if s.demo != nil {
			imported = append(imported, s.demo.AddNode(model.NodeRecord{
				Name: pc.Name, Host: pc.Host, Port: pc.Port, Protocol: pc.Protocol, IPv6Primary: pc.IPv6Primary,
			}))
			continue
		}
		b := make([]byte, 4)
		_, _ = rand.Read(b)
		n := model.NodeRecord{
			ID: "node-" + hex.EncodeToString(b), Name: pc.Name, Host: pc.Host, Port: pc.Port,
			Protocol: pc.Protocol, IPv6Primary: pc.IPv6Primary, Enabled: true, Role: "standby",
		}
		if err := s.st.UpsertNode(n, "", ""); err == nil {
			imported = append(imported, n)
		}
	}
	writeJSON(w, 201, map[string]any{"format": fmtName, "imported_count": len(imported), "nodes": imported})
}

func (s *Server) handlePairingToken(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFromContext(r.Context())
	var req struct {
		Label string `json:"label"`
	}
	_ = decodeJSON(r, &req)
	raw := make([]byte, 24)
	_, _ = rand.Read(raw)
	token := "llp_" + hex.EncodeToString(raw)
	idb := make([]byte, 6)
	_, _ = rand.Read(idb)
	id := "pair-" + hex.EncodeToString(idb)
	exp := time.Now().UTC().Add(30 * time.Minute)
	_ = s.st.CreatePairingToken(id, auth.HashToken(token), req.Label, p.Username, exp)
	writeJSON(w, 201, map[string]any{
		"id": id, "token": token, "expires_at": exp,
		"note": "Copy this one-time token into linklab-agent configuration on your VPS. It is never stored in plaintext or logs.",
	})
}

// --- Failover & Diagnostics ---

func (s *Server) failoverConfig() model.FailoverConfig {
	cfg := failover.DefaultConfig()
	_, _ = s.st.GetSetting("failover_config", &cfg)
	return cfg
}

func (s *Server) handleGetFailover(w http.ResponseWriter, _ *http.Request) {
	if s.demo != nil {
		cfg, ev, decs := s.demo.FailoverState()
		writeJSON(w, 200, map[string]any{"config": cfg, "evaluation": ev, "decisions": decs, "demo_mode": true})
		return
	}
	cfg := s.failoverConfig()
	views, _ := s.tel.BuildNodeViews()
	ev := failover.Evaluate(cfg, views, s.tel.LastSwitchAt(), time.Now().UTC())
	decs, _ := s.st.ListFailoverDecisions(50)
	writeJSON(w, 200, map[string]any{"config": cfg, "evaluation": ev, "decisions": decs})
}

func (s *Server) handlePutFailoverConfig(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFromContext(r.Context())
	var cfg model.FailoverConfig
	if err := decodeJSON(r, &cfg); err != nil {
		writeErr(w, 400, "bad_request", err.Error())
		return
	}
	if cfg.Mode != "auto" && cfg.Mode != "manual" {
		writeErr(w, 400, "invalid_mode", "mode must be manual or auto")
		return
	}
	if s.demo != nil {
		writeJSON(w, 200, map[string]any{"config": s.demo.SetFailoverConfig(cfg, p.Username)})
		return
	}
	if err := s.st.SetSetting("failover_config", cfg); err != nil {
		writeErr(w, 500, "db_error", err.Error())
		return
	}
	_, _ = s.st.AppendEvent(model.TimelineEvent{
		Category: "failover", Severity: "info", Actor: p.Username,
		Title: "Updated failover policy", Summary: fmt.Sprintf("mode=%s hysteresis=%d cooldown=%ds", cfg.Mode, cfg.HysteresisMargin, cfg.CooldownSeconds), Source: "api",
	})
	writeJSON(w, 200, map[string]any{"config": cfg})
}

func (s *Server) handleEvaluateFailover(w http.ResponseWriter, _ *http.Request) {
	if s.demo != nil {
		_, ev, _ := s.demo.FailoverState()
		writeJSON(w, 200, ev)
		return
	}
	views, _ := s.tel.BuildNodeViews()
	writeJSON(w, 200, failover.Evaluate(s.failoverConfig(), views, s.tel.LastSwitchAt(), time.Now().UTC()))
}

func (s *Server) handleListDecisions(w http.ResponseWriter, _ *http.Request) {
	if s.demo != nil {
		_, _, decs := s.demo.FailoverState()
		writeJSON(w, 200, map[string]any{"decisions": decs})
		return
	}
	decs, err := s.st.ListFailoverDecisions(100)
	if err != nil {
		writeErr(w, 500, "db_error", err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"decisions": decs})
}

func (s *Server) handleRunDiagnostics(w http.ResponseWriter, r *http.Request) {
	if s.demo != nil {
		ms := func(v float64) *float64 { return &v }
		writeJSON(w, 200, model.DiagnosticReport{
			RunAt: time.Now().UTC(), Overall: "pass", Simulated: true,
			Checks: []model.DiagnosticCheck{
				{Key: "dns_resolve", Label: "DNS Resolver (A/AAAA)", Status: "pass", Summary: "Resolved test records in 14.2 ms", LatencyMs: ms(14.2), Source: "demo:simulated"},
				{Key: "ipv4_egress", Label: "IPv4 Egress Authenticity", Status: "pass", Summary: "Confirmed active exit 203.0.113.11 (chi-01)", LatencyMs: ms(142.1), Source: "demo:simulated"},
				{Key: "ipv6_stack", Label: "IPv6 Dual-Stack Path", Status: "pass", Summary: "Global prefix 2001:db8:10::/60 reaches fra-v6 cleanly", LatencyMs: ms(194.8), Source: "demo:simulated"},
				{Key: "udp_tunnel", Label: "UDP / Streams Transport", Status: "pass", Summary: "Tsubasa exit accepts TCP streams (FEC active)", LatencyMs: ms(138.4), Source: "demo:simulated"},
			},
		})
		return
	}
	ps := s.tel.ProtocolStatus()
	report := diagnostics.RunHostDiagnosticsWithEgress(r.Context(), s.tel.Capabilities(), ps.Active, ps.Reachable, s.cfg.EgressCheckURL)
	writeJSON(w, 200, report)
}

func (s *Server) handleListSpeedtests(w http.ResponseWriter, _ *http.Request) {
	if s.demo != nil {
		writeJSON(w, 200, map[string]any{"results": s.demo.Speedtests(), "demo_mode": true})
		return
	}
	res, err := s.st.ListSpeedtests(50)
	if err != nil {
		writeErr(w, 500, "db_error", err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"results": res})
}

func (s *Server) handleRunSpeedtest(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Mode         string `json:"mode"` // lan | wan | exit
		TargetNodeID string `json:"target_node_id"`
	}
	_ = decodeJSON(r, &req)
	if req.Mode == "" {
		req.Mode = "lan"
	}
	if s.demo != nil {
		writeJSON(w, 200, map[string]any{"result": s.demo.RunSpeedtest(req.Mode, req.TargetNodeID)})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	testKey := "active"
	s.mu.Lock()
	s.runningTests[testKey] = cancel
	s.mu.Unlock()
	defer func() {
		cancel()
		s.mu.Lock()
		delete(s.runningTests, testKey)
		s.mu.Unlock()
	}()
	res := diagnostics.RunLocalThroughputBenchmark(ctx, req.Mode, "Local Host Loopback")
	_ = s.st.UpsertSpeedtest(res)
	writeJSON(w, 200, map[string]any{"result": res})
}

func (s *Server) handleCancelSpeedtest(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	s.mu.Lock()
	cancel, ok := s.runningTests[id]
	if !ok {
		cancel, ok = s.runningTests["active"]
		id = "active"
	}
	if ok {
		cancel()
		delete(s.runningTests, id)
	}
	s.mu.Unlock()
	writeJSON(w, 200, map[string]bool{"cancelled": ok})
}

// --- Policies ---

func (s *Server) handleGetPolicies(w http.ResponseWriter, _ *http.Request) {
	if s.demo != nil {
		act, dr := s.demo.Policies()
		prev := policy.Analyze(act, dr, s.demo.Capabilities())
		writeJSON(w, 200, map[string]any{"active": act, "drafts": dr, "preview": prev, "demo_mode": true})
		return
	}
	act, _ := s.st.ListPolicies("active")
	dr, _ := s.st.ListPolicies("draft")
	prev := policy.Analyze(act, dr, s.tel.Capabilities())
	writeJSON(w, 200, map[string]any{"active": act, "drafts": dr, "preview": prev})
}

func (s *Server) handleSavePolicyDraft(w http.ResponseWriter, r *http.Request) {
	var rule model.PolicyRule
	if err := decodeJSON(r, &rule); err != nil || rule.Name == "" || rule.Kind == "" {
		writeErr(w, 400, "bad_request", "kind and name required")
		return
	}
	if s.demo != nil {
		s.demo.SaveDraft(rule)
		writeJSON(w, 201, map[string]bool{"ok": true})
		return
	}
	if rule.ID == "" {
		b := make([]byte, 4)
		_, _ = rand.Read(b)
		rule.ID = "pol-" + hex.EncodeToString(b)
	}
	rule.Status = "draft"
	if err := s.st.UpsertPolicy(rule); err != nil {
		writeErr(w, 500, "db_error", err.Error())
		return
	}
	writeJSON(w, 201, map[string]any{"draft": rule})
}

func (s *Server) handlePreviewPolicies(w http.ResponseWriter, _ *http.Request) {
	if s.demo != nil {
		act, dr := s.demo.Policies()
		writeJSON(w, 200, policy.Analyze(act, dr, s.demo.Capabilities()))
		return
	}
	prev, err := s.polEng.Preview(s.tel.Capabilities())
	if err != nil {
		writeErr(w, 500, "db_error", err.Error())
		return
	}
	writeJSON(w, 200, prev)
}

func (s *Server) handleCommitPolicies(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFromContext(r.Context())
	var req struct {
		Confirm bool `json:"confirm"`
	}
	_ = decodeJSON(r, &req)
	if !req.Confirm {
		writeErr(w, 400, "confirmation_required", "Explicit confirmation required before committing policy changes")
		return
	}
	if s.demo != nil {
		s.demo.CommitDrafts(p.Username)
		writeJSON(w, 200, map[string]bool{"ok": true})
		return
	}
	prev, err := s.polEng.ApplyDrafts(s.tel.Capabilities(), p.Username, true, s.bkpMgr.CreateSnapshot)
	if err != nil {
		writeErr(w, 409, "policy_commit_failed", err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"preview": prev})
}

func (s *Server) handleDiscardPolicies(w http.ResponseWriter, _ *http.Request) {
	if s.demo != nil {
		s.demo.DiscardDrafts()
	} else {
		_ = s.st.ClearDraftPolicies()
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

// --- Events / Timeline / Audit ---

func parseSinceParam(raw string) time.Time {
	now := time.Now().UTC()
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "1h":
		return now.Add(-time.Hour)
	case "24h":
		return now.Add(-24 * time.Hour)
	case "7d":
		return now.AddDate(0, 0, -7)
	case "30d":
		return now.AddDate(0, 0, -30)
	case "":
		return time.Time{}
	default:
		if t, err := time.Parse(time.RFC3339, raw); err == nil {
			return t.UTC()
		}
		return time.Time{}
	}
}

func (s *Server) handleListEvents(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	since := parseSinceParam(q.Get("since"))
	if s.demo != nil {
		evts := s.demo.Events(q.Get("category"), q.Get("severity"), q.Get("device"), q.Get("node"), q.Get("q"), since)
		writeJSON(w, 200, map[string]any{"events": evts, "total": len(evts), "demo_mode": true})
		return
	}
	limit, _ := strconv.Atoi(q.Get("limit"))
	offset, _ := strconv.Atoi(q.Get("offset"))
	evts, total, err := s.st.ListEvents(store.EventFilter{
		Category: q.Get("category"), Severity: q.Get("severity"),
		DeviceMAC: q.Get("device"), NodeID: q.Get("node"), Search: q.Get("q"),
		From: since, Limit: limit, Offset: offset,
	})
	if err != nil {
		writeErr(w, 500, "db_error", err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"events": evts, "total": total})
}

func (s *Server) handleAckEvent(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, 400, "invalid_id", "invalid event id")
		return
	}
	if s.demo != nil {
		s.demo.AckEvent(id)
		writeJSON(w, 200, map[string]bool{"ok": true})
		return
	}
	_ = s.st.AckEvent(id)
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) handleExportEvents(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	format := q.Get("format")
	since := parseSinceParam(q.Get("since"))
	var evts []model.TimelineEvent
	if s.demo != nil {
		evts = s.demo.Events(q.Get("category"), q.Get("severity"), q.Get("device"), q.Get("node"), q.Get("q"), since)
	} else {
		evts, _, _ = s.st.ListEvents(store.EventFilter{
			Category: q.Get("category"), Severity: q.Get("severity"),
			DeviceMAC: q.Get("device"), NodeID: q.Get("node"), Search: q.Get("q"),
			From: since, Limit: 500,
		})
	}
	if format == "csv" {
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", `attachment; filename="linklab-events-redacted.csv"`)
		cw := csv.NewWriter(w)
		_ = cw.Write([]string{"id", "timestamp", "category", "severity", "actor", "node_id", "device_mac", "title", "summary", "source"})
		for _, e := range evts {
			_ = cw.Write([]string{
				strconv.FormatInt(e.ID, 10), e.Timestamp.Format(time.RFC3339), e.Category, e.Severity,
				e.Actor, e.NodeID, e.DeviceMAC, config.RedactString(e.Title), config.RedactString(e.Summary), e.Source,
			})
		}
		cw.Flush()
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="linklab-events-redacted.json"`)
	_ = json.NewEncoder(w).Encode(evts)
}

// --- Updates & Remote Ops ---

func (s *Server) handleUpdateStatus(w http.ResponseWriter, _ *http.Request) {
	if s.demo != nil {
		writeJSON(w, 200, map[string]any{"components": s.demo.UpdateComponents(), "auto_install": false, "demo_mode": true})
		return
	}
	s.mu.Lock()
	cached := s.cachedUpdates
	s.mu.Unlock()
	if len(cached) == 0 {
		tVer := ""
		if nodes, err := s.st.ListNodes(); err == nil {
			for _, n := range nodes {
				if n.Version != "" {
					tVer = n.Version
					break
				}
			}
		}
		cached = []model.ComponentUpdateInfo{
			{Component: "linklab", Repo: updater.ComponentRepo("linklab"), CurrentVersion: AppVersion, LatestVersion: AppVersion, ProtocolGenOK: true, AutoInstall: false},
			{Component: "yamabiko", Repo: updater.ComponentRepo("yamabiko"), CurrentVersion: s.tel.ProtocolStatus().Version, ProtocolGenOK: true, AutoInstall: false},
			{Component: "tsubasa", Repo: updater.ComponentRepo("tsubasa"), CurrentVersion: tVer, ProtocolGenOK: true, AutoInstall: false},
		}
	}
	writeJSON(w, 200, map[string]any{"components": cached, "auto_install": false})
}

func (s *Server) handleCheckUpdates(w http.ResponseWriter, r *http.Request) {
	if s.demo != nil {
		writeJSON(w, 200, map[string]any{"components": s.demo.UpdateComponents(), "auto_install": false, "demo_mode": true})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	yVer := s.tel.ProtocolStatus().Version
	tVer := ""
	if nodes, err := s.st.ListNodes(); err == nil {
		for _, n := range nodes {
			if n.Version != "" {
				tVer = n.Version
				break
			}
		}
	}
	res := []model.ComponentUpdateInfo{
		s.updChecker.CheckComponent(ctx, "linklab", AppVersion),
		s.updChecker.CheckComponent(ctx, "yamabiko", yVer),
		s.updChecker.CheckComponent(ctx, "tsubasa", tVer),
	}
	s.mu.Lock()
	s.cachedUpdates = res
	s.mu.Unlock()
	writeJSON(w, 200, map[string]any{"components": res, "auto_install": false})
}

func (s *Server) handleExecuteUpdate(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFromContext(r.Context())
	var req struct {
		TargetScope    string `json:"target_scope"` // gateway | node | fleet
		Component      string `json:"component"`    // yamabiko | tsubasa
		TargetVersion  string `json:"target_version"`
		NodeID         string `json:"node_id"`
		IdempotencyKey string `json:"idempotency_key"`
		Confirm        bool   `json:"confirm"`
		SimulateFail   bool   `json:"simulate_fail"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, 400, "bad_request", err.Error())
		return
	}
	if !req.Confirm {
		writeErr(w, 400, "confirmation_required", "Explicit confirmation required before installing any update")
		return
	}
	if req.IdempotencyKey == "" {
		b := make([]byte, 8)
		_, _ = rand.Read(b)
		req.IdempotencyKey = "idem-" + hex.EncodeToString(b)
	}
	if s.demo != nil {
		job := s.demo.RunUpdate(req.TargetScope, req.Component, req.TargetVersion, req.NodeID, req.IdempotencyKey, p.Username, req.SimulateFail)
		writeJSON(w, 200, map[string]any{"job": job})
		return
	}
	job, dedup, err := s.updOrch.RunFleetUpdate(r.Context(), updater.ExecuteRequest{
		TargetScope: req.TargetScope, Component: req.Component, TargetVersion: req.TargetVersion,
		NodeID: req.NodeID, IdempotencyKey: req.IdempotencyKey, Confirm: true, StartedBy: p.Username,
		ReleaseBaseURL: s.cfg.ReleaseDownloadURL, PubKeyBase64: s.cfg.UpstreamPubKey,
	})
	if err != nil {
		writeErr(w, 409, "update_failed", err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"job": job, "deduplicated": dedup})
}

func (s *Server) handleListUpdateJobs(w http.ResponseWriter, _ *http.Request) {
	if s.demo != nil {
		writeJSON(w, 200, map[string]any{"jobs": s.demo.UpdateJobs(), "demo_mode": true})
		return
	}
	jobs, err := s.st.ListUpdateJobs(50)
	if err != nil {
		writeErr(w, 500, "db_error", err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"jobs": jobs})
}

func (s *Server) handleGetUpdateJob(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if s.demo != nil {
		for _, j := range s.demo.UpdateJobs() {
			if j.ID == id {
				writeJSON(w, 200, map[string]any{"job": j})
				return
			}
		}
		writeErr(w, 404, "not_found", "job not found")
		return
	}
	j, found, err := s.st.GetUpdateJob(id)
	if err != nil || !found {
		writeErr(w, 404, "not_found", "job not found")
		return
	}
	writeJSON(w, 200, map[string]any{"job": j})
}

// --- Backups & Settings ---

func (s *Server) handleListBackups(w http.ResponseWriter, _ *http.Request) {
	if s.demo != nil {
		writeJSON(w, 200, map[string]any{"backups": s.demo.ListBackups(), "demo_mode": true})
		return
	}
	list, err := s.st.ListBackups()
	if err != nil {
		writeErr(w, 500, "db_error", err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"backups": list})
}

func (s *Server) handleCreateBackup(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFromContext(r.Context())
	var req struct {
		Label string `json:"label"`
	}
	_ = decodeJSON(r, &req)
	if req.Label == "" {
		req.Label = "Manual snapshot"
	}
	if s.demo != nil {
		writeJSON(w, 201, map[string]any{"backup": s.demo.CreateBackup(req.Label, p.Username)})
		return
	}
	meta, err := s.bkpMgr.CreateSnapshot("manual", req.Label, p.Username)
	if err != nil {
		writeErr(w, 500, "backup_failed", err.Error())
		return
	}
	writeJSON(w, 201, map[string]any{"backup": meta})
}

func (s *Server) handleDiffBackup(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if s.demo != nil {
		writeJSON(w, 200, map[string]any{"diffs": s.demo.DiffBackup(id)})
		return
	}
	diffs, err := s.bkpMgr.Diff(id)
	if err != nil {
		writeErr(w, 404, "not_found", err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"diffs": diffs})
}

func (s *Server) handleRestoreBackup(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFromContext(r.Context())
	id := r.PathValue("id")
	var req struct {
		Confirm bool `json:"confirm"`
	}
	_ = decodeJSON(r, &req)
	if !req.Confirm {
		writeErr(w, 400, "confirmation_required", "Explicit confirmation required before restoring backup")
		return
	}
	if s.demo != nil {
		if !s.demo.RestoreBackup(id, p.Username) {
			writeErr(w, 404, "not_found", "backup not found")
			return
		}
		writeJSON(w, 200, map[string]bool{"ok": true})
		return
	}
	if err := s.bkpMgr.Restore(id, p.Username, true); err != nil {
		writeErr(w, 409, "restore_failed", err.Error())
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) handleExportBackup(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var meta model.BackupMeta
	var payload string
	var found bool
	if s.demo != nil {
		meta, payload, found = s.demo.GetBackupPayload(id)
	} else {
		meta, payload, found, _ = s.st.GetBackupPayload(id)
	}
	if !found {
		writeErr(w, 404, "not_found", "backup not found")
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s-redacted.json"`, meta.ID))
	_, _ = w.Write([]byte(config.RedactString(payload)))
}

func (s *Server) handleGetSettings(w http.ResponseWriter, _ *http.Request) {
	retention := s.cfg.RetentionDays
	var savedRetention int
	if found, _ := s.st.GetSetting("retention_days", &savedRetention); found && savedRetention > 0 {
		retention = savedRetention
	}
	protoAdapter := "unbound"
	if s.demo != nil {
		protoAdapter = "yamabiko-tsubasa (demo)"
	} else if s.tel.Protocol() != nil {
		protoAdapter = s.tel.Protocol().Name()
	}
	writeJSON(w, 200, map[string]any{
		"version":              AppVersion,
		"demo_mode":            s.cfg.Demo,
		"listen":               s.cfg.Listen,
		"tls_enabled":          s.cfg.TLSEnabled(),
		"allow_public_bind":    s.cfg.AllowPublicBind,
		"retention_days":       retention,
		"protocol_adapter":     protoAdapter,
		"yamabiko_configured":  s.cfg.YamabikoSocket != "",
		"auto_install_updates": false,
	})
}

func (s *Server) handlePutSettings(w http.ResponseWriter, r *http.Request) {
	var req map[string]any
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, 400, "bad_request", err.Error())
		return
	}
	if rdRaw, ok := req["retention_days"]; ok {
		if rdFloat, ok := rdRaw.(float64); ok {
			rd := int(rdFloat)
			if rd < 1 || rd > 3650 {
				writeErr(w, 400, "invalid_input", "retention_days must be between 1 and 3650")
				return
			}
			_ = s.st.SetSetting("retention_days", rd)
		}
	}
	_ = s.st.SetSetting("ui_settings", req)
	writeJSON(w, 200, map[string]bool{"ok": true})
}
