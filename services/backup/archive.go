package backup

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"archive/zip"

	"sublink/config"
	"sublink/database"
)

const (
	MaxBackupArchiveBytes   = int64(1 << 30)
	backupArchivePrefix     = "sublink-pro-backup-"
	backupArchiveTimeLayout = "20060102-150405.000000000"
	// SQLiteBackupMarker records the active database path relative to db/.
	SQLiteBackupMarker = ".sublink-backup-db"
)

// Archive describes a generated SublinkPro backup archive.
type Archive struct {
	Path     string
	Name     string
	Size     int64
	Modified time.Time
}

// Local downloads and retention cleanup only accept system-generated backup names.
func isGeneratedBackupName(name string) bool {
	value, ok := strings.CutPrefix(name, backupArchivePrefix)
	if !ok {
		return false
	}
	value, ok = strings.CutSuffix(value, ".zip")
	if !ok {
		return false
	}
	t, err := time.Parse(backupArchiveTimeLayout, value)
	return err == nil && t.Format(backupArchiveTimeLayout) == value
}

type archiveFolder struct {
	sourcePath string
	zipName    string
}

// CreateArchiveFile creates a temporary backup ZIP containing db/ and template/.
// The caller owns Archive.Path and must remove it after use.
func CreateArchiveFile(ctx context.Context) (Archive, error) {
	return createArchiveFile(ctx, false)
}

// Stored backups must meet restore limits before they can replace a previous backup.
func createArchiveFile(ctx context.Context, checkRestoreLimits bool) (Archive, error) {
	tmpFile, err := os.CreateTemp("", "sublink-pro-backup-*.zip")
	if err != nil {
		return Archive{}, fmt.Errorf("创建备份临时文件失败: %w", err)
	}
	path := tmpFile.Name()
	cleanup := func() {
		_ = tmpFile.Close()
		_ = os.Remove(path)
	}

	templatePath := "template"
	if cwd, cwdErr := os.Getwd(); cwdErr == nil {
		templatePath = filepath.Join(cwd, "template")
	}
	folders := []archiveFolder{
		{sourcePath: config.GetDBPath(), zipName: "db"},
		{sourcePath: templatePath, zipName: "template"},
	}

	var snapshot *sqliteArchiveSnapshot
	if database.IsSQLite() && database.DB != nil {
		snapshot, err = createSQLiteArchiveSnapshot(ctx, folders[0].sourcePath)
		if err != nil {
			cleanup()
			return Archive{}, err
		}
		defer func() { _ = os.RemoveAll(filepath.Dir(snapshot.path)) }()
	}

	limited := &archiveSizeWriter{Writer: tmpFile, Max: MaxBackupArchiveBytes}
	if err := writeArchive(ctx, limited, folders, snapshot); err != nil {
		cleanup()
		return Archive{}, err
	}
	if err := tmpFile.Sync(); err != nil {
		cleanup()
		return Archive{}, fmt.Errorf("同步备份文件失败: %w", err)
	}
	info, err := tmpFile.Stat()
	if err != nil {
		cleanup()
		return Archive{}, fmt.Errorf("读取备份文件信息失败: %w", err)
	}
	if checkRestoreLimits {
		reader, err := zip.NewReader(tmpFile, info.Size())
		if err != nil {
			cleanup()
			return Archive{}, fmt.Errorf("读取备份目录信息失败: %w", err)
		}
		if err := ValidateRestoreEntries(reader.File); err != nil {
			cleanup()
			return Archive{}, err
		}
	}
	if err := tmpFile.Close(); err != nil {
		_ = os.Remove(path)
		return Archive{}, fmt.Errorf("关闭备份文件失败: %w", err)
	}

	now := time.Now()
	return Archive{
		Path:     path,
		Name:     backupArchivePrefix + now.Format(backupArchiveTimeLayout) + ".zip",
		Size:     info.Size(),
		Modified: now,
	}, nil
}

const (
	maxRestoreZipEntries     = 10000
	MaxRestoreFileBytes      = int64(2 << 30)
	MaxRestoreExtractedBytes = int64(4 << 30)
)

// ValidateRestoreEntries checks the ZIP directory without extracting file contents.
func ValidateRestoreEntries(files []*zip.File) error {
	if len(files) > maxRestoreZipEntries {
		return fmt.Errorf("迁移压缩包文件数量超过 %d 个限制", maxRestoreZipEntries)
	}
	var declaredSize int64
	for _, file := range files {
		if file.FileInfo().Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("迁移压缩包包含不允许的符号链接: %s", file.Name)
		}
		if file.UncompressedSize64 > uint64(MaxRestoreFileBytes) {
			return fmt.Errorf("迁移压缩包文件超过 %d 字节限制: %s", MaxRestoreFileBytes, file.Name)
		}
		if file.UncompressedSize64 > uint64(MaxRestoreExtractedBytes-declaredSize) {
			return fmt.Errorf("迁移压缩包解压后超过 %d 字节限制", MaxRestoreExtractedBytes)
		}
		declaredSize += int64(file.UncompressedSize64)
	}
	return nil
}

type archiveSizeWriter struct {
	Writer io.Writer
	Max    int64
	Size   int64
}

func (writer *archiveSizeWriter) Write(data []byte) (int, error) {
	if writer.Size+int64(len(data)) > writer.Max {
		return 0, fmt.Errorf("备份压缩包超过 %d 字节限制", writer.Max)
	}
	written, err := writer.Writer.Write(data)
	writer.Size += int64(written)
	return written, err
}

func writeArchive(ctx context.Context, dst io.Writer, folders []archiveFolder, snapshot *sqliteArchiveSnapshot) error {
	zipWriter := zip.NewWriter(dst)
	closed := false
	defer func() {
		if !closed {
			_ = zipWriter.Close()
		}
	}()

	for _, folder := range folders {
		if err := addFolder(ctx, zipWriter, folder, snapshot); err != nil {
			return err
		}
	}
	if snapshot != nil {
		if err := snapshot.write(ctx, zipWriter); err != nil {
			return err
		}
	}
	if err := zipWriter.Close(); err != nil {
		return fmt.Errorf("关闭 ZIP 写入器失败: %w", err)
	}
	closed = true
	return nil
}

func addFolder(ctx context.Context, zipWriter *zip.Writer, folder archiveFolder, snapshot *sqliteArchiveSnapshot) error {
	var backupRelative string
	if folder.zipName == "db" {
		dbDir, err := filepath.Abs(folder.sourcePath)
		if err != nil {
			return err
		}
		backupDir, err := filepath.Abs(config.GetBackupPath())
		if err != nil {
			return err
		}
		if relative, err := filepath.Rel(dbDir, backupDir); err == nil && relative != "." && filepath.IsLocal(relative) {
			backupRelative = relative
		}
	}
	return filepath.Walk(folder.sourcePath, func(filePath string, info os.FileInfo, walkErr error) error {
		if walkErr != nil {
			return fmt.Errorf("读取备份目录 %s 失败: %w", folder.zipName, walkErr)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}

		relPath, err := filepath.Rel(folder.sourcePath, filePath)
		if err != nil {
			return err
		}
		// Exclude the configured backup directory and legacy db/backups from new archives.
		if folder.zipName == "db" && (relPath == localBackupDir || relPath == backupRelative) && info.IsDir() {
			return filepath.SkipDir
		}
		if folder.zipName == "db" && snapshot != nil && snapshot.replaces(relPath) {
			if info.IsDir() {
				return fmt.Errorf("SQLite 备份文件路径与数据目录冲突: %s", relPath)
			}
			return nil
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("备份目录包含不允许的符号链接: %s", filePath)
		}
		if !info.IsDir() && info.Name() == "GeoLite2-City.mmdb" {
			return nil
		}
		header, err := zip.FileInfoHeader(info)
		if err != nil {
			return err
		}
		if relPath == "." {
			header.Name = folder.zipName
		} else {
			header.Name = filepath.ToSlash(filepath.Join(folder.zipName, relPath))
		}
		if info.IsDir() {
			header.Name += "/"
		} else {
			header.Method = zip.Deflate
		}
		writer, err := zipWriter.CreateHeader(header)
		if err != nil {
			return err
		}
		if info.IsDir() {
			return nil
		}

		return copyArchiveFile(writer, filePath)
	})
}

func copyArchiveFile(writer io.Writer, filePath string) error {
	file, err := os.Open(filePath)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(writer, file)
	closeErr := file.Close()
	if copyErr != nil {
		return copyErr
	}
	return closeErr
}
