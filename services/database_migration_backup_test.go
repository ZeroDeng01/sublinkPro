package services

import (
	"archive/zip"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"sublink/config"
	"sublink/database"
	"sublink/internal/testutil"
	"sublink/models"
	backupservice "sublink/services/backup"
	socks5service "sublink/services/socks5"

	"gorm.io/gorm"
)

func TestMigrationChecksOnlyActiveBackupTasks(t *testing.T) {
	oldDB, oldInitialized := database.DB, database.IsInitialized
	db := testutil.OpenMemoryDB(t, "migration_backup_task")
	if err := db.AutoMigrate(&models.Task{}); err != nil {
		t.Fatal(err)
	}
	database.DB, database.IsInitialized = db, false
	if err := models.InitTaskCache(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		database.DB, database.IsInitialized = oldDB, oldInitialized
		if oldDB != nil {
			_ = models.InitTaskCache()
		}
		testutil.CloseDB(t, db)
	})
	tm := GetTaskManager()
	task, _, err := tm.CreateTask(models.TaskTypeLocalBackup, "备份", models.TaskTriggerManual, 1)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { tm.CleanupTask(task.ID) })
	if err := ensureDatabaseMigrationCanRun("migration"); err == nil {
		t.Fatal("active backup should block migration")
	}
	if err := tm.CompleteTask(task.ID, "备份完成", nil); err != nil {
		t.Fatal(err)
	}
	if err := ensureDatabaseMigrationCanRun("migration"); err != nil {
		t.Fatalf("finished backup should not block migration: %v", err)
	}
}

func TestDatabaseMigrationPreservesWebDAVSettings(t *testing.T) {
	for _, key := range backupservice.PreservedSettingKeys() {
		if !shouldPreserveTargetSetting(key) {
			t.Fatalf("WebDAV setting %q should be preserved during restore", key)
		}
	}
}

func TestDatabaseMigrationPreservesStorageBackupSettings(t *testing.T) {
	keys := append(backupservice.LocalPreservedSettingKeys(), backupservice.S3PreservedSettingKeys()...)
	for _, key := range keys {
		if !shouldPreserveTargetSetting(key) {
			t.Fatalf("backup setting %q should be preserved during restore", key)
		}
	}
}

func TestDatabaseMigrationRestoresBusinessSettingsAndKeepsDestinationBackups(t *testing.T) {
	const sourceKey = "synthetic-source-encryption-key-123456"
	const targetKey = "synthetic-target-encryption-key-123456"
	oldConfig := *config.Get()
	t.Cleanup(func() { config.UpdateConfig(func(cfg *config.AppConfig) { *cfg = oldConfig }) })
	config.ApplyRestoredEncryptionKeys(targetKey, "")
	source := testutil.OpenMemoryDB(t, "backup_migration_source")
	target := testutil.OpenMemoryDB(t, "backup_migration_target")
	t.Cleanup(func() { testutil.CloseDB(t, source); testutil.CloseDB(t, target) })
	for _, db := range []*gorm.DB{source, target} {
		if err := db.AutoMigrate(&models.SystemSetting{}); err != nil {
			t.Fatal(err)
		}
	}

	// The source business data replaces the target; storage destinations belong to the running instance.
	targetSettings := map[string]string{
		"backup_local_retention_count":  "4",
		"backup_webdav_retention_count": "8",
		"backup_s3_retention_count":     "7",
		"backup_s3_bucket":              "target-backups",
	}
	for key, secret := range map[string]string{
		"backup_webdav_password_encrypted":      "fixture-webdav-password",
		"backup_s3_secret_access_key_encrypted": "fixture-s3-secret",
	} {
		encrypted, err := models.EncryptLocalSecret(secret)
		if err != nil {
			t.Fatal(err)
		}
		targetSettings[key] = encrypted
	}
	for key, value := range targetSettings {
		if err := target.Create(&models.SystemSetting{Key: key, Value: value}).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := target.Create(&models.SystemSetting{Key: config.APIEncryptionKeySetting, Value: targetKey}).Error; err != nil {
		t.Fatal(err)
	}
	if err := source.Create(&[]models.SystemSetting{
		{Key: config.APIEncryptionKeySetting, Value: sourceKey},
		{Key: "ai_model", Value: "source-model"},
		{Key: "backup_local_retention_count", Value: "1"},
		{Key: "backup_webdav_retention_count", Value: "2"},
		{Key: "backup_s3_retention_count", Value: "3"},
		{Key: "backup_s3_bucket", Value: "source-backups"},
		{Key: "backup_webdav_password_encrypted", Value: "source-webdav-password"},
		{Key: "backup_s3_secret_access_key_encrypted", Value: "source-s3-secret"},
	}).Error; err != nil {
		t.Fatal(err)
	}
	state := &databaseMigrationState{
		source: source, targetAPIEncryptionKey: targetKey,
		importedSettings: map[string]string{},
		result:           &DatabaseMigrationResult{Imported: map[string]int{}},
	}
	if err := target.Transaction(func(tx *gorm.DB) error {
		state.tx = tx
		var err error
		state.preservedSettings, err = loadPreservedTargetSettings(tx)
		if err != nil {
			return err
		}
		if err := clearTargetBusinessData(tx); err != nil {
			return err
		}
		return importSystemSettings(state)
	}); err != nil {
		t.Fatal(err)
	}

	var rows []models.SystemSetting
	if err := target.Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	stored := make(map[string]string, len(rows))
	for _, row := range rows {
		stored[row.Key] = row.Value
	}
	if stored["ai_model"] != "source-model" || stored[config.APIEncryptionKeySetting] != sourceKey {
		t.Fatal("source business settings were not restored")
	}
	for key, value := range targetSettings {
		if stored[key] != value {
			t.Fatalf("destination backup setting %q was changed", key)
		}
	}
	config.ApplyRestoredEncryptionKeys(state.targetAPIEncryptionKey, stored[config.LocalAPIEncryptionKeySetting])
	for key, want := range map[string]string{
		"backup_webdav_password_encrypted":      "fixture-webdav-password",
		"backup_s3_secret_access_key_encrypted": "fixture-s3-secret",
	} {
		if got, err := models.DecryptLocalSecret(stored[key]); err != nil || got != want {
			t.Fatalf("destination backup credential %q cannot be decrypted after restore: %v", key, err)
		}
	}
}

func TestDatabaseMigrationRestoresAISettings(t *testing.T) {
	const sourceKey = "synthetic-source-encryption-key-123456"
	const targetKey = "synthetic-target-encryption-key-123456"
	const localKey = "synthetic-local-encryption-key-123456"
	const aiKey = "synthetic-restored-ai-key"
	const localToken = "synthetic-destination-tunnel-token"
	const baseURL = "https://ai.example.com/v1"
	const modelName = "restored-model"
	oldConfig := *config.Get()
	t.Cleanup(func() { config.UpdateConfig(func(cfg *config.AppConfig) { *cfg = oldConfig }) })
	t.Setenv("SUBLINK_API_ENCRYPTION_KEY", targetKey)

	for _, tc := range []struct {
		name          string
		encryptionKey string
		sourceKey     string
		localKey      string
		legacy        bool
		wantWarning   bool
	}{
		{name: "different instance keys", encryptionKey: sourceKey, sourceKey: sourceKey},
		{name: "same key on source and target", encryptionKey: targetKey, sourceKey: targetKey},
		{name: "source encryption key missing", encryptionKey: sourceKey, wantWarning: true},
		{name: "legacy AI settings and previously restored target", encryptionKey: sourceKey, sourceKey: sourceKey, localKey: localKey, legacy: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			config.ApplyRestoredEncryptionKeys(tc.encryptionKey, "")
			ciphertext, err := models.EncryptUserAISecret(aiKey)
			if err != nil {
				t.Fatal(err)
			}
			config.ApplyRestoredEncryptionKeys(targetKey, tc.localKey)
			tokenCiphertext, err := models.EncryptLocalSecret(localToken)
			if err != nil {
				t.Fatal(err)
			}

			source := testutil.OpenMemoryDB(t, "ai_migration_source")
			target := testutil.OpenMemoryDB(t, "ai_migration_target")
			t.Cleanup(func() { testutil.CloseDB(t, source); testutil.CloseDB(t, target) })
			if err := source.AutoMigrate(&models.SystemSetting{}); err != nil {
				t.Fatal(err)
			}
			if err := target.AutoMigrate(&models.SystemSetting{}); err != nil {
				t.Fatal(err)
			}
			settings := []models.SystemSetting{
				{Key: config.APIEncryptionKeySetting, Value: tc.sourceKey},
				{Key: config.LocalAPIEncryptionKeySetting, Value: "synthetic-source-local-key-123456"},
				{Key: "cloudflared_tunnel_token_encrypted", Value: "source-local-token"},
			}
			if tc.legacy {
				if err := source.AutoMigrate(&models.User{}); err != nil {
					t.Fatal(err)
				}
				user := models.User{Username: "legacy", AIEnabled: true, AIBaseURL: baseURL, AIModel: modelName, AIAPIKeyEncrypted: ciphertext}
				if err := source.Create(&user).Error; err != nil {
					t.Fatal(err)
				}
			} else {
				settings = append(settings,
					models.SystemSetting{Key: "ai_enabled", Value: "true"},
					models.SystemSetting{Key: "ai_base_url", Value: baseURL},
					models.SystemSetting{Key: "ai_model", Value: modelName},
					models.SystemSetting{Key: models.SystemAIAPIKeySetting, Value: ciphertext},
				)
			}
			if err := source.Create(&settings).Error; err != nil {
				t.Fatal(err)
			}
			state := &databaseMigrationState{
				tx: target, source: source, targetAPIEncryptionKey: targetKey,
				preservedSettings: map[string]string{
					config.APIEncryptionKeySetting:       targetKey,
					config.LocalAPIEncryptionKeySetting:  tc.localKey,
					"cloudflared_tunnel_token_encrypted": tokenCiphertext,
				},
				importedSettings: map[string]string{},
				result:           &DatabaseMigrationResult{Imported: map[string]int{}},
			}
			if err := importSystemSettings(state); err != nil {
				t.Fatal(err)
			}

			var rows []models.SystemSetting
			if err := target.Find(&rows).Error; err != nil {
				t.Fatal(err)
			}
			stored := make(map[string]string, len(rows))
			for _, row := range rows {
				stored[row.Key] = row.Value
			}
			wantDataKey := tc.sourceKey
			if wantDataKey == "" {
				wantDataKey = targetKey
			}
			if stored[config.APIEncryptionKeySetting] != wantDataKey || state.targetAPIEncryptionKey != wantDataKey ||
				stored["ai_enabled"] != "true" || stored["ai_base_url"] != baseURL || stored["ai_model"] != modelName {
				t.Fatal("migration did not import the AI settings with the effective data key")
			}
			imported := stored[models.SystemAIAPIKeySetting]
			if imported != ciphertext || stored["cloudflared_tunnel_token_encrypted"] != tokenCiphertext {
				t.Fatal("migration changed the stored ciphertext")
			}
			config.ApplyRestoredEncryptionKeys(state.targetAPIEncryptionKey, stored[config.LocalAPIEncryptionKeySetting])
			if token, err := models.DecryptLocalSecret(tokenCiphertext); err != nil || token != localToken {
				t.Fatal("target-local credentials could not be decrypted after restore")
			}
			plaintext, err := models.DecryptUserAISecret(imported)
			if tc.wantWarning {
				if err == nil || len(state.result.Warnings) != 1 || !strings.Contains(state.result.Warnings[0], "重新填写") {
					t.Fatal("migration should report that an unreadable AI key needs to be replaced")
				}
			} else if err != nil || plaintext != aiKey || len(state.result.Warnings) != 0 {
				t.Fatal("migration did not recover the source AI key")
			}
		})
	}
}

func TestDatabaseMigrationRestoresShareDeviceState(t *testing.T) {
	oldDialect := database.Dialect
	database.Dialect = database.DialectSQLite
	t.Cleanup(func() { database.Dialect = oldDialect })
	for _, format := range []string{"sqlite", "backup_zip"} {
		for _, scenario := range []string{"empty-target", "overwrite-target", "legacy-no-devices", "legacy-no-shares", "missing-shares-with-devices"} {
			t.Run(format+"/"+scenario, func(t *testing.T) {
				sourcePath := filepath.Join(t.TempDir(), "source.db")
				source, err := database.OpenMigrationSourceSQLite(sourcePath)
				if err != nil {
					t.Fatal(err)
				}
				if err := source.AutoMigrate(&models.Subcription{}); err != nil {
					t.Fatal(err)
				}
				if err := insertRecords(source, []models.Subcription{{ID: 3, Name: "restored-subscription"}}); err != nil {
					t.Fatal(err)
				}
				hasShares := scenario != "legacy-no-shares" && scenario != "missing-shares-with-devices"
				hasDevices := scenario == "empty-target" || scenario == "overwrite-target"
				if hasShares {
					if err := source.AutoMigrate(&models.SubscriptionShare{}); err != nil {
						t.Fatal(err)
					}
					limit := 0
					if hasDevices {
						limit = 2
					}
					if err := insertRecords(source, []models.SubscriptionShare{{ID: 7, SubscriptionID: 3, Token: "restored-token", Name: "restored-share", Enabled: true, MaxDevices: limit, DeviceRevision: 12}}); err != nil {
						t.Fatal(err)
					}
				}
				created := time.Date(2026, 10, 1, 2, 3, 4, 0, time.UTC)
				lastAccess := created.Add(time.Hour)
				want := []models.ShareDevice{
					{ID: 11, ShareID: 7, HWIDHash: strings.Repeat("a", 64), Name: "phone", OS: "Android", Model: "Pixel", CreatedAt: created, LastAccessAt: lastAccess},
					{ID: 12, ShareID: 7, HWIDHash: strings.Repeat("b", 64), Name: "revoked-laptop", OS: "Windows", Model: "PC", Revoked: true, CreatedAt: created, LastAccessAt: lastAccess},
				}
				if hasDevices {
					if err := source.AutoMigrate(&models.ShareDevice{}); err != nil {
						t.Fatal(err)
					}
					seed := append(append([]models.ShareDevice{}, want...), models.ShareDevice{ID: 13, ShareID: 999, HWIDHash: strings.Repeat("c", 64)})
					if err := insertRecords(source, seed); err != nil {
						t.Fatal(err)
					}
				} else if scenario == "missing-shares-with-devices" {
					if err := source.AutoMigrate(&models.ShareDevice{}); err != nil {
						t.Fatal(err)
					}
					// The target's next ID after clearing share 7 is 8. An orphan
					// source binding must not attach to that generated legacy share.
					if err := insertRecords(source, []models.ShareDevice{{ID: 11, ShareID: 8, HWIDHash: strings.Repeat("c", 64)}}); err != nil {
						t.Fatal(err)
					}
				}
				testutil.CloseDB(t, source)
				source = openShareRestoreSource(t, sourcePath, format)
				target := testutil.OpenMemoryDB(t, "share_restore_target")
				t.Cleanup(func() { testutil.CloseDB(t, source); testutil.CloseDB(t, target) })
				if err := target.AutoMigrate(&models.Subcription{}, &models.SubscriptionShare{}, &models.ShareDevice{}); err != nil {
					t.Fatal(err)
				}
				if scenario != "empty-target" {
					if err := insertRecords(target, []models.SubscriptionShare{{ID: 7, SubscriptionID: 3, Token: "stale-token", Enabled: true}}); err != nil {
						t.Fatal(err)
					}
					if err := insertRecords(target, []models.ShareDevice{{ID: 11, ShareID: 7, HWIDHash: strings.Repeat("d", 64), Name: "stale-target-device"}}); err != nil {
						t.Fatal(err)
					}
				}
				state := &databaseMigrationState{
					source: source, sourceHasShares: hasShares,
					importedSubIDs: make(map[int]struct{}), importedShareIDs: make(map[int]struct{}),
					result: &DatabaseMigrationResult{Imported: make(map[string]int)},
				}
				if err := target.Transaction(func(tx *gorm.DB) error {
					state.tx = tx
					if err := clearTargetBusinessData(tx); err != nil {
						return err
					}
					if err := importSubscriptions(state); err != nil {
						return err
					}
					return importSubscriptionShares(state)
				}); err != nil {
					t.Fatal(err)
				}
				var actual []models.ShareDevice
				if err := target.Order("id").Find(&actual).Error; err != nil {
					t.Fatal(err)
				}
				if !hasDevices {
					if len(actual) != 0 || state.result.Imported["share_devices"] != 0 {
						t.Fatalf("old backup retained target devices: %+v", actual)
					}
				} else {
					if !reflect.DeepEqual(actual, want) {
						t.Fatalf("restored device state = %+v, want %+v", actual, want)
					}
					if state.result.Imported["share_devices"] != 2 || len(state.result.Warnings) != 1 {
						t.Fatalf("unexpected device import result: %+v", state.result)
					}
				}
				var shares []models.SubscriptionShare
				if err := target.Find(&shares).Error; err != nil {
					t.Fatal(err)
				}
				if len(shares) != 1 || shares[0].Token == "stale-token" {
					t.Fatalf("restored shares = %+v", shares)
				}
				if hasShares && (shares[0].ID != 7 || shares[0].Token != "restored-token" || shares[0].DeviceRevision != 12) {
					t.Fatalf("share policy or token changed during restore: %+v", shares[0])
				}
				if hasDevices {
					if err := target.Create(&models.ShareDevice{ShareID: 7, HWIDHash: strings.Repeat("e", 64)}).Error; err != nil {
						t.Fatalf("register device after restoring explicit IDs: %v", err)
					}
				}
			})
		}
	}
}

// WebDAV downloads use the same ZIP extraction and import path as uploaded backups.
func openShareRestoreSource(t *testing.T, sourcePath, format string) *gorm.DB {
	t.Helper()
	if format == "backup_zip" {
		zipPath := filepath.Join(t.TempDir(), "backup.zip")
		archive, err := os.Create(zipPath)
		if err != nil {
			t.Fatal(err)
		}
		writer := zip.NewWriter(archive)
		entry, err := writer.Create("db/sublink.db")
		if err != nil {
			t.Fatal(err)
		}
		source, err := os.Open(sourcePath)
		if err != nil {
			t.Fatal(err)
		}
		_, copyErr := io.Copy(entry, source)
		closeErr := source.Close()
		if copyErr != nil || closeErr != nil {
			t.Fatalf("copy SQLite backup: %v, close: %v", copyErr, closeErr)
		}
		if err := writer.Close(); err != nil {
			t.Fatal(err)
		}
		if err := archive.Close(); err != nil {
			t.Fatal(err)
		}
		extracted, err := extractMigrationZipTo(zipPath, t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		sourcePath, err = findBackupDatabaseFile(filepath.Join(extracted, "db"))
		if err != nil {
			t.Fatal(err)
		}
	}
	db, err := database.OpenMigrationSourceSQLite(sourcePath)
	if err != nil {
		t.Fatal(err)
	}
	return db
}

func TestExtractMigrationZipCleansDirectoryOnFailure(t *testing.T) {
	zipPath := filepath.Join(t.TempDir(), "invalid.zip")
	file, err := os.Create(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	writer := zip.NewWriter(file)
	entry, err := writer.Create("../escape.txt")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := entry.Write([]byte("escape")); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}

	tempRoot := t.TempDir()
	if _, err := extractMigrationZipTo(zipPath, tempRoot); err == nil {
		t.Fatal("expected invalid path error")
	}
	entries, err := os.ReadDir(tempRoot)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("temporary extraction directory was not cleaned: %#v", entries)
	}
}

func TestDatabaseMigrationKeepsTargetSocks5Configuration(t *testing.T) {
	for _, keepTarget := range []bool{true, false} {
		name := "configured-target"
		if !keepTarget {
			name = "fresh-target"
		}
		t.Run(name, func(t *testing.T) {
			source := testutil.OpenMemoryDB(t, "socks5_migration_source")
			target := testutil.OpenMemoryDB(t, "socks5_migration_target")
			t.Cleanup(func() { testutil.CloseDB(t, source); testutil.CloseDB(t, target) })
			if err := source.AutoMigrate(&models.SystemSetting{}); err != nil {
				t.Fatal(err)
			}
			if err := target.AutoMigrate(&models.SystemSetting{}); err != nil {
				t.Fatal(err)
			}
			keys := socks5service.PreservedSettingKeys()
			for _, key := range keys {
				if err := source.Create(&models.SystemSetting{Key: key, Value: "source:" + key}).Error; err != nil {
					t.Fatal(err)
				}
				if keepTarget {
					if err := target.Create(&models.SystemSetting{Key: key, Value: "target:" + key}).Error; err != nil {
						t.Fatal(err)
					}
				}
			}
			if err := source.Create(&models.SystemSetting{Key: "test_business_setting", Value: "import-me"}).Error; err != nil {
				t.Fatal(err)
			}
			preserved, err := loadPreservedTargetSettings(target)
			if err != nil {
				t.Fatal(err)
			}
			if err := target.Where("1 = 1").Delete(&models.SystemSetting{}).Error; err != nil {
				t.Fatal(err)
			}
			state := &databaseMigrationState{tx: target, source: source, preservedSettings: preserved, importedSettings: map[string]string{}, result: &DatabaseMigrationResult{Imported: map[string]int{}}}
			if err := importSystemSettings(state); err != nil {
				t.Fatal(err)
			}
			var imported []models.SystemSetting
			if err := target.Find(&imported).Error; err != nil {
				t.Fatal(err)
			}
			actual := map[string]string{}
			for _, setting := range imported {
				actual[setting.Key] = setting.Value
			}
			for _, key := range keys {
				if keepTarget {
					if actual[key] != "target:"+key {
						t.Errorf("target setting %s was replaced: %q", key, actual[key])
					}
				} else if _, exists := actual[key]; exists {
					t.Errorf("source gateway setting %s must not enable/configure a fresh target", key)
				}
			}
			if actual["test_business_setting"] != "import-me" {
				t.Fatal("ordinary business settings should still be imported")
			}
		})
	}
}

func TestFindBackupDatabaseFilePrefersSnapshotMarker(t *testing.T) {
	dir := t.TempDir()
	old := filepath.Join(dir, "a-legacy.db")
	active := filepath.Join(dir, "active-data")
	for _, name := range []string{old, active} {
		if err := os.WriteFile(name, []byte("fixture"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if got, err := findBackupDatabaseFile(dir); err != nil || got != old {
		t.Fatalf("legacy archive: %q, %v", got, err)
	}
	marker := filepath.Join(dir, backupservice.DatabaseBackupMarker)
	if err := os.WriteFile(marker, []byte("active-data"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, err := findBackupDatabaseFile(dir); err != nil || got != active {
		t.Fatalf("marked archive: %q, %v", got, err)
	}
	if err := os.WriteFile(marker, []byte("missing.db"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := findBackupDatabaseFile(dir); err == nil {
		t.Fatal("invalid marker must not silently select an unrelated database")
	}
}

func TestDatabaseMigrationReadsSQLBackupVersions(t *testing.T) {
	const row = `INSERT INTO "tag_rules" ("id", "name", "enabled") VALUES (31, convert_from(decode('e7a681e794a8e8a784e58899','hex'),'UTF8'), FALSE);`
	versions := map[string]string{
		"v1": "-- SublinkPro data backup v1 postgres\nBEGIN;\n" + row + "\nCOMMIT;\n",
		"v2": "-- SublinkPro data backup v2 postgres\nCREATE TABLE unrelated (id int);\n-- SublinkPro application data begin\n" + row + "\n-- SublinkPro application data end\n-- SublinkPro backup end\n",
	}
	for version, sql := range versions {
		t.Run(version, func(t *testing.T) {
			t.Setenv("SUBLINK_DB_PATH", t.TempDir())
			archivePath := filepath.Join(t.TempDir(), "backup.zip")
			archive, err := os.Create(archivePath)
			if err != nil {
				t.Fatal(err)
			}
			writer := zip.NewWriter(archive)
			for name, value := range map[string]string{
				"db/" + backupservice.DatabaseBackupMarker: "postgresql.sql",
				"db/postgresql.sql":                        sql,
				"db/sublink.db":                            "stale",
			} {
				file, err := writer.Create(name)
				if err != nil {
					t.Fatal(err)
				}
				if _, err = io.WriteString(file, value); err != nil {
					t.Fatal(err)
				}
			}
			if err := writer.Close(); err != nil {
				t.Fatal(err)
			}
			if err := archive.Close(); err != nil {
				t.Fatal(err)
			}
			bundle, err := prepareDatabaseMigrationSource(t.Context(), archivePath)
			if err != nil {
				t.Fatal(err)
			}
			snapshot, err := database.OpenMigrationSourceSQLite(bundle.DBPath)
			if err != nil {
				t.Fatal(err)
			}
			defer testutil.CloseDB(t, snapshot)
			if snapshot.Migrator().HasTable("unrelated") {
				t.Fatal("executed schema from uploaded ZIP")
			}
			target := testutil.OpenMemoryDB(t, "sql_archive_target")
			defer testutil.CloseDB(t, target)
			if err := target.AutoMigrate(&models.TagRule{}); err != nil {
				t.Fatal(err)
			}
			state := &databaseMigrationState{source: snapshot, tx: target, result: &DatabaseMigrationResult{Imported: map[string]int{}}}
			if err := importTagRules(state); err != nil {
				t.Fatal(err)
			}
			var rule models.TagRule
			if err := target.First(&rule, 31).Error; err != nil || rule.Enabled || rule.Name != "禁用规则" {
				t.Fatalf("disabled rule changed on restore: %+v, %v", rule, err)
			}

		})
	}
}

func TestMigrationUsesDefaultForMissingLegacyColumn(t *testing.T) {
	source := testutil.OpenMemoryDB(t, "legacy_tag_rules")
	target := testutil.OpenMemoryDB(t, "target_tag_rules")
	defer testutil.CloseDB(t, source)
	defer testutil.CloseDB(t, target)
	if err := source.Exec("CREATE TABLE tag_rules (id INTEGER PRIMARY KEY, name TEXT)").Error; err != nil {
		t.Fatal(err)
	}
	if err := source.Exec("INSERT INTO tag_rules VALUES (1, 'legacy')").Error; err != nil {
		t.Fatal(err)
	}
	if err := target.AutoMigrate(&models.TagRule{}); err != nil {
		t.Fatal(err)
	}
	state := &databaseMigrationState{source: source, tx: target, result: &DatabaseMigrationResult{Imported: map[string]int{}}}
	if err := importTagRules(state); err != nil {
		t.Fatal(err)
	}
	var rule models.TagRule
	if err := target.First(&rule, 1).Error; err != nil || !rule.Enabled {
		t.Fatalf("missing enabled column should default to true: %+v, %v", rule, err)
	}
}
