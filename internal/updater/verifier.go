package updater

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"debug/elf"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/tony-wang1990/LinkLab/internal/model"
)

var numberedVerRe = regexp.MustCompile(`^v?(\d+)\.(\d+)(?:\.(\d+))?`)

// ComponentRepo maps supported components to their official GitHub repositories.
func ComponentRepo(component string) string {
	switch component {
	case "yamabiko":
		return "AFK-in-RL/yamabiko"
	case "tsubasa":
		return "AFK-in-RL/tsubasa"
	case "linklab":
		return "tony-wang1990/LinkLab"
	default:
		return ""
	}
}

// ProtocolGeneration returns the major/10 compatibility generation (e.g. 313.90 -> "gen-31").
func ProtocolGeneration(ver string) (int, bool) {
	m := numberedVerRe.FindStringSubmatch(strings.TrimSpace(ver))
	if m == nil {
		return 0, false
	}
	major, err := strconv.Atoi(m[1])
	if err != nil {
		return 0, false
	}
	return major / 10, true
}

// CompareVersions reports whether latest is strictly newer than current (for numeric releases).
func CompareVersions(latest, current string) (newer bool, sameGen bool, note string) {
	lm := numberedVerRe.FindStringSubmatch(strings.TrimSpace(latest))
	cm := numberedVerRe.FindStringSubmatch(strings.TrimSpace(current))
	if lm == nil {
		return false, true, "latest release version not numeric"
	}
	if cm == nil {
		return true, true, "current version unknown or dev build"
	}
	l1, _ := strconv.Atoi(lm[1])
	l2, _ := strconv.Atoi(lm[2])
	l3, _ := strconv.Atoi(lm[3])
	c1, _ := strconv.Atoi(cm[1])
	c2, _ := strconv.Atoi(cm[2])
	c3, _ := strconv.Atoi(cm[3])

	sameGen = (l1 / 10) == (c1 / 10)
	if !sameGen {
		note = fmt.Sprintf("Protocol generation change (%d → %d): verify client & server compatibility before upgrading", c1/10, l1/10)
	} else {
		note = fmt.Sprintf("Compatible protocol generation %d", l1/10)
	}
	if l1 != c1 {
		return l1 > c1, sameGen, note
	}
	if l2 != c2 {
		return l2 > c2, sameGen, note
	}
	return l3 > c3, sameGen, note
}

// VerifyEd25519 verifies a base64 Ed25519 signature over exact payload bytes.
func VerifyEd25519(payload, sigBase64 []byte, pubKeyBase64 string) error {
	pubBytes, err := base64.StdEncoding.DecodeString(strings.TrimSpace(pubKeyBase64))
	if err != nil || len(pubBytes) != ed25519.PublicKeySize {
		return errors.New("invalid Ed25519 release public key")
	}
	sigBytes, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(sigBase64)))
	if err != nil || len(sigBytes) != ed25519.SignatureSize {
		return errors.New("malformed Ed25519 signature")
	}
	if !ed25519.Verify(ed25519.PublicKey(pubBytes), payload, sigBytes) {
		return errors.New("Ed25519 signature verification failed — release integrity rejected")
	}
	return nil
}

// ParseSHA256Sum finds the expected lowercase hex SHA256 digest for targetFile inside SHA256SUMS.
func ParseSHA256Sum(sumsContent []byte, targetFile string) (string, error) {
	for _, line := range strings.Split(string(sumsContent), "\n") {
		fields := strings.Fields(line)
		if len(fields) != 2 {
			continue
		}
		name := strings.TrimPrefix(fields[1], "*")
		if name == targetFile {
			sum := strings.ToLower(fields[0])
			if len(sum) != 64 {
				return "", fmt.Errorf("invalid SHA256 length for %s", targetFile)
			}
			return sum, nil
		}
	}
	return "", fmt.Errorf("checksum entry for %q not found in SHA256SUMS", targetFile)
}

// VerifyELFArch confirms a staged binary matches the target Go architecture.
func VerifyELFArch(binPath, targetGOARCH string) error {
	f, err := elf.Open(binPath)
	if err != nil {
		return fmt.Errorf("not a valid ELF binary: %w", err)
	}
	defer f.Close()
	switch targetGOARCH {
	case "amd64":
		if f.Machine != elf.EM_X86_64 {
			return fmt.Errorf("ELF arch mismatch: got %s, want x86-64 (amd64)", f.Machine)
		}
	case "arm64":
		if f.Machine != elf.EM_AARCH64 {
			return fmt.Errorf("ELF arch mismatch: got %s, want aarch64 (arm64)", f.Machine)
		}
	default:
		return fmt.Errorf("unsupported target arch %s", targetGOARCH)
	}
	return nil
}

// Checker fetches release metadata from GitHub Releases (or an isolated test mirror).
type Checker struct {
	APIBaseURL string // defaults to https://api.github.com
	HTTP       *http.Client
}

func NewChecker(apiBaseURL string) *Checker {
	if apiBaseURL == "" {
		apiBaseURL = "https://api.github.com"
	}
	return &Checker{
		APIBaseURL: strings.TrimRight(apiBaseURL, "/"),
		HTTP:       &http.Client{Timeout: 12 * time.Second},
	}
}

func (c *Checker) CheckComponent(ctx context.Context, component, currentVersion string) model.ComponentUpdateInfo {
	repo := ComponentRepo(component)
	info := model.ComponentUpdateInfo{
		Component:      component,
		Repo:           repo,
		CurrentVersion: currentVersion,
		Arch:           runtime.GOARCH,
		CheckedAt:      time.Now().UTC(),
		AutoInstall:    false,
	}
	if repo == "" {
		info.Error = "unknown component: " + component
		return info
	}
	url := fmt.Sprintf("%s/repos/%s/releases/latest", c.APIBaseURL, repo)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		info.Error = err.Error()
		return info
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "LinkLab-Updater")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		info.Error = err.Error()
		return info
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		info.Error = "no published releases found"
		return info
	}
	if resp.StatusCode != http.StatusOK {
		info.Error = fmt.Sprintf("release API HTTP %d", resp.StatusCode)
		return info
	}
	var rel struct {
		TagName     string `json:"tag_name"`
		Body        string `json:"body"`
		HTMLURL     string `json:"html_url"`
		PublishedAt string `json:"published_at"`
		Assets      []struct {
			Name string `json:"name"`
		} `json:"assets"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&rel); err != nil {
		info.Error = err.Error()
		return info
	}
	ver := strings.TrimPrefix(rel.TagName, "v")
	info.LatestVersion = ver
	info.ReleaseNotes = truncateStr(rel.Body, 1600)
	info.ReleaseURL = rel.HTMLURL
	info.PublishedAt = rel.PublishedAt

	wantAsset := fmt.Sprintf("%s-%s-linux-%s.tar.gz", component, ver, runtime.GOARCH)
	for _, a := range rel.Assets {
		if a.Name == wantAsset {
			info.AssetName = a.Name
		}
		if strings.HasPrefix(a.Name, "SHA256SUMS") && strings.HasSuffix(a.Name, ".sig") {
			info.SignaturePresent = true
		} else if strings.HasPrefix(a.Name, "SHA256SUMS") {
			info.ChecksumPresent = true
		}
	}
	newer, sameGen, note := CompareVersions(ver, currentVersion)
	info.UpdateAvailable = newer
	info.ProtocolGenOK = sameGen
	info.ProtocolGenNote = note
	return info
}

// AtomicInstallOptions configures a real local verified binary installation & rollback cycle.
type AtomicInstallOptions struct {
	Component      string // yamabiko | tsubasa | linklab
	BinaryName     string // yamabiko | tsubasa-tun | linklab
	TargetVersion  string
	TargetPath     string // existing installed binary path
	BackupDir      string
	ReleaseBaseURL string // base URL serving SHA256SUMS-<ver>, .sig, and .tar.gz
	PubKeyBase64   string
	TargetArch     string
	RequireSig     bool
	ReloadCmd      []string // optional command to reload daemon after swap
	HealthCheck    func(ctx context.Context) error
}

// AtomicInstallResult records exact cryptographic verification and rollback evidence.
type AtomicInstallResult struct {
	Success        bool
	PrevVersion    string
	NewVersion     string
	SigVerified    bool
	SHA256Verified bool
	ArchVerified   bool
	BackupPath     string
	RollbackDone   bool
	ErrorMsg       string
	LogText        string
}

// PerformVerifiedAtomicInstall executes:
// 1) download SHA256SUMS + .sig -> verify Ed25519 signature (fail closed)
// 2) download archive -> verify SHA256 checksum
// 3) safely extract target binary into staging path
// 4) verify ELF architecture + `<bin> -version`
// 5) backup existing binary to BackupDir
// 6) atomic rename into TargetPath
// 7) run ReloadCmd + HealthCheck
// 8) on any post-swap error, immediately restore backup binary and re-run ReloadCmd!
func PerformVerifiedAtomicInstall(ctx context.Context, opts AtomicInstallOptions) AtomicInstallResult {
	var logBuf strings.Builder
	logf := func(f string, args ...any) {
		fmt.Fprintf(&logBuf, "[%s] %s\n", time.Now().UTC().Format(time.RFC3339), fmt.Sprintf(f, args...))
	}
	res := AtomicInstallResult{}
	defer func() { res.LogText = logBuf.String() }()

	if opts.TargetArch == "" {
		opts.TargetArch = runtime.GOARCH
	}
	if opts.BinaryName == "" {
		opts.BinaryName = opts.Component
	}
	if opts.BackupDir == "" {
		opts.BackupDir = filepath.Dir(opts.TargetPath) + "/.linklab-backups"
	}

	// Capture previous version (best effort)
	if out, err := exec.CommandContext(ctx, opts.TargetPath, "-version").CombinedOutput(); err == nil {
		res.PrevVersion = strings.TrimSpace(string(out))
	}

	base := strings.TrimRight(opts.ReleaseBaseURL, "/")
	sumsURL := fmt.Sprintf("%s/SHA256SUMS-%s", base, opts.TargetVersion)
	sigURL := sumsURL + ".sig"
	archiveName := fmt.Sprintf("%s-%s-linux-%s.tar.gz", opts.Component, opts.TargetVersion, opts.TargetArch)
	archiveURL := base + "/" + archiveName

	client := &http.Client{Timeout: 2 * time.Minute}
	logf("Fetching checksums manifest from %s", sumsURL)
	sumsBytes, err := httpGetBytes(ctx, client, sumsURL, 256<<10)
	if err != nil {
		res.ErrorMsg = "fetch SHA256SUMS: " + err.Error()
		logf("ERROR: %s", res.ErrorMsg)
		return res
	}

	if opts.RequireSig || opts.PubKeyBase64 != "" {
		logf("Fetching detached Ed25519 signature from %s", sigURL)
		sigBytes, err := httpGetBytes(ctx, client, sigURL, 16<<10)
		if err != nil {
			res.ErrorMsg = "fetch signature failed: " + err.Error()
			logf("ERROR: %s", res.ErrorMsg)
			return res
		}
		if err := VerifyEd25519(sumsBytes, sigBytes, opts.PubKeyBase64); err != nil {
			res.ErrorMsg = err.Error()
			logf("ERROR: %s", res.ErrorMsg)
			return res
		}
		res.SigVerified = true
		logf("OK: Ed25519 release signature verified")
	}

	expectedSHA, err := ParseSHA256Sum(sumsBytes, archiveName)
	if err != nil {
		res.ErrorMsg = err.Error()
		logf("ERROR: %s", res.ErrorMsg)
		return res
	}

	stageDir, err := os.MkdirTemp(filepath.Dir(opts.TargetPath), ".linklab-stage-*")
	if err != nil {
		res.ErrorMsg = "create staging dir: " + err.Error()
		logf("ERROR: %s", res.ErrorMsg)
		return res
	}
	defer os.RemoveAll(stageDir)

	archivePath := filepath.Join(stageDir, archiveName)
	logf("Downloading archive %s", archiveName)
	gotSHA, err := downloadAndHash(ctx, client, archiveURL, archivePath)
	if err != nil {
		res.ErrorMsg = "download archive: " + err.Error()
		logf("ERROR: %s", res.ErrorMsg)
		return res
	}
	if gotSHA != expectedSHA {
		res.ErrorMsg = fmt.Sprintf("SHA256 mismatch: got %s, expected %s", gotSHA, expectedSHA)
		logf("ERROR: %s", res.ErrorMsg)
		return res
	}
	res.SHA256Verified = true
	logf("OK: SHA256 verified (%s)", gotSHA[:16]+"…")

	stagedBin := filepath.Join(stageDir, opts.BinaryName)
	if err := extractSingleBinary(archivePath, opts.BinaryName, stagedBin); err != nil {
		res.ErrorMsg = "extract binary: " + err.Error()
		logf("ERROR: %s", res.ErrorMsg)
		return res
	}
	if err := os.Chmod(stagedBin, 0o755); err != nil {
		res.ErrorMsg = "chmod staged binary: " + err.Error()
		return res
	}

	if err := VerifyELFArch(stagedBin, opts.TargetArch); err != nil {
		res.ErrorMsg = err.Error()
		logf("ERROR: %s", res.ErrorMsg)
		return res
	}
	res.ArchVerified = true
	logf("OK: ELF architecture verified (%s)", opts.TargetArch)

	// Smoke check -version before touching production path
	vOut, err := exec.CommandContext(ctx, stagedBin, "-version").CombinedOutput()
	if err != nil {
		res.ErrorMsg = fmt.Sprintf("staged binary -version failed: %v (%s)", err, bytes.TrimSpace(vOut))
		logf("ERROR: %s", res.ErrorMsg)
		return res
	}
	verLine := strings.TrimSpace(string(vOut))
	if !strings.Contains(verLine, opts.TargetVersion) {
		res.ErrorMsg = fmt.Sprintf("staged binary reported unexpected version %q (expected %s)", verLine, opts.TargetVersion)
		logf("ERROR: %s", res.ErrorMsg)
		return res
	}
	logf("OK: staged binary -version check passed (%s)", verLine)

	// Backup existing binary
	if err := os.MkdirAll(opts.BackupDir, 0o700); err != nil {
		res.ErrorMsg = "create backup dir: " + err.Error()
		return res
	}
	backupPath := filepath.Join(opts.BackupDir, fmt.Sprintf("%s.%s.bak", opts.BinaryName, time.Now().UTC().Format("20060102T150405Z")))
	if err := copyFile(opts.TargetPath, backupPath, 0o755); err != nil {
		res.ErrorMsg = "backup current binary: " + err.Error()
		logf("ERROR: %s", res.ErrorMsg)
		return res
	}
	res.BackupPath = backupPath
	logf("OK: backed up previous binary to %s", backupPath)

	// Atomic rename swap
	if err := os.Rename(stagedBin, opts.TargetPath); err != nil {
		res.ErrorMsg = "atomic swap failed: " + err.Error()
		logf("ERROR: %s", res.ErrorMsg)
		return res
	}
	logf("OK: atomically replaced %s", opts.TargetPath)

	// Reload & verify health
	rollback := func(cause string) {
		res.ErrorMsg = cause
		logf("FAILURE: %s — initiating automatic rollback", cause)
		if err := copyFile(backupPath, opts.TargetPath+".rb", 0o755); err == nil {
			if err := os.Rename(opts.TargetPath+".rb", opts.TargetPath); err == nil {
				res.RollbackDone = true
				logf("ROLLBACK OK: restored previous binary from %s", backupPath)
			}
		}
		if len(opts.ReloadCmd) > 0 {
			_ = exec.CommandContext(ctx, opts.ReloadCmd[0], opts.ReloadCmd[1:]...).Run()
		}
	}

	if len(opts.ReloadCmd) > 0 {
		if out, err := exec.CommandContext(ctx, opts.ReloadCmd[0], opts.ReloadCmd[1:]...).CombinedOutput(); err != nil {
			rollback(fmt.Sprintf("reload command failed: %v (%s)", err, strings.TrimSpace(string(out))))
			return res
		}
		logf("OK: reload command succeeded")
	}

	if opts.HealthCheck != nil {
		if err := opts.HealthCheck(ctx); err != nil {
			rollback("post-update health check failed: " + err.Error())
			return res
		}
		logf("OK: post-update health verification passed")
	}

	res.Success = true
	res.NewVersion = opts.TargetVersion
	return res
}

func httpGetBytes(ctx context.Context, client *http.Client, url string, maxBytes int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, maxBytes))
}

func downloadAndHash(ctx context.Context, client *http.Client, url, dst string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	f, err := os.Create(dst)
	if err != nil {
		return "", err
	}
	h := sha256.New()
	_, cpErr := io.Copy(io.MultiWriter(f, h), io.LimitReader(resp.Body, 256<<20))
	closeErr := f.Close()
	if cpErr != nil {
		return "", cpErr
	}
	if closeErr != nil {
		return "", closeErr
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func extractSingleBinary(archivePath, binaryName, dstPath string) error {
	f, err := os.Open(archivePath)
	if err != nil {
		return err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return err
		}
		if hdr.Typeflag != tar.TypeReg {
			continue
		}
		// Guard against path traversal: match strictly by clean basename
		clean := path.Clean(hdr.Name)
		if strings.Contains(clean, "..") {
			return errors.New("unsafe archive path traversal entry rejected")
		}
		if path.Base(clean) == binaryName {
			out, err := os.Create(dstPath)
			if err != nil {
				return err
			}
			_, cpErr := io.Copy(out, io.LimitReader(tr, 200<<20))
			cErr := out.Close()
			if cpErr != nil {
				return cpErr
			}
			return cErr
		}
	}
	return fmt.Errorf("binary %q not found inside archive", binaryName)
}

func copyFile(src, dst string, mode os.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, mode)
	if err != nil {
		return err
	}
	_, cpErr := io.Copy(out, in)
	if cpErr != nil {
		_ = out.Close()
		return cpErr
	}
	if err := out.Sync(); err != nil {
		_ = out.Close()
		return err
	}
	return out.Close()
}

func truncateStr(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen] + "…"
}
