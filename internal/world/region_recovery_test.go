//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package world

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
)

// 本文件用真实写入路径（SavePayloads / writeRegionJournal）构造 sidecar 日志的
// 崩溃现场，验证“进程在任一写入阶段被杀掉后，重启不会读到损坏数据”：
// 恢复后读到的必须是完整的旧版本或完整的新版本，日志本身损坏时必须返回明确
// 错误，而不能静默返回旧数据或垃圾数据。
//
// 崩溃现场全部由文件系统状态构造（不依赖 kill -9 语义、平台信号或进程终止），
// 因此 Windows 与 Linux CI 上的行为一致。

// recoveryChunk 返回测试用的两个连续提交版本：
//   - v1：(2, FlatGroundLevel+1, 3) 放石、(5, WorldMinY+1, 6) 换成沙，
//     并在 (3, FlatGroundLevel+1, 4) 放一个含两格物品、剩余燃料 120 的熔炉；
//   - v2：同一位置换成橡木原木、沙换成石，熔炉只剩一格物品且带烹饪进度。
//
// 两个版本在方块与方块实体上都有差异，只有真正读到了对应版本的负载才能通过断言。
func recoveryChunk(x, z, version int) *Chunk {
	chunk := FlatGenerator{}.GenerateChunk(x, z)
	switch version {
	case 1:
		chunk.SetBlockState(2, FlatGroundLevel+1, 3, StoneBlock)
		chunk.SetBlockState(5, WorldMinY+1, 6, SandBlock)
		chunk.SetBlockEntity(3, FlatGroundLevel+1, 4, BlockEntity{
			Items:         []ContainerItem{{ItemID: 1, Count: 5}, {ItemID: 2, Count: 1}},
			BurnRemaining: 120,
		})
	case 2:
		chunk.SetBlockState(2, FlatGroundLevel+1, 3, OakLogBlock)
		chunk.SetBlockState(5, WorldMinY+1, 6, StoneBlock)
		chunk.SetBlockEntity(3, FlatGroundLevel+1, 4, BlockEntity{
			Items:         []ContainerItem{{ItemID: 3, Count: 9}},
			BurnRemaining: 60,
			BurnTotal:     1600,
			CookProgress:  77,
			CookTotal:     200,
		})
	default:
		panic(fmt.Sprintf("未知的测试区块版本 %d", version))
	}
	return chunk
}

// recoveryCheckChunk 断言区块内容完全是指定版本（方块与方块实体逐项检查）。
func recoveryCheckChunk(t *testing.T, chunk *Chunk, version int) {
	t.Helper()
	if chunk == nil {
		t.Fatalf("版本 %d 的区块丢失", version)
	}
	marker, inner := StoneBlock, SandBlock
	itemID, count := int32(1), int32(5)
	slotCount, burn, cook := 2, int32(120), int32(0)
	if version == 2 {
		marker, inner = OakLogBlock, StoneBlock
		itemID, count = 3, 9
		slotCount, burn, cook = 1, 60, 77
	}
	if got := chunk.GetBlockState(2, FlatGroundLevel+1, 3); got != marker {
		t.Fatalf("版本 %d 的标记方块 = %d，期望 %d", version, got, marker)
	}
	if got := chunk.GetBlockState(5, WorldMinY+1, 6); got != inner {
		t.Fatalf("版本 %d 的第二标记方块 = %d，期望 %d", version, got, inner)
	}
	if got := chunk.GetBlockState(0, FlatGroundLevel, 0); got != GrassBlock {
		t.Fatalf("版本 %d 的地形被破坏：草方块 = %d", version, got)
	}
	entity, ok := chunk.BlockEntityAt(3, FlatGroundLevel+1, 4)
	if !ok {
		t.Fatalf("版本 %d 的方块实体丢失", version)
	}
	if len(entity.Items) != slotCount {
		t.Fatalf("版本 %d 的槽位数 = %d，期望 %d", version, len(entity.Items), slotCount)
	}
	if entity.Items[0].ItemID != itemID || entity.Items[0].Count != count {
		t.Fatalf("版本 %d 的首个槽位 = %+v，期望 (%d,%d)", version, entity.Items[0], itemID, count)
	}
	if entity.BurnRemaining != burn || entity.CookProgress != cook {
		t.Fatalf("版本 %d 的熔炉进度 = %+v，期望 burn=%d cook=%d", version, entity, burn, cook)
	}
}

// recoveryRegionPath 返回本文件使用的区域文件路径（区块 (0,0) 与 (1,0) 同属 r.0.0.mca）。
func recoveryRegionPath(dir string) string {
	return regionPath(dir, 0, 0)
}

// saveRecoveryVersion 用真实保存路径把指定版本的区块写入 dir。
func saveRecoveryVersion(t *testing.T, dir string, versions map[ChunkPos]int) {
	t.Helper()
	payloads := make(map[ChunkPos][]byte, len(versions))
	for pos, version := range versions {
		payloads[pos] = compressedPayload(t, recoveryChunk(pos.X, pos.Z, version))
	}
	if err := SavePayloads(dir, payloads); err != nil {
		t.Fatalf("保存区块失败：%v", err)
	}
}

// recoveryCopyFile 复制一个文件（用于在独立目录里重演第二次提交）。
func recoveryCopyFile(t *testing.T, src, dst string) {
	t.Helper()
	data, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dst, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

// recoveryWriteAt 在指定偏移写入数据（模拟区域文件只被写了一部分）。
func recoveryWriteAt(t *testing.T, path string, data []byte, offset int64) {
	t.Helper()
	file, err := os.OpenFile(path, os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.WriteAt(data, offset); err != nil {
		_ = file.Close()
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
}

// recoveryCrashImage 是一次提交在“日志已落盘、区域文件尚未应用”时的现场素材。
type recoveryCrashImage struct {
	header    []byte // 提交后的完整头部
	finalSize int64  // 提交后的最终文件大小（扇区对齐）
	writes    []regionWrite
	region    []byte // 提交完成后的完整区域文件内容
}

// recoverySlotRange 返回头部中某个槽位对应的扇区范围（偏移与长度）。
func recoverySlotRange(t *testing.T, header []byte, slot int) (offset, length int64) {
	t.Helper()
	entry := binary.BigEndian.Uint32(header[slot*4:])
	if entry == 0 {
		t.Fatalf("槽位 %d 在提交后的头部中没有位置表项", slot)
	}
	offset = int64(entry>>8) * sectorSize
	length = int64(entry&0xFF) * sectorSize
	if offset < regionHeaderSize || length == 0 {
		t.Fatalf("槽位 %d 的扇区范围无效：offset=%d length=%d", slot, offset, length)
	}
	return offset, length
}

// recoverySecondCommitImage 在独立目录里真实执行第二次提交（SavePayloads），
// 再把这次提交等价的 sidecar 日志内容（新头部 + 最终大小 + 每个已用槽位的
// 整段扇区数据）连同提交后的区域文件一起返回。
//
// 之所以从“真实保存结果”反推日志，而不是在测试里重写扇区分配逻辑：日志的
// 语义就是“把区域文件重放成这份提交结果”，这样构造出的崩溃现场不依赖
// saveRegion 的内部细节，也不会因为实现调整而悄悄偏离真实行为。
func recoverySecondCommitImage(t *testing.T, dir string) recoveryCrashImage {
	t.Helper()
	stage := t.TempDir()
	recoveryCopyFile(t, recoveryRegionPath(dir), recoveryRegionPath(stage))
	if err := SavePayloads(stage, map[ChunkPos][]byte{
		{X: 0, Z: 0}: compressedPayload(t, recoveryChunk(0, 0, 2)),
	}); err != nil {
		t.Fatalf("第二次提交失败：%v", err)
	}
	region, err := os.ReadFile(recoveryRegionPath(stage))
	if err != nil {
		t.Fatal(err)
	}
	ReleaseRegionHandlesUnder(stage)
	if len(region) < regionHeaderSize || (len(region)-regionHeaderSize)%sectorSize != 0 {
		t.Fatalf("测试前提失败：区域文件长度 %d", len(region))
	}
	header := append([]byte(nil), region[:regionHeaderSize]...)
	writes := make([]regionWrite, 0, 8)
	for slot := 0; slot < regionSize*regionSize; slot++ {
		entry := binary.BigEndian.Uint32(header[slot*4:])
		if entry == 0 {
			continue
		}
		offset := int64(entry>>8) * sectorSize
		length := int64(entry&0xFF) * sectorSize
		if offset+length > int64(len(region)) {
			t.Fatalf("槽位 %d 的扇区范围超出提交后的文件", slot)
		}
		writes = append(writes, regionWrite{offset: offset, data: append([]byte(nil), region[offset:offset+length]...)})
	}
	if len(writes) == 0 {
		t.Fatal("第二次提交没有产生任何写入")
	}
	return recoveryCrashImage{header: header, finalSize: int64(len(region)), writes: writes, region: region}
}

// recoveryProveUnreadable 把（不含日志的）区域文件内容复制到独立目录，确认没有
// 日志时它确实读不出区块——用于证明后续的成功读取来自日志重放。
func recoveryProveUnreadable(t *testing.T, region []byte) {
	t.Helper()
	probe := t.TempDir()
	if err := os.WriteFile(recoveryRegionPath(probe), region, 0o644); err != nil {
		t.Fatal(err)
	}
	chunk, err := LoadChunk(probe, 0, 0)
	if err == nil && chunk != nil {
		t.Fatal("没有日志时不应从损坏的区域文件读出区块")
	}
}

// TestRegionRecoveryWithoutJournalKeepsCommittedChunk 覆盖崩溃窗口 a：
// 日志尚未出现（提交前崩溃），区域文件是完整旧版本，读取必须返回旧版本，
// 且读取路径不得修改区域文件或留下日志。
func TestRegionRecoveryWithoutJournalKeepsCommittedChunk(t *testing.T) {
	dir := t.TempDir()
	cleanupRegionCache(t)
	saveRecoveryVersion(t, dir, map[ChunkPos]int{{X: 0, Z: 0}: 1, {X: 1, Z: 0}: 1})
	path := recoveryRegionPath(dir)
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(regionJournalPath(path)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("提交完成后不应残留日志：%v", err)
	}
	for _, pos := range []ChunkPos{{X: 0, Z: 0}, {X: 1, Z: 0}} {
		chunk, err := LoadChunk(dir, pos.X, pos.Z)
		if err != nil {
			t.Fatalf("读取区块 (%d,%d) 失败：%v", pos.X, pos.Z, err)
		}
		recoveryCheckChunk(t, chunk, 1)
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Fatal("只读路径修改了区域文件")
	}
	if _, err := os.Stat(regionJournalPath(path)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("只读路径生成了日志：%v", err)
	}
}

// TestRegionRecoveryReplaysJournalOverPartialApply 覆盖崩溃窗口 b：
// 日志完整落盘、区域文件只写入了新数据的一部分（头部仍是旧版本）。
// 旧版本在重放前仍然可读（日志不写旧头部引用的扇区），重放后必须得到完整新版本。
func TestRegionRecoveryReplaysJournalOverPartialApply(t *testing.T) {
	dir := t.TempDir()
	cleanupRegionCache(t)
	saveRecoveryVersion(t, dir, map[ChunkPos]int{{X: 0, Z: 0}: 1, {X: 1, Z: 0}: 1})
	path := recoveryRegionPath(dir)
	v1, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	image := recoverySecondCommitImage(t, dir)
	if err := writeRegionJournal(path, image.header, image.finalSize, image.writes); err != nil {
		t.Fatalf("安装日志失败：%v", err)
	}
	// 部分应用：把区块 (0,0) 的新数据写到新偏移，但不提交头部。
	offset, length := recoverySlotRange(t, image.header, regionSlot(0, 0))
	if offset+length > int64(len(image.region)) {
		t.Fatalf("测试前提失败：槽位范围 %d..%d 超出提交后的文件", offset, offset+length)
	}
	recoveryWriteAt(t, path, image.region[offset:offset+length], offset)
	partial, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(partial[:regionHeaderSize], v1[:regionHeaderSize]) {
		t.Fatal("测试前提失败：部分应用的现场不应该已经提交新头部")
	}

	chunk, err := LoadChunk(dir, 0, 0)
	if err != nil {
		t.Fatalf("重放日志后读取失败：%v", err)
	}
	recoveryCheckChunk(t, chunk, 2)
	if _, err := os.Stat(regionJournalPath(path)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("重放后日志仍然存在：%v", err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Size() != image.finalSize {
		t.Fatalf("重放后区域文件长度 = %d，期望 %d", info.Size(), image.finalSize)
	}
	// 未被这次提交触及的区块必须保持旧版本（恢复不得牵连其它槽位）。
	untouched, err := LoadChunk(dir, 1, 0)
	if err != nil {
		t.Fatalf("读取未触及的区块失败：%v", err)
	}
	recoveryCheckChunk(t, untouched, 1)
	// 恢复之后必须还能继续提交。
	saveRecoveryVersion(t, dir, map[ChunkPos]int{{X: 0, Z: 0}: 2})
	again, err := LoadChunk(dir, 0, 0)
	if err != nil {
		t.Fatalf("恢复后再次提交失败：%v", err)
	}
	recoveryCheckChunk(t, again, 2)
}

// TestRegionRecoveryRestoresDamagedRegionFile 覆盖崩溃窗口 c：
// 日志完整，区域文件被清零或截断（重放前的文件已经读不出内容）。
// 重放必须恢复文件长度与全部内容。
func TestRegionRecoveryRestoresDamagedRegionFile(t *testing.T) {
	cases := []struct {
		name   string
		damage func(t *testing.T, path string, image recoveryCrashImage)
	}{
		{
			name: "zeroed",
			damage: func(t *testing.T, path string, image recoveryCrashImage) {
				t.Helper()
				if err := os.WriteFile(path, make([]byte, len(image.region)), 0o644); err != nil {
					t.Fatal(err)
				}
			},
		},
		{
			name: "truncated",
			damage: func(t *testing.T, path string, image recoveryCrashImage) {
				t.Helper()
				if err := os.Truncate(path, regionHeaderSize); err != nil {
					t.Fatal(err)
				}
			},
		},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			dir := t.TempDir()
			cleanupRegionCache(t)
			saveRecoveryVersion(t, dir, map[ChunkPos]int{{X: 0, Z: 0}: 1})
			path := recoveryRegionPath(dir)
			image := recoverySecondCommitImage(t, dir)
			testCase.damage(t, path, image)
			damaged, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			recoveryProveUnreadable(t, damaged)
			if err := writeRegionJournal(path, image.header, image.finalSize, image.writes); err != nil {
				t.Fatalf("安装日志失败：%v", err)
			}
			chunk, err := LoadChunk(dir, 0, 0)
			if err != nil {
				t.Fatalf("重放日志后读取失败：%v", err)
			}
			recoveryCheckChunk(t, chunk, 2)
			info, err := os.Stat(path)
			if err != nil {
				t.Fatal(err)
			}
			if info.Size() != image.finalSize {
				t.Fatalf("重放后区域文件长度 = %d，期望 %d", info.Size(), image.finalSize)
			}
			restored, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(restored[:regionHeaderSize], image.header) {
				t.Fatal("重放后的头部不等于日志中的头部")
			}
			for slot := 0; slot < regionSize*regionSize; slot++ {
				entry := binary.BigEndian.Uint32(image.header[slot*4:])
				if entry == 0 {
					continue
				}
				offset := int64(entry>>8) * sectorSize
				length := int64(entry&0xFF) * sectorSize
				if !bytes.Equal(restored[offset:offset+length], image.region[offset:offset+length]) {
					t.Fatalf("重放后槽位 %d 的数据与提交结果不一致", slot)
				}
			}
			if _, err := os.Stat(regionJournalPath(path)); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("重放后日志仍然存在：%v", err)
			}
		})
	}
}

// TestRegionRecoveryIgnoresUnrenamedJournalTemp 覆盖崩溃窗口 d：
// 日志在 rename 之前崩溃，只留下 *.journal.tmp。它不能被当作日志重放，
// 读取必须返回完整旧版本、不 panic，并且不影响之后的提交。
func TestRegionRecoveryIgnoresUnrenamedJournalTemp(t *testing.T) {
	dir := t.TempDir()
	cleanupRegionCache(t)
	saveRecoveryVersion(t, dir, map[ChunkPos]int{{X: 0, Z: 0}: 1})
	path := recoveryRegionPath(dir)
	image := recoverySecondCommitImage(t, dir)
	journal := regionJournalPath(path)
	if err := writeRegionJournal(path, image.header, image.finalSize, image.writes); err != nil {
		t.Fatalf("安装日志失败：%v", err)
	}
	// writeRegionJournal 的真实写入顺序是 tmp -> fsync -> rename；这里把已经
	// 完整落盘的日志退回 rename 之前的状态。
	if err := os.Rename(journal, journal+".tmp"); err != nil {
		t.Fatal(err)
	}
	chunk, err := LoadChunk(dir, 0, 0)
	if err != nil {
		t.Fatalf("残留 *.journal.tmp 不应阻塞读取：%v", err)
	}
	recoveryCheckChunk(t, chunk, 1)
	if _, err := os.Stat(journal + ".tmp"); err != nil {
		t.Fatalf("残留的临时日志不应被删除（属于崩溃现场）：%v", err)
	}
	if _, err := os.Stat(journal); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("残留临时文件被提升为日志：%v", err)
	}
	// 残留临时文件不得阻塞后续提交。
	saveRecoveryVersion(t, dir, map[ChunkPos]int{{X: 0, Z: 0}: 2})
	reloaded, err := LoadChunk(dir, 0, 0)
	if err != nil {
		t.Fatalf("残留临时文件存在时提交失败：%v", err)
	}
	recoveryCheckChunk(t, reloaded, 2)
}

// TestRegionRecoveryRejectsDamagedJournal 覆盖崩溃窗口 e：
// 日志本身被损坏（截断 / 校验和错误 / 空文件）。此时不能静默返回旧数据或
// 垃圾数据，必须返回明确错误，并且不得改动区域文件、不得删除日志。
func TestRegionRecoveryRejectsDamagedJournal(t *testing.T) {
	cases := []struct {
		name   string
		damage func(t *testing.T, journal string)
	}{
		{
			name: "truncated",
			damage: func(t *testing.T, journal string) {
				t.Helper()
				info, err := os.Stat(journal)
				if err != nil {
					t.Fatal(err)
				}
				if err := os.Truncate(journal, info.Size()/2); err != nil {
					t.Fatal(err)
				}
			},
		},
		{
			name: "checksum",
			damage: func(t *testing.T, journal string) {
				t.Helper()
				content, err := os.ReadFile(journal)
				if err != nil {
					t.Fatal(err)
				}
				content[len(content)/2] ^= 0xFF
				if err := os.WriteFile(journal, content, 0o644); err != nil {
					t.Fatal(err)
				}
			},
		},
		{
			name: "empty",
			damage: func(t *testing.T, journal string) {
				t.Helper()
				if err := os.WriteFile(journal, nil, 0o644); err != nil {
					t.Fatal(err)
				}
			},
		},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			dir := t.TempDir()
			cleanupRegionCache(t)
			saveRecoveryVersion(t, dir, map[ChunkPos]int{{X: 0, Z: 0}: 1})
			path := recoveryRegionPath(dir)
			image := recoverySecondCommitImage(t, dir)
			if err := writeRegionJournal(path, image.header, image.finalSize, image.writes); err != nil {
				t.Fatalf("安装日志失败：%v", err)
			}
			journal := regionJournalPath(path)
			testCase.damage(t, journal)
			committed, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}

			chunk, err := LoadChunk(dir, 0, 0)
			if err == nil {
				t.Fatalf("损坏的日志必须返回错误，实际得到区块 %v", chunk)
			}
			if !strings.Contains(err.Error(), "区域日志") {
				t.Fatalf("错误信息未指出日志损坏：%v", err)
			}
			after, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(committed, after) {
				t.Fatal("日志损坏时不应改动区域文件")
			}
			if _, err := os.Stat(journal); err != nil {
				t.Fatalf("日志损坏时应保留日志供人工检查：%v", err)
			}
		})
	}
}

// TestRegionRecoveryKeepsOneCompleteVersionAcrossCommits 覆盖崩溃窗口 f：
// 两次连续提交之间崩溃，恢复结果必须是“旧版本”或“新版本”中的完整一个，
// 不能是两者的混合，也不能丢方块/方块实体。
func TestRegionRecoveryKeepsOneCompleteVersionAcrossCommits(t *testing.T) {
	t.Run("journal_installed", func(t *testing.T) {
		dir := t.TempDir()
		cleanupRegionCache(t)
		saveRecoveryVersion(t, dir, map[ChunkPos]int{{X: 0, Z: 0}: 1, {X: 1, Z: 0}: 1})
		path := recoveryRegionPath(dir)
		image := recoverySecondCommitImage(t, dir)
		// 日志已提交、区域文件一个字节都没改：恢复必须前进到新版本。
		if err := writeRegionJournal(path, image.header, image.finalSize, image.writes); err != nil {
			t.Fatalf("安装日志失败：%v", err)
		}
		chunk, err := LoadChunk(dir, 0, 0)
		if err != nil {
			t.Fatalf("恢复失败：%v", err)
		}
		recoveryCheckChunk(t, chunk, 2)
		untouched, err := LoadChunk(dir, 1, 0)
		if err != nil {
			t.Fatalf("读取未触及的区块失败：%v", err)
		}
		recoveryCheckChunk(t, untouched, 1)
	})

	t.Run("journal_temp_only", func(t *testing.T) {
		dir := t.TempDir()
		cleanupRegionCache(t)
		saveRecoveryVersion(t, dir, map[ChunkPos]int{{X: 0, Z: 0}: 1, {X: 1, Z: 0}: 1})
		path := recoveryRegionPath(dir)
		image := recoverySecondCommitImage(t, dir)
		journal := regionJournalPath(path)
		if err := writeRegionJournal(path, image.header, image.finalSize, image.writes); err != nil {
			t.Fatalf("安装日志失败：%v", err)
		}
		// 崩溃在日志 rename 之前，且临时日志本身也只写了一半。
		if err := os.Rename(journal, journal+".tmp"); err != nil {
			t.Fatal(err)
		}
		info, err := os.Stat(journal + ".tmp")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.Truncate(journal+".tmp", info.Size()/3); err != nil {
			t.Fatal(err)
		}
		// 两次提交之间崩溃：恢复必须停在完整的旧版本。
		for _, pos := range []ChunkPos{{X: 0, Z: 0}, {X: 1, Z: 0}} {
			chunk, err := LoadChunk(dir, pos.X, pos.Z)
			if err != nil {
				t.Fatalf("读取区块 (%d,%d) 失败：%v", pos.X, pos.Z, err)
			}
			recoveryCheckChunk(t, chunk, 1)
		}
		// 之后的一次完整提交必须成功，并且只更新被提交的区块。
		saveRecoveryVersion(t, dir, map[ChunkPos]int{{X: 0, Z: 0}: 2})
		updated, err := LoadChunk(dir, 0, 0)
		if err != nil {
			t.Fatalf("再次提交后读取失败：%v", err)
		}
		recoveryCheckChunk(t, updated, 2)
		untouched, err := LoadChunk(dir, 1, 0)
		if err != nil {
			t.Fatalf("读取未触及的区块失败：%v", err)
		}
		recoveryCheckChunk(t, untouched, 1)
	})
}
