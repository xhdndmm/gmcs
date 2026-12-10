//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/item"
)

// TestHopperMinecartTransfersToChestBelow 验证漏斗矿车在铁轨上把自身 5 格
// 库存向下方箱子推出，并遵守 8 tick 传送冷却。
func TestHopperMinecartTransfersToChestBelow(t *testing.T) {
	instance := newHopperTestServer(t)
	x, z := 8, 8
	groundY := hopperTestPad(t, instance, x, z, 4)
	railY := groundY + 1
	// 箱子在铁轨正下方，铁轨由箱子支撑（漏斗矿车按原版只向下方容器推出）。
	placeBlockAt(t, instance, x, groundY, z, "minecraft:chest")
	placeBlockAt(t, instance, x, railY, z, "minecraft:rail")
	cart := addTestMinecart(t, instance, x, railY, z, "minecraft:hopper_minecart")
	stone, err := item.FromName("minecraft:stone", 3)
	if err != nil {
		t.Fatal(err)
	}
	cart.Storage[0] = stone

	instance.tickVehicles(nil)
	chest := chestItemsAt(t, instance, x, groundY, z)
	if len(chest) == 0 || chest[0].ItemID != stone.ItemID || chest[0].Count != 1 {
		t.Fatalf("箱子内容 = %+v, want 1 个石头", chest)
	}
	instance.entityMu.Lock()
	cooldown := cart.TransferCooldown
	instance.entityMu.Unlock()
	if cooldown != hopperMoveItemSpeed {
		t.Fatalf("搬运后冷却 = %d, want %d", cooldown, hopperMoveItemSpeed)
	}

	// 冷却期间（8 tick 内）不再搬运；第 8 tick 冷却归零后才搬运第 2 个。
	for i := 0; i < hopperMoveItemSpeed-1; i++ {
		instance.tickVehicles(nil)
	}
	chest = chestItemsAt(t, instance, x, groundY, z)
	if chest[0].Count != 1 {
		t.Fatalf("冷却期间箱子数量 = %d, want 1", chest[0].Count)
	}
	instance.tickVehicles(nil)
	chest = chestItemsAt(t, instance, x, groundY, z)
	if chest[0].Count != 2 {
		t.Fatalf("冷却结束后箱子数量 = %d, want 2", chest[0].Count)
	}
}

// TestHopperMinecartPullsFromChestAbove 验证漏斗矿车从上方箱子吸入物品，
// 同样复用方块漏斗的 8 tick 冷却。
func TestHopperMinecartPullsFromChestAbove(t *testing.T) {
	instance := newHopperTestServer(t)
	x, z := 8, 8
	groundY := hopperTestPad(t, instance, x, z, 4)
	railY := groundY + 1
	placeBlockAt(t, instance, x, railY, z, "minecraft:rail")
	placeBlockAt(t, instance, x, railY+1, z, "minecraft:chest")
	stone, err := item.FromName("minecraft:stone", 2)
	if err != nil {
		t.Fatal(err)
	}
	setChestItems(t, instance, x, railY+1, z, []item.Stack{stone})
	cart := addTestMinecart(t, instance, x, railY, z, "minecraft:hopper_minecart")

	instance.tickVehicles(nil)
	instance.entityMu.Lock()
	count := cart.Storage[0].Count
	instance.entityMu.Unlock()
	if count != 1 {
		t.Fatalf("首次吸入后矿车数量 = %d, want 1", count)
	}
	for i := 0; i < hopperMoveItemSpeed-1; i++ {
		instance.tickVehicles(nil)
	}
	instance.entityMu.Lock()
	count = cart.Storage[0].Count
	instance.entityMu.Unlock()
	if count != 1 {
		t.Fatalf("冷却期间矿车数量 = %d, want 1", count)
	}
	instance.tickVehicles(nil)
	instance.entityMu.Lock()
	count = cart.Storage[0].Count
	instance.entityMu.Unlock()
	if count != 2 {
		t.Fatalf("冷却结束后矿车数量 = %d, want 2", count)
	}
}

// TestTntMinecartPrimesOnPoweredActivatorRail 验证 TNT 矿车只在通电激活
// 铁轨上点燃：矿车实体被移除并生成引信 80 tick 的 TNT，引信耗尽后沿既有
// tickTnts/explode 路径爆炸；断电激活铁轨不点燃。
func TestTntMinecartPrimesOnPoweredActivatorRail(t *testing.T) {
	instance := newHopperTestServer(t)
	if !instance.tntsEnabled {
		t.Fatal("TNT 系统未启用")
	}
	x, z := 8, 8
	groundY := hopperTestPad(t, instance, x, z, 4)
	railY := groundY + 1
	w := instance.testWorld()
	if !w.SetBlock(x, railY, z, railPackState(t, "minecraft:activator_rail", "north_south", true)) {
		t.Fatal("设置通电激活铁轨失败")
	}
	if !w.SetBlock(x+2, railY, z, railPackState(t, "minecraft:activator_rail", "north_south", false)) {
		t.Fatal("设置断电激活铁轨失败")
	}
	if !w.SetBlock(x-2, railY, z, railPackState(t, "minecraft:powered_rail", "north_south", true)) {
		t.Fatal("设置动力铁轨失败")
	}
	if !w.SetBlock(x, railY, z+2, railPackState(t, "minecraft:detector_rail", "north_south", true)) {
		t.Fatal("设置探测铁轨失败")
	}
	powered := addRailPackMinecart(instance, "minecraft:tnt_minecart", float64(x)+0.5, float64(railY), float64(z)+0.5, 0, 0)
	idle := addRailPackMinecart(instance, "minecraft:tnt_minecart", float64(x+2)+0.5, float64(railY), float64(z)+0.5, 0, 0)
	driven := addRailPackMinecart(instance, "minecraft:tnt_minecart", float64(x-2)+0.5, float64(railY), float64(z)+0.5, 0, 0)
	detected := addRailPackMinecart(instance, "minecraft:tnt_minecart", float64(x)+0.5, float64(railY), float64(z+2)+0.5, 0, 0)

	instance.tickVehicles(nil)
	instance.entityMu.Lock()
	_, poweredAlive := instance.vehicles[powered.ID]
	_, idleAlive := instance.vehicles[idle.ID]
	_, drivenAlive := instance.vehicles[driven.ID]
	_, detectedAlive := instance.vehicles[detected.ID]
	primedCount := len(instance.tnts)
	fuse := 0
	for _, tnt := range instance.tnts {
		fuse = tnt.Fuse
	}
	instance.entityMu.Unlock()
	if poweredAlive {
		t.Fatal("通电激活铁轨上的 TNT 矿车应被移除")
	}
	if !idleAlive {
		t.Fatal("断电激活铁轨上的 TNT 矿车不应被移除")
	}
	if !drivenAlive {
		t.Fatal("动力铁轨上的 TNT 矿车不应被点燃")
	}
	if !detectedAlive {
		t.Fatal("探测铁轨上的 TNT 矿车不应被点燃")
	}
	if primedCount != 1 || fuse != tntFuseTicks {
		t.Fatalf("点燃 TNT 数量=%d 引信=%d, want 1 个引信 %d", primedCount, fuse, tntFuseTicks)
	}

	// tickVehicles 只生成 TNT 实体；引信由 tickTnts 推进，80 tick 后爆炸并从
	// 活动表中移除（爆炸本身复用既有 explode 路径）。
	for i := 0; i < tntFuseTicks; i++ {
		instance.tickTnts(nil)
	}
	instance.entityMu.Lock()
	remaining := len(instance.tnts)
	instance.entityMu.Unlock()
	if remaining != 0 {
		t.Fatalf("引信耗尽后仍有 %d 个 TNT, want 0", remaining)
	}
}
