package store

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
)

func TestDDLMigrationsFreshAndLegacyUpgrade(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "legacy.db")

	// Simulate an older database created before schema_migrations existed.
	raw, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := raw.Exec(`
		CREATE TABLE users (
			id TEXT PRIMARY KEY,
			username TEXT UNIQUE NOT NULL,
			password_hash TEXT NOT NULL,
			role TEXT NOT NULL DEFAULT 'admin',
			created_at TEXT NOT NULL
		);
		CREATE TABLE tunnels (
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
		);
	`); err != nil {
		t.Fatal(err)
	}
	_ = raw.Close()

	// Opening with Store must automatically apply all migrations idempotently.
	st, err := Open(dbPath)
	if err != nil {
		t.Fatalf("open and migrate legacy db: %v", err)
	}
	stats, err := st.GetDBStats(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if stats.SchemaVersion != LatestSchemaVersion() {
		t.Fatalf("expected schema version %d, got %d", LatestSchemaVersion(), stats.SchemaVersion)
	}
	if len(stats.Migrations) != len(ddlMigrations) {
		t.Fatalf("expected %d migration records, got %d", len(ddlMigrations), len(stats.Migrations))
	}

	// Re-running migrations should apply 0 new versions.
	applied, ver, err := st.RunMigrations(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if applied != 0 || ver != LatestSchemaVersion() {
		t.Fatalf("expected 0 newly applied migrations at v%d, got applied=%d ver=%d", LatestSchemaVersion(), applied, ver)
	}
	_ = st.Close()
}
