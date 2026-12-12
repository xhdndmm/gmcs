//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 本文件是 F34 批次的红石残差回归测试。测试名与新增辅助函数统一使用 f34Red
// 前缀，便于按前缀筛选本批回归。
//
// 覆盖的残差：
//   - 红石火把强充能上方方块（direct signal DOWN）后的红石线重算；
//   - 探测铁轨强充能下方方块（direct signal UP）及其红石线重算；
//   - 比较器读取堆肥桶 level 的模拟输出（含隔着导体方块读取）；
//   - 比较器把蛋糕当作模拟输出源（含隔着导体方块读取）；
//   - 粘性活塞拉取解算失败时，已移除活塞头的方块更新/客户端同步。

// f34RedPlaceWire 在 (x, y, z) 放置一条 power=0、无连接的红石线。
func f34RedPlaceWire(t *testing.T, instance *Server, x, y, z int) uint16 {
	t.Helper()
	return placeState(t, instance, x, y, z, wireName, map[string]string{
		"east": "none", "north": "none", "power": "0", "south": "none", "west": "none",
	})
}

// TestF34RedTorchStrongPowersWireAbove 验证红石火把的 direct signal 朝 DOWN
// （强充能火把上方一格，原版 RedstoneTorchBlock.getDirectSignal）：火把上方
// 导体旁的红石线应在火把切换时随强充能重算。
//
// 说明：红石火把的 getSignal 只在 direction != UP 时输出，因此它不向下方
// 供电；强充能通道只作用于上方方块。
func TestF34RedTorchStrongPowersWireAbove(t *testing.T) {
	instance := f26RedTestServer(t)
	w := instance.testWorld()
	x, y, z := 8, 90, 8
	// 火把立在石头上，正上方再放一个导体方块；导体侧面（东）放红石线，
	// 线下方放支撑方块。
	w.SetBlock(x, y-1, z, world.StoneBlock)
	w.SetBlock(x, y+1, z, world.StoneBlock)
	w.SetBlock(x+1, y, z, world.StoneBlock)
	f34RedPlaceWire(t, instance, x+1, y+1, z)
	placeState(t, instance, x, y, z, redstoneTorchName, map[string]string{"lit": "false"})

	// 火把未点亮时线没有电源。
	instance.updateRedstoneAround(world.DimensionOverworld, x, y, z)
	if power := wirePowerOf(w.BlockAt(x+1, y+1, z)); power != 0 {
		t.Fatalf("未点亮火把旁的红石线 power = %d, want 0", power)
	}

	// 点亮火把：上方导体被强充能，旁边的线应收到 15。
	if !instance.setRedstoneBlock(w, x, y, z, redstoneTorchName, map[string]string{"lit": "true"}) {
		t.Fatal("点亮红石火把失败")
	}
	if power := wirePowerOf(w.BlockAt(x+1, y+1, z)); power != 15 {
		t.Fatalf("火把上方导体旁的红石线 power = %d, want 15（火把强充能上方方块）", power)
	}

	// 熄灭火把：强充能撤销，线应回到 0。
	if !instance.setRedstoneBlock(w, x, y, z, redstoneTorchName, map[string]string{"lit": "false"}) {
		t.Fatal("熄灭红石火把失败")
	}
	if power := wirePowerOf(w.BlockAt(x+1, y+1, z)); power != 0 {
		t.Fatalf("火把熄灭后红石线 power = %d, want 0", power)
	}
}

// TestF34RedDetectorRailStrongPowersWireBelow 验证探测铁轨的 direct signal
// 朝 UP（强充能铁轨下方一格，原版 DetectorRailBlock.getDirectSignal）：
// 铁轨下方导体旁的线应随铁轨 powered 变化重算。
func TestF34RedDetectorRailStrongPowersWireBelow(t *testing.T) {
	instance := f26RedTestServer(t)
	w := instance.testWorld()
	x, y, z := 12, 90, 12
	// 铁轨下方是导体方块，导线在导体侧面一格。
	w.SetBlock(x, y-1, z, world.StoneBlock)
	w.SetBlock(x+1, y-2, z, world.StoneBlock)
	f34RedPlaceWire(t, instance, x+1, y-1, z)
	railProps := map[string]string{"powered": "false", "shape": "north_south", "waterlogged": "false"}
	placeState(t, instance, x, y, z, detectorRailName, railProps)

	if power := wirePowerOf(w.BlockAt(x+1, y-1, z)); power != 0 {
		t.Fatalf("未激活探测铁轨下方导体旁的线 power = %d, want 0", power)
	}

	// 矿车占用时探测铁轨上电（updateDetectorRail 走 setRedstoneBlock）。
	if !instance.setRedstoneBlock(w, x, y, z, detectorRailName, map[string]string{
		"powered": "true", "shape": "north_south", "waterlogged": "false",
	}) {
		t.Fatal("设置探测铁轨 powered=true 失败")
	}
	if power := wirePowerOf(w.BlockAt(x+1, y-1, z)); power != 15 {
		t.Fatalf("探测铁轨下方导体旁的线 power = %d, want 15（铁轨强充能下方方块）", power)
	}

	// 矿车离开后计划刻清空 powered，线也应断电。
	if !instance.setRedstoneBlock(w, x, y, z, detectorRailName, railProps) {
		t.Fatal("设置探测铁轨 powered=false 失败")
	}
	if power := wirePowerOf(w.BlockAt(x+1, y-1, z)); power != 0 {
		t.Fatalf("探测铁轨断电后线 power = %d, want 0", power)
	}
}

// TestF34RedComparatorReadsComposter 验证比较器读取堆肥桶模拟输出：
// 原版 ComposterBlock.hasAnalogOutputSignal=true，
// getAnalogOutputSignal 直接返回 level（0–8）；隔着导体方块也可读取。
func TestF34RedComparatorReadsComposter(t *testing.T) {
	instance := f26RedTestServer(t)
	w := instance.testWorld()
	x, y, z := 16, 90, 4
	comparatorState := placeState(t, instance, x, y, z, comparatorName, map[string]string{
		"facing": "east", "mode": "compare", "powered": "false",
	})
	pos := [3]int{x, y, z}

	// level 3 直接相邻：输出 3。
	composter, ok := composterStateWithLevel(3)
	if !ok {
		t.Fatal("注册表缺少堆肥桶 level=3 状态")
	}
	if !w.SetBlock(x+1, y, z, composter) {
		t.Fatal("放置堆肥桶失败")
	}
	if signal := instance.comparatorOutputSignal(w, pos, comparatorState); signal != 3 {
		t.Fatalf("比较器读取 level=3 堆肥桶 = %d, want 3", signal)
	}

	// level 8（可采集）：输出 8。
	composter, ok = composterStateWithLevel(8)
	if !ok {
		t.Fatal("注册表缺少堆肥桶 level=8 状态")
	}
	if !w.SetBlock(x+1, y, z, composter) {
		t.Fatal("更新堆肥桶 level=8 失败")
	}
	if signal := instance.comparatorOutputSignal(w, pos, comparatorState); signal != 8 {
		t.Fatalf("比较器读取 level=8 堆肥桶 = %d, want 8", signal)
	}

	// 隔着导体方块：输入侧放石头，堆肥桶放到石头后方。
	composter, _ = composterStateWithLevel(3)
	w.SetBlock(x+1, y, z, world.StoneBlock)
	if !w.SetBlock(x+2, y, z, composter) {
		t.Fatal("放置隔着石头的堆肥桶失败")
	}
	if signal := instance.comparatorOutputSignal(w, pos, comparatorState); signal != 3 {
		t.Fatalf("比较器隔着导体读取 level=3 堆肥桶 = %d, want 3", signal)
	}
}

// TestF34RedComparatorReadsCakeAsAnalogSource 验证比较器把蛋糕当作模拟
// 输出源（原版 CakeBlock.hasAnalogOutputSignal=true，
// getAnalogOutputSignal=(7−bites)×2）：直接相邻与隔着导体方块都能读取。
func TestF34RedComparatorReadsCakeAsAnalogSource(t *testing.T) {
	instance := f26RedTestServer(t)
	w := instance.testWorld()
	x, y, z := 20, 90, 4
	comparatorState := placeState(t, instance, x, y, z, comparatorName, map[string]string{
		"facing": "east", "mode": "compare", "powered": "false",
	})
	pos := [3]int{x, y, z}

	// 完整蛋糕（bites=0）直接相邻：输出 14。
	cake, ok := cakeStateWithBites(0)
	if !ok {
		t.Fatal("注册表缺少完整蛋糕状态")
	}
	if !w.SetBlock(x+1, y, z, cake) {
		t.Fatal("放置蛋糕失败")
	}
	if signal := instance.comparatorOutputSignal(w, pos, comparatorState); signal != 14 {
		t.Fatalf("比较器读取完整蛋糕 = %d, want 14", signal)
	}

	// 隔着导体方块读取完整蛋糕。
	w.SetBlock(x+1, y, z, world.StoneBlock)
	if !w.SetBlock(x+2, y, z, cake) {
		t.Fatal("放置隔着石头的蛋糕失败")
	}
	if signal := instance.comparatorOutputSignal(w, pos, comparatorState); signal != 14 {
		t.Fatalf("比较器隔着导体读取完整蛋糕 = %d, want 14", signal)
	}

	// bites=4（剩三片）：输出 (7−4)×2 = 6，隔着导体同样可读。
	cake, ok = cakeStateWithBites(4)
	if !ok {
		t.Fatal("注册表缺少 bites=4 蛋糕状态")
	}
	if !w.SetBlock(x+2, y, z, cake) {
		t.Fatal("更新蛋糕 bites=4 失败")
	}
	if signal := instance.comparatorOutputSignal(w, pos, comparatorState); signal != 6 {
		t.Fatalf("比较器隔着导体读取 bites=4 蛋糕 = %d, want 6", signal)
	}
}

// TestF34RedStickyPistonFailedPullSyncsHeadRemoval 验证粘性活塞拉取失败时
// 解算前移除的活塞头也会广播方块更新（原版 moveBlocks 先 removeBlock 再解算，
// 移除本身有更新；gmcs 需要在失败分支补发，否则客户端残留活塞头）。
//
// 场景：粘性活塞朝东伸展，第二格是粘液块；粘液块南侧粘着石头，石头的
// 西侧（拉取落点）被黑曜石挡住 → 结构解算失败，活塞只收回头部。
func TestF34RedStickyPistonFailedPullSyncsHeadRemoval(t *testing.T) {
	instance := f26RedTestServer(t)
	w := instance.testWorld()
	x, y, z := 24, 90, 8
	clearRedstoneArea(instance, x-1, y-1, z-2, 4, 2, 4)

	placeState(t, instance, x-1, y, z, leverName,
		map[string]string{"face": "floor", "facing": "north", "powered": "false"})
	placePiston(t, instance, x, y, z, stickyPistonName, "east")

	toggleLever(t, instance, x-1, y, z)
	instance.tickRedstone()
	if _, props := blockProps(t, instance, x, y, z); props["extended"] != "true" {
		t.Fatal("活塞未伸展（用例前提不成立）")
	}
	if name, _ := blockProps(t, instance, x+1, y, z); name != pistonHeadName {
		t.Fatalf("伸展后 (%d,%d,%d) = %s, want piston_head", x+1, y, z, name)
	}

	// 拉取失败结构：粘液块（第二格）南侧粘着石头，石头的西侧落点是黑曜石。
	slime, ok := registry.BlockStateIDs["minecraft:slime_block"]
	if !ok {
		t.Fatal("注册表缺少 minecraft:slime_block")
	}
	w.SetBlock(x+2, y, z, slime)
	w.SetBlock(x+2, y, z+1, world.StoneBlock)
	w.SetBlock(x+1, y, z+1, world.ObsidianBlock)
	// 侦测器观察活塞头（头在 (x+1,y,z)，观察者在其北侧，facing=south）。
	placeObserver(t, instance, x+1, y, z-1, "south")
	if _, props := blockProps(t, instance, x+1, y, z-1); props["powered"] != "false" {
		t.Fatal("侦测器初始即为 powered=true")
	}

	// 断电收回：拉取解算失败，头部被移除、基座收回，粘液块保持原位。
	toggleLever(t, instance, x-1, y, z)
	instance.tickRedstone()
	if _, props := blockProps(t, instance, x, y, z); props["extended"] != "false" {
		t.Fatal("拉取失败后活塞未收回")
	}
	if state := w.BlockAt(x+1, y, z); state != world.AirBlock {
		t.Fatalf("拉取失败后活塞头位置状态 = %d, want air", state)
	}
	if state := w.BlockAt(x+2, y, z); state != slime {
		t.Fatalf("拉取失败后粘液块被移动（状态 %d）", state)
	}
	if _, props := blockProps(t, instance, x+1, y, z-1); props["powered"] != "false" {
		t.Fatal("侦测器在脉冲计划刻到点前就 powered=true")
	}

	// 头部移除广播会让观察它的侦测器在 2 tick 后输出脉冲。
	instance.tickRedstone()
	instance.tickRedstone()
	if _, props := blockProps(t, instance, x+1, y, z-1); props["powered"] != "true" {
		t.Fatal("拉取失败移除活塞头没有广播方块更新（侦测器未触发）")
	}
}
