package scheduler

import (
	"context"

	"sublink/services/ruleproviders"
	"sublink/utils"
)

func (sm *SchedulerManager) StartRuleProviderRefreshTask() error {
	sm.mutex.Lock()
	defer sm.mutex.Unlock()
	if entry, ok := sm.jobs[JobIDRuleProviderRefresh]; ok {
		sm.cron.Remove(entry)
	}
	entry, err := sm.cron.AddFunc("* * * * *", func() {
		result, err := ruleproviders.RefreshAll(context.Background(), true)
		if err != nil {
			utils.Warn("规则集定时更新失败: %v", err)
			return
		}
		for _, row := range result.Results {
			if !row.Success {
				utils.Warn("规则集 %s 更新失败: %s", row.Name, row.Error)
			}
		}
	})
	if err != nil {
		return err
	}
	sm.jobs[JobIDRuleProviderRefresh] = entry
	return nil
}
