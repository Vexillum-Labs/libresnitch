package db

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	_ "modernc.org/sqlite"
)

type DB struct {
	db        *sql.DB
	maxSizeMB int
	dbPath    string

	connCount atomic.Int64
	dnsCount  atomic.Int64

	batchMu    sync.Mutex
	connBatch  []ConnectionRow
	batchTimer *time.Timer
}

type ConnectionRow struct {
	ID          int64
	Protocol    string
	SrcIP       string
	SrcPort     uint16
	DstIP       string
	DstPort     uint16
	DstHost     string
	ProcessName string
	ProcessPath string
	ProcessPID  int32
	Cmdline     string
	Verdict     string
	RuleName    string
	TimestampMS int64
}

type DNSRow struct {
	ID          int64
	Domain      string
	IPs         string
	QueryType   string
	Process     string
	ProcessPath string
	TTL         uint32
	TimestampMS int64
	LatencyMs   float64
}

type ConnectionFilter struct {
	Process  string
	DstHost  string
	DstIP    string
	DstPort  int
	Verdict  string
	Protocol string
	Search   string
	Since    int64
	Until    int64
	Limit    int
	Offset   int
}

type DNSFilter struct {
	Domain  string
	Process string
	IP      string
	Search  string
	Since   int64
	Until   int64
	Limit   int
	Offset  int
}

func Open(dbPath string, maxSizeMB int) (*DB, error) {
	if err := os.MkdirAll(filepath.Dir(dbPath), 0755); err != nil {
		return nil, fmt.Errorf("create db dir: %w", err)
	}

	sqlDB, err := sql.Open("sqlite", dbPath+"?_pragma=journal_mode(wal)&_pragma=busy_timeout(5000)")
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}

	sqlDB.SetMaxOpenConns(8)

	d := &DB{
		db:        sqlDB,
		maxSizeMB: maxSizeMB,
		dbPath:    dbPath,
	}

	if err := d.migrate(); err != nil {
		sqlDB.Close()
		return nil, fmt.Errorf("migrate: %w", err)
	}

	var cc, dc int64
	sqlDB.QueryRow("SELECT COUNT(*) FROM connections").Scan(&cc)
	sqlDB.QueryRow("SELECT COUNT(*) FROM dns_queries").Scan(&dc)
	d.connCount.Store(cc)
	d.dnsCount.Store(dc)

	return d, nil
}

func (d *DB) Close() error {
	return d.db.Close()
}

func (d *DB) migrate() error {
	_, err := d.db.Exec(`
		CREATE TABLE IF NOT EXISTS connections (
			id           INTEGER PRIMARY KEY AUTOINCREMENT,
			protocol     TEXT NOT NULL,
			src_ip       TEXT NOT NULL,
			src_port     INTEGER NOT NULL,
			dst_ip       TEXT NOT NULL,
			dst_port     INTEGER NOT NULL,
			dst_host     TEXT NOT NULL DEFAULT '',
			process_name TEXT NOT NULL DEFAULT '',
			process_path TEXT NOT NULL DEFAULT '',
			process_pid  INTEGER NOT NULL DEFAULT 0,
			cmdline      TEXT NOT NULL DEFAULT '',
			verdict      TEXT NOT NULL,
			rule_name    TEXT NOT NULL DEFAULT '',
			timestamp_ms INTEGER NOT NULL
		);

		CREATE INDEX IF NOT EXISTS idx_conn_ts ON connections(timestamp_ms);
		CREATE INDEX IF NOT EXISTS idx_conn_process ON connections(process_name);
		CREATE INDEX IF NOT EXISTS idx_conn_dst ON connections(dst_host, dst_ip);
		CREATE INDEX IF NOT EXISTS idx_conn_verdict ON connections(verdict);

		CREATE TABLE IF NOT EXISTS dns_queries (
			id           INTEGER PRIMARY KEY AUTOINCREMENT,
			domain       TEXT NOT NULL,
			ips          TEXT NOT NULL DEFAULT '',
			query_type   TEXT NOT NULL DEFAULT 'A',
			process      TEXT NOT NULL DEFAULT '',
			process_path TEXT NOT NULL DEFAULT '',
			ttl          INTEGER NOT NULL DEFAULT 0,
			timestamp_ms INTEGER NOT NULL,
			latency_ms   REAL NOT NULL DEFAULT 0
		);

		CREATE INDEX IF NOT EXISTS idx_dns_ts ON dns_queries(timestamp_ms);
		CREATE INDEX IF NOT EXISTS idx_dns_domain ON dns_queries(domain);
		CREATE INDEX IF NOT EXISTS idx_dns_process ON dns_queries(process);

		CREATE TABLE IF NOT EXISTS stats_snapshots (
			id           INTEGER PRIMARY KEY AUTOINCREMENT,
			total        INTEGER NOT NULL DEFAULT 0,
			allowed      INTEGER NOT NULL DEFAULT 0,
			denied       INTEGER NOT NULL DEFAULT 0,
			active_rules INTEGER NOT NULL DEFAULT 0,
			timestamp_ms INTEGER NOT NULL
		);

		CREATE INDEX IF NOT EXISTS idx_stats_ts ON stats_snapshots(timestamp_ms);
	`)
	return err
}

func (d *DB) InsertConnection(row *ConnectionRow) error {
	d.batchMu.Lock()
	d.connBatch = append(d.connBatch, *row)
	d.connCount.Add(1)
	if len(d.connBatch) >= 50 {
		batch := d.connBatch
		d.connBatch = nil
		if d.batchTimer != nil {
			d.batchTimer.Stop()
			d.batchTimer = nil
		}
		d.batchMu.Unlock()
		return d.flushConnBatch(batch)
	}
	if d.batchTimer == nil {
		d.batchTimer = time.AfterFunc(200*time.Millisecond, func() {
			d.batchMu.Lock()
			batch := d.connBatch
			d.connBatch = nil
			d.batchTimer = nil
			d.batchMu.Unlock()
			if len(batch) > 0 {
				d.flushConnBatch(batch)
			}
		})
	}
	d.batchMu.Unlock()
	return nil
}

func (d *DB) flushConnBatch(batch []ConnectionRow) error {
	tx, err := d.db.Begin()
	if err != nil {
		return err
	}
	stmt, err := tx.Prepare(`
		INSERT INTO connections (protocol, src_ip, src_port, dst_ip, dst_port, dst_host,
			process_name, process_path, process_pid, cmdline, verdict, rule_name, timestamp_ms)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`)
	if err != nil {
		tx.Rollback()
		return err
	}
	defer stmt.Close()
	for _, row := range batch {
		_, err = stmt.Exec(row.Protocol, row.SrcIP, row.SrcPort, row.DstIP, row.DstPort, row.DstHost,
			row.ProcessName, row.ProcessPath, row.ProcessPID, row.Cmdline,
			row.Verdict, row.RuleName, row.TimestampMS)
		if err != nil {
			tx.Rollback()
			return err
		}
	}
	return tx.Commit()
}

func (d *DB) ConnCount() int64 {
	return d.connCount.Load()
}

func (d *DB) DNSCount() int64 {
	return d.dnsCount.Load()
}

func (d *DB) QueryConnections(f *ConnectionFilter) ([]ConnectionRow, int64, error) {
	where, args := buildConnectionWhere(f)

	var total int64
	if where == "" {
		total = d.connCount.Load()
	} else {
		countQuery := "SELECT COUNT(*) FROM connections" + where
		if err := d.db.QueryRow(countQuery, args...).Scan(&total); err != nil {
			return nil, 0, err
		}
	}

	limit := 50000
	if f.Limit > 0 {
		limit = f.Limit
	}
	offset := 0
	if f.Offset > 0 {
		offset = f.Offset
	}

	query := "SELECT id, protocol, src_ip, src_port, dst_ip, dst_port, dst_host, " +
		"process_name, process_path, process_pid, cmdline, verdict, rule_name, timestamp_ms " +
		"FROM connections" + where + " ORDER BY timestamp_ms DESC LIMIT ? OFFSET ?"
	args = append(args, limit, offset)

	rows, err := d.db.Query(query, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var result []ConnectionRow
	for rows.Next() {
		var r ConnectionRow
		if err := rows.Scan(&r.ID, &r.Protocol, &r.SrcIP, &r.SrcPort, &r.DstIP, &r.DstPort,
			&r.DstHost, &r.ProcessName, &r.ProcessPath, &r.ProcessPID, &r.Cmdline,
			&r.Verdict, &r.RuleName, &r.TimestampMS); err != nil {
			return nil, 0, err
		}
		result = append(result, r)
	}
	return result, total, rows.Err()
}

func buildConnectionWhere(f *ConnectionFilter) (string, []any) {
	var conds []string
	var args []any

	if f.Process != "" {
		conds = append(conds, "process_name LIKE ?")
		args = append(args, "%"+f.Process+"%")
	}
	if f.DstHost != "" {
		conds = append(conds, "dst_host LIKE ?")
		args = append(args, "%"+f.DstHost+"%")
	}
	if f.DstIP != "" {
		conds = append(conds, "dst_ip LIKE ?")
		args = append(args, "%"+f.DstIP+"%")
	}
	if f.DstPort > 0 {
		conds = append(conds, "dst_port = ?")
		args = append(args, f.DstPort)
	}
	if f.Verdict != "" {
		conds = append(conds, "verdict = ?")
		args = append(args, f.Verdict)
	}
	if f.Protocol != "" {
		conds = append(conds, "protocol = ?")
		args = append(args, f.Protocol)
	}
	if f.Since > 0 {
		conds = append(conds, "timestamp_ms >= ?")
		args = append(args, f.Since)
	}
	if f.Until > 0 {
		conds = append(conds, "timestamp_ms <= ?")
		args = append(args, f.Until)
	}
	if f.Search != "" {
		conds = append(conds, "(process_name LIKE ? OR dst_host LIKE ? OR dst_ip LIKE ? OR cmdline LIKE ?)")
		s := "%" + f.Search + "%"
		args = append(args, s, s, s, s)
	}

	if len(conds) == 0 {
		return "", nil
	}
	return " WHERE " + strings.Join(conds, " AND "), args
}

func (d *DB) InsertDNS(row *DNSRow) error {
	d.dnsCount.Add(1)
	_, err := d.db.Exec(`
		INSERT INTO dns_queries (domain, ips, query_type, process, process_path, ttl, timestamp_ms, latency_ms)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		row.Domain, row.IPs, row.QueryType, row.Process, row.ProcessPath, row.TTL, row.TimestampMS, row.LatencyMs,
	)
	return err
}

func (d *DB) QueryDNS(f *DNSFilter) ([]DNSRow, int64, error) {
	where, args := buildDNSWhere(f)

	var total int64
	if where == "" {
		total = d.dnsCount.Load()
	} else {
		countQuery := "SELECT COUNT(*) FROM dns_queries" + where
		if err := d.db.QueryRow(countQuery, args...).Scan(&total); err != nil {
			return nil, 0, err
		}
	}

	limit := 100
	if f.Limit > 0 {
		limit = f.Limit
	}
	offset := 0
	if f.Offset > 0 {
		offset = f.Offset
	}

	query := "SELECT id, domain, ips, query_type, process, process_path, ttl, timestamp_ms, latency_ms " +
		"FROM dns_queries" + where + " ORDER BY timestamp_ms DESC LIMIT ? OFFSET ?"
	args = append(args, limit, offset)

	rows, err := d.db.Query(query, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var result []DNSRow
	for rows.Next() {
		var r DNSRow
		if err := rows.Scan(&r.ID, &r.Domain, &r.IPs, &r.QueryType, &r.Process,
			&r.ProcessPath, &r.TTL, &r.TimestampMS, &r.LatencyMs); err != nil {
			return nil, 0, err
		}
		result = append(result, r)
	}
	return result, total, rows.Err()
}

func buildDNSWhere(f *DNSFilter) (string, []any) {
	var conds []string
	var args []any

	if f.Domain != "" {
		conds = append(conds, "domain LIKE ?")
		args = append(args, "%"+f.Domain+"%")
	}
	if f.Process != "" {
		conds = append(conds, "process LIKE ?")
		args = append(args, "%"+f.Process+"%")
	}
	if f.IP != "" {
		conds = append(conds, "ips LIKE ?")
		args = append(args, "%"+f.IP+"%")
	}
	if f.Since > 0 {
		conds = append(conds, "timestamp_ms >= ?")
		args = append(args, f.Since)
	}
	if f.Until > 0 {
		conds = append(conds, "timestamp_ms <= ?")
		args = append(args, f.Until)
	}
	if f.Search != "" {
		conds = append(conds, "(domain LIKE ? OR process LIKE ? OR ips LIKE ?)")
		s := "%" + f.Search + "%"
		args = append(args, s, s, s)
	}

	if len(conds) == 0 {
		return "", nil
	}
	return " WHERE " + strings.Join(conds, " AND "), args
}

func (d *DB) InsertStatsSnapshot(total, allowed, denied, activeRules uint64) error {
	_, err := d.db.Exec(`
		INSERT INTO stats_snapshots (total, allowed, denied, active_rules, timestamp_ms)
		VALUES (?, ?, ?, ?, ?)`,
		total, allowed, denied, activeRules, time.Now().UnixMilli(),
	)
	return err
}

func (d *DB) GetStatsSnapshots(since int64, limit int) ([]map[string]int64, error) {
	if limit <= 0 {
		limit = 100
	}
	rows, err := d.db.Query(`
		SELECT total, allowed, denied, active_rules, timestamp_ms
		FROM stats_snapshots WHERE timestamp_ms >= ? ORDER BY timestamp_ms DESC LIMIT ?`,
		since, limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []map[string]int64
	for rows.Next() {
		var total, allowed, denied, rules, ts int64
		if err := rows.Scan(&total, &allowed, &denied, &rules, &ts); err != nil {
			return nil, err
		}
		result = append(result, map[string]int64{
			"total": total, "allowed": allowed, "denied": denied,
			"active_rules": rules, "timestamp_ms": ts,
		})
	}
	return result, rows.Err()
}

func (d *DB) TotalConnections() (int64, error) {
	return d.connCount.Load(), nil
}

func (d *DB) TotalDNSQueries() (int64, error) {
	return d.dnsCount.Load(), nil
}

func (d *DB) Prune() error {
	info, err := os.Stat(d.dbPath)
	if err != nil {
		return nil
	}

	sizeMB := info.Size() / (1024 * 1024)
	if d.maxSizeMB <= 0 || sizeMB < int64(d.maxSizeMB) {
		return nil
	}

	connsBefore := mustCountRows(d.db, "connections")
	targetRows := int64(float64(d.maxSizeMB) * 0.8 / float64(sizeMB) * float64(connsBefore))
	if targetRows < 100 {
		targetRows = 100
	}

	_, err = d.db.Exec(`DELETE FROM connections WHERE id NOT IN (
		SELECT id FROM connections ORDER BY timestamp_ms DESC LIMIT ?)`, targetRows)
	if err != nil {
		return err
	}

	dnsBefore := mustCountRows(d.db, "dns_queries")
	targetDNS := int64(float64(d.maxSizeMB) * 0.8 / float64(sizeMB) * float64(dnsBefore))
	if targetDNS < 100 {
		targetDNS = 100
	}

	_, err = d.db.Exec(`DELETE FROM dns_queries WHERE id NOT IN (
		SELECT id FROM dns_queries ORDER BY timestamp_ms DESC LIMIT ?)`, targetDNS)
	if err != nil {
		return err
	}

	_, err = d.db.Exec(`DELETE FROM stats_snapshots WHERE id NOT IN (
		SELECT id FROM stats_snapshots ORDER BY timestamp_ms DESC LIMIT 10000)`)
	if err != nil {
		return err
	}

	_, _ = d.db.Exec("PRAGMA wal_checkpoint(TRUNCATE)")

	d.connCount.Store(mustCountRows(d.db, "connections"))
	d.dnsCount.Store(mustCountRows(d.db, "dns_queries"))
	return nil
}

func mustCountRows(db *sql.DB, table string) int64 {
	var n int64
	db.QueryRow("SELECT COUNT(*) FROM " + table).Scan(&n)
	return n
}

func (d *DB) StartPruneLoop(interval time.Duration) {
	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for range ticker.C {
			d.Prune()
		}
	}()
}

func (d *DB) ExportConnectionsForPCAP(f *ConnectionFilter) ([]ConnectionRow, error) {
	where, args := buildConnectionWhere(f)
	limit := 10000
	if f.Limit > 0 && f.Limit < limit {
		limit = f.Limit
	}

	query := "SELECT id, protocol, src_ip, src_port, dst_ip, dst_port, dst_host, " +
		"process_name, process_path, process_pid, cmdline, verdict, rule_name, timestamp_ms " +
		"FROM connections" + where + " ORDER BY timestamp_ms ASC LIMIT ?"
	args = append(args, limit)

	rows, err := d.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []ConnectionRow
	for rows.Next() {
		var r ConnectionRow
		if err := rows.Scan(&r.ID, &r.Protocol, &r.SrcIP, &r.SrcPort, &r.DstIP, &r.DstPort,
			&r.DstHost, &r.ProcessName, &r.ProcessPath, &r.ProcessPID, &r.Cmdline,
			&r.Verdict, &r.RuleName, &r.TimestampMS); err != nil {
			return nil, err
		}
		result = append(result, r)
	}
	return result, rows.Err()
}

func (d *DB) MaxSizeMB() int {
	return d.maxSizeMB
}

func (d *DB) SetMaxSizeMB(size int) {
	if size < 16 {
		size = 16
	}
	if size > 4096 {
		size = 4096
	}
	d.maxSizeMB = size
}

func (d *DB) DBSizeMB() float64 {
	info, err := os.Stat(d.dbPath)
	if err != nil {
		return 0
	}
	return float64(info.Size()) / (1024 * 1024)
}

type QueryResult struct {
	Columns []string
	Rows    [][]string
}

func (d *DB) QueryRaw(query string, maxRows int) (*QueryResult, error) {
	normalized := strings.TrimSpace(strings.ToUpper(query))
	if !strings.HasPrefix(normalized, "SELECT") &&
		!strings.HasPrefix(normalized, "PRAGMA") &&
		!strings.HasPrefix(normalized, "EXPLAIN") {
		return nil, fmt.Errorf("only SELECT, PRAGMA and EXPLAIN queries are allowed")
	}

	if maxRows <= 0 || maxRows > 10000 {
		maxRows = 1000
	}

	rows, err := d.db.Query(query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	cols, err := rows.Columns()
	if err != nil {
		return nil, err
	}

	result := &QueryResult{Columns: cols}
	count := 0
	for rows.Next() && count < maxRows {
		values := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range values {
			ptrs[i] = &values[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return nil, err
		}
		row := make([]string, len(cols))
		for i, v := range values {
			if v == nil {
				row[i] = "NULL"
			} else {
				row[i] = fmt.Sprintf("%v", v)
			}
		}
		result.Rows = append(result.Rows, row)
		count++
	}
	return result, nil
}
