package sqldump

import (
	"os"
	"path/filepath"
	"testing"

	"sublink/database"
	"sublink/models"
)

func TestSQLRestoreRejectsStatementsOutsideBackupFormat(t *testing.T) {
	for _, tc := range []struct {
		name, body string
	}{
		{"unexpected statement", "DELETE FROM \"users\";\nCOMMIT;\n"},
		{"unknown table", "INSERT INTO \"unrelated\" (\"id\") VALUES (1);\nCOMMIT;\n"},
		{"unexpected expression", "INSERT INTO \"users\" (\"id\") VALUES (nextval('users_id_seq'));\nCOMMIT;\n"},
		{"missing commit", "INSERT INTO \"users\" (\"id\") VALUES (1);\n"},
		{"trailing content", "COMMIT;\nDELETE FROM \"users\";\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			source := filepath.Join(dir, "postgresql.sql")
			if err := os.WriteFile(source, []byte(dumpHeader(database.DialectPostgres, 1)+"\nBEGIN;\n"+tc.body), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := Materialize(t.Context(), source, filepath.Join(dir, "source.db"), database.DialectPostgres, models.SnapshotModels()); err == nil {
				t.Fatal("expected an invalid backup error")
			}
		})
	}
}
