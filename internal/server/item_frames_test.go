//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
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
