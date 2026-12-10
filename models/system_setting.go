package models

import (
	"errors"
	"fmt"
	"sublink/cache"
	"sublink/database"
	"sublink/utils"
	"sync"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type SystemSetting struct {
	Key   string `gorm:"primaryKey;size:191"`
	Value string
}

// settingCache 使用新的泛型缓存，主键为 Key
var settingCache *cache.MapCache[string, SystemSetting]

// 串行化写入、缓存回填和整组读取，保证数据库提交与缓存发布顺序一致。
var settingMu sync.Mutex

func init() {
	settingCache = cache.NewMapCache(func(s SystemSetting) string { return s.Key })
}

// InitSettingCache 初始化设置缓存
func InitSettingCache() error {
	settingMu.Lock()
	defer settingMu.Unlock()
	if database.DB == nil {
		return fmt.Errorf("数据库未初始化")
	}

	utils.Info("开始加载系统设置到缓存")
	var settings []SystemSetting
	if err := database.DB.Find(&settings).Error; err != nil {
		return err
	}

	// 使用批量加载方式初始化缓存
	settingCache.LoadAll(settings)
	utils.Info("系统设置缓存初始化完成，共加载 %d 个设置", settingCache.Count())

	// 注册到缓存管理器
	cache.Manager.Register("system_setting", settingCache)
	return nil
}

// GetSetting 获取设置
func GetSetting(key string) (string, error) {
	// 先从缓存读取
	if setting, ok := settingCache.Get(key); ok {
		return setting.Value, nil
	}

	settingMu.Lock()
	defer settingMu.Unlock()
	return getSettingLocked(key)
}

func getSettingLocked(key string) (string, error) {
	if setting, ok := settingCache.Get(key); ok {
		return setting.Value, nil
	}
	if database.DB == nil {
		return "", fmt.Errorf("数据库未初始化")
	}

	// 缓存不存在，从数据库读取
	var setting SystemSetting
	err := database.DB.Where(map[string]any{"key": key}).Take(&setting).Error
	if err != nil {
		return "", err
	}

	// 更新缓存
	settingCache.Set(key, setting)
	return setting.Value, nil
}

// GetSettings 读取同一版本的配置；不存在的键由调用方使用默认值。
func GetSettings(keys []string) (map[string]string, error) {
	settingMu.Lock()
	defer settingMu.Unlock()

	values := make(map[string]string, len(keys))
	for _, key := range keys {
		value, err := getSettingLocked(key)
		if errors.Is(err, gorm.ErrRecordNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		values[key] = value
	}
	return values, nil
}

// SetSetting 保存单项设置 (Write-Through)。
func SetSetting(key string, value string) error {
	return SetSettings([]SystemSetting{{Key: key, Value: value}})
}

// SetSettings 原子保存整组设置，事务提交成功后一次性发布到缓存。
func SetSettings(settings []SystemSetting) error {
	if len(settings) == 0 {
		return nil
	}
	settingMu.Lock()
	defer settingMu.Unlock()
	if database.DB == nil {
		return fmt.Errorf("数据库未初始化")
	}

	err := database.WithTransaction(func(tx *gorm.DB) error {
		return tx.Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "key"}},
			DoUpdates: clause.AssignmentColumns([]string{"value"}),
		}).Create(&settings).Error
	})
	if err != nil {
		return err
	}
	settingCache.SetMany(settings)
	return nil
}

// GetAllSettings 获取所有设置
func GetAllSettings() map[string]string {
	result := make(map[string]string)
	allSettings := settingCache.GetAll()
	for _, s := range allSettings {
		result[s.Key] = s.Value
	}
	return result
}
