package backup

import (
	"archive/zip"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"sublink/config"
	"sublink/database"
)

const (
	MaxBackupArchiveBytes   = int64(1 << 30)
	backupArchivePrefix     = "sublink-pro-backup-"
	backupArchiveTimeLayout = "20060102-150405.000000000"
	// DatabaseBackupMarker records the database export path relative to db/.
	DatabaseBackupMarker = ".sublink-backup-db"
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

type archiveSnapshot struct {
	path           string // private temporary database export
	relative       string // archive path under db/
	sqliteRelative string // live or stale SQLite database to exclude with its sidecars
}

func (snapshot *archiveSnapshot) replaces(relative string) bool {
	if relative == DatabaseBackupMarker || relative == snapshot.relative {
		return true
	}
	for _, suffix := range []string{"", "-wal", "-shm", "-journal"} {
		if relative == snapshot.sqliteRelative+suffix {
			return true
		}
	}
	return false
}

func (snapshot *archiveSnapshot) write(ctx context.Context, writer *zip.Writer) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	info, err := os.Stat(snapshot.path)
	if err != nil {
		return err
	}
	header, err := zip.FileInfoHeader(info)
	if err != nil {
		return err
	}
	header.Name = "db/" + filepath.ToSlash(snapshot.relative)
	header.Method = zip.Deflate
	header.SetMode(0o600)
	entry, err := writer.CreateHeader(header)
	if err != nil {
		return err
	}
	if err := copyArchiveFile(entry, snapshot.path); err != nil {
		return err
	}
	marker, err := writer.Create("db/" + DatabaseBackupMarker)
	if err != nil {
		return err
	}
	_, err = io.WriteString(marker, filepath.ToSlash(snapshot.relative))
	return err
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

	dir, err := os.MkdirTemp("", "sublink-snapshot-*")
	if err != nil {
		cleanup()
		return Archive{}, err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	var snapshot *archiveSnapshot
	switch {
	case database.DB == nil:
		err = fmt.Errorf("数据库未初始化，无法备份")
	case database.IsSQLite():
		snapshot, err = createSQLiteArchiveSnapshot(ctx, folders[0].sourcePath, dir)
	case database.IsMySQL(), database.IsPostgres():
		snapshot, err = createServerSnapshot(ctx, dir)
		checkRestoreLimits = true
	default:
		err = fmt.Errorf("不支持的备份数据库类型")
	}
	if err != nil {
		cleanup()
		return Archive{}, err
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

func writeArchive(ctx context.Context, dst io.Writer, folders []archiveFolder, snapshot *archiveSnapshot) error {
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

func addFolder(ctx context.Context, zipWriter *zip.Writer, folder archiveFolder, snapshot *archiveSnapshot) error {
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
				return fmt.Errorf("数据库备份文件路径与数据目录冲突: %s", relPath)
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

type archiveContextReader struct {
	ctx context.Context
	io.Reader
}

func (r archiveContextReader) Read(buffer []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.Reader.Read(buffer)
}
