//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"testing"

	"gmcs/internal/item"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// Allay 飞行穿墙残差测试：朝掉落物飞行时必须沿空气路径绕开实心方块，
// 找不到路径时原地等待，不能走旧实现的直线穿墙回退。

// aiAllayFillStoneWall 在 x=wallX、z∈[zMin,zMax]、y∈[groundY+1,groundY+16]
// 填充石墙（16 格高，确保 A* 无法用飞越墙顶代替绕行）。
func aiAllayFillStoneWall(t *testing.T, instance *Server, groundY, wallX, zMin, zMax int) {
	t.Helper()
	gameWorld := instance.testWorld()
	for z := zMin; z <= zMax; z++ {
		for y := groundY + 1; y <= groundY+16; y++ {
			if !gameWorld.SetBlock(wallX, y, z, world.StoneBlock) {
				t.Fatalf("放置石墙方块失败：(%d,%d,%d)", wallX, y, z)
			}
		}
	}
}

// aiAllayCarveDoorway 在已建好的石墙上清出两格高（y=groundY+1..groundY+2）
// 的门洞：Allay 的身体占 2 格高，刚好能通过。
func aiAllayCarveDoorway(t *testing.T, instance *Server, groundY, wallX, doorZ int) {
	t.Helper()
	gameWorld := instance.testWorld()
	for y := groundY + 1; y <= groundY+2; y++ {
		if !gameWorld.SetBlock(wallX, y, doorZ, world.AirBlock) {
			t.Fatalf("清出门洞失败：(%d,%d,%d)", wallX, y, doorZ)
		}
	}
}

// aiAllayAssertBoxClear 断言 Allay 当前落脚方块（含 2 格高身体）全部为空气，
// 用于逐 tick 证明它没有进入实心墙。
func aiAllayAssertBoxClear(t *testing.T, instance *Server, gameWorld *world.World, allay *mob, tick int) {
	t.Helper()
	position := allayTestMove(instance, allay)
	bx, by, bz := int(math.Floor(position.x)), int(math.Floor(position.y)), int(math.Floor(position.z))
	if !instance.mobNodeClear(gameWorld, bx, by, bz, mobAllay) {
		t.Fatalf("第 %d tick：Allay 碰撞盒 (%d,%d,%d) 不是空气，位置 = (%.3f, %.3f, %.3f)",
			tick, bx, by, bz, position.x, position.y, position.z)
	}
}

// TestAiAllayFlightStopsBeforeSolidWall 直接验证新的飞行 helper：没有路径
// 且下一步落点被实心墙占用时必须原地等待，不能穿过墙体。
func TestAiAllayFlightStopsBeforeSolidWall(t *testing.T) {
	instance := newHopperTestServer(t)
	groundY := hopperTestPad(t, instance, 8, 8, 6)
	gameWorld := instance.testWorld()
	aiAllayFillStoneWall(t, instance, groundY, 10, 6, 10)
	if instance.mobNodeClear(gameWorld, 10, groundY+1, 8, mobAllay) {
		t.Fatal("测试墙体没有出现在 x=10")
	}
	allay := instance.addMob(world.DimensionOverworld, mobAllay, 8.5, float64(groundY+1), 8.5)
	if allay == nil {
		t.Fatal("生成 Allay 失败")
	}
	// 冷却保持为正以禁用 A*：本用例只测“没有路径 + 下一步不净空”的兜底，
	// 不能靠绕路通过（墙虽然 16 格高，但这里不想让 A* 参与）。
	instance.entityMu.Lock()
	allay.PathCooldown = 100
	instance.entityMu.Unlock()
	moved := false
	for tick := 0; tick < 20; tick++ {
		instance.entityMu.Lock()
		if instance.moveAllayFlightToward(gameWorld, allay, 13.5, float64(groundY+1), 8.5, allayFlySpeed) {
			moved = true
		}
		instance.entityMu.Unlock()
		position := allayTestMove(instance, allay)
		if position.x >= 10 {
			t.Fatalf("第 %d tick：Allay 穿过了 x=10 的实心墙，位置 = (%.3f, %.3f, %.3f)",
				tick+1, position.x, position.y, position.z)
		}
		aiAllayAssertBoxClear(t, instance, gameWorld, allay, tick+1)
	}
	if !moved {
		t.Fatal("Allay 没有向墙移动，测试没有覆盖阻挡边界")
	}
	if got := allayTestMove(instance, allay).x; math.Abs(got-9.75) > 1e-6 {
		t.Fatalf("Allay 停在 x=%v, want 9.75（墙前最后一个净空落点）", got)
	}
}

// TestAiAllayFlightRoutesThroughDoorway 验证物品在墙后时，Allay 会规划并
// 沿门洞绕行，多 tick 后从门洞接近并拾取物品，全程不进入实心方块。
func TestAiAllayFlightRoutesThroughDoorway(t *testing.T) {
	instance := newHopperTestServer(t)
	groundY := hopperTestPad(t, instance, 8, 8, 6)
	gameWorld := instance.testWorld()
	const (
		wallX = 10
		doorZ = 10
	)
	aiAllayFillStoneWall(t, instance, groundY, wallX, 0, 16)
	aiAllayCarveDoorway(t, instance, groundY, wallX, doorZ)
	allay := instance.addMob(world.DimensionOverworld, mobAllay, 8.5, float64(groundY+1), 8.5)
	if allay == nil {
		t.Fatal("生成 Allay 失败")
	}
	stick, err := item.FromName("minecraft:stick", 3)
	if err != nil {
		t.Fatal(err)
	}
	target := instance.spawnItem(world.DimensionOverworld, stick, 13.5, float64(groundY+1), 8.5, 0, 0, 0, 0)
	if target == nil {
		t.Fatal("生成掉落物失败")
	}
	throughDoor := false
	for tick := 0; tick < 160; tick++ {
		instance.tickMobs(nil)
		position := allayTestMove(instance, allay)
		if int(math.Floor(position.x)) == wallX && int(math.Floor(position.z)) == doorZ {
			throughDoor = true
		}
		aiAllayAssertBoxClear(t, instance, gameWorld, allay, tick+1)
		if !allayTestHeld(instance, allay).IsEmpty() {
			break
		}
	}
	held := allayTestHeld(instance, allay)
	if name, _ := registry.ItemName(held.ItemID); held.IsEmpty() || name != "minecraft:stick" || held.Count != 3 {
		t.Fatalf("Allay 没有拾取门洞后的整堆木棍（target=%d, held=%+v）", target.ID, held)
	}
	if !throughDoor {
		t.Fatal("Allay 没有经过 z=10 的门洞（可能绕到墙外或从墙顶飞过）")
	}
	if ground := allayTestGroundCount(instance, "minecraft:stick"); ground != 0 {
		t.Fatalf("拾取后地面木棍 = %d, want 0", ground)
	}
}

// TestAiAllayFlightKeepsDistanceFromEnclosedItem 验证目标被石壳完全封闭时
// Allay 不会为了拾取穿过方块，也不会凭空把物品收走。
func TestAiAllayFlightKeepsDistanceFromEnclosedItem(t *testing.T) {
	instance := newHopperTestServer(t)
	groundY := hopperTestPad(t, instance, 8, 8, 6)
	gameWorld := instance.testWorld()
	const (
		itemX = 13
		itemZ = 8
	)
	itemY := groundY + 1
	// 3×3×3 石壳，中心格留给物品；Allay 从外面最近也只能停在 1.75 格外。
	for x := itemX - 1; x <= itemX+1; x++ {
		for z := itemZ - 1; z <= itemZ+1; z++ {
			for y := itemY - 1; y <= itemY+1; y++ {
				if x == itemX && y == itemY && z == itemZ {
					continue
				}
				if !gameWorld.SetBlock(x, y, z, world.StoneBlock) {
					t.Fatalf("放置封闭石壳失败：(%d,%d,%d)", x, y, z)
				}
			}
		}
	}
	allay := instance.addMob(world.DimensionOverworld, mobAllay, 8.5, float64(itemY), 8.5)
	if allay == nil {
		t.Fatal("生成 Allay 失败")
	}
	stick, err := item.FromName("minecraft:stick", 2)
	if err != nil {
		t.Fatal(err)
	}
	// 物品正好生成在石壳中心。
	target := instance.spawnItem(world.DimensionOverworld, stick, float64(itemX)+0.5, float64(itemY), float64(itemZ)+0.5, 0, 0, 0, 0)
	if target == nil {
		t.Fatal("生成掉落物失败")
	}
	instance.tickMobs(nil)
	if got := allayTestTargetID(instance, allay); got != target.ID {
		t.Fatalf("Allay 目标 = %d, want 封闭物品 %d", got, target.ID)
	}
	for tick := 0; tick < 100; tick++ {
		instance.tickMobs(nil)
		position := allayTestMove(instance, allay)
		distance := math.Sqrt(
			(position.x-float64(itemX)-0.5)*(position.x-float64(itemX)-0.5) +
				(position.y-float64(itemY))*(position.y-float64(itemY)) +
				(position.z-float64(itemZ)-0.5)*(position.z-float64(itemZ)-0.5))
		if distance <= allayPickupReach {
			t.Fatalf("第 %d tick：Allay 穿壳接近到 %.3f 格，位置 = (%.3f, %.3f, %.3f)",
				tick+1, distance, position.x, position.y, position.z)
		}
		aiAllayAssertBoxClear(t, instance, gameWorld, allay, tick+1)
		if held := allayTestHeld(instance, allay); !held.IsEmpty() {
			t.Fatalf("Allay 拾取了被石壳封闭的物品：%+v", held)
		}
	}
}
