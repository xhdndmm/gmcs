//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// decodeEndermanCarriedMetadata 解析 Set Entity Data 包并返回索引、类型与值。
func decodeEndermanCarriedMetadata(t *testing.T, packet []byte) (index uint8, dataType, state int32) {
	t.Helper()
	offset := 0
	packetID, size, err := protocol.DecodeVarInt(packet[offset:])
	if err != nil || packetID != protocol.PlayPacketIDEntityMetadata {
		t.Fatalf("packet id = %#x, err=%v", packetID, err)
	}
	offset += size
	if _, size, err = protocol.DecodeVarInt(packet[offset:]); err != nil {
		t.Fatalf("entity id decode: %v", err)
	}
	offset += size
	index = packet[offset]
	offset++
	if dataType, size, err = protocol.DecodeVarInt(packet[offset:]); err != nil {
		t.Fatalf("metadata type decode: %v", err)
	} else {
		offset += size
	}
	if state, size, err = protocol.DecodeVarInt(packet[offset:]); err != nil {
		t.Fatalf("metadata value decode: %v", err)
	} else {
		offset += size
	}
	if offset >= len(packet) || packet[offset] != 0xFF {
		t.Fatalf("metadata terminator missing at %d", offset)
	}
	return index, dataType, state
}

// TestEndermanPickupOnlyHoldableAndMetadata 验证末影人只拾取
// #minecraft:enderman_holdable 方块、保存默认状态并发送 DATA_CARRY_STATE。
func TestEndermanPickupOnlyHoldableAndMetadata(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer instance.testWorld().Close()

	spawnX, spawnY, spawnZ := instance.spawnPositionFor(world.DimensionOverworld)
	m := instance.addMob(world.DimensionOverworld, mobEnderman, spawnX, spawnY, spawnZ)
	if m == nil {
		t.Fatal("addMob 失败")
	}
	w := instance.testWorld()
	tx, ty, tz := int(math.Floor(m.X))+2, int(math.Floor(m.Y)), int(math.Floor(m.Z))
	stone, ok := registry.BlockStateIDs["minecraft:stone"]
	if !ok {
		t.Fatal("缺少石头状态")
	}
	dirt, ok := registry.BlockStateIDs["minecraft:dirt"]
	if !ok {
		t.Fatal("缺少泥土状态")
	}
	if !endermanHoldableState(dirt) || endermanHoldableState(stone) || endermanHoldableState(world.AirBlock) {
		t.Fatal("enderman_holdable 标签判定错误")
	}
	if !w.SetBlock(tx, ty, tz, stone) {
		t.Fatal("放置石头失败")
	}

	instance.entityMu.Lock()
	var changes []pendingEndermanBlockChange
	for i := 0; i < 4096; i++ {
		if _, picked := instance.tickEndermanCarry(w, m, &changes); picked {
			instance.entityMu.Unlock()
			t.Fatal("末影人拾取了不在 enderman_holdable 标签内的石头")
		}
	}
	instance.entityMu.Unlock()
	if got := w.BlockAt(tx, ty, tz); got != stone {
		t.Fatalf("石头被非标签拾取路径改变为 %d", got)
	}

	if !w.SetBlock(tx, ty, tz, dirt) {
		t.Fatal("放置泥土失败")
	}
	var env mobEnvironment
	instance.entityMu.Lock()
	for i := 0; i < 100_000; i++ {
		var picked bool
		env, picked = instance.tickEndermanCarry(w, m, &changes)
		if picked {
			break
		}
	}
	carried := m.CarriedBlock
	instance.entityMu.Unlock()
	if carried != dirt {
		t.Fatal("末影人没有拾取视线内的泥土")
	}
	if got := w.BlockAt(tx, ty, tz); got != world.AirBlock {
		t.Fatalf("被拾取方块状态 = %d, want air", got)
	}
	if len(env.packets) != 1 {
		t.Fatalf("拾取元数据包数量 = %d", len(env.packets))
	}
	index, dataType, state := decodeEndermanCarriedMetadata(t, env.packets[0])
	if index != protocol.EntityMetadataEndermanCarriedBlockIndex ||
		dataType != protocol.EntityMetadataOptionalBlockStateType || state != int32(dirt) {
		t.Fatalf("DATA_CARRY_STATE index=%d type=%d state=%d", index, dataType, state)
	}
}

// TestEndermanPickupRespectsMobGriefing 验证 mobGriefing=false 时不拾取方块。
func TestEndermanPickupRespectsMobGriefing(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer instance.testWorld().Close()

	spawnX, spawnY, spawnZ := instance.spawnPositionFor(world.DimensionOverworld)
	m := instance.addMob(world.DimensionOverworld, mobEnderman, spawnX, spawnY, spawnZ)
	w := instance.testWorld()
	tx, ty, tz := int(math.Floor(m.X))+2, int(math.Floor(m.Y)), int(math.Floor(m.Z))
	dirt := registry.BlockStateIDs["minecraft:dirt"]
	if !w.SetBlock(tx, ty, tz, dirt) {
		t.Fatal("放置泥土失败")
	}
	instance.rules.mobGriefing.Store(false)

	instance.entityMu.Lock()
	var changes []pendingEndermanBlockChange
	for i := 0; i < 4096; i++ {
		if _, picked := instance.tickEndermanCarry(w, m, &changes); picked {
			instance.entityMu.Unlock()
			t.Fatal("mobGriefing=false 时仍拾取了方块")
		}
	}
	instance.entityMu.Unlock()
	if got := w.BlockAt(tx, ty, tz); got != dirt {
		t.Fatalf("mobGriefing=false 时方块状态 = %d", got)
	}
}

// TestEndermanCarriedBlockMetadataAndPersistence 验证 DATA_CARRY_STATE 随
// 生成/跟踪元数据补发，并在 entities.json 中往返。
func TestEndermanCarriedBlockMetadataAndPersistence(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	first, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	spawnX, spawnY, spawnZ := first.spawnPositionFor(world.DimensionOverworld)
	m := first.addMob(world.DimensionOverworld, mobEnderman, spawnX, spawnY, spawnZ)
	dirt := registry.BlockStateIDs["minecraft:dirt"]
	first.entityMu.Lock()
	m.CarriedBlock = dirt
	first.entityMu.Unlock()

	var found bool
	for _, packet := range mobMetadataPackets(m) {
		packetID, _, err := protocol.DecodeVarInt(packet)
		if err != nil || packetID != protocol.PlayPacketIDEntityMetadata {
			continue
		}
		if index, dataType, state := decodeEndermanCarriedMetadata(t, packet); index ==
			protocol.EntityMetadataEndermanCarriedBlockIndex && dataType ==
			protocol.EntityMetadataOptionalBlockStateType && state == int32(dirt) {
			found = true
		}
	}
	if !found {
		t.Fatal("跟踪元数据缺少 DATA_CARRY_STATE")
	}
	if err := first.saveEntities(); err != nil {
		t.Fatal(err)
	}
	if err := first.testWorld().Close(); err != nil {
		t.Fatal(err)
	}

	second, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer second.testWorld().Close()
	second.entityMu.Lock()
	var restored *mob
	for _, candidate := range second.mobs {
		if candidate.Kind == mobEnderman {
			restored = candidate
		}
	}
	second.entityMu.Unlock()
	if restored == nil {
		t.Fatal("读档后未恢复末影人")
	}
	if restored.CarriedBlock != dirt {
		t.Fatalf("恢复的携带方块 = %d, want %d", restored.CarriedBlock, dirt)
	}
}

// TestEndermanDropsCarriedBlockOnDeath 验证死亡时按方块战利品表掉落携带方块
// （原版 dropCustomDeathLoot），并清空 DATA_CARRY_STATE。
func TestEndermanDropsCarriedBlockOnDeath(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer instance.testWorld().Close()

	spawnX, spawnY, spawnZ := instance.spawnPositionFor(world.DimensionOverworld)
	m := instance.addMob(world.DimensionOverworld, mobEnderman, spawnX, spawnY, spawnZ)
	dirt := registry.BlockStateIDs["minecraft:dirt"]
	instance.entityMu.Lock()
	m.CarriedBlock = dirt
	m.Dead = true
	instance.entityMu.Unlock()

	instance.tickMobs(nil)

	instance.entityMu.Lock()
	carried := m.CarriedBlock
	var foundDirt bool
	for _, e := range instance.items {
		if name, ok := registry.ItemName(e.Stack.ItemID); ok && name == "minecraft:dirt" {
			foundDirt = true
		}
	}
	instance.entityMu.Unlock()
	if carried != 0 {
		t.Fatalf("死亡后 CarriedBlock = %d, want 0", carried)
	}
	if !foundDirt {
		t.Fatal("死亡末影人未按方块战利品表掉落泥土")
	}
}
