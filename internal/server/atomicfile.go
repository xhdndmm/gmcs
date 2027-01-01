//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// writeAtomicFile 把 data 写入 path：临时文件 -> fsync -> rename -> fsync 目录。
// rename 只保证名字替换的原子性；若临时数据未落盘就崩溃，可能出现“文件存在但
// 内容为空/损坏”。白名单、封禁、管理员和玩家数据都必须走这里。
func writeAtomicFile(path string, data []byte, perm os.FileMode) error {
	if path == "" || strings.ContainsRune(path, 0) || strings.HasSuffix(path, string(os.PathSeparator)) {
		return fmt.Errorf("原子写入路径无效：%q", path)
	}
	clean := filepath.Clean(path)
	if clean == "." || clean == ".." {
		return fmt.Errorf("原子写入路径无效：%q", path)
	}
	if info, err := os.Lstat(clean); err == nil {
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("拒绝覆盖符号链接：%s", clean)
		}
		if info.IsDir() {
			return fmt.Errorf("拒绝覆盖目录：%s", clean)
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	perm &= 0o777
	dir := filepath.Dir(clean)
	if dir != "." && dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	path = clean
	temp, err := os.CreateTemp(dir, "."+filepath.Base(path)+".tmp-*")
	if err != nil {
		return err
	}
	tempName := temp.Name()
	cleanup := func() {
		_ = temp.Close()
		_ = os.Remove(tempName)
	}
	if err := temp.Chmod(perm); err != nil {
		cleanup()
		return err
	}
	if _, err := temp.Write(data); err != nil {
		cleanup()
		return err
	}
	if err := temp.Sync(); err != nil {
		cleanup()
		return err
	}
	if err := temp.Close(); err != nil {
		_ = os.Remove(tempName)
		return err
	}
	if err := os.Rename(tempName, path); err != nil {
		_ = os.Remove(tempName)
		return err
	}
	// 目录 fsync 在不支持该操作的平台（如部分 Windows 文件系统）失败时
	// 不把已经成功的 rename 报告为失败；文件本身的 Sync 已完成。
	if directory, err := os.Open(dir); err == nil {
		_ = directory.Sync()
		_ = directory.Close()
	}
	return nil
}
