package models

import (
	"errors"
	"sync"
	"time"

	"sublink/cache"
	"sublink/database"
	"sublink/utils"

	"gorm.io/gorm"
)

type RuleProvider struct {
	ID             int    `json:"id" gorm:"primaryKey"`
	Name           string `json:"name" gorm:"uniqueIndex;size:64;not null"`
	DisplayName    string `json:"display_name" gorm:"size:128"`
	Source         string `json:"source" gorm:"size:16;not null"`
	RemoteURL      string `json:"remote_url"`
	RefreshMinutes int    `json:"refresh_minutes"`
	Content        string `json:"content"`
	ContentKind    string `json:"content_kind" gorm:"size:16;not null;default:text"`
	BinaryContent  []byte `json:"-"`
	// 空的手工规则也是有效文件，需与首次抓取失败、尚无缓存的远程规则区分。
	ContentAvailable bool       `json:"content_available"`
	Size             int64      `json:"size"`
	LastFetchAt      *time.Time `json:"last_fetch_at"`
	LastFetchError   string     `json:"last_fetch_error"`
	CreatedAt        time.Time  `json:"created_at"`
	UpdatedAt        time.Time  `json:"updated_at"`
}

var ruleProviderCache = cache.NewMapCache(func(row RuleProvider) int { return row.ID })

// 串行化规则集写库与缓存回填，避免较早的查询结果覆盖较新的缓存。
var ruleProviderCacheMu sync.Mutex

func init() {
	ruleProviderCache.AddIndex("name", func(row RuleProvider) string { return row.Name })
}

func InitRuleProviderCache() error {
	ruleProviderCacheMu.Lock()
	defer ruleProviderCacheMu.Unlock()
	var rows []RuleProvider
	if err := database.DB.Find(&rows).Error; err != nil {
		return err
	}
	ruleProviderCache.LoadAll(rows)
	cache.Manager.Register("rule_provider", ruleProviderCache)
	utils.Info("规则集缓存初始化完成，共加载 %d 条记录", ruleProviderCache.Count())
	return nil
}

// GetRuleProviderByName 面向公开下载，正文与元数据取自同一份缓存快照。
func GetRuleProviderByName(name string) (RuleProvider, error) {
	if rows := ruleProviderCache.GetByIndex("name", name); len(rows) > 0 {
		return rows[0], nil
	}
	ruleProviderCacheMu.Lock()
	defer ruleProviderCacheMu.Unlock()
	if rows := ruleProviderCache.GetByIndex("name", name); len(rows) > 0 {
		return rows[0], nil
	}
	var row RuleProvider
	if err := database.DB.Where("name = ?", name).First(&row).Error; err != nil {
		return row, err
	}
	ruleProviderCache.Set(row.ID, row)
	return row, nil
}

func ListRuleProviders() ([]RuleProvider, error) {
	rows := []RuleProvider{}
	err := database.DB.Omit("content", "binary_content").Order("name ASC").Find(&rows).Error
	return rows, err
}

func GetRuleProvider(id int) (RuleProvider, error) {
	var row RuleProvider
	err := database.DB.First(&row, id).Error
	return row, err
}

// 管理与抓取过程需要数据库最新状态；列表不读取正文。
func ListRemoteRuleProviders() ([]RuleProvider, error) {
	rows := []RuleProvider{}
	err := database.DB.Omit("content", "binary_content").Where("source = ?", "remote").Order("id ASC").Find(&rows).Error
	return rows, err
}

func GetRuleProviderMetadata(id int) (RuleProvider, error) {
	var row RuleProvider
	err := database.DB.Omit("content", "binary_content").First(&row, id).Error
	return row, err
}

func RuleProviderNameExists(name string, excludeID int) (bool, error) {
	var count int64
	err := database.DB.Model(&RuleProvider{}).Where("name = ? AND id <> ?", name, excludeID).Count(&count).Error
	return count > 0, err
}

func (row *RuleProvider) Add() error {
	ruleProviderCacheMu.Lock()
	defer ruleProviderCacheMu.Unlock()
	if err := database.DB.Create(row).Error; err != nil {
		return err
	}
	ruleProviderCache.Set(row.ID, *row)
	return nil
}

func (row *RuleProvider) Update(old RuleProvider, writeContent bool) error {
	columns := []string{"name", "display_name", "source", "remote_url", "refresh_minutes", "content_kind"}
	if row.Source == "manual" || writeContent {
		columns = append(columns, "last_fetch_at", "last_fetch_error")
	}
	// 保存远程配置不回写缓存正文；手动替换文件或成功切换格式时才写正文。
	if writeContent {
		columns = append(columns, "content", "binary_content", "content_available", "size")
	}
	return updateRuleProvider(row.ID, func(tx *gorm.DB) error {
		query := tx.Model(&RuleProvider{}).Where("id = ? AND content_kind = ?", row.ID, old.ContentKind)
		if old.ContentKind != row.ContentKind {
			query = query.Where("updated_at = ?", old.UpdatedAt)
		}
		result := query.Select(columns).Updates(row)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return errors.New("规则集已变更，请重新保存")
		}
		return nil
	})
}

func UpdateRuleProviderFetchResult(row RuleProvider, fetchErr error) error {
	updates := map[string]any{"last_fetch_error": ""}
	if fetchErr != nil {
		// Updates推进UpdatedAt，普通上游失败仍按配置周期重试，而不是每分钟重试。
		updates["last_fetch_error"] = fetchErr.Error()
	} else {
		updates["content"], updates["binary_content"], updates["size"], updates["last_fetch_at"], updates["content_available"] = row.Content, row.BinaryContent, row.Size, time.Now(), true
	}
	return updateRuleProvider(row.ID, func(tx *gorm.DB) error {
		// 抓取期间用户可能编辑或删除记录，旧请求不能覆盖新配置。
		result := tx.Model(&RuleProvider{}).Where("id = ? AND updated_at = ?", row.ID, row.UpdatedAt).Updates(updates)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return errors.New("规则集已变更，请重新更新")
		}
		return nil
	})
}

// 部分字段更新后读取完整记录，确保缓存使用数据库实际提交的正文、时间和状态。
func updateRuleProvider(id int, update func(*gorm.DB) error) error {
	ruleProviderCacheMu.Lock()
	defer ruleProviderCacheMu.Unlock()
	var saved RuleProvider
	if err := database.DB.Transaction(func(tx *gorm.DB) error {
		if err := update(tx); err != nil {
			return err
		}
		return tx.First(&saved, id).Error
	}); err != nil {
		return err
	}
	ruleProviderCache.Set(id, saved)
	return nil
}

func DeleteRuleProvider(id int) error {
	ruleProviderCacheMu.Lock()
	defer ruleProviderCacheMu.Unlock()
	result := database.DB.Delete(&RuleProvider{}, id)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return errors.New("规则集不存在")
	}
	ruleProviderCache.Delete(id)
	return nil
}
