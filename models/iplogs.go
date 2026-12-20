package models

import (
	"context"
	"errors"
	"sublink/database"
	"sync"

	"gorm.io/gorm"
)

type SubLogs struct {
	ID            int
	IP            string `gorm:"index:idx_sub_logs_subscription_ip,priority:2"`
	Date          string
	Addr          string
	Count         int
	SubcriptionID int `gorm:"index:idx_sub_logs_subscription_ip,priority:1"`
	ShareID       int `gorm:"index:idx_sub_logs_share"` // 关联的分享ID，用于区分不同分享入口
}

// Serialize first visits within the server. Existing log counts are incremented
// by the database so concurrent updates add to the same row.
var subLogInsertMu sync.Mutex

func RecordSubLog(ctx context.Context, log SubLogs) error {
	db := database.DB.WithContext(ctx)
	if err := incrementSubLog(db, log); !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}

	subLogInsertMu.Lock()
	defer subLogInsertMu.Unlock()
	if err := incrementSubLog(db, log); !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}
	log.Count = 1
	return db.Create(&log).Error
}

func incrementSubLog(db *gorm.DB, log SubLogs) error {
	query := db.Where("subcription_id = ? AND ip = ?", log.SubcriptionID, log.IP)
	if log.ShareID > 0 {
		query = query.Where("share_id = ?", log.ShareID)
	} else {
		query = query.Where("(share_id = 0 OR share_id IS NULL)")
	}

	var existing SubLogs
	result := query.Select("id").Order("id").Limit(1).Find(&existing)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return db.Model(&existing).UpdateColumns(map[string]any{
		"count": gorm.Expr("COALESCE(count, 0) + 1"),
		"addr":  log.Addr,
		"date":  log.Date,
	}).Error
}

func GetSubscriptionAccessLogs(ctx context.Context, subscriptionID int) ([]SubLogs, error) {
	var logs []SubLogs
	err := database.DB.WithContext(ctx).Where("subcription_id = ?", subscriptionID).Order("id").Find(&logs).Error
	return logs, err
}

func GetShareAccessLogs(ctx context.Context, shareID int) ([]SubLogs, error) {
	var logs []SubLogs
	err := database.DB.WithContext(ctx).Where("share_id = ?", shareID).Order("id").Find(&logs).Error
	return logs, err
}

func ListShareAccessLogs(ctx context.Context, shareID, page, pageSize int) ([]SubLogs, int64, error) {
	query := database.DB.WithContext(ctx).Model(&SubLogs{}).Where("share_id = ?", shareID)
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var logs []SubLogs
	err := query.Select("id", "date", "addr", "count").Order("id DESC").
		Offset((page - 1) * pageSize).Limit(pageSize).Find(&logs).Error
	return logs, total, err
}
