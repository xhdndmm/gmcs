//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"testing"

	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// f46Path 前缀的寻路残差测试：木门/栅栏门/活板门的可通行节点、开门交互、
// 开门代价与通过后的关门策略。地表 A* 与 3D 网格的基础行为见
// f32_path_test.go，寻路算法的开门代价参数见 world/pathfind_f46_test.go。

const (
	f46PathPadX = 8
	f46PathPadZ = 8
)

// f46PathTrapdoorStates 返回测试用的活板门状态：关闭的下半格/上半格与打开。
func f46PathTrapdoorStates(t *testing.T) (bottomClosed, topClosed, open uint16) {
	t.Helper()
	closed, ok := registry.PlacementTrapdoors["minecraft:oak_trapdoor"]
	if !ok {
		t.Fatal("缺少橡木活板门注册表")
	}
	opened, ok := registry.PlacementTrapdoorsOpen["minecraft:oak_trapdoor"]
	if !ok {
		t.Fatal("缺少橡木活板门打开状态")
	}
	return closed[0][0], closed[1][0], opened[0][0]
}

// TestF46PathTrapdoorVerticalRules 验证活板门按上下通行规则处理：
//   - 关闭的下半格是 3/16 高的底板，可行走节点（站立面为板顶）；
//   - 关闭的上半格贴在格子顶部，身体高度净空不足，脚部及以上阻挡；
//   - 打开状态是竖直薄板，占满整格高度，同样阻挡；
//   - 站在关闭的上半格板上时它是地面而不是障碍。
func TestF46PathTrapdoorVerticalRules(t *testing.T) {
	instance := newHopperTestServer(t)
	w := instance.testWorld()
	groundY := hopperTestPad(t, instance, f46PathPadX, f46PathPadZ, 4)
	x, z := f46PathPadX, f46PathPadZ
	feet := float64(groundY + 1)
	m := &mob{Kind: mobZombie, Dim: world.DimensionOverworld,
		X: float64(x) + 0.5, Y: feet, Z: float64(z) + 0.5}
	bottomClosed, topClosed, open := f46PathTrapdoorStates(t)

	if !w.SetBlock(x, groundY+1, z, bottomClosed) {
		t.Fatal("放置关闭的下半格活板门失败")
	}
	if gy, ok := instance.mobPathGrid(w, m)(x, z); !ok || gy != groundY+1 {
		t.Fatalf("关闭的下半格活板门节点 = (%d, %v), want (%d, true)", gy, ok, groundY+1)
	}
	if ground, ok := instance.mobGroundY(w, m, x, z, m.Y); !ok || math.Abs(ground-(feet+trapdoorSlabHeight)) > 1e-9 {
		t.Fatalf("关闭的下半格活板门地面 = (%v, %v), want (%v, true)", ground, ok, feet+trapdoorSlabHeight)
	}

	if !w.SetBlock(x, groundY+1, z, topClosed) {
		t.Fatal("放置关闭的上半格活板门失败")
	}
	if gy, ok := instance.mobPathGrid(w, m)(x, z); ok {
		t.Fatalf("关闭的上半格活板门不应可作为通行节点，feet = %d", gy)
	}
	if ground, ok := instance.mobGroundY(w, m, x, z, m.Y); ok {
		t.Fatalf("关闭的上半格活板门应阻挡身体高度，groundY = %v", ground)
	}

	if !w.SetBlock(x, groundY+1, z, open) {
		t.Fatal("放置打开的活板门失败")
	}
	if gy, ok := instance.mobPathGrid(w, m)(x, z); ok {
		t.Fatalf("打开的活板门竖直板应阻挡，feet = %d", gy)
	}
	if ground, ok := instance.mobGroundY(w, m, x, z, m.Y); ok {
		t.Fatalf("打开的活板门应阻挡，groundY = %v", ground)
	}

	// 站在关闭的上半格板上：活板门在脚下，网格与地面都应通过。
	if !w.SetBlock(x, groundY+1, z, world.AirBlock) {
		t.Fatal("清理活板门失败")
	}
	if !w.SetBlock(x, groundY, z, world.AirBlock) || !w.SetBlock(x, groundY-1, z, world.StoneBlock) {
		t.Fatal("准备上半格活板门支撑失败")
	}
	if !w.SetBlock(x, groundY, z, topClosed) {
		t.Fatal("放置地面活板门失败")
	}
	standing := &mob{Kind: mobZombie, Dim: world.DimensionOverworld,
		X: float64(x) + 0.5, Y: float64(groundY + 1), Z: float64(z) + 0.5}
	if gy, ok := instance.mobPathGrid(w, standing)(x, z); !ok || gy != groundY+1 {
		t.Fatalf("站在上半格活板门上时节点 = (%d, %v), want (%d, true)", gy, ok, groundY+1)
	}
	if ground, ok := instance.mobGroundY(w, standing, x, z, standing.Y); !ok || ground != float64(groundY+1) {
		t.Fatalf("站在上半格活板门上时地面 = (%v, %v), want (%d, true)", ground, ok, groundY+1)
	}
}

// TestF46PathStepsOntoTrapdoor 验证关闭的下半格活板门是 3/16 高的台阶：
// 相邻地平面上的生物可以直接迈上去（而不是被当成一格高的完整方块）。
func TestF46PathStepsOntoTrapdoor(t *testing.T) {
	instance := newHopperTestServer(t)
	w := instance.testWorld()
	groundY := hopperTestPad(t, instance, f46PathPadX, f46PathPadZ, 4)
	x, z := f46PathPadX, f46PathPadZ
	feet := float64(groundY + 1)
	bottomClosed, _, _ := f46PathTrapdoorStates(t)
	if !w.SetBlock(x, groundY+1, z, bottomClosed) {
		t.Fatal("放置关闭的下半格活板门失败")
	}
	m := &mob{Kind: mobZombie, Dim: world.DimensionOverworld,
		X: float64(x-1) + 0.5, Y: feet, Z: float64(z) + 0.5}
	if !instance.tryMoveMob(w, m, float64(x)+0.5, float64(z)+0.5) {
		t.Fatal("生物应能迈上 3/16 高的活板门")
	}
	if math.Abs(m.Y-(feet+trapdoorSlabHeight)) > 1e-9 {
		t.Fatalf("迈上活板门后脚部 = %v, want %v", m.Y, feet+trapdoorSlabHeight)
	}
}

// TestF46PathDoorCapabilityAndOpenableGrid 验证开门能力集合与开门代价网格：
// 村民/流浪商人/卫道士/猪灵会开门，僵尸不会；铁门对任何生物都不可通行、
// 也不计入开门代价；已打开的木门不再需要付开门代价。
func TestF46PathDoorCapabilityAndOpenableGrid(t *testing.T) {
	instance := newHopperTestServer(t)
	w := instance.testWorld()
	groundY := hopperTestPad(t, instance, f46PathPadX, f46PathPadZ, 4)
	x, z := f46PathPadX, f46PathPadZ
	feet := float64(groundY + 1)
	for _, kind := range []mobKind{mobVillager, mobWanderingTrader, mobVindicator, mobPiglin} {
		if !mobOpensDoors(kind) {
			t.Fatalf("生物 %v 应具备开门能力", kind)
		}
	}
	for _, kind := range []mobKind{mobZombie, mobSkeleton, mobCreeper} {
		if mobOpensDoors(kind) {
			t.Fatalf("生物 %v 不应具备开门能力", kind)
		}
	}

	closedLower := registry.PlacementDoors["minecraft:oak_door"][0][0][0]
	closedUpper := registry.PlacementDoors["minecraft:oak_door"][1][0][0]
	openLower := registry.PlacementDoorsOpen["minecraft:oak_door"][0][0][0]
	openUpper := registry.PlacementDoorsOpen["minecraft:oak_door"][1][0][0]
	if !w.SetBlock(x, groundY+1, z, closedLower) || !w.SetBlock(x, groundY+2, z, closedUpper) {
		t.Fatal("放置关闭的木门失败")
	}
	villager := &mob{Kind: mobVillager, Dim: world.DimensionOverworld,
		X: float64(x-1) + 0.5, Y: feet, Z: float64(z) + 0.5}
	zombie := &mob{Kind: mobZombie, Dim: world.DimensionOverworld,
		X: float64(x-1) + 0.5, Y: feet, Z: float64(z) + 0.5}

	openable := instance.mobPathOpenableGrid(w, villager)
	if openable == nil || !openable(x, z) {
		t.Fatal("关闭的木门应计入开门代价")
	}
	if grid := instance.mobPathOpenableGrid(w, zombie); grid != nil {
		t.Fatal("不会开门的生物不应有开门代价网格")
	}
	if gy, ok := instance.mobPathGrid(w, villager)(x, z); !ok || gy != groundY+1 {
		t.Fatalf("村民应能把关闭的木门当成通行节点，feet = (%d, %v)", gy, ok)
	}
	if gy, ok := instance.mobPathGrid(w, zombie)(x, z); ok {
		t.Fatalf("僵尸不应穿过关闭的木门，feet = %d", gy)
	}

	if !w.SetBlock(x, groundY+1, z, openLower) || !w.SetBlock(x, groundY+2, z, openUpper) {
		t.Fatal("设置打开的木门失败")
	}
	if openable(x, z) {
		t.Fatal("已打开的木门不应再计开门代价")
	}
	if gy, ok := instance.mobPathGrid(w, zombie)(x, z); !ok || gy != groundY+1 {
		t.Fatalf("打开的木门对所有生物可通行，feet = (%d, %v)", gy, ok)
	}

	ironLower := registry.PlacementDoors["minecraft:iron_door"][0][0][0]
	ironUpper := registry.PlacementDoors["minecraft:iron_door"][1][0][0]
	if !w.SetBlock(x, groundY+1, z, ironLower) || !w.SetBlock(x, groundY+2, z, ironUpper) {
		t.Fatal("放置铁门失败")
	}
	if openable(x, z) {
		t.Fatal("铁门不应计入开门代价")
	}
	if gy, ok := instance.mobPathGrid(w, villager)(x, z); ok {
		t.Fatalf("铁门对村民也应不可通行，feet = %d", gy)
	}
	if instance.openDoorForMob(w, villager, x, z) {
		t.Fatal("村民不应能打开铁门")
	}
	if state := w.BlockAtNoLoad(x, groundY+1, z); state != ironLower {
		t.Fatalf("铁门状态被改变：%d, want %d", state, ironLower)
	}
}

// TestF46PathMobDoorClosePolicy 验证通过后的关门策略：生物打开门/栅栏门后
// 在旁边保持打开（倒计时递减），离开门超过 mobDoorCloseDistance 或倒计时
// 归零就关回去。
func TestF46PathMobDoorClosePolicy(t *testing.T) {
	instance := newHopperTestServer(t)
	w := instance.testWorld()
	groundY := hopperTestPad(t, instance, f46PathPadX, f46PathPadZ, 4)
	doorX, z := f46PathPadX, f46PathPadZ
	gateX := f46PathPadX + 2
	feet := float64(groundY + 1)
	closedLower := registry.PlacementDoors["minecraft:oak_door"][0][0][0]
	closedUpper := registry.PlacementDoors["minecraft:oak_door"][1][0][0]
	if !w.SetBlock(doorX, groundY+1, z, closedLower) || !w.SetBlock(doorX, groundY+2, z, closedUpper) {
		t.Fatal("放置关闭的木门失败")
	}
	villager := &mob{Kind: mobVillager, Dim: world.DimensionOverworld,
		X: float64(doorX-1) + 0.5, Y: feet, Z: float64(z) + 0.5}
	if !instance.openDoorForMob(w, villager, doorX, z) {
		t.Fatal("村民没有打开木门")
	}
	if villager.DoorCloseTicks != mobDoorOpenTicks || villager.DoorClosePos != [3]int{doorX, groundY + 1, z} {
		t.Fatalf("开门记录 = (%v, %d), want (%v, %d)",
			villager.DoorClosePos, villager.DoorCloseTicks, [3]int{doorX, groundY + 1, z}, mobDoorOpenTicks)
	}
	doorLower := w.BlockAtNoLoad(doorX, groundY+1, z)
	name, ok := instance.blockNameOf(doorLower)
	if !ok || !doorIsOpenState(name, doorLower) {
		t.Fatalf("门打开后状态 = %d name=%q", doorLower, name)
	}

	// 生物还在门旁边：倒计时递减但门保持打开。
	instance.advanceMobDoorClose(w, villager)
	if villager.DoorCloseTicks != mobDoorOpenTicks-1 {
		t.Fatalf("旁边时倒计时 = %d, want %d", villager.DoorCloseTicks, mobDoorOpenTicks-1)
	}
	if doorLower = w.BlockAtNoLoad(doorX, groundY+1, z); !doorIsOpenState(name, doorLower) {
		t.Fatal("生物在门旁边时门不应关闭")
	}

	// 生物离开门：立刻关回去。
	villager.X = float64(doorX+3) + 0.5
	instance.advanceMobDoorClose(w, villager)
	if villager.DoorCloseTicks != 0 || villager.DoorClosePos != [3]int{} {
		t.Fatalf("离开后关门记录 = (%v, %d), want 清零", villager.DoorClosePos, villager.DoorCloseTicks)
	}
	if doorLower = w.BlockAtNoLoad(doorX, groundY+1, z); doorIsOpenState(name, doorLower) {
		t.Fatal("生物离开后门应关回去")
	}

	// 倒计时归零：即使还在门旁边也关回去。
	villager.X = float64(doorX-1) + 0.5
	if !instance.openDoorForMob(w, villager, doorX, z) {
		t.Fatal("村民没有重新打开木门")
	}
	villager.DoorCloseTicks = 1
	instance.advanceMobDoorClose(w, villager)
	if doorLower = w.BlockAtNoLoad(doorX, groundY+1, z); doorIsOpenState(name, doorLower) {
		t.Fatal("倒计时结束时门应关回去")
	}

	// 栅栏门走同一套关门策略。
	closedGate := registry.PlacementFenceGates["minecraft:oak_fence_gate"][0][0]
	if !w.SetBlock(gateX, groundY+1, z, closedGate) {
		t.Fatal("放置关闭的栅栏门失败")
	}
	if !instance.openDoorForMob(w, villager, gateX, z) {
		t.Fatal("村民没有打开栅栏门")
	}
	gateState := w.BlockAtNoLoad(gateX, groundY+1, z)
	gateName, ok := instance.blockNameOf(gateState)
	if !ok || !fenceGateIsOpenState(gateName, gateState) {
		t.Fatalf("栅栏门打开后状态 = %d name=%q", gateState, gateName)
	}
	if villager.DoorClosePos != [3]int{gateX, groundY + 1, z} {
		t.Fatalf("栅栏门开门记录 = %v, want (%d,%d,%d)",
			villager.DoorClosePos, gateX, groundY+1, z)
	}
	villager.X = float64(gateX+3) + 0.5
	instance.advanceMobDoorClose(w, villager)
	if gateState = w.BlockAtNoLoad(gateX, groundY+1, z); fenceGateIsOpenState(gateName, gateState) {
		t.Fatal("生物离开后栅栏门应关回去")
	}
}

// TestF46PathVillagerNavigatesThroughClosedDoor 验证完整通路：村民把关闭的
// 木门规划成可通行节点并穿过，僵尸无法规划同一条路线（木门对它是障碍），
// 村民通过后门关回去。
func TestF46PathVillagerNavigatesThroughClosedDoor(t *testing.T) {
	instance := newHopperTestServer(t)
	w := instance.testWorld()
	baseX, baseZ := f46PathPadX, f46PathPadZ
	groundYf, ok := w.GroundY(baseX, baseZ)
	if !ok {
		t.Fatal("测试场地没有地面")
	}
	groundY := int(math.Floor(groundYf))
	// 13×7 的平整场地，四面用 2 格高的石墙封住。
	for dx := -6; dx <= 6; dx++ {
		for dz := -3; dz <= 3; dz++ {
			if !w.SetBlock(baseX+dx, groundY, baseZ+dz, world.StoneBlock) {
				t.Fatal("平整场地失败")
			}
			for dy := 1; dy <= 5; dy++ {
				if !w.SetBlock(baseX+dx, groundY+dy, baseZ+dz, world.AirBlock) {
					t.Fatal("清空场地失败")
				}
			}
		}
	}
	for dz := -3; dz <= 3; dz++ {
		for dy := 1; dy <= 2; dy++ {
			w.SetBlock(baseX-6, groundY+dy, baseZ+dz, world.StoneBlock)
			w.SetBlock(baseX+6, groundY+dy, baseZ+dz, world.StoneBlock)
			w.SetBlock(baseX, groundY+dy, baseZ+dz, world.StoneBlock)
			w.SetBlock(baseX+3, groundY+dy, baseZ+dz, world.StoneBlock)
		}
	}
	for dx := -6; dx <= 6; dx++ {
		for dy := 1; dy <= 2; dy++ {
			w.SetBlock(baseX+dx, groundY+dy, baseZ-3, world.StoneBlock)
			w.SetBlock(baseX+dx, groundY+dy, baseZ+3, world.StoneBlock)
		}
	}
	// x=baseX 与 x=baseX+3 的内墙都在 z=baseZ 留一个门洞。
	closedLower := registry.PlacementDoors["minecraft:oak_door"][0][0][0]
	closedUpper := registry.PlacementDoors["minecraft:oak_door"][1][0][0]
	for _, doorX := range []int{baseX, baseX + 3} {
		w.SetBlock(doorX, groundY+1, baseZ, world.AirBlock)
		w.SetBlock(doorX, groundY+2, baseZ, world.AirBlock)
		if !w.SetBlock(doorX, groundY+1, baseZ, closedLower) || !w.SetBlock(doorX, groundY+2, baseZ, closedUpper) {
			t.Fatal("放置关闭的木门失败")
		}
	}

	feet := float64(groundY + 1)
	villager := &mob{Kind: mobVillager, Dim: world.DimensionOverworld,
		X: float64(baseX-3) + 0.5, Y: feet, Z: float64(baseZ) + 0.5}
	zombie := &mob{Kind: mobZombie, Dim: world.DimensionOverworld,
		X: villager.X, Y: feet, Z: villager.Z}
	targetX, targetZ := float64(baseX+5)+0.5, float64(baseZ)+0.5

	from := world.PathNode{X: int(math.Floor(villager.X)), Y: int(math.Floor(villager.Y + 0.5)), Z: int(math.Floor(villager.Z))}
	goal := world.PathNode{X: int(math.Floor(targetX)), Y: int(math.Floor(feet + 0.5)), Z: int(math.Floor(targetZ))}
	if path := world.FindPath(instance.mobPathGrid(w, zombie), from, goal, world.DefaultPathLimits()); path != nil {
		t.Fatalf("僵尸不应有穿过关闭木门的路径：%v", path)
	}
	villagerPath := world.FindPathWithOpenables(instance.mobPathGrid(w, villager),
		instance.mobPathOpenableGrid(w, villager), from, goal, world.DefaultPathLimits())
	if villagerPath == nil {
		t.Fatal("村民应能规划穿过关闭木门的路径")
	}
	crossed := false
	for _, node := range villagerPath {
		if node.X == baseX+3 && node.Z == baseZ {
			crossed = true
		}
	}
	if !crossed {
		t.Fatalf("村民路径未经过门洞：%v", villagerPath)
	}

	reached := false
	for i := 0; i < 240; i++ {
		instance.navigateMob(w, villager, targetX, feet, targetZ, 0.25)
		if villager.X > float64(baseX+4) {
			reached = true
			break
		}
	}
	if !reached {
		t.Fatalf("村民未能穿过木门：位置 (%.2f, %.2f, %.2f)", villager.X, villager.Y, villager.Z)
	}
	// 通过后门应关回去（离开门超过 mobDoorCloseDistance 或倒计时结束）。
	for i := 0; i < mobDoorOpenTicks+2; i++ {
		instance.navigateMob(w, villager, targetX, feet, targetZ, 0.25)
	}
	doorLower := w.BlockAtNoLoad(baseX+3, groundY+1, baseZ)
	name, ok := instance.blockNameOf(doorLower)
	if !ok || doorIsOpenState(name, doorLower) {
		t.Fatalf("村民通过后木门应关回去，状态 = %d name=%q", doorLower, name)
	}
}
