package scheduler

import (
	"errors"
	"fmt"
	"strings"

	"sublink/database"
	"sublink/models"

	"github.com/robfig/cron/v3"
)

var ErrNodeCheckProfileInUse = errors.New("此方案被自动任务或机场引用，请先更换引用方案")

func ValidateNodeCheckProfile(p models.NodeCheckProfile) error {
	if p.Mode != "tcp" && p.Mode != "mihomo" {
		return fmt.Errorf("无效的检测模式")
	}
	if p.LatencyConcurrency < 0 || p.SpeedConcurrency < 0 {
		return fmt.Errorf("并发数不能为负")
	}
	if p.Enabled && strings.TrimSpace(p.CronExpr) == "" {
		return fmt.Errorf("启用定时检测时必须设置 Cron")
	}
	if strings.TrimSpace(p.CronExpr) != "" {
		if _, err := cron.NewParser(cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow).Parse(p.CronExpr); err != nil {
			return fmt.Errorf("cron 表达式无效: %w", err)
		}
	}
	return nil
}

// DeleteNodeCheckProfileConfig checks saved job and airport references before deleting the profile.
// Call with the node check configuration lock held.
func DeleteNodeCheckProfileConfig(id int) error {
	profile, err := models.GetNodeCheckProfileByID(id)
	if err != nil {
		return err
	}
	used, err := hasNodeCheckProfileDependents(id)
	if err != nil {
		return err
	}
	if used {
		return ErrNodeCheckProfileInUse
	}
	if err := profile.Del(); err != nil {
		return err
	}
	GetSchedulerManager().RemoveNodeCheckProfileJob(id)
	return nil
}

// hasNodeCheckProfileDependents 包含暂停任务和机场的引用，禁止删除后遗留悬空方案。
func hasNodeCheckProfileDependents(id int) (bool, error) {
	jobs, err := models.CountNodeCheckJobsForProfile(id)
	if err != nil {
		return false, err
	}
	var airports int64
	err = database.DB.Model(&models.Airport{}).Where("update_after_detect_profile_id = ?", id).Count(&airports).Error
	return jobs > 0 || airports > 0, err
}
