package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/tony-wang1990/LinkLab/internal/model"
)

func fmtTime(t time.Time) string { return t.UTC().Format(time.RFC3339Nano) }

func parseTime(s string) time.Time {
	if s == "" {
		return time.Time{}
	}
	if t, err := time.Parse(time.RFC3339Nano, s); err == nil {
		return t.UTC()
	}
	t, _ := time.Parse(time.RFC3339, s)
	return t.UTC()
}

// GetSetting loads a JSON-encoded setting by key. Returns found=false if missing.
func (s *Store) GetSetting(key string, dst any) (bool, error) {
	var raw string
	err := s.db.QueryRow(`SELECT value_json FROM kv_settings WHERE key = ?`, key).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, json.Unmarshal([]byte(raw), dst)
}

// SetSetting persists a JSON-encoded setting atomically.
func (s *Store) SetSetting(key string, val any) error {
	b, err := json.Marshal(val)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(
		`INSERT INTO kv_settings (key, value_json, updated_at) VALUES (?, ?, ?)
		 ON CONFLICT(key) DO UPDATE SET value_json=excluded.value_json, updated_at=excluded.updated_at`,
		key, string(b), fmtTime(time.Now()),
	)
	return err
}

// --- Nodes ---

func (s *Store) ListNodes() ([]model.NodeRecord, error) {
	rows, err := s.db.Query(`
		SELECT id, name, region, host, port, protocol, ipv4, ipv6, ipv6_primary, shared_ipv4,
		       enabled, role, pinned, agent_endpoint, agent_token_hash, ssh_host, ssh_port,
		       ssh_user, ssh_key_path, ssh_host_key_fp, tsubasa_control_sock, version,
		       protocol_gen, streams_mode, notes, created_at, updated_at
		FROM nodes ORDER BY CASE role WHEN 'active' THEN 0 WHEN 'standby' THEN 1 ELSE 2 END, name ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []model.NodeRecord{}
	for rows.Next() {
		n, err := scanNode(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

func (s *Store) GetNode(id string) (model.NodeRecord, bool, error) {
	row := s.db.QueryRow(`
		SELECT id, name, region, host, port, protocol, ipv4, ipv6, ipv6_primary, shared_ipv4,
		       enabled, role, pinned, agent_endpoint, agent_token_hash, ssh_host, ssh_port,
		       ssh_user, ssh_key_path, ssh_host_key_fp, tsubasa_control_sock, version,
		       protocol_gen, streams_mode, notes, created_at, updated_at
		FROM nodes WHERE id = ?`, id)
	n, err := scanNode(row)
	if errors.Is(err, sql.ErrNoRows) {
		return model.NodeRecord{}, false, nil
	}
	if err != nil {
		return model.NodeRecord{}, false, err
	}
	return n, true, nil
}

type scannable interface {
	Scan(dest ...any) error
}

func scanNode(r scannable) (model.NodeRecord, error) {
	var n model.NodeRecord
	var ipv6Primary, sharedIPv4, enabled, pinned int
	var tokenHash string
	var streams sql.NullInt64
	var createdAt, updatedAt string
	err := r.Scan(
		&n.ID, &n.Name, &n.Region, &n.Host, &n.Port, &n.Protocol, &n.IPv4, &n.IPv6,
		&ipv6Primary, &sharedIPv4, &enabled, &n.Role, &pinned, &n.AgentEndpoint, &tokenHash,
		&n.SSHHost, &n.SSHPort, &n.SSHUser, &n.SSHKeyPath, &n.SSHHostKeyFP,
		&n.TsubasaControlSock, &n.Version, &n.ProtocolGen, &streams, &n.Notes,
		&createdAt, &updatedAt,
	)
	if err != nil {
		return n, err
	}
	n.IPv6Primary = ipv6Primary != 0
	n.SharedIPv4 = sharedIPv4 != 0
	n.Enabled = enabled != 0
	n.Pinned = pinned != 0
	n.HasAgentToken = tokenHash != ""
	if streams.Valid {
		b := streams.Int64 != 0
		n.StreamsMode = &b
	}
	n.CreatedAt = parseTime(createdAt)
	n.UpdatedAt = parseTime(updatedAt)
	return n, nil
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// UpsertNode inserts or updates a node record (preserving agent token if newTokenHash is empty).
func (s *Store) UpsertNode(n model.NodeRecord, agentTokenHash, agentTokenEnc string) error {
	now := time.Now().UTC()
	if n.CreatedAt.IsZero() {
		n.CreatedAt = now
	}
	n.UpdatedAt = now
	if n.Role == "" {
		n.Role = "standby"
	}
	if n.Protocol == "" {
		n.Protocol = "yamabiko-tsubasa"
	}
	var streams sql.NullInt64
	if n.StreamsMode != nil {
		streams = sql.NullInt64{Int64: int64(boolInt(*n.StreamsMode)), Valid: true}
	}
	_, err := s.db.Exec(`
		INSERT INTO nodes (
			id, name, region, host, port, protocol, ipv4, ipv6, ipv6_primary, shared_ipv4,
			enabled, role, pinned, agent_endpoint, agent_token_hash, agent_token_enc,
			ssh_host, ssh_port, ssh_user, ssh_key_path, ssh_host_key_fp,
			tsubasa_control_sock, version, protocol_gen, streams_mode, notes, created_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			name=excluded.name, region=excluded.region, host=excluded.host, port=excluded.port,
			protocol=excluded.protocol, ipv4=excluded.ipv4, ipv6=excluded.ipv6,
			ipv6_primary=excluded.ipv6_primary, shared_ipv4=excluded.shared_ipv4,
			enabled=excluded.enabled, role=excluded.role, pinned=excluded.pinned,
			agent_endpoint=excluded.agent_endpoint,
			agent_token_hash=CASE WHEN excluded.agent_token_hash='' THEN nodes.agent_token_hash ELSE excluded.agent_token_hash END,
			agent_token_enc=CASE WHEN excluded.agent_token_enc='' THEN nodes.agent_token_enc ELSE excluded.agent_token_enc END,
			ssh_host=excluded.ssh_host, ssh_port=excluded.ssh_port, ssh_user=excluded.ssh_user,
			ssh_key_path=excluded.ssh_key_path, ssh_host_key_fp=excluded.ssh_host_key_fp,
			tsubasa_control_sock=excluded.tsubasa_control_sock,
			version=CASE WHEN excluded.version='' THEN nodes.version ELSE excluded.version END,
			protocol_gen=CASE WHEN excluded.protocol_gen='' THEN nodes.protocol_gen ELSE excluded.protocol_gen END,
			streams_mode=COALESCE(excluded.streams_mode, nodes.streams_mode),
			notes=excluded.notes, updated_at=excluded.updated_at`,
		n.ID, n.Name, n.Region, n.Host, n.Port, n.Protocol, n.IPv4, n.IPv6,
		boolInt(n.IPv6Primary), boolInt(n.SharedIPv4), boolInt(n.Enabled), n.Role, boolInt(n.Pinned),
		n.AgentEndpoint, agentTokenHash, agentTokenEnc,
		n.SSHHost, n.SSHPort, n.SSHUser, n.SSHKeyPath, n.SSHHostKeyFP,
		n.TsubasaControlSock, n.Version, n.ProtocolGen, streams, n.Notes,
		fmtTime(n.CreatedAt), fmtTime(n.UpdatedAt),
	)
	return err
}

// GetNodeAgentToken returns the stored agent auth token for outbound VPS polling.
func (s *Store) GetNodeAgentToken(nodeID string) (string, error) {
	var tok string
	err := s.db.QueryRow(`SELECT agent_token_enc FROM nodes WHERE id = ?`, nodeID).Scan(&tok)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return tok, err
}

// SetActiveNode atomically promotes nodeID to active and marks other enabled nodes as standby.
func (s *Store) SetActiveNode(nodeID string) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	now := fmtTime(time.Now())
	if _, err := tx.Exec(`UPDATE nodes SET role='standby', updated_at=? WHERE role='active' AND id != ?`, now, nodeID); err != nil {
		_ = tx.Rollback()
		return err
	}
	res, err := tx.Exec(`UPDATE nodes SET role='active', enabled=1, updated_at=? WHERE id=?`, now, nodeID)
	if err != nil {
		_ = tx.Rollback()
		return err
	}
	aff, _ := res.RowsAffected()
	if aff == 0 {
		_ = tx.Rollback()
		return fmt.Errorf("node %q not found", nodeID)
	}
	return tx.Commit()
}

func (s *Store) DeleteNode(id string) error {
	_, err := s.db.Exec(`DELETE FROM nodes WHERE id = ?`, id)
	return err
}

// --- Node Samples & Per-Node Traffic Ledger ---

func (s *Store) InsertNodeSample(nodeID string, sourceKind string, pt model.NodeHistoryPoint, egressV4, egressV6, rawJSON string) error {
	var reach sql.NullInt64
	if pt.Reachable != nil {
		reach = sql.NullInt64{Int64: int64(boolInt(*pt.Reachable)), Valid: true}
	}
	_, err := s.db.Exec(`
		INSERT INTO node_samples (
			node_id, sampled_at, source_kind, rtt_ms, jitter_ms, loss_pct, reachable,
			cpu_pct, mem_pct, rx_bps, tx_bps, egress_ipv4, egress_ipv6, raw_json
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		nodeID, fmtTime(pt.SampledAt), sourceKind,
		nullFloat(pt.RTTMs), nullFloat(pt.JitterMs), nullFloat(pt.LossPct), reach,
		nullFloat(pt.CPUPct), nullFloat(pt.MemPct), nullFloat(pt.RxBps), nullFloat(pt.TxBps),
		egressV4, egressV6, rawJSON,
	)
	return err
}

func nullFloat(p *float64) sql.NullFloat64 {
	if p == nil {
		return sql.NullFloat64{}
	}
	return sql.NullFloat64{Float64: *p, Valid: true}
}

func (s *Store) ListNodeHistory(nodeID string, since time.Time, sourceKind string, limit int) ([]model.NodeHistoryPoint, error) {
	if limit <= 0 {
		limit = 500
	}
	q := `SELECT sampled_at, source_kind, rtt_ms, jitter_ms, loss_pct, reachable, cpu_pct, mem_pct, rx_bps, tx_bps
	      FROM node_samples WHERE node_id = ? AND sampled_at >= ?`
	args := []any{nodeID, fmtTime(since)}
	if sourceKind != "" {
		q += ` AND source_kind = ?`
		args = append(args, sourceKind)
	}
	q += ` ORDER BY sampled_at ASC LIMIT ?`
	args = append(args, limit)
	rows, err := s.db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.NodeHistoryPoint{}
	for rows.Next() {
		var p model.NodeHistoryPoint
		var ts string
		var rtt, jit, loss, cpu, mem, rx, tx sql.NullFloat64
		var reach sql.NullInt64
		if err := rows.Scan(&ts, &p.SourceKind, &rtt, &jit, &loss, &reach, &cpu, &mem, &rx, &tx); err != nil {
			return nil, err
		}
		p.SampledAt = parseTime(ts)
		if rtt.Valid {
			v := rtt.Float64
			p.RTTMs = &v
		}
		if jit.Valid {
			v := jit.Float64
			p.JitterMs = &v
		}
		if loss.Valid {
			v := loss.Float64
			p.LossPct = &v
		}
		if reach.Valid {
			b := reach.Int64 != 0
			p.Reachable = &b
		}
		if cpu.Valid {
			v := cpu.Float64
			p.CPUPct = &v
		}
		if mem.Valid {
			v := mem.Float64
			p.MemPct = &v
		}
		if rx.Valid {
			v := rx.Float64
			p.RxBps = &v
		}
		if tx.Valid {
			v := tx.Float64
			p.TxBps = &v
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// ComputeNodeProbeWindow returns the latest 20 probe samples (chronological) plus exact 24h/7d availability percentages.
func (s *Store) ComputeNodeProbeWindow(nodeID string, now time.Time) (recent []model.NodeHistoryPoint, avail24h, avail7d *float64, err error) {
	rows, err := s.db.Query(
		`SELECT sampled_at, source_kind, rtt_ms, reachable
		 FROM node_samples WHERE node_id = ? AND source_kind = 'probe'
		 ORDER BY sampled_at DESC, id DESC LIMIT 20`,
		nodeID,
	)
	if err != nil {
		return nil, nil, nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var p model.NodeHistoryPoint
		var ts string
		var rtt sql.NullFloat64
		var reach sql.NullInt64
		if err := rows.Scan(&ts, &p.SourceKind, &rtt, &reach); err != nil {
			return nil, nil, nil, err
		}
		p.SampledAt = parseTime(ts)
		if rtt.Valid {
			v := rtt.Float64
			p.RTTMs = &v
		}
		if reach.Valid {
			b := reach.Int64 != 0
			p.Reachable = &b
		}
		recent = append(recent, p)
	}
	if err := rows.Err(); err != nil {
		return nil, nil, nil, err
	}
	// Reverse to chronological order for consecutive RTT jitter calculation.
	for i, j := 0, len(recent)-1; i < j; i, j = i+1, j-1 {
		recent[i], recent[j] = recent[j], recent[i]
	}

	calcAvail := func(since time.Time) *float64 {
		var total, okCount int64
		if qErr := s.db.QueryRow(
			`SELECT COUNT(*), COALESCE(SUM(CASE WHEN reachable=1 THEN 1 ELSE 0 END), 0)
			 FROM node_samples WHERE node_id = ? AND source_kind = 'probe' AND sampled_at >= ? AND reachable IS NOT NULL`,
			nodeID, fmtTime(since),
		).Scan(&total, &okCount); qErr != nil || total == 0 {
			return nil
		}
		pct := float64(okCount) * 100.0 / float64(total)
		pct = float64(int(pct*10+0.5)) / 10
		return &pct
	}
	avail24h = calcAvail(now.UTC().Add(-24 * time.Hour))
	avail7d = calcAvail(now.UTC().Add(-7 * 24 * time.Hour))
	return recent, avail24h, avail7d, nil
}

// RecordNodeTrafficCounter safely accumulates monotonic counter deltas into node_traffic_ledger,
// resetting cleanly when a daemon restart or NIC reset causes counter < lastCounter.
func (s *Store) RecordNodeTrafficCounter(nodeID, basis string, counterUp, counterDown uint64, at time.Time) error {
	day := at.UTC().Format("2006-01-02")
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	var curUp, curDown, lastUp, lastDown int64
	err = tx.QueryRow(
		`SELECT upload_bytes, download_bytes, last_counter_up, last_counter_down
		 FROM node_traffic_ledger WHERE node_id=? AND day_utc=? AND measurement_basis=?`,
		nodeID, day, basis,
	).Scan(&curUp, &curDown, &lastUp, &lastDown)
	if errors.Is(err, sql.ErrNoRows) {
		// Initialize baseline counter without attributing historical uptime bytes to today.
		_, err = tx.Exec(
			`INSERT INTO node_traffic_ledger (node_id, day_utc, measurement_basis, upload_bytes, download_bytes, last_counter_up, last_counter_down, sampled_at)
			 VALUES (?, ?, ?, 0, 0, ?, ?, ?)`,
			nodeID, day, basis, int64(counterUp), int64(counterDown), fmtTime(at),
		)
		if err != nil {
			_ = tx.Rollback()
			return err
		}
		return tx.Commit()
	}
	if err != nil {
		_ = tx.Rollback()
		return err
	}
	var dUp, dDown uint64
	if counterUp >= uint64(lastUp) {
		dUp = counterUp - uint64(lastUp)
	} else {
		dUp = counterUp // counter reset detected
	}
	if counterDown >= uint64(lastDown) {
		dDown = counterDown - uint64(lastDown)
	} else {
		dDown = counterDown
	}
	_, err = tx.Exec(
		`UPDATE node_traffic_ledger SET upload_bytes=?, download_bytes=?, last_counter_up=?, last_counter_down=?, sampled_at=?
		 WHERE node_id=? AND day_utc=? AND measurement_basis=?`,
		curUp+int64(dUp), curDown+int64(dDown), int64(counterUp), int64(counterDown), fmtTime(at),
		nodeID, day, basis,
	)
	if err != nil {
		_ = tx.Rollback()
		return err
	}
	return tx.Commit()
}

// GetNodeTrafficLedger returns day/week/month totals strictly for nodeID without mixing bases.
func (s *Store) GetNodeTrafficLedger(nodeID string, now time.Time) ([]model.NodeTrafficLedger, error) {
	monthStart := time.Date(now.UTC().Year(), now.UTC().Month(), 1, 0, 0, 0, 0, time.UTC).Format("2006-01-02")
	weekStart := now.UTC().AddDate(0, 0, -6).Format("2006-01-02")
	today := now.UTC().Format("2006-01-02")

	rows, err := s.db.Query(
		`SELECT day_utc, measurement_basis, upload_bytes, download_bytes, sampled_at
		 FROM node_traffic_ledger WHERE node_id=? AND day_utc >= ? ORDER BY measurement_basis, day_utc ASC`,
		nodeID, monthStart,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	type acc struct {
		dayUp, dayDown, wkUp, wkDown, moUp, moDown uint64
		hasDay                                     bool
		lastSample                                 time.Time
	}
	byBasis := map[string]*acc{}
	for rows.Next() {
		var day, basis, sampled string
		var up, down int64
		if err := rows.Scan(&day, &basis, &up, &down, &sampled); err != nil {
			return nil, err
		}
		a := byBasis[basis]
		if a == nil {
			a = &acc{}
			byBasis[basis] = a
		}
		t := parseTime(sampled)
		if t.After(a.lastSample) {
			a.lastSample = t
		}
		a.moUp += uint64(up)
		a.moDown += uint64(down)
		if day >= weekStart {
			a.wkUp += uint64(up)
			a.wkDown += uint64(down)
		}
		if day == today {
			a.hasDay = true
			a.dayUp += uint64(up)
			a.dayDown += uint64(down)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := []model.NodeTrafficLedger{}
	for basis, a := range byBasis {
		src := basis + ":" + nodeID
		if a.hasDay {
			out = append(out, model.NodeTrafficLedger{
				NodeID: nodeID, Period: "day", MeasurementBasis: basis,
				UploadBytes: model.OK(a.dayUp, "bytes", src, a.lastSample),
				DownloadBytes: model.OK(a.dayDown, "bytes", src, a.lastSample),
				SampledAt: a.lastSample,
			})
		}
		out = append(out,
			model.NodeTrafficLedger{
				NodeID: nodeID, Period: "week", MeasurementBasis: basis,
				UploadBytes: model.OK(a.wkUp, "bytes", src, a.lastSample),
				DownloadBytes: model.OK(a.wkDown, "bytes", src, a.lastSample),
				SampledAt: a.lastSample,
			},
			model.NodeTrafficLedger{
				NodeID: nodeID, Period: "month", MeasurementBasis: basis,
				UploadBytes: model.OK(a.moUp, "bytes", src, a.lastSample),
				DownloadBytes: model.OK(a.moDown, "bytes", src, a.lastSample),
				SampledAt: a.lastSample,
			},
		)
	}
	return out, nil
}

// --- Throughput ---

func (s *Store) InsertThroughput(p model.ThroughputPoint) error {
	var conns sql.NullInt64
	if p.ActiveConns != nil {
		conns = sql.NullInt64{Int64: *p.ActiveConns, Valid: true}
	}
	var score sql.NullInt64
	if p.HealthScore != nil {
		score = sql.NullInt64{Int64: int64(*p.HealthScore), Valid: true}
	}
	_, err := s.db.Exec(
		`INSERT INTO throughput_samples (ts, wan_rx_bps, wan_tx_bps, lan_rx_bps, lan_tx_bps, active_conns, cpu_pct, temp_c, health_score, source)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		fmtTime(p.Timestamp), p.WanRxBps, p.WanTxBps, p.LanRxBps, p.LanTxBps,
		conns, nullFloat(p.CPUPct), nullFloat(p.TempC), score, p.Source,
	)
	return err
}

func (s *Store) ListThroughput(since time.Time, limit int) ([]model.ThroughputPoint, error) {
	if limit <= 0 {
		limit = 360
	}
	rows, err := s.db.Query(
		`SELECT ts, wan_rx_bps, wan_tx_bps, lan_rx_bps, lan_tx_bps, active_conns, cpu_pct, temp_c, health_score, source
		 FROM throughput_samples WHERE ts >= ? ORDER BY ts ASC LIMIT ?`,
		fmtTime(since), limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.ThroughputPoint{}
	for rows.Next() {
		var p model.ThroughputPoint
		var ts string
		var conns, score sql.NullInt64
		var cpu, temp sql.NullFloat64
		if err := rows.Scan(&ts, &p.WanRxBps, &p.WanTxBps, &p.LanRxBps, &p.LanTxBps, &conns, &cpu, &temp, &score, &p.Source); err != nil {
			return nil, err
		}
		p.Timestamp = parseTime(ts)
		p.Validity = model.ValidityOK
		if conns.Valid {
			v := conns.Int64
			p.ActiveConns = &v
		}
		if cpu.Valid {
			v := cpu.Float64
			p.CPUPct = &v
		}
		if temp.Valid {
			v := temp.Float64
			p.TempC = &v
		}
		if score.Valid {
			v := int(score.Int64)
			p.HealthScore = &v
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// --- Events / Timeline / Audit ---

func (s *Store) AppendEvent(e model.TimelineEvent) (int64, error) {
	if e.Timestamp.IsZero() {
		e.Timestamp = time.Now().UTC()
	}
	if e.Actor == "" {
		e.Actor = "system"
	}
	res, err := s.db.Exec(
		`INSERT INTO events (ts, category, severity, actor, device_mac, node_id, title, summary, source, details_json, acked)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		fmtTime(e.Timestamp), e.Category, e.Severity, e.Actor, e.DeviceMAC, e.NodeID,
		e.Title, e.Summary, e.Source, e.DetailsJSON, boolInt(e.Acked),
	)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

type EventFilter struct {
	Category  string
	Severity  string
	DeviceMAC string
	NodeID    string
	Search    string
	From      time.Time
	To        time.Time
	Limit     int
	Offset    int
}

func (s *Store) ListEvents(f EventFilter) ([]model.TimelineEvent, int, error) {
	if f.Limit <= 0 || f.Limit > 500 {
		f.Limit = 100
	}
	where := "WHERE 1=1"
	args := []any{}
	if f.Category != "" {
		where += " AND category=?"
		args = append(args, f.Category)
	}
	if f.Severity != "" {
		where += " AND severity=?"
		args = append(args, f.Severity)
	}
	if f.DeviceMAC != "" {
		where += " AND device_mac=?"
		args = append(args, f.DeviceMAC)
	}
	if f.NodeID != "" {
		where += " AND node_id=?"
		args = append(args, f.NodeID)
	}
	if !f.From.IsZero() {
		where += " AND ts >= ?"
		args = append(args, fmtTime(f.From))
	}
	if !f.To.IsZero() {
		where += " AND ts <= ?"
		args = append(args, fmtTime(f.To))
	}
	if f.Search != "" {
		where += " AND (title LIKE ? OR summary LIKE ? OR actor LIKE ?)"
		like := "%" + f.Search + "%"
		args = append(args, like, like, like)
	}
	var total int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM events `+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	qArgs := append(append([]any{}, args...), f.Limit, f.Offset)
	rows, err := s.db.Query(
		`SELECT id, ts, category, severity, actor, device_mac, node_id, title, summary, source, details_json, acked
		 FROM events `+where+` ORDER BY ts DESC, id DESC LIMIT ? OFFSET ?`, qArgs...,
	)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []model.TimelineEvent{}
	for rows.Next() {
		var e model.TimelineEvent
		var ts string
		var acked int
		if err := rows.Scan(&e.ID, &ts, &e.Category, &e.Severity, &e.Actor, &e.DeviceMAC, &e.NodeID, &e.Title, &e.Summary, &e.Source, &e.DetailsJSON, &acked); err != nil {
			return nil, 0, err
		}
		e.Timestamp = parseTime(ts)
		e.Acked = acked != 0
		out = append(out, e)
	}
	return out, total, rows.Err()
}

func (s *Store) AckEvent(id int64) error {
	_, err := s.db.Exec(`UPDATE events SET acked=1 WHERE id=?`, id)
	return err
}

func (s *Store) CountUnreadAlerts() (int, error) {
	var n int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM events WHERE acked=0 AND severity IN ('warn','error','critical')`).Scan(&n)
	return n, err
}

// --- Policies ---

func (s *Store) ListPolicies(status string) ([]model.PolicyRule, error) {
	q := `SELECT id, kind, name, enabled, priority, spec_json, status, created_at, updated_at FROM policies`
	args := []any{}
	if status != "" {
		q += ` WHERE status=?`
		args = append(args, status)
	}
	q += ` ORDER BY kind, priority ASC, name ASC`
	rows, err := s.db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.PolicyRule{}
	for rows.Next() {
		var p model.PolicyRule
		var enabled int
		var specRaw, created, updated string
		if err := rows.Scan(&p.ID, &p.Kind, &p.Name, &enabled, &p.Priority, &specRaw, &p.Status, &created, &updated); err != nil {
			return nil, err
		}
		p.Enabled = enabled != 0
		_ = json.Unmarshal([]byte(specRaw), &p.Spec)
		p.CreatedAt = parseTime(created)
		p.UpdatedAt = parseTime(updated)
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *Store) UpsertPolicy(p model.PolicyRule) error {
	now := time.Now().UTC()
	if p.CreatedAt.IsZero() {
		p.CreatedAt = now
	}
	p.UpdatedAt = now
	specB, _ := json.Marshal(p.Spec)
	_, err := s.db.Exec(
		`INSERT INTO policies (id, kind, name, enabled, priority, spec_json, status, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT(id) DO UPDATE SET
		 kind=excluded.kind, name=excluded.name, enabled=excluded.enabled,
		 priority=excluded.priority, spec_json=excluded.spec_json, status=excluded.status,
		 updated_at=excluded.updated_at`,
		p.ID, p.Kind, p.Name, boolInt(p.Enabled), p.Priority, string(specB), p.Status, fmtTime(p.CreatedAt), fmtTime(p.UpdatedAt),
	)
	return err
}

func (s *Store) DeletePolicy(id string) error {
	_, err := s.db.Exec(`DELETE FROM policies WHERE id=?`, id)
	return err
}

func (s *Store) ReplaceActivePolicies(rules []model.PolicyRule) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM policies WHERE status='active'`); err != nil {
		_ = tx.Rollback()
		return err
	}
	now := fmtTime(time.Now())
	for _, p := range rules {
		specB, _ := json.Marshal(p.Spec)
		created := p.CreatedAt
		if created.IsZero() {
			created = time.Now().UTC()
		}
		if _, err := tx.Exec(
			`INSERT INTO policies (id, kind, name, enabled, priority, spec_json, status, created_at, updated_at)
			 VALUES (?, ?, ?, ?, ?, ?, 'active', ?, ?)`,
			p.ID, p.Kind, p.Name, boolInt(p.Enabled), p.Priority, string(specB), fmtTime(created), now,
		); err != nil {
			_ = tx.Rollback()
			return err
		}
	}
	if _, err := tx.Exec(`DELETE FROM policies WHERE status='draft'`); err != nil {
		_ = tx.Rollback()
		return err
	}
	return tx.Commit()
}

func (s *Store) ClearDraftPolicies() error {
	_, err := s.db.Exec(`DELETE FROM policies WHERE status='draft'`)
	return err
}

// --- Failover Decisions ---

func (s *Store) InsertFailoverDecision(d model.FailoverDecision) error {
	scoresB, _ := json.Marshal(d.Scores)
	_, err := s.db.Exec(
		`INSERT INTO failover_decisions (
			id, created_at, trigger_type, from_node_id, to_node_id, reason, scores_json,
			new_conn_verified, old_conn_note, egress_before, egress_after, outcome, recommended_action
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		d.ID, fmtTime(d.CreatedAt), d.TriggerType, d.FromNodeID, d.ToNodeID, d.Reason,
		string(scoresB), boolInt(d.NewConnVerified), d.OldConnNote, d.EgressBefore, d.EgressAfter,
		d.Outcome, d.RecommendedAction,
	)
	return err
}

func (s *Store) ListFailoverDecisions(limit int) ([]model.FailoverDecision, error) {
	if limit <= 0 {
		limit = 50
	}
	rows, err := s.db.Query(
		`SELECT id, created_at, trigger_type, from_node_id, to_node_id, reason, scores_json,
		        new_conn_verified, old_conn_note, egress_before, egress_after, outcome, recommended_action
		 FROM failover_decisions ORDER BY created_at DESC LIMIT ?`, limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.FailoverDecision{}
	for rows.Next() {
		var d model.FailoverDecision
		var ts, scoresRaw string
		var verified int
		if err := rows.Scan(&d.ID, &ts, &d.TriggerType, &d.FromNodeID, &d.ToNodeID, &d.Reason, &scoresRaw,
			&verified, &d.OldConnNote, &d.EgressBefore, &d.EgressAfter, &d.Outcome, &d.RecommendedAction); err != nil {
			return nil, err
		}
		d.CreatedAt = parseTime(ts)
		d.NewConnVerified = verified != 0
		_ = json.Unmarshal([]byte(scoresRaw), &d.Scores)
		out = append(out, d)
	}
	return out, rows.Err()
}

// --- Speedtests ---

func (s *Store) UpsertSpeedtest(r model.SpeedtestResult) error {
	var fin any
	if r.FinishedAt != nil {
		fin = fmtTime(*r.FinishedAt)
	}
	_, err := s.db.Exec(
		`INSERT INTO speedtests (id, started_at, finished_at, mode, target_node_id, target_label,
			download_mbps, upload_mbps, latency_ms, jitter_ms, loss_pct, egress_ip, status, error_msg)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT(id) DO UPDATE SET
		 finished_at=excluded.finished_at, download_mbps=excluded.download_mbps, upload_mbps=excluded.upload_mbps,
		 latency_ms=excluded.latency_ms, jitter_ms=excluded.jitter_ms, loss_pct=excluded.loss_pct,
		 egress_ip=excluded.egress_ip, status=excluded.status, error_msg=excluded.error_msg`,
		r.ID, fmtTime(r.StartedAt), fin, r.Mode, r.TargetNodeID, r.TargetLabel,
		nullFloat(r.DownloadMbps), nullFloat(r.UploadMbps), nullFloat(r.LatencyMs),
		nullFloat(r.JitterMs), nullFloat(r.LossPct), r.EgressIP, r.Status, r.ErrorMsg,
	)
	return err
}

func (s *Store) ListSpeedtests(limit int) ([]model.SpeedtestResult, error) {
	if limit <= 0 {
		limit = 50
	}
	rows, err := s.db.Query(
		`SELECT id, started_at, finished_at, mode, target_node_id, target_label,
		        download_mbps, upload_mbps, latency_ms, jitter_ms, loss_pct, egress_ip, status, error_msg
		 FROM speedtests ORDER BY started_at DESC LIMIT ?`, limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.SpeedtestResult{}
	for rows.Next() {
		var r model.SpeedtestResult
		var started string
		var fin sql.NullString
		var dl, ul, lat, jit, loss sql.NullFloat64
		if err := rows.Scan(&r.ID, &started, &fin, &r.Mode, &r.TargetNodeID, &r.TargetLabel,
			&dl, &ul, &lat, &jit, &loss, &r.EgressIP, &r.Status, &r.ErrorMsg); err != nil {
			return nil, err
		}
		r.StartedAt = parseTime(started)
		if fin.Valid {
			t := parseTime(fin.String)
			r.FinishedAt = &t
		}
		if dl.Valid {
			v := dl.Float64
			r.DownloadMbps = &v
		}
		if ul.Valid {
			v := ul.Float64
			r.UploadMbps = &v
		}
		if lat.Valid {
			v := lat.Float64
			r.LatencyMs = &v
		}
		if jit.Valid {
			v := jit.Float64
			r.JitterMs = &v
		}
		if loss.Valid {
			v := loss.Float64
			r.LossPct = &v
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// --- Update Jobs ---

func (s *Store) GetUpdateJobByIdempotency(key string) (model.UpdateJob, bool, error) {
	var id string
	err := s.db.QueryRow(`SELECT id FROM update_jobs WHERE idempotency_key=?`, key).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return model.UpdateJob{}, false, nil
	}
	if err != nil {
		return model.UpdateJob{}, false, err
	}
	return s.GetUpdateJob(id)
}

func (s *Store) CreateUpdateJob(j model.UpdateJob) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	_, err = tx.Exec(
		`INSERT INTO update_jobs (id, idempotency_key, target_scope, component, target_version, status, started_by, started_at, summary)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		j.ID, j.IdempotencyKey, j.TargetScope, j.Component, j.TargetVersion, j.Status, j.StartedBy, fmtTime(j.StartedAt), j.Summary,
	)
	if err != nil {
		_ = tx.Rollback()
		return err
	}
	for _, st := range j.Steps {
		_, err = tx.Exec(
			`INSERT INTO update_job_steps (
				job_id, seq, node_id, node_name, role_at_start, step_status, prev_version, new_version, started_at
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			j.ID, st.Seq, st.NodeID, st.NodeName, st.RoleAtStart, st.StepStatus, st.PrevVersion, st.NewVersion, fmtTime(st.StartedAt),
		)
		if err != nil {
			_ = tx.Rollback()
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) UpdateJobStatus(id, status, summary string, finished *time.Time) error {
	var fin any
	if finished != nil {
		fin = fmtTime(*finished)
	}
	_, err := s.db.Exec(
		`UPDATE update_jobs SET status=?, summary=?, finished_at=? WHERE id=?`,
		status, summary, fin, id,
	)
	return err
}

func (s *Store) UpdateJobStep(st model.UpdateJobStep) error {
	var fin any
	if st.FinishedAt != nil {
		fin = fmtTime(*st.FinishedAt)
	}
	_, err := s.db.Exec(
		`UPDATE update_job_steps SET
			step_status=?, prev_version=?, new_version=?, sig_verified=?, sha256_verified=?, arch_verified=?,
			backup_path=?, verification_json=?, rollback_done=?, error_msg=?, log_text=?, finished_at=?
		 WHERE job_id=? AND seq=?`,
		st.StepStatus, st.PrevVersion, st.NewVersion, boolInt(st.SigVerified), boolInt(st.SHA256Verified), boolInt(st.ArchVerified),
		st.BackupPath, st.VerificationJSON, boolInt(st.RollbackDone), st.ErrorMsg, st.LogText, fin,
		st.JobID, st.Seq,
	)
	return err
}

func (s *Store) GetUpdateJob(id string) (model.UpdateJob, bool, error) {
	var j model.UpdateJob
	var started string
	var fin sql.NullString
	err := s.db.QueryRow(
		`SELECT id, idempotency_key, target_scope, component, target_version, status, started_by, started_at, finished_at, summary
		 FROM update_jobs WHERE id=?`, id,
	).Scan(&j.ID, &j.IdempotencyKey, &j.TargetScope, &j.Component, &j.TargetVersion, &j.Status, &j.StartedBy, &started, &fin, &j.Summary)
	if errors.Is(err, sql.ErrNoRows) {
		return j, false, nil
	}
	if err != nil {
		return j, false, err
	}
	j.StartedAt = parseTime(started)
	if fin.Valid {
		t := parseTime(fin.String)
		j.FinishedAt = &t
	}
	steps, err := s.listJobSteps(id)
	if err != nil {
		return j, false, err
	}
	j.Steps = steps
	return j, true, nil
}

func (s *Store) ListUpdateJobs(limit int) ([]model.UpdateJob, error) {
	if limit <= 0 {
		limit = 30
	}
	rows, err := s.db.Query(
		`SELECT id, idempotency_key, target_scope, component, target_version, status, started_by, started_at, finished_at, summary
		 FROM update_jobs ORDER BY started_at DESC LIMIT ?`, limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	jobs := []model.UpdateJob{}
	for rows.Next() {
		var j model.UpdateJob
		var started string
		var fin sql.NullString
		if err := rows.Scan(&j.ID, &j.IdempotencyKey, &j.TargetScope, &j.Component, &j.TargetVersion, &j.Status, &j.StartedBy, &started, &fin, &j.Summary); err != nil {
			return nil, err
		}
		j.StartedAt = parseTime(started)
		if fin.Valid {
			t := parseTime(fin.String)
			j.FinishedAt = &t
		}
		jobs = append(jobs, j)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range jobs {
		steps, err := s.listJobSteps(jobs[i].ID)
		if err != nil {
			return nil, err
		}
		jobs[i].Steps = steps
	}
	return jobs, nil
}

func (s *Store) listJobSteps(jobID string) ([]model.UpdateJobStep, error) {
	rows, err := s.db.Query(
		`SELECT id, job_id, seq, node_id, node_name, role_at_start, step_status, prev_version, new_version,
		        sig_verified, sha256_verified, arch_verified, backup_path, verification_json, rollback_done, error_msg, log_text, started_at, finished_at
		 FROM update_job_steps WHERE job_id=? ORDER BY seq ASC`, jobID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.UpdateJobStep{}
	for rows.Next() {
		var st model.UpdateJobStep
		var sig, sha, arch, rb int
		var started string
		var fin sql.NullString
		if err := rows.Scan(&st.ID, &st.JobID, &st.Seq, &st.NodeID, &st.NodeName, &st.RoleAtStart, &st.StepStatus,
			&st.PrevVersion, &st.NewVersion, &sig, &sha, &arch, &st.BackupPath, &st.VerificationJSON, &rb,
			&st.ErrorMsg, &st.LogText, &started, &fin); err != nil {
			return nil, err
		}
		st.SigVerified = sig != 0
		st.SHA256Verified = sha != 0
		st.ArchVerified = arch != 0
		st.RollbackDone = rb != 0
		st.StartedAt = parseTime(started)
		if fin.Valid {
			t := parseTime(fin.String)
			st.FinishedAt = &t
		}
		out = append(out, st)
	}
	return out, rows.Err()
}

// --- Backups ---

func (s *Store) InsertBackup(m model.BackupMeta, payloadJSON string) error {
	_, err := s.db.Exec(
		`INSERT INTO backups (id, created_at, created_by, label, trigger, redacted, size_bytes, sha256, payload_json)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		m.ID, fmtTime(m.CreatedAt), m.CreatedBy, m.Label, m.Trigger, boolInt(m.Redacted), m.SizeBytes, m.SHA256, payloadJSON,
	)
	return err
}

func (s *Store) ListBackups() ([]model.BackupMeta, error) {
	rows, err := s.db.Query(
		`SELECT id, created_at, created_by, label, trigger, redacted, size_bytes, sha256
		 FROM backups ORDER BY created_at DESC`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.BackupMeta{}
	for rows.Next() {
		var m model.BackupMeta
		var created string
		var red int
		if err := rows.Scan(&m.ID, &created, &m.CreatedBy, &m.Label, &m.Trigger, &red, &m.SizeBytes, &m.SHA256); err != nil {
			return nil, err
		}
		m.CreatedAt = parseTime(created)
		m.Redacted = red != 0
		out = append(out, m)
	}
	return out, rows.Err()
}

func (s *Store) GetBackupPayload(id string) (model.BackupMeta, string, bool, error) {
	var m model.BackupMeta
	var created, payload string
	var red int
	err := s.db.QueryRow(
		`SELECT id, created_at, created_by, label, trigger, redacted, size_bytes, sha256, payload_json
		 FROM backups WHERE id=?`, id,
	).Scan(&m.ID, &created, &m.CreatedBy, &m.Label, &m.Trigger, &red, &m.SizeBytes, &m.SHA256, &payload)
	if errors.Is(err, sql.ErrNoRows) {
		return m, "", false, nil
	}
	if err != nil {
		return m, "", false, err
	}
	m.CreatedAt = parseTime(created)
	m.Redacted = red != 0
	return m, payload, true, nil
}

// --- Devices & Controls ---

func (s *Store) UpsertDeviceMeta(mac, ip, ipv6, hostname, alias, groupName, deviceType, vendor, connType, apName, ssid string, rssi *int, online bool, notes string, at time.Time) error {
	var rssiVal sql.NullInt64
	if rssi != nil {
		rssiVal = sql.NullInt64{Int64: int64(*rssi), Valid: true}
	}
	_, err := s.db.Exec(
		`INSERT INTO devices (mac, ip, ipv6, hostname, alias, group_name, device_type, vendor, conn_type, ap_name, ssid, rssi_dbm, online, first_seen, last_seen, notes)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT(mac) DO UPDATE SET
		 ip=CASE WHEN excluded.ip='' THEN devices.ip ELSE excluded.ip END,
		 ipv6=CASE WHEN excluded.ipv6='' THEN devices.ipv6 ELSE excluded.ipv6 END,
		 hostname=CASE WHEN excluded.hostname='' THEN devices.hostname ELSE excluded.hostname END,
		 alias=CASE WHEN excluded.alias='' THEN devices.alias ELSE excluded.alias END,
		 group_name=CASE WHEN excluded.group_name='' THEN devices.group_name ELSE excluded.group_name END,
		 device_type=CASE WHEN excluded.device_type='unknown' THEN devices.device_type ELSE excluded.device_type END,
		 vendor=CASE WHEN excluded.vendor='' THEN devices.vendor ELSE excluded.vendor END,
		 conn_type=CASE WHEN excluded.conn_type='unknown' THEN devices.conn_type ELSE excluded.conn_type END,
		 ap_name=excluded.ap_name, ssid=excluded.ssid, rssi_dbm=excluded.rssi_dbm,
		 online=excluded.online, last_seen=excluded.last_seen,
		 notes=CASE WHEN excluded.notes='' THEN devices.notes ELSE excluded.notes END`,
		mac, ip, ipv6, hostname, alias, groupName, deviceType, vendor, connType, apName, ssid, rssiVal, boolInt(online), fmtTime(at), fmtTime(at), notes,
	)
	return err
}

func (s *Store) UpdateDeviceProfile(mac, alias, groupName, notes string) error {
	_, err := s.db.Exec(
		`UPDATE devices SET alias=?, group_name=?, notes=? WHERE mac=?`,
		alias, groupName, notes, mac,
	)
	return err
}

func (s *Store) GetDeviceControl(mac string) (model.DeviceControlPolicy, error) {
	c := model.DeviceControlPolicy{MAC: mac, EnforcedState: "none"}
	var paused int
	var updated string
	err := s.db.QueryRow(
		`SELECT paused, down_mbps, up_mbps, schedule_json, daily_quota_mb, enforced_state, enforced_reason, updated_at
		 FROM device_controls WHERE mac=?`, mac,
	).Scan(&paused, &c.DownLimitMbps, &c.UpLimitMbps, &c.ScheduleJSON, &c.DailyQuotaMB, &c.EnforcedState, &c.EnforcedReason, &updated)
	if errors.Is(err, sql.ErrNoRows) {
		return c, nil
	}
	if err != nil {
		return c, err
	}
	c.Paused = paused != 0
	c.UpdatedAt = parseTime(updated)
	return c, nil
}

func (s *Store) UpsertDeviceControl(c model.DeviceControlPolicy) error {
	c.UpdatedAt = time.Now().UTC()
	_, err := s.db.Exec(
		`INSERT INTO device_controls (mac, paused, down_mbps, up_mbps, schedule_json, daily_quota_mb, enforced_state, enforced_reason, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT(mac) DO UPDATE SET
		 paused=excluded.paused, down_mbps=excluded.down_mbps, up_mbps=excluded.up_mbps,
		 schedule_json=excluded.schedule_json, daily_quota_mb=excluded.daily_quota_mb,
		 enforced_state=excluded.enforced_state, enforced_reason=excluded.enforced_reason, updated_at=excluded.updated_at`,
		c.MAC, boolInt(c.Paused), c.DownLimitMbps, c.UpLimitMbps, c.ScheduleJSON, c.DailyQuotaMB, c.EnforcedState, c.EnforcedReason, fmtTime(c.UpdatedAt),
	)
	return err
}

func (s *Store) ListDeviceControls() ([]model.DeviceControlPolicy, error) {
	rows, err := s.db.Query(`SELECT mac, paused, down_mbps, up_mbps, schedule_json, daily_quota_mb, enforced_state, enforced_reason, updated_at FROM device_controls`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.DeviceControlPolicy{}
	for rows.Next() {
		var c model.DeviceControlPolicy
		var paused int
		var updated string
		if err := rows.Scan(&c.MAC, &paused, &c.DownLimitMbps, &c.UpLimitMbps, &c.ScheduleJSON, &c.DailyQuotaMB, &c.EnforcedState, &c.EnforcedReason, &updated); err != nil {
			return nil, err
		}
		c.Paused = paused != 0
		c.UpdatedAt = parseTime(updated)
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Store) ListStoredDevices() ([]model.DeviceRecord, error) {
	rows, err := s.db.Query(`SELECT mac, ip, ipv6, hostname, alias, group_name, device_type, vendor, conn_type, ap_name, ssid, rssi_dbm, online, first_seen, last_seen, notes FROM devices ORDER BY online DESC, alias, hostname, mac`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.DeviceRecord{}
	for rows.Next() {
		var d model.DeviceRecord
		var rssi sql.NullInt64
		var online int
		var first, last string
		if err := rows.Scan(&d.MAC, &d.IP, &d.IPv6, &d.Hostname, &d.Alias, &d.GroupName, &d.DeviceType, &d.Vendor, &d.ConnType, &d.APName, &d.SSID, &rssi, &online, &first, &last, &d.Notes); err != nil {
			return nil, err
		}
		if rssi.Valid {
			v := int(rssi.Int64)
			d.RSSIdBm = &v
		}
		d.Online = online != 0
		d.FirstSeen = parseTime(first)
		d.LastSeen = parseTime(last)
		d.Source = "sqlite:devices"
		d.Validity = model.ValidityOK
		out = append(out, d)
	}
	return out, rows.Err()
}

// --- Topology Overrides ---

type TopologyOverride struct {
	EntityKey string   `json:"entity_key"`
	Kind      string   `json:"kind"`   // node | edge
	Origin    string   `json:"origin"` // user_confirmed | planned
	X         *float64 `json:"x,omitempty"`
	Y         *float64 `json:"y,omitempty"`
	ParentKey string   `json:"parent_key,omitempty"`
	MetaJSON  string   `json:"meta_json,omitempty"`
}

func (s *Store) UpsertTopologyOverride(o TopologyOverride) error {
	if o.MetaJSON == "" {
		o.MetaJSON = "{}"
	}
	_, err := s.db.Exec(
		`INSERT INTO topology_overrides (entity_key, kind, origin, x, y, parent_key, meta_json, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT(entity_key) DO UPDATE SET
		 kind=excluded.kind, origin=excluded.origin, x=excluded.x, y=excluded.y,
		 parent_key=excluded.parent_key, meta_json=excluded.meta_json, updated_at=excluded.updated_at`,
		o.EntityKey, o.Kind, o.Origin, nullFloat(o.X), nullFloat(o.Y), o.ParentKey, o.MetaJSON, fmtTime(time.Now()),
	)
	return err
}

func (s *Store) ListTopologyOverrides() ([]TopologyOverride, error) {
	rows, err := s.db.Query(`SELECT entity_key, kind, origin, x, y, parent_key, meta_json FROM topology_overrides`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []TopologyOverride{}
	for rows.Next() {
		var o TopologyOverride
		var x, y sql.NullFloat64
		if err := rows.Scan(&o.EntityKey, &o.Kind, &o.Origin, &x, &y, &o.ParentKey, &o.MetaJSON); err != nil {
			return nil, err
		}
		if x.Valid {
			v := x.Float64
			o.X = &v
		}
		if y.Valid {
			v := y.Float64
			o.Y = &v
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

func (s *Store) DeleteTopologyOverride(key string) error {
	_, err := s.db.Exec(`DELETE FROM topology_overrides WHERE entity_key=?`, key)
	return err
}

// --- AP Configs ---

type APConfig struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	AdapterType  string `json:"adapter_type"` // immortalwrt_ssh | xiaomi_ssh | generic_readonly
	Host         string `json:"host"`
	Port         int    `json:"port"`
	SSHUser      string `json:"ssh_user"`
	SSHKeyPath   string `json:"ssh_key_path,omitempty"`
	SSHHostKeyFP string `json:"ssh_host_key_fp,omitempty"`
	Enabled      bool   `json:"enabled"`
}

func (s *Store) UpsertAPConfig(a APConfig) error {
	if a.Port <= 0 {
		a.Port = 22
	}
	now := fmtTime(time.Now())
	_, err := s.db.Exec(
		`INSERT INTO ap_configs (id, name, adapter_type, host, port, ssh_user, ssh_key_path, ssh_host_key_fp, enabled, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT(id) DO UPDATE SET
		 name=excluded.name, adapter_type=excluded.adapter_type, host=excluded.host, port=excluded.port,
		 ssh_user=excluded.ssh_user, ssh_key_path=excluded.ssh_key_path, ssh_host_key_fp=excluded.ssh_host_key_fp,
		 enabled=excluded.enabled, updated_at=excluded.updated_at`,
		a.ID, a.Name, a.AdapterType, a.Host, a.Port, a.SSHUser, a.SSHKeyPath, a.SSHHostKeyFP, boolInt(a.Enabled), now, now,
	)
	return err
}

func (s *Store) ListAPConfigs() ([]APConfig, error) {
	rows, err := s.db.Query(`SELECT id, name, adapter_type, host, port, ssh_user, ssh_key_path, ssh_host_key_fp, enabled FROM ap_configs ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []APConfig{}
	for rows.Next() {
		var a APConfig
		var en int
		if err := rows.Scan(&a.ID, &a.Name, &a.AdapterType, &a.Host, &a.Port, &a.SSHUser, &a.SSHKeyPath, &a.SSHHostKeyFP, &en); err != nil {
			return nil, err
		}
		a.Enabled = en != 0
		out = append(out, a)
	}
	return out, rows.Err()
}

func (s *Store) DeleteAPConfig(id string) error {
	_, err := s.db.Exec(`DELETE FROM ap_configs WHERE id=?`, id)
	return err
}

// --- Pairing Tokens ---

func (s *Store) CreatePairingToken(id, tokenHash, label, createdBy string, expiresAt time.Time) error {
	_, err := s.db.Exec(
		`INSERT INTO pairing_tokens (id, token_hash, label, created_by, expires_at, created_at) VALUES (?, ?, ?, ?, ?, ?)`,
		id, tokenHash, label, createdBy, fmtTime(expiresAt), fmtTime(time.Now()),
	)
	return err
}

// PruneOldSamples enforces data retention limits cleanly.
func (s *Store) PruneOldSamples(retentionDays int) error {
	if retentionDays <= 0 {
		retentionDays = 30
	}
	cutoff := fmtTime(time.Now().AddDate(0, 0, -retentionDays))
	_, _ = s.db.Exec(`DELETE FROM throughput_samples WHERE ts < ?`, cutoff)
	_, _ = s.db.Exec(`DELETE FROM node_samples WHERE sampled_at < ?`, cutoff)
	_, _ = s.db.Exec(`DELETE FROM sessions WHERE expires_at < ?`, fmtTime(time.Now().AddDate(0, 0, -7)))
	return nil
}

// --- Gateway WAN & Per-Device Counter-Reset-Safe Traffic Accounting ---

type DeviceTrafficSummary struct {
	TodayRx    uint64
	TodayTx    uint64
	WeekTotal  uint64
	MonthTotal uint64
}

func (s *Store) RecordGatewayTrafficCounter(txBytes, rxBytes uint64, at time.Time) error {
	day := at.UTC().Format("2006-01-02")
	var lastRx, lastTx uint64
	var curRx, curTx uint64
	err := s.db.QueryRow(
		`SELECT rx_bytes, tx_bytes, last_counter_rx, last_counter_tx FROM gateway_traffic_daily WHERE day_utc=?`, day,
	).Scan(&curRx, &curTx, &lastRx, &lastTx)
	if err == sql.ErrNoRows {
		// Check previous day's last counters as baseline only if needed; baseline day starts at 0 delta
		// so existing uptime bytes are never falsely credited to today.
		_, insErr := s.db.Exec(
			`INSERT INTO gateway_traffic_daily (day_utc, rx_bytes, tx_bytes, last_counter_rx, last_counter_tx, sampled_at)
			 VALUES (?, 0, 0, ?, ?, ?)`,
			day, rxBytes, txBytes, fmtTime(at),
		)
		return insErr
	}
	if err != nil {
		return err
	}
	var deltaRx, deltaTx uint64
	if rxBytes >= lastRx {
		deltaRx = rxBytes - lastRx
	} else {
		deltaRx = rxBytes // counter reset / host reboot
	}
	if txBytes >= lastTx {
		deltaTx = txBytes - lastTx
	} else {
		deltaTx = txBytes // counter reset / host reboot
	}
	_, err = s.db.Exec(
		`UPDATE gateway_traffic_daily SET rx_bytes=?, tx_bytes=?, last_counter_rx=?, last_counter_tx=?, sampled_at=? WHERE day_utc=?`,
		curRx+deltaRx, curTx+deltaTx, rxBytes, txBytes, fmtTime(at), day,
	)
	return err
}

func (s *Store) GetGatewayTrafficTotals(now time.Time) (todayRx, todayTx, weekRx, weekTx, monthRx, monthTx uint64, hasData bool, err error) {
	u := now.UTC()
	dayStr := u.Format("2006-01-02")
	weekStart := u.AddDate(0, 0, -6).Format("2006-01-02")
	monthStart := u.AddDate(0, 0, -29).Format("2006-01-02")

	var cnt int
	if err = s.db.QueryRow(`SELECT COUNT(*) FROM gateway_traffic_daily WHERE day_utc >= ?`, monthStart).Scan(&cnt); err != nil {
		return
	}
	if cnt == 0 {
		return
	}
	hasData = true
	_ = s.db.QueryRow(`SELECT COALESCE(rx_bytes,0), COALESCE(tx_bytes,0) FROM gateway_traffic_daily WHERE day_utc=?`, dayStr).Scan(&todayRx, &todayTx)
	_ = s.db.QueryRow(`SELECT COALESCE(SUM(rx_bytes),0), COALESCE(SUM(tx_bytes),0) FROM gateway_traffic_daily WHERE day_utc >= ?`, weekStart).Scan(&weekRx, &weekTx)
	_ = s.db.QueryRow(`SELECT COALESCE(SUM(rx_bytes),0), COALESCE(SUM(tx_bytes),0) FROM gateway_traffic_daily WHERE day_utc >= ?`, monthStart).Scan(&monthRx, &monthTx)
	return
}

func (s *Store) RecordDeviceTrafficCounter(mac string, rxBytes, txBytes uint64, at time.Time) error {
	mac = strings.ToLower(strings.TrimSpace(mac))
	if mac == "" {
		return nil
	}
	day := at.UTC().Format("2006-01-02")
	var lastRx, lastTx uint64
	err := s.db.QueryRow(
		`SELECT last_counter_rx, last_counter_tx FROM device_traffic_counters WHERE mac=?`, mac,
	).Scan(&lastRx, &lastTx)
	if err == sql.ErrNoRows {
		if _, err := s.db.Exec(
			`INSERT INTO device_traffic_counters (mac, last_counter_rx, last_counter_tx, updated_at) VALUES (?, ?, ?, ?)`,
			mac, rxBytes, txBytes, fmtTime(at),
		); err != nil {
			return err
		}
		// Seed baseline row in daily table (0 delta) only if device row exists (FK-safe).
		_, _ = s.db.Exec(
			`INSERT OR IGNORE INTO device_traffic_daily (mac, day_utc, rx_bytes, tx_bytes, sampled_at) VALUES (?, ?, 0, 0, ?)`,
			mac, day, fmtTime(at),
		)
		return nil
	}
	if err != nil {
		return err
	}
	var deltaRx, deltaTx uint64
	if rxBytes >= lastRx {
		deltaRx = rxBytes - lastRx
	} else {
		deltaRx = rxBytes // counter reset
	}
	if txBytes >= lastTx {
		deltaTx = txBytes - lastTx
	} else {
		deltaTx = txBytes // counter reset
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec(
		`UPDATE device_traffic_counters SET last_counter_rx=?, last_counter_tx=?, updated_at=? WHERE mac=?`,
		rxBytes, txBytes, fmtTime(at), mac,
	); err != nil {
		return err
	}
	if _, err := tx.Exec(
		`INSERT INTO device_traffic_daily (mac, day_utc, rx_bytes, tx_bytes, sampled_at)
		 VALUES (?, ?, ?, ?, ?)
		 ON CONFLICT(mac, day_utc) DO UPDATE SET
		 rx_bytes = rx_bytes + excluded.rx_bytes,
		 tx_bytes = tx_bytes + excluded.tx_bytes,
		 sampled_at = excluded.sampled_at`,
		mac, day, deltaRx, deltaTx, fmtTime(at),
	); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) GetDeviceTrafficSummary(now time.Time) (map[string]DeviceTrafficSummary, error) {
	u := now.UTC()
	dayStr := u.Format("2006-01-02")
	weekStart := u.AddDate(0, 0, -6).Format("2006-01-02")
	monthStart := u.AddDate(0, 0, -29).Format("2006-01-02")
	rows, err := s.db.Query(
		`SELECT mac, day_utc, rx_bytes, tx_bytes FROM device_traffic_daily WHERE day_utc >= ?`,
		monthStart,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]DeviceTrafficSummary{}
	for rows.Next() {
		var mac, day string
		var rx, tx uint64
		if err := rows.Scan(&mac, &day, &rx, &tx); err != nil {
			return nil, err
		}
		sm := out[mac]
		total := rx + tx
		sm.MonthTotal += total
		if day >= weekStart {
			sm.WeekTotal += total
		}
		if day == dayStr {
			sm.TodayRx += rx
			sm.TodayTx += tx
		}
		out[mac] = sm
	}
	return out, rows.Err()
}
