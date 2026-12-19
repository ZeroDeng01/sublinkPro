package mcp

import (
	"context"
	"errors"
	"io"
	"slices"
	"strings"
	"time"

	"sublink/database"
	"sublink/models"
	"sublink/services"
	"sublink/services/backup"
	"sublink/services/scheduler"
)

type backupStorageInput struct {
	Storage string `json:"storage" jsonschema:"local, webdav or s3"`
}

type backupListInput struct {
	pageInput
	backupStorageInput
}

type backupSummary struct {
	Name       string    `json:"name"`
	Size       int64     `json:"size"`
	ModifiedAt time.Time `json:"modifiedAt"`
}

type backupSchedule struct {
	Configured      bool   `json:"configured"`
	ScheduleEnabled bool   `json:"scheduleEnabled"`
	CronExpr        string `json:"cronExpr"`
	RetentionCount  int    `json:"retentionCount"`
}

type backupSettings struct {
	Local  backupSchedule `json:"local"`
	WebDAV backupSchedule `json:"webdav"`
	S3     backupSchedule `json:"s3"`
}

type backupRestoreInput struct {
	backupStorageInput
	Filename          string `json:"filename"`
	ConfirmReplace    bool   `json:"confirmReplace" jsonschema:"Confirm that this backup will replace the current database and revoke MCP keys and grants"`
	IncludeSubLogs    bool   `json:"includeSubLogs"`
	IncludeAccessKeys bool   `json:"includeAccessKeys"`
}

type recoveryStatus struct {
	Database string `json:"database"`
	Running  bool   `json:"running"`
}

type remoteBackupClient interface {
	List(context.Context) ([]backup.RemoteFile, error)
	Test(context.Context) error
	Download(context.Context, string, io.Writer) (int64, error)
}

func (s *Server) registerBackups() {
	addRead(s, "backups_settings", "Read backup destinations' configuration status, retention and schedules.", "backups", readBackupSettings)
	addTool(s, "backups_list", "List existing backups by storage without exposing archive bytes or public download URLs.", requirement{"backups", "read"}, toolEffects{idempotent: true, openWorld: true}, listBackups)
	addTool(s, "backups_update_local_schedule", "Update the local backup schedule and retention.", requirement{"backups", "write"}, toolEffects{idempotent: true},
		func(_ context.Context, _ requestState, input backup.LocalConfig) (backup.LocalConfig, error) {
			return scheduler.GetSchedulerManager().SaveLocalBackupSchedule(input)
		})
	addTool(s, "backups_create_local", "Create a retained local system backup as a background task.", requirement{"backups", "write"}, toolEffects{},
		func(_ context.Context, state requestState, _ noArguments) (taskIDResult, error) {
			return startBackupTask(state.id, models.TaskTypeLocalBackup, "本地手动备份", backup.CreateLocalBackup)
		})
	addTool(s, "backups_test_remote", "Test a saved WebDAV or S3 connection.", requirement{"backup_transfer", "write"}, toolEffects{openWorld: true},
		func(ctx context.Context, _ requestState, input backupStorageInput) (changeResult, error) {
			client, err := savedRemoteBackupClient(input.Storage)
			if err != nil {
				return changeResult{}, err
			}
			err = client.Test(ctx)
			return changeResult{OK: err == nil}, err
		})
	addTool(s, "backups_upload", "Create and transfer a system backup to the saved WebDAV or S3 destination.", requirement{"backup_transfer", "write"}, toolEffects{openWorld: true},
		startRemoteBackup)
	addRead(s, "recovery_status", "Read the current database engine and whether a recovery or migration task is running.", "recovery",
		func(context.Context, requestState, noArguments) (recoveryStatus, error) {
			running := slices.ContainsFunc(services.GetTaskManager().GetRunningTasksInfo(), func(t models.Task) bool {
				return t.Type == models.TaskTypeDatabaseMigration
			})
			return recoveryStatus{Database: database.Dialect, Running: running}, nil
		})
	addTool(s, "recovery_restore", "Replace the database from a named backup in a configured store. This revokes MCP keys and OAuth grants.", requirement{"recovery", "write"}, toolEffects{destructive: true, openWorld: true},
		restoreNamedBackup)
}

func readBackupSettings(context.Context, requestState, noArguments) (backupSettings, error) {
	local, localErr := backup.LoadLocalConfig()
	webdav, webdavErr := backup.LoadConfig()
	s3, s3Err := backup.LoadS3Config()
	if err := errors.Join(localErr, webdavErr, s3Err); err != nil {
		return backupSettings{}, err
	}
	return backupSettings{
		Local:  backupSchedule{true, local.ScheduleEnabled, local.CronExpr, local.RetentionCount},
		WebDAV: backupSchedule{webdav.BaseURL != "", webdav.ScheduleEnabled, webdav.CronExpr, webdav.RetentionCount},
		S3:     backupSchedule{backup.ToPublicS3Config(s3).Configured, s3.ScheduleEnabled, s3.CronExpr, s3.RetentionCount},
	}, nil
}

func listBackups(ctx context.Context, _ requestState, input backupListInput) (pageResult[backupSummary], error) {
	if err := input.normalize(); err != nil {
		return pageResult[backupSummary]{}, err
	}
	var files []backup.RemoteFile
	var err error
	if input.Storage == "local" {
		files, err = backup.ListLocalBackups()
	} else {
		client, clientErr := savedRemoteBackupClient(input.Storage)
		if clientErr != nil {
			return pageResult[backupSummary]{}, clientErr
		}
		files, err = client.List(ctx)
	}
	items := make([]backupSummary, 0, len(files))
	for _, file := range files {
		items = append(items, backupSummary{file.Name, file.Size, file.ModifiedAt})
	}
	return memoryPage(input.pageInput, items), err
}

func savedRemoteBackupClient(storage string) (remoteBackupClient, error) {
	switch storage {
	case "webdav":
		cfg, err := backup.LoadConfig()
		if err != nil {
			return nil, err
		}
		return backup.NewClient(cfg)
	case "s3":
		cfg, err := backup.LoadS3Config()
		if err != nil {
			return nil, err
		}
		return backup.NewS3Client(cfg)
	default:
		return nil, errArgument
	}
}

func startRemoteBackup(_ context.Context, state requestState, input backupStorageInput) (taskIDResult, error) {
	switch input.Storage {
	case "webdav":
		cfg, err := backup.LoadConfig()
		if err != nil {
			return taskIDResult{}, err
		}
		if _, err := backup.NewClient(cfg); err != nil {
			return taskIDResult{}, err
		}
		return startBackupTask(state.id, models.TaskTypeWebDAVBackup, "WebDAV 手动备份", func(ctx context.Context) (backup.RemoteFile, error) {
			return backup.CreateAndUpload(ctx, cfg)
		})
	case "s3":
		cfg, err := backup.LoadS3Config()
		if err != nil {
			return taskIDResult{}, err
		}
		if _, err := backup.NewS3Client(cfg); err != nil {
			return taskIDResult{}, err
		}
		return startBackupTask(state.id, models.TaskTypeS3Backup, "S3 手动备份", func(ctx context.Context) (backup.RemoteFile, error) {
			return backup.CreateAndUploadS3(ctx, cfg)
		})
	default:
		return taskIDResult{}, errArgument
	}
}

func startBackupTask(credentialID string, taskType models.TaskType, name string, run func(context.Context) (backup.RemoteFile, error)) (taskIDResult, error) {
	tm := services.GetTaskManager()
	task, ctx, err := tm.CreateMCPTask(taskType, name, models.TaskTriggerManual, 1, credentialID)
	if err != nil {
		return taskIDResult{}, err
	}
	go func() {
		file, err := run(ctx)
		if ctx.Err() != nil {
			return
		}
		if err != nil {
			_ = tm.FailTask(task.ID, err.Error())
			return
		}
		_ = tm.CompleteTask(task.ID, name+"完成: "+file.Name, backupSummary{file.Name, file.Size, file.ModifiedAt})
	}()
	return taskIDResult{TaskID: task.ID}, nil
}

func restoreNamedBackup(ctx context.Context, state requestState, input backupRestoreInput) (taskIDResult, error) {
	if !input.ConfirmReplace || backup.ValidateBackupFilename(input.Filename) != nil || strings.TrimSpace(input.Filename) != input.Filename {
		return taskIDResult{}, errArgument
	}
	copyBackup := backup.CopyLocalBackup
	if input.Storage != "local" {
		client, err := savedRemoteBackupClient(input.Storage)
		if err != nil {
			return taskIDResult{}, err
		}
		copyBackup = client.Download
	}
	options := services.DatabaseMigrationOptions{IncludeSubLogs: input.IncludeSubLogs, IncludeAccessKeys: input.IncludeAccessKeys}
	id, err := services.StartBackupRestore(ctx, input.Storage, input.Filename, options, state.id, copyBackup)
	return taskIDResult{TaskID: id}, err
}
