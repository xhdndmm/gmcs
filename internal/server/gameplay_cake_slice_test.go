//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"io"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 蛋糕逐片食用。
//
// 对照的原版数值（1.21.11）：CakeBlock.useWithoutItem 调用
// foodData.eat(2, 0.1F)（营养 2、饱食度 + 2×0.1×2 = 0.4），bites 0→6 后
// level.removeBlock；CakeBlock.getAnalogOutputSignal 返回
// (7 - bites) × 2（完整蛋糕 14、只剩一片 2）；蛋糕没有战利品表，破坏不掉落。

// cakeTestServer 启动服务端并返回一个不接入网络的会话（可直接调用方块交互）。
func cakeTestServer(t *testing.T) (*Server, *session) {
	t.Helper()
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { instance.closeWorlds() })
	return instance, &session{server: instance, name: "Cake", writer: io.Discard}
}

// cakeState 按“状态区间起点 + bites”构造蛋糕状态（蛋糕不在属性匹配表中，
// 7 个状态按 bites 升序连续排列，顺序由逐片变窄的碰撞盒校验）。
func cakeState(t *testing.T, bites int) uint16 {
	t.Helper()
	base, ok := registry.BlockStateIDs[cakeBlockName]
	if !ok {
		t.Fatalf("缺少 %s 的默认状态", cakeBlockName)
	}
	r, ok := registry.BlockStateRangeOf(base)
	if !ok || r.Name != cakeBlockName || int(r.End-r.Start) != cakeMaxBites {
		t.Fatalf("%d 不是 %s 的状态区间", base, cakeBlockName)
	}
	return r.Start + uint16(bites)
}

// rightClickCake 以空手右键指定位置的方块（调用方块交互入口使用的同一函数）。
func rightClickCake(instance *Server, player *session, w *world.World, x, y, z int) bool {
	return instance.tryUseCake(player, w, protocol.UseItemOn{X: x, Y: y, Z: z}, w.BlockAt(x, y, z))
}

// TestCakeStateOrderMatchesSliceShapes 验证蛋糕状态与 bites 的对应关系：
// 原版 CakeBlock.SHAPE_BY_BITE 为 box(1 + bites×2, 0, 1, 15, 8, 15)，
// 形状随 bites 递增变窄，因此“状态 ID − 区间起点 = bites”。
func TestCakeStateOrderMatchesSliceShapes(t *testing.T) {
	for bites := 0; bites <= cakeMaxBites; bites++ {
		state := cakeState(t, bites)
		if got, ok := cakeBitesOf(state); !ok || got != bites {
			t.Fatalf("bites(%d) = %d, ok=%v, want %d", state, got, ok, bites)
		}
		boxes := registry.BlockStateShape(state)
		want := registry.ShapeBox{X1: uint8(1 + 2*bites), Y1: 0, Z1: 1, X2: 15, Y2: 8, Z2: 15}
		if len(boxes) != 1 || boxes[0] != want {
			t.Fatalf("bites=%d 碰撞盒 = %+v, want [%+v]", bites, boxes, want)
		}
		if next, ok := cakeStateWithBites(bites); !ok || next != state {
			t.Fatalf("cakeStateWithBites(%d) = %d(ok=%v), want %d", bites, next, ok, state)
		}
	}
	if _, ok := cakeBitesOf(world.AirBlock); ok {
		t.Fatal("空气不应被识别为蛋糕")
	}
	if _, ok := cakeStateWithBites(cakeMaxBites + 1); ok {
		t.Fatal("bites 超出范围应被拒绝")
	}
}

// TestCakePlacementAndFirstSlice 覆盖网络链路：放置蛋糕得到 bites=0，随后
// 空手右键吃掉一片并恢复饥饿值。
func TestCakePlacementAndFirstSlice(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.StartingItems = config.StringList{"minecraft:cake*1"}
	instance, conn := joinServer(t, cfg, "Baker")
	player := findSession(t, instance, "Baker")
	w := instance.testWorld()

	x, groundY, z := findDigTarget(t, instance)
	// 清空放置位置（出生点附近上方可能有草/树），保证是空气。
	if !w.SetBlock(x, groundY+1, z, world.AirBlock) || !w.SetBlock(x, groundY+2, z, world.AirBlock) {
		t.Fatal("清空放置位置失败")
	}
	// 点击地面方块顶面放置蛋糕：物品默认状态即 bites=0。
	sendUseItemOn(t, conn, x, groundY, z, 1)
	waitFor(t, func() bool {
		name, ok := instance.blockNameOf(w.BlockAt(x, groundY+1, z))
		return ok && name == cakeBlockName
	}, "蛋糕未被放置")
	if bites, ok := cakeBitesOf(w.BlockAt(x, groundY+1, z)); !ok || bites != 0 {
		t.Fatalf("放置后 bites = %d(ok=%v), want 0", bites, ok)
	}
	// 方块更新可能先于读循环完成 consumeHeldItem 被测试观察到；等待物品栏
	// 同步消耗，避免把“还没处理完”误判为未消耗。
	waitFor(t, func() bool {
		return player.inventory.Get(player.selectedHotbarSlot()).IsEmpty()
	}, "生存模式放置应消耗蛋糕")

	// 饥饿值未满时空手右键吃一片。
	player.stateMu.Lock()
	player.food = 10
	player.saturation = 0
	player.stateMu.Unlock()
	sendUseItemOn(t, conn, x, groundY+1, z, 1)
	waitFor(t, func() bool {
		bites, ok := cakeBitesOf(w.BlockAt(x, groundY+1, z))
		return ok && bites == 1
	}, "空手右键未吃掉一片")
	_, food, saturation := player.healthStatus()
	if food != 12 {
		t.Fatalf("吃一片后 food = %d, want 12", food)
	}
	if saturation-0.4 > 1e-5 || 0.4-saturation > 1e-5 {
		t.Fatalf("吃一片后 saturation = %v, want 0.4", saturation)
	}
	if got := player.statValue(protocol.StatTypeCustom, protocol.CustomStatEatCakeSlice); got != 1 {
		t.Fatalf("eat_cake_slice = %d, want 1", got)
	}
}

// TestCakeSlicesUntilRemoved 验证逐片食用：bites 每次 +1，吃满 7 片后移除方块。
func TestCakeSlicesUntilRemoved(t *testing.T) {
	instance, player := cakeTestServer(t)
	w := instance.testWorld()
	x, y, z := 4, 100, 4
	if !w.SetBlock(x, y, z, cakeState(t, 0)) {
		t.Fatal("放置蛋糕失败")
	}
	player.stateMu.Lock()
	player.food = 0
	player.saturation = 0
	player.stateMu.Unlock()

	for eaten := 1; eaten <= cakeMaxBites+1; eaten++ {
		if !rightClickCake(instance, player, w, x, y, z) {
			t.Fatalf("第 %d 片未被处理", eaten)
		}
		state := w.BlockAt(x, y, z)
		if eaten <= cakeMaxBites {
			bites, ok := cakeBitesOf(state)
			if !ok || bites != eaten {
				t.Fatalf("吃掉 %d 片后 bites = %d(ok=%v), want %d", eaten, bites, ok, eaten)
			}
			continue
		}
		if state != world.AirBlock {
			t.Fatalf("第 %d 片后应移除方块，实际状态 = %d", eaten, state)
		}
	}
	// 营养 2/片（起始饥饿值 0，7 片后 14 未封顶）；饱食度 +0.4/片。
	_, food, saturation := player.healthStatus()
	if food != 7*cakeSliceNutrition {
		t.Fatalf("吃完 7 片后 food = %d, want %d", food, 7*cakeSliceNutrition)
	}
	if saturation-2.8 > 1e-4 || 2.8-saturation > 1e-4 {
		t.Fatalf("吃完 7 片后 saturation = %v, want 2.8", saturation)
	}
	// 方块已移除：空手右键空气不再吃。
	if rightClickCake(instance, player, w, x, y, z) {
		t.Fatal("空气不应被当作蛋糕处理")
	}
}

// TestCakeFullHungerDoesNotEat 验证饥饿值已满时不结算：不改变 bites、
// 不改变饥饿值/饱食度，但右键仍被当作已处理（原版返回 CONSUME）。
func TestCakeFullHungerDoesNotEat(t *testing.T) {
	instance, player := cakeTestServer(t)
	w := instance.testWorld()
	x, y, z := 6, 100, 6
	if !w.SetBlock(x, y, z, cakeState(t, 2)) {
		t.Fatal("放置蛋糕失败")
	}
	player.stateMu.Lock()
	player.food = maxPlayerFood
	player.saturation = 0
	player.stateMu.Unlock()

	if !rightClickCake(instance, player, w, x, y, z) {
		t.Fatal("已吃饱时右键蛋糕应被处理（原版返回 CONSUME）")
	}
	if bites, ok := cakeBitesOf(w.BlockAt(x, y, z)); !ok || bites != 2 {
		t.Fatalf("已吃饱时 bites = %d(ok=%v), want 2（不改变）", bites, ok)
	}
	if _, food, saturation := player.healthStatus(); food != maxPlayerFood || saturation != 0 {
		t.Fatalf("已吃饱时 food/saturation = %d/%v, want %d/0", food, saturation, maxPlayerFood)
	}
}

// TestCakeComparatorOutputFollowsBites 验证比较器输出随剩余片数变化：
// (7 − bites) × 2 = 14、12、10、8、6、4、2；中继器不读取蛋糕。
func TestCakeComparatorOutputFollowsBites(t *testing.T) {
	instance, player := cakeTestServer(t)
	w := instance.testWorld()
	x, y, z := 3, 100, 3
	comparator := placeState(t, instance, x-1, y, z, comparatorName,
		map[string]string{"facing": "east", "mode": "compare", "powered": "false"})
	pos := [3]int{x - 1, y, z}

	for bites := 0; bites <= cakeMaxBites; bites++ {
		if !w.SetBlock(x, y, z, cakeState(t, bites)) {
			t.Fatalf("放置 bites=%d 的蛋糕失败", bites)
		}
		want := (cakeMaxBites + 1 - bites) * 2
		if got := instance.comparatorOutputSignal(w, pos, comparator); got != want {
			t.Fatalf("bites=%d 比较器输出 = %d, want %d", bites, got, want)
		}
	}

	// 吃一片后输出立即下降 2（14 → 12）。
	if !w.SetBlock(x, y, z, cakeState(t, 0)) {
		t.Fatal("重置蛋糕失败")
	}
	player.stateMu.Lock()
	player.food = 6
	player.saturation = 0
	player.stateMu.Unlock()
	if !rightClickCake(instance, player, w, x, y, z) {
		t.Fatal("吃一片未被处理")
	}
	if got := instance.comparatorOutputSignal(w, pos, comparator); got != 12 {
		t.Fatalf("吃一片后比较器输出 = %d, want 12", got)
	}

	// 中继器不读取蛋糕：模拟输出只对比较器生效（原版蛋糕没有红石发射值）。
	placeRepeater(t, instance, x-1, y+2, z, "east", "1")
	if !w.SetBlock(x, y+2, z, cakeState(t, 0)) {
		t.Fatal("放置中继器输入的蛋糕失败")
	}
	if got := instance.diodeInputPower(w, [3]int{x - 1, y + 2, z}, "east"); got != 0 {
		t.Fatalf("中继器输入 = %d, want 0（蛋糕不发射红石信号）", got)
	}
}

// TestCakeDropsNothing 验证破坏蛋糕不掉落物品（原版无战利品表）。
func TestCakeDropsNothing(t *testing.T) {
	instance, _ := cakeTestServer(t)
	for bites := 0; bites <= cakeMaxBites; bites++ {
		if drops := instance.blockDrops(cakeState(t, bites), item.Empty()); len(drops) != 0 {
			t.Fatalf("bites=%d 掉落 = %+v, want 无掉落", bites, drops)
		}
	}
	if name, count := instance.blockDrop(cakeState(t, 0)); name != "" || count != 0 {
		t.Fatalf("blockDrop = %q/%d, want 空", name, count)
	}
}

// TestCakeBitesPreserved 验证 bites 是方块状态的一部分：已在吃的蛋糕从当前
// bites 继续递增，且保存/重新加载区块后保持。
func TestCakeBitesPreserved(t *testing.T) {
	instance, player := cakeTestServer(t)
	w := instance.testWorld()
	x, y, z := 5, 100, 5
	if !w.SetBlock(x, y, z, cakeState(t, 3)) {
		t.Fatal("放置 bites=3 的蛋糕失败")
	}
	player.stateMu.Lock()
	player.food = 8
	player.saturation = 0
	player.stateMu.Unlock()

	if !rightClickCake(instance, player, w, x, y, z) {
		t.Fatal("吃一片未被处理")
	}
	if bites, ok := cakeBitesOf(w.BlockAt(x, y, z)); !ok || bites != 4 {
		t.Fatalf("已吃的蛋糕继续吃后 bites = %d(ok=%v), want 4", bites, ok)
	}

	// bites 落在方块状态里：随区块保存并在重新加载后保持。
	if err := w.Flush(); err != nil {
		t.Fatal(err)
	}
	if _, err := w.UnloadFar([]world.ChunkPos{{X: 1000, Z: 1000}}, 0, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := w.Chunk(x>>4, z>>4); err != nil {
		t.Fatal(err)
	}
	if bites, ok := cakeBitesOf(w.BlockAt(x, y, z)); !ok || bites != 4 {
		t.Fatalf("重新加载区块后 bites = %d(ok=%v), want 4", bites, ok)
	}
}
