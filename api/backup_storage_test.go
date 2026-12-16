package api

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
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

func TestStorageBackupCreatesMatchingArchives(t *testing.T) {
	setupBackupAPITestDB(t)
	root := t.TempDir()
	t.Chdir(root)
	t.Setenv("SUBLINK_DB_PATH", filepath.Join(root, "db"))
	for _, dir := range []string{"db", "template"} {
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	recorder := performBackupRequest(t, "admin", CreateLocalBackup)
	if response := decodeAPIResponse(t, recorder); response.Code != 200 {
		t.Fatalf("create local backup: %s", recorder.Body.String())
	}
	files, err := backupservice.ListLocalBackups()
	if err != nil || len(files) != 1 {
		t.Fatalf("local backups: %v, %v", files, err)
	}
	t.Setenv("SUBLINK_API_ENCRYPTION_KEY", "backup-test-key-0123456789abcdef0123456789")
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "MKCOL" {
			w.WriteHeader(http.StatusCreated)
			return
		}
		if r.Method != http.MethodPut || !strings.HasSuffix(r.URL.Path, ".zip") {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Error(err)
			return
		}
		checkBackupZIP(t, body)
		w.WriteHeader(http.StatusCreated)
	}))
	defer remote.Close()
	if err := backupservice.SaveConfig(backupservice.Config{
		BaseURL: remote.URL, Username: "fixture", Password: "fixture", RemotePath: "backups",
		AllowInsecureHTTP: true, AllowPrivateNetwork: true, TimeoutSeconds: 5,
	}); err != nil {
		t.Fatal(err)
	}
	if err := backupservice.SaveS3Config(backupservice.S3Config{
		Endpoint: remote.URL, Bucket: "backups", AccessKeyID: "fixture", SecretAccessKey: "fixture",
		PathStyle: true, AllowInsecureHTTP: true, AllowPrivateNetwork: true,
	}); err != nil {
		t.Fatal(err)
	}
	for _, handler := range []gin.HandlerFunc{UploadWebDAVBackup, UploadS3Backup} {
		recorder = performBackupRequest(t, "admin", handler)
		if response := decodeAPIResponse(t, recorder); response.Code != 200 {
			t.Fatalf("upload backup: %s", recorder.Body.String())
		}
	}
	checkBackupZIP(t, performBackupRequest(t, "admin", Backup).Body.Bytes())
}

func checkBackupZIP(t *testing.T, body []byte) {
	t.Helper()
	archive, err := zip.NewReader(bytes.NewReader(body), int64(len(body)))
	if err != nil {
		t.Errorf("invalid archive: %v", err)
		return
	}
	for _, name := range []string{"db/sublink.db", "db/" + backupservice.DatabaseBackupMarker} {
		file, err := archive.Open(name)
		if err != nil {
			t.Errorf("missing %s: %v", name, err)
			continue
		}
		_ = file.Close()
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
