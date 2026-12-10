package backup

import (
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"sublink/database"
	"sublink/internal/testutil"
	"sublink/models"
)

func TestLocalBackupCreateListDownloadAndRetention(t *testing.T) {
	setupLocalBackupSettings(t)
	dbDir := filepath.Join(t.TempDir(), "db")
	t.Setenv("SUBLINK_DB_PATH", dbDir)
	t.Chdir(t.TempDir())

	if err := os.MkdirAll(dbDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dbDir, "sublink.db"), []byte("database"), 0o600); err != nil {
		t.Fatal(err)
	}
	legacyDir := filepath.Join(dbDir, "backups")
	if err := os.MkdirAll(legacyDir, 0o700); err != nil {
		t.Fatal(err)
	}
	legacyFile := filepath.Join(legacyDir, "legacy.zip")
	if err := os.WriteFile(legacyFile, []byte("old preview backup"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join("template", "backups"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join("template", "backups", "custom.yaml"), []byte("template"), 0o600); err != nil {
		t.Fatal(err)
	}

	if files, err := ListLocalBackups(); err != nil || len(files) != 0 {
		t.Fatalf("expected empty list, got %#v, %v", files, err)
	}
	dir := localBackupDirectory()
	if dir != filepath.Join(filepath.Dir(dbDir), "backups") {
		t.Fatalf("expected sibling backup folder, got %q", dir)
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < defaultLocalRetention+1; i++ {
		stamp := time.Now().Add(time.Duration(i-defaultLocalRetention-2) * time.Hour)
		name := backupArchivePrefix + stamp.Format(backupArchiveTimeLayout) + ".zip"
		old := filepath.Join(dir, name)
		if err := os.WriteFile(old, []byte("old backup"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(old, stamp, stamp); err != nil {
			t.Fatal(err)
		}
	}
	unrelated := filepath.Join(dir, "keep.zip")
	if err := os.WriteFile(unrelated, []byte("unrelated"), 0o600); err != nil {
		t.Fatal(err)
	}

	saved, err := CreateLocalBackup(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	files, err := ListLocalBackups()
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != defaultLocalRetention || files[0].Name != saved.Name || files[0].Size != saved.Size {
		t.Fatalf("unexpected retained backups: %#v", files)
	}
	if _, err := os.Stat(legacyFile); err != nil {
		t.Fatalf("legacy backup should be retained: %v", err)
	}
	if _, err := os.Stat(unrelated); err != nil {
		t.Fatalf("unrelated file should be retained: %v", err)
	}

	file, meta, err := OpenLocalBackup(saved.Name)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = file.Close() }()
	data, err := io.ReadAll(file)
	if err != nil || int64(len(data)) != meta.Size {
		t.Fatalf("download size %d; metadata %+v; err %v", len(data), meta, err)
	}
	info, err := file.Stat()
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("expected private file mode: %v, %v", info, err)
	}
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	entries := map[string]bool{}
	for _, entry := range z.File {
		entries[entry.Name] = true
		if strings.HasPrefix(entry.Name, "db/backups/") || strings.HasPrefix(entry.Name, "backups/") {
			t.Fatalf("backup recursively includes stored ZIPs: %s", entry.Name)
		}
	}
	if !entries["db/sublink.db"] || !entries["template/backups/custom.yaml"] {
		t.Fatalf("expected files absent: %#v", entries)
	}

	// Only a successful new backup applies the current retention count.
	if err := SaveLocalConfig(LocalConfig{RetentionCount: 3}); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := CreateLocalBackup(ctx); err == nil {
		t.Fatal("expected canceled backup to fail")
	}
	files, err = ListLocalBackups()
	if err != nil || len(files) != defaultLocalRetention {
		t.Fatalf("failed backup changed retention: %d files, %v", len(files), err)
	}
	saved, err = CreateLocalBackup(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	files, err = ListLocalBackups()
	if err != nil || len(files) != 3 || files[0].Name != saved.Name {
		t.Fatalf("unexpected custom retention: %#v, %v", files, err)
	}
	if err := SaveLocalConfig(LocalConfig{RetentionCount: 0}); err != nil {
		t.Fatal(err)
	}
	saved, err = CreateLocalBackup(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	files, err = ListLocalBackups()
	if err != nil || len(files) != 4 || files[0].Name != saved.Name {
		t.Fatalf("unexpected unlimited retention: %#v, %v", files, err)
	}
}

func TestLocalBackupDownloadRejectsUnrelatedFilesAndSymlinks(t *testing.T) {
	t.Setenv("SUBLINK_DB_PATH", filepath.Join(t.TempDir(), "db"))
	dir := localBackupDirectory()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	name := fmt.Sprintf("%s%s.zip", backupArchivePrefix, time.Now().Format(backupArchiveTimeLayout))
	target := filepath.Join(t.TempDir(), "private.zip")
	if err := os.WriteFile(target, []byte("private"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(dir, name)); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	for _, value := range []string{"../" + name, "other.zip", name} {
		file, _, err := OpenLocalBackup(value)
		if err == nil {
			_ = file.Close()
			t.Fatalf("unexpectedly opened %q", value)
		}
	}
	files, err := ListLocalBackups()
	if err != nil || len(files) != 0 {
		t.Fatalf("expected symlink excluded from list: %#v, %v", files, err)
	}
}

func setupLocalBackupSettings(t *testing.T) {
	t.Helper()
	oldDB := database.DB
	db := testutil.OpenMemoryDB(t, "local_backup_settings")
	if err := db.AutoMigrate(&models.SystemSetting{}); err != nil {
		t.Fatal(err)
	}
	database.DB = db
	if err := models.InitSettingCache(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		database.DB = oldDB
		if oldDB != nil {
			_ = models.InitSettingCache()
		}
		testutil.CloseDB(t, db)
	})
}

func TestLocalBackupScheduleSettings(t *testing.T) {
	setupLocalBackupSettings(t)
	cfg, err := LoadLocalConfig()
	if err != nil || cfg.ScheduleEnabled || cfg.CronExpr != defaultLocalCronExpr || cfg.RetentionCount != defaultLocalRetention {
		t.Fatalf("unexpected default config: %+v, %v", cfg, err)
	}
	if err := SaveLocalConfig(LocalConfig{ScheduleEnabled: true}); err == nil {
		t.Fatal("enabled schedule without cron must be rejected")
	}
	if err := SaveLocalConfig(LocalConfig{ScheduleEnabled: true, CronExpr: "invalid"}); err == nil {
		t.Fatal("invalid cron must be rejected")
	}
	if err := SaveLocalConfig(LocalConfig{ScheduleEnabled: true, CronExpr: "0  3 * * *", RetentionCount: 5}); err != nil {
		t.Fatal(err)
	}
	cfg, err = LoadLocalConfig()
	if err != nil || !cfg.ScheduleEnabled || cfg.CronExpr != "0 3 * * *" || cfg.RetentionCount != 5 {
		t.Fatalf("unexpected persisted config: %+v, %v", cfg, err)
	}

	for _, count := range []int{-1, maxRetentionCount + 1} {
		if err := SaveLocalConfig(LocalConfig{RetentionCount: count}); err == nil {
			t.Fatalf("out-of-range retention %d must be rejected", count)
		}
	}
}

func TestLocalBackupDirectoryUsesSibling(t *testing.T) {
	for path, want := range map[string]string{"data/db/": "data/backups", "data/db/.": "data/backups", ".": "../backups"} {
		t.Setenv("SUBLINK_DB_PATH", path)
		if got := localBackupDirectory(); got != filepath.FromSlash(want) {
			t.Errorf("db path %q: got %q, want %q", path, got, want)
		}
	}
}

func TestLocalBackupOverRestoreLimitKeepsPreviousBackup(t *testing.T) {
	setupLocalBackupSettings(t)
	t.Chdir(t.TempDir())
	t.Setenv("SUBLINK_DB_PATH", "db")
	for _, dir := range []string{"db", "template"} {
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	if err := SaveLocalConfig(LocalConfig{RetentionCount: 1}); err != nil {
		t.Fatal(err)
	}
	first, err := CreateLocalBackup(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < maxRestoreZipEntries; i++ {
		if err := os.Mkdir(filepath.Join("template", fmt.Sprint(i)), 0700); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := CreateLocalBackup(context.Background()); err == nil || !strings.Contains(err.Error(), "文件数量超过") {
		t.Fatalf("expected restore entry limit, got %v", err)
	}
	files, err := ListLocalBackups()
	if err != nil || len(files) != 1 || files[0].Name != first.Name {
		t.Fatalf("previous backup replaced: %v, %v", files, err)
	}
	archive, err := CreateArchiveFile(context.Background())
	if err != nil {
		t.Fatalf("immediate download must not apply restore limits: %v", err)
	}
	_ = os.Remove(archive.Path)
}

func TestLocalBackupUsesConfiguredDirectory(t *testing.T) {
	setupLocalBackupSettings(t)
	t.Chdir(t.TempDir())
	t.Setenv("SUBLINK_DB_PATH", "db")
	dir := filepath.Join("db", "custom", "history")
	t.Setenv("SUBLINK_BACKUP_PATH", dir)
	for _, folder := range []string{"db", "template"} {
		if err := os.Mkdir(folder, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := SaveLocalConfig(LocalConfig{RetentionCount: 1}); err != nil {
		t.Fatal(err)
	}
	first, err := CreateLocalBackup(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, first.Name)); err != nil {
		t.Fatal(err)
	}
	second, err := CreateLocalBackup(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	files, err := ListLocalBackups()
	if err != nil || len(files) != 1 || files[0].Name != second.Name {
		t.Fatalf("unexpected backup list: %v, %v", files, err)
	}
	if _, err := os.Stat(filepath.Join(dir, first.Name)); !os.IsNotExist(err) {
		t.Fatalf("old archive not cleaned up: %v", err)
	}
	file, _, err := OpenLocalBackup(second.Name)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = file.Close() }()
	info, err := file.Stat()
	if err != nil {
		t.Fatal(err)
	}
	archive, err := zip.NewReader(file, info.Size())
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range archive.File {
		if strings.HasPrefix(entry.Name, "db/custom/history/") {
			t.Fatalf("archive contains its own backup directory: %s", entry.Name)
		}
	}
}

func TestLocalBackupDirectoryRejectsRestoreSources(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("SUBLINK_DB_PATH", "db")
	for _, dir := range []string{"db", "template", "template/custom/history"} {
		t.Setenv("SUBLINK_BACKUP_PATH", dir)
		if _, err := ListLocalBackups(); err == nil {
			t.Fatalf("expected invalid backup directory %q to fail", dir)
		}
	}
}
