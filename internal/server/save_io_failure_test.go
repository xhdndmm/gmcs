//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/world"
)

// 本文件用故障注入验证服务端保存路径（saveAllWorlds 及其调用的区块 / 玩家 /
// 实体落盘）在磁盘不可写时的行为：错误必须返回或记录，不 panic、不停止 tick，
// 内存中的区块与玩家/实体数据不得被丢弃，旧文件不得被破坏，故障排除后保存成功。

// newSaveFailureServer 启动一个使用临时世界目录的测试服务器；测试结束时
// 先恢复故障注入（由调用方注册的 t.Cleanup 负责，LIFO），再关闭世界。
func newSaveFailureServer(t *testing.T) (*Server, string) {
	t.Helper()
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatalf("创建测试服务器失败：%v", err)
	}
	t.Cleanup(func() {
		if err := instance.closeWorlds(); err != nil {
			t.Errorf("closeWorlds: %v", err)
		}
	})
	return instance, cfg.WorldDir
}

// regionFileOf 返回测试区块 (0,0) 所在的区域文件路径；与世界目录布局一致。
func regionFileOf(worldDir string) string {
	return filepath.Join(worldDir, "r.0.0.mca")
}

// blockRegionFile 把区域文件路径换成同名目录，使该区域的保存必然失败。
// 返回的清除函数删除该目录（可重复调用）；Windows 上打开的句柄会阻止删除，
// 因此调用前必须先释放区域文件句柄缓存。
func blockRegionFile(t *testing.T, path string) (clear func()) {
	t.Helper()
	world.ReleaseRegionHandles()
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		t.Fatalf("删除区域文件失败：%v", err)
	}
	if err := os.Mkdir(path, 0o755); err != nil {
		t.Fatalf("用目录占用区域文件路径失败：%v", err)
	}
	cleared := false
	clear = func() {
		if cleared {
			return
		}
		cleared = true
		world.ReleaseRegionHandles()
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			t.Fatalf("删除占用区域文件路径的目录失败：%v", err)
		}
	}
	t.Cleanup(clear)
	return clear
}

// TestSaveAllWorldsRegionFailureKeepsChunkInMemory 覆盖区块写盘失败：
// /save-all 的保存函数必须返回错误、不 panic、不停止 tick，区块保留在内存中
// 并仍然标记为待保存；故障排除后保存成功且新数据落盘。
func TestSaveAllWorldsRegionFailureKeepsChunkInMemory(t *testing.T) {
	instance, worldDir := newSaveFailureServer(t)
	gameWorld := instance.testWorld()

	chunk, err := gameWorld.Chunk(0, 0)
	if err != nil {
		t.Fatal(err)
	}
	chunk.SetBlockState(0, 65, 0, world.StoneBlock)
	gameWorld.MarkDirty(chunk)
	if err := instance.saveAllWorlds(); err != nil {
		t.Fatalf("基线保存失败：%v", err)
	}
	regionPath := regionFileOf(worldDir)
	if _, err := os.Stat(regionPath); err != nil {
		t.Fatalf("基线保存未写出区域文件 %s：%v", regionPath, err)
	}

	clear := blockRegionFile(t, regionPath)
	chunk.SetBlockState(0, 65, 0, world.SandBlock)
	gameWorld.MarkDirty(chunk)

	err = instance.saveAllWorlds()
	if err == nil {
		t.Fatal("区域文件不可写时 saveAllWorlds 报告成功（静默丢档）")
	}
	if !strings.Contains(err.Error(), "r.0.0.mca") {
		t.Fatalf("错误信息无法定位故障文件：%v", err)
	}
	// 保存失败不得把区块移出内存或标记为已保存。
	if !gameWorld.ChunkLoaded(0, 0) {
		t.Fatal("保存失败后区块被移出内存")
	}
	if gameWorld.DirtyCount() == 0 {
		t.Fatal("保存失败后区块不再标记为待保存（后续保存会丢失修改）")
	}
	loaded, err := gameWorld.Chunk(0, 0)
	if err != nil {
		t.Fatal(err)
	}
	if got := loaded.GetBlockState(0, 65, 0); got != world.SandBlock {
		t.Fatalf("内存中的区块方块状态 = %d，期望 %d", got, world.SandBlock)
	}

	// 不停止 tick：保存失败后 tick 计数器继续前进。
	before := instance.MetricsSnapshot().Ticks
	instance.tick()
	instance.tick()
	if after := instance.MetricsSnapshot().Ticks; after <= before {
		t.Fatalf("保存失败后 tick 未继续推进：before=%d after=%d", before, after)
	}

	// 故障排除后可以继续保存，且新数据落盘。
	clear()
	if err := instance.saveAllWorlds(); err != nil {
		t.Fatalf("故障排除后保存失败：%v", err)
	}
	if gameWorld.DirtyCount() != 0 {
		t.Fatalf("保存成功后仍有 %d 个待保存区块", gameWorld.DirtyCount())
	}
	world.ReleaseRegionHandles()
	saved, err := world.LoadChunk(worldDir, 0, 0)
	if err != nil {
		t.Fatalf("读取已保存区块失败：%v", err)
	}
	if saved == nil || saved.GetBlockState(0, 65, 0) != world.SandBlock {
		t.Fatalf("磁盘上的区块内容错误：%v", saved != nil)
	}
}

// TestSaveAllWorldsReadOnlyWorldDir 覆盖世界目录整体不可写（Linux 非 root 的
// EACCES；Windows 目录只读属性不阻止创建文件，因此跳过）：区块、players.json、
// entities.json 保存都失败并返回错误，旧文件保持完整，内存数据不丢失，
// 恢复可写后保存成功。
func TestSaveAllWorldsReadOnlyWorldDir(t *testing.T) {
	instance, worldDir := newSaveFailureServer(t)
	gameWorld := instance.testWorld()

	chunk, err := gameWorld.Chunk(0, 0)
	if err != nil {
		t.Fatal(err)
	}
	chunk.SetBlockState(0, 65, 0, world.StoneBlock)
	gameWorld.MarkDirty(chunk)

	var uuid [16]byte
	uuid[0], uuid[15] = 1, 2
	instance.playerDataMu.Lock()
	instance.playerData[uuid] = playerRecord{UUID: "00000000-0000-0000-0000-000000000001", Name: "IoFailure", Health: 20, GameMode: "survival"}
	if err := instance.writePlayerFileLocked(); err != nil {
		instance.playerDataMu.Unlock()
		t.Fatalf("基线玩家存档写入失败：%v", err)
	}
	instance.playerDataMu.Unlock()

	spawnX, spawnY, spawnZ := instance.spawnPositionFor(world.DimensionOverworld)
	savedMob := instance.addMob(world.DimensionOverworld, mobZombie, spawnX+1, spawnY, spawnZ+1)
	if savedMob == nil {
		t.Fatal("测试生物生成失败")
	}
	if err := instance.saveAllWorlds(); err != nil {
		t.Fatalf("基线保存失败：%v", err)
	}

	playerPath := filepath.Join(worldDir, playerFileName)
	entityPath := instance.entityFilePath(world.DimensionOverworld)
	regionPath := regionFileOf(worldDir)
	playersBefore, err := os.ReadFile(playerPath)
	if err != nil {
		t.Fatalf("读取基线 players.json 失败：%v", err)
	}
	entitiesBefore, err := os.ReadFile(entityPath)
	if err != nil {
		t.Fatalf("读取基线 entities.json 失败：%v", err)
	}
	regionBefore, err := os.ReadFile(regionPath)
	if err != nil {
		t.Fatalf("读取基线区域文件失败：%v", err)
	}

	// 注入“磁盘不可写”：世界目录去掉写权限。root（CAP_DAC_OVERRIDE）与
	// Windows（目录只读属性不阻止创建文件）无法注入，此时跳过并说明。
	if err := os.Chmod(worldDir, 0o555); err != nil {
		t.Fatalf("设置世界目录只读失败：%v", err)
	}
	restored := false
	restoreWritable := func() {
		if restored {
			return
		}
		restored = true
		_ = os.Chmod(worldDir, 0o755)
	}
	t.Cleanup(restoreWritable)
	probe := filepath.Join(worldDir, ".write-probe")
	if handle, probeErr := os.Create(probe); probeErr == nil {
		_ = handle.Close()
		_ = os.Remove(probe)
		t.Skip("当前平台/用户（Windows 目录只读属性或 root 权限）允许在只读目录中创建文件，无法注入磁盘不可写故障；同类语义由 TestSaveAllWorldsRegionFailureKeepsChunkInMemory、TestSavePlayerAndEntityFilesFailureKeepsInMemory、TestSaveAllWorldsReadOnlyFilesKeepsContent、TestAtomicFileFailureKeepsPreviousContent 覆盖")
	}

	chunk.SetBlockState(0, 65, 0, world.SandBlock)
	gameWorld.MarkDirty(chunk)
	instance.playerDataMu.Lock()
	record := instance.playerData[uuid]
	record.Health = 7
	instance.playerData[uuid] = record
	instance.playerDataMu.Unlock()
	savedMob.Health = 5

	err = instance.saveAllWorlds()
	if err == nil {
		t.Fatal("世界目录不可写时 saveAllWorlds 报告成功（静默丢档）")
	}
	// players.json 由独立的原子写函数写出（没有已加入的会话时
	// saveAllPlayerData 不写文件），这条路径同样必须报错。
	instance.playerDataMu.Lock()
	playerErr := instance.writePlayerFileLocked()
	instance.playerDataMu.Unlock()
	if playerErr == nil {
		t.Fatal("世界目录不可写时玩家存档写入报告成功（静默丢档）")
	}
	// 旧文件必须完整：失败的保存不能截断或部分覆盖已提交的数据。
	for name, check := range map[string]struct {
		path     string
		expected []byte
	}{
		"players.json":  {playerPath, playersBefore},
		"entities.json": {entityPath, entitiesBefore},
		"r.0.0.mca":     {regionPath, regionBefore},
	} {
		current, readErr := os.ReadFile(check.path)
		if readErr != nil {
			t.Fatalf("保存失败后 %s 无法读取：%v", name, readErr)
		}
		if !bytes.Equal(current, check.expected) {
			t.Fatalf("保存失败后 %s 内容被破坏（%d → %d 字节）", name, len(check.expected), len(current))
		}
	}
	// 内存数据不得被丢弃或被标记为已保存。
	if !gameWorld.ChunkLoaded(0, 0) || gameWorld.DirtyCount() == 0 {
		t.Fatalf("保存失败后区块状态错误：loaded=%v dirty=%d", gameWorld.ChunkLoaded(0, 0), gameWorld.DirtyCount())
	}
	instance.playerDataMu.Lock()
	retained, ok := instance.playerData[uuid]
	instance.playerDataMu.Unlock()
	if !ok || retained.Health != 7 {
		t.Fatalf("保存失败后玩家数据丢失：ok=%v health=%v", ok, retained.Health)
	}
	instance.entityMu.Lock()
	retainedMob := instance.mobs[savedMob.ID]
	instance.entityMu.Unlock()
	if retainedMob == nil || retainedMob.Health != 5 {
		t.Fatalf("保存失败后生物数据丢失：%v", retainedMob != nil)
	}

	// 不停止 tick：保存失败后 tick 继续推进且不会 panic。
	ticksBefore := instance.MetricsSnapshot().Ticks
	instance.tick()
	if after := instance.MetricsSnapshot().Ticks; after <= ticksBefore {
		t.Fatalf("保存失败后 tick 未继续推进：before=%d after=%d", ticksBefore, after)
	}

	restoreWritable()
	if err := instance.saveAllWorlds(); err != nil {
		t.Fatalf("恢复可写后保存失败：%v", err)
	}
	instance.playerDataMu.Lock()
	playerErr = instance.writePlayerFileLocked()
	instance.playerDataMu.Unlock()
	if playerErr != nil {
		t.Fatalf("恢复可写后玩家存档写入失败：%v", playerErr)
	}
	content, err := os.ReadFile(playerPath)
	if err != nil {
		t.Fatal(err)
	}
	var file playerFile
	if err := json.Unmarshal(content, &file); err != nil {
		t.Fatalf("恢复后可写保存的 players.json 无法解析：%v", err)
	}
	found := false
	for _, entry := range file.Players {
		if entry.UUID == "00000000-0000-0000-0000-000000000001" {
			found = true
			if entry.Health != 7 {
				t.Fatalf("恢复后 players.json 的玩家生命 = %v，期望 7", entry.Health)
			}
		}
	}
	if !found {
		t.Fatal("恢复后可写保存的 players.json 缺少内存中的玩家记录")
	}
	world.ReleaseRegionHandles()
	saved, err := world.LoadChunk(worldDir, 0, 0)
	if err != nil {
		t.Fatalf("读取已保存区块失败：%v", err)
	}
	if saved == nil || saved.GetBlockState(0, 65, 0) != world.SandBlock {
		t.Fatalf("恢复后可写保存的区块内容错误：%v", saved != nil)
	}
}

// TestSavePlayerAndEntityFilesFailureKeepsInMemory 覆盖 players.json 与
// entities.json 目标路径被目录占用（跨平台的等价故障）：保存必须返回错误，
// 不残留临时文件，内存中的玩家/生物记录保留；清除障碍后保存成功。
func TestSavePlayerAndEntityFilesFailureKeepsInMemory(t *testing.T) {
	instance, worldDir := newSaveFailureServer(t)

	var uuid [16]byte
	uuid[0] = 3
	// 没有已加入的会话时 saveAllPlayerData 不写文件，这里直接落盘内存中的记录。
	instance.playerDataMu.Lock()
	instance.playerData[uuid] = playerRecord{UUID: "00000000-0000-0000-0000-000000000003", Name: "IoFailure", Health: 20, GameMode: "survival"}
	if err := instance.writePlayerFileLocked(); err != nil {
		instance.playerDataMu.Unlock()
		t.Fatalf("基线玩家存档写入失败：%v", err)
	}
	instance.playerDataMu.Unlock()
	spawnX, spawnY, spawnZ := instance.spawnPositionFor(world.DimensionOverworld)
	savedMob := instance.addMob(world.DimensionOverworld, mobZombie, spawnX+1, spawnY, spawnZ+1)
	if savedMob == nil {
		t.Fatal("测试生物生成失败")
	}
	if err := instance.saveAllWorlds(); err != nil {
		t.Fatalf("基线保存失败：%v", err)
	}

	playerPath := filepath.Join(worldDir, playerFileName)
	entityPath := instance.entityFilePath(world.DimensionOverworld)
	replaceWithDir := func(path string) func() {
		if err := os.Remove(path); err != nil {
			t.Fatalf("删除 %s 失败：%v", path, err)
		}
		if err := os.Mkdir(path, 0o755); err != nil {
			t.Fatalf("用目录占用 %s 失败：%v", path, err)
		}
		cleared := false
		clear := func() {
			if cleared {
				return
			}
			cleared = true
			if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
				t.Fatalf("清除 %s 的目录占用失败：%v", path, err)
			}
		}
		t.Cleanup(clear)
		return clear
	}
	clearPlayer := replaceWithDir(playerPath)
	clearEntity := replaceWithDir(entityPath)

	instance.playerDataMu.Lock()
	record := instance.playerData[uuid]
	record.Health = 7
	instance.playerData[uuid] = record
	instance.playerDataMu.Unlock()
	savedMob.Health = 5

	// entities.json 由 saveAllWorlds 写出；players.json 由独立的原子写函数写出
	// （没有已加入的会话时 saveAllPlayerData 不写文件），两条路径都要报错。
	if err := instance.saveAllWorlds(); err == nil {
		t.Fatal("entities.json 不可写时 saveAllWorlds 报告成功（静默丢档）")
	}
	instance.playerDataMu.Lock()
	playerErr := instance.writePlayerFileLocked()
	instance.playerDataMu.Unlock()
	if playerErr == nil {
		t.Fatal("players.json 不可写时玩家存档写入报告成功（静默丢档）")
	} else if !strings.Contains(playerErr.Error(), playerFileName) {
		t.Fatalf("错误信息无法定位故障文件：%v", playerErr)
	}
	// 失败路径不得残留临时文件。
	entries, err := os.ReadDir(worldDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if strings.Contains(entry.Name(), ".tmp") {
			t.Fatalf("保存失败后残留临时文件：%s", entry.Name())
		}
	}
	// 内存记录必须保留（恢复后可写时仍然写出）。
	instance.playerDataMu.Lock()
	retained, ok := instance.playerData[uuid]
	instance.playerDataMu.Unlock()
	if !ok || retained.Health != 7 {
		t.Fatalf("保存失败后玩家数据丢失：ok=%v health=%v", ok, retained.Health)
	}
	instance.entityMu.Lock()
	retainedMob := instance.mobs[savedMob.ID]
	instance.entityMu.Unlock()
	if retainedMob == nil || retainedMob.Health != 5 {
		t.Fatalf("保存失败后生物数据丢失：%v", retainedMob != nil)
	}

	// 清除障碍后保存成功，且内存中的最新数据被写出。
	clearPlayer()
	clearEntity()
	if err := instance.saveAllWorlds(); err != nil {
		t.Fatalf("清除障碍后保存失败：%v", err)
	}
	instance.playerDataMu.Lock()
	playerErr = instance.writePlayerFileLocked()
	instance.playerDataMu.Unlock()
	if playerErr != nil {
		t.Fatalf("清除障碍后玩家存档写入失败：%v", playerErr)
	}
	content, err := os.ReadFile(playerPath)
	if err != nil {
		t.Fatal(err)
	}
	var file playerFile
	if err := json.Unmarshal(content, &file); err != nil {
		t.Fatalf("players.json 无法解析：%v", err)
	}
	if len(file.Players) != 1 || file.Players[0].Health != 7 {
		t.Fatalf("players.json 内容错误：%+v", file.Players)
	}
	entityContent, err := os.ReadFile(entityPath)
	if err != nil {
		t.Fatal(err)
	}
	var entities entityFile
	if err := json.Unmarshal(entityContent, &entities); err != nil {
		t.Fatalf("entities.json 无法解析：%v", err)
	}
	if len(entities.Mobs) != 1 || entities.Mobs[0].Health != 5 {
		t.Fatalf("entities.json 内容错误：%+v", entities.Mobs)
	}
}

// readOnlyRenameBlocked 探测“把只读文件作为 rename 目标”是否会失败：
// Windows 上失败（旧文件内容保留），Linux 上 rename 只需要目录写权限，不会失败。
func readOnlyRenameBlocked(t *testing.T, dir string) bool {
	t.Helper()
	target := filepath.Join(dir, ".probe-readonly-target")
	temp := filepath.Join(dir, ".probe-readonly-source")
	if err := os.WriteFile(target, []byte("old"), 0o644); err != nil {
		t.Fatalf("创建探测文件失败：%v", err)
	}
	if err := os.WriteFile(temp, []byte("new"), 0o644); err != nil {
		t.Fatalf("创建探测文件失败：%v", err)
	}
	if err := os.Chmod(target, 0o444); err != nil {
		t.Fatalf("设置探测文件只读失败：%v", err)
	}
	defer func() {
		_ = os.Chmod(target, 0o644)
		_ = os.Remove(target)
		_ = os.Remove(temp)
	}()
	return os.Rename(temp, target) != nil
}

// TestSaveAllWorldsReadOnlyFilesKeepsContent 覆盖保存目标文件只读且平台拒绝
// 覆盖（Windows）时的服务端保存：saveAllWorlds 与玩家存档写入都返回错误，
// players.json / entities.json 的旧内容保持完整，内存数据未丢失；恢复可写后
// 保存成功。Linux 上 rename 只读目标文件会成功，同类语义由
// TestSaveAllWorldsReadOnlyWorldDir 覆盖。
func TestSaveAllWorldsReadOnlyFilesKeepsContent(t *testing.T) {
	instance, worldDir := newSaveFailureServer(t)
	if !readOnlyRenameBlocked(t, worldDir) {
		t.Skip("当前平台允许 rename 覆盖只读文件（Linux 只需目录写权限），无法注入只读文件故障；同类语义由 TestSaveAllWorldsReadOnlyWorldDir 覆盖")
	}

	var uuid [16]byte
	uuid[0] = 5
	instance.playerDataMu.Lock()
	instance.playerData[uuid] = playerRecord{UUID: "00000000-0000-0000-0000-000000000005", Name: "IoFailure", Health: 20, GameMode: "survival"}
	if err := instance.writePlayerFileLocked(); err != nil {
		instance.playerDataMu.Unlock()
		t.Fatalf("基线玩家存档写入失败：%v", err)
	}
	instance.playerDataMu.Unlock()
	spawnX, spawnY, spawnZ := instance.spawnPositionFor(world.DimensionOverworld)
	savedMob := instance.addMob(world.DimensionOverworld, mobZombie, spawnX+1, spawnY, spawnZ+1)
	if savedMob == nil {
		t.Fatal("测试生物生成失败")
	}
	if err := instance.saveAllWorlds(); err != nil {
		t.Fatalf("基线保存失败：%v", err)
	}

	playerPath := filepath.Join(worldDir, playerFileName)
	entityPath := instance.entityFilePath(world.DimensionOverworld)
	playersBefore, err := os.ReadFile(playerPath)
	if err != nil {
		t.Fatalf("读取基线 players.json 失败：%v", err)
	}
	entitiesBefore, err := os.ReadFile(entityPath)
	if err != nil {
		t.Fatalf("读取基线 entities.json 失败：%v", err)
	}

	readOnlyFiles := make([]string, 0, 2)
	for _, path := range []string{playerPath, entityPath} {
		if err := os.Chmod(path, 0o444); err != nil {
			t.Fatalf("设置 %s 只读失败：%v", path, err)
		}
		readOnlyFiles = append(readOnlyFiles, path)
	}
	t.Cleanup(func() {
		for _, path := range readOnlyFiles {
			_ = os.Chmod(path, 0o644)
		}
	})

	instance.playerDataMu.Lock()
	record := instance.playerData[uuid]
	record.Health = 7
	instance.playerData[uuid] = record
	instance.playerDataMu.Unlock()
	savedMob.Health = 5

	if err := instance.saveAllWorlds(); err == nil {
		t.Fatal("entities.json 只读时 saveAllWorlds 报告成功（静默丢档）")
	}
	instance.playerDataMu.Lock()
	playerErr := instance.writePlayerFileLocked()
	instance.playerDataMu.Unlock()
	if playerErr == nil {
		t.Fatal("players.json 只读时玩家存档写入报告成功（静默丢档）")
	}
	// 旧文件必须完整：失败的写入不能清空或截断已提交的数据。
	for name, check := range map[string]struct {
		path     string
		expected []byte
	}{
		"players.json":  {playerPath, playersBefore},
		"entities.json": {entityPath, entitiesBefore},
	} {
		current, readErr := os.ReadFile(check.path)
		if readErr != nil {
			t.Fatalf("保存失败后 %s 无法读取：%v", name, readErr)
		}
		if !bytes.Equal(current, check.expected) {
			t.Fatalf("保存失败后 %s 内容被破坏（%d → %d 字节）", name, len(check.expected), len(current))
		}
	}
	instance.playerDataMu.Lock()
	retained, ok := instance.playerData[uuid]
	instance.playerDataMu.Unlock()
	if !ok || retained.Health != 7 {
		t.Fatalf("保存失败后玩家数据丢失：ok=%v health=%v", ok, retained.Health)
	}
	instance.entityMu.Lock()
	retainedMob := instance.mobs[savedMob.ID]
	instance.entityMu.Unlock()
	if retainedMob == nil || retainedMob.Health != 5 {
		t.Fatalf("保存失败后生物数据丢失：%v", retainedMob != nil)
	}

	for _, path := range readOnlyFiles {
		if err := os.Chmod(path, 0o644); err != nil {
			t.Fatalf("恢复 %s 可写失败：%v", path, err)
		}
	}
	if err := instance.saveAllWorlds(); err != nil {
		t.Fatalf("恢复可写后保存失败：%v", err)
	}
	instance.playerDataMu.Lock()
	playerErr = instance.writePlayerFileLocked()
	instance.playerDataMu.Unlock()
	if playerErr != nil {
		t.Fatalf("恢复可写后玩家存档写入失败：%v", playerErr)
	}
	content, err := os.ReadFile(playerPath)
	if err != nil {
		t.Fatal(err)
	}
	var file playerFile
	if err := json.Unmarshal(content, &file); err != nil {
		t.Fatalf("恢复后可写保存的 players.json 无法解析：%v", err)
	}
	if len(file.Players) != 1 || file.Players[0].Health != 7 {
		t.Fatalf("恢复后可写保存的 players.json 内容错误：%+v", file.Players)
	}
	entityContent, err := os.ReadFile(entityPath)
	if err != nil {
		t.Fatal(err)
	}
	var entities entityFile
	if err := json.Unmarshal(entityContent, &entities); err != nil {
		t.Fatalf("恢复后可写保存的 entities.json 无法解析：%v", err)
	}
	if len(entities.Mobs) != 1 || entities.Mobs[0].Health != 5 {
		t.Fatalf("恢复后可写保存的 entities.json 内容错误：%+v", entities.Mobs)
	}
}

// TestAtomicFileFailureKeepsPreviousContent 覆盖原子写目标文件只读且平台拒绝
// 覆盖（Windows）：写入返回错误，旧文件内容保持完整，不残留临时文件；
// 恢复可写后写入成功。players.json/entities.json 的原子写都经过同一函数。
func TestAtomicFileFailureKeepsPreviousContent(t *testing.T) {
	dir := t.TempDir()
	if !readOnlyRenameBlocked(t, dir) {
		t.Skip("当前平台允许 rename 覆盖只读文件（Linux 只需目录写权限），无法注入该故障；同类语义由 TestSaveAllWorldsReadOnlyWorldDir 覆盖")
	}
	path := filepath.Join(dir, playerFileName)
	oldContent := []byte("{\"players\": []}\n")
	if err := writeAtomicFile(path, oldContent, 0o644); err != nil {
		t.Fatalf("基线原子写失败：%v", err)
	}
	if err := os.Chmod(path, 0o444); err != nil {
		t.Fatalf("设置目标文件只读失败：%v", err)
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

	if err := writeAtomicFile(path, []byte("{\"players\": [{\"uuid\": \"x\"}]}\n"), 0o644); err == nil {
		t.Fatal("只读目标文件被原子写替换成功")
	} else if !strings.Contains(err.Error(), playerFileName) {
		t.Fatalf("错误信息无法定位故障文件：%v", err)
	}
	current, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("保存失败后目标文件无法读取：%v", err)
	}
	if !bytes.Equal(current, oldContent) {
		t.Fatalf("保存失败后旧文件内容被破坏：%q", current)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if strings.Contains(entry.Name(), ".tmp") {
			t.Fatalf("保存失败后残留临时文件：%s", entry.Name())
		}
	}

	restoreWritable()
	newContent := []byte("{\"players\": [{\"uuid\": \"x\"}]}\n")
	if err := writeAtomicFile(path, newContent, 0o644); err != nil {
		t.Fatalf("恢复可写后原子写失败：%v", err)
	}
	current, err = os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(current, newContent) {
		t.Fatalf("恢复可写后文件内容错误：%q", current)
	}
}
