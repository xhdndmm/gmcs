//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// TestItemFramePlacementUseAndAttack 验证展示框放置、空手旋转、放入物品和
// 攻击掉落。
func TestItemFramePlacementUseAndAttack(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "Framer")
	defer conn.Close()
	player := findSession(t, instance, "Framer")
	x, y, z := instance.spawnPositionFor(world.DimensionOverworld)
	w := instance.testWorld()
	for dy := 0; dy < 2; dy++ {
		for dz := 0; dz < 2; dz++ {
			w.SetBlock(int(x)+2, int(y)+dy, int(z)+dz, world.StoneBlock)
			w.SetBlock(int(x)+3, int(y)+dy, int(z)+dz, world.AirBlock)
		}
	}
	frameItem, err := item.FromName("minecraft:item_frame", 1)
	if err != nil {
		t.Fatal(err)
	}
	player.inventory.Set(player.selectedHotbarSlot(), frameItem)
	if !instance.tryPlaceItemFrame(player, w, player.dimensionID(), protocol.UseItemOn{
		X: int(x) + 2, Y: int(y), Z: int(z), Direction: 5,
	}, w.BlockAt(int(x)+2, int(y), int(z))) {
		t.Fatal("展示框放置失败")
	}
	instance.entityMu.Lock()
	var id int32
	for frameID := range instance.frames {
		id = frameID
	}
	frame := instance.frames[id]
	instance.entityMu.Unlock()
	if id == 0 || frame.Direction != 5 {
		t.Fatalf("frame = %+v", frame)
	}
	// 空手右键旋转。
	player.inventory.Set(player.selectedHotbarSlot(), item.Empty())
	if !instance.tryUseItemFrame(player, id, 0) {
		t.Fatal("空手旋转失败")
	}
	// 放入物品。
	stack, err := item.FromName("minecraft:stone", 1)
	if err != nil {
		t.Fatal(err)
	}
	player.inventory.Set(player.selectedHotbarSlot(), stack)
	// 展示框已经有旋转，但放入物品仍应成功。
	if !instance.tryUseItemFrame(player, id, 0) {
		t.Fatal("放入物品失败")
	}
	instance.entityMu.Lock()
	gotItem := frame.ItemID
	instance.entityMu.Unlock()
	if gotItem == 0 {
		t.Fatal("展示框内容物为空")
	}
	if !instance.tryAttackItemFrame(player, id) {
		t.Fatal("攻击展示框失败")
	}
	instance.entityMu.Lock()
	_, exists := instance.frames[id]
	instance.entityMu.Unlock()
	if exists {
		t.Fatal("攻击后展示框仍存在")
	}
}

// TestGlowItemFramePlacementAndDrop 验证发光展示框使用独立实体类型，
// 并且破坏后掉落发光展示框而不是普通展示框。
func TestGlowItemFramePlacementAndDrop(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "GlowFramer")
	defer conn.Close()
	player := findSession(t, instance, "GlowFramer")
	x, y, z := instance.spawnPositionFor(world.DimensionOverworld)
	w := instance.testWorld()
	for dy := 0; dy < 2; dy++ {
		for dz := 0; dz < 2; dz++ {
			w.SetBlock(int(x)+2, int(y)+dy, int(z)+dz, world.StoneBlock)
			w.SetBlock(int(x)+3, int(y)+dy, int(z)+dz, world.AirBlock)
		}
	}
	glowItem, err := item.FromName("minecraft:glow_item_frame", 1)
	if err != nil {
		t.Fatal(err)
	}
	player.inventory.Set(player.selectedHotbarSlot(), glowItem)
	if !instance.tryPlaceItemFrame(player, w, player.dimensionID(), protocol.UseItemOn{
		X: int(x) + 2, Y: int(y), Z: int(z), Direction: 5,
	}, w.BlockAt(int(x)+2, int(y), int(z))) {
		t.Fatal("发光展示框放置失败")
	}
	instance.entityMu.Lock()
	var frame *frameEntity
	for _, candidate := range instance.frames {
		frame = candidate
	}
	if frame == nil || !frame.Glow {
		instance.entityMu.Unlock()
		t.Fatalf("发光展示框实体 = %+v", frame)
	}
	id := frame.ID
	instance.entityMu.Unlock()
	packets := instance.framePackets(frame)
	if len(packets) == 0 || instance.glowItemFrameTypeID == 0 {
		t.Fatal("发光展示框没有生成 Add Entity 包或缺少实体类型")
	}
	// Add Entity 包的实体类型位于 UUID 之后；重新编码一次用于断言。
	add := protocol.EncodeAddEntity(frame.ID, frame.UUID, instance.glowItemFrameTypeID,
		frame.X, frame.Y, frame.Z, 0, 0, 0, 0, 0)
	if string(add) != string(packets[0]) {
		t.Fatal("发光展示框没有使用 glow_item_frame 实体类型")
	}
	if !instance.tryAttackItemFrame(player, id) {
		t.Fatal("攻击发光展示框失败")
	}
	instance.entityMu.Lock()
	defer instance.entityMu.Unlock()
	found := false
	for _, dropped := range instance.items {
		if name, ok := registry.ItemName(dropped.Stack.ItemID); ok && name == "minecraft:glow_item_frame" {
			found = true
		}
	}
	if !found {
		t.Fatal("发光展示框没有掉落 glow_item_frame")
	}
}

// TestItemFramePersistence 验证展示框的位置、朝向、旋转、内容物和发光
// 标记随 entities.json 往返；不依赖世界生成，避免 Windows 临时目录句柄噪声。
func TestItemFramePersistence(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	stoneID, err := registry.ItemID("minecraft:stone")
	if err != nil {
		t.Fatal(err)
	}
	first := &Server{
		config: cfg, itemFrameTypeID: 1, glowItemFrameTypeID: 2,
		frames: map[int32]*frameEntity{
			7: {
				ID: 7, Dim: world.DimensionOverworld, X: 12.5, Y: 64, Z: -3.5,
				ItemID: stoneID, Direction: 5, Rotation: 3, Glow: true,
			},
		},
	}
	first.entityIDs.Add(7)
	if err := first.saveEntities(); err != nil {
		t.Fatal(err)
	}
	content, err := os.ReadFile(first.entityFilePath(world.DimensionOverworld))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(content), "item_frames") || !strings.Contains(string(content), "glow") {
		t.Fatalf("entities.json 未保存展示框：%s", content)
	}
	second := &Server{config: cfg, itemFrameTypeID: 1, glowItemFrameTypeID: 2}
	if err := second.loadEntitiesFor(world.DimensionOverworld); err != nil {
		t.Fatal(err)
	}
	if len(second.frames) != 1 {
		t.Fatalf("恢复展示框 = %d, want 1", len(second.frames))
	}
	for _, frame := range second.frames {
		if frame.X != 12.5 || frame.Y != 64 || frame.Z != -3.5 ||
			frame.Direction != 5 || frame.Rotation != 3 || !frame.Glow || frame.ItemID != stoneID {
			t.Fatalf("恢复展示框 = %+v", frame)
		}
	}
}

// TestFramePacketsMetadataIndices 验证展示框生成/迟到跟踪下发的元数据索引与
// 类型：8 = HangingEntity 朝向（Direction=12）、9 = ItemFrame 物品
// （item_stack=7）、10 = ItemFrame 旋转（varint=1）。旧版 8=ItemStack、
// 9=VarInt 会让 1.21.11 客户端把物品当朝向解析而断线。
func TestFramePacketsMetadataIndices(t *testing.T) {
	stoneID, err := registry.ItemID("minecraft:stone")
	if err != nil {
		t.Fatal(err)
	}
	instance := &Server{itemFrameTypeID: 1}
	frame := &frameEntity{
		ID: 4, UUID: newEntityUUID(), X: 1, Y: 2, Z: 3,
		Direction: 2, Rotation: 5, ItemID: stoneID,
	}
	packets := instance.framePackets(frame)
	if len(packets) != 4 {
		t.Fatalf("展示框包数量 = %d，want 4（Add + 朝向 + 物品 + 旋转）", len(packets))
	}
	type metadataEntry struct {
		index    int32
		dataType int32
		value    int32
	}
	want := []metadataEntry{
		{index: protocol.EntityMetadataHangingDirectionIndex, dataType: protocol.EntityMetadataDirectionType, value: int32(frame.Direction)},
		{index: protocol.EntityMetadataItemFrameItemIndex, dataType: 7},
		{index: protocol.EntityMetadataItemFrameRotationIndex, dataType: 1, value: int32(frame.Rotation)},
	}
	for i, wantEntry := range want {
		packet := packets[i+1]
		packetID, used, err := protocol.DecodeVarInt(packet)
		if err != nil || packetID != protocol.PlayPacketIDEntityMetadata {
			t.Fatalf("第 %d 个元数据包 id = %#x (err=%v)", i+1, packetID, err)
		}
		packet = packet[used:]
		entityID, used, err := protocol.DecodeVarInt(packet)
		if err != nil || entityID != frame.ID {
			t.Fatalf("第 %d 个元数据包实体 = %d (err=%v)，want %d", i+1, entityID, err, frame.ID)
		}
		packet = packet[used:]
		index, used, err := protocol.DecodeVarInt(packet)
		if err != nil || index != wantEntry.index {
			t.Fatalf("第 %d 个元数据索引 = %d (err=%v)，want %d", i+1, index, err, wantEntry.index)
		}
		if index == protocol.EntityMetadataItemStackIndex && wantEntry.dataType == 7 {
			t.Fatal("展示框物品仍使用物品实体（minecraft:item）的索引 8")
		}
		packet = packet[used:]
		dataType, used, err := protocol.DecodeVarInt(packet)
		if err != nil || dataType != wantEntry.dataType {
			t.Fatalf("第 %d 个元数据类型 = %d (err=%v)，want %d", i+1, dataType, err, wantEntry.dataType)
		}
		if wantEntry.dataType == 1 {
			packet = packet[used:]
			value, _, err := protocol.DecodeVarInt(packet)
			if err != nil || value != wantEntry.value {
				t.Fatalf("第 %d 个元数据值 = %d (err=%v)，want %d", i+1, value, err, wantEntry.value)
			}
		}
	}
}

func TestItemFrameLegacyTagFullComponentMappingAndSlotSync(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer instance.closeWorlds()

	instance.spawnGeneratedFrame(world.PendingEntity{
		Dim:    world.DimensionOverworld,
		Type:   "minecraft:item_frame",
		X:      2.5,
		Y:      65,
		Z:      2.5,
		Facing: "north",
		NBT: `{Item:{id:"minecraft:diamond_sword",Count:1b,tag:{` +
			`display:{Name:"Excalibur"},Damage:12,RepairCost:4,` +
			`Enchantments:[{id:"minecraft:sharpness",lvl:5s}],` +
			`Unbreakable:1b,CustomModelData:77}}}`,
	})

	instance.entityMu.Lock()
	var frame *frameEntity
	for _, f := range instance.frames {
		frame = f
		break
	}
	instance.entityMu.Unlock()
	if frame == nil {
		t.Fatal("expected generated item frame")
	}
	stack := frameItemStack(frame)
	if stack.CustomName != "Excalibur" || stack.Damage != 12 || stack.RepairCost != 4 {
		t.Fatalf("mapped fields = name:%q dmg:%d repair:%d", stack.CustomName, stack.Damage, stack.RepairCost)
	}
	sharpID, ok := registry.EnchantmentID("minecraft:sharpness")
	if !ok || stack.EnchantmentLevel(sharpID) != 5 {
		t.Fatalf("sharpness level = %d, want 5", stack.EnchantmentLevel(sharpID))
	}
	rawCustom, hasCustom := stack.Component(0)
	if !hasCustom || !bytes.Contains(rawCustom, []byte("Unbreakable")) || !bytes.Contains(rawCustom, []byte("CustomModelData")) {
		t.Fatalf("legacy custom_data missing: has=%v data=%q", hasCustom, string(rawCustom))
	}
	// 槽位同步编码应完整包含自定义名、耐久、铁砧惩罚与原始组件。
	slotBytes := stack.AppendSlot(nil)
	if !bytes.Contains(slotBytes, []byte("Excalibur")) {
		t.Fatal("slot sync bytes missing CustomName")
	}
	packets := instance.framePackets(frame)
	foundSlot := false
	for _, pkt := range packets {
		if bytes.Contains(pkt, slotBytes) {
			foundSlot = true
			break
		}
	}
	if !foundSlot {
		t.Fatal("framePackets did not embed full slot component payload")
	}

	// 验证旧式 Potion 与 StoredEnchantments 映射。
	potionStack, err := parseMobEquipmentStack(`{id:"minecraft:potion",Count:1b,tag:{Potion:"minecraft:healing"}}`)
	if err != nil {
		t.Fatal(err)
	}
	healID, _ := registry.PotionIDByName("minecraft:healing")
	if potionStack.PotionID != healID+1 {
		t.Fatalf("legacy Potion = %d, want %d", potionStack.PotionID, healID+1)
	}
	bookStack, err := parseMobEquipmentStack(`{id:"minecraft:enchanted_book",Count:1b,tag:{StoredEnchantments:[{id:"minecraft:mending",lvl:1s}]}}`)
	if err != nil {
		t.Fatal(err)
	}
	mendID, _ := registry.EnchantmentID("minecraft:mending")
	if bookStack.EnchantmentLevel(mendID) != 1 {
		t.Fatalf("legacy StoredEnchantments mending = %d, want 1", bookStack.EnchantmentLevel(mendID))
	}
}
