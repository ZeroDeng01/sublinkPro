package api

import (
	"context"
	"errors"
	"io"

	"sublink/models"
	"sublink/services"
	backupservice "sublink/services/backup"
)

// 手动备份复用任务管理，同时保留原有同步接口响应。
func runManualBackupTask(requestCtx context.Context, taskType models.TaskType, name string, run func(context.Context) (backupservice.RemoteFile, error)) (backupservice.RemoteFile, error) {
	tm := services.GetTaskManager()
	task, taskCtx, err := tm.CreateTask(taskType, name, models.TaskTriggerManual, 1)
	if err != nil {
		return backupservice.RemoteFile{}, err
	}
	ctx, cancel := context.WithCancel(taskCtx)
	stop := context.AfterFunc(requestCtx, cancel)
	defer stop()
	defer cancel()

	file, err := run(ctx)
	// 任务管理主动取消时已写入最终状态，不再覆盖。
	if errors.Is(taskCtx.Err(), context.Canceled) {
		return file, taskCtx.Err()
	}
	if requestCtx.Err() != nil {
		_ = tm.CancelTask(task.ID)
		return file, requestCtx.Err()
	}
	if err != nil {
		_ = tm.FailTask(task.ID, err.Error())
		return file, err
	}
	_ = tm.CompleteTask(task.ID, name+"完成: "+file.Name, file)
	return file, nil
}

type backupDownloadReader struct {
	ctx context.Context
	io.Reader
}

func (r backupDownloadReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.Reader.Read(p)
}
