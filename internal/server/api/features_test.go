package api

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/qingzhou/qingzhou-tunnel/internal/protocol"
	"github.com/qingzhou/qingzhou-tunnel/internal/server/hub"
	"github.com/qingzhou/qingzhou-tunnel/internal/server/inspector"
	"github.com/qingzhou/qingzhou-tunnel/internal/store"
)

func TestAuditLogsDBMaintenanceAndAgentDownloads(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "test.db")
	st, err := store.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.EnsureAdmin(context.Background(), "admin", "secret-pass-123"); err != nil {
		t.Fatal(err)
	}

	ins := inspector.New(st, 50)
	h := hub.New(st, ins, nil)
	srv := New(st, h, nil, ins, store.Settings{
		PublicEdgeURL:    "http://127.0.0.1:8000",
		PublicTunnelAddr: "127.0.0.1:7844",
	}, "testfp")
	mux := http.NewServeMux()
	srv.Register(mux)

	var cookies []*http.Cookie
	var csrf string
	callAPI := func(method, path, body string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.RemoteAddr = "127.0.0.1:51000"
		for _, c := range cookies {
			req.AddCookie(c)
		}
		if method != http.MethodGet {
			n, _ := protocol.RandomHex(16)
			req.Header.Set("X-Request-Timestamp", fmt.Sprintf("%d", time.Now().UTC().UnixMilli()))
			req.Header.Set("X-Request-Nonce", n)
			if csrf != "" {
				req.Header.Set("X-CSRF-Token", csrf)
			}
		}
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		return rec
	}

	// 1. Login and capture session + csrf.
	loginRec := callAPI(http.MethodPost, "/api/v1/auth/login", `{"username":"admin","password":"secret-pass-123"}`)
	if loginRec.Code != http.StatusOK {
		t.Fatalf("login failed: %d %s", loginRec.Code, loginRec.Body.String())
	}
	cookies = loginRec.Result().Cookies()
	var loginPayload map[string]any
	if err := json.Unmarshal(loginRec.Body.Bytes(), &loginPayload); err != nil {
		t.Fatal(err)
	}
	csrf, _ = loginPayload["csrf_token"].(string)

	// 2. Create tunnel and verify download commands are included.
	createRec := callAPI(http.MethodPost, "/api/v1/tunnels", `{"name":"prod-node","description":"demo"}`)
	if createRec.Code != http.StatusCreated {
		t.Fatalf("create tunnel: %d %s", createRec.Code, createRec.Body.String())
	}
	var createPayload struct {
		Commands map[string]string `json:"commands"`
	}
	if err := json.Unmarshal(createRec.Body.Bytes(), &createPayload); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(createPayload.Commands["download_linux_amd64"], "/_qingzhou/agent/linux-amd64") {
		t.Fatalf("expected download_linux_amd64 command, got %+v", createPayload.Commands)
	}
	if !strings.Contains(createPayload.Commands["download_windows"], "/_qingzhou/agent/windows-amd64.exe") {
		t.Fatalf("expected download_windows command, got %+v", createPayload.Commands)
	}

	// 3. Agent downloads metadata endpoint.
	dlRec := callAPI(http.MethodGet, "/api/v1/system/agent-downloads", "")
	if dlRec.Code != http.StatusOK {
		t.Fatalf("agent-downloads: %d %s", dlRec.Code, dlRec.Body.String())
	}
	if !strings.Contains(dlRec.Body.String(), `"linux-amd64"`) {
		t.Fatalf("expected linux-amd64 in agent-downloads response: %s", dlRec.Body.String())
	}

	// 4. DB stats, vacuum, cleanup, and consistent SQLite backup.
	dbStatsRec := callAPI(http.MethodGet, "/api/v1/system/db", "")
	if dbStatsRec.Code != http.StatusOK {
		t.Fatalf("db stats: %d %s", dbStatsRec.Code, dbStatsRec.Body.String())
	}
	var stats store.DBStats
	if err := json.Unmarshal(dbStatsRec.Body.Bytes(), &stats); err != nil {
		t.Fatal(err)
	}
	if stats.Tables["tunnels"] != 1 {
		t.Fatalf("expected 1 tunnel in DBStats, got %d", stats.Tables["tunnels"])
	}
	if stats.SchemaVersion == 0 || stats.SchemaVersion != stats.LatestSchemaVersion {
		t.Fatalf("expected latest schema version, got %d / %d", stats.SchemaVersion, stats.LatestSchemaVersion)
	}

	migRec := callAPI(http.MethodPost, "/api/v1/system/db/migrate", `{}`)
	if migRec.Code != http.StatusOK {
		t.Fatalf("db migrate: %d %s", migRec.Code, migRec.Body.String())
	}

	// Seed an old audit log and old traffic bucket (> 40 days ago) and verify cleanup deletes them.
	oldTime := time.Now().UTC().Add(-45 * 24 * time.Hour)
	if err := st.AddAuditLog(context.Background(), store.AuditLog{
		CreatedAt: oldTime,
		Actor:     "admin",
		Action:    "legacy.event",
		Status:    "success",
	}); err != nil {
		t.Fatal(err)
	}
	if err := st.RecordTrafficBatch(context.Background(), map[string]*store.TrafficBucket{
		"k1": {
			Minute:   oldTime.Format("2006-01-02T15:04Z"),
			TunnelID: "t1",
			RuleID:   "r1",
			Requests: 5,
		},
	}); err != nil {
		t.Fatal(err)
	}

	cleanRec := callAPI(http.MethodPost, "/api/v1/system/db/cleanup", `{"retention_days":30,"clean_metrics":true,"clean_audit":true}`)
	if cleanRec.Code != http.StatusOK {
		t.Fatalf("db cleanup: %d %s", cleanRec.Code, cleanRec.Body.String())
	}
	var cleanRes store.CleanupResult
	if err := json.Unmarshal(cleanRec.Body.Bytes(), &cleanRes); err != nil {
		t.Fatal(err)
	}
	if cleanRes.DeletedMetrics != 1 || cleanRes.DeletedAuditLogs != 1 {
		t.Fatalf("expected 1 deleted metric and 1 deleted audit log, got %+v", cleanRes)
	}

	vacRec := callAPI(http.MethodPost, "/api/v1/system/db/vacuum", `{}`)
	if vacRec.Code != http.StatusOK {
		t.Fatalf("db vacuum: %d %s", vacRec.Code, vacRec.Body.String())
	}

	backupRec := callAPI(http.MethodPost, "/api/v1/system/db/backup", `{}`)
	if backupRec.Code != http.StatusOK {
		t.Fatalf("db backup: %d %s", backupRec.Code, backupRec.Body.String())
	}
	if !bytes.HasPrefix(backupRec.Body.Bytes(), []byte("SQLite format 3\x00")) {
		t.Fatalf("backup response is not a valid SQLite file")
	}

	// 5. Verify audit logs recorded auth, tunnel, and DB maintenance events.
	auditRec := callAPI(http.MethodGet, "/api/v1/audit-logs?limit=20", "")
	if auditRec.Code != http.StatusOK {
		t.Fatalf("audit logs: %d %s", auditRec.Code, auditRec.Body.String())
	}
	var auditResp struct {
		Logs  []store.AuditLog `json:"logs"`
		Total int              `json:"total"`
	}
	if err := json.Unmarshal(auditRec.Body.Bytes(), &auditResp); err != nil {
		t.Fatal(err)
	}
	if auditResp.Total < 4 {
		t.Fatalf("expected at least 4 audit logs, got %d", auditResp.Total)
	}
}
