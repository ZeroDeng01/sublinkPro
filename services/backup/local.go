package backup

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"sync"

	"sublink/config"
	"sublink/models"
)

const (
	localBackupDir        = "backups"
	defaultLocalRetention = 10
	localRetentionCount   = "backup_local_retention_count"
	localScheduleEnabled  = "backup_local_schedule_enabled"
	localCronExpr         = "backup_local_cron_expr"
	defaultLocalCronExpr  = "0 3 * * *"
)

type LocalConfig struct {
	ScheduleEnabled bool   `json:"scheduleEnabled"`
	RetentionCount  int    `json:"retentionCount"`
	CronExpr        string `json:"cronExpr"`
}

// ResolveLocalRetentionCount preserves the saved count only when the update omits it.
func ResolveLocalRetentionCount(count *int) (int, error) {
	return resolveRetentionCount(localRetentionCount, count, defaultLocalRetention)
}

func LoadLocalConfig() (LocalConfig, error) {
	retention, err := ResolveLocalRetentionCount(nil)
	if err != nil {
		return LocalConfig{}, err
	}
	cfg := LocalConfig{
		ScheduleEnabled: settingBool(localScheduleEnabled, false),
		CronExpr:        settingValue(localCronExpr),
		RetentionCount:  retention,
	}
	if cfg.CronExpr == "" && !cfg.ScheduleEnabled {
		cfg.CronExpr = defaultLocalCronExpr
	}
	return normalizeLocalConfig(cfg)
}

func SaveLocalConfig(cfg LocalConfig) error {
	cfg, err := normalizeLocalConfig(cfg)
	if err != nil {
		return err
	}
	return models.SetSettings([]models.SystemSetting{
		{Key: localCronExpr, Value: cfg.CronExpr},
		{Key: localRetentionCount, Value: strconv.Itoa(cfg.RetentionCount)},
		{Key: localScheduleEnabled, Value: strconv.FormatBool(cfg.ScheduleEnabled)},
	})
}

func normalizeLocalConfig(cfg LocalConfig) (LocalConfig, error) {
	if err := validateRetentionCount(cfg.RetentionCount); err != nil {
		return LocalConfig{}, err
	}
	cfg.CronExpr = cleanCronExpression(cfg.CronExpr)
	if cfg.ScheduleEnabled && cfg.CronExpr == "" {
		return LocalConfig{}, errors.New("启用定时备份时必须填写 Cron 表达式")
	}
	if cfg.CronExpr != "" {
		if err := validateCronExpression(cfg.CronExpr); err != nil {
			return LocalConfig{}, err
		}
	}
	return cfg, nil
}

func LocalPreservedSettingKeys() []string {
	return []string{localScheduleEnabled, localCronExpr, localRetentionCount}
}

var localBackupMu sync.Mutex

func localBackupDirectory() string {
	return config.GetBackupPath()
}

// Local backups must survive template restores and must not replace the whole data directory.
func validateLocalBackupDirectory(dir string) error {
	absolute, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	dbDir, err := filepath.Abs(config.GetDBPath())
	if err != nil {
		return err
	}
	if absolute == dbDir {
		return errors.New("本地备份目录不能与数据目录相同")
	}
	templateDir, err := filepath.Abs("template")
	if err != nil {
		return err
	}
	if relative, err := filepath.Rel(templateDir, absolute); err == nil && filepath.IsLocal(relative) {
		return errors.New("本地备份目录不能位于模板目录内，恢复时会替换模板目录")
	}
	return nil
}

func checkLocalBackupDirectory(dir string) error {
	if err := validateLocalBackupDirectory(dir); err != nil {
		return err
	}
	info, err := os.Lstat(dir)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return errors.New("本地备份目录不是普通目录")
	}
	return nil
}

func CreateLocalBackup(ctx context.Context) (RemoteFile, error) {
	if !localBackupMu.TryLock() {
		return RemoteFile{}, errors.New("本地备份正在运行，请稍后再试")
	}
	defer localBackupMu.Unlock()

	dir := localBackupDirectory()
	if err := validateLocalBackupDirectory(dir); err != nil {
		return RemoteFile{}, err
	}
	cfg, err := LoadLocalConfig()
	if err != nil {
		return RemoteFile{}, err
	}
	archive, err := createArchiveFile(ctx, true)
	if err != nil {
		return RemoteFile{}, err
	}
	defer func() { _ = os.Remove(archive.Path) }()

	if err := os.MkdirAll(dir, 0o700); err != nil {
		return RemoteFile{}, err
	}
	if err := checkLocalBackupDirectory(dir); err != nil {
		return RemoteFile{}, err
	}

	if err := saveLocalArchive(ctx, dir, archive); err != nil {
		return RemoteFile{}, err
	}
	result := RemoteFile{Name: archive.Name, Size: archive.Size, ModifiedAt: archive.Modified}
	if err := rotateLocalBackups(dir, cfg.RetentionCount); err != nil {
		return result, fmt.Errorf("备份已保存，但清理旧备份失败: %w", err)
	}
	return result, nil
}

// Write into the destination directory so the rename atomically publishes a complete ZIP.
func saveLocalArchive(ctx context.Context, dir string, archive Archive) error {
	source, err := os.Open(archive.Path)
	if err != nil {
		return err
	}
	defer func() { _ = source.Close() }()

	temp, err := os.CreateTemp(dir, ".backup-*.tmp")
	if err != nil {
		return err
	}
	defer func() {
		_ = temp.Close()
		_ = os.Remove(temp.Name())
	}()

	if _, err := io.Copy(temp, source); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := temp.Sync(); err != nil {
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	return os.Rename(temp.Name(), filepath.Join(dir, archive.Name))
}

func ListLocalBackups() ([]RemoteFile, error) {
	return listLocalBackups(localBackupDirectory())
}

func listLocalBackups(dir string) ([]RemoteFile, error) {
	files := []RemoteFile{}
	if err := checkLocalBackupDirectory(dir); err != nil {
		if os.IsNotExist(err) {
			return files, nil
		}
		return nil, err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	for _, entry := range entries {
		if !isGeneratedBackupName(entry.Name()) || !entry.Type().IsRegular() {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			if os.IsNotExist(err) {
				continue // A completing backup may rotate this entry.
			}
			return nil, err
		}
		files = append(files, RemoteFile{Name: entry.Name(), Size: info.Size(), ModifiedAt: info.ModTime()})
	}
	sortBackupFiles(files)
	return files, nil
}

func rotateLocalBackups(dir string, retentionCount int) error {
	if retentionCount == 0 {
		return nil
	}
	files, err := listLocalBackups(dir)
	if err != nil {
		return err
	}
	if len(files) <= retentionCount {
		return nil
	}
	for _, file := range files[retentionCount:] {
		if err := os.Remove(filepath.Join(dir, file.Name)); err != nil {
			return err
		}
	}
	return nil
}

func OpenLocalBackup(name string) (*os.File, RemoteFile, error) {
	if !isGeneratedBackupName(name) {
		return nil, RemoteFile{}, errors.New("本地备份文件名无效")
	}
	dir := localBackupDirectory()
	if err := checkLocalBackupDirectory(dir); err != nil {
		return nil, RemoteFile{}, err
	}
	path := filepath.Join(dir, name)
	info, err := os.Lstat(path)
	if err != nil {
		return nil, RemoteFile{}, err
	}
	if !info.Mode().IsRegular() {
		return nil, RemoteFile{}, errors.New("本地备份不是普通文件")
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, RemoteFile{}, err
	}
	return file, RemoteFile{Name: name, Size: info.Size(), ModifiedAt: info.ModTime()}, nil
}

// CopyLocalBackup copies a retained local archive using the same limits as remote restores.
func CopyLocalBackup(ctx context.Context, name string, dst io.Writer) (int64, error) {
	file, info, err := OpenLocalBackup(name)
	if err != nil {
		return 0, err
	}
	defer func() { _ = file.Close() }()
	if info.Size > MaxBackupArchiveBytes {
		return 0, fmt.Errorf("本地备份超过 %d 字节限制", MaxBackupArchiveBytes)
	}
	return io.Copy(dst, archiveContextReader{ctx: ctx, Reader: io.LimitReader(file, info.Size)})
}
