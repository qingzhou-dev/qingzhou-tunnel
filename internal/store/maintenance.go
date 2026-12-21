package store

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

var maintainedTables = []string{
	"users",
	"tunnels",
	"ingress_rules",
	"traffic_metrics_1m",
	"audit_logs",
}

func (s *Store) GetDBStats(ctx context.Context) (*DBStats, error) {
	st := &DBStats{
		Path:   s.path,
		Tables: make(map[string]int64, len(maintainedTables)),
	}
	if s.path != "" && s.path != ":memory:" {
		if fi, err := os.Stat(s.path); err == nil {
			st.FileSizeBytes = fi.Size()
		}
		if fi, err := os.Stat(s.path + "-wal"); err == nil {
			st.WALSizeBytes = fi.Size()
		}
		if fi, err := os.Stat(s.path + "-shm"); err == nil {
			st.SHMSizeBytes = fi.Size()
		}
	}

	_ = s.db.QueryRowContext(ctx, `PRAGMA journal_mode`).Scan(&st.JournalMode)
	_ = s.db.QueryRowContext(ctx, `PRAGMA page_size`).Scan(&st.PageSize)
	_ = s.db.QueryRowContext(ctx, `PRAGMA page_count`).Scan(&st.PageCount)
	_ = s.db.QueryRowContext(ctx, `PRAGMA freelist_count`).Scan(&st.FreelistCount)

	st.LatestSchemaVersion = LatestSchemaVersion()
	if migrations, ver, err := s.ListMigrations(ctx); err == nil {
		st.Migrations = migrations
		st.SchemaVersion = ver
	}

	for _, tbl := range maintainedTables {
		var count int64
		if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM `+tbl).Scan(&count); err == nil {
			st.Tables[tbl] = count
		}
	}
	return st, nil
}

func (s *Store) VacuumDB(ctx context.Context) (*VacuumResult, error) {
	before := s.totalDiskBytes()
	if s.path != "" && s.path != ":memory:" {
		if _, err := s.db.ExecContext(ctx, `PRAGMA wal_checkpoint(TRUNCATE)`); err != nil {
			return nil, fmt.Errorf("wal checkpoint: %w", err)
		}
	}
	if _, err := s.db.ExecContext(ctx, `VACUUM`); err != nil {
		return nil, fmt.Errorf("vacuum: %w", err)
	}
	if s.path != "" && s.path != ":memory:" {
		_, _ = s.db.ExecContext(ctx, `PRAGMA wal_checkpoint(TRUNCATE)`)
	}
	after := s.totalDiskBytes()
	reclaimed := max(int64(0), before-after)
	return &VacuumResult{
		BeforeBytes:    before,
		AfterBytes:     after,
		ReclaimedBytes: reclaimed,
	}, nil
}

func (s *Store) CleanupOldData(ctx context.Context, retentionDays int, cleanMetrics, cleanAudit bool) (*CleanupResult, error) {
	if retentionDays < 1 || retentionDays > 3650 {
		return nil, fmt.Errorf("retention_days must be between 1 and 3650")
	}
	cutoff := time.Now().UTC().Add(-time.Duration(retentionDays) * 24 * time.Hour)
	res := &CleanupResult{}

	if cleanMetrics {
		r, err := s.db.ExecContext(ctx, `DELETE FROM traffic_metrics_1m WHERE ts_minute < ?`, cutoff.Format("2006-01-02T15:04Z"))
		if err != nil {
			return nil, fmt.Errorf("cleanup traffic metrics: %w", err)
		}
		res.DeletedMetrics, _ = r.RowsAffected()
	}
	if cleanAudit {
		r, err := s.db.ExecContext(ctx, `DELETE FROM audit_logs WHERE created_at < ?`, cutoff.Format(time.RFC3339Nano))
		if err != nil {
			return nil, fmt.Errorf("cleanup audit logs: %w", err)
		}
		res.DeletedAuditLogs, _ = r.RowsAffected()
	}
	return res, nil
}

// BackupToTempFile creates an atomic, consistent SQLite snapshot using VACUUM INTO
// and returns the temporary file path for streaming to the caller.
func (s *Store) BackupToTempFile(ctx context.Context) (string, error) {
	f, err := os.CreateTemp("", "qingzhou-backup-*.db")
	if err != nil {
		return "", fmt.Errorf("create temp backup file: %w", err)
	}
	dest := filepath.Clean(f.Name())
	_ = f.Close()
	// SQLite VACUUM INTO fails if the target file already exists.
	_ = os.Remove(dest)

	quoted := "'" + strings.ReplaceAll(dest, "'", "''") + "'"
	if _, err := s.db.ExecContext(ctx, `VACUUM INTO `+quoted); err != nil {
		_ = os.Remove(dest)
		return "", fmt.Errorf("vacuum into backup: %w", err)
	}
	return dest, nil
}

func (s *Store) totalDiskBytes() int64 {
	if s.path == "" || s.path == ":memory:" {
		return 0
	}
	var sum int64
	for _, p := range []string{s.path, s.path + "-wal"} {
		if fi, err := os.Stat(p); err == nil {
			sum += fi.Size()
		}
	}
	return sum
}
