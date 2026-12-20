package models

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sublink/database"
	"sublink/dto"
	"sync"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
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

type AccessLogPage struct {
	Items         []SubLogs `json:"items"`
	Total         int64     `json:"total"`
	FilteredTotal int64     `json:"filteredTotal"`
}

func GetSubscriptionAccessLogPage(ctx context.Context, subscriptionID int, options dto.AccessLogPageQuery) (AccessLogPage, error) {
	query := database.DB.WithContext(ctx).Model(&SubLogs{}).Where("subcription_id = ?", subscriptionID)
	return accessLogPage(query, options)
}

func GetShareAccessLogPage(ctx context.Context, shareID int, options dto.AccessLogPageQuery) (AccessLogPage, error) {
	query := database.DB.WithContext(ctx).Model(&SubLogs{}).Where("share_id = ?", shareID)
	return accessLogPage(query, options)
}

var accessLogLikeEscaper = strings.NewReplacer("!", "!!", "%", "!%", "_", "!_")

func accessLogPage(query *gorm.DB, options dto.AccessLogPageQuery) (AccessLogPage, error) {
	var result AccessLogPage
	if err := query.Count(&result.Total).Error; err != nil {
		return result, err
	}
	result.FilteredTotal = result.Total
	if keyword := strings.ToLower(strings.TrimSpace(options.Keyword)); keyword != "" {
		pattern := "%" + accessLogLikeEscaper.Replace(keyword) + "%"
		filter := "LOWER(ip) LIKE ? ESCAPE '!' OR LOWER(addr) LIKE ? ESCAPE '!'"
		if options.IncludeUnknown {
			filter += " OR COALESCE(addr, '') = ''"
		}
		query = query.Where("("+filter+")", pattern, pattern)
		if err := query.Count(&result.FilteredTotal).Error; err != nil {
			return result, err
		}
	}
	pageSize := options.PageSize
	if pageSize <= 0 || pageSize > 100 {
		pageSize = 20
	}
	err := query.Order(accessLogOrder(query.Name(), options)).
		Offset((max(options.Page, 1) - 1) * pageSize).Limit(pageSize).Find(&result.Items).Error
	return result, err
}

func accessLogOrder(dialect string, options dto.AccessLogPageQuery) clause.OrderBy {
	fields := []string{"COALESCE(date, '')"}
	switch options.SortBy {
	case "ip":
		const ipv4 = "ip NOT LIKE '%:%' AND LENGTH(ip) - LENGTH(REPLACE(ip, '.', '')) = 3"
		fields = []string{
			"CASE WHEN " + ipv4 + " THEN 0 ELSE 1 END",
			"CASE WHEN " + ipv4 + " THEN " + ipv4TextSortKey(dialect) + " END",
			"LOWER(COALESCE(ip, ''))",
		}
	case "region":
		fields = []string{"LOWER(COALESCE(addr, ''))"}
	case "count":
		fields = []string{"COALESCE(count, 0)"}
	}
	columns := make([]clause.OrderByColumn, 0, len(fields)+1)
	for _, field := range fields {
		columns = append(columns, clause.OrderByColumn{Column: clause.Column{Name: field, Raw: true}, Desc: options.SortOrder != "asc"})
	}
	return clause.OrderBy{Columns: append(columns, clause.OrderByColumn{Column: clause.Column{Name: "id"}})}
}

// Pad IPv4 octets so 192.0.2.9 sorts before 192.0.2.10 on each database.
func ipv4TextSortKey(dialect string) string {
	var octets [4]string
	if dialect == database.DialectSQLite {
		rest := "ip"
		for i := 0; i < 3; i++ {
			dot := "INSTR(" + rest + ", '.')"
			octets[i] = "SUBSTR(" + rest + ", 1, " + dot + " - 1)"
			rest = "SUBSTR(" + rest + ", " + dot + " + 1)"
		}
		octets[3] = rest
		return "PRINTF('%03d%03d%03d%03d', " + strings.Join(octets[:], ", ") + ")"
	}
	for i := range octets {
		part := fmt.Sprintf("SPLIT_PART(ip, '.', %d)", i+1)
		if dialect == database.DialectMySQL {
			part = fmt.Sprintf("SUBSTRING_INDEX(SUBSTRING_INDEX(ip, '.', %d), '.', -1)", i+1)
		}
		octets[i] = "LPAD(" + part + ", 3, '0')"
	}
	return "CONCAT(" + strings.Join(octets[:], ", ") + ")"
}
