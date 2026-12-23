//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
)

const saveBackupSuffix = ".bak"

// writeAtomicFileWithBackup 在原子写入正式文件后同步写入 .bak 备份。正式
// 文件损坏（例如外部截断/位翻转或未走原子路径的旧版本遗留）时，加载会
// 回退到最近一次成功保存的备份并修复正式文件；没有备份时保持原错误。
func writeAtomicFileWithBackup(path string, data []byte, perm os.FileMode) error {
	if err := writeAtomicFile(path, data, perm); err != nil {
		return err
	}
	return writeAtomicFile(path+saveBackupSuffix, data, perm)
}

// loadJSONWithBackup 读取并解析 path。正式文件解析失败时尝试 .bak；备份
// 有效则把备份内容原子写回正式文件并记录警告，返回 usedBackup=true。
// 备份不存在或同样损坏时返回正式文件的原始错误，不修改磁盘。
func loadJSONWithBackup(path string, target any) (bool, error) {
	content, err := os.ReadFile(path)
	if err == nil {
		if parseErr := json.Unmarshal(content, target); parseErr == nil {
			return false, nil
		} else {
			err = fmt.Errorf("解析 %s：%w", path, parseErr)
		}
	} else if errors.Is(err, os.ErrNotExist) {
		err = fmt.Errorf("读取 %s：%w", path, err)
	} else {
		return false, fmt.Errorf("读取 %s：%w", path, err)
	}
	backupPath := path + saveBackupSuffix
	backupContent, backupReadErr := os.ReadFile(backupPath)
	if backupReadErr != nil {
		return false, err
	}
	if backupParseErr := json.Unmarshal(backupContent, target); backupParseErr != nil {
		return false, err
	}
	slog.Warn("正式存档损坏，已从备份恢复", "path", path, "backup", backupPath)
	if restoreErr := writeAtomicFile(path, backupContent, 0o644); restoreErr != nil {
		slog.Warn("从备份恢复正式存档失败", "path", path, "error", restoreErr)
	}
	return true, nil
}
