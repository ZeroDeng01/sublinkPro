package models

import (
	"time"

	"sublink/database"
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
