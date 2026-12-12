//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/world"
)

func newCartographyTestPlayer(instance *Server, buf *bytes.Buffer) *session {
	player := &session{writer: buf, server: instance}
	player.joined.Store(true)
	player.pose.Store(&playerPose{dim: world.DimensionOverworld, x: 0, y: 70, z: 0})
	return player
}

// readCartographyMapUpdate 读取一个 Map Item Data 包并返回前三个字段。
func readCartographyMapUpdate(t *testing.T, buf *bytes.Buffer) (mapID int32, scale int8, locked bool) {
	t.Helper()
	packet, err := protocol.ReadPacketWithCompression(buf, compressionThreshold)
	if err != nil {
		t.Fatalf("读取地图包: %v", err)
	}
	id, offset, err := protocol.DecodeVarInt(packet)
	if err != nil || id != protocol.PlayPacketIDMapItemData {
		t.Fatalf("包 ID = %d (err=%v), want %#x", id, err, protocol.PlayPacketIDMapItemData)
	}
	mapID, size, err := protocol.DecodeVarInt(packet[offset:])
	if err != nil {
		t.Fatalf("解析地图 ID: %v", err)
	}
	offset += size
	if offset+2 > len(packet) {
		t.Fatalf("地图包长度 = %d, want >= %d", len(packet), offset+2)
	}
	return mapID, int8(packet[offset]), packet[offset+1] != 0
}

// TestCartographyResultRespectsMapData 验证纸/玻璃板结果读取真实地图数据：
// 锁定后不能缩放或再次锁定，scale=max 时纸不出结果；空地图克隆不受影响。
func TestCartographyResultRespectsMapData(t *testing.T) {
	instance, _ := newMapTestServer(t)
	mapState := instance.createMap(world.DimensionOverworld, 0, 0)
	cartography := &cartographyState{server: instance}
	cartography.setInput(cartographyMapSlot, mustItem(t, "minecraft:filled_map", 1).WithMapID(mapState.ID))
	cartography.setInput(cartographyAdditionSlot, mustItem(t, "minecraft:paper", 1))

	// 未锁定且 scale=0：纸可缩放。
	result := cartography.result()
	if flag, ok := result.MapPostProcessing(); !ok || flag != 1 {
		t.Fatalf("纸的缩放标记 = %d (ok=%v), want 1", flag, ok)
	}

	instance.mapMu.Lock()
	mapState.Scale = mapMaxScale
	instance.mapMu.Unlock()
	if result := cartography.result(); !result.IsEmpty() {
		t.Fatalf("scale=max 时纸仍产生结果: %+v", result)
	}
	cartography.setInput(cartographyAdditionSlot, mustItem(t, "minecraft:glass_pane", 1))
	if result := cartography.result(); result.IsEmpty() {
		t.Fatal("scale=max 不应阻止锁定")
	}
	cartography.setInput(cartographyAdditionSlot, mustItem(t, "minecraft:paper", 1))

	instance.mapMu.Lock()
	mapState.Scale = 0
	mapState.Locked = true
	instance.mapMu.Unlock()
	if result := cartography.result(); !result.IsEmpty() {
		t.Fatalf("锁定地图的纸仍产生结果: %+v", result)
	}
	cartography.setInput(cartographyAdditionSlot, mustItem(t, "minecraft:glass_pane", 1))
	if result := cartography.result(); !result.IsEmpty() {
		t.Fatalf("已锁定地图再次锁定仍产生结果: %+v", result)
	}

	// 锁定不影响空地图克隆（保留原有克隆行为）。
	cartography.setInput(cartographyAdditionSlot, mustItem(t, "minecraft:map", 1))
	clone := cartography.result()
	if clone.Count != 2 {
		t.Fatalf("克隆数量 = %d, want 2", clone.Count)
	}
	if id, ok := clone.MapID(); !ok || id != mapState.ID {
		t.Fatalf("克隆 MapID = %d (ok=%v), want %d", id, ok, mapState.ID)
	}

	// 没有服务端地图数据时不能缩放/锁定（原版 getSavedData 为 null）。
	unknown := &cartographyState{server: instance}
	unknown.setInput(cartographyMapSlot, mustItem(t, "minecraft:filled_map", 1).WithMapID(mapState.ID+100))
	unknown.setInput(cartographyAdditionSlot, mustItem(t, "minecraft:paper", 1))
	if result := unknown.result(); !result.IsEmpty() {
		t.Fatalf("地图数据缺失时纸仍产生结果: %+v", result)
	}
}

// TestCartographyMapTakeAppliesAndSendsUpdate 验证取走缩放/锁定结果时写入
// MapState 并向取走者发送 Map Item Data，且结果物品不再携带 map_post_processing。
func TestCartographyMapTakeAppliesAndSendsUpdate(t *testing.T) {
	instance, _ := newMapTestServer(t)
	mapState := instance.createMap(world.DimensionOverworld, 0, 0)
	cartography := &cartographyState{server: instance}
	cartography.setInput(cartographyMapSlot, mustItem(t, "minecraft:filled_map", 1).WithMapID(mapState.ID))
	cartography.setInput(cartographyAdditionSlot, mustItem(t, "minecraft:paper", 1))
	result := cartography.result()
	if result.IsEmpty() {
		t.Fatal("未锁定地图 + 纸应产生缩放结果")
	}

	var buf bytes.Buffer
	player := newCartographyTestPlayer(instance, &buf)
	player.setCartography(cartography)
	clickResult := func() item.Stack {
		backing := cartographySlotBacking{player: player, state: cartography}
		working := snapshotBacking(backing)
		return instance.cartographyResultClick(player, backing, working, player.getCursor(), protocol.ContainerClick{
			Slot: cartographyResultSlot, Mode: protocol.ClickModePickup,
		})
	}
	cleaned := clickResult()
	if cleaned.Count != 1 {
		t.Fatalf("取走缩放结果数量 = %d, want 1", cleaned.Count)
	}
	if _, ok := cleaned.MapPostProcessing(); ok {
		t.Fatal("取走缩放结果后应移除 map_post_processing 组件")
	}
	instance.mapMu.Lock()
	scale := mapState.Scale
	instance.mapMu.Unlock()
	if scale != 1 {
		t.Fatalf("取走缩放结果后 Scale = %d, want 1", scale)
	}
	mapID, gotScale, locked := readCartographyMapUpdate(t, &buf)
	if mapID != mapState.ID || gotScale != 1 || locked {
		t.Fatalf("缩放更新包 = (id=%d, scale=%d, locked=%v), want (%d, 1, false)",
			mapID, gotScale, locked, mapState.ID)
	}

	cartography.setInput(cartographyMapSlot, mustItem(t, "minecraft:filled_map", 1).WithMapID(mapState.ID))
	cartography.setInput(cartographyAdditionSlot, mustItem(t, "minecraft:glass_pane", 1))
	result = cartography.result()
	if result.IsEmpty() {
		t.Fatal("未锁定地图 + 玻璃板应产生锁定结果")
	}
	cleaned = clickResult()
	if cleaned.Count != 1 {
		t.Fatalf("取走锁定结果数量 = %d, want 1", cleaned.Count)
	}
	if _, ok := cleaned.MapPostProcessing(); ok {
		t.Fatal("取走锁定结果后应移除 map_post_processing 组件")
	}
	instance.mapMu.Lock()
	locked = mapState.Locked
	scale = mapState.Scale
	instance.mapMu.Unlock()
	if !locked || scale != 1 {
		t.Fatalf("取走锁定结果后 Scale/Locked = %d/%v, want 1/true", scale, locked)
	}
	mapID, gotScale, locked = readCartographyMapUpdate(t, &buf)
	if mapID != mapState.ID || gotScale != 1 || !locked {
		t.Fatalf("锁定更新包 = (id=%d, scale=%d, locked=%v), want (%d, 1, true)",
			mapID, gotScale, locked, mapState.ID)
	}
}

// TestCartographyCloneSharesMapState 验证空地图克隆产生两份同 MapID 的结果，
// 取走后共享同一 MapState（不复制/重置颜色），maps.json 只保存一份状态，
// 缩放/锁定后两份地图读到相同数据。
func TestCartographyCloneSharesMapState(t *testing.T) {
	instance, cfg := newMapTestServer(t)
	mapState := instance.createMap(world.DimensionOverworld, 0, 0)
	instance.mapMu.Lock()
	mapState.Colors[0] = 42
	instance.mapMu.Unlock()

	cartography := &cartographyState{server: instance}
	cartography.setInput(cartographyMapSlot, mustItem(t, "minecraft:filled_map", 1).WithMapID(mapState.ID))
	cartography.setInput(cartographyAdditionSlot, mustItem(t, "minecraft:map", 1))
	result := cartography.result()
	if result.Count != 2 {
		t.Fatalf("克隆数量 = %d, want 2", result.Count)
	}
	if id, ok := result.MapID(); !ok || id != mapState.ID {
		t.Fatalf("克隆 MapID = %d (ok=%v), want %d", id, ok, mapState.ID)
	}

	// 走真实取走路径：两份地图进入光标，输入各消耗 1 张。
	player := newCartographyTestPlayer(instance, &bytes.Buffer{})
	player.setCartography(cartography)
	backing := cartographySlotBacking{player: player, state: cartography}
	working := snapshotBacking(backing)
	cursor := instance.cartographyResultClick(player, backing, working, player.getCursor(), protocol.ContainerClick{
		Slot: cartographyResultSlot, Mode: protocol.ClickModePickup,
	})
	if cursor.Count != 2 || cursor.ItemID != result.ItemID {
		t.Fatalf("取走克隆结果 = %+v, want 2 张 %d", cursor, result.ItemID)
	}
	if id, ok := cursor.MapID(); !ok || id != mapState.ID {
		t.Fatalf("取走克隆后 MapID = %d (ok=%v), want %d", id, ok, mapState.ID)
	}
	if !cartography.input(cartographyMapSlot).IsEmpty() || !cartography.input(cartographyAdditionSlot).IsEmpty() {
		t.Fatal("取走克隆结果后地图与空地图输入应各消耗 1 张")
	}

	// 两份地图是同一物品/同一 MapID，共享同一 MapState。
	first := cursor
	first.Count = 1
	second := cursor
	second.Count = 1
	instance.mapMu.Lock()
	colors0 := mapState.Colors[0]
	instance.mapMu.Unlock()
	if colors0 != 42 {
		t.Fatalf("取走克隆后颜色[0] = %d, want 42（颜色不应被复制或重置）", colors0)
	}

	// 一份地图缩放、另一份锁定：两处修改都落在同一 MapState 上。
	first = instance.applyMapPostProcessing(nil, first.WithMapPostProcessing(1))
	if _, ok := first.MapPostProcessing(); ok {
		t.Fatal("缩放后结果仍携带 map_post_processing 组件")
	}
	second = instance.applyMapPostProcessing(nil, second.WithMapPostProcessing(0))
	if _, ok := second.MapPostProcessing(); ok {
		t.Fatal("锁定后结果仍携带 map_post_processing 组件")
	}
	instance.mapMu.Lock()
	scale := mapState.Scale
	locked := mapState.Locked
	colors0 = mapState.Colors[0]
	instance.mapMu.Unlock()
	if scale != 1 || !locked || colors0 != 42 {
		t.Fatalf("共享地图状态 = (scale=%d, locked=%v, color=%d), want (1, true, 42)", scale, locked, colors0)
	}

	// 两份地图的 Map Item Data 都使用同一 ID 与同一缩放/锁定状态。
	for i, stack := range []item.Stack{first, second} {
		var buf bytes.Buffer
		updatePlayer := newCartographyTestPlayer(instance, &buf)
		instance.sendMapUpdate(updatePlayer, stack)
		mapID, gotScale, gotLocked := readCartographyMapUpdate(t, &buf)
		if mapID != mapState.ID || gotScale != 1 || !gotLocked {
			t.Fatalf("第 %d 份地图更新 = (id=%d, scale=%d, locked=%v), want (%d, 1, true)",
				i+1, mapID, gotScale, gotLocked, mapState.ID)
		}
	}

	// maps.json 只保存一份地图状态。
	if err := instance.saveMaps(); err != nil {
		t.Fatal(err)
	}
	content, err := os.ReadFile(filepath.Join(cfg.WorldDir, mapFileName))
	if err != nil {
		t.Fatal(err)
	}
	var file mapFile
	if err := json.Unmarshal(content, &file); err != nil {
		t.Fatal(err)
	}
	if len(file.Maps) != 1 || file.Maps[0].ID != mapState.ID {
		t.Fatalf("maps.json 地图数量 = %d, want 1 (id=%d)", len(file.Maps), mapState.ID)
	}
}
