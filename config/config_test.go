package config

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestApplyDefaultsSetsTrustedProxies(t *testing.T) {
	cfg := &AppConfig{}
	applyDefaults(cfg)

	if !reflect.DeepEqual(cfg.TrustedProxies, DefaultTrustedProxies) {
		t.Fatalf("unexpected default trusted proxies: got %v want %v", cfg.TrustedProxies, DefaultTrustedProxies)
	}

	if len(cfg.TrustedProxies) > 0 && &cfg.TrustedProxies[0] == &DefaultTrustedProxies[0] {
		t.Fatal("default trusted proxies should be copied, not reused")
	}
}

func TestLoadFromEnvInternalTrustedProxies(t *testing.T) {
	t.Setenv(envPrefix+"TRUSTED_PROXIES", "127.0.0.1, ::1, 10.0.0.0/8, ,127.0.0.1")

	cfg := &AppConfig{}
	applyDefaults(cfg)
	loadFromEnvInternal(cfg)

	want := []string{"127.0.0.1", "::1", "10.0.0.0/8"}
	if !reflect.DeepEqual(cfg.TrustedProxies, want) {
		t.Fatalf("unexpected trusted proxies from env: got %v want %v", cfg.TrustedProxies, want)
	}
}

func TestLoadFromFileInternalTrustedProxiesCanDisable(t *testing.T) {
	cfg := &AppConfig{}
	applyDefaults(cfg)

	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte("trusted_proxies: []\n"), 0644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	loadFromFileInternal(cfg, path)

	if cfg.TrustedProxies == nil {
		t.Fatal("trusted proxies should remain an explicit empty slice when disabled in file")
	}
	if len(cfg.TrustedProxies) != 0 {
		t.Fatalf("expected trusted proxies to be disabled, got %v", cfg.TrustedProxies)
	}
}

func TestBackupPathPrecedence(t *testing.T) {
	oldConfig, oldCmd := globalConfig, cmdConfig
	t.Cleanup(func() { globalConfig, cmdConfig = oldConfig, oldCmd })
	file := filepath.Join(t.TempDir(), "config.yaml")
	for _, tc := range []struct {
		name, fileBackup, envBackup, cmdBackup, cmdDB, want string
	}{
		{name: "default follows data directory in file", want: "file-data/backups"},
		{name: "default follows data directory from flag", cmdDB: "flag-data/db", want: "flag-data/backups"},
		{name: "file", fileBackup: "file-backups", want: "file-backups"},
		{name: "env overrides file", fileBackup: "file-backups", envBackup: "env-backups", want: "env-backups"},
		{name: "flag overrides env", fileBackup: "file-backups", envBackup: "env-backups", cmdBackup: "flag-backups", want: "flag-backups"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv(envPrefix+"DB_PATH", "")
			t.Setenv(envPrefix+"BACKUP_PATH", tc.envBackup)
			if err := os.WriteFile(file, []byte("db_path: file-data/db\nbackup_path: "+tc.fileBackup+"\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			cmdConfig = &CommandLineConfig{DBPath: tc.cmdDB, BackupPath: tc.cmdBackup}
			globalConfig = buildBaseConfigInternal(file)
			if got := GetBackupPath(); got != filepath.FromSlash(tc.want) {
				t.Fatalf("backup path = %q, want %q", got, tc.want)
			}
		})
	}
}
