package store

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/qingzhou/qingzhou-tunnel/internal/protocol"
	"golang.org/x/crypto/bcrypt"
	_ "modernc.org/sqlite"
)

var (
	ErrNotFound           = errors.New("not found")
	ErrAlreadyInitialized = errors.New("already initialized")
)

// dummyBcryptHash matches bcrypt.DefaultCost so failed lookups for nonexistent users
// spend equivalent CPU time and resist timing-based username enumeration.
var dummyBcryptHash []byte

func init() {
	dummyBcryptHash, _ = bcrypt.GenerateFromPassword([]byte("qingzhou-dummy-password"), bcrypt.DefaultCost)
}

type Store struct {
	db        *sql.DB
	path      string
	secretKey []byte
}

// SetSecretKey configures the AES-256-GCM key used to encrypt copyable tunnel tokens at rest.
func (s *Store) SetSecretKey(key []byte) {
	if len(key) == 32 {
		s.secretKey = append([]byte(nil), key...)
	}
}

func Open(path string) (*Store, error) {
	if path != ":memory:" {
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			return nil, fmt.Errorf("create db dir: %w", err)
		}
	}
	dsn := path
	if path != ":memory:" {
		dsn = fmt.Sprintf("file:%s?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)", path)
	}
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	db.SetMaxOpenConns(1)
	s := &Store{db: db, path: path}
	if _, _, err := s.RunMigrations(context.Background()); err != nil {
		_ = db.Close()
		return nil, err
	}
	// Reset stale online statuses from prior process crash.
	_, _ = db.Exec(`UPDATE tunnels SET status = 'offline'`)
	return s, nil
}

func (s *Store) Close() error {
	return s.db.Close()
}

// HashToken hashes a plaintext tunnel token with SHA-256.
func HashToken(token string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(token)))
	return hex.EncodeToString(sum[:])
}

// GenerateTunnelToken produces a cryptographically random tunnel token.
func GenerateTunnelToken() (plain, hash, prefix string, err error) {
	var raw [32]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", "", "", err
	}
	plain = "qz_" + base64.RawURLEncoding.EncodeToString(raw[:])
	hash = HashToken(plain)
	prefix = plain[:12] + "..."
	return plain, hash, prefix, nil
}

func (s *Store) HasAnyUser(ctx context.Context) (bool, error) {
	var count int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM users`).Scan(&count); err != nil {
		return false, err
	}
	return count > 0, nil
}

func (s *Store) CreateInitialAdmin(ctx context.Context, username, password string) (*User, error) {
	username = strings.TrimSpace(username)
	if len(username) < 3 {
		return nil, errors.New("username must be at least 3 characters")
	}
	if len(password) < 8 {
		return nil, errors.New("password must be at least 8 characters")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	var count int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM users`).Scan(&count); err != nil {
		return nil, err
	}
	if count > 0 {
		return nil, ErrAlreadyInitialized
	}

	now := time.Now().UTC()
	u := &User{
		ID:           uuid.NewString(),
		Username:     username,
		PasswordHash: string(hash),
		Role:         "admin",
		CreatedAt:    now,
	}
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO users (id, username, password_hash, role, created_at) VALUES (?, ?, ?, 'admin', ?)`,
		u.ID, u.Username, u.PasswordHash, now.Format(time.RFC3339Nano),
	); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return u, nil
}

func (s *Store) EnsureAdmin(ctx context.Context, username, password string) error {
	var count int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM users`).Scan(&count); err != nil {
		return err
	}
	if count > 0 {
		return nil
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx,
		`INSERT INTO users (id, username, password_hash, role, created_at) VALUES (?, ?, ?, 'admin', ?)`,
		uuid.NewString(), username, string(hash), time.Now().UTC().Format(time.RFC3339Nano),
	)
	return err
}

func (s *Store) AuthenticateUser(ctx context.Context, username, password string) (*User, error) {
	var u User
	var createdStr string
	err := s.db.QueryRowContext(ctx,
		`SELECT id, username, password_hash, role, created_at FROM users WHERE username = ?`, username,
	).Scan(&u.ID, &u.Username, &u.PasswordHash, &u.Role, &createdStr)
	if errors.Is(err, sql.ErrNoRows) {
		_ = bcrypt.CompareHashAndPassword(dummyBcryptHash, []byte(password))
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if err := bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(password)); err != nil {
		return nil, ErrNotFound
	}
	u.CreatedAt, _ = time.Parse(time.RFC3339Nano, createdStr)
	return &u, nil
}

func (s *Store) GetUserByID(ctx context.Context, id string) (*User, error) {
	var u User
	var createdStr string
	err := s.db.QueryRowContext(ctx,
		`SELECT id, username, password_hash, role, created_at FROM users WHERE id = ?`, id,
	).Scan(&u.ID, &u.Username, &u.PasswordHash, &u.Role, &createdStr)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	u.CreatedAt, _ = time.Parse(time.RFC3339Nano, createdStr)
	return &u, nil
}

func (s *Store) UpdateUserPassword(ctx context.Context, userID, oldPass, newPass string) error {
	u, err := s.GetUserByID(ctx, userID)
	if err != nil {
		return err
	}
	if err := bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(oldPass)); err != nil {
		return errors.New("current password is incorrect")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(newPass), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `UPDATE users SET password_hash = ? WHERE id = ?`, string(hash), userID)
	return err
}

func (s *Store) CreateTunnel(ctx context.Context, name, description string) (*Tunnel, string, error) {
	plain, hash, prefix, err := GenerateTunnelToken()
	if err != nil {
		return nil, "", err
	}
	now := time.Now().UTC()
	nowStr := now.Format(time.RFC3339Nano)
	t := &Tunnel{
		ID:          uuid.NewString(),
		Name:        strings.TrimSpace(name),
		Description: strings.TrimSpace(description),
		TokenHash:   hash,
		TokenPrefix: prefix,
		Status:      "offline",
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	storedToken, err := encryptSecret(s.secretKey, plain)
	if err != nil {
		return nil, "", err
	}
	_, err = s.db.ExecContext(ctx,
		`INSERT INTO tunnels (id, name, description, token_hash, token_prefix, token_plain, status, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, 'offline', ?, ?)`,
		t.ID, t.Name, t.Description, t.TokenHash, t.TokenPrefix, storedToken, nowStr, nowStr,
	)
	if err != nil {
		return nil, "", err
	}
	return t, plain, nil
}

func (s *Store) ListTunnels(ctx context.Context) ([]Tunnel, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT t.id, t.name, t.description, t.token_prefix, t.status, t.transport_mode,
		       t.client_version, t.client_host, t.remote_ip, t.last_seen_at, t.created_at, t.updated_at,
		       COUNT(r.id) AS rule_count
		FROM tunnels t
		LEFT JOIN ingress_rules r ON r.tunnel_id = t.id
		GROUP BY t.id
		ORDER BY t.created_at DESC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Tunnel, 0)
	for rows.Next() {
		var t Tunnel
		var lastSeen sql.NullString
		var createdStr, updatedStr string
		if err := rows.Scan(
			&t.ID, &t.Name, &t.Description, &t.TokenPrefix, &t.Status, &t.TransportMode,
			&t.ClientVersion, &t.ClientHost, &t.RemoteIP, &lastSeen, &createdStr, &updatedStr, &t.RuleCount,
		); err != nil {
			return nil, err
		}
		if lastSeen.Valid && lastSeen.String != "" {
			if ts, err := time.Parse(time.RFC3339Nano, lastSeen.String); err == nil {
				t.LastSeenAt = &ts
			}
		}
		t.CreatedAt, _ = time.Parse(time.RFC3339Nano, createdStr)
		t.UpdatedAt, _ = time.Parse(time.RFC3339Nano, updatedStr)
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *Store) GetTunnel(ctx context.Context, id string) (*Tunnel, error) {
	var t Tunnel
	var lastSeen sql.NullString
	var createdStr, updatedStr string
	err := s.db.QueryRowContext(ctx, `
		SELECT t.id, t.name, t.description, t.token_prefix, t.status, t.transport_mode,
		       t.client_version, t.client_host, t.remote_ip, t.last_seen_at, t.created_at, t.updated_at,
		       (SELECT COUNT(*) FROM ingress_rules r WHERE r.tunnel_id = t.id)
		FROM tunnels t WHERE t.id = ?
	`, id).Scan(
		&t.ID, &t.Name, &t.Description, &t.TokenPrefix, &t.Status, &t.TransportMode,
		&t.ClientVersion, &t.ClientHost, &t.RemoteIP, &lastSeen, &createdStr, &updatedStr, &t.RuleCount,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if lastSeen.Valid && lastSeen.String != "" {
		if ts, err := time.Parse(time.RFC3339Nano, lastSeen.String); err == nil {
			t.LastSeenAt = &ts
		}
	}
	t.CreatedAt, _ = time.Parse(time.RFC3339Nano, createdStr)
	t.UpdatedAt, _ = time.Parse(time.RFC3339Nano, updatedStr)
	return &t, nil
}

func (s *Store) GetTunnelByToken(ctx context.Context, token string) (*Tunnel, error) {
	hash := HashToken(token)
	var t Tunnel
	var createdStr, updatedStr string
	err := s.db.QueryRowContext(ctx,
		`SELECT id, name, description, token_prefix, status, created_at, updated_at FROM tunnels WHERE token_hash = ?`,
		hash,
	).Scan(&t.ID, &t.Name, &t.Description, &t.TokenPrefix, &t.Status, &createdStr, &updatedStr)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	t.CreatedAt, _ = time.Parse(time.RFC3339Nano, createdStr)
	t.UpdatedAt, _ = time.Parse(time.RFC3339Nano, updatedStr)
	return &t, nil
}

func (s *Store) UpdateTunnel(ctx context.Context, id, name, description string) (*Tunnel, error) {
	nowStr := time.Now().UTC().Format(time.RFC3339Nano)
	res, err := s.db.ExecContext(ctx,
		`UPDATE tunnels SET name = ?, description = ?, updated_at = ? WHERE id = ?`,
		strings.TrimSpace(name), strings.TrimSpace(description), nowStr, id,
	)
	if err != nil {
		return nil, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil, ErrNotFound
	}
	return s.GetTunnel(ctx, id)
}

func (s *Store) GetTunnelToken(ctx context.Context, id string) (*Tunnel, string, error) {
	t, err := s.GetTunnel(ctx, id)
	if err != nil {
		return nil, "", err
	}
	var raw sql.NullString
	if err := s.db.QueryRowContext(ctx, `SELECT token_plain FROM tunnels WHERE id = ?`, id).Scan(&raw); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, "", ErrNotFound
		}
		return nil, "", err
	}
	plain, err := decryptSecret(s.secretKey, raw.String)
	if err != nil {
		return nil, "", err
	}
	return t, plain, nil
}

func (s *Store) RotateTunnelToken(ctx context.Context, id string) (*Tunnel, string, error) {
	plain, hash, prefix, err := GenerateTunnelToken()
	if err != nil {
		return nil, "", err
	}
	storedToken, err := encryptSecret(s.secretKey, plain)
	if err != nil {
		return nil, "", err
	}
	nowStr := time.Now().UTC().Format(time.RFC3339Nano)
	res, err := s.db.ExecContext(ctx,
		`UPDATE tunnels SET token_hash = ?, token_prefix = ?, token_plain = ?, updated_at = ? WHERE id = ?`,
		hash, prefix, storedToken, nowStr, id,
	)
	if err != nil {
		return nil, "", err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil, "", ErrNotFound
	}
	t, err := s.GetTunnel(ctx, id)
	return t, plain, err
}

func (s *Store) DeleteTunnel(ctx context.Context, id string) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM tunnels WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) MarkTunnelOnline(ctx context.Context, id, mode, version, clientHost, remoteIP string) error {
	nowStr := time.Now().UTC().Format(time.RFC3339Nano)
	_, err := s.db.ExecContext(ctx,
		`UPDATE tunnels SET status = 'online', transport_mode = ?, client_version = ?, client_host = ?, remote_ip = ?, last_seen_at = ?, updated_at = ? WHERE id = ?`,
		mode, version, clientHost, remoteIP, nowStr, nowStr, id,
	)
	return err
}

func (s *Store) TouchTunnelHeartbeat(ctx context.Context, id string) error {
	nowStr := time.Now().UTC().Format(time.RFC3339Nano)
	_, err := s.db.ExecContext(ctx, `UPDATE tunnels SET last_seen_at = ? WHERE id = ?`, nowStr, id)
	return err
}

func (s *Store) MarkTunnelOffline(ctx context.Context, id string) error {
	nowStr := time.Now().UTC().Format(time.RFC3339Nano)
	_, err := s.db.ExecContext(ctx,
		`UPDATE tunnels SET status = 'offline', last_seen_at = ?, updated_at = ? WHERE id = ?`,
		nowStr, nowStr, id,
	)
	return err
}

func normalizeRule(r *Rule) {
	r.Hostname = strings.ToLower(strings.TrimSpace(r.Hostname))
	r.PathPrefix = strings.TrimSpace(r.PathPrefix)
	if r.PathPrefix != "" && !strings.HasPrefix(r.PathPrefix, "/") {
		r.PathPrefix = "/" + r.PathPrefix
	}
	r.ServiceURL = strings.TrimSpace(r.ServiceURL)
	if r.Protocol == "" {
		switch {
		case strings.HasPrefix(r.ServiceURL, "https://"):
			r.Protocol = protocol.RuleProtocolHTTPS
		case strings.HasPrefix(r.ServiceURL, "ssh://"):
			r.Protocol = protocol.RuleProtocolSSH
		case strings.HasPrefix(r.ServiceURL, "tcp://"):
			r.Protocol = protocol.RuleProtocolTCP
		default:
			r.Protocol = protocol.RuleProtocolHTTP
		}
	}
	if r.Access.Mode == "" {
		r.Access.Mode = protocol.AccessNone
	}
	if r.Priority == 0 {
		r.Priority = 100
	}
	if r.Protocol != protocol.RuleProtocolTCP && r.Protocol != protocol.RuleProtocolSSH {
		r.PublicPort = 0
	} else {
		r.PathPrefix = ""
		r.HostOverride = ""
		if r.Hostname == "" && r.PublicPort > 0 {
			r.Hostname = fmt.Sprintf("%s-%d", r.Protocol, r.PublicPort)
		}
	}
}

func (s *Store) validatePublicPort(ctx context.Context, r *Rule, excludeID string) error {
	if r.PublicPort == 0 {
		return nil
	}
	if r.Protocol != protocol.RuleProtocolTCP && r.Protocol != protocol.RuleProtocolSSH {
		r.PublicPort = 0
		return nil
	}
	if r.PublicPort < 1 || r.PublicPort > 65535 {
		return errors.New("public_port must be between 1 and 65535")
	}
	if !r.Enabled {
		return nil
	}
	var count int
	err := s.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM ingress_rules WHERE enabled = 1 AND public_port = ? AND id != ?`,
		r.PublicPort, excludeID,
	).Scan(&count)
	if err != nil {
		return err
	}
	if count > 0 {
		return fmt.Errorf("public port %d is already in use by another enabled route", r.PublicPort)
	}
	return nil
}

func (s *Store) CreateRule(ctx context.Context, r *Rule) (*Rule, error) {
	normalizeRule(r)
	if r.TunnelID == "" || r.Hostname == "" || r.ServiceURL == "" {
		return nil, errors.New("tunnel_id, hostname and service_url are required")
	}
	if err := s.validatePublicPort(ctx, r, ""); err != nil {
		return nil, err
	}
	if _, err := s.GetTunnel(ctx, r.TunnelID); err != nil {
		return nil, err
	}
	accessBytes, err := json.Marshal(r.Access)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	nowStr := now.Format(time.RFC3339Nano)
	r.ID = uuid.NewString()
	r.CreatedAt = now
	r.UpdatedAt = now
	_, err = s.db.ExecContext(ctx, `
		INSERT INTO ingress_rules
			(id, tunnel_id, priority, hostname, path_prefix, service_url, protocol, public_port, host_override, origin_tls_verify, enabled, access_json, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		r.ID, r.TunnelID, r.Priority, r.Hostname, r.PathPrefix, r.ServiceURL, string(r.Protocol), r.PublicPort,
		r.HostOverride, boolToInt(r.OriginTLSVerify), boolToInt(r.Enabled), string(accessBytes), nowStr, nowStr,
	)
	if err != nil {
		return nil, err
	}
	return s.GetRule(ctx, r.ID)
}

func (s *Store) scanRule(scanner interface{ Scan(...any) error }) (*Rule, error) {
	var r Rule
	var proto, accessJSON, createdStr, updatedStr string
	var verify, enabled int
	if err := scanner.Scan(
		&r.ID, &r.TunnelID, &r.TunnelName, &r.Priority, &r.Hostname, &r.PathPrefix,
		&r.ServiceURL, &proto, &r.PublicPort, &r.HostOverride, &verify, &enabled, &accessJSON, &createdStr, &updatedStr,
	); err != nil {
		return nil, err
	}
	r.Protocol = protocol.RuleProtocol(proto)
	r.OriginTLSVerify = verify != 0
	r.Enabled = enabled != 0
	if accessJSON != "" {
		_ = json.Unmarshal([]byte(accessJSON), &r.Access)
	}
	if r.Access.Mode == "" {
		r.Access.Mode = protocol.AccessNone
	}
	r.CreatedAt, _ = time.Parse(time.RFC3339Nano, createdStr)
	r.UpdatedAt, _ = time.Parse(time.RFC3339Nano, updatedStr)
	return &r, nil
}

const ruleSelectSQL = `
	SELECT r.id, r.tunnel_id, t.name, r.priority, r.hostname, r.path_prefix,
	       r.service_url, r.protocol, r.public_port, r.host_override, r.origin_tls_verify, r.enabled,
	       r.access_json, r.created_at, r.updated_at
	FROM ingress_rules r
	JOIN tunnels t ON t.id = r.tunnel_id
`

func (s *Store) GetRule(ctx context.Context, id string) (*Rule, error) {
	r, err := s.scanRule(s.db.QueryRowContext(ctx, ruleSelectSQL+` WHERE r.id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return r, err
}

func (s *Store) ListRules(ctx context.Context, tunnelID string) ([]Rule, error) {
	query := ruleSelectSQL
	var args []any
	if tunnelID != "" {
		query += ` WHERE r.tunnel_id = ?`
		args = append(args, tunnelID)
	}
	query += ` ORDER BY r.priority ASC, length(r.path_prefix) DESC, r.created_at ASC`
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Rule, 0)
	for rows.Next() {
		r, err := s.scanRule(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *r)
	}
	return out, rows.Err()
}

func (s *Store) ListEnabledRules(ctx context.Context) ([]Rule, error) {
	rows, err := s.db.QueryContext(ctx,
		ruleSelectSQL+` WHERE r.enabled = 1 ORDER BY r.priority ASC, length(r.path_prefix) DESC, r.created_at ASC`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Rule, 0)
	for rows.Next() {
		r, err := s.scanRule(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *r)
	}
	return out, rows.Err()
}

func (s *Store) UpdateRule(ctx context.Context, id string, r *Rule) (*Rule, error) {
	normalizeRule(r)
	if err := s.validatePublicPort(ctx, r, id); err != nil {
		return nil, err
	}
	accessBytes, err := json.Marshal(r.Access)
	if err != nil {
		return nil, err
	}
	nowStr := time.Now().UTC().Format(time.RFC3339Nano)
	res, err := s.db.ExecContext(ctx, `
		UPDATE ingress_rules SET
			tunnel_id = ?, priority = ?, hostname = ?, path_prefix = ?, service_url = ?,
			protocol = ?, public_port = ?, host_override = ?, origin_tls_verify = ?, enabled = ?,
			access_json = ?, updated_at = ?
		WHERE id = ?`,
		r.TunnelID, r.Priority, r.Hostname, r.PathPrefix, r.ServiceURL,
		string(r.Protocol), r.PublicPort, r.HostOverride, boolToInt(r.OriginTLSVerify), boolToInt(r.Enabled),
		string(accessBytes), nowStr, id,
	)
	if err != nil {
		return nil, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil, ErrNotFound
	}
	return s.GetRule(ctx, id)
}

func (s *Store) DeleteRule(ctx context.Context, id string) (string, error) {
	r, err := s.GetRule(ctx, id)
	if err != nil {
		return "", err
	}
	if _, err := s.db.ExecContext(ctx, `DELETE FROM ingress_rules WHERE id = ?`, id); err != nil {
		return "", err
	}
	return r.TunnelID, nil
}

func (s *Store) ReorderRules(ctx context.Context, ids []string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	nowStr := time.Now().UTC().Format(time.RFC3339Nano)
	for i, id := range ids {
		if _, err := tx.ExecContext(ctx, `UPDATE ingress_rules SET priority = ?, updated_at = ? WHERE id = ?`, (i+1)*10, nowStr, id); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) HasEnabledHostname(ctx context.Context, hostname string) (bool, error) {
	host := strings.ToLower(strings.TrimSpace(hostname))
	var count int
	err := s.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM ingress_rules WHERE enabled = 1 AND hostname = ?`, host,
	).Scan(&count)
	return count > 0, err
}

func (s *Store) RecordTrafficBatch(ctx context.Context, buckets map[string]*TrafficBucket) error {
	if len(buckets) == 0 {
		return nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	stmt, err := tx.PrepareContext(ctx, `
		INSERT INTO traffic_metrics_1m
			(ts_minute, tunnel_id, rule_id, requests, bytes_in, bytes_out, errors_4xx, errors_5xx, latency_sum_ms)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(ts_minute, tunnel_id, rule_id) DO UPDATE SET
			requests = requests + excluded.requests,
			bytes_in = bytes_in + excluded.bytes_in,
			bytes_out = bytes_out + excluded.bytes_out,
			errors_4xx = errors_4xx + excluded.errors_4xx,
			errors_5xx = errors_5xx + excluded.errors_5xx,
			latency_sum_ms = latency_sum_ms + excluded.latency_sum_ms
	`)
	if err != nil {
		return err
	}
	defer stmt.Close()
	for _, b := range buckets {
		if _, err := stmt.ExecContext(ctx,
			b.Minute, b.TunnelID, b.RuleID, b.Requests, b.BytesIn, b.BytesOut, b.Errors4xx, b.Errors5xx, b.LatencySumMs,
		); err != nil {
			return err
		}
	}
	return tx.Commit()
}

type TrafficBucket struct {
	Minute       string
	TunnelID     string
	RuleID       string
	Requests     int64
	BytesIn      int64
	BytesOut     int64
	Errors4xx    int64
	Errors5xx    int64
	LatencySumMs int64
}

func (s *Store) GetDashboardStats(ctx context.Context, minutes ...int) (*DashboardStats, error) {
	windowMin := 1440
	if len(minutes) > 0 && minutes[0] > 0 && minutes[0] <= 1440 {
		windowMin = minutes[0]
	}
	st := &DashboardStats{}
	_ = s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM tunnels`).Scan(&st.TotalTunnels)
	_ = s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM tunnels WHERE status = 'online'`).Scan(&st.OnlineTunnels)
	_ = s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM ingress_rules`).Scan(&st.TotalRules)
	_ = s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM ingress_rules WHERE enabled = 1`).Scan(&st.EnabledRules)

	since := time.Now().UTC().Add(-time.Duration(windowMin) * time.Minute).Format("2006-01-02T15:04Z")
	_ = s.db.QueryRowContext(ctx, `
		SELECT COALESCE(SUM(requests),0), COALESCE(SUM(bytes_in),0), COALESCE(SUM(bytes_out),0),
		       COALESCE(SUM(errors_4xx),0), COALESCE(SUM(errors_5xx),0)
		FROM traffic_metrics_1m WHERE ts_minute >= ?`, since,
	).Scan(&st.Requests24h, &st.BytesIn24h, &st.BytesOut24h, &st.Errors4xx24h, &st.Errors5xx24h)
	return st, nil
}

func (s *Store) GetTunnelTraffic24h(ctx context.Context, minutes ...int) (map[string][2]int64, error) {
	windowMin := 1440
	if len(minutes) > 0 && minutes[0] > 0 && minutes[0] <= 1440 {
		windowMin = minutes[0]
	}
	since := time.Now().UTC().Add(-time.Duration(windowMin) * time.Minute).Format("2006-01-02T15:04Z")
	rows, err := s.db.QueryContext(ctx, `
		SELECT tunnel_id, COALESCE(SUM(bytes_in),0), COALESCE(SUM(bytes_out),0)
		FROM traffic_metrics_1m
		WHERE ts_minute >= ?
		GROUP BY tunnel_id
	`, since)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[string][2]int64)
	for rows.Next() {
		var id string
		var bin, bout int64
		if err := rows.Scan(&id, &bin, &bout); err != nil {
			return nil, err
		}
		out[id] = [2]int64{bin, bout}
	}
	return out, rows.Err()
}

func (s *Store) GetTrafficTimeseries(ctx context.Context, minutes int, tunnelID ...string) ([]TrafficPoint, error) {
	if minutes <= 0 || minutes > 1440 {
		minutes = 60
	}
	since := time.Now().UTC().Add(-time.Duration(minutes) * time.Minute).Format("2006-01-02T15:04Z")
	var (
		rows *sql.Rows
		err  error
	)
	tid := ""
	if len(tunnelID) > 0 {
		tid = strings.TrimSpace(tunnelID[0])
	}
	if tid != "" {
		rows, err = s.db.QueryContext(ctx, `
			SELECT ts_minute, SUM(requests), SUM(bytes_in), SUM(bytes_out),
			       SUM(errors_4xx), SUM(errors_5xx), SUM(latency_sum_ms)
			FROM traffic_metrics_1m
			WHERE ts_minute >= ? AND tunnel_id = ?
			GROUP BY ts_minute
			ORDER BY ts_minute ASC
		`, since, tid)
	} else {
		rows, err = s.db.QueryContext(ctx, `
			SELECT ts_minute, SUM(requests), SUM(bytes_in), SUM(bytes_out),
			       SUM(errors_4xx), SUM(errors_5xx), SUM(latency_sum_ms)
			FROM traffic_metrics_1m
			WHERE ts_minute >= ?
			GROUP BY ts_minute
			ORDER BY ts_minute ASC
		`, since)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]TrafficPoint, 0)
	for rows.Next() {
		var p TrafficPoint
		var latSum int64
		if err := rows.Scan(&p.Minute, &p.Requests, &p.BytesIn, &p.BytesOut, &p.Errors4xx, &p.Errors5xx, &latSum); err != nil {
			return nil, err
		}
		if p.Requests > 0 {
			p.AvgLatencyMs = latSum / p.Requests
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *Store) GetSettings(ctx context.Context, defaults Settings) (Settings, error) {
	out := defaults
	rows, err := s.db.QueryContext(ctx, `SELECT key, value FROM settings`)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			continue
		}
		switch k {
		case "base_domain":
			out.BaseDomain = v
		case "panel_host":
			out.PanelHost = v
		case "public_edge_url":
			out.PublicEdgeURL = v
		case "public_tunnel_addr":
			out.PublicTunnelAddr = v
		case "acme_email":
			out.ACMEEmail = v
		case "tls_mode":
			out.TLSMode = v
		case "default_not_found_msg":
			out.DefaultNotFoundMsg = v
		}
	}
	return out, nil
}

func (s *Store) SaveSettings(ctx context.Context, st Settings) error {
	kv := map[string]string{
		"base_domain":           strings.TrimSpace(st.BaseDomain),
		"panel_host":            strings.TrimSpace(st.PanelHost),
		"public_edge_url":       strings.TrimRight(strings.TrimSpace(st.PublicEdgeURL), "/"),
		"public_tunnel_addr":    strings.TrimSpace(st.PublicTunnelAddr),
		"acme_email":            strings.TrimSpace(st.ACMEEmail),
		"tls_mode":              strings.TrimSpace(st.TLSMode),
		"default_not_found_msg": strings.TrimSpace(st.DefaultNotFoundMsg),
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	for k, v := range kv {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO settings (key, value) VALUES (?, ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value`,
			k, v,
		); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
