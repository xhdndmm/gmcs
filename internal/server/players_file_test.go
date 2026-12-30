//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
)

// readSavedPlayer 从 players.json 读取指定玩家的记录（测试辅助，避免直接访问会话物品栏）。
func readSavedPlayer(t *testing.T, worldDir string, uuid [16]byte) playerRecord {
	t.Helper()
	content, err := os.ReadFile(filepath.Join(worldDir, playerFileName))
	if err != nil {
		t.Fatal(err)
	}
	var file playerFile
	if err := json.Unmarshal(content, &file); err != nil {
		t.Fatal(err)
	}
	want := hex.EncodeToString(uuid[:])
	for _, record := range file.Players {
		if record.UUID == want {
			return record
		}
	}
	t.Fatalf("players.json 中没有 UUID %s 的记录", want)
	return playerRecord{}
}

// waitPlayerOffline 等待玩家会话结束并落盘（退出路径先保存数据，再注销会话）。
func waitPlayerOffline(t *testing.T, instance *Server, uuid [16]byte) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		instance.mu.Lock()
		_, online := instance.players[uuid]
		instance.mu.Unlock()
		if !online {
			if _, saved := instance.playerDataSnapshot(uuid); saved {
				return
			}
		}
		if time.Now().After(deadline) {
			t.Fatal("等待玩家数据保存超时")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// TestPlayerDataSavedOnDisconnect 验证玩家退出时会保存位置/生命/游戏模式/物品栏，
// 重新连接后状态被恢复，且不会重复发放初始物品。
func TestPlayerDataSavedOnDisconnect(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.ViewDistance = 2 // 与 joinServer 内部设置一致（同一 cfg 值在重连时复用）
	// 初始物品支持数量：首次加入会发放 stone×42，重连时应原样保留（不重复发放）。
	cfg.StartingItems = []string{"minecraft:stone*42"}
	instance, conn := joinServer(t, cfg, "Saver")
	addr := conn.RemoteAddr().String()

	sess := findSession(t, instance, "Saver")
	sess.setPlayerPosition(200.5, 66, -120.5, 90, 10)
	sess.stateMu.Lock()
	sess.health = 13
	sess.food = 7
	sess.saturation = 2.5
	sess.stateMu.Unlock()
	sess.gameMode.Store(uint32(config.GameModeCreative))

	if err := conn.Close(); err != nil {
		t.Fatal(err)
	}
	waitPlayerOffline(t, instance, sess.uuid)

	// 磁盘记录应包含位置/状态与首次加入发放的 stone×42。
	record := readSavedPlayer(t, cfg.WorldDir, sess.uuid)
	if math.Abs(record.X-200.5) > 1e-6 || math.Abs(record.Y-66) > 1e-6 || math.Abs(record.Z-(-120.5)) > 1e-6 ||
		math.Abs(float64(record.Yaw-90)) > 1e-6 || math.Abs(float64(record.Pitch-10)) > 1e-6 {
		t.Fatalf("位置记录不符：%+v", record)
	}
	if record.Health != 13 || record.Food != 7 || record.GameMode != "creative" {
		t.Fatalf("状态记录不符：%+v", record)
	}
	if len(record.Inventory) != 1 || record.Inventory[0].Slot != item.SlotHotbarStart ||
		record.Inventory[0].Item != "minecraft:stone" || record.Inventory[0].Count != 42 {
		t.Fatalf("物品栏记录不符：%+v", record.Inventory)
	}

	// 重连前修改初始物品配置：恢复逻辑不应再发放（否则下次落盘会变成 dirt×3）。
	instance.config.StartingItems = []string{"minecraft:dirt*3"}
	conn2 := joinAt(t, cfg, addr, "Saver")
	sess2 := findSession(t, instance, "Saver")
	x, y, z, yaw, pitch := sess2.playerPosition()
	if math.Abs(x-200.5) > 1e-6 || math.Abs(y-66) > 1e-6 || math.Abs(z-(-120.5)) > 1e-6 ||
		math.Abs(float64(yaw-90)) > 1e-6 || math.Abs(float64(pitch-10)) > 1e-6 {
		t.Fatalf("位置未恢复：(%v,%v,%v) yaw=%v pitch=%v", x, y, z, yaw, pitch)
	}
	sess2.stateMu.Lock()
	health, food := sess2.health, sess2.food
	sess2.stateMu.Unlock()
	gameMode := sess2.gameModeID()
	if health != 13 || food != 7 || gameMode != uint8(config.GameModeCreative) {
		t.Fatalf("状态未恢复：health=%v food=%v gameMode=%v", health, food, gameMode)
	}

	// 再次断开并读取磁盘记录：物品栏应仍是 stone×42，证明没有重复发放初始物品。
	if err := conn2.Close(); err != nil {
		t.Fatal(err)
	}
	waitPlayerOffline(t, instance, sess2.uuid)
	record = readSavedPlayer(t, cfg.WorldDir, sess2.uuid)
	if len(record.Inventory) != 1 || record.Inventory[0].Item != "minecraft:stone" || record.Inventory[0].Count != 42 {
		t.Fatalf("恢复后物品栏被改动：%+v", record.Inventory)
	}
}

// TestRestoredInventorySentToClient 验证重连（恢复存档）时服务器会把完整物品栏
// 随进入世界的内容包下发：此前恢复的玩家只写回服务端状态、不发送槽位，客户端
// 物品栏一直显示为空，直到点击某个槽位才逐个“冒出来”。
func TestRestoredInventorySentToClient(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.ViewDistance = 2
	cfg.StartingItems = []string{"minecraft:stone*42"}
	instance, conn := joinServer(t, cfg, "Ghost")
	addr := conn.RemoteAddr().String()
	sess := findSession(t, instance, "Ghost")

	if err := conn.Close(); err != nil {
		t.Fatal(err)
	}
	waitPlayerOffline(t, instance, sess.uuid)

	var content []byte
	conn2 := joinAt(t, cfg, addr, "Ghost", func(id int32, payload []byte) {
		if id == protocol.PlayPacketIDContainerSetContent {
			content = payload
		}
	})
	defer conn2.Close()

	if content == nil {
		t.Fatal("恢复存档的玩家进入世界时未收到物品栏内容包")
	}
	windowID, slots := containerContent(t, content)
	if windowID != protocol.PlayerInventoryWindowID {
		t.Fatalf("窗口编号 = %d, want %d", windowID, protocol.PlayerInventoryWindowID)
	}
	if len(slots) != playerMenuSlots {
		t.Fatalf("窗口 0 槽位数 = %d, want %d", len(slots), playerMenuSlots)
	}
	stoneID, err := registry.ItemID("minecraft:stone")
	if err != nil {
		t.Fatal(err)
	}
	// 窗口 0 布局：36 是快捷栏 0（初始物品发放到该槽位）。
	if stack := slots[36]; stack.ID != stoneID || stack.Count != 42 {
		t.Fatalf("快捷栏 0 = %+v, want 42 石头", stack)
	}
	if stack := containerContentCarried(t, content); stack.Count != 0 {
		t.Fatalf("光标 = %+v, want 空", stack)
	}
}

// TestPlayerDeadStatePersists 验证死亡状态会保存：断开重连后仍处于死亡状态
// （生命 0），发送重生请求后才恢复。
func TestPlayerDeadStatePersists(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.ViewDistance = 2 // 与 joinServer 内部设置一致（重连时复用）
	instance, conn := joinServer(t, cfg, "DeadSaver")
	addr := conn.RemoteAddr().String()
	sess := findSession(t, instance, "DeadSaver")

	// 击杀玩家（最高伤害类型 mob_attack）。
	if !instance.damagePlayer(sess, maxPlayerHealth, "Zombie", -1, instance.mobAttackDamageTypeID, nil) {
		t.Fatal("lethal damage should apply")
	}
	if !sess.isDead() {
		t.Fatal("伤害后玩家应处于死亡状态")
	}

	// 不发重生请求直接断开：重新连接应保持死亡。
	if err := conn.Close(); err != nil {
		t.Fatal(err)
	}
	waitPlayerOffline(t, instance, sess.uuid)
	record := readSavedPlayer(t, cfg.WorldDir, sess.uuid)
	if !record.Dead {
		t.Fatalf("磁盘记录应为死亡状态：%+v", record)
	}

	conn2 := joinAt(t, cfg, addr, "DeadSaver")
	sess2 := findSession(t, instance, "DeadSaver")
	if !sess2.isDead() {
		t.Fatal("重连后应保持死亡状态")
	}
	if health, _, _ := sess2.healthStatus(); health != 0 {
		t.Fatalf("重连后生命值 = %v, want 0", health)
	}

	// 发送重生请求（Client Command 0）：恢复满生命。
	respawn := protocol.AppendVarInt(nil, protocol.PlayServerboundPacketIDClientCommand)
	respawn = protocol.AppendVarInt(respawn, 0)
	if err := protocol.WritePacketWithCompression(conn2, respawn, compressionThreshold); err != nil {
		t.Fatal(err)
	}
	expectPlayPacket(t, conn2, protocol.PlayPacketIDRespawn)
	deadline := time.Now().Add(5 * time.Second)
	for sess2.isDead() {
		if time.Now().After(deadline) {
			t.Fatal("重连后重生请求未生效")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if health, _, _ := sess2.healthStatus(); health != maxPlayerHealth {
		t.Fatalf("重生后生命值 = %v, want %v", health, maxPlayerHealth)
	}
}

// readPlayerFileRecord 从磁盘读取指定玩家的记录（文件不存在或损坏时返回 false）。
func readPlayerFileRecord(path string, uuid [16]byte) (playerRecord, bool) {
	content, err := os.ReadFile(path)
	if err != nil {
		return playerRecord{}, false
	}
	var file playerFile
	if err := json.Unmarshal(content, &file); err != nil {
		return playerRecord{}, false
	}
	want := hex.EncodeToString(uuid[:])
	for _, record := range file.Players {
		if record.UUID == want {
			return record, true
		}
	}
	return playerRecord{}, false
}

// TestPlayerPeriodicAutosave 验证周期自动保存会把在线玩家的最新位置写入磁盘。
func TestPlayerPeriodicAutosave(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.ViewDistance = 2
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	instance.keepAliveInterval = time.Hour
	instance.tickInterval = 0
	instance.chunkUnloadInterval = time.Hour
	instance.playerAutosaveInterval = 50 * time.Millisecond
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	serveResult := make(chan error, 1)
	go func() { serveResult <- instance.Serve(ctx, listener) }()
	t.Cleanup(func() {
		cancel()
		select {
		case <-serveResult:
		case <-time.After(5 * time.Second):
			t.Error("服务器未在超时内关闭")
		}
	})

	conn := joinAt(t, cfg, listener.Addr().String(), "AutoSaver")
	t.Cleanup(func() { _ = conn.Close() })
	sess := findSession(t, instance, "AutoSaver")
	moveX, moveZ := 12.5, -8.25
	sess.setPlayerPosition(moveX, 66, moveZ, 180, 5)

	// 等待周期保存把新位置写入磁盘（首次保存可能仍是出生点记录）。
	path := filepath.Join(cfg.WorldDir, playerFileName)
	deadline := time.Now().Add(5 * time.Second)
	for {
		if record, ok := readPlayerFileRecord(path, sess.uuid); ok &&
			math.Abs(record.X-moveX) < 1e-6 && math.Abs(record.Z-moveZ) < 1e-6 && !record.Dead {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("等待周期自动保存超时")
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// TestLoadPlayerDataRejectsCorruptFile 验证损坏的 players.json 会返回错误（服务器记录日志后继续运行）。
func TestLoadPlayerDataRejectsCorruptFile(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer instance.testWorld().Close()
	if err := os.WriteFile(filepath.Join(cfg.WorldDir, playerFileName), []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := instance.loadPlayerData(); err == nil {
		t.Fatal("损坏的 players.json 应返回错误")
	}
}

// TestSelectedHotbarSlotPersists 验证选中的快捷栏槽位随 players.json 保存，
// 并在重连后通过 Set Held Slot 包下发给客户端（原版 SelectedItemSlot 行为）。
func TestSelectedHotbarSlotPersists(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.ViewDistance = 2 // 与 joinServer 内部设置一致（重连时复用）
	instance, conn := joinServer(t, cfg, "Hotbar")
	addr := conn.RemoteAddr().String()
	sess := findSession(t, instance, "Hotbar")

	sess.setSelectedHotbarSlot(5)
	if err := conn.Close(); err != nil {
		t.Fatal(err)
	}
	waitPlayerOffline(t, instance, sess.uuid)

	record := readSavedPlayer(t, cfg.WorldDir, sess.uuid)
	if record.SelectedSlot != 5 {
		t.Fatalf("保存的选中槽位 = %d, want 5", record.SelectedSlot)
	}

	// 重连：服务端恢复槽位并通过 Set Held Slot 告知客户端。
	var heldSlot int32 = -1
	conn2 := joinAt(t, cfg, addr, "Hotbar", func(id int32, payload []byte) {
		if id != protocol.PlayPacketIDSetHeldSlot {
			return
		}
		_, offset, err := protocol.DecodeVarInt(payload) // 跳过包 ID
		if err != nil {
			return
		}
		if value, _, err := protocol.DecodeVarInt(payload[offset:]); err == nil {
			heldSlot = value
		}
	})
	defer conn2.Close()
	if heldSlot != 5 {
		t.Fatalf("重连后的 Set Held Slot = %d, want 5", heldSlot)
	}
	if got := findSession(t, instance, "Hotbar").selectedHotbarSlot(); got != 5 {
		t.Fatalf("重连后会话槽位 = %d, want 5", got)
	}
}

// TestEnvironmentStatePersists 验证氧气、着火、疲劳度与饥饿计时随 players.json
// 保存并在重连后恢复（对应原版 playerdata 的 Air/Fire/foodExhaustionLevel/
// foodTickTimer）。
func TestEnvironmentStatePersists(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.ViewDistance = 2 // 与 joinServer 内部设置一致（重连时复用）
	instance, conn := joinServer(t, cfg, "EnvSaver")
	addr := conn.RemoteAddr().String()
	sess := findSession(t, instance, "EnvSaver")

	sess.air.Store(120)
	sess.fireTicks.Store(45)
	sess.stateMu.Lock()
	sess.exhaustion = 2.5
	sess.foodTimer = 33
	sess.stateMu.Unlock()

	if err := conn.Close(); err != nil {
		t.Fatal(err)
	}
	waitPlayerOffline(t, instance, sess.uuid)

	record := readSavedPlayer(t, cfg.WorldDir, sess.uuid)
	if record.Air == nil || *record.Air != 120 {
		t.Fatalf("保存的氧气 = %v, want 120", record.Air)
	}
	if record.FireTicks != 45 {
		t.Fatalf("保存的着火 tick = %d, want 45", record.FireTicks)
	}
	if math.Abs(float64(record.Exhaustion-2.5)) > 1e-6 {
		t.Fatalf("保存的疲劳度 = %v, want 2.5", record.Exhaustion)
	}
	if record.FoodTimer != 33 {
		t.Fatalf("保存的饥饿计时 = %d, want 33", record.FoodTimer)
	}

	conn2 := joinAt(t, cfg, addr, "EnvSaver")
	defer conn2.Close()
	sess2 := findSession(t, instance, "EnvSaver")
	if got := sess2.air.Load(); got != 120 {
		t.Fatalf("重连后氧气 = %d, want 120", got)
	}
	if got := sess2.fireTicks.Load(); got != 45 {
		t.Fatalf("重连后着火 tick = %d, want 45", got)
	}
	sess2.stateMu.Lock()
	exhaustion, foodTimer := sess2.exhaustion, sess2.foodTimer
	sess2.stateMu.Unlock()
	if math.Abs(float64(exhaustion-2.5)) > 1e-6 || foodTimer != 33 {
		t.Fatalf("重连后疲劳度/饥饿计时 = %v/%d, want 2.5/33", exhaustion, foodTimer)
	}

	// 没有呼吸附魔时，保存的 360 点氧气应在读取时 clamp 到 300
	// （原版 setAirSupply → clamp 到 getMaxAirSupply）。
	sess2.air.Store(maxStoredAir)
	if err := conn2.Close(); err != nil {
		t.Fatal(err)
	}
	waitPlayerOffline(t, instance, sess2.uuid)
	conn3 := joinAt(t, cfg, addr, "EnvSaver")
	defer conn3.Close()
	if got := findSession(t, instance, "EnvSaver").air.Load(); got != maxPlayerAir {
		t.Fatalf("无呼吸附魔时重连氧气 = %d, want %d", got, maxPlayerAir)
	}
}

func TestPlayerFrozenTicksSaveAndRestore(t *testing.T) {
	player := &session{}
	player.ticksFrozen.Store(37)
	data, err := json.Marshal(playerRecordFromSession(player))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		data string
		want int32
	}{
		{"saved", string(data), 37},
		{"legacy", "{}", 0},
		{"negative", `{"ticks_frozen":-1}`, 0},
		{"above maximum", `{"ticks_frozen":2147483647}`, mobFreezeTicksRequired},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var record playerRecord
			if err := json.Unmarshal([]byte(tc.data), &record); err != nil {
				t.Fatal(err)
			}
			restored := &session{}
			restored.applyPlayerRecord(record)
			if got := restored.ticksFrozen.Load(); got != tc.want {
				t.Fatalf("restored frozen ticks = %d, want %d", got, tc.want)
			}
		})
	}
}

func TestPlayersFileAtomicWriteAndCrashRecovery(t *testing.T) {
	worldDir := t.TempDir()
	cfg := config.Default()
	cfg.WorldDir = worldDir
	s1, err := New(cfg)
	if err != nil {
		t.Fatalf("New s1: %v", err)
	}
	var uid [16]byte
	uid[0] = 0xAB
	s1.playerDataMu.Lock()
	s1.playerData = map[[16]byte]playerRecord{
		uid: {UUID: fmt.Sprintf("%x", uid), Name: "CrashSurvivor", Health: 18, X: 12, Y: 64, Z: -4},
	}
	if err := s1.writePlayerFileLocked(); err != nil {
		s1.playerDataMu.Unlock()
		t.Fatalf("writePlayerFileLocked: %v", err)
	}
	s1.playerDataMu.Unlock()

	playerPath := filepath.Join(worldDir, playerFileName)
	backupPath := playerPath + saveBackupSuffix
	if _, err := os.Stat(backupPath); err != nil {
		t.Fatalf("players.json.bak 未生成：%v", err)
	}

	// 模拟 SIGKILL：残留 .players.json.tmp-* 临时文件 + 正式 players.json 被截断损坏。
	staleTmp := filepath.Join(worldDir, ".players.json.tmp-sigkill")
	if err := os.WriteFile(staleTmp, []byte(`{"players":[`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(playerPath, []byte(`{"players":[corrupt`), 0o644); err != nil {
		t.Fatal(err)
	}

	s2, err := New(cfg)
	if err != nil {
		t.Fatalf("New s2: %v", err)
	}
	if err := s2.loadPlayerData(); err != nil {
		t.Fatalf("loadPlayerData 应从 .bak 自动恢复：%v", err)
	}
	if _, err := os.Stat(staleTmp); err != nil {
		t.Fatalf("只读加载不应误删残留临时文件：%v", err)
	}
	s2.playerDataMu.Lock()
	rec, ok := s2.playerData[uid]
	s2.playerDataMu.Unlock()
	if !ok || rec.Name != "CrashSurvivor" || rec.Health != 18 {
		t.Fatalf("恢复的玩家记录 = %+v, ok=%v, want CrashSurvivor health=18", rec, ok)
	}
}
