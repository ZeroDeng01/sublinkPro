package routers

import (
	"sublink/api"
	"sublink/middlewares"

	"github.com/gin-gonic/gin"
)

func Backup(r *gin.Engine) {
	backupGroup := r.Group("/api/v1/backup")
	backupGroup.Use(middlewares.AuthToken)
	{
		// 所有备份操作均包含敏感数据，演示模式下全部禁用。
		backupGroup.GET("/download", middlewares.DemoModeRestrict, api.Backup)
		backupGroup.GET("/webdav", middlewares.DemoModeRestrict, api.GetWebDAVBackupSettings)
		backupGroup.POST("/webdav", middlewares.DemoModeRestrict, api.UpdateWebDAVBackupSettings)
		backupGroup.POST("/webdav/test", middlewares.DemoModeRestrict, api.TestWebDAVBackup)
		backupGroup.POST("/webdav/upload", middlewares.DemoModeRestrict, api.UploadWebDAVBackup)
		backupGroup.GET("/webdav/files", middlewares.DemoModeRestrict, api.ListWebDAVBackups)
		backupGroup.POST("/webdav/restore", middlewares.DemoModeRestrict, api.RestoreWebDAVBackup)
		backupGroup.GET("/local", middlewares.DemoModeRestrict, api.GetLocalBackupSettings)
		backupGroup.POST("/local", middlewares.DemoModeRestrict, api.UpdateLocalBackupSettings)
		backupGroup.POST("/local/create", middlewares.DemoModeRestrict, api.CreateLocalBackup)
		backupGroup.GET("/local/files", middlewares.DemoModeRestrict, api.ListLocalBackups)
		backupGroup.GET("/local/download", middlewares.DemoModeRestrict, api.DownloadLocalBackup)
		backupGroup.POST("/local/restore", middlewares.DemoModeRestrict, api.RestoreLocalBackup)
		backupGroup.GET("/s3", middlewares.DemoModeRestrict, api.GetS3BackupSettings)
		backupGroup.POST("/s3", middlewares.DemoModeRestrict, api.UpdateS3BackupSettings)
		backupGroup.POST("/s3/test", middlewares.DemoModeRestrict, api.TestS3Backup)
		backupGroup.POST("/s3/upload", middlewares.DemoModeRestrict, api.UploadS3Backup)
		backupGroup.GET("/s3/files", middlewares.DemoModeRestrict, api.ListS3Backups)
		backupGroup.GET("/s3/download", middlewares.DemoModeRestrict, api.DownloadS3Backup)
		backupGroup.POST("/s3/restore", middlewares.DemoModeRestrict, api.RestoreS3Backup)
	}
}
