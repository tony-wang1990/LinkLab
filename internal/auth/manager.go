package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/tony-wang1990/LinkLab/internal/model"
	"github.com/tony-wang1990/LinkLab/internal/store"
)

const (
	SessionCookieName = "linklab_session"
	CSRFCookieName    = "linklab_csrf"
	CSRFHeaderName    = "X-CSRF-Token"

	NormalSessionTTL     = 12 * time.Hour
	RememberedSessionTTL = 30 * 24 * time.Hour
)

type Principal struct {
	SessionID      string
	UserID         int64
	Username       string
	Role           string // admin | viewer
	CSRFToken      string
	RememberDevice bool
	ExpiresAt      time.Time
}

type ctxKey struct{}

func PrincipalFromContext(ctx context.Context) (Principal, bool) {
	p, ok := ctx.Value(ctxKey{}).(Principal)
	return p, ok
}

type loginAttempt struct {
	count int
	reset time.Time
}

// Manager provides SQLite-backed sessions, Argon2id user management, RBAC, CSRF,
// and login rate limiting. Sessions persist across browser close and daemon restart.
type Manager struct {
	st        *store.Store
	secureTLS bool
	demoMode  bool
	mu        sync.Mutex
	rateByIP  map[string]*loginAttempt
}

func NewManager(st *store.Store, secureTLS bool) *Manager {
	return &Manager{
		st:        st,
		secureTLS: secureTLS,
		rateByIP:  map[string]*loginAttempt{},
	}
}

func (m *Manager) SetDemoMode(enabled bool) {
	m.demoMode = enabled
}

func randomHex(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func HashToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func (m *Manager) NeedsSetup() (bool, error) {
	var n int
	err := m.st.DB().QueryRow(`SELECT COUNT(*) FROM users`).Scan(&n)
	return n == 0, err
}

func (m *Manager) CreateUser(username, password, role string) (model.UserAccount, error) {
	username = strings.TrimSpace(strings.ToLower(username))
	if username == "" || len(username) > 64 {
		return model.UserAccount{}, errors.New("invalid username")
	}
	if role != "admin" && role != "viewer" {
		return model.UserAccount{}, errors.New("role must be admin or viewer")
	}
	hash, err := HashPassword(password)
	if err != nil {
		return model.UserAccount{}, err
	}
	now := time.Now().UTC()
	ts := now.Format(time.RFC3339Nano)
	res, err := m.st.DB().Exec(
		`INSERT INTO users (username, password_hash, role, disabled, created_at, updated_at) VALUES (?, ?, ?, 0, ?, ?)`,
		username, hash, role, ts, ts,
	)
	if err != nil {
		return model.UserAccount{}, fmt.Errorf("create user: %w", err)
	}
	id, _ := res.LastInsertId()
	return model.UserAccount{
		ID: id, Username: username, Role: role, Disabled: false, CreatedAt: now, UpdatedAt: now,
	}, nil
}

func (m *Manager) ListUsers() ([]model.UserAccount, error) {
	rows, err := m.st.DB().Query(`SELECT id, username, role, disabled, created_at, updated_at FROM users ORDER BY id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.UserAccount{}
	for rows.Next() {
		var u model.UserAccount
		var dis int
		var c, up string
		if err := rows.Scan(&u.ID, &u.Username, &u.Role, &dis, &c, &up); err != nil {
			return nil, err
		}
		u.Disabled = dis != 0
		u.CreatedAt, _ = time.Parse(time.RFC3339Nano, c)
		u.UpdatedAt, _ = time.Parse(time.RFC3339Nano, up)
		out = append(out, u)
	}
	return out, rows.Err()
}

func (m *Manager) UpdateUser(id int64, role *string, disabled *bool, newPassword *string) error {
	if role != nil && *role != "admin" && *role != "viewer" {
		return errors.New("role must be admin or viewer")
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	if role != nil {
		if _, err := m.st.DB().Exec(`UPDATE users SET role=?, updated_at=? WHERE id=?`, *role, now, id); err != nil {
			return err
		}
	}
	if disabled != nil {
		dis := 0
		if *disabled {
			dis = 1
		}
		if _, err := m.st.DB().Exec(`UPDATE users SET disabled=?, updated_at=? WHERE id=?`, dis, now, id); err != nil {
			return err
		}
		if *disabled {
			_, _ = m.st.DB().Exec(`UPDATE sessions SET revoked_at=? WHERE user_id=? AND revoked_at IS NULL`, now, id)
		}
	}
	if newPassword != nil && *newPassword != "" {
		hash, err := HashPassword(*newPassword)
		if err != nil {
			return err
		}
		if _, err := m.st.DB().Exec(`UPDATE users SET password_hash=?, updated_at=? WHERE id=?`, hash, now, id); err != nil {
			return err
		}
		// Revoke existing sessions on password change.
		_, _ = m.st.DB().Exec(`UPDATE sessions SET revoked_at=? WHERE user_id=? AND revoked_at IS NULL`, now, id)
	}
	return nil
}

func (m *Manager) DeleteUser(id int64) error {
	_, err := m.st.DB().Exec(`DELETE FROM users WHERE id=?`, id)
	return err
}

func (m *Manager) CheckRateLimit(ip string) (allowed bool, retryAfterSec int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := time.Now()
	a := m.rateByIP[ip]
	if a == nil || now.After(a.reset) {
		m.rateByIP[ip] = &loginAttempt{count: 1, reset: now.Add(2 * time.Minute)}
		return true, 0
	}
	a.count++
	if a.count > 12 {
		rem := int(time.Until(a.reset).Seconds())
		if rem < 1 {
			rem = 1
		}
		return false, rem
	}
	return true, 0
}

func (m *Manager) ResetRateLimit(ip string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.rateByIP, ip)
}

func (m *Manager) Authenticate(username, password string) (model.UserAccount, bool, error) {
	username = strings.TrimSpace(strings.ToLower(username))
	var u model.UserAccount
	var hash string
	var dis int
	var c, up string
	err := m.st.DB().QueryRow(
		`SELECT id, username, password_hash, role, disabled, created_at, updated_at FROM users WHERE username=?`, username,
	).Scan(&u.ID, &u.Username, &hash, &u.Role, &dis, &c, &up)
	if errors.Is(err, sql.ErrNoRows) {
		return u, false, nil
	}
	if err != nil {
		return u, false, err
	}
	if dis != 0 {
		return u, false, nil
	}
	if !VerifyPassword(password, hash) {
		return u, false, nil
	}
	u.CreatedAt, _ = time.Parse(time.RFC3339Nano, c)
	u.UpdatedAt, _ = time.Parse(time.RFC3339Nano, up)
	return u, true, nil
}

// CreateSession stores only sha256(rawToken) in SQLite and returns the raw cookie token + CSRF token.
func (m *Manager) CreateSession(u model.UserAccount, remember bool, deviceLabel, userAgent, ipAddr string) (rawToken string, p Principal, err error) {
	sid, err := randomHex(12)
	if err != nil {
		return "", p, err
	}
	rawToken, err = randomHex(32)
	if err != nil {
		return "", p, err
	}
	csrf, err := randomHex(24)
	if err != nil {
		return "", p, err
	}
	now := time.Now().UTC()
	ttl := NormalSessionTTL
	if remember {
		ttl = RememberedSessionTTL
	}
	exp := now.Add(ttl)
	if deviceLabel == "" {
		deviceLabel = summarizeUA(userAgent)
	}
	remInt := 0
	if remember {
		remInt = 1
	}
	_, err = m.st.DB().Exec(
		`INSERT INTO sessions (id, user_id, token_hash, csrf_token, device_label, user_agent, ip_addr, remember_device, expires_at, last_seen_at, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		sid, u.ID, HashToken(rawToken), csrf, deviceLabel, truncate(userAgent, 200), ipAddr,
		remInt, exp.Format(time.RFC3339Nano), now.Format(time.RFC3339Nano), now.Format(time.RFC3339Nano),
	)
	if err != nil {
		return "", p, err
	}
	p = Principal{
		SessionID: sid, UserID: u.ID, Username: u.Username, Role: u.Role,
		CSRFToken: csrf, RememberDevice: remember, ExpiresAt: exp,
	}
	return rawToken, p, nil
}

func (m *Manager) SetCookies(w http.ResponseWriter, rawToken string, p Principal, r *http.Request) {
	secure := m.secureTLS || r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
	sameSite := http.SameSiteLaxMode
	if m.demoMode && secure {
		sameSite = http.SameSiteNoneMode
	}
	maxAge := int(time.Until(p.ExpiresAt).Seconds())
	if maxAge < 0 {
		maxAge = 0
	}
	sessCookie := &http.Cookie{
		Name:     SessionCookieName,
		Value:    rawToken,
		Path:     "/",
		HttpOnly: true,
		SameSite: sameSite,
		Secure:   secure,
	}
	csrfCookie := &http.Cookie{
		Name:     CSRFCookieName,
		Value:    p.CSRFToken,
		Path:     "/",
		HttpOnly: false,
		SameSite: sameSite,
		Secure:   secure,
	}
	if p.RememberDevice {
		sessCookie.MaxAge = maxAge
		sessCookie.Expires = p.ExpiresAt
		csrfCookie.MaxAge = maxAge
		csrfCookie.Expires = p.ExpiresAt
	}
	http.SetCookie(w, sessCookie)
	http.SetCookie(w, csrfCookie)
}

func (m *Manager) ClearCookies(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{Name: SessionCookieName, Value: "", Path: "/", MaxAge: -1, HttpOnly: true, SameSite: http.SameSiteLaxMode})
	http.SetCookie(w, &http.Cookie{Name: CSRFCookieName, Value: "", Path: "/", MaxAge: -1, HttpOnly: false, SameSite: http.SameSiteLaxMode})
}

func (m *Manager) ValidateRequest(r *http.Request) (Principal, bool) {
	c, err := r.Cookie(SessionCookieName)
	if err != nil || c.Value == "" {
		return Principal{}, false
	}
	return m.ValidateToken(c.Value)
}

func (m *Manager) ValidateToken(rawToken string) (Principal, bool) {
	hash := HashToken(rawToken)
	var p Principal
	var rem, dis int
	var expStr string
	var revoked sql.NullString
	err := m.st.DB().QueryRow(`
		SELECT s.id, s.user_id, u.username, u.role, u.disabled, s.csrf_token, s.remember_device, s.expires_at, s.revoked_at
		FROM sessions s JOIN users u ON u.id = s.user_id
		WHERE s.token_hash = ?`, hash,
	).Scan(&p.SessionID, &p.UserID, &p.Username, &p.Role, &dis, &p.CSRFToken, &rem, &expStr, &revoked)
	if err != nil || dis != 0 || revoked.Valid {
		return Principal{}, false
	}
	exp, err := time.Parse(time.RFC3339Nano, expStr)
	if err != nil || time.Now().UTC().After(exp) {
		return Principal{}, false
	}
	p.RememberDevice = rem != 0
	p.ExpiresAt = exp
	_, _ = m.st.DB().Exec(`UPDATE sessions SET last_seen_at=? WHERE id=?`, time.Now().UTC().Format(time.RFC3339Nano), p.SessionID)
	return p, true
}

func (m *Manager) RevokeSession(sessionID string) error {
	_, err := m.st.DB().Exec(`UPDATE sessions SET revoked_at=? WHERE id=?`, time.Now().UTC().Format(time.RFC3339Nano), sessionID)
	return err
}

func (m *Manager) RevokeAllForUser(userID int64) error {
	_, err := m.st.DB().Exec(`UPDATE sessions SET revoked_at=? WHERE user_id=? AND revoked_at IS NULL`, time.Now().UTC().Format(time.RFC3339Nano), userID)
	return err
}

func (m *Manager) ListSessions(currentSessionID string, filterUserID int64, includeAll bool) ([]model.SessionInfo, error) {
	q := `SELECT s.id, s.user_id, u.username, s.device_label, s.user_agent, s.ip_addr, s.remember_device, s.expires_at, s.last_seen_at, s.created_at
	      FROM sessions s JOIN users u ON u.id = s.user_id
	      WHERE s.revoked_at IS NULL AND s.expires_at > ?`
	args := []any{time.Now().UTC().Format(time.RFC3339Nano)}
	if !includeAll {
		q += ` AND s.user_id = ?`
		args = append(args, filterUserID)
	}
	q += ` ORDER BY s.last_seen_at DESC`
	rows, err := m.st.DB().Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.SessionInfo{}
	for rows.Next() {
		var si model.SessionInfo
		var rem int
		var exp, last, created string
		if err := rows.Scan(&si.ID, &si.UserID, &si.Username, &si.DeviceLabel, &si.UserAgent, &si.IPAddr, &rem, &exp, &last, &created); err != nil {
			return nil, err
		}
		si.RememberDevice = rem != 0
		si.ExpiresAt, _ = time.Parse(time.RFC3339Nano, exp)
		si.LastSeenAt, _ = time.Parse(time.RFC3339Nano, last)
		si.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
		si.Current = si.ID == currentSessionID
		out = append(out, si)
	}
	return out, rows.Err()
}

// SameOriginOK guards state-changing endpoints against cross-origin browser requests.
func SameOriginOK(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	if origin == "" {
		origin = r.Header.Get("Referer")
	}
	if origin == "" {
		return true // non-browser CLI clients with no Origin header (still CSRF-token checked)
	}
	u, err := url.Parse(origin)
	if err != nil {
		return false
	}
	if strings.EqualFold(u.Host, r.Host) {
		return true
	}
	if fwdHost := r.Header.Get("X-Forwarded-Host"); fwdHost != "" {
		first, _, _ := strings.Cut(fwdHost, ",")
		if strings.EqualFold(u.Host, strings.TrimSpace(first)) {
			return true
		}
	}
	return false
}

func (m *Manager) RequireAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := m.ValidateRequest(r)
		if !ok {
			writeAuthErr(w, http.StatusUnauthorized, "unauthorized", "Authentication required")
			return
		}
		if isMutating(r.Method) {
			if !SameOriginOK(r) {
				writeAuthErr(w, http.StatusForbidden, "origin_mismatch", "Cross-origin request rejected")
				return
			}
			gotCSRF := r.Header.Get(CSRFHeaderName)
			if subtle.ConstantTimeCompare([]byte(gotCSRF), []byte(p.CSRFToken)) != 1 {
				writeAuthErr(w, http.StatusForbidden, "csrf_invalid", "Invalid or missing CSRF token")
				return
			}
		}
		ctx := context.WithValue(r.Context(), ctxKey{}, p)
		next(w, r.WithContext(ctx))
	}
}

func (m *Manager) RequireAdmin(next http.HandlerFunc) http.HandlerFunc {
	return m.RequireAuth(func(w http.ResponseWriter, r *http.Request) {
		p, _ := PrincipalFromContext(r.Context())
		if p.Role != "admin" {
			writeAuthErr(w, http.StatusForbidden, "forbidden", "Administrator role required for this action")
			return
		}
		next(w, r)
	})
}

func isMutating(method string) bool {
	return method == http.MethodPost || method == http.MethodPut || method == http.MethodPatch || method == http.MethodDelete
}

func writeAuthErr(w http.ResponseWriter, status int, code, msg string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": msg, "code": code})
}

func ClientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func summarizeUA(ua string) string {
	l := strings.ToLower(ua)
	switch {
	case strings.Contains(l, "iphone"):
		return "iPhone Browser"
	case strings.Contains(l, "ipad"):
		return "iPad Browser"
	case strings.Contains(l, "android"):
		return "Android Browser"
	case strings.Contains(l, "macintosh"):
		return "macOS Browser"
	case strings.Contains(l, "windows"):
		return "Windows Browser"
	case strings.Contains(l, "linux"):
		return "Linux Browser"
	case ua == "":
		return "API Client"
	default:
		return truncate(ua, 48)
	}
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}
