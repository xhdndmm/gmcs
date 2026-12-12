//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"testing"

	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// F31 地图/制图台残差测试。
//
// 审计结果（基线 68d9615）：
//   - 候选 1 地图缩放已实现：制图台纸 + applyMapPostProcessing(SCALE) 修改
//     mapState.Scale，renderMapLocked 按 1<<scale 重采样；
//   - 候选 2 地图锁定已实现：玻璃板 + applyMapPostProcessing(LOCK) 写
//     mapState.Locked，sendMapUpdate 对锁定地图跳过重采样；
//   - 候选 3 地图克隆已实现：空地图作添加物时 result 复制为 2 份并共享
//     同一 MapID；
//   - 候选 4 玩家标记已实现（mapIconsLocked 下发 type=0 图标），但把同维度
//     所有玩家都当成标记来源，与原版 carriedBy 语义不符；
//   - 候选 5 多持有者更新/持久化已实现（tickMaps 周期刷新、saveMaps 原子
//     写入 maps.json）。
//
// 按“已实现则替换同子系统项”，本批补齐 5 个互不依赖的残差：
//  1. 玩家图标只来自携带同一地图的玩家（任意物品栏槽位，含副手）；
//  2. 没有携带者时显式发送空图标列表，清除客户端旧标记；
//  3. 制图台地图槽/结果只接受 filled_map，克隆同样要求服务端地图数据存在；
//  4. 缩放/锁定后向同一地图的所有携带者广播 Map Item Data；
//  5. 空地图转已填充地图时保留空地图的数据组件（原版 transmuteCopy 语义）。
//
// 测试名与新增辅助函数统一使用 f31Map 前缀，便于本批回归筛选。

// f31MapTestRegisterPlayer 把测试会话加入在线列表并刷新无锁快照；
// mapIconsLocked/playersCarryingMap 只从 playerSnapshot 读取玩家。
func f31MapTestRegisterPlayer(t *testing.T, instance *Server, player *session) {
	t.Helper()
	instance.mu.Lock()
	instance.players[player.uuid] = player
	instance.publishPlayersSnapshotLocked()
	instance.mu.Unlock()
	t.Cleanup(func() {
		instance.mu.Lock()
		if instance.players[player.uuid] == player {
			delete(instance.players, player.uuid)
		}
		instance.publishPlayersSnapshotLocked()
		instance.mu.Unlock()
	})
}

// f31MapTestPlayer 构造并注册一个位于主世界原点的测试会话。
func f31MapTestPlayer(t *testing.T, instance *Server, uuidByte byte, buf *bytes.Buffer) *session {
	t.Helper()
	player := &session{writer: buf, server: instance}
	player.uuid = [16]byte{uuidByte}
	player.joined.Store(true)
	player.pose.Store(&playerPose{dim: world.DimensionOverworld, x: 0, y: 70, z: 0})
	f31MapTestRegisterPlayer(t, instance, player)
	return player
}

// f31MapTestCarry 把一张指定 MapID 的已填充地图放入玩家物品栏槽位。
func f31MapTestCarry(t *testing.T, player *session, slot int, mapID int32) item.Stack {
	t.Helper()
	stack := mustItem(t, "minecraft:filled_map", 1).WithMapID(mapID)
	player.inventory.Set(slot, stack)
	return stack
}

// f31MapReadMapUpdate 读取并解析一个 Map Item Data 包的前半部分
// （mapId/scale/locked/icons），颜色补丁不解析。
func f31MapReadMapUpdate(t *testing.T, buf *bytes.Buffer) (mapID int32, scale int8, locked bool, icons []protocol.MapIcon, iconsPresent bool) {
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
	if offset+3 > len(packet) {
		t.Fatalf("地图包长度 = %d, 不足以容纳 scale/locked/icons", len(packet))
	}
	scale = int8(packet[offset])
	locked = packet[offset+1] != 0
	iconsPresent = packet[offset+2] != 0
	offset += 3
	if !iconsPresent {
		return mapID, scale, locked, nil, false
	}
	count, size, err := protocol.DecodeVarInt(packet[offset:])
	if err != nil || count < 0 {
		t.Fatalf("解析图标数量 = %d (err=%v)", count, err)
	}
	offset += size
	icons = make([]protocol.MapIcon, 0, count)
	for i := int32(0); i < count; i++ {
		iconType, size, err := protocol.DecodeVarInt(packet[offset:])
		if err != nil {
			t.Fatalf("解析图标类型: %v", err)
		}
		offset += size
		if offset+4 > len(packet) {
			t.Fatalf("图标 %d 数据不足: offset=%d len=%d", i, offset, len(packet))
		}
		icon := protocol.MapIcon{
			Type: iconType, X: int8(packet[offset]), Z: int8(packet[offset+1]),
			Direction: int8(packet[offset+2]),
		}
		offset += 3
		if packet[offset] != 0 {
			t.Fatalf("图标 %d 不应带显示名", i)
		}
		offset++
		icons = append(icons, icon)
	}
	return mapID, scale, locked, icons, iconsPresent
}

// TestF31MapIconsOnlyCarriers 验证玩家图标只来自携带同一地图的玩家：
// 同维度空手玩家与携带另一张地图的玩家都不应出现，快捷栏与副手携带同
// 一地图的玩家都应出现；图标位置/朝向按当前缩放与玩家朝向计算。
//
// 原版依据：MapItem.inventoryTick 对物品栏中每个已填充地图调用
// MapItemSavedData.tickCarriedBy，携带者集合（carriedBy）决定玩家标记。
func TestF31MapIconsOnlyCarriers(t *testing.T) {
	instance, _ := newMapTestServer(t)
	mapState := instance.createMap(world.DimensionOverworld, 0, 0)
	var buf bytes.Buffer
	viewer := f31MapTestPlayer(t, instance, 1, &buf)
	mapStack := f31MapTestCarry(t, viewer, item.SlotHotbarStart, mapState.ID)

	// 同维度但没有该地图的玩家、携带另一张地图的玩家，以及副手
	// 携带同一地图的玩家。
	f31MapTestPlayer(t, instance, 2, &bytes.Buffer{})
	other := f31MapTestPlayer(t, instance, 3, &bytes.Buffer{})
	f31MapTestCarry(t, other, item.SlotHotbarStart+1, mapState.ID+1)
	offhand := f31MapTestPlayer(t, instance, 4, &bytes.Buffer{})
	offhand.setPlayerPosition(2, 70, 0, 0, 0)
	f31MapTestCarry(t, offhand, item.SlotOffhand, mapState.ID)

	instance.sendMapUpdate(viewer, mapStack)
	_, _, _, icons, present := f31MapReadMapUpdate(t, &buf)
	if !present || len(icons) != 2 {
		t.Fatalf("玩家图标 = %+v (present=%v), want 快捷栏+副手两位携带者", icons, present)
	}
	// 地图中心 (0,0)、scale=0：base=-64；玩家 (0,0)/(2,0) → 像素
	// (64,64)/(66,64)；yaw=0（朝南）对应方向 8。
	positions := make(map[[2]int8]bool, len(icons))
	for _, icon := range icons {
		if icon.Type != 0 || icon.Direction != 8 {
			t.Fatalf("图标 = %+v, want type=0, direction=8", icon)
		}
		positions[[2]int8{icon.X, icon.Z}] = true
	}
	if !positions[[2]int8{64, 64}] || !positions[[2]int8{66, 64}] {
		t.Fatalf("图标位置 = %v, want (64,64) 与 (66,64)", positions)
	}
}

// TestF31MapIconsClearWhenNotCarried 验证地图没有携带者时，更新包显式
// 发送 present=true 的空图标列表，客户端据此清除旧标记。
//
// 原版依据：ClientboundMapItemDataPacket 的 decorations 是可选列表，空
// 列表表示当前没有玩家标记；省略该字段则会保留客户端上一次的标记。
func TestF31MapIconsClearWhenNotCarried(t *testing.T) {
	instance, _ := newMapTestServer(t)
	mapState := instance.createMap(world.DimensionOverworld, 0, 0)
	var buf bytes.Buffer
	// 不注册任何玩家：地图没有携带者，发送者也不携带该地图。
	viewer := &session{writer: &buf, server: instance}
	viewer.joined.Store(true)
	viewer.pose.Store(&playerPose{dim: world.DimensionOverworld, x: 0, y: 70, z: 0})
	mapStack := mustItem(t, "minecraft:filled_map", 1).WithMapID(mapState.ID)

	instance.sendMapUpdate(viewer, mapStack)
	_, _, _, icons, present := f31MapReadMapUpdate(t, &buf)
	if !present {
		t.Fatal("无携带者时 icons 必须 present=true（省略字段会保留客户端旧标记）")
	}
	if len(icons) != 0 {
		t.Fatalf("无携带者时图标 = %+v, want 0 个", icons)
	}
}

// TestF31MapCartographyInputValidation 验证制图台输入校验：
//   - 带 map_id 的纸不能放进地图槽，也不产生缩放/锁定/克隆结果；
//   - 地图槽接受带 map_id 的 filled_map，拒绝缺少 map_id 的 filled_map；
//   - 克隆和缩放/锁定一样要求服务端地图数据存在（原版 getSavedData 非空）。
func TestF31MapCartographyInputValidation(t *testing.T) {
	instance, _ := newMapTestServer(t)
	mapState := instance.createMap(world.DimensionOverworld, 0, 0)

	paper := mustItem(t, "minecraft:paper", 1).WithMapID(mapState.ID)
	cartography := &cartographyState{server: instance}
	cartography.setInput(cartographyMapSlot, paper)
	cartography.setInput(cartographyAdditionSlot, mustItem(t, "minecraft:glass_pane", 1))
	if result := cartography.result(); !result.IsEmpty() {
		t.Fatalf("带 map_id 的纸仍产生制图台结果: %+v", result)
	}
	backing := cartographySlotBacking{state: cartography}
	if backing.CanPlace(cartographyMapSlot, paper) {
		t.Fatal("地图槽不应接受带 map_id 的纸")
	}
	filled := mustItem(t, "minecraft:filled_map", 1).WithMapID(mapState.ID)
	if !backing.CanPlace(cartographyMapSlot, filled) {
		t.Fatal("地图槽应接受带 map_id 的已填充地图")
	}
	if backing.CanPlace(cartographyMapSlot, mustItem(t, "minecraft:filled_map", 1)) {
		t.Fatal("地图槽不应接受缺少 map_id 的已填充地图")
	}

	cartography.setInput(cartographyMapSlot, mustItem(t, "minecraft:filled_map", 1).WithMapID(mapState.ID+1000))
	cartography.setInput(cartographyAdditionSlot, mustItem(t, "minecraft:map", 1))
	if result := cartography.result(); !result.IsEmpty() {
		t.Fatalf("地图数据缺失时克隆仍产生结果: %+v", result)
	}

	cartography.setInput(cartographyMapSlot, filled)
	result := cartography.result()
	if result.Count != 2 {
		t.Fatalf("有效地图克隆数量 = %d, want 2", result.Count)
	}
	if id, ok := result.MapID(); !ok || id != mapState.ID {
		t.Fatalf("克隆 MapID = %d (ok=%v), want %d", id, ok, mapState.ID)
	}
}

// TestF31MapPostProcessingNotifiesAllCarriers 验证缩放/锁定后，除取走者外
// 所有携带同一地图的玩家都会收到 Map Item Data，未携带者不收到。
//
// 原版依据：MapItemSavedData 修改后 setDirty，由 ServerLevel 按 carriedBy
// 集合向每个持有者发送更新。
func TestF31MapPostProcessingNotifiesAllCarriers(t *testing.T) {
	instance, _ := newMapTestServer(t)
	mapState := instance.createMap(world.DimensionOverworld, 0, 0)
	var actorBuf, carrierBuf, outsiderBuf bytes.Buffer
	actor := f31MapTestPlayer(t, instance, 1, &actorBuf)
	carrier := f31MapTestPlayer(t, instance, 2, &carrierBuf)
	f31MapTestPlayer(t, instance, 3, &outsiderBuf)
	f31MapTestCarry(t, carrier, item.SlotMainStart, mapState.ID)

	stack := mustItem(t, "minecraft:filled_map", 1).WithMapID(mapState.ID).WithMapPostProcessing(1)
	cleaned := instance.applyMapPostProcessing(actor, stack)
	if _, ok := cleaned.MapPostProcessing(); ok {
		t.Fatal("应用缩放后仍携带 map_post_processing 组件")
	}
	instance.mapMu.Lock()
	scale := mapState.Scale
	instance.mapMu.Unlock()
	if scale != 1 {
		t.Fatalf("应用缩放后 Scale = %d, want 1", scale)
	}

	if id, gotScale, _ := readCartographyMapUpdate(t, &actorBuf); id != mapState.ID || gotScale != 1 {
		t.Fatalf("取走者更新 = (id=%d, scale=%d), want (%d, 1)", id, gotScale, mapState.ID)
	}
	if id, gotScale, _ := readCartographyMapUpdate(t, &carrierBuf); id != mapState.ID || gotScale != 1 {
		t.Fatalf("携带者更新 = (id=%d, scale=%d), want (%d, 1)", id, gotScale, mapState.ID)
	}
	if outsiderBuf.Len() != 0 {
		t.Fatalf("未携带地图的玩家收到 %d 字节更新，want 0", outsiderBuf.Len())
	}
}

// TestF31MapEmptyMapConversionKeepsComponents 验证空地图转已填充地图时保留
// 数据组件（自定义名称），并用新分配的 MapID 覆盖空地图上的伪造 map_id。
//
// 原版依据：MapItem.use 通过 transmuteCopy(Items.FILLED_MAP, 1) 生成结果，
// 空地图的组件补丁会复制到新物品，随后写入新的 MAP_ID。
func TestF31MapEmptyMapConversionKeepsComponents(t *testing.T) {
	instance, _ := newMapTestServer(t)
	var buf bytes.Buffer
	player := f31MapTestPlayer(t, instance, 1, &buf)
	empty := mustItem(t, "minecraft:map", 1)
	empty.CustomName = "藏宝图"
	empty = empty.WithMapID(4242)
	player.inventory.Set(0, empty)
	player.setSelectedHotbarSlot(0)

	if !instance.useMapItem(player, 0, empty) {
		t.Fatal("空地图使用未被处理")
	}
	filled := player.inventory.Get(0)
	name, ok := registry.ItemName(filled.ItemID)
	if !ok || name != "minecraft:filled_map" || filled.Count != 1 {
		t.Fatalf("转换结果 = %s×%d (ok=%v), want filled_map×1", name, filled.Count, ok)
	}
	if filled.CustomName != "藏宝图" {
		t.Fatalf("转换后 CustomName = %q, want 藏宝图（原版 transmuteCopy 保留组件）", filled.CustomName)
	}
	id, ok := filled.MapID()
	if !ok || id == 4242 {
		t.Fatalf("转换后 MapID = %d (ok=%v), want 新分配 ID != 4242", id, ok)
	}
	instance.mapMu.Lock()
	_, exists := instance.maps[id]
	instance.mapMu.Unlock()
	if !exists {
		t.Fatalf("转换后的 MapID %d 没有对应的服务端地图数据", id)
	}
}
