package sqldump

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"sublink/database"
	"sublink/internal/testutil"
	"sublink/models"
)

func TestNativeMySQLBackupImportsApplicationRows(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, MySQLFile)
	source := filepath.Join(dir, "source.db")
	const sql = "" +
		"CREATE TABLE unrelated (id bigint);\n" +
		"INSERT INTO `tag_rules` (`id`, `name`, `conditions`, `enabled`, `custom,field`, `created_at`) VALUES (7,'备份,样本','a\\nb\\'c\\\\d\\0',0,'source only','0000-00-00 00:00:00.000');\n" +
		"INSERT INTO `rule_providers` (`id`, `name`, `source`, `content_kind`, `binary_content`) VALUES (9,'binary','manual','binary',0x00FF830D);\n"
	body := dumpHeader(database.DialectMySQL, nativeMySQLVersion) + "\n" + sql + dumpEnd + "\n"
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	tables := []any{&models.TagRule{}, &models.RuleProvider{}}
	if err := Materialize(t.Context(), path, source, database.DialectMySQL, tables); err != nil {
		t.Fatal(err)
	}
	db, err := database.OpenMigrationSourceSQLite(source)
	if err != nil {
		t.Fatal(err)
	}
	defer testutil.CloseDB(t, db)
	if db.Migrator().HasTable("unrelated") {
		t.Fatal("executed schema from MySQL dump")
	}
	var rule models.TagRule
	if err := db.First(&rule, 7).Error; err != nil {
		t.Fatal(err)
	}
	if rule.Name != "备份,样本" || rule.Conditions != "a\nb'c\\d\x00" || rule.Enabled || !rule.CreatedAt.IsZero() {
		t.Fatalf("rule values changed: %+v", rule)
	}
	var provider models.RuleProvider
	if err := db.First(&provider, 9).Error; err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(provider.BinaryContent, []byte{0, 255, 131, 13}) {
		t.Fatalf("binary values changed: %x", provider.BinaryContent)
	}
}

func TestNativeMySQLBackupRejectsUnexpectedInsertValues(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, MySQLFile)
	body := dumpHeader(database.DialectMySQL, nativeMySQLVersion) +
		"\nINSERT INTO `tag_rules` (`id`, `name`) VALUES (1,UNHEX('61'));\n" + dumpEnd + "\n"
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	tables := []any{&models.TagRule{}}
	if err := Materialize(t.Context(), path, filepath.Join(dir, "source.db"), database.DialectMySQL, tables); err == nil {
		t.Fatal("expected the importer to reject an SQL expression")
	}
}

func TestOlderMySQLBackupFormats(t *testing.T) {
	const row = "INSERT INTO `tag_rules` (`id`, `name`, `enabled`) VALUES (11, CONVERT(X'6c6567616379' USING utf8mb4), FALSE);"
	for _, version := range []int{1, 2} {
		t.Run(dumpHeader(database.DialectMySQL, version), func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, MySQLFile)
			source := filepath.Join(dir, "source.db")
			data := "BEGIN;\n" + row + "\nCOMMIT;\n"
			if version == 2 {
				data = "CREATE TABLE tag_rules (id int);\n" + dataStart + "\n" + row + "\n" + dataEnd + "\n" + dumpEnd + "\n"
			}
			if err := os.WriteFile(path, []byte(dumpHeader(database.DialectMySQL, version)+"\n"+data), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := Materialize(t.Context(), path, source, database.DialectMySQL, []any{&models.TagRule{}}); err != nil {
				t.Fatal(err)
			}
			db, err := database.OpenMigrationSourceSQLite(source)
			if err != nil {
				t.Fatal(err)
			}
			defer testutil.CloseDB(t, db)
			var rule models.TagRule
			if err := db.First(&rule, 11).Error; err != nil {
				t.Fatal(err)
			}
			if rule.Name != "legacy" || rule.Enabled {
				t.Fatalf("legacy values changed: %+v", rule)
			}
		})
	}
}
