//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

const snapshotManifestName = "snapshot_manifest.json"

var r1809SnapshotCopyBufPool = sync.Pool{
	New: func() any {
		return new([64 * 1024]byte)
	},
}

// WorldSnapshotInfo 描述一次增量世界快照的元数据。
type WorldSnapshotInfo struct {
	ID              string    `json:"id"`
	CreatedAt       time.Time `json:"created_at"`
	Files           int       `json:"files"`
	HardlinkedFiles int       `json:"hardlinked_files"`
	CopiedFiles     int       `json:"copied_files"`
	TotalBytes      int64     `json:"total_bytes"`
}

func (s *Server) snapshotRootDir() string {
	dir := s.config.SnapshotDir
	if dir == "" {
		dir = "snapshots"
	}
	if filepath.IsAbs(dir) {
		return dir
	}
	if s.config.WorldDir != "" {
		return filepath.Join(filepath.Dir(s.config.WorldDir), dir)
	}
	return dir
}

// CreateWorldSnapshot 创建一次增量世界快照：
// 先将内存脏数据刷盘，再与最新已有快照对比文件大小与修改时间，未变化文件优先通过
// 硬链接复用磁盘空间（跨文件系统时自动退化为复制），最后原子重命名并按保留策略清理旧快照。
func isSafeSnapshotID(id string) bool {
	if id == "" || id == "." || id == ".." || strings.ContainsAny(id, `/\`) {
		return false
	}
	return filepath.Clean(id) == id
}

func (s *Server) CreateWorldSnapshot() (WorldSnapshotInfo, error) {
	s.snapshotMu.Lock()
	defer s.snapshotMu.Unlock()
	if s.config.WorldDir == "" {
		return WorldSnapshotInfo{}, fmt.Errorf("world_dir 未配置，无法创建快照")
	}
	s.flushWorldsForSnapshot()

	root := s.snapshotRootDir()
	if err := os.MkdirAll(root, 0o755); err != nil {
		return WorldSnapshotInfo{}, fmt.Errorf("创建快照目录失败：%w", err)
	}
	prevDir := ""
	if existing, err := s.ListWorldSnapshots(); err == nil && len(existing) > 0 {
		prevDir = filepath.Join(root, existing[0].ID)
	}

	now := time.Now().UTC()
	id := now.Format("20060102T150405.000000000Z")
	finalDir := filepath.Join(root, id)
	tmpDir := finalDir + ".tmp"
	_ = os.RemoveAll(tmpDir)
	if err := os.MkdirAll(tmpDir, 0o755); err != nil {
		return WorldSnapshotInfo{}, fmt.Errorf("创建临时快照目录失败：%w", err)
	}
	cleanupTmp := true
	defer func() {
		if cleanupTmp {
			_ = os.RemoveAll(tmpDir)
		}
	}()

	info := WorldSnapshotInfo{
		ID:        id,
		CreatedAt: now,
	}
	absRoot, _ := filepath.Abs(root)
	copyBuf := r1809SnapshotCopyBufPool.Get().(*[64 * 1024]byte)
	defer r1809SnapshotCopyBufPool.Put(copyBuf)
	lastDir := tmpDir
	err := filepath.WalkDir(s.config.WorldDir, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			if absPath, absErr := filepath.Abs(path); absErr == nil && absPath == absRoot {
				return filepath.SkipDir
			}
		}
		rel, err := filepath.Rel(s.config.WorldDir, path)
		if err != nil || rel == "." {
			return err
		}
		dstPath := filepath.Join(tmpDir, rel)
		if d.IsDir() {
			if err := os.MkdirAll(dstPath, 0o755); err != nil {
				return err
			}
			lastDir = dstPath
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		fi, err := d.Info()
		if err != nil {
			return err
		}
		dstDir := filepath.Dir(dstPath)
		if dstDir != lastDir {
			if err := os.MkdirAll(dstDir, 0o755); err != nil {
				return err
			}
			lastDir = dstDir
		}
		linked := false
		if prevDir != "" {
			prevPath := filepath.Join(prevDir, rel)
			if pfi, statErr := os.Lstat(prevPath); statErr == nil && pfi.Mode().IsRegular() &&
				pfi.Size() == fi.Size() && pfi.ModTime().Equal(fi.ModTime()) {
				if linkErr := os.Link(prevPath, dstPath); linkErr == nil {
					linked = true
					info.HardlinkedFiles++
				}
			}
		}
		if !linked {
			if err := copyFilePreserveModTimeBuf(path, dstPath, fi.ModTime(), copyBuf[:]); err != nil {
				return err
			}
			info.CopiedFiles++
		}
		info.Files++
		info.TotalBytes += fi.Size()
		return nil
	})
	if err != nil {
		return WorldSnapshotInfo{}, fmt.Errorf("写入世界快照失败：%w", err)
	}

	manifestRaw, err := json.MarshalIndent(info, "", "  ")
	if err != nil {
		return WorldSnapshotInfo{}, err
	}
	if err := os.WriteFile(filepath.Join(tmpDir, snapshotManifestName), manifestRaw, 0o644); err != nil {
		return WorldSnapshotInfo{}, err
	}
	if err := os.Rename(tmpDir, finalDir); err != nil {
		return WorldSnapshotInfo{}, fmt.Errorf("原子提交快照目录失败：%w", err)
	}
	cleanupTmp = false

	if keep := s.config.SnapshotKeepCount; keep > 0 {
		s.pruneOldSnapshots(root, keep)
	}
	return info, nil
}

// ListWorldSnapshots 返回当前快照目录中的所有完整快照（按创建时间倒序）。
func (s *Server) ListWorldSnapshots() ([]WorldSnapshotInfo, error) {
	root := s.snapshotRootDir()
	entries, err := os.ReadDir(root)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	out := make([]WorldSnapshotInfo, 0, len(entries))
	for _, entry := range entries {
		name := entry.Name()
		if !entry.IsDir() || strings.HasSuffix(name, ".tmp") || !isSafeSnapshotID(name) {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(root, name, snapshotManifestName))
		if err != nil {
			continue
		}
		var info WorldSnapshotInfo
		if json.Unmarshal(raw, &info) != nil || !isSafeSnapshotID(info.ID) || info.ID != name {
			continue
		}
		out = append(out, info)
	}
	slices.SortFunc(out, func(a, b WorldSnapshotInfo) int {
		if !a.CreatedAt.Equal(b.CreatedAt) {
			if a.CreatedAt.After(b.CreatedAt) {
				return -1
			}
			return 1
		}
		return cmp.Compare(b.ID, a.ID)
	})
	return out, nil
}

// RestoreWorldSnapshot 将指定快照 ID 的内容回滚覆盖到当前世界目录。
func (s *Server) RestoreWorldSnapshot(id string) error {
	s.snapshotMu.Lock()
	defer s.snapshotMu.Unlock()
	if s.config.WorldDir == "" {
		return fmt.Errorf("world_dir 未配置，无法回滚快照")
	}
	if !isSafeSnapshotID(id) {
		return fmt.Errorf("非法的快照 ID：%q", id)
	}
	s.flushWorldsForSnapshot()
	snapDir := filepath.Join(s.snapshotRootDir(), id)
	if dfi, err := os.Lstat(snapDir); err != nil || !dfi.IsDir() {
		return fmt.Errorf("快照 %q 不存在或不是常规目录", id)
	}
	if mfi, err := os.Lstat(filepath.Join(snapDir, snapshotManifestName)); err != nil || !mfi.Mode().IsRegular() {
		return fmt.Errorf("快照 %q 清单缺失或不是常规文件", id)
	}
	copyBuf := r1809SnapshotCopyBufPool.Get().(*[64 * 1024]byte)
	defer r1809SnapshotCopyBufPool.Put(copyBuf)
	lastDir := ""
	return filepath.WalkDir(snapDir, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, err := filepath.Rel(snapDir, path)
		if err != nil || rel == "." || rel == snapshotManifestName {
			return err
		}
		dst := filepath.Join(s.config.WorldDir, rel)
		if d.IsDir() {
			if err := os.MkdirAll(dst, 0o755); err != nil {
				return err
			}
			lastDir = dst
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		fi, err := d.Info()
		if err != nil {
			return err
		}
		dstDir := filepath.Dir(dst)
		if dstDir != lastDir {
			if err := os.MkdirAll(dstDir, 0o755); err != nil {
				return err
			}
			lastDir = dstDir
		}
		tmp := dst + ".restore.tmp"
		if err := copyFilePreserveModTimeBuf(path, tmp, fi.ModTime(), copyBuf[:]); err != nil {
			_ = os.Remove(tmp)
			return err
		}
		return os.Rename(tmp, dst)
	})
}

func (s *Server) flushWorldsForSnapshot() {
	type flushableWorld interface {
		WaitAsyncSave()
		Flush() error
	}
	s.worldMu.RLock()
	worlds := make([]flushableWorld, 0, len(s.worlds))
	for _, w := range s.worlds {
		if w != nil {
			worlds = append(worlds, w)
		}
	}
	s.worldMu.RUnlock()
	for _, w := range worlds {
		w.WaitAsyncSave()
		if err := w.Flush(); err != nil {
			slog.Warn("快照前刷新区块脏数据失败", "error", err)
		}
	}
}

func (s *Server) pruneOldSnapshots(root string, keep int) {
	snaps, err := s.ListWorldSnapshots()
	if err != nil || len(snaps) <= keep {
		return
	}
	for _, old := range snaps[keep:] {
		if !isSafeSnapshotID(old.ID) {
			continue
		}
		_ = os.RemoveAll(filepath.Join(root, old.ID))
	}
}

func copyFilePreserveModTime(src, dst string, modTime time.Time) error {
	buf := r1809SnapshotCopyBufPool.Get().(*[64 * 1024]byte)
	defer r1809SnapshotCopyBufPool.Put(buf)
	return copyFilePreserveModTimeBuf(src, dst, modTime, buf[:])
}

func copyFilePreserveModTimeBuf(src, dst string, modTime time.Time, buf []byte) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	if _, err := io.CopyBuffer(out, in, buf); err != nil {
		_ = out.Close()
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	_ = os.Chtimes(dst, modTime, modTime)
	return nil
}

func (s *Server) snapshotLoop(ctx context.Context) {
	interval := time.Duration(s.config.SnapshotIntervalSeconds) * time.Second
	if interval <= 0 {
		interval = time.Hour
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			info, err := s.CreateWorldSnapshot()
			if err != nil {
				slog.Error("定时世界快照失败", "error", err)
				continue
			}
			slog.Info("定时世界快照已完成",
				"id", info.ID, "files", info.Files,
				"hardlinked", info.HardlinkedFiles, "copied", info.CopiedFiles)
		}
	}
}
