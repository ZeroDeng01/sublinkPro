package config

import (
	"testing"
)

func TestGetAPIEncryptionKeyReturnsGlobalConfigValue(t *testing.T) {
	oldCfg := globalConfig
	oldGetter := secretGetterFunc
	oldSetter := secretSetterFunc
	t.Cleanup(func() {
		globalConfig = oldCfg
		secretGetterFunc = oldGetter
		secretSetterFunc = oldSetter
	})

	t.Setenv(envPrefix+"API_ENCRYPTION_KEY", "")
	globalConfig = &AppConfig{APIEncryptionKey: "global-key-0123456789abcdef0123456789"}
	secretGetterFunc = func(key string) string {
		if key != "api_encryption_key" {
			return ""
		}
		return "db-key-0123456789abcdef0123456789"
	}

	if got := GetAPIEncryptionKey(); got != "global-key-0123456789abcdef0123456789" {
		t.Fatalf("expected global config key, got %q", got)
	}
}

func TestGetAPIEncryptionKeyFallsBackToEnv(t *testing.T) {
	oldCfg := globalConfig
	oldGetter := secretGetterFunc
	oldSetter := secretSetterFunc
	t.Cleanup(func() {
		globalConfig = oldCfg
		secretGetterFunc = oldGetter
		secretSetterFunc = oldSetter
	})

	globalConfig = &AppConfig{}
	t.Setenv(envPrefix+"API_ENCRYPTION_KEY", "env-key-0123456789abcdef0123456789")
	secretGetterFunc = func(key string) string {
		if key != "api_encryption_key" {
			return ""
		}
		return "db-key-0123456789abcdef0123456789"
	}

	if got := GetAPIEncryptionKey(); got != "env-key-0123456789abcdef0123456789" {
		t.Fatalf("expected env key, got %q", got)
	}
}

func TestGetAPIEncryptionKeyFallsBackToSecretGetter(t *testing.T) {
	oldCfg := globalConfig
	oldGetter := secretGetterFunc
	oldSetter := secretSetterFunc
	t.Cleanup(func() {
		globalConfig = oldCfg
		secretGetterFunc = oldGetter
		secretSetterFunc = oldSetter
	})

	globalConfig = &AppConfig{}
	t.Setenv(envPrefix+"API_ENCRYPTION_KEY", "")
	secretGetterFunc = func(key string) string {
		if key != "api_encryption_key" {
			return ""
		}
		return "db-key-0123456789abcdef0123456789"
	}

	if got := GetAPIEncryptionKey(); got != "db-key-0123456789abcdef0123456789" {
		t.Fatalf("expected DB-backed key, got %q", got)
	}
}

func TestGetAPIEncryptionKeyPrefersEnvOverSecretGetter(t *testing.T) {
	oldCfg := globalConfig
	oldGetter := secretGetterFunc
	oldSetter := secretSetterFunc
	t.Cleanup(func() {
		globalConfig = oldCfg
		secretGetterFunc = oldGetter
		secretSetterFunc = oldSetter
	})

	globalConfig = &AppConfig{}
	t.Setenv(envPrefix+"API_ENCRYPTION_KEY", "env-key-0123456789abcdef0123456789")
	secretGetterFunc = func(key string) string {
		if key != "api_encryption_key" {
			return ""
		}
		return "db-key-0123456789abcdef0123456789"
	}

	if got := GetAPIEncryptionKey(); got != "env-key-0123456789abcdef0123456789" {
		t.Fatalf("expected env key to win over DB fallback, got %q", got)
	}
}

func TestRestoredEncryptionKeysKeepStartupOverride(t *testing.T) {
	oldCfg, oldGetter, oldSetter := globalConfig, secretGetterFunc, secretSetterFunc
	t.Cleanup(func() {
		globalConfig, secretGetterFunc, secretSetterFunc = oldCfg, oldGetter, oldSetter
	})

	const restoredKey = "synthetic-restored-data-key-0123456789"
	const startupKey = "synthetic-configured-data-key-0123456789"
	const localKey = "synthetic-target-local-key-0123456789"
	settings := map[string]string{APIEncryptionKeySetting: restoredKey, LocalAPIEncryptionKeySetting: localKey}
	SetSecretAccessors(func(key string) string { return settings[key] }, func(key, value string) error {
		settings[key] = value
		return nil
	})
	t.Setenv("SUBLINK_DB_PATH", t.TempDir())
	t.Setenv("SUBLINK_API_ENCRYPTION_KEY", startupKey)
	ApplyRestoredEncryptionKeys(restoredKey, localKey)
	if GetAPIEncryptionKey() != restoredKey || GetLocalAPIEncryptionKey() != localKey || settings[APIEncryptionKeySetting] != restoredKey {
		t.Fatal("activating an import should use the restored data key and leave the database row intact")
	}

	Load()
	if GetAPIEncryptionKey() != startupKey || settings[APIEncryptionKeySetting] != startupKey {
		t.Fatal("ordinary startup should still apply a configured encryption key")
	}
	if GetLocalAPIEncryptionKey() != localKey {
		t.Fatal("ordinary startup should still load the preserved local key")
	}
}
