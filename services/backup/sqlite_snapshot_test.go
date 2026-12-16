package backup

import (
	"archive/zip"
	"context"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"

	"sublink/database"
	"sublink/internal/testutil"
)

func TestCreateArchiveFileSnapshotsCommittedSQLiteWAL(t *testing.T) {
	for _, tc := range []struct {
		name        string
		external    bool
		sourceName  string
		archiveName string
	}{
		{name: "default", sourceName: "sublink.db", archiveName: "sublink.db"},
		{name: "SQLite named like a server dump", sourceName: "mysql.sql", archiveName: "mysql.sql"},
		{name: "nested custom path", sourceName: "custom/active", archiveName: "custom/active"},
		{name: "external custom path", external: true, sourceName: "actual.sqlite", archiveName: "sublink.db"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			dbDir := filepath.Join(root, "db")
			t.Setenv("SUBLINK_DB_PATH", dbDir)
			t.Chdir(root)
			if err := os.MkdirAll(dbDir, 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.Mkdir("template", 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join("template", "custom.yaml"), []byte("rules"), 0o600); err != nil {
				t.Fatal(err)
			}
			// An unrelated data file must remain, even when a custom database is active.
			if err := os.WriteFile(filepath.Join(dbDir, "other.db"), []byte("unrelated"), 0o600); err != nil {
				t.Fatal(err)
			}
			source := filepath.Join(dbDir, tc.sourceName)
			if tc.external {
				source = filepath.Join(root, "external", tc.sourceName)
				// A stale default DB inside the data directory must not shadow the active DB.
				for _, name := range []string{"sublink.db", "sublink.db-wal", "sublink.db-shm"} {
					if err := os.WriteFile(filepath.Join(dbDir, name), []byte("stale"), 0o600); err != nil {
						t.Fatal(err)
					}
				}
			}
			if err := os.MkdirAll(filepath.Dir(source), 0o700); err != nil {
				t.Fatal(err)
			}
			gormDB, err := gorm.Open(sqlite.Open(source), &gorm.Config{})
			if err != nil {
				t.Fatal(err)
			}
			sqlDB, err := gormDB.DB()
			if err != nil {
				t.Fatal(err)
			}
			sqlDB.SetMaxOpenConns(1)
			oldDB, oldDialect := database.DB, database.Dialect
			database.DB, database.Dialect = gormDB, database.DialectSQLite
			t.Cleanup(func() {
				database.DB, database.Dialect = oldDB, oldDialect
				testutil.CloseDB(t, gormDB)
			})
			for _, query := range []string{
				"PRAGMA journal_mode=WAL",
				"PRAGMA wal_autocheckpoint=0",
				"CREATE TABLE items (id INTEGER PRIMARY KEY, value TEXT)",
				"INSERT INTO items VALUES (1, 'from WAL')",
			} {
				if _, err := sqlDB.ExecContext(t.Context(), query); err != nil {
					t.Fatal(err)
				}
			}
			wal, err := os.Stat(source + "-wal")
			if err != nil || wal.Size() <= 32 {
				t.Fatalf("expected committed WAL data: %v, %v", wal, err)
			}

			archive, err := CreateArchiveFile(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = os.Remove(archive.Path) }()
			reader, err := zip.OpenReader(archive.Path)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = reader.Close() }()
			entries := map[string][]byte{}
			for _, file := range reader.File {
				if _, ok := entries[file.Name]; ok {
					t.Fatalf("duplicate archive entry %s", file.Name)
				}
				entry, err := file.Open()
				if err != nil {
					t.Fatal(err)
				}
				content, err := io.ReadAll(entry)
				_ = entry.Close()
				if err != nil {
					t.Fatal(err)
				}
				entries[file.Name] = content
			}
			if string(entries["db/"+DatabaseBackupMarker]) != tc.archiveName {
				t.Fatalf("invalid SQLite snapshot marker: %q", entries["db/"+DatabaseBackupMarker])
			}
			if string(entries["db/other.db"]) != "unrelated" || string(entries["template/custom.yaml"]) != "rules" {
				t.Fatal("other data or templates were lost")
			}
			for _, suffix := range []string{"-wal", "-shm", "-journal"} {
				if _, ok := entries["db/"+tc.archiveName+suffix]; ok {
					t.Fatalf("live SQLite sidecar included: %s", suffix)
				}
			}

			snapshotPath := filepath.Join(t.TempDir(), "restored.db")
			if err := os.WriteFile(snapshotPath, entries["db/"+tc.archiveName], 0o600); err != nil {
				t.Fatal(err)
			}
			restored, err := gorm.Open(sqlite.Open(snapshotPath), &gorm.Config{})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { testutil.CloseDB(t, restored) })
			var value string
			if err := restored.Raw("SELECT value FROM items WHERE id = 1").Scan(&value).Error; err != nil || value != "from WAL" {
				t.Fatalf("standalone SQLite snapshot missing data: %q, %v", value, err)
			}
		})
	}
}
