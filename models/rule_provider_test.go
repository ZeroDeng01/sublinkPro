package models

import (
	"bytes"
	"errors"
	"testing"
	"time"

	"sublink/database"
	"sublink/internal/testutil"

	"gorm.io/gorm"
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

func TestRuleProviderCacheFollowsWritesAndReload(t *testing.T) {
	old := database.DB
	database.DB = testutil.OpenMemoryDB(t, t.Name())
	t.Cleanup(func() { ruleProviderCache.Clear(); database.DB = old })
	if err := database.DB.AutoMigrate(&RuleProvider{}); err != nil {
		t.Fatal(err)
	}
	if err := InitRuleProviderCache(); err != nil {
		t.Fatal(err)
	}
	row := RuleProvider{Name: "rules.mrs", Source: "remote", ContentKind: "binary", BinaryContent: []byte{255, 128, 0}, ContentAvailable: true, Size: 3, RemoteURL: "https://example.org/rules.mrs", RefreshMinutes: 360}
	if err := row.Add(); err != nil {
		t.Fatal(err)
	}
	before, err := GetRuleProviderByName(row.Name)
	if err != nil || !bytes.Equal(before.BinaryContent, row.BinaryContent) {
		t.Fatalf("新增缓存错误: %+v %v", before, err)
	}
	moved := before
	moved.Name = "renamed.mrs"
	moved.BinaryContent = nil
	if err := moved.Update(before, false); err != nil {
		t.Fatal(err)
	}
	renamed, err := GetRuleProviderByName(moved.Name)
	if err != nil || !bytes.Equal(renamed.BinaryContent, before.BinaryContent) {
		t.Fatalf("重命名应保留正文: %+v %v", renamed, err)
	}
	if _, err := GetRuleProviderByName(before.Name); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("旧名称索引未删除: %v", err)
	}
	if err := UpdateRuleProviderFetchResult(renamed, errors.New("upstream unavailable")); err != nil {
		t.Fatal(err)
	}
	failed, err := GetRuleProviderByName(moved.Name)
	if err != nil || failed.LastFetchError == "" || !bytes.Equal(failed.BinaryContent, before.BinaryContent) {
		t.Fatalf("失败覆盖缓存: %+v %v", failed, err)
	}
	stale := failed
	stale.UpdatedAt = failed.UpdatedAt.Add(-time.Second)
	stale.BinaryContent = []byte("stale")
	if err := UpdateRuleProviderFetchResult(stale, nil); err == nil {
		t.Fatal("旧抓取不应覆盖缓存")
	}
	next := failed
	next.BinaryContent = []byte{1, 2, 3}
	next.Size = 3
	if err := UpdateRuleProviderFetchResult(next, nil); err != nil {
		t.Fatal(err)
	}
	current, err := GetRuleProviderByName(moved.Name)
	if err != nil || !bytes.Equal(current.BinaryContent, next.BinaryContent) || current.LastFetchError != "" {
		t.Fatalf("成功刷新未更新缓存: %+v %v", current, err)
	}
	if err := DeleteRuleProvider(row.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := GetRuleProviderByName(moved.Name); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("删除缓存失败: %v", err)
	}
	restored := RuleProvider{Name: "restored.yaml", Source: "manual", Content: "new", ContentAvailable: true}
	if err := database.DB.Create(&restored).Error; err != nil {
		t.Fatal(err)
	}
	if err := InitRuleProviderCache(); err != nil {
		t.Fatal(err)
	}
	if cached, ok := ruleProviderCache.Get(restored.ID); !ok || cached.Content != "new" || ruleProviderCache.Count() != 1 {
		t.Fatalf("恢复重载缓存错误: %+v", cached)
	}
}
