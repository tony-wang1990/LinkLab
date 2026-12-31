package auth

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tony-wang1990/LinkLab/internal/config"
	"github.com/tony-wang1990/LinkLab/internal/store"
)

func TestPersistentRememberedSessionAndRevocation(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "auth.db")
	st, err := store.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	mgr := NewManager(st, false)
	u, err := mgr.CreateUser("alice", "super-secure-pw", "admin")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := mgr.Authenticate("alice", "wrong-pass"); ok {
		t.Fatal("wrong password should fail")
	}
	rawTok, p, err := mgr.CreateSession(u, true, "Test Laptop", "Mozilla/5.0 Linux", "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	_ = st.Close()

	// Re-open DB simulating full LinkLab service restart
	st2, err := store.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer st2.Close()
	mgr2 := NewManager(st2, false)
	got, ok := mgr2.ValidateToken(rawTok)
	if !ok || got.Username != "alice" || !got.RememberDevice {
		t.Fatalf("remembered session did not survive restart: ok=%v got=%+v", ok, got)
	}

	// Revoke immediately invalidates session
	if err := mgr2.RevokeSession(p.SessionID); err != nil {
		t.Fatal(err)
	}
	if _, ok := mgr2.ValidateToken(rawTok); ok {
		t.Fatal("revoked session remained valid")
	}
}

func TestSecretRedaction(t *testing.T) {
	sample := "dialing tsubasa://myTopSecretPass@203.0.113.5:15300?obfs=tls&via=chainSecret#chi failed TSUBASA_PASSWORD=abc12345 Bearer eyJhbGciOiJIUzI1NiJ9.payload"
	out := config.RedactString(sample)
	for _, secret := range []string{"myTopSecretPass", "chainSecret", "abc12345", "eyJhbGciOiJIUzI1NiJ9"} {
		if strings.Contains(out, secret) {
			t.Fatalf("secret %q leaked after redaction: %s", secret, out)
		}
	}
}

func TestSameOriginForwardedHostAndCookies(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8420/api/v1/auth/login", nil)
	req.Host = "127.0.0.1:8420"
	req.Header.Set("Origin", "https://linklab.lan.example")
	if SameOriginOK(req) {
		t.Fatal("expected cross-origin request to be rejected without matching X-Forwarded-Host")
	}
	req.Header.Set("X-Forwarded-Host", "linklab.lan.example, internal.proxy")
	if !SameOriginOK(req) {
		t.Fatal("expected matching X-Forwarded-Host to be accepted")
	}
	req.Header.Set("Origin", "https://evil.example")
	if SameOriginOK(req) {
		t.Fatal("expected mismatched origin to remain rejected")
	}

	p := Principal{CSRFToken: "tok", RememberDevice: true, ExpiresAt: time.Now().UTC().Add(time.Hour)}
	httpsReq := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8420/api/v1/auth/login", nil)
	httpsReq.Header.Set("X-Forwarded-Proto", "https")

	prodMgr := NewManager(nil, false)
	prodRec := httptest.NewRecorder()
	prodMgr.SetCookies(prodRec, "raw-sess", p, httpsReq)
	for _, c := range prodRec.Result().Cookies() {
		if !c.Secure || c.SameSite != http.SameSiteLaxMode {
			t.Fatalf("prod HTTPS cookie expected Secure + Lax, got %+v", c)
		}
	}

	demoMgr := NewManager(nil, false)
	demoMgr.SetDemoMode(true)
	demoRec := httptest.NewRecorder()
	demoMgr.SetCookies(demoRec, "raw-sess", p, httpsReq)
	for _, c := range demoRec.Result().Cookies() {
		if !c.Secure || c.SameSite != http.SameSiteNoneMode {
			t.Fatalf("demo HTTPS cookie expected Secure + None, got %+v", c)
		}
	}
}
