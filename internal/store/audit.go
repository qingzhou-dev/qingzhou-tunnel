package store

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"
)

type AuditFilter struct {
	Limit  int
	Offset int
	Prefix string
	Query  string
}

func (s *Store) AddAuditLog(ctx context.Context, entry AuditLog) error {
	if entry.ID == "" {
		entry.ID = uuid.NewString()
	}
	if entry.CreatedAt.IsZero() {
		entry.CreatedAt = time.Now().UTC()
	}
	if entry.Status == "" {
		entry.Status = "success"
	}
	if entry.Actor == "" {
		entry.Actor = "system"
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO audit_logs (id, created_at, actor, action, resource_type, resource_id, detail, client_ip, status)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		entry.ID,
		entry.CreatedAt.UTC().Format(time.RFC3339Nano),
		entry.Actor,
		entry.Action,
		entry.ResourceType,
		entry.ResourceID,
		entry.Detail,
		entry.ClientIP,
		entry.Status,
	)
	return err
}

func (s *Store) ListAuditLogs(ctx context.Context, f AuditFilter) ([]AuditLog, int, error) {
	if f.Limit <= 0 || f.Limit > 200 {
		f.Limit = 50
	}
	if f.Offset < 0 {
		f.Offset = 0
	}

	var conds []string
	var args []any

	if p := strings.TrimSpace(f.Prefix); p != "" {
		conds = append(conds, `action LIKE ?`)
		args = append(args, p+"%")
	}
	if q := strings.TrimSpace(f.Query); q != "" {
		like := "%" + q + "%"
		conds = append(conds, `(actor LIKE ? OR action LIKE ? OR resource_id LIKE ? OR detail LIKE ? OR client_ip LIKE ?)`)
		args = append(args, like, like, like, like, like)
	}

	where := ""
	if len(conds) > 0 {
		where = "WHERE " + strings.Join(conds, " AND ")
	}

	var total int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM audit_logs `+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	queryArgs := append(append([]any{}, args...), f.Limit, f.Offset)
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, created_at, actor, action, resource_type, resource_id, detail, client_ip, status
		FROM audit_logs
		`+where+`
		ORDER BY created_at DESC
		LIMIT ? OFFSET ?
	`, queryArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	out := make([]AuditLog, 0)
	for rows.Next() {
		var a AuditLog
		var tsStr string
		if err := rows.Scan(&a.ID, &tsStr, &a.Actor, &a.Action, &a.ResourceType, &a.ResourceID, &a.Detail, &a.ClientIP, &a.Status); err != nil {
			return nil, 0, err
		}
		a.CreatedAt, _ = time.Parse(time.RFC3339Nano, tsStr)
		out = append(out, a)
	}
	return out, total, rows.Err()
}
