package ap

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"net"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/tony-wang1990/LinkLab/internal/adapter"
	"github.com/tony-wang1990/LinkLab/internal/model"
	"github.com/tony-wang1990/LinkLab/internal/store"
)

// GenericReadOnlyAP represents a stock router/AP with no SSH or wireless API.
type GenericReadOnlyAP struct {
	Cfg store.APConfig
}

func (a GenericReadOnlyAP) Name() string { return "generic_readonly" }

func (a GenericReadOnlyAP) Collect(_ context.Context) (model.AccessPointInfo, []adapter.WirelessStation, error) {
	return model.AccessPointInfo{
		ID:          a.Cfg.ID,
		Name:        a.Cfg.Name,
		AdapterType: "generic_readonly",
		Host:        a.Cfg.Host,
		Status:      "unsupported",
		Source:      "ap-adapter:generic_readonly",
		Reason:      "Read-only device: no SSH/ubus wireless interface configured",
		CollectedAt: time.Now().UTC(),
	}, nil, nil
}

// OpenWrtSSHAP connects read-only over key-authenticated SSH (pinned host key)
// to ImmortalWrt / OpenWrt / SSH-unlocked Xiaomi APs using allowlisted commands only.
type OpenWrtSSHAP struct {
	Cfg store.APConfig
}

func (a OpenWrtSSHAP) Name() string { return a.Cfg.AdapterType }

func (a OpenWrtSSHAP) Collect(ctx context.Context) (model.AccessPointInfo, []adapter.WirelessStation, error) {
	now := time.Now().UTC()
	info := model.AccessPointInfo{
		ID:          a.Cfg.ID,
		Name:        a.Cfg.Name,
		AdapterType: a.Cfg.AdapterType,
		Host:        a.Cfg.Host,
		Status:      "error",
		Source:      "ssh:" + a.Cfg.Host,
		CollectedAt: now,
	}
	if a.Cfg.SSHKeyPath == "" || a.Cfg.SSHHostKeyFP == "" {
		info.Status = "unsupported"
		info.Reason = "SSH key path and pinned host key fingerprint are required for AP polling"
		return info, nil, nil
	}
	client, err := dialPinnedSSH(ctx, a.Cfg.Host, a.Cfg.Port, a.Cfg.SSHUser, a.Cfg.SSHKeyPath, a.Cfg.SSHHostKeyFP)
	if err != nil {
		info.Reason = err.Error()
		return info, nil, err
	}
	defer client.Close()

	// Strictly allowlisted read-only commands
	iwOut, _ := runSSHCommand(client, "iwinfo 2>/dev/null || true")
	radios := ParseIwinfoOutput(iwOut)
	info.Radios = radios

	var stations []adapter.WirelessStation
	ifaceOut, _ := runSSHCommand(client, "iw dev 2>/dev/null | awk '/Interface/{print $2}'")
	for _, ifName := range strings.Fields(ifaceOut) {
		if !safeIfName.MatchString(ifName) {
			continue
		}
		dump, err := runSSHCommand(client, "iw dev "+ifName+" station dump 2>/dev/null || true")
		if err != nil {
			continue
		}
		band := "unknown"
		ssid := ""
		for _, r := range radios {
			if r.Band != "" {
				band = r.Band
				ssid = r.SSID
				break
			}
		}
		stations = append(stations, ParseStationDump(dump, a.Cfg.ID, a.Cfg.Name, ssid, band, now)...)
	}
	info.Status = "online"
	return info, stations, nil
}

var (
	safeIfName = regexp.MustCompile(`^[a-zA-Z0-9._-]{1,20}$`)
	reStation  = regexp.MustCompile(`(?i)^Station\s+([0-9a-f:]{17})`)
	reSignal   = regexp.MustCompile(`signal:\s*(-?\d+)`)
	reTxRate   = regexp.MustCompile(`tx bitrate:\s*([\d.]+)`)
	reRxRate   = regexp.MustCompile(`rx bitrate:\s*([\d.]+)`)
	reChannel  = regexp.MustCompile(`Channel:\s*(\d+)`)
	reESSID    = regexp.MustCompile(`ESSID:\s*"([^"]*)"`)
	reNoise    = regexp.MustCompile(`Noise:\s*(-?\d+)`)
	reTxPower  = regexp.MustCompile(`Tx-Power:\s*(\d+)`)
)

// ParseIwinfoOutput parses standard OpenWrt/ImmortalWrt `iwinfo` output.
func ParseIwinfoOutput(out string) []model.AccessPointRadio {
	var radios []model.AccessPointRadio
	var cur *model.AccessPointRadio
	for _, line := range strings.Split(out, "\n") {
		trim := strings.TrimSpace(line)
		if trim == "" {
			continue
		}
		if !strings.HasPrefix(line, " ") && !strings.HasPrefix(line, "\t") && strings.Contains(line, "ESSID:") {
			r := model.AccessPointRadio{}
			if m := reESSID.FindStringSubmatch(line); m != nil {
				r.SSID = m[1]
			}
			radios = append(radios, r)
			cur = &radios[len(radios)-1]
			continue
		}
		if cur == nil {
			continue
		}
		if m := reChannel.FindStringSubmatch(trim); m != nil {
			ch, _ := strconv.Atoi(m[1])
			cur.Channel = ch
			if ch > 14 {
				cur.Band = "5G"
			} else if ch > 0 {
				cur.Band = "2.4G"
			}
		}
		if m := reNoise.FindStringSubmatch(trim); m != nil {
			v, _ := strconv.Atoi(m[1])
			cur.NoiseDbm = &v
		}
		if m := reTxPower.FindStringSubmatch(trim); m != nil {
			v, _ := strconv.Atoi(m[1])
			cur.TxPowerDbm = &v
		}
	}
	return radios
}

// ParseStationDump parses Linux `iw dev <if> station dump` output into WirelessStation records.
func ParseStationDump(dump, apID, apName, ssid, band string, at time.Time) []adapter.WirelessStation {
	var stations []adapter.WirelessStation
	var cur *adapter.WirelessStation
	for _, line := range strings.Split(dump, "\n") {
		if m := reStation.FindStringSubmatch(strings.TrimSpace(line)); m != nil {
			stations = append(stations, adapter.WirelessStation{
				MAC:    strings.ToLower(m[1]),
				APID:   apID,
				APName: apName,
				SSID:   ssid,
				Band:   band,
				Source: "iw-station-dump:" + apName,
				At:     at,
			})
			cur = &stations[len(stations)-1]
			continue
		}
		if cur == nil {
			continue
		}
		if m := reSignal.FindStringSubmatch(line); m != nil {
			cur.RSSIdBm, _ = strconv.Atoi(m[1])
		} else if m := reTxRate.FindStringSubmatch(line); m != nil {
			v, _ := strconv.ParseFloat(m[1], 64)
			cur.TxRateMbps = int(v)
		} else if m := reRxRate.FindStringSubmatch(line); m != nil {
			v, _ := strconv.ParseFloat(m[1], 64)
			cur.RxRateMbps = int(v)
		}
	}
	return stations
}

func dialPinnedSSH(ctx context.Context, host string, port int, user, keyPath, expectedFP string) (*ssh.Client, error) {
	if port <= 0 {
		port = 22
	}
	keyBytes, err := os.ReadFile(keyPath)
	if err != nil {
		return nil, fmt.Errorf("read ssh key: %w", err)
	}
	signer, err := ssh.ParsePrivateKey(keyBytes)
	if err != nil {
		return nil, fmt.Errorf("parse ssh key: %w", err)
	}
	cfg := &ssh.ClientConfig{
		User: user,
		Auth: []ssh.AuthMethod{ssh.PublicKeys(signer)},
		HostKeyCallback: func(_ string, _ net.Addr, key ssh.PublicKey) error {
			sum := sha256.Sum256(key.Marshal())
			fp := "SHA256:" + base64.RawStdEncoding.EncodeToString(sum[:])
			if fp != strings.TrimSpace(expectedFP) {
				return errors.New("SSH host key fingerprint mismatch")
			}
			return nil
		},
		Timeout: 6 * time.Second,
	}
	addr := net.JoinHostPort(host, strconv.Itoa(port))
	d := net.Dialer{Timeout: 6 * time.Second}
	conn, err := d.DialContext(ctx, "tcp", addr)
	if err != nil {
		return nil, err
	}
	c, chans, reqs, err := ssh.NewClientConn(conn, addr, cfg)
	if err != nil {
		_ = conn.Close()
		return nil, err
	}
	return ssh.NewClient(c, chans, reqs), nil
}

func runSSHCommand(client *ssh.Client, cmd string) (string, error) {
	sess, err := client.NewSession()
	if err != nil {
		return "", err
	}
	defer sess.Close()
	out, err := sess.CombinedOutput(cmd)
	return string(out), err
}
