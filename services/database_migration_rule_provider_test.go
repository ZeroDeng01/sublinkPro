package services

import (
	"reflect"
	"testing"

	"sublink/internal/testutil"
	"sublink/models"
)

func TestDatabaseMigrationRestoresRuleProviders(t *testing.T) {
	for _, legacy := range []bool{false, true} {
		name := "text-and-binary"
		if legacy {
			name = "legacy"
		}
		t.Run(name, func(t *testing.T) {
			source, target := testutil.OpenMemoryDB(t, "rules_source"), testutil.OpenMemoryDB(t, "rules_target")
			t.Cleanup(func() { testutil.CloseDB(t, source); testutil.CloseDB(t, target) })
			if err := target.AutoMigrate(&models.RuleProvider{}); err != nil {
				t.Fatal(err)
			}
			if err := target.Create(&models.RuleProvider{Name: "stale", Source: "manual"}).Error; err != nil {
				t.Fatal(err)
			}
			providers := []models.RuleProvider{
				{ID: 7, Name: "text", Source: "manual", ContentKind: "text", Content: "# comment\r\nDOMAIN,example.com\n", ContentAvailable: true},
				{ID: 9, Name: "binary", Source: "remote", RemoteURL: "https://example.com/rules.mrs", ContentKind: "binary", BinaryContent: []byte{0, 255, 128, 13, 10}, ContentAvailable: true},
			}
			if !legacy {
				if err := source.AutoMigrate(&models.RuleProvider{}); err != nil {
					t.Fatal(err)
				}
				if err := source.Create(&providers).Error; err != nil {
					t.Fatal(err)
				}
			}
			if err := clearTargetBusinessData(target); err != nil {
				t.Fatal(err)
			}
			state := &databaseMigrationState{source: source, tx: target, result: &DatabaseMigrationResult{Imported: map[string]int{}}}
			if err := importRuleProviders(state); err != nil {
				t.Fatal(err)
			}
			var got []models.RuleProvider
			if err := target.Order("id").Find(&got).Error; err != nil {
				t.Fatal(err)
			}
			if legacy {
				if len(got) != 0 || state.result.Imported["rule_providers"] != 0 {
					t.Fatalf("legacy restore retained records: %+v", got)
				}
			} else {
				if len(got) != 2 || state.result.Imported["rule_providers"] != 2 {
					t.Fatalf("restored records: %+v", got)
				}
				for i := range got {
					if got[i].ID != providers[i].ID || got[i].Content != providers[i].Content || !reflect.DeepEqual(got[i].BinaryContent, providers[i].BinaryContent) || got[i].ContentKind != providers[i].ContentKind || !got[i].ContentAvailable {
						t.Fatalf("content changed: %+v", got[i])
					}
				}
			}
		})
	}
}
