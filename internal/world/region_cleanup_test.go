//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package world

import "testing"

// cleanupRegionCache 释放区域文件句柄缓存，避免 Windows 上 t.TempDir 清理
// 被仍打开的 .mca 句柄阻塞。仅用于直接调用 LoadChunk/SavePayloads、
// 没有 World.Close 的存储测试。
func cleanupRegionCache(t *testing.T) {
	t.Helper()
	t.Cleanup(ReleaseRegionHandles)
}
