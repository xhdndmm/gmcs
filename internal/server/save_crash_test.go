//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/world"
)

// 本文件验证“强杀进程后重启”不会损坏或静默丢弃已提交的存档：
//   - players.json / entities.json：正式文件旁边的原子写入临时文件（崩溃残留）
//     必须被忽略；正式文件损坏时必须返回错误，且不得把损坏的存档改写成空存档；
//   - 端到端：保存完成后把世界目录原样复制成“崩溃时刻快照”，用新 Server 打开
//     快照，玩家/实体/区块数据必须与保存时一致。
//
// 崩溃现场全部由文件系统状态构造，不依赖 kill -9 语义，因此在 Linux CI 上同样有效。

// crashPlayerUUID / crashTempPlayerUUID 是两个不同的玩家 UUID，用于区分
// “正式存档”与“崩溃残留临时文件”的内容。
var (
	crashPlayerUUID     = [16]byte{0x11, 0x11, 0x11, 0x11, 0x11, 0x11, 0x11, 0x11, 0x11, 0x11, 0x11, 0x11, 0x11, 0x11, 0x11, 0x11}
	crashTempPlayerUUID = [16]byte{0x22, 0x22, 0x22, 0x22, 0x22, 0x22, 0x22, 0x22, 0x22, 0x22, 0x22, 0x22, 0x22, 0x22, 0x22, 0x22}
)

// TestSaveCrashLeftoverTempFilesIgnored 验证 writeAtomicFile 在 rename 之前崩溃
// 留下的 .<name>.tmp-* 临时文件不会被当成存档读取：加载必须读到正式文件的完整
// 内容，残留临时文件保持原样（不删除、不改名）。
func TestSaveCrashLeftoverTempFilesIgnored(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false

	formalPlayers := []byte(`{"players":[{"uuid":"` + hex.EncodeToString(crashPlayerUUID[:]) +
		`","name":"Kept","dimension":"overworld","x":1,"y":64,"z":1,"health":17}]}`)
	tempPlayers := []byte(`{"players":[{"uuid":"` + hex.EncodeToString(crashTempPlayerUUID[:]) +
		`","name":"TempOnly","dimension":"overworld","x":1,"y":64,"z":1,"health":1}]}`)
	formalEntities := []byte(`{"mobs":[{"type":"minecraft:zombie","uuid":"` + hex.EncodeToString(crashPlayerUUID[:]) +
		`","x":8,"y":64,"z":8,"health":7}]}`)
	tempEntities := []byte(`{"mobs":[{"type":"minecraft:zombie","uuid":"` + hex.EncodeToString(crashTempPlayerUUID[:]) +
		`","x":8,"y":64,"z":8,"health":1},{"type":"minecraft:zombie","uuid":"` + hex.EncodeToString(crashTempPlayerUUID[:]) +
		`","x":8,"y":64,"z":8,"health":2}]}`)

	playerPath := filepath.Join(cfg.WorldDir, playerFileName)
	entityPath := filepath.Join(cfg.WorldDir, entityFileName)
	playerTemp := filepath.Join(cfg.WorldDir, "."+playerFileName+".tmp-4711")
	entityTemp := filepath.Join(cfg.WorldDir, "."+entityFileName+".tmp-4712")
	for path, content := range map[string][]byte{
		playerPath: formalPlayers,
		playerTemp: tempPlayers,
		entityPath: formalEntities,
		entityTemp: tempEntities,
	} {
		if err := os.WriteFile(path, content, 0o644); err != nil {
			t.Fatal(err)
		}
	}

	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := instance.closeWorlds(); err != nil {
			t.Errorf("closeWorlds: %v", err)
		}
	}()

	record, ok := instance.playerDataSnapshot(crashPlayerUUID)
	if !ok {
		t.Fatal("正式 players.json 中的玩家没有被加载")
	}
	if record.Name != "Kept" || record.Health != 17 {
		t.Fatalf("加载到错误的玩家记录：%+v", record)
	}
	if _, ok := instance.playerDataSnapshot(crashTempPlayerUUID); ok {
		t.Fatal("残留的临时 players.json 被当成了存档")
	}

	instance.entityMu.Lock()
	mobs := make([]*mob, 0, len(instance.mobs))
	for _, m := range instance.mobs {
		mobs = append(mobs, m)
	}
	instance.entityMu.Unlock()
	if len(mobs) != 1 {
		t.Fatalf("从正式 entities.json 恢复的生物数 = %d，期望 1", len(mobs))
	}
	if mobs[0].Health != 7 {
		t.Fatalf("恢复的生物 health = %v，期望 7", mobs[0].Health)
	}
	for _, path := range []string{playerTemp, entityTemp} {
		if _, err := os.Stat(path); err != nil {
			t.Fatalf("残留临时文件不应被删除或改名：%v", err)
		}
	}
}

// TestSaveCrashCorruptPlayerFileReportsError 验证损坏的 players.json（例如掉电后
// 的空文件或半截内容）会返回可见错误，而不是被静默当成空存档，也不会在加载时
// 被覆盖——否则崩溃后唯一的可修复副本就丢了。
func TestSaveCrashCorruptPlayerFileReportsError(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	path := filepath.Join(cfg.WorldDir, playerFileName)
	corrupt := []byte(`{"players":[{"uuid":"11111111111111111111111111111111","name":"Tr`)
	if err := os.WriteFile(path, corrupt, 0o644); err != nil {
		t.Fatal(err)
	}

	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := instance.closeWorlds(); err != nil {
			t.Errorf("closeWorlds: %v", err)
		}
	}()
	// 错误必须可见（newServer 记录日志后继续运行，测试直接调用加载函数断言返回值）。
	if err := instance.loadPlayerData(); err == nil {
		t.Fatal("损坏的 players.json 必须返回错误")
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(after, corrupt) {
		t.Fatalf("加载失败时不应改写损坏的存档：%q", after)
	}
	if len(instance.playerData) != 0 {
		t.Fatalf("损坏的存档不应被解析出 %d 条记录", len(instance.playerData))
	}
	if _, err := os.Stat(filepath.Join(cfg.WorldDir, "."+playerFileName+".tmp-0")); !os.IsNotExist(err) {
		t.Fatalf("加载路径不应产生临时文件：%v", err)
	}
}

// TestSaveCrashCorruptEntityFileReportsError 验证损坏的 entities.json 同样返回
// 可见错误、不被静默重置为空实体列表，也不会在加载时被覆盖。
func TestSaveCrashCorruptEntityFileReportsError(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	path := filepath.Join(cfg.WorldDir, entityFileName)
	corrupt := []byte(`{"mobs":[{"type":"minecraft:zombie","x":8,"y":64,`)
	if err := os.WriteFile(path, corrupt, 0o644); err != nil {
		t.Fatal(err)
	}

	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := instance.closeWorlds(); err != nil {
			t.Errorf("closeWorlds: %v", err)
		}
	}()
	if err := instance.loadEntitiesFor(world.DimensionOverworld); err == nil {
		t.Fatal("损坏的 entities.json 必须返回错误")
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(after, corrupt) {
		t.Fatalf("加载失败时不应改写损坏的存档：%q", after)
	}
	instance.entityMu.Lock()
	mobs := len(instance.mobs)
	instance.entityMu.Unlock()
	if mobs != 0 {
		t.Fatalf("损坏的存档不应恢复出 %d 个生物", mobs)
	}
}

// copyServerWorldDir 把世界目录中的所有文件复制到 dst（模拟崩溃时刻的磁盘快照）。
func copyServerWorldDir(t *testing.T, src, dst string) {
	t.Helper()
	err := filepath.WalkDir(src, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if entry.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(target, content, 0o644)
	})
	if err != nil {
		t.Fatalf("复制世界目录失败：%v", err)
	}
}

// TestSaveCrashReopenWorldSnapshot 端到端验证“保存完成后进程被强杀”：
// 把未 Close 的世界目录原样复制成快照（并附上崩溃时可能残留的临时文件），
// 再用新的 Server 打开快照，玩家、实体与区块数据必须与保存时一致。
func TestSaveCrashReopenWorldSnapshot(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "CrashSnap")
	sess := findSession(t, instance, "CrashSnap")

	// 已提交数据：一个改动过的方块、一个生物、一名玩家的存档。
	// testGenerator 的地面在 y=64，因此 y=65 是空气，写入石头才能区分恢复结果。
	chunk, err := instance.testWorld().Chunk(0, 0)
	if err != nil {
		t.Fatal(err)
	}
	const markerY = 65
	chunk.SetBlockState(1, markerY, 1, world.StoneBlock)
	instance.testWorld().MarkDirty(chunk)
	spawnX, spawnY, spawnZ := instance.spawnPositionFor(world.DimensionOverworld)
	savedMob := instance.addMob(world.DimensionOverworld, mobZombie, spawnX+2, spawnY, spawnZ+2)
	savedMob.Health = 7
	savedMob.PersistenceRequired = true
	if err := instance.saveAllWorlds(); err != nil {
		t.Fatalf("保存区块失败：%v", err)
	}
	if err := instance.saveEntities(); err != nil {
		t.Fatalf("保存实体失败：%v", err)
	}
	if err := instance.saveAllPlayerData(); err != nil {
		t.Fatalf("保存玩家数据失败：%v", err)
	}

	// 崩溃时刻快照：保存已完成后复制世界目录，不调用 Close（不触发额外保存）。
	snapshot := t.TempDir()
	copyServerWorldDir(t, cfg.WorldDir, snapshot)
	for name, content := range map[string]string{
		"r.0.0.mca.journal.tmp":           "torn journal",
		"." + playerFileName + ".tmp-900": "{torn players",
		"." + entityFileName + ".tmp-901": "{torn entities",
	} {
		if err := os.WriteFile(filepath.Join(snapshot, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	// 收尾第一个实例（连接 -> Serve -> 世界），确保 Windows 上句柄释放。
	if err := conn.Close(); err != nil {
		t.Fatalf("关闭测试连接失败：%v", err)
	}
	waitPlayerOffline(t, instance, sess.uuid)
	if err := instance.closeWorlds(); err != nil {
		t.Fatalf("closeWorlds: %v", err)
	}
	world.ReleaseRegionHandlesUnder(cfg.WorldDir)

	cfgSnapshot := cfg
	cfgSnapshot.WorldDir = snapshot
	restored, err := newServer(cfgSnapshot, testGenerator{})
	if err != nil {
		t.Fatalf("用崩溃快照启动新服务器失败：%v", err)
	}
	t.Cleanup(func() {
		if err := restored.closeWorlds(); err != nil {
			t.Errorf("closeWorlds: %v", err)
		}
		world.ReleaseRegionHandlesUnder(snapshot)
	})

	// 玩家数据。
	record, ok := restored.playerDataSnapshot(sess.uuid)
	if !ok {
		t.Fatal("快照中的玩家数据没有恢复")
	}
	if record.Name != sess.name {
		t.Fatalf("恢复的玩家名 = %q，期望 %q", record.Name, sess.name)
	}
	// 实体数据。
	restored.entityMu.Lock()
	restoredMobs := make([]*mob, 0, len(restored.mobs))
	for _, m := range restored.mobs {
		restoredMobs = append(restoredMobs, m)
	}
	restored.entityMu.Unlock()
	if len(restoredMobs) != 1 {
		t.Fatalf("快照中的生物数 = %d，期望 1", len(restoredMobs))
	}
	if restoredMobs[0].Health != 7 || restoredMobs[0].Kind != mobZombie {
		t.Fatalf("恢复的生物 = kind %v health %v", restoredMobs[0].Kind, restoredMobs[0].Health)
	}
	// 区块数据（残留的 *.journal.tmp 不得影响读取）。
	restoredChunk, err := restored.testWorld().Chunk(0, 0)
	if err != nil {
		t.Fatalf("读取快照中的区块失败：%v", err)
	}
	if got := restoredChunk.GetBlockState(1, markerY, 1); got != world.StoneBlock {
		t.Fatalf("恢复的方块 = %d，期望石方块 %d", got, world.StoneBlock)
	}
	if got := restoredChunk.GetBlockState(0, 64, 0); got != world.GrassBlock {
		t.Fatalf("恢复的地形被破坏：草方块 = %d", got)
	}
}

// TestSaveEntitiesWritesCompleteFile 验证实体存档写入后是一个完整、可解析的正式
// 文件，且不留下固定名字的 .tmp 中间文件（写入走 writeAtomicFile：
// 临时文件 fsync 后再 rename，避免掉电后出现空文件/截断文件）。
func TestSaveEntitiesWritesCompleteFile(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := instance.closeWorlds(); err != nil {
			t.Errorf("closeWorlds: %v", err)
		}
	}()
	spawnX, spawnY, spawnZ := instance.spawnPositionFor(world.DimensionOverworld)
	m := instance.addMob(world.DimensionOverworld, mobZombie, spawnX+1, spawnY, spawnZ+1)
	m.Health = 9
	if err := instance.saveEntities(); err != nil {
		t.Fatalf("saveEntities: %v", err)
	}
	path := filepath.Join(cfg.WorldDir, entityFileName)
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("entities.json 缺失：%v", err)
	}
	var file entityFile
	if err := json.Unmarshal(content, &file); err != nil {
		t.Fatalf("entities.json 不完整：%v", err)
	}
	if len(file.Mobs) != 1 || file.Mobs[0].Health != 9 {
		t.Fatalf("entities.json 内容 = %+v", file.Mobs)
	}
	if _, err := os.Stat(path + ".tmp"); !os.IsNotExist(err) {
		t.Fatalf("写入后不应残留 %s.tmp：%v", entityFileName, err)
	}
	entries, err := os.ReadDir(cfg.WorldDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		name := entry.Name()
		if strings.Contains(name, entityFileName+".tmp") {
			t.Fatalf("写入后不应残留实体存档的临时文件：%s", name)
		}
	}
}
