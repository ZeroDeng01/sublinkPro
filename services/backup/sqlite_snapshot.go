package backup

import (
	"archive/zip"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"sublink/database"
)

type sqliteArchiveSnapshot struct {
	path     string // private temporary SQLite file
	relative string // archive path under db/
}

// Read SQLite's actual main database path, not a reconstructed DSN. VACUUM INTO
// produces a standalone snapshot including committed WAL data without copying live files.
func createSQLiteArchiveSnapshot(ctx context.Context, dbRoot string) (*sqliteArchiveSnapshot, error) {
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
	if relative == SQLiteBackupMarker {
		return nil, errors.New("SQLite 主数据库路径与保留的备份标记冲突")
	}

	dir, err := os.MkdirTemp("", "sublink-sqlite-snapshot-*")
	if err != nil {
		return nil, err
	}
	path := filepath.Join(dir, "snapshot.db")
	if _, err := conn.ExecContext(ctx, "VACUUM INTO ?", path); err != nil {
		_ = os.RemoveAll(dir)
		return nil, fmt.Errorf("创建 SQLite 一致性快照失败: %w", err)
	}
	return &sqliteArchiveSnapshot{path: path, relative: relative}, nil
}

func (snapshot *sqliteArchiveSnapshot) replaces(relative string) bool {
	if relative == SQLiteBackupMarker || relative == snapshot.relative {
		return true
	}
	for _, suffix := range []string{"-wal", "-shm", "-journal"} {
		if relative == snapshot.relative+suffix {
			return true
		}
	}
	return false
}

func (snapshot *sqliteArchiveSnapshot) write(ctx context.Context, writer *zip.Writer) error {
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
	marker, err := writer.Create("db/" + SQLiteBackupMarker)
	if err != nil {
		return err
	}
	_, err = io.WriteString(marker, filepath.ToSlash(snapshot.relative))
	return err
}
