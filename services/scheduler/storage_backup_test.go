package scheduler

import (
	"strings"
	"testing"

	"sublink/database"
	"sublink/internal/testutil"
	"sublink/models"
	backupservice "sublink/services/backup"

	"github.com/robfig/cron/v3"
)

func TestUpdateStorageBackupJobsIndependently(t *testing.T) {
	sm := GetSchedulerManager()
	t.Cleanup(func() {
		_ = sm.UpdateStorageBackupJob(JobIDLocalBackup, "", false)
		_ = sm.UpdateStorageBackupJob(JobIDS3Backup, "", false)
	})
	for _, id := range []int{JobIDLocalBackup, JobIDS3Backup} {
		if err := sm.UpdateStorageBackupJob(id, "0 3 * * *", true); err != nil {
			t.Fatal(err)
		}
	}
	if err := sm.UpdateStorageBackupJob(JobIDLocalBackup, "", false); err != nil {
		t.Fatal(err)
	}
	sm.mutex.RLock()
	defer sm.mutex.RUnlock()
	if _, exists := sm.jobs[JobIDLocalBackup]; exists {
		t.Fatal("disabled local backup should be removed")
	}
	if _, exists := sm.jobs[JobIDS3Backup]; !exists {
		t.Fatal("S3 backup schedule should remain enabled")
	}
}

func TestStartStorageBackupTasksWithInvalidLocalConfig(t *testing.T) {
	oldDB := database.DB
	db := testutil.OpenMemoryDB(t, "storage_backup_schedule")
	if err := db.AutoMigrate(&models.SystemSetting{}); err != nil {
		t.Fatal(err)
	}
	database.DB = db
	t.Cleanup(func() {
		database.DB = oldDB
		if oldDB != nil {
			_ = models.InitSettingCache()
		}
		testutil.CloseDB(t, db)
	})
	if err := models.InitSettingCache(); err != nil {
		t.Fatal(err)
	}
	if err := models.SetSetting("backup_local_retention_count", "invalid"); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SUBLINK_API_ENCRYPTION_KEY", "backup-test-key-0123456789abcdef0123456789")
	if err := backupservice.SaveS3Config(backupservice.S3Config{
		Endpoint: "https://s3.example.com", Bucket: "backups", AccessKeyID: "test", SecretAccessKey: "test",
		ScheduleEnabled: true, CronExpr: "0 3 * * *",
	}); err != nil {
		t.Fatal(err)
	}
	sm := &SchedulerManager{cron: cron.New(), jobs: make(map[int]cron.EntryID)}
	if err := sm.StartStorageBackupTasks(); err == nil || !strings.Contains(err.Error(), "本地备份计划") {
		t.Fatalf("expected local schedule failure, got %v", err)
	}
	if _, exists := sm.jobs[JobIDS3Backup]; !exists {
		t.Fatal("valid S3 schedule was not restored")
	}
}
