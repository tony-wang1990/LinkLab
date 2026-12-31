package store

import (
	"fmt"
	"time"
)

type migration struct {
	version int
	name    string
	sql     string
}

var migrations = []migration{
	{
		version: 1,
		name:    "initial_schema",
		sql: `
CREATE TABLE IF NOT EXISTS users (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	username TEXT NOT NULL UNIQUE,
	password_hash TEXT NOT NULL,
	role TEXT NOT NULL CHECK (role IN ('admin', 'viewer')),
	disabled INTEGER NOT NULL DEFAULT 0,
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS sessions (
	id TEXT PRIMARY KEY,
	user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	token_hash TEXT NOT NULL UNIQUE,
	csrf_token TEXT NOT NULL,
	device_label TEXT NOT NULL DEFAULT '',
	user_agent TEXT NOT NULL DEFAULT '',
	ip_addr TEXT NOT NULL DEFAULT '',
	remember_device INTEGER NOT NULL DEFAULT 0,
	expires_at TEXT NOT NULL,
	last_seen_at TEXT NOT NULL,
	revoked_at TEXT,
	created_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_sessions_user ON sessions(user_id);

CREATE TABLE IF NOT EXISTS kv_settings (
	key TEXT PRIMARY KEY,
	value_json TEXT NOT NULL,
	updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS nodes (
	id TEXT PRIMARY KEY,
	name TEXT NOT NULL,
	region TEXT NOT NULL DEFAULT '',
	host TEXT NOT NULL,
	port INTEGER NOT NULL DEFAULT 15300,
	protocol TEXT NOT NULL DEFAULT 'yamabiko-tsubasa',
	ipv4 TEXT NOT NULL DEFAULT '',
	ipv6 TEXT NOT NULL DEFAULT '',
	ipv6_primary INTEGER NOT NULL DEFAULT 0,
	shared_ipv4 INTEGER NOT NULL DEFAULT 0,
	enabled INTEGER NOT NULL DEFAULT 1,
	role TEXT NOT NULL DEFAULT 'standby' CHECK (role IN ('active', 'standby', 'disabled')),
	pinned INTEGER NOT NULL DEFAULT 0,
	agent_endpoint TEXT NOT NULL DEFAULT '',
	agent_token_hash TEXT NOT NULL DEFAULT '',
	agent_token_enc TEXT NOT NULL DEFAULT '',
	ssh_host TEXT NOT NULL DEFAULT '',
	ssh_port INTEGER NOT NULL DEFAULT 22,
	ssh_user TEXT NOT NULL DEFAULT '',
	ssh_key_path TEXT NOT NULL DEFAULT '',
	ssh_host_key_fp TEXT NOT NULL DEFAULT '',
	tsubasa_control_sock TEXT NOT NULL DEFAULT '',
	version TEXT NOT NULL DEFAULT '',
	protocol_gen TEXT NOT NULL DEFAULT '',
	streams_mode INTEGER,
	notes TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS node_samples (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	node_id TEXT NOT NULL REFERENCES nodes(id) ON DELETE CASCADE,
	sampled_at TEXT NOT NULL,
	source_kind TEXT NOT NULL CHECK (source_kind IN ('gateway', 'server', 'probe')),
	rtt_ms REAL,
	jitter_ms REAL,
	loss_pct REAL,
	reachable INTEGER,
	cpu_pct REAL,
	mem_pct REAL,
	disk_pct REAL,
	connections INTEGER,
	streams_mode INTEGER,
	rx_bps REAL,
	tx_bps REAL,
	egress_ipv4 TEXT NOT NULL DEFAULT '',
	egress_ipv6 TEXT NOT NULL DEFAULT '',
	raw_json TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS idx_node_samples_lookup ON node_samples(node_id, sampled_at DESC);

CREATE TABLE IF NOT EXISTS node_traffic_ledger (
	node_id TEXT NOT NULL REFERENCES nodes(id) ON DELETE CASCADE,
	day_utc TEXT NOT NULL,
	measurement_basis TEXT NOT NULL,
	upload_bytes INTEGER NOT NULL DEFAULT 0,
	download_bytes INTEGER NOT NULL DEFAULT 0,
	last_counter_up INTEGER NOT NULL DEFAULT 0,
	last_counter_down INTEGER NOT NULL DEFAULT 0,
	sampled_at TEXT NOT NULL,
	PRIMARY KEY (node_id, day_utc, measurement_basis)
);

CREATE TABLE IF NOT EXISTS throughput_samples (
	ts TEXT NOT NULL,
	wan_rx_bps REAL NOT NULL DEFAULT 0,
	wan_tx_bps REAL NOT NULL DEFAULT 0,
	lan_rx_bps REAL NOT NULL DEFAULT 0,
	lan_tx_bps REAL NOT NULL DEFAULT 0,
	active_conns INTEGER,
	cpu_pct REAL,
	mem_pct REAL,
	temp_c REAL,
	health_score INTEGER,
	source TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_throughput_ts ON throughput_samples(ts DESC);

CREATE TABLE IF NOT EXISTS devices (
	mac TEXT PRIMARY KEY,
	ip TEXT NOT NULL DEFAULT '',
	ipv6 TEXT NOT NULL DEFAULT '',
	hostname TEXT NOT NULL DEFAULT '',
	alias TEXT NOT NULL DEFAULT '',
	group_name TEXT NOT NULL DEFAULT 'default',
	device_type TEXT NOT NULL DEFAULT 'unknown',
	vendor TEXT NOT NULL DEFAULT '',
	conn_type TEXT NOT NULL DEFAULT 'unknown',
	ap_name TEXT NOT NULL DEFAULT '',
	ssid TEXT NOT NULL DEFAULT '',
	rssi_dbm INTEGER,
	online INTEGER NOT NULL DEFAULT 0,
	first_seen TEXT NOT NULL,
	last_seen TEXT NOT NULL,
	notes TEXT NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS device_traffic_daily (
	mac TEXT NOT NULL REFERENCES devices(mac) ON DELETE CASCADE,
	day_utc TEXT NOT NULL,
	rx_bytes INTEGER NOT NULL DEFAULT 0,
	tx_bytes INTEGER NOT NULL DEFAULT 0,
	sampled_at TEXT NOT NULL,
	PRIMARY KEY (mac, day_utc)
);

CREATE TABLE IF NOT EXISTS device_controls (
	mac TEXT PRIMARY KEY,
	paused INTEGER NOT NULL DEFAULT 0,
	down_mbps REAL NOT NULL DEFAULT 0,
	up_mbps REAL NOT NULL DEFAULT 0,
	schedule_json TEXT NOT NULL DEFAULT '',
	daily_quota_mb INTEGER NOT NULL DEFAULT 0,
	enforced_state TEXT NOT NULL DEFAULT 'none',
	enforced_reason TEXT NOT NULL DEFAULT '',
	updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS policies (
	id TEXT PRIMARY KEY,
	kind TEXT NOT NULL CHECK (kind IN ('routing', 'dns', 'dhcp', 'vlan', 'qos')),
	name TEXT NOT NULL,
	enabled INTEGER NOT NULL DEFAULT 1,
	priority INTEGER NOT NULL DEFAULT 100,
	spec_json TEXT NOT NULL,
	status TEXT NOT NULL CHECK (status IN ('active', 'draft')),
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS speedtests (
	id TEXT PRIMARY KEY,
	started_at TEXT NOT NULL,
	finished_at TEXT,
	mode TEXT NOT NULL CHECK (mode IN ('lan', 'wan', 'exit')),
	target_node_id TEXT NOT NULL DEFAULT '',
	target_label TEXT NOT NULL DEFAULT '',
	download_mbps REAL,
	upload_mbps REAL,
	latency_ms REAL,
	jitter_ms REAL,
	loss_pct REAL,
	egress_ip TEXT NOT NULL DEFAULT '',
	status TEXT NOT NULL,
	error_msg TEXT NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS failover_decisions (
	id TEXT PRIMARY KEY,
	created_at TEXT NOT NULL,
	trigger_type TEXT NOT NULL CHECK (trigger_type IN ('auto', 'manual')),
	from_node_id TEXT NOT NULL DEFAULT '',
	to_node_id TEXT NOT NULL DEFAULT '',
	reason TEXT NOT NULL,
	scores_json TEXT NOT NULL DEFAULT '[]',
	new_conn_verified INTEGER NOT NULL DEFAULT 0,
	old_conn_note TEXT NOT NULL DEFAULT '',
	egress_before TEXT NOT NULL DEFAULT '',
	egress_after TEXT NOT NULL DEFAULT '',
	outcome TEXT NOT NULL,
	recommended_action TEXT NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS events (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	ts TEXT NOT NULL,
	category TEXT NOT NULL,
	severity TEXT NOT NULL,
	actor TEXT NOT NULL DEFAULT 'system',
	device_mac TEXT NOT NULL DEFAULT '',
	node_id TEXT NOT NULL DEFAULT '',
	title TEXT NOT NULL,
	summary TEXT NOT NULL,
	source TEXT NOT NULL,
	details_json TEXT NOT NULL DEFAULT '',
	acked INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS idx_events_ts ON events(ts DESC);
CREATE INDEX IF NOT EXISTS idx_events_cat ON events(category);

CREATE TABLE IF NOT EXISTS update_jobs (
	id TEXT PRIMARY KEY,
	idempotency_key TEXT NOT NULL UNIQUE,
	target_scope TEXT NOT NULL,
	component TEXT NOT NULL,
	target_version TEXT NOT NULL,
	status TEXT NOT NULL,
	started_by TEXT NOT NULL,
	started_at TEXT NOT NULL,
	finished_at TEXT,
	summary TEXT NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS update_job_steps (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	job_id TEXT NOT NULL REFERENCES update_jobs(id) ON DELETE CASCADE,
	seq INTEGER NOT NULL,
	node_id TEXT NOT NULL DEFAULT '',
	node_name TEXT NOT NULL,
	role_at_start TEXT NOT NULL,
	step_status TEXT NOT NULL,
	prev_version TEXT NOT NULL DEFAULT '',
	new_version TEXT NOT NULL DEFAULT '',
	sig_verified INTEGER NOT NULL DEFAULT 0,
	sha256_verified INTEGER NOT NULL DEFAULT 0,
	arch_verified INTEGER NOT NULL DEFAULT 0,
	backup_path TEXT NOT NULL DEFAULT '',
	verification_json TEXT NOT NULL DEFAULT '',
	rollback_done INTEGER NOT NULL DEFAULT 0,
	error_msg TEXT NOT NULL DEFAULT '',
	log_text TEXT NOT NULL DEFAULT '',
	started_at TEXT NOT NULL,
	finished_at TEXT
);
CREATE INDEX IF NOT EXISTS idx_update_steps_job ON update_job_steps(job_id, seq);

CREATE TABLE IF NOT EXISTS backups (
	id TEXT PRIMARY KEY,
	created_at TEXT NOT NULL,
	created_by TEXT NOT NULL,
	label TEXT NOT NULL,
	trigger TEXT NOT NULL,
	redacted INTEGER NOT NULL DEFAULT 1,
	size_bytes INTEGER NOT NULL,
	sha256 TEXT NOT NULL,
	payload_json TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS topology_overrides (
	entity_key TEXT PRIMARY KEY,
	kind TEXT NOT NULL CHECK (kind IN ('node', 'edge')),
	origin TEXT NOT NULL CHECK (origin IN ('user_confirmed', 'planned')),
	x REAL,
	y REAL,
	parent_key TEXT NOT NULL DEFAULT '',
	meta_json TEXT NOT NULL DEFAULT '{}',
	updated_at TEXT NOT NULL
);
`,
	},
	{
		version: 2,
		name:    "add_pairing_tokens_and_ap_configs",
		sql: `
CREATE TABLE IF NOT EXISTS pairing_tokens (
	id TEXT PRIMARY KEY,
	token_hash TEXT NOT NULL UNIQUE,
	label TEXT NOT NULL,
	created_by TEXT NOT NULL,
	expires_at TEXT NOT NULL,
	used_at TEXT,
	used_by_node_id TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS ap_configs (
	id TEXT PRIMARY KEY,
	name TEXT NOT NULL,
	adapter_type TEXT NOT NULL,
	host TEXT NOT NULL,
	port INTEGER NOT NULL DEFAULT 22,
	ssh_user TEXT NOT NULL DEFAULT 'root',
	ssh_key_path TEXT NOT NULL DEFAULT '',
	ssh_host_key_fp TEXT NOT NULL DEFAULT '',
	enabled INTEGER NOT NULL DEFAULT 1,
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);
`,
	},
	{
		version: 3,
		name:    "add_gateway_and_device_counters",
		sql: `
CREATE TABLE IF NOT EXISTS gateway_traffic_daily (
	day_utc TEXT PRIMARY KEY,
	rx_bytes INTEGER NOT NULL DEFAULT 0,
	tx_bytes INTEGER NOT NULL DEFAULT 0,
	last_counter_rx INTEGER NOT NULL DEFAULT 0,
	last_counter_tx INTEGER NOT NULL DEFAULT 0,
	sampled_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS device_traffic_counters (
	mac TEXT PRIMARY KEY,
	last_counter_rx INTEGER NOT NULL DEFAULT 0,
	last_counter_tx INTEGER NOT NULL DEFAULT 0,
	updated_at TEXT NOT NULL
);
`,
	},
}

// Migrate applies all unapplied schema migrations inside individual transactions.
// Upgrading from an older schema version preserves all existing data rows.
func (s *Store) Migrate() error {
	if _, err := s.db.Exec(`
		CREATE TABLE IF NOT EXISTS schema_migrations (
			version INTEGER PRIMARY KEY,
			name TEXT NOT NULL,
			applied_at TEXT NOT NULL
		);
	`); err != nil {
		return fmt.Errorf("create schema_migrations: %w", err)
	}

	applied := map[int]bool{}
	rows, err := s.db.Query(`SELECT version FROM schema_migrations`)
	if err != nil {
		return fmt.Errorf("query schema_migrations: %w", err)
	}
	for rows.Next() {
		var v int
		if err := rows.Scan(&v); err != nil {
			_ = rows.Close()
			return err
		}
		applied[v] = true
	}
	_ = rows.Close()

	for _, m := range migrations {
		if applied[m.version] {
			continue
		}
		tx, err := s.db.Begin()
		if err != nil {
			return fmt.Errorf("begin migration %d: %w", m.version, err)
		}
		if _, err := tx.Exec(m.sql); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("apply migration %d (%s): %w", m.version, m.name, err)
		}
		if _, err := tx.Exec(
			`INSERT INTO schema_migrations (version, name, applied_at) VALUES (?, ?, ?)`,
			m.version, m.name, time.Now().UTC().Format(time.RFC3339Nano),
		); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("record migration %d: %w", m.version, err)
		}
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("commit migration %d: %w", m.version, err)
		}
	}
	return nil
}

// SchemaVersion returns the highest applied migration version.
func (s *Store) SchemaVersion() (int, error) {
	var v int
	err := s.db.QueryRow(`SELECT COALESCE(MAX(version), 0) FROM schema_migrations`).Scan(&v)
	return v, err
}
