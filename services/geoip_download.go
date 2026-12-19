package services

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"sublink/config"
	"sublink/models"
	"sublink/services/geoip"
	"sublink/utils"

	"github.com/oschwald/geoip2-golang/v2"
)

const (
	defaultGeoIPDownloadURL = "https://git.io/GeoLite2-City.mmdb"
	maxGeoIPDownloadBytes   = 512 << 20
)

var ErrGeoIPDownloadActive = errors.New("GeoIP database download already running")

type GeoIPConfig struct {
	DownloadURL string `json:"downloadUrl"`
	UseProxy    bool   `json:"useProxy"`
	ProxyLink   string `json:"proxyLink"`
	LastUpdate  string `json:"lastUpdate"`
}

type GeoIPDownloadStatus struct {
	Downloading bool
	Progress    int
	Error       string
	Source      string
}

var geoIPDownload struct {
	sync.Mutex
	status GeoIPDownloadStatus
	cancel context.CancelFunc
}

func LoadGeoIPConfig() (GeoIPConfig, error) {
	settings, err := models.GetSettings([]string{"geoip_download_url", "geoip_use_proxy", "geoip_proxy_link", "geoip_last_update"})
	if err != nil {
		return GeoIPConfig{}, err
	}
	downloadURL := settings["geoip_download_url"]
	if downloadURL == "" {
		downloadURL = defaultGeoIPDownloadURL
	}
	return GeoIPConfig{
		DownloadURL: downloadURL, UseProxy: settings["geoip_use_proxy"] == "true",
		ProxyLink: settings["geoip_proxy_link"], LastUpdate: settings["geoip_last_update"],
	}, nil
}

func SaveGeoIPConfig(cfg GeoIPConfig) error {
	return models.SetSettings([]models.SystemSetting{
		{Key: "geoip_download_url", Value: cfg.DownloadURL},
		{Key: "geoip_use_proxy", Value: strconv.FormatBool(cfg.UseProxy)},
		{Key: "geoip_proxy_link", Value: cfg.ProxyLink},
	})
}

func SetGeoIPProxyEnabled(enabled bool) error {
	return models.SetSetting("geoip_use_proxy", strconv.FormatBool(enabled))
}

func ReadGeoIPStatus() (*geoip.DBInfo, GeoIPDownloadStatus) {
	info := geoip.GetDBInfo()
	geoIPDownload.Lock()
	defer geoIPDownload.Unlock()
	return info, geoIPDownload.status
}

// StartGeoIPDownload starts the shared background download from the saved source.
func StartGeoIPDownload(source string) error {
	geoIPDownload.Lock()
	defer geoIPDownload.Unlock()
	if geoIPDownload.status.Downloading {
		return ErrGeoIPDownloadActive
	}
	cfg, err := LoadGeoIPConfig()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	geoIPDownload.cancel = cancel
	geoIPDownload.status = GeoIPDownloadStatus{Downloading: true, Source: source}
	go runGeoIPDownload(ctx, cancel, cfg)
	return nil
}

func CancelGeoIPDownload() bool {
	geoIPDownload.Lock()
	defer geoIPDownload.Unlock()
	if geoIPDownload.cancel == nil {
		return false
	}
	geoIPDownload.cancel()
	return true
}

func runGeoIPDownload(ctx context.Context, cancel context.CancelFunc, cfg GeoIPConfig) {
	defer cancel()
	err := downloadGeoIPDatabase(ctx, cfg)
	if err == nil {
		err = geoip.Reload()
	}
	if err == nil {
		if settingErr := models.SetSetting("geoip_last_update", time.Now().Format("2006-01-02 15:04:05")); settingErr != nil {
			utils.Warn("更新 GeoIP 下载时间失败: %v", settingErr)
		}
	}

	geoIPDownload.Lock()
	defer geoIPDownload.Unlock()
	geoIPDownload.cancel = nil
	geoIPDownload.status.Downloading = false
	geoIPDownload.status.Source = ""
	if err != nil {
		geoIPDownload.status.Error = err.Error()
	} else {
		geoIPDownload.status.Progress = 100
	}
}

func downloadGeoIPDatabase(ctx context.Context, cfg GeoIPConfig) error {
	client, _, err := utils.CreateProxyHTTPClient(cfg.UseProxy, cfg.ProxyLink, 5*time.Minute)
	if err != nil {
		return fmt.Errorf("无法创建 GeoIP 下载客户端: %w", err)
	}
	defer utils.CloseHTTPClient(client)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, cfg.DownloadURL, nil)
	if err != nil {
		return errors.New("GeoIP 下载地址无效")
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; SublinkPro/1.0)")
	resp, err := client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return errors.New("GeoIP 下载请求失败")
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("GeoIP 下载返回 HTTP %d", resp.StatusCode)
	}

	target := config.GetGeoIPPath()
	dir := filepath.Dir(target)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	file, err := os.CreateTemp(dir, ".geoip-*.mmdb")
	if err != nil {
		return err
	}
	defer func() {
		_ = file.Close()
		_ = os.Remove(file.Name())
	}()
	if err := copyGeoIPDatabase(file, resp); err != nil {
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	db, err := geoip2.Open(file.Name())
	if err != nil {
		return errors.New("下载内容不是可用的 GeoIP 数据库")
	}
	if err := db.Close(); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return os.Rename(file.Name(), target)
}

func copyGeoIPDatabase(file *os.File, response *http.Response) error {
	if response.ContentLength > maxGeoIPDownloadBytes {
		return errors.New("GeoIP 数据库超过大小限制")
	}
	body := io.LimitReader(response.Body, maxGeoIPDownloadBytes+1)
	buffer := make([]byte, 32*1024)
	var copied int64
	for {
		n, readErr := body.Read(buffer)
		if n > 0 {
			copied += int64(n)
			if copied > maxGeoIPDownloadBytes {
				return errors.New("GeoIP 数据库超过大小限制")
			}
			if _, err := file.Write(buffer[:n]); err != nil {
				return err
			}
			if response.ContentLength > 0 {
				geoIPDownload.Lock()
				geoIPDownload.status.Progress = min(99, int(copied*100/response.ContentLength))
				geoIPDownload.Unlock()
			}
		}
		if readErr == io.EOF {
			return nil
		}
		if readErr != nil {
			return readErr
		}
	}
}
