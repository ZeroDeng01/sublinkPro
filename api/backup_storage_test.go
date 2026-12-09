package api

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"sublink/database"
	"sublink/models"
	backupservice "sublink/services/backup"

	"github.com/gin-gonic/gin"
)

func TestStorageBackupRequiresAdmin(t *testing.T) {
	setupBackupAPITestDB(t)
	for _, handler := range []gin.HandlerFunc{
		GetLocalBackupSettings, UpdateLocalBackupSettings, CreateLocalBackup, ListLocalBackups, DownloadLocalBackup, RestoreLocalBackup,
		GetS3BackupSettings, UpdateS3BackupSettings, TestS3Backup, UploadS3Backup, ListS3Backups, DownloadS3Backup, RestoreS3Backup,
	} {
		recorder := performBackupRequest(t, "member", handler)
		if recorder.Code != http.StatusForbidden {
			t.Fatalf("expected forbidden, got %d: %s", recorder.Code, recorder.Body.String())
		}
	}
}

func TestRestoreLocalBackupRejectsMissingFile(t *testing.T) {
	setupBackupAPITestDB(t)
	t.Setenv("SUBLINK_DB_PATH", filepath.Join(t.TempDir(), "db"))
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/", strings.NewReader(`{"filename":"sublink-pro-backup-20261209-120000.000000001.zip"}`))
	ctx.Request.Header.Set("Content-Type", "application/json")
	ctx.Set("username", "admin")
	RestoreLocalBackup(ctx)
	if response := decodeAPIResponse(t, recorder); response.Code != 500 || !strings.Contains(recorder.Body.String(), "settings.backup.storageApi.restoreFailed") {
		t.Fatalf("expected missing backup failure, got %s", recorder.Body.String())
	}
	var count int64
	if err := database.DB.Model(&models.Task{}).Count(&count).Error; err != nil || count != 0 {
		t.Fatalf("missing backup must not start a migration task: %d, %v", count, err)
	}
}

func TestStorageBackupCreationRequiresSQLite(t *testing.T) {
	setupBackupAPITestDB(t)
	database.Dialect = database.DialectPostgres
	for _, handler := range []gin.HandlerFunc{CreateLocalBackup, UploadS3Backup} {
		recorder := performBackupRequest(t, "admin", handler)
		if response := decodeAPIResponse(t, recorder); response.Code != 500 || !strings.Contains(recorder.Body.String(), "settings.backup.storageApi.sqliteOnly") {
			t.Fatalf("expected SQLite-only failure, got %s", recorder.Body.String())
		}
	}
}

func TestGetS3BackupSettingsDoesNotExposeSecret(t *testing.T) {
	setupBackupAPITestDB(t)
	t.Setenv("SUBLINK_API_ENCRYPTION_KEY", "backup-test-key-0123456789abcdef0123456789")
	if err := backupservice.SaveS3Config(backupservice.S3Config{
		Endpoint: "https://s3.example.com", Region: "us-east-1", Bucket: "backups",
		AccessKeyID: "test-id", SecretAccessKey: "s3-test-secret-value", Prefix: "SublinkPro",
	}); err != nil {
		t.Fatal(err)
	}
	recorder := performBackupRequest(t, "admin", GetS3BackupSettings)
	body := recorder.Body.String()
	if strings.Contains(body, "s3-test-secret-value") || strings.Contains(body, `"secretAccessKey"`) || !strings.Contains(body, `"hasSecretAccessKey":true`) {
		t.Fatalf("secret response contract not satisfied: %s", body)
	}
}

func TestManualBackupTaskRecordsResultAndFailure(t *testing.T) {
	setupBackupAPITestDB(t)
	for _, tc := range []struct {
		name     string
		taskType models.TaskType
		runErr   error
		status   models.TaskStatus
	}{
		{"local success", models.TaskTypeLocalBackup, nil, models.TaskStatusCompleted},
		{"S3 failure", models.TaskTypeS3Backup, errors.New("fixture upload failed"), models.TaskStatusError},
		{"WebDAV success", models.TaskTypeWebDAVBackup, nil, models.TaskStatusCompleted},
	} {
		t.Run(tc.name, func(t *testing.T) {
			file, err := runManualBackupTask(context.Background(), tc.taskType, tc.name, func(context.Context) (backupservice.RemoteFile, error) {
				return backupservice.RemoteFile{Name: "backup.zip", Size: 123}, tc.runErr
			})
			if !errors.Is(err, tc.runErr) || file.Name != "backup.zip" {
				t.Fatalf("unexpected result: %v, %v", file, err)
			}
			var row models.Task
			if err := database.DB.Where("name = ?", tc.name).First(&row).Error; err != nil {
				t.Fatal(err)
			}
			if row.Type != tc.taskType || row.Trigger != models.TaskTriggerManual || row.Status != tc.status {
				t.Fatalf("task history mismatch: %v", row)
			}
		})
	}
}

func TestUpdateLocalBackupSettingsRepairsInvalidConfig(t *testing.T) {
	setupBackupAPITestDB(t)
	for _, tc := range []struct {
		oldCount  string
		body      string
		wantCount int
	}{
		{"", "{}", 10},
		{"5", "{}", 5},
		{"invalid", `{"retentionCount":0}`, 0},
	} {
		if err := models.SetSetting("backup_local_cron_expr", "invalid"); err != nil {
			t.Fatal(err)
		}
		if tc.oldCount != "" {
			if err := models.SetSetting("backup_local_retention_count", tc.oldCount); err != nil {
				t.Fatal(err)
			}
		}
		recorder := httptest.NewRecorder()
		ctx, _ := gin.CreateTestContext(recorder)
		ctx.Request = httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/", strings.NewReader(tc.body))
		ctx.Request.Header.Set("Content-Type", "application/json")
		ctx.Set("username", "admin")
		UpdateLocalBackupSettings(ctx)
		if resp := decodeAPIResponse(t, recorder); resp.Code != 200 {
			t.Fatalf("settings not repaired: %s", recorder.Body.String())
		}
		cfg, err := backupservice.LoadLocalConfig()
		if err != nil || cfg.RetentionCount != tc.wantCount {
			t.Fatalf("saved settings: %+v, %v; want count %d", cfg, err, tc.wantCount)
		}
	}
}
