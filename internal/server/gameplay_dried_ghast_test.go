//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"io"
	"testing"

	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 干燥恶魂（minecraft:dried_ghast）水合回归测试：状态布局、waterlogged 时按阶段
// 推进 hydration、离开水暂停、完全水合后复活为幼年快乐恶魂。
//
// 状态编号对照 1.21.11 reports/blocks.json：facing（north/south/west/east）×
// hydration（0–3）× waterlogged（true/false），共 32 个状态，占 14903–14934；
// 默认状态（north/hydration=0/waterlogged=false）是 14904。
//
// 未验证项：阶段时长按 5 分钟/阶段、复活 5 分钟近似（原版由方块计划刻驱动，
// gmcs 用内存计时表，重启/区块卸载后计时清零），且原版是否要求完全没入水中
// 未确认。详见 dried_ghast.go 顶部说明。

// newDriedGhastTestSpec 返回无网络会话的服务器（干燥恶魂 tick 不需要玩家）。
func newDriedGhastTestSpec(t *testing.T) *Server {
	t.Helper()
	return newHopperTestServer(t)
}

// placeDriedGhastForTest 在 (x, y, z) 放置指定状态的干燥恶魂并登记水合计时。
func placeDriedGhastForTest(t *testing.T, instance *Server, x, y, z int, facing string, hydration int, waterlogged bool) uint16 {
	t.Helper()
	state, ok := driedGhastState(facing, hydration, waterlogged)
	if !ok {
		t.Fatalf("缺少干燥恶魂状态 %s/%d/waterlogged=%v", facing, hydration, waterlogged)
	}
	if !instance.testWorld().SetBlock(x, y, z, state) {
		t.Fatalf("SetBlock(dried_ghast) 失败于 (%d,%d,%d)", x, y, z)
	}
	instance.registerDriedGhast(world.DimensionOverworld, [3]int{x, y, z})
	return state
}

// driedGhastInfoForTest 读取位置的干燥恶魂状态（非干燥恶魂时终止测试）。
func driedGhastInfoForTest(t *testing.T, instance *Server, x, y, z int) driedGhastStateInfo {
	t.Helper()
	info, ok := driedGhastStateOf(instance.testWorld().BlockAt(x, y, z))
	if !ok {
		t.Fatalf("(%d,%d,%d) 不是干燥恶魂（状态 %d）", x, y, z, instance.testWorld().BlockAt(x, y, z))
	}
	return info
}

// happyGhastCount 返回世界中的快乐恶魂数量与是否全为幼年。
func happyGhastCount(instance *Server) (count int, allBaby bool) {
	instance.entityMu.Lock()
	defer instance.entityMu.Unlock()
	allBaby = true
	for _, m := range instance.mobs {
		if m.Kind != mobHappyGhast {
			continue
		}
		count++
		if !m.Baby {
			allBaby = false
		}
	}
	return count, allBaby
}

// TestDriedGhastStateLayout 验证干燥恶魂的状态布局与 1.21.11 blocks.json 一致。
func TestDriedGhastStateLayout(t *testing.T) {
	known := []struct {
		facing      string
		hydration   int
		waterlogged bool
		state       uint16
	}{
		{facing: "north", hydration: 0, waterlogged: false, state: 14904},
		{facing: "north", hydration: 0, waterlogged: true, state: 14903},
		{facing: "south", hydration: 2, waterlogged: true, state: 14915},
		{facing: "east", hydration: 3, waterlogged: false, state: 14934},
	}
	for _, tc := range known {
		state, ok := driedGhastState(tc.facing, tc.hydration, tc.waterlogged)
		if !ok || state != tc.state {
			t.Fatalf("dried_ghast %s/%d/waterlogged=%v 状态 = %d(ok=%v), want %d",
				tc.facing, tc.hydration, tc.waterlogged, state, ok, tc.state)
		}
		info, ok := driedGhastStateOf(state)
		if !ok {
			t.Fatalf("状态 %d 无法解码", state)
		}
		if info.facing != tc.facing || info.hydration != tc.hydration || info.waterlogged != tc.waterlogged {
			t.Fatalf("状态 %d 解码 = %+v, want %+v", state, info, tc)
		}
	}
	defaultState, ok := registry.BlockStateIDs[driedGhastBlockName]
	if !ok {
		t.Fatalf("缺少方块 %s", driedGhastBlockName)
	}
	if defaultState != 14904 {
		t.Fatalf("%s 默认状态 = %d, want 14904", driedGhastBlockName, defaultState)
	}
	seen := make(map[uint16]struct{}, driedGhastStateCount)
	for _, facing := range horizontalFacings {
		for hydration := 0; hydration <= driedGhastMaxHydration; hydration++ {
			for _, waterlogged := range []bool{true, false} {
				state, ok := driedGhastState(facing, hydration, waterlogged)
				if !ok {
					t.Fatalf("缺少状态 %s/%d/waterlogged=%v", facing, hydration, waterlogged)
				}
				if !isDriedGhastState(state) {
					t.Fatalf("状态 %d 不是干燥恶魂", state)
				}
				if _, duplicate := seen[state]; duplicate {
					t.Fatalf("状态 %d 重复", state)
				}
				seen[state] = struct{}{}
			}
		}
	}
	if len(seen) != driedGhastStateCount {
		t.Fatalf("状态数 = %d, want %d", len(seen), driedGhastStateCount)
	}
	if _, ok := driedGhastState("north", driedGhastMaxHydration+1, true); ok {
		t.Fatal("接受了越界的 hydration")
	}
	if isDriedGhastState(world.AirBlock) {
		t.Fatal("空气被当作干燥恶魂")
	}
}

// TestDriedGhastHydratesInWater 验证水中的干燥恶魂按阶段推进 hydration。
func TestDriedGhastHydratesInWater(t *testing.T) {
	instance := newDriedGhastTestSpec(t)
	x, y, z := 6, 100, 6
	placeDriedGhastForTest(t, instance, x, y, z, "north", 0, true)

	for want := 1; want <= driedGhastMaxHydration; want++ {
		instance.tickDriedGhasts(driedGhastHydrationTicks)
		info := driedGhastInfoForTest(t, instance, x, y, z)
		if info.hydration != want {
			t.Fatalf("推进 %d 次后 hydration = %d, want %d", want, info.hydration, want)
		}
		if !info.waterlogged || info.facing != "north" {
			t.Fatalf("推进后其它属性变化：%+v", info)
		}
	}
	// 未到复活时长时不会生成快乐恶魂。
	instance.tickDriedGhasts(driedGhastReviveTicks - 1)
	if count, _ := happyGhastCount(instance); count != 0 {
		t.Fatalf("复活时长未到时生成了 %d 只快乐恶魂", count)
	}
	if !isDriedGhastState(instance.testWorld().BlockAt(x, y, z)) {
		t.Fatal("复活时长未到前方块已不是干燥恶魂")
	}
}

// TestDriedGhastRevivesIntoHappyGhast 验证完全水合后转换为幼年快乐恶魂。
func TestDriedGhastRevivesIntoHappyGhast(t *testing.T) {
	instance := newDriedGhastTestSpec(t)
	x, y, z := 6, 100, 6
	// 直接放到最高水合阶段（等价于已经水合完成）。
	placeDriedGhastForTest(t, instance, x, y, z, "east", driedGhastMaxHydration, true)

	instance.tickDriedGhasts(driedGhastReviveTicks)

	if got := instance.testWorld().BlockAt(x, y, z); got != world.AirBlock {
		t.Fatalf("复活后方块状态 = %d, want 空气", got)
	}
	count, allBaby := happyGhastCount(instance)
	if count != 1 {
		t.Fatalf("复活后快乐恶魂数量 = %d, want 1", count)
	}
	if !allBaby {
		t.Fatal("复活的快乐恶魂不是幼年")
	}
	if instance.driedGhastCount() != 0 {
		t.Fatalf("复活后仍残留 %d 个水合计时条目", instance.driedGhastCount())
	}
}

// TestDriedGhastDryBlockPauses 验证不在水中（waterlogged=false）的干燥恶魂不推进
// hydration、也不会复活。
func TestDriedGhastDryBlockPauses(t *testing.T) {
	instance := newDriedGhastTestSpec(t)
	x, y, z := 6, 100, 6
	placeDriedGhastForTest(t, instance, x, y, z, "north", 0, false)

	instance.tickDriedGhasts(driedGhastHydrationTicks * 4)

	info := driedGhastInfoForTest(t, instance, x, y, z)
	if info.hydration != 0 {
		t.Fatalf("干燥状态下 hydration = %d, want 0", info.hydration)
	}
	if count, _ := happyGhastCount(instance); count != 0 {
		t.Fatalf("干燥状态下生成了 %d 只快乐恶魂", count)
	}
}

// TestDriedGhastLeavingWaterResetsTimer 验证离开水后计时清零：先把 0→1 阶段
// 推到只差 1 tick，再离水并推进大量 tick，hydration 不应变化。
func TestDriedGhastLeavingWaterResetsTimer(t *testing.T) {
	instance := newDriedGhastTestSpec(t)
	x, y, z := 6, 100, 6
	placeDriedGhastForTest(t, instance, x, y, z, "north", 0, true)

	instance.tickDriedGhasts(driedGhastHydrationTicks - 1)
	if info := driedGhastInfoForTest(t, instance, x, y, z); info.hydration != 0 {
		t.Fatalf("差 1 tick 时 hydration = %d, want 0", info.hydration)
	}

	// 离水：换成 waterlogged=false 的状态后推进一个大步长。
	state, ok := driedGhastState("north", 0, false)
	if !ok || !instance.testWorld().SetBlock(x, y, z, state) {
		t.Fatal("切换到干燥状态失败")
	}
	instance.tickDriedGhasts(driedGhastHydrationTicks * 2)
	if info := driedGhastInfoForTest(t, instance, x, y, z); info.hydration != 0 {
		t.Fatalf("离水后 hydration = %d, want 0", info.hydration)
	}

	// 重新入水后需要重新累计完整的一个阶段。
	state, ok = driedGhastState("north", 0, true)
	if !ok || !instance.testWorld().SetBlock(x, y, z, state) {
		t.Fatal("切换回含水状态失败")
	}
	instance.tickDriedGhasts(driedGhastHydrationTicks - 1)
	if info := driedGhastInfoForTest(t, instance, x, y, z); info.hydration != 0 {
		t.Fatalf("重新入水差 1 tick 时 hydration = %d, want 0", info.hydration)
	}
	instance.tickDriedGhasts(1)
	if info := driedGhastInfoForTest(t, instance, x, y, z); info.hydration != 1 {
		t.Fatalf("重新入水满一个阶段后 hydration = %d, want 1", info.hydration)
	}
}

// TestDriedGhastPlacementRegistersTimer 验证通过放置路径放下干燥恶魂后登记了
// 水合计时条目，并随 tick 推进。
func TestDriedGhastPlacementRegistersTimer(t *testing.T) {
	instance := newDriedGhastTestSpec(t)
	player := &session{server: instance, name: "Ghaster", writer: io.Discard}
	x, y, z := 8, 100, 8
	w := instance.testWorld()
	w.SetBlock(x, y, z, world.AirBlock)
	w.SetBlock(x, y+1, z, world.AirBlock)
	placeBlockAt(t, instance, x, y-1, z, "minecraft:stone")
	player.setPlayerPosition(float64(x)+0.5, float64(y), float64(z)+1.5, 0, 0)
	driedGhastID, err := registry.ItemID(driedGhastBlockName)
	if err != nil {
		t.Fatal(err)
	}
	player.inventory.Set(player.selectedHotbarSlot(), item.Stack{ItemID: driedGhastID, Count: 1})

	// 右键石头上表面：放置目标为 (x, y, z)。
	instance.handleUseItemOn(player, protocol.UseItemOn{
		X: x, Y: y - 1, Z: z, Direction: 1,
		CursorX: 0.5, CursorY: 1, CursorZ: 0.5,
	})

	if name, _ := registry.BlockNameByState(w.BlockAt(x, y, z)); name != driedGhastBlockName {
		t.Fatalf("放置后方块 = %s, want %s", name, driedGhastBlockName)
	}
	if instance.driedGhastCount() != 1 {
		t.Fatalf("放置后水合计时条目 = %d, want 1", instance.driedGhastCount())
	}
	// 放置路径写入的是默认（不含水）状态；这里手工换成含水状态，模拟水中放置。
	waterlogged, ok := driedGhastState("north", 0, true)
	if !ok {
		t.Fatal("缺少含水干燥恶魂状态")
	}
	if !w.SetBlock(x, y, z, waterlogged) {
		t.Fatal("切换到含水状态失败")
	}
	instance.tickDriedGhasts(driedGhastHydrationTicks)
	if info := driedGhastInfoForTest(t, instance, x, y, z); info.hydration != 1 {
		t.Fatalf("放置后推进一个阶段 hydration = %d, want 1", info.hydration)
	}
}
