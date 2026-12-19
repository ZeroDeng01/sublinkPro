package services

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"sublink/cache"
	"sublink/models"
	"sublink/utils"

	"gorm.io/gorm"
)

const templateStagingPrefix = ".sublink-template-"

var (
	ErrInvalidTemplateName = errors.New("模板文件名或类型无效")
	ErrTemplateExists      = errors.New("模板文件已存在")
	ErrTemplateInUse       = errors.New("模板正在被订阅使用")
	templateFilesMu        sync.RWMutex
)

type TemplateRuleSettings struct {
	Source           string
	UseProxy         bool
	ProxyLink        string
	EnableIncludeAll bool
}

// TemplateFilePath accepts only direct, regular files in the template directory.
func TemplateFilePath(dir, name string) (string, error) {
	if name == "" || name == "." || name == ".." || len(name) > 191 ||
		strings.ContainsAny(name, "/\\\x00") || strings.HasPrefix(name, templateStagingPrefix) ||
		!filepath.IsLocal(name) {
		return "", ErrInvalidTemplateName
	}
	path := filepath.Join(dir, name)
	info, err := os.Lstat(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return "", err
	}
	if info != nil && !info.Mode().IsRegular() {
		return "", ErrInvalidTemplateName
	}
	return path, nil
}

func ListTemplateFiles(dir string) ([]string, error) {
	templateFilesMu.RLock()
	defer templateFilesMu.RUnlock()
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	items := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.Type().IsRegular() && !strings.HasPrefix(entry.Name(), templateStagingPrefix) {
			items = append(items, entry.Name())
		}
	}
	return items, nil
}

func ReadTemplateFile(dir, name string, maxBytes int64) (string, error) {
	templateFilesMu.RLock()
	defer templateFilesMu.RUnlock()
	if _, err := TemplateFilePath(dir, name); err != nil {
		return "", err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return "", err
	}
	defer func() { _ = root.Close() }()
	file, err := root.Open(name)
	if err != nil {
		return "", err
	}
	defer func() { _ = file.Close() }()
	content, err := io.ReadAll(io.LimitReader(file, maxBytes+1))
	if err != nil {
		return "", err
	}
	if int64(len(content)) > maxBytes {
		return "", errors.New("模板文件超过大小限制")
	}
	return string(content), nil
}

// SaveTemplateFile updates the file and metadata while preserving saved rule settings if omitted.
func SaveTemplateFile(dir, oldName, name, content, category string, rules *TemplateRuleSettings) error {
	templateFilesMu.Lock()
	defer templateFilesMu.Unlock()
	if category == "" {
		category = "clash"
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	target, err := TemplateFilePath(dir, name)
	if err != nil {
		return err
	}
	if oldName != name {
		if _, err := os.Lstat(target); err == nil {
			return ErrTemplateExists
		} else if !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}

	next, err := os.CreateTemp(dir, templateStagingPrefix)
	if err != nil {
		return err
	}
	defer removeTemplateStagingFile(next.Name())
	_, writeErr := next.WriteString(content)
	if err := errors.Join(writeErr, next.Close()); err != nil {
		return err
	}

	var metadata models.Template
	var original, originalBackup string
	if oldName != "" {
		original, err = TemplateFilePath(dir, oldName)
		if err != nil {
			return err
		}
		if err := metadata.FindByName(oldName); err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		originalBackup, err = stageTemplateFile(dir, original)
		if err != nil {
			return err
		}
	}
	if err := os.Rename(next.Name(), target); err != nil {
		if originalBackup != "" {
			return errors.Join(err, os.Rename(originalBackup, original))
		}
		return err
	}

	metadata.Name, metadata.Category = name, category
	if rules != nil {
		metadata.RuleSource, metadata.UseProxy = rules.Source, rules.UseProxy
		metadata.ProxyLink, metadata.EnableIncludeAll = rules.ProxyLink, rules.EnableIncludeAll
	}
	if metadata.ID == 0 {
		err = metadata.Add()
	} else {
		err = metadata.Update()
	}
	if err != nil {
		if original == target {
			return errors.Join(err, os.Rename(originalBackup, original))
		}
		removeErr := os.Remove(target)
		if originalBackup != "" {
			return errors.Join(err, removeErr, os.Rename(originalBackup, original))
		}
		return errors.Join(err, removeErr)
	}
	if originalBackup != "" {
		removeTemplateStagingFile(originalBackup)
		cache.InvalidateTemplateContent(oldName)
	}
	cache.SetTemplateContent(name, content)
	return nil
}

func DeleteTemplateFile(dir, name string, rejectInUse bool) error {
	templateFilesMu.Lock()
	defer templateFilesMu.Unlock()
	path, err := TemplateFilePath(dir, name)
	if err != nil {
		return err
	}
	if rejectInUse {
		items, err := GetTemplateUsageSubscriptions(name)
		if err != nil {
			return err
		}
		if len(items) > 0 {
			return ErrTemplateInUse
		}
	}
	var metadata models.Template
	if err := metadata.FindByName(name); err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}
	staged, err := stageTemplateFile(dir, path)
	if err != nil {
		return err
	}
	if metadata.ID != 0 {
		if err := metadata.Delete(); err != nil {
			return errors.Join(err, os.Rename(staged, path))
		}
	}
	removeTemplateStagingFile(staged)
	cache.InvalidateTemplateContent(name)
	return nil
}

func stageTemplateFile(dir, path string) (string, error) {
	staged, err := os.CreateTemp(dir, templateStagingPrefix)
	if err != nil {
		return "", err
	}
	if err := staged.Close(); err != nil {
		removeTemplateStagingFile(staged.Name())
		return "", err
	}
	if err := os.Rename(path, staged.Name()); err != nil {
		removeTemplateStagingFile(staged.Name())
		return "", err
	}
	return staged.Name(), nil
}

func removeTemplateStagingFile(path string) {
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		utils.Warn("清理模板临时文件失败: %v", err)
	}
}
