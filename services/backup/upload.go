package backup

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sort"
	"sync"
)

var webdavBackupMu sync.Mutex

// CreateAndUpload builds a system backup archive and uploads it to the configured WebDAV target.
// The caller owns no temporary files; the local archive is removed after upload.
func CreateAndUpload(ctx context.Context, cfg Config) (RemoteFile, error) {
	if !webdavBackupMu.TryLock() {
		return RemoteFile{}, errors.New("WebDAV 备份正在运行")
	}
	defer webdavBackupMu.Unlock()
	client, err := NewClient(cfg)
	if err != nil {
		return RemoteFile{}, err
	}
	archive, err := createArchiveFile(ctx, true)
	if err != nil {
		return RemoteFile{}, err
	}
	defer func() { _ = os.Remove(archive.Path) }()
	return client.Upload(ctx, archive)
}

func sortBackupFiles(files []RemoteFile) {
	sort.Slice(files, func(i, j int) bool {
		if files[i].ModifiedAt.Equal(files[j].ModifiedAt) {
			return files[i].Name > files[j].Name
		}
		return files[i].ModifiedAt.After(files[j].ModifiedAt)
	})
}

// Decide the entire deletion set from the completed listing before issuing any DELETE.
func rotateRemoteBackups(ctx context.Context, files []RemoteFile, count int, uploadedName string, remove func(context.Context, string) error) error {
	if count == 0 {
		return nil
	}
	sortBackupFiles(files)
	seen := map[string]bool{}
	var expired []string
	uploadedKept := false
	for _, file := range files {
		if !isGeneratedBackupName(file.Name) || seen[file.Name] {
			continue
		}
		if file.ModifiedAt.IsZero() {
			return fmt.Errorf("无法确定备份 %s 的更新时间", file.Name)
		}
		seen[file.Name] = true
		if len(seen) <= count {
			uploadedKept = uploadedKept || file.Name == uploadedName
		} else {
			expired = append(expired, file.Name)
		}
	}
	// If the listing has not exposed the new object yet, do not discard existing backups.
	if !uploadedKept {
		return errors.New("新备份未出现在最新文件列表中")
	}
	for _, name := range expired {
		if err := remove(ctx, name); err != nil {
			return fmt.Errorf("清理 %s 失败: %w", name, err)
		}
	}
	return nil
}
