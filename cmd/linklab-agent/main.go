package main

import (
	"bufio"
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/tony-wang1990/LinkLab/internal/adapter"
	"github.com/tony-wang1990/LinkLab/internal/updater"
)

var agentVersion = "0.2.0"

// AgentServer is the minimal, least-privilege daemon deployed on remote VPS nodes.
// Zero arbitrary shell execution: only fixed metrics and cryptographically verified atomic updates.
type AgentServer struct {
	TokenHash        string
	TsubasaBinPath   string
	TsubasaSockPath  string // e.g. /run/tsubasa-tun.sock
	ServiceName      string // e.g. tsubasa-tun
	BackupDir        string
	DefaultPubKey    string
	ReloadCmd        []string
	mu               sync.Mutex
	prevCPU          [2]uint64
	prevNet          [2]uint64
	prevNetAt        time.Time
	hasPrevCPU       bool
	hasPrevNet       bool
}

func (a *AgentServer) authOK(r *http.Request) bool {
	if a.TokenHash == "" {
		return false
	}
	authH := strings.TrimSpace(r.Header.Get("Authorization"))
	if !strings.HasPrefix(strings.ToLower(authH), "bearer ") {
		return false
	}
	tok := strings.TrimSpace(authH[7:])
	sum := sha256.Sum256([]byte(tok))
	got := hex.EncodeToString(sum[:])
	return subtle.ConstantTimeCompare([]byte(got), []byte(a.TokenHash)) == 1
}

func (a *AgentServer) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /agent/v1/health", func(w http.ResponseWriter, r *http.Request) {
		if !a.authOK(r) {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"status":  "ok",
			"version": agentVersion,
			"os":      runtime.GOOS,
			"arch":    runtime.GOARCH,
		})
	})
	mux.HandleFunc("GET /agent/v1/metrics", func(w http.ResponseWriter, r *http.Request) {
		if !a.authOK(r) {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		writeJSON(w, http.StatusOK, a.collectMetrics(r.Context()))
	})
	mux.HandleFunc("POST /agent/v1/update", func(w http.ResponseWriter, r *http.Request) {
		if !a.authOK(r) {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		var req adapter.RemoteUpdateRequest
		if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		res := a.runUpdate(r.Context(), req)
		code := http.StatusOK
		if !res.Success {
			code = http.StatusConflict
		}
		writeJSON(w, code, res)
	})
	return mux
}

func (a *AgentServer) collectMetrics(ctx context.Context) adapter.RemoteServerMetrics {
	now := time.Now().UTC()
	m := adapter.RemoteServerMetrics{
		OS:          runtime.GOOS,
		Arch:        runtime.GOARCH,
		ServiceName: a.ServiceName,
		Source:      "linklab-agent:" + agentVersion,
		CollectedAt: now,
	}
	if b, err := os.ReadFile("/proc/uptime"); err == nil {
		fs := strings.Fields(string(b))
		if len(fs) > 0 {
			v, _ := strconv.ParseFloat(fs[0], 64)
			m.UptimeSec = int64(v)
		}
	}
	if b, err := os.ReadFile("/proc/loadavg"); err == nil {
		fs := strings.Fields(string(b))
		if len(fs) > 0 {
			m.Load1, _ = strconv.ParseFloat(fs[0], 64)
		}
	}
	m.CPUPct = a.sampleCPU()
	m.MemUsedMB, m.MemTotalMB = readMemMB()
	m.DiskPct = readDiskPct("/")
	rx, tx := readTotalNetBytes()
	m.NICRxBytes = rx
	m.NICTxBytes = tx
	a.mu.Lock()
	if a.hasPrevNet {
		dt := now.Sub(a.prevNetAt).Seconds()
		if dt >= 0.2 {
			if rx >= a.prevNet[0] {
				m.NICRxBps = float64(rx-a.prevNet[0]) * 8 / dt
			}
			if tx >= a.prevNet[1] {
				m.NICTxBps = float64(tx-a.prevNet[1]) * 8 / dt
			}
		}
	}
	a.prevNet = [2]uint64{rx, tx}
	a.prevNetAt = now
	a.hasPrevNet = true
	a.mu.Unlock()

	if a.TsubasaBinPath != "" {
		if out, err := exec.CommandContext(ctx, a.TsubasaBinPath, "-version").CombinedOutput(); err == nil {
			m.Version = strings.TrimSpace(string(out))
		}
	}
	if a.ServiceName != "" {
		if out, err := exec.CommandContext(ctx, "systemctl", "is-active", a.ServiceName).Output(); err == nil {
			m.ServiceState = strings.TrimSpace(string(out))
		} else {
			m.ServiceState = "unknown"
		}
	}
	if a.TsubasaSockPath != "" {
		users, flows, upB, downB, ok := queryTsubasaControl(ctx, a.TsubasaSockPath)
		if ok {
			m.UsersCount = &users
			m.FlowsCount = &flows
			m.ControlUpB = &upB
			m.ControlDownB = &downB
		}
	}
	return m
}

func (a *AgentServer) runUpdate(ctx context.Context, req adapter.RemoteUpdateRequest) adapter.RemoteUpdateResult {
	pub := req.PubKeyBase64
	if pub == "" {
		pub = a.DefaultPubKey
	}
	reload := a.ReloadCmd
	if len(reload) == 0 && a.ServiceName != "" {
		reload = []string{"systemctl", "reload", a.ServiceName}
	}
	binName := "tsubasa-tun"
	if req.Component == "yamabiko" {
		binName = "yamabiko"
	} else if req.Component == "linklab" {
		binName = "linklab"
	}
	installRes := updater.PerformVerifiedAtomicInstall(ctx, updater.AtomicInstallOptions{
		Component:      req.Component,
		BinaryName:     binName,
		TargetVersion:  req.TargetVersion,
		TargetPath:     a.TsubasaBinPath,
		BackupDir:      a.BackupDir,
		ReleaseBaseURL: req.ReleaseBaseURL,
		PubKeyBase64:   pub,
		TargetArch:     runtime.GOARCH,
		RequireSig:     true,
		ReloadCmd:      reload,
		HealthCheck: func(hc context.Context) error {
			if req.SimulateFail {
				return fmt.Errorf("injected post-update health check failure")
			}
			out, err := exec.CommandContext(hc, a.TsubasaBinPath, "-version").CombinedOutput()
			if err != nil {
				return err
			}
			if !strings.Contains(string(out), req.TargetVersion) {
				return fmt.Errorf("version mismatch after swap: %s", strings.TrimSpace(string(out)))
			}
			return nil
		},
	})
	return adapter.RemoteUpdateResult{
		Success:         installRes.Success,
		PrevVersion:     installRes.PrevVersion,
		NewVersion:      installRes.NewVersion,
		SigVerified:     installRes.SigVerified,
		SHA256Verified:  installRes.SHA256Verified,
		ArchVerified:    installRes.ArchVerified,
		BackupPath:      installRes.BackupPath,
		RollbackDone:    installRes.RollbackDone,
		ServiceHealthy:  installRes.Success,
		VersionVerified: installRes.Success,
		ErrorMsg:        installRes.ErrorMsg,
		LogText:         installRes.LogText,
	}
}

func queryTsubasaControl(ctx context.Context, sockPath string) (users, flows int64, upB, downB uint64, ok bool) {
	tr := &http.Transport{
		DialContext: func(c context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(c, "unix", sockPath)
		},
	}
	cli := &http.Client{Transport: tr, Timeout: 3 * time.Second}
	reqU, _ := http.NewRequestWithContext(ctx, http.MethodGet, "http://unix/v1/users", nil)
	resp, err := cli.Do(reqU)
	if err != nil {
		return 0, 0, 0, 0, false
	}
	var uList []struct {
		BytesFromClient uint64 `json:"bytes_from_client"`
		BytesToClient   uint64 `json:"bytes_to_client"`
	}
	err = json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&uList)
	_ = resp.Body.Close()
	if err != nil {
		return 0, 0, 0, 0, false
	}
	users = int64(len(uList))
	for _, u := range uList {
		upB += u.BytesFromClient
		downB += u.BytesToClient
	}
	reqF, _ := http.NewRequestWithContext(ctx, http.MethodGet, "http://unix/v1/flows", nil)
	if fResp, ferr := cli.Do(reqF); ferr == nil {
		var fList []map[string]any
		if json.NewDecoder(io.LimitReader(fResp.Body, 1<<20)).Decode(&fList) == nil {
			flows = int64(len(fList))
		}
		_ = fResp.Body.Close()
	}
	return users, flows, upB, downB, true
}

func (a *AgentServer) sampleCPU() float64 {
	f, err := os.Open("/proc/stat")
	if err != nil {
		return 0
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	if !sc.Scan() {
		return 0
	}
	fs := strings.Fields(sc.Text())
	var total, idle uint64
	for i := 1; i < len(fs); i++ {
		v, _ := strconv.ParseUint(fs[i], 10, 64)
		total += v
		if i == 4 || i == 5 {
			idle += v
		}
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if !a.hasPrevCPU {
		a.prevCPU = [2]uint64{idle, total}
		a.hasPrevCPU = true
		return 0
	}
	dt := total - a.prevCPU[1]
	di := idle - a.prevCPU[0]
	a.prevCPU = [2]uint64{idle, total}
	if dt == 0 {
		return 0
	}
	return float64(dt-di) / float64(dt) * 100
}

func readMemMB() (used, total int64) {
	f, err := os.Open("/proc/meminfo")
	if err != nil {
		return 0, 0
	}
	defer f.Close()
	var tk, ak int64
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		fs := strings.Fields(sc.Text())
		if len(fs) < 2 {
			continue
		}
		v, _ := strconv.ParseInt(fs[1], 10, 64)
		if fs[0] == "MemTotal:" {
			tk = v
		} else if fs[0] == "MemAvailable:" {
			ak = v
		}
	}
	return (tk - ak) / 1024, tk / 1024
}

func readDiskPct(path string) float64 {
	var st syscall.Statfs_t
	if err := syscall.Statfs(path, &st); err != nil || st.Blocks == 0 {
		return 0
	}
	return float64(st.Blocks-st.Bavail) / float64(st.Blocks) * 100
}

func readTotalNetBytes() (rx, tx uint64) {
	f, err := os.Open("/proc/net/dev")
	if err != nil {
		return 0, 0
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for i := 0; sc.Scan(); i++ {
		if i < 2 {
			continue
		}
		name, rest, ok := strings.Cut(sc.Text(), ":")
		if !ok || strings.TrimSpace(name) == "lo" {
			continue
		}
		fs := strings.Fields(rest)
		if len(fs) < 10 {
			continue
		}
		r, _ := strconv.ParseUint(fs[0], 10, 64)
		t, _ := strconv.ParseUint(fs[8], 10, 64)
		rx += r
		tx += t
	}
	return rx, tx
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func main() {
	if len(os.Args) > 1 && (os.Args[1] == "-version" || os.Args[1] == "--version") {
		fmt.Printf("linklab-agent %s\n", agentVersion)
		return
	}
	listen := flag.String("listen", "127.0.0.1:8421", "Listen address")
	tokHash := flag.String("token-hash", os.Getenv("LINKLAB_AGENT_TOKEN_HASH"), "SHA256 hex hash of Bearer auth token")
	tsubasaBin := flag.String("tsubasa-bin", "/usr/local/bin/tsubasa-tun", "Path to tsubasa-tun binary")
	tsubasaSock := flag.String("tsubasa-sock", "/run/tsubasa-tun.sock", "Path to tsubasa-tun control socket")
	serviceName := flag.String("service", "tsubasa-tun", "Systemd unit name")
	backupDir := flag.String("backup-dir", "/var/lib/linklab-agent/backups", "Backup directory")
	tlsCert := flag.String("tls-cert", "", "TLS certificate path")
	tlsKey := flag.String("tls-key", "", "TLS private key path")
	flag.Parse()

	if *tokHash == "" {
		log.Fatalf("linklab-agent: --token-hash or LINKLAB_AGENT_TOKEN_HASH is required")
	}
	srv := &AgentServer{
		TokenHash:       strings.ToLower(strings.TrimSpace(*tokHash)),
		TsubasaBinPath:  *tsubasaBin,
		TsubasaSockPath: *tsubasaSock,
		ServiceName:     *serviceName,
		BackupDir:       *backupDir,
	}
	httpSrv := &http.Server{Addr: *listen, Handler: srv.Handler(), ReadHeaderTimeout: 10 * time.Second}
	log.Printf("linklab-agent %s listening on %s", agentVersion, *listen)
	var err error
	if *tlsCert != "" && *tlsKey != "" {
		err = httpSrv.ListenAndServeTLS(*tlsCert, *tlsKey)
	} else {
		err = httpSrv.ListenAndServe()
	}
	if err != nil {
		log.Fatalf("linklab-agent: %v", err)
	}
}
