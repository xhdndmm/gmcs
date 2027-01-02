//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
)

const (
	saveBackupSuffix      = ".bak"
	maxJSONBackupFileSize = 64 << 20
)

func readRegularFileBounded(path string, maxBytes int64) ([]byte, error) {
	if path == "" {
		return nil, fmt.Errorf("文件路径不能为空")
	}
	if maxBytes < 0 {
		return nil, fmt.Errorf("文件大小上限无效 (%d): %s", maxBytes, path)
	}
	f, err := openReadNoFollow(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("拒绝读取非普通文件 %s", path)
	}
	size := info.Size()
	if size > maxBytes {
		return nil, fmt.Errorf("文件过大 (%d > %d): %s", size, maxBytes, path)
	}
	if size > 0 {
		buf := make([]byte, 0, size+1)
		for {
			if int64(len(buf)) == maxBytes+1 {
				return nil, fmt.Errorf("文件过大 (> %d): %s", maxBytes, path)
			}
			if len(buf) == cap(buf) {
				nextCap := int64(cap(buf)) * 2
				if nextCap > maxBytes+1 {
					nextCap = maxBytes + 1
				}
				next := make([]byte, len(buf), nextCap)
				copy(next, buf)
				buf = next
			}
			n, readErr := f.Read(buf[len(buf):cap(buf)])
			buf = buf[:len(buf)+n]
			if readErr == io.EOF {
				if int64(len(buf)) > maxBytes {
					return nil, fmt.Errorf("文件过大 (> %d): %s", maxBytes, path)
				}
				return buf, nil
			}
			if readErr != nil {
				return nil, readErr
			}
		}
	}
	data, err := io.ReadAll(io.LimitReader(f, maxBytes+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > maxBytes {
		return nil, fmt.Errorf("文件过大 (> %d): %s", maxBytes, path)
	}
	return data, nil
}

// writeAtomicFileWithBackup 在原子写入正式文件后同步写入 .bak 备份。正式
// 文件损坏（例如外部截断/位翻转或未走原子路径的旧版本遗留）时，加载会
// 回退到最近一次成功保存的备份并修复正式文件；没有备份时保持原错误。
func writeAtomicFileWithBackup(path string, data []byte, perm os.FileMode) error {
	if path == "" {
		return fmt.Errorf("文件路径不能为空")
	}
	if err := writeAtomicFile(path, data, perm); err != nil {
		return err
	}
	return writeAtomicFile(path+saveBackupSuffix, data, perm)
}

// loadJSONWithBackup 读取并解析 path。正式文件解析失败时尝试 .bak；备份
// 有效则把备份内容原子写回正式文件并记录警告，返回 usedBackup=true。
// 备份不存在或同样损坏时返回正式文件的原始错误，不修改磁盘。
func loadJSONWithBackup(path string, target any) (bool, error) {
	if path == "" {
		return false, fmt.Errorf("文件路径不能为空")
	}
	if target == nil {
		return false, fmt.Errorf("读取 %s：目标对象不能为空", path)
	}
	content, err := readRegularFileBounded(path, maxJSONBackupFileSize)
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
	backupContent, backupReadErr := readRegularFileBounded(backupPath, maxJSONBackupFileSize)
	if backupReadErr != nil {
		return false, err
	}
	if backupParseErr := json.Unmarshal(backupContent, target); backupParseErr != nil {
		return false, err
	}
	restorePerm := os.FileMode(0o644)
	if info, statErr := os.Lstat(backupPath); statErr == nil && info.Mode().IsRegular() {
		if perm := info.Mode().Perm() & 0o666; perm != 0 {
			restorePerm = perm
		}
	}
	slog.Warn("正式存档损坏，已从备份恢复", "path", path, "backup", backupPath)
	if restoreErr := writeAtomicFile(path, backupContent, restorePerm); restoreErr != nil {
		slog.Warn("从备份恢复正式存档失败", "path", path, "error", restoreErr)
	}
	return true, nil
}
