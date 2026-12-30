package updater

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"
	"testing"

	"github.com/tony-wang1990/LinkLab/internal/adapter"
	"github.com/tony-wang1990/LinkLab/internal/model"
	"github.com/tony-wang1990/LinkLab/internal/store"
)

func buildSignedReleaseFixtures(t *testing.T, ver string) (pubB64 string, srv *httptest.Server, binPath string) {
	t.Helper()
	tmp := t.TempDir()
	// Build a genuine tiny ELF binary that responds to `-version`
	src := filepath.Join(tmp, "main.go")
	code := fmt.Sprintf(`package main; import "fmt"; func main() { fmt.Println("tsubasa-tun %s test") }`, ver)
	if err := os.WriteFile(src, []byte(code), 0o644); err != nil {
		t.Fatal(err)
	}
	binPath = filepath.Join(tmp, "tsubasa-tun")
	cmd := exec.Command("go", "build", "-o", binPath, src)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build fixture binary: %v (%s)", err, out)
	}
	binBytes, err := os.ReadFile(binPath)
	if err != nil {
		t.Fatal(err)
	}

	var tarBuf bytes.Buffer
	gz := gzip.NewWriter(&tarBuf)
	tw := tar.NewWriter(gz)
	_ = tw.WriteHeader(&tar.Header{Name: "tsubasa-" + ver + "/tsubasa-tun", Mode: 0o755, Size: int64(len(binBytes))})
	_, _ = tw.Write(binBytes)
	_ = tw.Close()
	_ = gz.Close()

	archiveName := fmt.Sprintf("tsubasa-%s-linux-%s.tar.gz", ver, runtime.GOARCH)
	sum := sha256.Sum256(tarBuf.Bytes())
	sumsTxt := []byte(fmt.Sprintf("%s *%s\n", hex.EncodeToString(sum[:]), archiveName))

	pub, priv, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	pubB64 = base64.StdEncoding.EncodeToString(pub)
	sigB64 := []byte(base64.StdEncoding.EncodeToString(ed25519.Sign(priv, sumsTxt)) + "\n")

	mux := http.NewServeMux()
	mux.HandleFunc("/SHA256SUMS-"+ver, func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(sumsTxt) })
	mux.HandleFunc("/SHA256SUMS-"+ver+".sig", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(sigB64) })
	mux.HandleFunc("/"+archiveName, func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(tarBuf.Bytes()) })
	mux.HandleFunc("/bad/SHA256SUMS-"+ver, func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(sumsTxt) })
	mux.HandleFunc("/bad/SHA256SUMS-"+ver+".sig", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(base64.StdEncoding.EncodeToString(make([]byte, 64)))) })
	return pubB64, httptest.NewServer(mux), binPath
}

func TestVerifiedAtomicInstallAndRollback(t *testing.T) {
	pubB64, relSrv, _ := buildSignedReleaseFixtures(t, "314.03")
	defer relSrv.Close()

	// Create old v313.90 executable
	oldDir := t.TempDir()
	target := filepath.Join(oldDir, "tsubasa-tun")
	srcOld := filepath.Join(oldDir, "old.go")
	_ = os.WriteFile(srcOld, []byte(`package main; import "fmt"; func main(){ fmt.Println("tsubasa-tun 313.90 old") }`), 0o644)
	if out, err := exec.Command("go", "build", "-o", target, srcOld).CombinedOutput(); err != nil {
		t.Fatalf("build old binary: %v (%s)", err, out)
	}

	// 1. Tampered signature must be rejected before swap
	badRes := PerformVerifiedAtomicInstall(context.Background(), AtomicInstallOptions{
		Component: "tsubasa", BinaryName: "tsubasa-tun", TargetVersion: "314.03",
		TargetPath: target, BackupDir: filepath.Join(oldDir, "bkp"),
		ReleaseBaseURL: relSrv.URL + "/bad", PubKeyBase64: pubB64, RequireSig: true,
	})
	if badRes.Success || badRes.SigVerified {
		t.Fatalf("expected signature failure, got %+v", badRes)
	}

	// 2. Post-update health failure MUST roll back binary to 313.90
	rbRes := PerformVerifiedAtomicInstall(context.Background(), AtomicInstallOptions{
		Component: "tsubasa", BinaryName: "tsubasa-tun", TargetVersion: "314.03",
		TargetPath: target, BackupDir: filepath.Join(oldDir, "bkp"),
		ReleaseBaseURL: relSrv.URL, PubKeyBase64: pubB64, RequireSig: true,
		HealthCheck: func(context.Context) error { return fmt.Errorf("simulated crash") },
	})
	if rbRes.Success || !rbRes.RollbackDone {
		t.Fatalf("expected rollback on health fail, got %+v", rbRes)
	}
	outAfterRB, _ := exec.Command(target, "-version").CombinedOutput()
	if !bytes.Contains(outAfterRB, []byte("313.90")) {
		t.Fatalf("binary was not restored after rollback: %s", outAfterRB)
	}

	// 3. Clean verified install swaps atomically to 314.03
	okRes := PerformVerifiedAtomicInstall(context.Background(), AtomicInstallOptions{
		Component: "tsubasa", BinaryName: "tsubasa-tun", TargetVersion: "314.03",
		TargetPath: target, BackupDir: filepath.Join(oldDir, "bkp"),
		ReleaseBaseURL: relSrv.URL, PubKeyBase64: pubB64, RequireSig: true,
	})
	if !okRes.Success || !okRes.SigVerified || !okRes.SHA256Verified || !okRes.ArchVerified {
		t.Fatalf("expected full verified success, got %+v", okRes)
	}
	outAfterOK, _ := exec.Command(target, "-version").CombinedOutput()
	if !bytes.Contains(outAfterOK, []byte("314.03")) {
		t.Fatalf("expected 314.03 after install, got: %s", outAfterOK)
	}
}

func TestFleetRolloutStandbyFirstAndFailFastHalt(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "upd.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	var mu sync.Mutex
	var order []string
	mkAgent := func(id string) *httptest.Server {
		return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var req adapter.RemoteUpdateRequest
			_ = json.NewDecoder(r.Body).Decode(&req)
			mu.Lock()
			order = append(order, id)
			mu.Unlock()
			if req.SimulateFail {
				w.WriteHeader(http.StatusConflict)
				_ = json.NewEncoder(w).Encode(adapter.RemoteUpdateResult{
					Success: false, SigVerified: true, SHA256Verified: true, ArchVerified: true,
					RollbackDone: true, ErrorMsg: "injected failure",
				})
				return
			}
			_ = json.NewEncoder(w).Encode(adapter.RemoteUpdateResult{
				Success: true, PrevVersion: "313.90", NewVersion: req.TargetVersion,
				SigVerified: true, SHA256Verified: true, ArchVerified: true,
			})
		}))
	}

	sActive := mkAgent("active-chi")
	defer sActive.Close()
	sBak1 := mkAgent("standby-lax")
	defer sBak1.Close()
	sBak2 := mkAgent("standby-phx")
	defer sBak2.Close()

	_ = st.UpsertNode(model.NodeRecord{ID: "chi", Name: "chi", Host: "203.0.113.1", Enabled: true, Role: "active", Version: "313.90", AgentEndpoint: sActive.URL}, "", "")
	_ = st.UpsertNode(model.NodeRecord{ID: "lax", Name: "lax", Host: "203.0.113.2", Enabled: true, Role: "standby", Version: "313.90", AgentEndpoint: sBak1.URL}, "", "")
	_ = st.UpsertNode(model.NodeRecord{ID: "phx", Name: "phx", Host: "203.0.113.3", Enabled: true, Role: "standby", Version: "313.90", AgentEndpoint: sBak2.URL}, "", "")

	orch := NewOrchestrator(st, "", "")
	// Happy path: active node MUST run LAST
	job, dedup, err := orch.RunFleetUpdate(context.Background(), ExecuteRequest{
		TargetScope: "fleet", Component: "tsubasa", TargetVersion: "314.03",
		IdempotencyKey: "run-1", Confirm: true, StartedBy: "admin",
	})
	if err != nil || dedup || job.Status != "completed" {
		t.Fatalf("expected completed rollout: job=%+v dedup=%v err=%v", job, dedup, err)
	}
	if len(order) != 3 || order[2] != "active-chi" {
		t.Fatalf("active node did not execute LAST! order=%v", order)
	}

	// Idempotency check
	_, dedup2, err := orch.RunFleetUpdate(context.Background(), ExecuteRequest{
		TargetScope: "fleet", Component: "tsubasa", TargetVersion: "314.03",
		IdempotencyKey: "run-1", Confirm: true, StartedBy: "admin",
	})
	if err != nil || !dedup2 {
		t.Fatalf("expected idempotent dedup=true, got dedup=%v err=%v", dedup2, err)
	}

	// Failure drill: standby phx fails -> active chi MUST NEVER be called!
	order = nil
	jobFail, _, err := orch.RunFleetUpdate(context.Background(), ExecuteRequest{
		TargetScope: "fleet", Component: "tsubasa", TargetVersion: "314.04",
		IdempotencyKey: "run-2", Confirm: true, StartedBy: "admin", SimulateFailID: "phx",
	})
	if err != nil || jobFail.Status != "rolled_back" {
		t.Fatalf("expected rolled_back status, got %+v err=%v", jobFail, err)
	}
	for _, called := range order {
		if called == "active-chi" {
			t.Fatalf("active node was touched despite standby failure! order=%v", order)
		}
	}
}
