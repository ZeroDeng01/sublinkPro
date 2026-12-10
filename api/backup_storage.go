package api

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"

	"sublink/database"
	"sublink/models"
	backupservice "sublink/services/backup"
	"sublink/services/scheduler"
	"sublink/utils"

	"github.com/gin-gonic/gin"
)

func storageBackupError(c *gin.Context, key, message string, err error) {
	var params map[string]any
	if err != nil {
		params = map[string]any{"message": err.Error()}
		message += ": " + err.Error()
	}
	utils.FailWithI18n(c, message, "settings.backup.storageApi."+key, params)
}

func storageBackupOK(c *gin.Context, key, message string, data any) {
	utils.OkDetailedI18n(c, message, data, "settings.backup.storageApi."+key, nil)
}

func requireSQLiteBackup(c *gin.Context) bool {
	if !requireBackupAdmin(c) {
		return false
	}
	if !database.IsSQLite() {
		storageBackupError(c, "sqliteOnly", "系统存储备份当前仅支持 SQLite", nil)
		return false
	}
	return true
}

func GetLocalBackupSettings(c *gin.Context) {
	if !requireBackupAdmin(c) {
		return
	}
	cfg, err := backupservice.LoadLocalConfig()
	if err != nil {
		storageBackupError(c, "loadFailed", "读取本地备份设置失败", err)
		return
	}
	storageBackupOK(c, "loaded", "本地备份设置已加载", cfg)
}

func UpdateLocalBackupSettings(c *gin.Context) {
	if !requireBackupAdmin(c) {
		return
	}
	var req struct {
		ScheduleEnabled bool   `json:"scheduleEnabled"`
		CronExpr        string `json:"cronExpr"`
		RetentionCount  *int   `json:"retentionCount"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		storageBackupError(c, "invalidRequest", "参数错误", nil)
		return
	}
	count, err := backupservice.ResolveLocalRetentionCount(req.RetentionCount)
	if err != nil {
		storageBackupError(c, "loadFailed", "读取本地备份保留份数失败", err)
		return
	}
	cfg := backupservice.LocalConfig{ScheduleEnabled: req.ScheduleEnabled, CronExpr: req.CronExpr, RetentionCount: count}
	if cfg.ScheduleEnabled && !database.IsSQLite() {
		storageBackupError(c, "sqliteOnly", "系统存储备份当前仅支持 SQLite", nil)
		return
	}
	if err := backupservice.SaveLocalConfig(cfg); err != nil {
		storageBackupError(c, "saveFailed", "保存本地备份设置失败", err)
		return
	}
	cfg, err = backupservice.LoadLocalConfig()
	if err == nil {
		err = scheduler.GetSchedulerManager().UpdateStorageBackupJob(scheduler.JobIDLocalBackup, cfg.CronExpr, cfg.ScheduleEnabled)
	}
	if err != nil {
		storageBackupError(c, "saveFailed", "加载本地备份计划失败", err)
		return
	}
	storageBackupOK(c, "saved", "本地备份设置已保存", cfg)
}

func CreateLocalBackup(c *gin.Context) {
	if !requireSQLiteBackup(c) {
		return
	}
	file, err := runManualBackupTask(c.Request.Context(), models.TaskTypeLocalBackup, "本地手动备份", backupservice.CreateLocalBackup)
	if err != nil {
		storageBackupError(c, "uploadFailed", "创建本地备份失败", err)
		return
	}
	utils.OkDetailedI18n(c, "本地备份已创建", file, "settings.backup.storageApi.uploadSucceeded", map[string]any{"name": file.Name})
}

func ListLocalBackups(c *gin.Context) {
	if !requireBackupAdmin(c) {
		return
	}
	files, err := backupservice.ListLocalBackups()
	if err != nil {
		storageBackupError(c, "listFailed", "读取本地备份列表失败", err)
		return
	}
	storageBackupOK(c, "listed", "本地备份列表已加载", files)
}

func DownloadLocalBackup(c *gin.Context) {
	if !requireBackupAdmin(c) {
		return
	}
	file, info, err := backupservice.OpenLocalBackup(c.Query("filename"))
	if err != nil {
		storageBackupError(c, "downloadFailed", "打开本地备份失败", err)
		return
	}
	defer func() { _ = file.Close() }()
	serveBackupDownload(c, info, file)
}

func RestoreLocalBackup(c *gin.Context) {
	if !requireBackupAdmin(c) {
		return
	}
	var req backupRestoreRequest
	if err := c.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.Filename) == "" {
		storageBackupError(c, "invalidRequest", "参数错误", nil)
		return
	}
	// 迁移任务会删除临时上传文件，因此先复制备份，保留历史文件。
	restoreBackup(c, req, "本地", func(ctx context.Context, name string, dst io.Writer) (int64, error) {
		file, info, err := backupservice.OpenLocalBackup(name)
		if err != nil {
			return 0, err
		}
		defer func() { _ = file.Close() }()
		if info.Size > backupservice.MaxBackupArchiveBytes {
			return 0, fmt.Errorf("本地备份超过 %d 字节限制", backupservice.MaxBackupArchiveBytes)
		}
		return io.Copy(dst, backupDownloadReader{ctx: ctx, Reader: file})
	})
}

func GetS3BackupSettings(c *gin.Context) {
	if !requireBackupAdmin(c) {
		return
	}
	cfg, err := backupservice.LoadS3Config()
	if err != nil {
		storageBackupError(c, "loadFailed", "读取 S3 设置失败", err)
		return
	}
	storageBackupOK(c, "loaded", "S3 设置已加载", backupservice.ToPublicS3Config(cfg))
}

func s3ConfigFromRequest(c *gin.Context) (backupservice.S3Config, error) {
	var req backupservice.S3ConfigUpdate
	if err := c.ShouldBindJSON(&req); err != nil {
		return backupservice.S3Config{}, err
	}
	return backupservice.ResolveS3Config(req)
}

func UpdateS3BackupSettings(c *gin.Context) {
	if !requireBackupAdmin(c) {
		return
	}
	cfg, err := s3ConfigFromRequest(c)
	if err != nil {
		storageBackupError(c, "invalidSettings", "S3 设置无效", err)
		return
	}
	if cfg.ScheduleEnabled && !database.IsSQLite() {
		storageBackupError(c, "sqliteOnly", "系统存储备份当前仅支持 SQLite", nil)
		return
	}
	if err := backupservice.SaveS3Config(cfg); err != nil {
		storageBackupError(c, "saveFailed", "保存 S3 设置失败", err)
		return
	}
	if err := scheduler.GetSchedulerManager().UpdateStorageBackupJob(scheduler.JobIDS3Backup, cfg.CronExpr, cfg.ScheduleEnabled); err != nil {
		storageBackupError(c, "saveFailed", "加载 S3 备份计划失败", err)
		return
	}
	storageBackupOK(c, "saved", "S3 设置已保存", backupservice.ToPublicS3Config(cfg))
}

func TestS3Backup(c *gin.Context) {
	if !requireBackupAdmin(c) {
		return
	}
	cfg, err := s3ConfigFromRequest(c)
	if err != nil {
		storageBackupError(c, "invalidSettings", "S3 设置无效", err)
		return
	}
	client, err := backupservice.NewS3Client(cfg)
	if err == nil {
		err = client.Test(c.Request.Context())
	}
	if err != nil {
		storageBackupError(c, "testFailed", "S3 连接测试失败", err)
		return
	}
	storageBackupOK(c, "testSucceeded", "S3 连接测试成功", nil)
}

func UploadS3Backup(c *gin.Context) {
	if !requireSQLiteBackup(c) {
		return
	}
	cfg, err := backupservice.LoadS3Config()
	if err != nil {
		storageBackupError(c, "loadFailed", "读取 S3 设置失败", err)
		return
	}
	remote, err := runManualBackupTask(c.Request.Context(), models.TaskTypeS3Backup, "S3 手动备份", func(ctx context.Context) (backupservice.RemoteFile, error) {
		return backupservice.CreateAndUploadS3(ctx, cfg)
	})
	if err != nil {
		storageBackupError(c, "uploadFailed", "上传 S3 备份失败", err)
		return
	}
	utils.OkDetailedI18n(c, "S3 备份已上传", remote, "settings.backup.storageApi.uploadSucceeded", map[string]any{"name": remote.Name})
}

func loadS3Client() (*backupservice.S3Client, error) {
	cfg, err := backupservice.LoadS3Config()
	if err != nil {
		return nil, err
	}
	return backupservice.NewS3Client(cfg)
}

func ListS3Backups(c *gin.Context) {
	if !requireBackupAdmin(c) {
		return
	}
	client, err := loadS3Client()
	if err != nil {
		storageBackupError(c, "loadFailed", "读取 S3 设置失败", err)
		return
	}
	files, err := client.List(c.Request.Context())
	if err != nil {
		storageBackupError(c, "listFailed", "读取 S3 备份列表失败", err)
		return
	}
	storageBackupOK(c, "listed", "S3 备份列表已加载", files)
}

func DownloadS3Backup(c *gin.Context) {
	if !requireBackupAdmin(c) {
		return
	}
	client, err := loadS3Client()
	if err != nil {
		storageBackupError(c, "downloadFailed", "读取 S3 设置失败", err)
		return
	}
	file, err := os.CreateTemp("", "sublink-s3-download-*.zip")
	if err != nil {
		storageBackupError(c, "downloadFailed", "创建下载临时文件失败", err)
		return
	}
	defer func() {
		_ = file.Close()
		_ = os.Remove(file.Name())
	}()
	name := c.Query("filename")
	size, err := client.Download(c.Request.Context(), name, file)
	if err != nil {
		storageBackupError(c, "downloadFailed", "下载 S3 备份失败", err)
		return
	}
	if _, err := file.Seek(0, 0); err != nil {
		storageBackupError(c, "downloadFailed", "读取 S3 备份失败", err)
		return
	}
	serveBackupDownload(c, backupservice.RemoteFile{Name: name, Size: size}, file)
}

func serveBackupDownload(c *gin.Context, info backupservice.RemoteFile, file *os.File) {
	c.Header("Content-Type", "application/zip")
	c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=%q", info.Name))
	c.Header("Cache-Control", "no-store")
	http.ServeContent(c.Writer, c.Request, info.Name, info.ModifiedAt, file)
}

func RestoreS3Backup(c *gin.Context) {
	if !requireBackupAdmin(c) {
		return
	}
	var req backupRestoreRequest
	if err := c.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.Filename) == "" {
		storageBackupError(c, "invalidRequest", "参数错误", nil)
		return
	}
	client, err := loadS3Client()
	if err != nil {
		storageBackupError(c, "restoreFailed", "读取 S3 设置失败", err)
		return
	}
	restoreBackup(c, req, "S3", client.Download)
}
