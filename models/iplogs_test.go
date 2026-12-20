package models

import (
	"fmt"
	"sync"
	"testing"

	"sublink/database"
	"sublink/dto"
	"sublink/internal/testutil"
)

func setupSubLogTestDB(t *testing.T) {
	t.Helper()
	oldDB := database.DB
	db := testutil.OpenMemoryDB(t, "subscription_logs")
	if err := db.AutoMigrate(&SubLogs{}); err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	sqlDB.SetMaxOpenConns(1)
	database.DB = db
	t.Cleanup(func() {
		database.DB = oldDB
		testutil.CloseDB(t, db)
	})
}

func TestRecordSubLogKeepsCountsSeparateAcrossShares(t *testing.T) {
	setupSubLogTestDB(t)
	const ip = "192.0.2.9"
	if err := database.DB.Create(&SubLogs{IP: ip, SubcriptionID: 1, Count: 4}).Error; err != nil {
		t.Fatal(err)
	}
	if err := database.DB.Model(&SubLogs{}).Where("subcription_id = ?", 1).UpdateColumn("share_id", nil).Error; err != nil {
		t.Fatal(err)
	}
	for _, log := range []SubLogs{
		{IP: ip, SubcriptionID: 1},
		{IP: ip, SubcriptionID: 1, ShareID: 11},
		{IP: ip, SubcriptionID: 1, ShareID: 12},
		{IP: ip, SubcriptionID: 2, ShareID: 21},
		{IP: ip, SubcriptionID: 1, ShareID: 11},
	} {
		if err := RecordSubLog(t.Context(), log); err != nil {
			t.Fatal(err)
		}
	}
	logs, err := GetSubscriptionAccessLogs(t.Context(), 1)
	if err != nil || len(logs) != 3 {
		t.Fatalf("subscription log count = %d, err = %v", len(logs), err)
	}
	if logs[0].ShareID != 0 || logs[0].Count != 5 ||
		logs[1].ShareID != 11 || logs[1].Count != 2 ||
		logs[2].ShareID != 12 || logs[2].Count != 1 {
		t.Fatalf("visit counts were recorded against the wrong entries: %+v", logs)
	}
	otherLogs, err := GetSubscriptionAccessLogs(t.Context(), 2)
	if err != nil || len(otherLogs) != 1 || otherLogs[0].Count != 1 {
		t.Fatalf("second subscription logs = %+v, err = %v", otherLogs, err)
	}
}

func TestRecordSubLogCountsConcurrentFirstVisits(t *testing.T) {
	setupSubLogTestDB(t)
	var workers sync.WaitGroup
	start := make(chan struct{})
	const visits = 20
	for range visits {
		workers.Go(func() {
			<-start
			log := SubLogs{IP: "192.0.2.9", SubcriptionID: 1, ShareID: 11}
			if err := RecordSubLog(t.Context(), log); err != nil {
				t.Error(err)
			}
		})
	}
	close(start)
	workers.Wait()
	logs, err := GetShareAccessLogs(t.Context(), 11)
	if err != nil || len(logs) != 1 || logs[0].Count != visits {
		t.Fatalf("log count after concurrent visits = %+v, err = %v", logs, err)
	}
}

func TestListShareAccessLogsPaginatesNewestFirstWithoutIP(t *testing.T) {
	setupSubLogTestDB(t)
	for i, ip := range []string{"192.0.2.1", "192.0.2.2", "192.0.2.3"} {
		log := SubLogs{IP: ip, SubcriptionID: 1, ShareID: 11, Count: i + 1}
		if err := database.DB.Create(&log).Error; err != nil {
			t.Fatal(err)
		}
	}

	logs, total, err := ListShareAccessLogs(t.Context(), 11, 2, 1)
	if err != nil || total != 3 || len(logs) != 1 || logs[0].Count != 2 || logs[0].IP != "" {
		t.Fatalf("second page = %+v, total = %d, err = %v", logs, total, err)
	}
}

func TestAccessLogPagesFilterAndSortBeforeLimiting(t *testing.T) {
	setupSubLogTestDB(t)
	var logs []SubLogs
	for i := 1; i <= 140; i++ {
		logs = append(logs, SubLogs{
			SubcriptionID: 1, ShareID: 11, IP: fmt.Sprintf("192.0.2.%d", i),
			Addr: "Example", Date: "2026-01-01 12:00:00", Count: i,
		})
	}
	logs[1].Addr = "Special_Region"
	logs[2].Addr = "SpecialXRegion"
	logs = append(logs,
		SubLogs{SubcriptionID: 1, ShareID: 12, IP: "2001:db8::1", Count: 3},
		SubLogs{SubcriptionID: 2, ShareID: 13, IP: "203.0.113.42", Addr: "Example"},
	)
	if err := database.DB.CreateInBatches(&logs, 100).Error; err != nil {
		t.Fatal(err)
	}

	options := dto.AccessLogPageQuery{Page: 2, PageSize: 20, SortBy: "ip", SortOrder: "asc"}
	second, err := GetSubscriptionAccessLogPage(t.Context(), 1, options)
	if err != nil || second.Total != 141 || second.FilteredTotal != 141 || len(second.Items) != 20 {
		t.Fatalf("second page size and counts = %d, %d, %d, err = %v", len(second.Items), second.Total, second.FilteredTotal, err)
	}
	if second.Items[0].IP != "192.0.2.21" || second.Items[19].IP != "192.0.2.40" {
		t.Fatalf("unexpected IPv4 page bounds: %s to %s", second.Items[0].IP, second.Items[19].IP)
	}

	options = dto.AccessLogPageQuery{Keyword: "SPECIAL_", SortBy: "count", SortOrder: "desc"}
	filtered, err := GetShareAccessLogPage(t.Context(), 11, options)
	if err != nil || filtered.Total != 140 || filtered.FilteredTotal != 1 ||
		len(filtered.Items) != 1 || filtered.Items[0].IP != "192.0.2.2" {
		t.Fatalf("literal filter = %+v, err = %v", filtered, err)
	}

	options = dto.AccessLogPageQuery{Keyword: "example", PageSize: 2, SortBy: "count", SortOrder: "desc"}
	filtered, err = GetShareAccessLogPage(t.Context(), 11, options)
	if err != nil || filtered.FilteredTotal != 138 || len(filtered.Items) != 2 ||
		filtered.Items[0].Count != 140 || filtered.Items[1].Count != 139 {
		t.Fatalf("filtered share page = %+v, err = %v", filtered, err)
	}

	options = dto.AccessLogPageQuery{Keyword: "unknown", IncludeUnknown: true}
	filtered, err = GetSubscriptionAccessLogPage(t.Context(), 1, options)
	if err != nil || filtered.FilteredTotal != 1 || len(filtered.Items) != 1 || filtered.Items[0].IP != "2001:db8::1" {
		t.Fatalf("unknown region filter = %+v, err = %v", filtered, err)
	}
}
