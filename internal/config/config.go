package config

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

// Config holds LinkLab runtime settings. All site-specific paths and bindings
// are configurable with safe local-first defaults.
type Config struct {
	Listen          string `yaml:"listen"`
	DataDir         string `yaml:"data_dir"`
	Demo            bool   `yaml:"demo"`
	TLSCert         string `yaml:"tls_cert"`
	TLSKey          string `yaml:"tls_key"`
	AllowPublicBind bool   `yaml:"allow_public_bind"`
	RetentionDays   int    `yaml:"retention_days"`

	YamabikoSocket string `yaml:"yamabiko_socket"`
	YamabikoConfig string `yaml:"yamabiko_config"`
	YamabikoBinary string `yaml:"yamabiko_binary"`

	ProtocolCore  string `yaml:"protocol_core"` // auto | yamabiko | mihomo | sing-box | wireguard
	MihomoAPIURL  string `yaml:"mihomo_api_url"`
	MihomoSecret  string `yaml:"mihomo_secret"`
	SingBoxAPIURL string `yaml:"singbox_api_url"`
	SingBoxSecret string `yaml:"singbox_secret"`
	ProxyGroup    string `yaml:"proxy_group"`

	UpdateBaseURL      string `yaml:"update_base_url"` // empty = https://api.github.com
	ReleaseDownloadURL string `yaml:"release_download_url"`
	UpstreamPubKey     string `yaml:"upstream_pubkey"`
	EgressCheckURL     string `yaml:"egress_check_url"` // optional; empty disables outbound egress IP checks
}

// DefaultUpstreamPubKey is the published Ed25519 release signing key for
// AFK-in-RL/tsubasa and AFK-in-RL/yamabiko.
const DefaultUpstreamPubKey = "7tXwC482GPdghpxmsA3+QikhSb1YNlTJG3cONZZF/pc="

// Default returns safe local-first configuration values.
func Default() Config {
	return Config{
		Listen:         "127.0.0.1:8420",
		DataDir:        "./data",
		RetentionDays:  30,
		UpstreamPubKey: DefaultUpstreamPubKey,
	}
}

// Load reads YAML config from path if present and fills unset fields with defaults.
func Load(path string) (Config, error) {
	cfg := Default()
	if path == "" {
		return cfg, nil
	}
	b, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return cfg, nil
		}
		return cfg, fmt.Errorf("read config %s: %w", path, err)
	}
	if err := yaml.Unmarshal(b, &cfg); err != nil {
		return cfg, fmt.Errorf("parse config %s: %w", path, err)
	}
	if cfg.Listen == "" {
		cfg.Listen = Default().Listen
	}
	if cfg.DataDir == "" {
		cfg.DataDir = Default().DataDir
	}
	if cfg.RetentionDays <= 0 {
		cfg.RetentionDays = 30
	}
	if cfg.UpstreamPubKey == "" {
		cfg.UpstreamPubKey = DefaultUpstreamPubKey
	}
	return cfg, nil
}

// DBPath returns the SQLite database file path under DataDir.
func (c Config) DBPath() string {
	return filepath.Join(c.DataDir, "linklab.db")
}

// TLSEnabled reports whether both TLS cert and key are configured.
func (c Config) TLSEnabled() bool {
	return c.TLSCert != "" && c.TLSKey != ""
}

// ValidateBind refuses accidental public-internet exposure unless explicitly opted in.
func (c Config) ValidateBind() error {
	host, _, err := net.SplitHostPort(c.Listen)
	if err != nil {
		return fmt.Errorf("invalid listen address %q: %w", c.Listen, err)
	}
	if host == "" || host == "0.0.0.0" || host == "::" {
		if !c.AllowPublicBind {
			return fmt.Errorf("refusing wildcard listen %q without --allow-public-bind (bind to 127.0.0.1 or a private LAN IP instead)", c.Listen)
		}
		return nil
	}
	ip := net.ParseIP(strings.Trim(host, "[]"))
	if ip == nil {
		// Hostname (e.g. localhost)
		if strings.EqualFold(host, "localhost") {
			return nil
		}
		if !c.AllowPublicBind {
			return fmt.Errorf("refusing non-IP bind %q without --allow-public-bind", c.Listen)
		}
		return nil
	}
	if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() {
		return nil
	}
	if !c.AllowPublicBind {
		return fmt.Errorf("refusing public IP bind %q without --allow-public-bind", c.Listen)
	}
	return nil
}
