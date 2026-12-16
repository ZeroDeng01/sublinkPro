package backup

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"

	"sublink/database"
)

// Read SQLite's actual main database path, not a reconstructed DSN. VACUUM INTO
// produces a standalone snapshot including committed WAL data without copying live files.
func createSQLiteArchiveSnapshot(ctx context.Context, dbRoot, dir string) (*archiveSnapshot, error) {
	db, err := database.DB.DB()
	if err != nil {
		return nil, err
	}
	conn, err := db.Conn(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = conn.Close() }()

	rows, err := conn.QueryContext(ctx, "PRAGMA database_list")
	if err != nil {
		return nil, err
	}
	var mainPath string
	foundMain := false
	for rows.Next() {
		var seq int
		var name, file string
		if err := rows.Scan(&seq, &name, &file); err != nil {
			_ = rows.Close()
			return nil, err
		}
		if name == "main" {
			mainPath = file
			foundMain = true
		}
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	if !foundMain {
		return nil, errors.New("未找到 SQLite 主数据库")
	}

	relative := "sublink.db"
	if mainPath != "" {
		// Resolve symlinked ancestors (for example /var on macOS) before
		// comparing with the main path that SQLite reports.
		root, err := filepath.EvalSymlinks(dbRoot)
		if err != nil {
			return nil, err
		}
		root, err = filepath.Abs(root)
		if err != nil {
			return nil, err
		}
		mainPath, err = filepath.EvalSymlinks(mainPath)
		if err != nil {
			return nil, err
		}
		rel, err := filepath.Rel(root, mainPath)
		if err == nil && filepath.IsLocal(rel) && rel != "." {
			relative = rel
		}
	}
	if relative == DatabaseBackupMarker {
		return nil, errors.New("SQLite 主数据库路径与保留的备份标记冲突")
	}

	path := filepath.Join(dir, "snapshot.db")
	if _, err := conn.ExecContext(ctx, "VACUUM INTO ?", path); err != nil {
		return nil, fmt.Errorf("创建 SQLite 一致性快照失败: %w", err)
	}
	return &archiveSnapshot{path: path, relative: relative, sqliteRelative: relative}, nil
}
