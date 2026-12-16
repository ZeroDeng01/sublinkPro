package backup

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"sublink/database"
	"sublink/models"
	"sublink/services/backup/internal/sqldump"
)

// ServerDumpDialect identifies a server database export by its archive filename.
func ServerDumpDialect(name string) (string, bool) {
	switch name {
	case sqldump.MySQLFile:
		return database.DialectMySQL, true
	case sqldump.PostgresFile:
		return database.DialectPostgres, true
	default:
		return "", false
	}
}

func createServerSnapshot(ctx context.Context, dir string) (*archiveSnapshot, error) {
	name := sqldump.MySQLFile
	if database.IsPostgres() {
		name = sqldump.PostgresFile
	}
	path := filepath.Join(dir, name)
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return nil, err
	}
	limited := &archiveSizeWriter{Writer: file, Max: MaxRestoreFileBytes}
	err = sqldump.Write(ctx, limited, database.DB, database.Dialect, models.SnapshotModels())
	closeErr := file.Close()
	if err != nil {
		return nil, fmt.Errorf("导出数据库 SQL 失败: %w", err)
	}
	if closeErr != nil {
		return nil, closeErr
	}
	return &archiveSnapshot{path: path, relative: name, sqliteRelative: "sublink.db"}, nil
}

// MaterializeServerDump prepares a source for the existing migration pipeline.
func MaterializeServerDump(ctx context.Context, dumpPath, sourcePath, dialect string) error {
	return sqldump.Materialize(ctx, dumpPath, sourcePath, dialect, models.SnapshotModels())
}
