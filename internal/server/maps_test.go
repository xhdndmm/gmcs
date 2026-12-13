//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

func newMapTestServer(t *testing.T) (*Server, config.Config) {
	t.Helper()
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = instance.closeWorlds() })
	return instance, cfg
}

// TestMapUpdatePacketLayout 验证 Map Item Data 的完整颜色补丁与玩家图标。
func TestMapUpdatePacketLayout(t *testing.T) {
	instance, _ := newMapTestServer(t)
	state := instance.createMap(world.DimensionOverworld, 0, 0)
	instance.mapMu.Lock()
	instance.renderMapLocked(state)
	instance.mapMu.Unlock()

	var buf bytes.Buffer
	player := &session{writer: &buf, server: instance}
	player.joined.Store(true)
	player.pose.Store(&playerPose{dim: world.DimensionOverworld, x: 0, y: 70, z: 0})
	player.uuid = [16]byte{1}
	instance.mu.Lock()
	instance.players[player.uuid] = player
	instance.mu.Unlock()
	filled, _ := item.FromName("minecraft:filled_map", 1)
	filled = filled.WithMapID(state.ID)
	// 玩家图标只属于携带同一地图的玩家（MapItemSavedData.carriedBy 语义）。
	player.inventory.Set(0, filled)
	instance.sendMapUpdate(player, filled)

	packet, err := protocol.ReadPacketWithCompression(&buf, compressionThreshold)
	if err != nil {
		t.Fatalf("读取地图包: %v", err)
	}
	id, offset, err := protocol.DecodeVarInt(packet)
	if err != nil || id != protocol.PlayPacketIDMapItemData {
		t.Fatalf("包 ID = %d (err=%v)", id, err)
	}
	mapID, size, err := protocol.DecodeVarInt(packet[offset:])
	if err != nil || mapID != state.ID {
		t.Fatalf("地图 ID = %d (err=%v)", mapID, err)
	}
	offset += size
	if packet[offset] != 0 {
		t.Fatalf("scale = %d, want 0", packet[offset])
	}
	offset++
	if packet[offset] != 0 {
		t.Fatalf("locked = %d, want 0", packet[offset])
	}
	offset++
	if packet[offset] != 1 {
		t.Fatalf("icons present = %d, want 1", packet[offset])
	}
	offset++
	iconCount, size, err := protocol.DecodeVarInt(packet[offset:])
	if err != nil || iconCount != 1 {
		t.Fatalf("icons = %d (err=%v), want 1", iconCount, err)
	}
	offset += size
	iconType, size, err := protocol.DecodeVarInt(packet[offset:])
	if err != nil || iconType != 0 {
		t.Fatalf("icon type = %d (err=%v), want 0", iconType, err)
	}
	offset += size + 3 // x/z/direction
	if packet[offset] != 0 {
		t.Fatalf("displayName present = %d, want 0", packet[offset])
	}
	offset++
	// patch：width、height、startX、startY、长度、颜色。
	if packet[offset] != mapFilePixels || packet[offset+1] != mapFilePixels ||
		packet[offset+2] != 0 || packet[offset+3] != 0 {
		t.Fatalf("patch 头 = %v, want [128 128 0 0]", packet[offset:offset+4])
	}
	offset += 4
	colorCount, size, err := protocol.DecodeVarInt(packet[offset:])
	if err != nil || colorCount != mapFilePixels*mapFilePixels {
		t.Fatalf("颜色数 = %d (err=%v)", colorCount, err)
	}
	offset += size
	if len(packet)-offset != mapFilePixels*mapFilePixels {
		t.Fatalf("颜色字节 = %d, want %d", len(packet)-offset, mapFilePixels*mapFilePixels)
	}
}

// TestUseEmptyMapCreatesFilledMap 验证空地图使用后变成带 map_id 的已填充地图。
func TestUseEmptyMapCreatesFilledMap(t *testing.T) {
	instance, _ := newMapTestServer(t)
	var buf bytes.Buffer
	player := &session{writer: &buf, server: instance}
	player.joined.Store(true)
	player.pose.Store(&playerPose{dim: world.DimensionOverworld, x: 3, y: 70, z: 4})
	empty, err := item.FromName("minecraft:map", 1)
	if err != nil {
		t.Fatal(err)
	}
	player.inventory.Set(0, empty)
	player.setSelectedHotbarSlot(0)
	if !instance.useMapItem(player, 0, empty) {
		t.Fatal("空地图使用未被处理")
	}
	stack := player.inventory.Get(0)
	name, _ := registry.ItemName(stack.ItemID)
	if name != "minecraft:filled_map" {
		t.Fatalf("使用后物品 = %s, want filled_map", name)
	}
	id, ok := stack.MapID()
	if !ok {
		t.Fatal("使用后缺少 map_id")
	}
	instance.mapMu.Lock()
	state := instance.maps[id]
	instance.mapMu.Unlock()
	if state == nil || state.CenterX != 3 || state.CenterZ != 4 {
		t.Fatalf("地图状态 = %+v, want center (3,4)", state)
	}
}

// TestMapPersistenceAndPostProcessing 验证 maps.json 往返、缩放与锁定。
func TestMapPersistenceAndPostProcessing(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	first, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	state := first.createMap(world.DimensionOverworld, 10, 20)
	state.Colors[0] = 42
	filled, _ := item.FromName("minecraft:filled_map", 1)
	filled = filled.WithMapID(state.ID)
	first.applyMapPostProcessing(nil, filled.WithMapPostProcessing(1))
	first.applyMapPostProcessing(nil, filled.WithMapPostProcessing(0))
	if err := first.saveMaps(); err != nil {
		t.Fatal(err)
	}
	_ = first.closeWorlds()

	second, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = second.closeWorlds() })
	second.mapMu.Lock()
	loaded := second.maps[state.ID]
	second.mapMu.Unlock()
	if loaded == nil {
		t.Fatal("重启后地图不存在")
	}
	if loaded.Scale != 1 || !loaded.Locked || loaded.CenterX != 10 || loaded.CenterZ != 20 || loaded.Colors[0] != 42 {
		t.Fatalf("地图往返 = %+v", loaded)
	}
}

// BenchmarkMapRender 测量 128×128 地图采样的热路径（不含首次区块生成）。
func BenchmarkMapRender(b *testing.B) {
	cfg := config.Default()
	cfg.WorldDir = b.TempDir()
	cfg.SpawnMonsters = false
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		b.Fatal(err)
	}
	defer func() { _ = instance.closeWorlds() }()
	state := instance.createMap(world.DimensionOverworld, 0, 0)
	instance.mapMu.Lock()
	instance.renderMapLocked(state)
	instance.mapMu.Unlock()
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		instance.mapMu.Lock()
		instance.renderMapLocked(state)
		instance.mapMu.Unlock()
	}
}
