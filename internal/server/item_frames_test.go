//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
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
