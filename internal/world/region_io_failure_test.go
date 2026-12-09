//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package world

import (
	"bytes"
	"encoding/binary"
	"os"
	"strings"
	"testing"
)

// 本文件用故障注入验证区域文件读写路径在磁盘不可用、区域文件只读、日志路径
// 被占用、负载超过扇区上限与负载损坏时的行为：必须返回可诊断错误、不 panic、
// 不静默成功，已提交的旧数据在故障排除后仍可读，恢复可写后可以继续保存。

// markerPayload 返回在 (1, WorldMinY+100, 1) 写入 marker 方块的区块负载；
// 用不同的 marker 区分同一区块的旧/新版本。
func markerPayload(t testing.TB, x, z int, marker uint16) []byte {
	t.Helper()
	chunk := NewChunk(x, z)
	chunk.SetBlockState(1, WorldMinY+100, 1, marker)
	return compressedPayload(t, chunk)
}

// requireMarker 断言区块能从磁盘读回，且 marker 方块正是期望版本。
func requireMarker(t *testing.T, dir string, x, z int, marker uint16) {
	t.Helper()
	loaded, err := LoadChunk(dir, x, z)
	if err != nil {
		t.Fatalf("读取区块 (%d,%d) 失败：%v", x, z, err)
	}
	if loaded == nil {
		t.Fatalf("区块 (%d,%d) 丢失", x, z)
	}
	if got := loaded.GetBlockState(1, WorldMinY+100, 1); got != marker {
		t.Fatalf("区块 (%d,%d) 的方块状态 = %d，期望 %d", x, z, got, marker)
	}
}

// slotBounds 返回槽位 0 在区域文件中的扇区偏移与 4 字节长度字段的值。
func slotBounds(t testing.TB, data []byte) (offset int, length int) {
	t.Helper()
	if len(data) < regionHeaderSize {
		t.Fatalf("区域文件长度 %d 小于头部", len(data))
	}
	entry := binary.BigEndian.Uint32(data[0:])
	if entry == 0 {
		t.Fatal("槽位 0 未分配")
	}
	offset = int(entry>>8) * sectorSize
	if offset+5 > len(data) {
		t.Fatalf("槽位 0 偏移 %d 越界（文件 %d 字节）", offset, len(data))
	}
	length = int(binary.BigEndian.Uint32(data[offset:]))
	if length < 6 || offset+length > len(data) {
		t.Fatalf("槽位 0 负载长度 %d 无效（偏移 %d，文件 %d 字节）", length, offset, len(data))
	}
	return offset, length
}

// TestRegionIOSaveFailureWorldDirUnavailable 覆盖世界目录整体不可用：
// 目录路径被普通文件占用时保存必须失败（不 panic、不静默成功），
// 故障排除后旧数据仍可读。
func TestRegionIOSaveFailureWorldDirUnavailable(t *testing.T) {
	dir := t.TempDir()
	cleanupRegionCache(t)
	if err := SavePayloads(dir, map[ChunkPos][]byte{{X: 0, Z: 0}: markerPayload(t, 0, 0, StoneBlock)}); err != nil {
		t.Fatal(err)
	}

	// 把世界目录改名，并在原路径放一个普通文件：任何在目录内创建/打开的
	// 操作都会失败。Windows 上打开的句柄会阻止目录改名，先释放句柄缓存。
	ReleaseRegionHandles()
	backup := dir + ".unavailable"
	if err := os.Rename(dir, backup); err != nil {
		t.Fatalf("改名世界目录失败：%v", err)
	}
	if err := os.WriteFile(dir, []byte("not a directory"), 0o644); err != nil {
		t.Fatalf("占用世界目录路径失败：%v", err)
	}
	t.Cleanup(func() {
		_ = os.Remove(dir)
		_ = os.Rename(backup, dir)
	})

	err := SavePayloads(dir, map[ChunkPos][]byte{{X: 0, Z: 0}: markerPayload(t, 0, 0, SandBlock)})
	if err == nil {
		t.Fatal("世界目录不可用时 SavePayloads 报告成功（静默丢档）")
	}
	if message := err.Error(); !strings.Contains(message, "r.0.0.mca") && !strings.Contains(message, dir) {
		t.Fatalf("错误信息无法定位故障路径：%v", err)
	}

	// 排除故障（删除占位文件、恢复目录）后旧数据必须完好可读。
	if err := os.Remove(dir); err != nil {
		t.Fatalf("删除占位文件失败：%v", err)
	}
	if err := os.Rename(backup, dir); err != nil {
		t.Fatalf("恢复世界目录失败：%v", err)
	}
	requireMarker(t, dir, 0, 0, StoneBlock)
}

// TestRegionIOSaveFailureReadOnlyRegionFile 覆盖区域文件只读（Windows 只读
// 属性 / Linux 非 root 的 EACCES）：保存必须失败；日志已落盘时恢复可写后
// LoadChunk 重放日志得到新版本，否则旧版本必须保持完整；两种情况都能继续保存。
func TestRegionIOSaveFailureReadOnlyRegionFile(t *testing.T) {
	dir := t.TempDir()
	cleanupRegionCache(t)
	if err := SavePayloads(dir, map[ChunkPos][]byte{{X: 0, Z: 0}: markerPayload(t, 0, 0, StoneBlock)}); err != nil {
		t.Fatal(err)
	}
	path := regionPath(dir, 0, 0)
	ReleaseRegionHandles()
	if err := os.Chmod(path, 0o444); err != nil {
		t.Fatalf("设置区域文件只读失败：%v", err)
	}
	restored := false
	restoreWritable := func() {
		if restored {
			return
		}
		restored = true
		_ = os.Chmod(path, 0o644)
	}
	t.Cleanup(restoreWritable)
	// root（CAP_DAC_OVERRIDE）可以写只读文件，此时无法注入该故障：
	// 同类语义由世界目录不可用 / 负载过大 / 日志路径被占用三个用例覆盖。
	if handle, probeErr := os.OpenFile(path, os.O_RDWR, 0); probeErr == nil {
		_ = handle.Close()
		t.Skip("当前用户（如 root）可以写只读文件，无法注入只读故障；同类语义见 TestRegionIOSaveFailureWorldDirUnavailable、TestRegionIOSaveFailurePayloadTooLarge、TestRegionIOSaveFailureJournalPathBlocked")
	}

	err := SavePayloads(dir, map[ChunkPos][]byte{{X: 0, Z: 0}: markerPayload(t, 0, 0, SandBlock)})
	if err == nil {
		t.Fatal("区域文件只读时 SavePayloads 报告成功（静默丢档）")
	}
	if !strings.Contains(err.Error(), "r.0.0.mca") {
		t.Fatalf("错误信息无法定位故障文件：%v", err)
	}

	hadJournal := regionHasJournal(path)
	t.Logf("区域文件只读时保存失败；区域日志已落盘=%v", hadJournal)
	if hadJournal {
		// 日志已落盘但未应用：重放需要写权限，因此只读期间读取会报错，
		// 而不是静默返回旧版本（失败窗口，见测试报告）。
		if loaded, err := LoadChunk(dir, 0, 0); err == nil {
			t.Fatalf("日志待重放且区域文件只读时，读取应返回错误（读到区块：%v）", loaded != nil)
		} else {
			t.Logf("只读期间读取返回错误（符合预期）：%v", err)
		}
	}
	restoreWritable()
	if hadJournal {
		requireMarker(t, dir, 0, 0, SandBlock) // 日志重放提交新版本
		if _, err := os.Stat(regionJournalPath(path)); !os.IsNotExist(err) {
			t.Fatalf("重放后日志仍然存在：%v", err)
		}
	} else {
		requireMarker(t, dir, 0, 0, StoneBlock) // 保存未提交，旧版本必须完整
	}

	// 恢复可写后可以继续保存。
	if err := SavePayloads(dir, map[ChunkPos][]byte{{X: 0, Z: 0}: markerPayload(t, 0, 0, DirtBlock)}); err != nil {
		t.Fatalf("恢复可写后保存失败：%v", err)
	}
	requireMarker(t, dir, 0, 0, DirtBlock)
}

// TestRegionIOSaveFailureJournalPathBlocked 覆盖区域日志路径被目录占用：
// 保存必须失败且区域文件保持旧版本；清除障碍后旧数据可读，随后保存成功。
func TestRegionIOSaveFailureJournalPathBlocked(t *testing.T) {
	dir := t.TempDir()
	cleanupRegionCache(t)
	if err := SavePayloads(dir, map[ChunkPos][]byte{{X: 0, Z: 0}: markerPayload(t, 0, 0, StoneBlock)}); err != nil {
		t.Fatal(err)
	}
	path := regionPath(dir, 0, 0)
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	journal := regionJournalPath(path)
	if err := os.MkdirAll(journal, 0o755); err != nil {
		t.Fatalf("占用日志路径失败：%v", err)
	}
	cleared := false
	clearBlocked := func() {
		if cleared {
			return
		}
		cleared = true
		_ = os.Remove(journal)
	}
	t.Cleanup(clearBlocked)

	err = SavePayloads(dir, map[ChunkPos][]byte{{X: 0, Z: 0}: markerPayload(t, 0, 0, SandBlock)})
	if err == nil {
		t.Fatal("区域日志路径被占用时 SavePayloads 报告成功（静默丢档）")
	}
	if !strings.Contains(err.Error(), "区域日志") {
		t.Fatalf("错误信息未指出区域日志故障：%v", err)
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Fatal("保存失败后区域文件被修改（旧版本未保留）")
	}
	// 障碍存在期间读取必须报错，或返回旧版本；绝不能读出未提交的新版本。
	if loaded, err := LoadChunk(dir, 0, 0); err == nil {
		if got := loaded.GetBlockState(1, WorldMinY+100, 1); got != StoneBlock {
			t.Fatalf("障碍期间读到未提交的方块状态 %d", got)
		}
		t.Log("障碍期间读取返回旧版本（已提交数据完整）")
	} else {
		t.Logf("障碍期间读取返回错误（不静默返回旧版本）：%v", err)
	}

	clearBlocked()
	requireMarker(t, dir, 0, 0, StoneBlock)
	if err := SavePayloads(dir, map[ChunkPos][]byte{{X: 0, Z: 0}: markerPayload(t, 0, 0, SandBlock)}); err != nil {
		t.Fatalf("清除障碍后保存失败：%v", err)
	}
	requireMarker(t, dir, 0, 0, SandBlock)
}

// TestRegionIOSaveFailurePayloadTooLarge 覆盖压缩后负载超过位置表 255 扇区
// 上限：必须返回“负载过大/空间不足”类错误，不写半截文件，旧数据仍可读。
// 真实区块几乎不可能压缩到超过 255 扇区（约 1 MiB），因此直接以 SavePayloads
// 的输入格式（已压缩负载）注入超限负载。
func TestRegionIOSaveFailurePayloadTooLarge(t *testing.T) {
	dir := t.TempDir()
	cleanupRegionCache(t)
	if err := SavePayloads(dir, map[ChunkPos][]byte{{X: 0, Z: 0}: markerPayload(t, 0, 0, StoneBlock)}); err != nil {
		t.Fatal(err)
	}
	path := regionPath(dir, 0, 0)
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	// 255 个扇区是位置表长度字段的上限；再多一个扇区也无法在位置表中表示。
	oversized := make([]byte, 255*sectorSize)
	err = SavePayloads(dir, map[ChunkPos][]byte{{X: 1, Z: 0}: oversized})
	if err == nil {
		t.Fatal("超过 255 扇区的区块负载被接受")
	}
	if message := err.Error(); !strings.Contains(message, "过大") && !strings.Contains(message, "空间不足") {
		t.Fatalf("错误信息未说明负载过大：%v", err)
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Fatal("保存失败后区域文件被修改（半截写入）")
	}
	requireMarker(t, dir, 0, 0, StoneBlock)
	if chunk, err := LoadChunk(dir, 1, 0); err != nil || chunk != nil {
		t.Fatalf("失败保存不应留下区块数据：chunk=%v err=%v", chunk, err)
	}
}

// TestRegionIOLoadFailureCorruptedPayload 覆盖读取时 zlib 负载损坏：必须返回
// 可诊断错误（不是垃圾区块，也不 panic），同一区域的其他槽位不受影响。
func TestRegionIOLoadFailureCorruptedPayload(t *testing.T) {
	dir := t.TempDir()
	cleanupRegionCache(t)
	if err := SavePayloads(dir, map[ChunkPos][]byte{
		{X: 0, Z: 0}: markerPayload(t, 0, 0, StoneBlock),
		{X: 1, Z: 0}: markerPayload(t, 1, 0, GrassBlock),
	}); err != nil {
		t.Fatal(err)
	}
	path := regionPath(dir, 0, 0)
	original, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	offset, length := slotBounds(t, original)

	cases := []struct {
		name   string
		mutate func(data []byte)
	}{
		{"zlib 头损坏", func(data []byte) {
			data[offset+5] = 0
			data[offset+6] = 0
		}},
		{"负载被截断", func(data []byte) {
			binary.BigEndian.PutUint32(data[offset:], 6)
		}},
		{"deflate 字节翻转", func(data []byte) {
			data[offset+5+length/2] ^= 0xFF
		}},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			mutated := append([]byte(nil), original...)
			testCase.mutate(mutated)
			if err := os.WriteFile(path, mutated, 0o644); err != nil {
				t.Fatal(err)
			}
			ReleaseRegionHandles()
			if chunk, err := LoadChunk(dir, 0, 0); err == nil {
				t.Fatalf("损坏的负载被当作正常区块读取（chunk=%v）", chunk != nil)
			} else if !strings.Contains(err.Error(), "r.0.0.mca") {
				t.Fatalf("错误信息无法定位故障文件：%v", err)
			}
			// 同一区域文件的其他槽位不受影响。
			requireMarker(t, dir, 1, 0, GrassBlock)
		})
	}

	// 恢复原始字节后可以正常读取。
	if err := os.WriteFile(path, original, 0o644); err != nil {
		t.Fatal(err)
	}
	ReleaseRegionHandles()
	requireMarker(t, dir, 0, 0, StoneBlock)
}
