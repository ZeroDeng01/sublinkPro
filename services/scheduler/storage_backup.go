package scheduler

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"sublink/models"
	backupservice "sublink/services/backup"
	"sublink/utils"
)

// StartStorageBackupTasks 分别恢复计划，避免一组无效配置阻止另一组启动。
func (sm *SchedulerManager) StartStorageBackupTasks() error {
	local, localErr := backupservice.LoadLocalConfig()
	if localErr == nil {
		localErr = sm.UpdateStorageBackupJob(JobIDLocalBackup, local.CronExpr, local.ScheduleEnabled)
	}
	if localErr != nil {
		localErr = fmt.Errorf("本地备份计划: %w", localErr)
	}

	s3, s3Err := backupservice.LoadS3Config()
	if s3Err == nil {
		s3Err = sm.UpdateStorageBackupJob(JobIDS3Backup, s3.CronExpr, s3.ScheduleEnabled)
	}
	if s3Err != nil {
		s3Err = fmt.Errorf("S3 备份计划: %w", s3Err)
	}
	return errors.Join(localErr, s3Err)
}

var localBackupScheduleMu sync.Mutex

// SaveLocalBackupSchedule synchronizes the stored settings and active cron registration.
func (sm *SchedulerManager) SaveLocalBackupSchedule(cfg backupservice.LocalConfig) (backupservice.LocalConfig, error) {
	localBackupScheduleMu.Lock()
	defer localBackupScheduleMu.Unlock()
	if err := backupservice.SaveLocalConfig(cfg); err != nil {
		return backupservice.LocalConfig{}, err
	}
	cfg, err := backupservice.LoadLocalConfig()
	if err != nil {
		return backupservice.LocalConfig{}, err
	}
	return cfg, sm.UpdateStorageBackupJob(JobIDLocalBackup, cfg.CronExpr, cfg.ScheduleEnabled)
}

func (sm *SchedulerManager) UpdateStorageBackupJob(jobID int, cronExpr string, enabled bool) error {
	sm.mutex.Lock()
	defer sm.mutex.Unlock()
	if entryID, exists := sm.jobs[jobID]; exists {
		sm.cron.Remove(entryID)
		delete(sm.jobs, jobID)
	}
	if !enabled {
		return nil
	}
	entryID, err := sm.cron.AddFunc(cleanCronExpression(cronExpr), func() { executeStorageBackupTask(jobID) })
	if err != nil {
		return err
	}
	sm.jobs[jobID] = entryID
	return nil
}

func executeStorageBackupTask(jobID int) {
	var taskType models.TaskType
	var name string
	var run func(context.Context) (backupservice.RemoteFile, error)
	switch jobID {
	case JobIDLocalBackup:
		cfg, err := backupservice.LoadLocalConfig()
		if err != nil || !cfg.ScheduleEnabled {
			if err != nil {
				utils.Error("读取本地备份计划失败: %v", err)
			}
			return
		}
		taskType, name, run = models.TaskTypeLocalBackup, "本地定时备份", backupservice.CreateLocalBackup
	case JobIDS3Backup:
		cfg, err := backupservice.LoadS3Config()
		if err != nil || !cfg.ScheduleEnabled {
			if err != nil {
				utils.Error("读取 S3 备份计划失败: %v", err)
			}
			return
		}
		taskType, name = models.TaskTypeS3Backup, "S3 定时备份"
		run = func(ctx context.Context) (backupservice.RemoteFile, error) {
			return backupservice.CreateAndUploadS3(ctx, cfg)
		}
	default:
		return
	}
	tm := getTaskManager()
	task, ctx, err := tm.CreateTask(taskType, name, models.TaskTriggerScheduled, 2)
	if err != nil {
		utils.Error("创建%s任务失败: %v", name, err)
		return
	}
	_ = tm.UpdateProgress(task.ID, 1, "正在创建备份", nil)
	file, err := run(ctx)
	if errors.Is(ctx.Err(), context.Canceled) {
		return
	}
	if err != nil {
		_ = tm.FailTask(task.ID, err.Error())
		utils.Error("%s失败: %v", name, err)
		return
	}
	_ = tm.CompleteTask(task.ID, fmt.Sprintf("备份已创建: %s", file.Name), file)
}
