package backup

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"sublink/models"
)

const (
	settingS3Provider        = "backup_s3_provider"
	settingS3Endpoint        = "backup_s3_endpoint"
	settingS3Region          = "backup_s3_region"
	settingS3Bucket          = "backup_s3_bucket"
	settingS3AccessKeyID     = "backup_s3_access_key_id"
	settingS3SecretEncrypted = "backup_s3_secret_access_key_encrypted"
	settingS3Prefix          = "backup_s3_prefix"
	settingS3PublicBaseURL   = "backup_s3_public_base_url"
	settingS3PathStyle       = "backup_s3_path_style"
	settingS3TimeoutSeconds  = "backup_s3_timeout_seconds"
	settingS3AllowHTTP       = "backup_s3_allow_insecure_http"
	settingS3AllowPrivate    = "backup_s3_allow_private_network"
	settingS3ScheduleEnabled = "backup_s3_schedule_enabled"
	settingS3CronExpr        = "backup_s3_cron_expr"
	settingS3RetentionCount  = "backup_s3_retention_count"
	defaultS3Region          = "us-east-1"
	defaultAliyunRegion      = "cn-beijing"
	s3ProviderAliyun         = "aliyun"
	s3ProviderGeneric        = "s3"
)

var s3BucketPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9.-]{1,61}[a-z0-9]$`)
var s3RegionPattern = regexp.MustCompile(`^[a-zA-Z0-9-]+$`)

type S3Config struct {
	Provider            string `json:"provider"`
	Endpoint            string `json:"endpoint"`
	Region              string `json:"region"`
	Bucket              string `json:"bucket"`
	AccessKeyID         string `json:"accessKeyId"`
	SecretAccessKey     string `json:"-"`
	Prefix              string `json:"prefix"`
	PublicBaseURL       string `json:"publicBaseUrl"`
	PathStyle           bool   `json:"pathStyle"`
	AllowInsecureHTTP   bool   `json:"allowInsecureHttp"`
	AllowPrivateNetwork bool   `json:"allowPrivateNetwork"`
	TimeoutSeconds      int    `json:"timeoutSeconds"`
	ScheduleEnabled     bool   `json:"scheduleEnabled"`
	CronExpr            string `json:"cronExpr"`
	RetentionCount      int    `json:"retentionCount"`
}

type S3PublicConfig struct {
	S3Config
	Configured            bool   `json:"configured"`
	HasSecretAccessKey    bool   `json:"hasSecretAccessKey"`
	MaskedSecretAccessKey string `json:"maskedSecretAccessKey"`
}

type S3ConfigUpdate struct {
	Provider             string `json:"provider"`
	Endpoint             string `json:"endpoint"`
	Region               string `json:"region"`
	Bucket               string `json:"bucket"`
	AccessKeyID          string `json:"accessKeyId"`
	SecretAccessKey      string `json:"secretAccessKey"`
	ClearSecretAccessKey bool   `json:"clearSecretAccessKey"`
	Prefix               string `json:"prefix"`
	PublicBaseURL        string `json:"publicBaseUrl"`
	PathStyle            bool   `json:"pathStyle"`
	AllowInsecureHTTP    bool   `json:"allowInsecureHttp"`
	AllowPrivateNetwork  bool   `json:"allowPrivateNetwork"`
	TimeoutSeconds       int    `json:"timeoutSeconds"`
	ScheduleEnabled      bool   `json:"scheduleEnabled"`
	CronExpr             string `json:"cronExpr"`
	RetentionCount       *int   `json:"retentionCount"`
}

func LoadS3Config() (S3Config, error) {
	values, err := models.GetSettings(S3PreservedSettingKeys())
	if err != nil {
		return S3Config{}, err
	}
	retentionCount, err := s3RetentionCount(values)
	if err != nil {
		return S3Config{}, err
	}
	secret, err := decryptS3Secret(values[settingS3SecretEncrypted])
	if err != nil {
		return S3Config{}, err
	}
	value := func(key string) string { return strings.TrimSpace(values[key]) }
	boolValue := func(key string) bool {
		parsed, _ := strconv.ParseBool(value(key))
		return parsed
	}
	timeout, _ := strconv.Atoi(value(settingS3TimeoutSeconds))
	return normalizeS3Config(S3Config{
		Provider:            value(settingS3Provider),
		Endpoint:            value(settingS3Endpoint),
		Region:              value(settingS3Region),
		Bucket:              value(settingS3Bucket),
		AccessKeyID:         value(settingS3AccessKeyID),
		SecretAccessKey:     secret,
		Prefix:              value(settingS3Prefix),
		PublicBaseURL:       value(settingS3PublicBaseURL),
		PathStyle:           boolValue(settingS3PathStyle),
		TimeoutSeconds:      timeout,
		AllowInsecureHTTP:   boolValue(settingS3AllowHTTP),
		AllowPrivateNetwork: boolValue(settingS3AllowPrivate),
		ScheduleEnabled:     boolValue(settingS3ScheduleEnabled),
		CronExpr:            value(settingS3CronExpr),
		RetentionCount:      retentionCount,
	}, false)
}

func s3RetentionCount(values map[string]string) (int, error) {
	if value, ok := values[settingS3RetentionCount]; ok {
		return parseRetentionCount(value)
	}
	return 0, nil
}

func ResolveS3Config(update S3ConfigUpdate) (S3Config, error) {
	var keys []string
	if update.RetentionCount == nil {
		keys = append(keys, settingS3RetentionCount)
	}
	if !update.ClearSecretAccessKey && update.SecretAccessKey == "" {
		keys = append(keys, settingS3SecretEncrypted)
	}
	values, err := models.GetSettings(keys)
	if err != nil {
		return S3Config{}, err
	}
	var retentionCount int
	if update.RetentionCount != nil {
		retentionCount = *update.RetentionCount
	} else {
		retentionCount, err = s3RetentionCount(values)
		if err != nil {
			return S3Config{}, err
		}
	}
	secret := ""
	if !update.ClearSecretAccessKey {
		secret = update.SecretAccessKey
		if secret == "" {
			secret, err = decryptS3Secret(values[settingS3SecretEncrypted])
			if err != nil {
				return S3Config{}, err
			}
		}
	}
	return normalizeS3Config(S3Config{
		Provider: update.Provider, Endpoint: update.Endpoint, Region: update.Region, Bucket: update.Bucket,
		AccessKeyID: update.AccessKeyID, SecretAccessKey: secret, Prefix: update.Prefix, PublicBaseURL: update.PublicBaseURL, PathStyle: update.PathStyle,
		AllowInsecureHTTP: update.AllowInsecureHTTP, AllowPrivateNetwork: update.AllowPrivateNetwork,
		TimeoutSeconds: update.TimeoutSeconds, ScheduleEnabled: update.ScheduleEnabled, CronExpr: update.CronExpr,
		RetentionCount: retentionCount,
	}, false)
}

func SaveS3Config(cfg S3Config) error {
	cfg, err := normalizeS3Config(cfg, false)
	if err != nil {
		return err
	}
	encrypted, err := models.EncryptLocalSecret(cfg.SecretAccessKey)
	if err != nil {
		return fmt.Errorf("加密 S3 Secret Access Key 失败: %w", err)
	}
	values := []models.SystemSetting{
		{Key: settingS3Provider, Value: cfg.Provider},
		{Key: settingS3Endpoint, Value: cfg.Endpoint},
		{Key: settingS3Region, Value: cfg.Region},
		{Key: settingS3Bucket, Value: cfg.Bucket},
		{Key: settingS3AccessKeyID, Value: cfg.AccessKeyID},
		{Key: settingS3SecretEncrypted, Value: encrypted},
		{Key: settingS3Prefix, Value: cfg.Prefix},
		{Key: settingS3PublicBaseURL, Value: cfg.PublicBaseURL},
		{Key: settingS3PathStyle, Value: strconv.FormatBool(cfg.PathStyle)},
		{Key: settingS3TimeoutSeconds, Value: strconv.Itoa(cfg.TimeoutSeconds)},
		{Key: settingS3AllowHTTP, Value: strconv.FormatBool(cfg.AllowInsecureHTTP)},
		{Key: settingS3AllowPrivate, Value: strconv.FormatBool(cfg.AllowPrivateNetwork)},
		{Key: settingS3ScheduleEnabled, Value: strconv.FormatBool(cfg.ScheduleEnabled)},
		{Key: settingS3CronExpr, Value: cfg.CronExpr},
		{Key: settingS3RetentionCount, Value: strconv.Itoa(cfg.RetentionCount)},
	}
	return models.SetSettings(values)
}

func ToPublicS3Config(cfg S3Config) S3PublicConfig {
	public := S3PublicConfig{
		S3Config: cfg, Configured: cfg.configured(),
		HasSecretAccessKey: cfg.SecretAccessKey != "", MaskedSecretAccessKey: models.MaskSecret(cfg.SecretAccessKey),
	}
	public.SecretAccessKey = ""
	return public
}

func (cfg S3Config) configured() bool {
	return cfg.Endpoint != "" && cfg.Bucket != "" && cfg.AccessKeyID != "" && cfg.SecretAccessKey != ""
}

func normalizeS3Config(cfg S3Config, requireConfigured bool) (S3Config, error) {
	if err := validateRetentionCount(cfg.RetentionCount); err != nil {
		return S3Config{}, err
	}
	cfg.Provider = strings.ToLower(strings.TrimSpace(cfg.Provider))
	if cfg.Provider == "" {
		cfg.Provider = s3ProviderGeneric
	}
	if cfg.Provider != s3ProviderAliyun && cfg.Provider != s3ProviderGeneric {
		return S3Config{}, errors.New("S3 服务类型无效")
	}
	cfg.Endpoint = strings.TrimRight(strings.TrimSpace(cfg.Endpoint), "/")
	cfg.Region = strings.TrimSpace(cfg.Region)
	cfg.Bucket = strings.TrimSpace(cfg.Bucket)
	cfg.AccessKeyID = strings.TrimSpace(cfg.AccessKeyID)
	if strings.TrimSpace(cfg.SecretAccessKey) == "" {
		cfg.SecretAccessKey = ""
	}
	cfg.Prefix = strings.Trim(strings.TrimSpace(cfg.Prefix), "/")
	cfg.PublicBaseURL = strings.TrimRight(strings.TrimSpace(cfg.PublicBaseURL), "/")
	if cfg.Region == "" {
		cfg.Region = defaultS3Region
		if cfg.Provider == s3ProviderAliyun {
			cfg.Region = defaultAliyunRegion
		}
	}
	if cfg.Provider == s3ProviderAliyun && cfg.Endpoint == "" {
		cfg.Endpoint = "https://s3.oss-" + cfg.Region + ".aliyuncs.com"
	}
	if cfg.Prefix == "" {
		cfg.Prefix = defaultRemotePath
	}
	if cfg.TimeoutSeconds <= 0 {
		cfg.TimeoutSeconds = defaultTimeoutSeconds
	}
	if len(cfg.Endpoint) > 2048 || len(cfg.PublicBaseURL) > 2048 || len(cfg.Prefix) > 512 || len(cfg.AccessKeyID) > 512 || len(cfg.SecretAccessKey) > 4096 || len(cfg.Region) > 64 {
		return S3Config{}, errors.New("S3 设置字段过长")
	}
	if cfg.TimeoutSeconds > maxTimeoutSeconds {
		return S3Config{}, fmt.Errorf("S3 超时时间不能超过 %d 秒", maxTimeoutSeconds)
	}
	if !s3RegionPattern.MatchString(cfg.Region) {
		return S3Config{}, errors.New("S3 区域无效")
	}
	if cfg.Bucket != "" && (!s3BucketPattern.MatchString(cfg.Bucket) || strings.Contains(cfg.Bucket, "..") || net.ParseIP(cfg.Bucket) != nil) {
		return S3Config{}, errors.New("S3 Bucket 名称无效")
	}
	if strings.ContainsAny(cfg.AccessKeyID, "/,") || strings.IndexFunc(cfg.AccessKeyID, func(r rune) bool { return r <= ' ' || r >= 127 }) >= 0 {
		return S3Config{}, errors.New("S3 Access Key ID 无效")
	}
	if strings.IndexFunc(cfg.Prefix, func(r rune) bool { return r < ' ' || r == 127 }) >= 0 {
		return S3Config{}, errors.New("S3 对象前缀无效")
	}
	if err := validateRemotePath(cfg.Prefix); err != nil {
		return S3Config{}, errors.New("S3 对象前缀无效")
	}
	if cfg.Endpoint != "" {
		u, err := url.Parse(cfg.Endpoint)
		if err != nil || u.Hostname() == "" || (u.Scheme != "https" && u.Scheme != "http") || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
			return S3Config{}, errors.New("S3 Endpoint 必须是有效的 HTTP(S) 服务地址，不能包含账号、查询参数或锚点")
		}
		if u.Scheme == "http" && !cfg.AllowInsecureHTTP {
			return S3Config{}, errors.New("HTTP S3 Endpoint 需要显式允许不安全连接")
		}
		if !cfg.PathStyle && net.ParseIP(u.Hostname()) != nil {
			return S3Config{}, errors.New("IP 地址的 S3 Endpoint 需要使用路径风格")
		}
		if !cfg.PathStyle && cfg.Bucket != "" && strings.HasPrefix(strings.ToLower(u.Hostname()), cfg.Bucket+".") {
			return S3Config{}, errors.New("S3 Endpoint 不能包含 Bucket 前缀，请填写服务地址")
		}
		if p := strings.Trim(u.Path, "/"); p != "" {
			if err := validateRemotePath(p); err != nil {
				return S3Config{}, errors.New("S3 Endpoint 路径无效")
			}
		}
	}
	// PublicBaseURL is only used for display links, not for signed storage requests or ACL changes.
	if cfg.PublicBaseURL != "" {
		u, err := url.Parse(cfg.PublicBaseURL)
		if err != nil || u.Hostname() == "" || (u.Scheme != "https" && u.Scheme != "http") || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
			return S3Config{}, errors.New("S3 公开访问前缀必须是有效的 HTTP(S) 地址，不能包含账号、查询参数或锚点")
		}
	}
	cfg.CronExpr = cleanCronExpression(cfg.CronExpr)
	if cfg.ScheduleEnabled && cfg.CronExpr == "" {
		return S3Config{}, errors.New("启用 S3 定时备份时必须填写 Cron 表达式")
	}
	if cfg.CronExpr != "" {
		if err := validateCronExpression(cfg.CronExpr); err != nil {
			return S3Config{}, err
		}
	}
	if (requireConfigured || cfg.ScheduleEnabled) && !cfg.configured() {
		return S3Config{}, errors.New("S3 Endpoint、Bucket、Access Key ID 和 Secret Access Key 均不能为空")
	}
	return cfg, nil
}

func decryptS3Secret(encrypted string) (string, error) {
	secret, err := models.DecryptLocalSecret(strings.TrimSpace(encrypted))
	if err != nil {
		return "", fmt.Errorf("解密 S3 Secret Access Key 失败: %w", err)
	}
	return secret, nil
}

func S3PreservedSettingKeys() []string {
	return []string{
		settingS3Provider, settingS3Endpoint, settingS3Region, settingS3Bucket, settingS3AccessKeyID, settingS3SecretEncrypted,
		settingS3Prefix, settingS3PublicBaseURL, settingS3PathStyle, settingS3TimeoutSeconds, settingS3AllowHTTP, settingS3AllowPrivate,
		settingS3ScheduleEnabled, settingS3CronExpr, settingS3RetentionCount,
	}
}
