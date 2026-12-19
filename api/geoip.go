package api

import (
	"errors"
	"fmt"
	"net/http"

	"sublink/services"

	"github.com/gin-gonic/gin"
)

// GeoIPStatusResponse GeoIP 状态响应
type GeoIPStatusResponse struct {
	Available     bool   `json:"available"`     // 数据库是否可用
	Path          string `json:"path"`          // 文件路径
	Size          int64  `json:"size"`          // 文件大小（字节）
	SizeFormatted string `json:"sizeFormatted"` // 格式化的文件大小
	ModTime       string `json:"modTime"`       // 最后修改时间
	Downloading   bool   `json:"downloading"`   // 是否正在下载
	Progress      int    `json:"progress"`      // 下载进度 (0-100)
	Error         string `json:"error"`         // 错误信息
	Source        string `json:"source"`        // 下载来源: "auto" 或 "manual"
}

func GetGeoIPConfig(c *gin.Context) {
	cfg, err := services.LoadGeoIPConfig()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"code": 500, "msg": "读取 GeoIP 配置失败"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"code": 200, "data": cfg})
}

func SaveGeoIPConfig(c *gin.Context) {
	var req services.GeoIPConfig
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"code": 400, "msg": "参数错误"})
		return
	}
	if err := services.SaveGeoIPConfig(req); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"code": 500, "msg": "保存配置失败"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"code": 200, "msg": "保存成功"})
}

func GetGeoIPStatus(c *gin.Context) {
	info, status := services.ReadGeoIPStatus()
	sizeFormatted := ""
	if info.Size > 0 {
		sizeFormatted = formatFileSize(info.Size)
	}
	modTime := ""
	if !info.ModTime.IsZero() {
		modTime = info.ModTime.Format("2006-01-02 15:04:05")
	}
	c.JSON(http.StatusOK, gin.H{
		"code": 200,
		"data": GeoIPStatusResponse{
			Available: info.Available, Path: info.Path, Size: info.Size, SizeFormatted: sizeFormatted, ModTime: modTime,
			Downloading: status.Downloading, Progress: status.Progress, Error: status.Error, Source: status.Source,
		},
	})
}

func DownloadGeoIP(c *gin.Context) {
	err := services.StartGeoIPDownload("manual")
	if errors.Is(err, services.ErrGeoIPDownloadActive) {
		c.JSON(http.StatusConflict, gin.H{"code": 409, "msg": "正在下载中，请稍候"})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"code": 500, "msg": "下载启动失败"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"code": 200, "msg": "开始下载"})
}

func StopGeoIPDownload(c *gin.Context) {
	if !services.CancelGeoIPDownload() {
		c.JSON(http.StatusOK, gin.H{"code": 200, "msg": "当前没有正在进行的下载任务"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"code": 200, "msg": "已发送停止信号"})
}

func formatFileSize(size int64) string {
	const (
		KB = 1024
		MB = KB * 1024
		GB = MB * 1024
	)

	switch {
	case size >= GB:
		return fmt.Sprintf("%.2f GB", float64(size)/float64(GB))
	case size >= MB:
		return fmt.Sprintf("%.2f MB", float64(size)/float64(MB))
	case size >= KB:
		return fmt.Sprintf("%.2f KB", float64(size)/float64(KB))
	default:
		return fmt.Sprintf("%d B", size)
	}
}
