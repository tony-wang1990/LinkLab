package auth

import (
	"path/filepath"
	"strings"
	"testing"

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
