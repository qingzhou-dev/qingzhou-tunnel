package store

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"fmt"
	"strings"
	"time"
)

type ddlMigration struct {
	Version int
	Name    string
	Stmts   []string
}

var ddlMigrations = []ddlMigration{
	{
		Version: 1,
		Name:    "初始化核心表结构（用户、隧道、路由规则、流量指标、系统设置）",
		Stmts: []string{
			`CREATE TABLE IF NOT EXISTS users (
				id TEXT PRIMARY KEY,
				username TEXT UNIQUE NOT NULL,
				password_hash TEXT NOT NULL,
				role TEXT NOT NULL DEFAULT 'admin',
				created_at TEXT NOT NULL
			);`,
			`CREATE TABLE IF NOT EXISTS tunnels (
				id TEXT PRIMARY KEY,
				name TEXT NOT NULL,
				description TEXT NOT NULL DEFAULT '',
				token_hash TEXT UNIQUE NOT NULL,
				token_prefix TEXT NOT NULL,
				status TEXT NOT NULL DEFAULT 'offline',
				transport_mode TEXT NOT NULL DEFAULT '',
				client_version TEXT NOT NULL DEFAULT '',
				client_host TEXT NOT NULL DEFAULT '',
				remote_ip TEXT NOT NULL DEFAULT '',
				last_seen_at TEXT,
				created_at TEXT NOT NULL,
				updated_at TEXT NOT NULL
			);`,
			`CREATE TABLE IF NOT EXISTS ingress_rules (
				id TEXT PRIMARY KEY,
				tunnel_id TEXT NOT NULL REFERENCES tunnels(id) ON DELETE CASCADE,
				priority INTEGER NOT NULL DEFAULT 100,
				hostname TEXT NOT NULL,
				path_prefix TEXT NOT NULL DEFAULT '',
				service_url TEXT NOT NULL,
				protocol TEXT NOT NULL DEFAULT 'http',
				host_override TEXT NOT NULL DEFAULT '',
				origin_tls_verify INTEGER NOT NULL DEFAULT 1,
				enabled INTEGER NOT NULL DEFAULT 1,
				access_json TEXT NOT NULL DEFAULT '{"mode":"none"}',
				created_at TEXT NOT NULL,
				updated_at TEXT NOT NULL
			);`,
			`CREATE INDEX IF NOT EXISTS idx_rules_hostname ON ingress_rules(hostname);`,
			`CREATE INDEX IF NOT EXISTS idx_rules_tunnel ON ingress_rules(tunnel_id);`,
			`CREATE TABLE IF NOT EXISTS traffic_metrics_1m (
				ts_minute TEXT NOT NULL,
				tunnel_id TEXT NOT NULL,
				rule_id TEXT NOT NULL,
				requests INTEGER NOT NULL DEFAULT 0,
				bytes_in INTEGER NOT NULL DEFAULT 0,
				bytes_out INTEGER NOT NULL DEFAULT 0,
				errors_4xx INTEGER NOT NULL DEFAULT 0,
				errors_5xx INTEGER NOT NULL DEFAULT 0,
				latency_sum_ms INTEGER NOT NULL DEFAULT 0,
				PRIMARY KEY (ts_minute, tunnel_id, rule_id)
			);`,
			`CREATE TABLE IF NOT EXISTS settings (
				key TEXT PRIMARY KEY,
				value TEXT NOT NULL
			);`,
		},
	},
	{
		Version: 2,
		Name:    "新增管理员操作审计日志表与查询索引",
		Stmts: []string{
			`CREATE TABLE IF NOT EXISTS audit_logs (
				id TEXT PRIMARY KEY,
				created_at TEXT NOT NULL,
				actor TEXT NOT NULL,
				action TEXT NOT NULL,
				resource_type TEXT NOT NULL DEFAULT '',
				resource_id TEXT NOT NULL DEFAULT '',
				detail TEXT NOT NULL DEFAULT '',
				client_ip TEXT NOT NULL DEFAULT '',
				status TEXT NOT NULL DEFAULT 'success'
			);`,
			`CREATE INDEX IF NOT EXISTS idx_audit_created_at ON audit_logs(created_at DESC);`,
			`CREATE INDEX IF NOT EXISTS idx_audit_action ON audit_logs(action);`,
		},
	},
	{
		Version: 3,
		Name:    "补充路由优先级与分钟级流量查询索引",
		Stmts: []string{
			`CREATE INDEX IF NOT EXISTS idx_rules_enabled_priority ON ingress_rules(enabled, priority ASC);`,
			`CREATE INDEX IF NOT EXISTS idx_traffic_minute ON traffic_metrics_1m(ts_minute);`,
		},
	},
	{
		Version: 4,
		Name:    "隧道表新增可随时复制的令牌字段（token_plain）",
		Stmts: []string{
			`ALTER TABLE tunnels ADD COLUMN token_plain TEXT NOT NULL DEFAULT '';`,
		},
	},
	{
		Version: 5,
		Name:    "路由表新增公网直连 TCP 监听端口字段（public_port）",
		Stmts: []string{
			`ALTER TABLE ingress_rules ADD COLUMN public_port INTEGER NOT NULL DEFAULT 0;`,
		},
	},
}

func LatestSchemaVersion() int {
	if len(ddlMigrations) == 0 {
		return 0
	}
	return ddlMigrations[len(ddlMigrations)-1].Version
}

func migrationChecksum(m ddlMigration) string {
	sum := sha256.Sum256([]byte(strings.Join(m.Stmts, "\n")))
	return hex.EncodeToString(sum[:8])
}

// RunMigrations applies all pending DDL schema migrations atomically in version order.
// It returns the number of newly applied migrations and the resulting schema version.
func (s *Store) RunMigrations(ctx context.Context) (appliedCount int, currentVersion int, err error) {
	if _, err := s.db.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS schema_migrations (
			version INTEGER PRIMARY KEY,
			name TEXT NOT NULL,
			applied_at TEXT NOT NULL,
			checksum TEXT NOT NULL
		);
	`); err != nil {
		return 0, 0, fmt.Errorf("create schema_migrations table: %w", err)
	}

	applied := make(map[int]string)
	rows, err := s.db.QueryContext(ctx, `SELECT version, checksum FROM schema_migrations`)
	if err != nil {
		return 0, 0, fmt.Errorf("query applied migrations: %w", err)
	}
	for rows.Next() {
		var ver int
		var chk string
		if err := rows.Scan(&ver, &chk); err != nil {
			_ = rows.Close()
			return 0, 0, err
		}
		applied[ver] = chk
		if ver > currentVersion {
			currentVersion = ver
		}
	}
	if err := rows.Close(); err != nil {
		return 0, 0, err
	}

	for _, m := range ddlMigrations {
		if _, ok := applied[m.Version]; ok {
			continue
		}
		tx, err := s.db.BeginTx(ctx, nil)
		if err != nil {
			return appliedCount, currentVersion, fmt.Errorf("begin migration v%d: %w", m.Version, err)
		}
		for _, stmt := range m.Stmts {
			if _, err := tx.ExecContext(ctx, stmt); err != nil {
				_ = tx.Rollback()
				return appliedCount, currentVersion, fmt.Errorf("execute migration v%d (%s): %w", m.Version, m.Name, err)
			}
		}
		nowStr := time.Now().UTC().Format(time.RFC3339Nano)
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO schema_migrations (version, name, applied_at, checksum) VALUES (?, ?, ?, ?)`,
			m.Version, m.Name, nowStr, migrationChecksum(m),
		); err != nil {
			_ = tx.Rollback()
			return appliedCount, currentVersion, fmt.Errorf("record migration v%d: %w", m.Version, err)
		}
		if err := tx.Commit(); err != nil {
			return appliedCount, currentVersion, fmt.Errorf("commit migration v%d: %w", m.Version, err)
		}
		appliedCount++
		if m.Version > currentVersion {
			currentVersion = m.Version
		}
	}
	return appliedCount, currentVersion, nil
}

// ListMigrations returns all recorded schema migrations ordered by version descending.
func (s *Store) ListMigrations(ctx context.Context) ([]SchemaMigrationInfo, int, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT version, name, checksum, applied_at
		FROM schema_migrations
		ORDER BY version DESC
	`)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var out []SchemaMigrationInfo
	var maxVer int
	for rows.Next() {
		var m SchemaMigrationInfo
		var tsStr string
		if err := rows.Scan(&m.Version, &m.Name, &m.Checksum, &tsStr); err != nil {
			return nil, 0, err
		}
		m.AppliedAt, _ = time.Parse(time.RFC3339Nano, tsStr)
		if m.Version > maxVer {
			maxVer = m.Version
		}
		out = append(out, m)
	}
	return out, maxVer, rows.Err()
}

// ensureColumnExists is available for future ALTER TABLE ADD COLUMN migrations to stay idempotent.
func ensureColumnExists(ctx context.Context, tx *sql.Tx, table, column, columnDef string) error {
	rows, err := tx.QueryContext(ctx, `PRAGMA table_info(`+table+`)`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var cid int
		var name, typ string
		var notnull, pk int
		var dflt sql.NullString
		if err := rows.Scan(&cid, &name, &typ, &notnull, &dflt, &pk); err != nil {
			return err
		}
		if strings.EqualFold(name, column) {
			return nil
		}
	}
	_, err = tx.ExecContext(ctx, fmt.Sprintf(`ALTER TABLE %s ADD COLUMN %s %s`, table, column, columnDef))
	return err
}
