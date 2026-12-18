package database

import (
	"context"
	"database/sql"
	"maps"
	"path/filepath"
	"testing"
	"time"
)

func TestInitDefaultSQLiteWAL(t *testing.T) {
	t.Setenv("SUBLINK_DB_PATH", t.TempDir())
	t.Setenv("SUBLINK_DSN", "")
	t.Setenv("SUBLINK_DEMO_MODE", "false")
	db := initSQLiteForTest(t)
	assertSQLiteJournalMode(t, db, "wal")

	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	if _, err := db.ExecContext(ctx, "CREATE TABLE items (value INTEGER); INSERT INTO items VALUES (1)"); err != nil {
		t.Fatal(err)
	}

	// Keep a reader on one physical connection while the other commits a write.
	reader, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = reader.Rollback() }()
	var value int
	if err := reader.QueryRowContext(ctx, "SELECT value FROM items").Scan(&value); err != nil || value != 1 {
		t.Fatalf("initial read = %d, error = %v", value, err)
	}
	writerConn, err := db.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = writerConn.Close() }()
	writer, err := writerConn.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = writer.Rollback() }()
	if _, err := writer.ExecContext(ctx, "UPDATE items SET value = 2"); err != nil {
		t.Fatal(err)
	}
	if err := writer.Commit(); err != nil {
		t.Fatalf("commit with reader still open: %v", err)
	}
	if err := reader.QueryRowContext(ctx, "SELECT value FROM items").Scan(&value); err != nil || value != 1 {
		t.Fatalf("reader snapshot = %d, error = %v", value, err)
	}

	next, err := writerConn.BeginTx(ctx, nil)
	if err != nil {
		t.Fatalf("begin again on writer connection: %v", err)
	}
	defer func() { _ = next.Rollback() }()
	if err := next.QueryRowContext(ctx, "SELECT value FROM items").Scan(&value); err != nil || value != 2 {
		t.Fatalf("new transaction read = %d, error = %v", value, err)
	}
}

func TestInitDefaultSQLiteUpgradesExistingDatabase(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("SUBLINK_DB_PATH", dir)
	t.Setenv("SUBLINK_DEMO_MODE", "false")
	t.Setenv("SUBLINK_DSN", "sqlite://"+filepath.Join(dir, "sublink.db"))
	legacy := initSQLiteForTest(t)
	assertSQLiteJournalMode(t, legacy, "delete")
	legacySettings := readSQLiteConnectionSettings(t, legacy)
	if _, err := legacy.ExecContext(t.Context(), "CREATE TABLE items (value INTEGER); INSERT INTO items VALUES (42)"); err != nil {
		t.Fatal(err)
	}
	if err := legacy.Close(); err != nil {
		t.Fatal(err)
	}

	t.Setenv("SUBLINK_DSN", "")
	for _, phase := range []string{"first default start", "restart"} {
		t.Run(phase, func(t *testing.T) {
			db := initSQLiteForTest(t)
			assertSQLiteJournalMode(t, db, "wal")
			if got := readSQLiteConnectionSettings(t, db); !maps.Equal(got, legacySettings) {
				t.Fatalf("connection settings = %v, want %v", got, legacySettings)
			}
			var value int
			if err := db.QueryRowContext(t.Context(), "SELECT value FROM items").Scan(&value); err != nil || value != 42 {
				t.Fatalf("existing data = %d, error = %v", value, err)
			}
		})
	}
}

func TestInitSQLiteRetainsExplicitAndDemoModes(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("SUBLINK_DB_PATH", dir)
	file := filepath.Join(dir, "custom.db")
	seed, err := sql.Open("sqlite", file)
	if err != nil {
		t.Fatal(err)
	}
	_, seedErr := seed.ExecContext(t.Context(), "CREATE TABLE items (value INTEGER)")
	closeErr := seed.Close()
	if seedErr != nil || closeErr != nil {
		t.Fatalf("create test database: exec = %v, close = %v", seedErr, closeErr)
	}

	for _, tc := range []struct {
		name, dsn, demo, mode string
		busyTimeout           int
	}{
		{"ordered pragmas", "sqlite://" + file + "?_pragma=journal_mode%28DELETE%29&_pragma=busy_timeout%28100%29&_pragma=busy_timeout%28250%29", "false", "delete", 250},
		{"read-only", "file:" + file + "?mode=ro", "false", "delete", 5000},
		{"memory", "file::memory:?cache=shared", "false", "memory", 5000},
		{"demo", "sqlite://" + file, "true", "memory", 5000},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("SUBLINK_DSN", tc.dsn)
			t.Setenv("SUBLINK_DEMO_MODE", tc.demo)
			db := initSQLiteForTest(t)
			assertSQLiteJournalMode(t, db, tc.mode)
			var timeout int
			if err := db.QueryRowContext(t.Context(), "PRAGMA busy_timeout").Scan(&timeout); err != nil || timeout != tc.busyTimeout {
				t.Fatalf("busy_timeout = %d, want %d, error = %v", timeout, tc.busyTimeout, err)
			}
		})
	}
}

func initSQLiteForTest(t *testing.T) *sql.DB {
	t.Helper()
	oldDB, oldDialect := DB, Dialect
	t.Cleanup(func() { DB, Dialect = oldDB, oldDialect })
	if err := Init(); err != nil {
		t.Fatal(err)
	}
	db, err := DB.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Error(err)
		}
	})
	return db
}

func assertSQLiteJournalMode(t *testing.T, db *sql.DB, want string) {
	t.Helper()
	var mode string
	if err := db.QueryRowContext(t.Context(), "PRAGMA journal_mode").Scan(&mode); err != nil || mode != want {
		t.Fatalf("journal_mode = %q, want %q, error = %v", mode, want, err)
	}
}

func readSQLiteConnectionSettings(t *testing.T, db *sql.DB) map[string]int {
	t.Helper()
	settings := make(map[string]int)
	for _, pragma := range []string{"busy_timeout", "foreign_keys", "synchronous", "cache_size"} {
		var value int
		if err := db.QueryRowContext(t.Context(), "PRAGMA "+pragma).Scan(&value); err != nil {
			t.Fatalf("read %s: %v", pragma, err)
		}
		settings[pragma] = value
	}
	return settings
}
