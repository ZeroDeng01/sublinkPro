package models

import (
	"testing"

	"sublink/database"
	"sublink/internal/testutil"
)

func TestRuleProviderBinaryMigrationPreservesText(t *testing.T) {
	old := database.DB
	database.DB = testutil.OpenMemoryDB(t, t.Name())
	t.Cleanup(func() { database.DB = old })
	if err := database.DB.Exec("CREATE TABLE rule_providers (id integer PRIMARY KEY, name text, source text, content text, content_available numeric)").Error; err != nil {
		t.Fatal(err)
	}
	const content = "# 原注释\npayload:\n  - example.org\n"
	if err := database.DB.Exec("INSERT INTO rule_providers (id, name, source, content, content_available) VALUES (?, ?, ?, ?, ?)", 1, "existing.yaml", "manual", content, true).Error; err != nil {
		t.Fatal(err)
	}
	if err := database.DB.AutoMigrate(&RuleProvider{}); err != nil {
		t.Fatal(err)
	}
	row, err := GetRuleProvider(1)
	if err != nil || row.ContentKind != "text" || row.Content != content || !row.ContentAvailable || len(row.BinaryContent) != 0 {
		t.Fatalf("升级不应改变已有文本规则: %+v %v", row, err)
	}
}
