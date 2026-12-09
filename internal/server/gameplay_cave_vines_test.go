//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/item"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 洞穴藤蔓（minecraft:cave_vines / cave_vines_plant，发光浆果）测试：
//   - 成熟（berries=true）右键采摘：掉落 1 个发光浆果、清除 berries，
//     cave_vines 尖端同时把 age 重置为 0；
//   - 未成熟（berries=false）右键采摘：不采摘、不掉落、方块不变；
//   - 破坏掉落：只有带浆果的藤蔓掉落发光浆果；
//   - 随机刻：cave_vines 尖端向下生长一格（age+1），本体不变；
//     age=25 时不再生长；
//   - 非洞穴藤蔓方块不受采摘/随机刻影响。
//
// 状态布局（1.21.11 blocks.json）：cave_vines 只有 age(0..25) 与 berries，
// 共 52 个连续状态，age 是主序、berries 次之且 BooleanProperty 的 true 在前，
// 因此状态偏移 = age×2 + (berries ? 0 : 1)；cave_vines_plant 只有 berries。

// caveVinesTestHeadState 返回 cave_vines 的 age/berries 状态 ID。
// 这里独立于生产代码的派生函数重算状态布局，布局写错时能被发现。
func caveVinesTestHeadState(t *testing.T, age int, berries bool) uint16 {
	t.Helper()
	defaultState, ok := registry.BlockStateIDs["minecraft:cave_vines"]
	if !ok {
		t.Fatal("缺少方块 minecraft:cave_vines")
	}
	r, ok := registry.BlockStateRangeOf(defaultState)
	if !ok || r.Name != "minecraft:cave_vines" {
		t.Fatalf("minecraft:cave_vines 状态区间异常：%+v ok=%v", r, ok)
	}
	if r.End-r.Start != 51 {
		t.Fatalf("cave_vines 状态数 = %d，want 52（age 26 × berries 2）", r.End-r.Start+1)
	}
	state := r.Start + uint16(age*2)
	if !berries {
		state++
	}
	return state
}

// caveVinesTestPlantState 返回 cave_vines_plant 的 berries 状态 ID。
func caveVinesTestPlantState(t *testing.T, berries bool) uint16 {
	t.Helper()
	defaultState, ok := registry.BlockStateIDs["minecraft:cave_vines_plant"]
	if !ok {
		t.Fatal("缺少方块 minecraft:cave_vines_plant")
	}
	r, ok := registry.BlockStateRangeOf(defaultState)
	if !ok || r.Name != "minecraft:cave_vines_plant" || r.End-r.Start != 1 {
		t.Fatalf("minecraft:cave_vines_plant 状态区间异常：%+v ok=%v", r, ok)
	}
	if berries {
		return r.Start
	}
	return r.Start + 1
}

// caveVinesTestPlace 在指定位置放置方块并返回放置的状态。
func caveVinesTestPlace(t *testing.T, instance *Server, x, y, z int, state uint16) {
	t.Helper()
	if !instance.testWorld().SetBlock(x, y, z, state) {
		t.Fatalf("SetBlock(%d,%d,%d) 失败", x, y, z)
	}
}

// caveVinesTestDroppedBerries 返回维度内发光浆果掉落物的总数量。
func caveVinesTestDroppedBerries(t *testing.T, instance *Server, dim world.Dimension) int32 {
	t.Helper()
	berryID := mustItemID(t, "minecraft:glow_berries")
	instance.entityMu.Lock()
	defer instance.entityMu.Unlock()
	var total int32
	for _, entity := range instance.items {
		if entity.Dim != dim || entity.Stack.ItemID != berryID {
			continue
		}
		total += entity.Stack.Count
	}
	return total
}

// TestCaveVinesPickMatureDropsBerriesAndResetsAge 验证成熟藤蔓采摘：
// 掉落 1 个发光浆果、berries 清除、cave_vines 的 age 重置为 0。
func TestCaveVinesPickMatureDropsBerriesAndResetsAge(t *testing.T) {
	instance := newHopperTestServer(t)
	w := instance.testWorld()
	groundY := hopperTestPad(t, instance, 0, 0, 6)
	x, z := 0, 0
	y := groundY + 3

	mature := caveVinesTestHeadState(t, 7, true)
	caveVinesTestPlace(t, instance, x, y, z, mature)

	if !instance.pickCaveVines(w, world.DimensionOverworld, x, y, z, mature) {
		t.Fatal("成熟洞穴藤蔓应可采摘")
	}
	want := caveVinesTestHeadState(t, 0, false)
	if got := w.BlockAt(x, y, z); got != want {
		t.Errorf("采摘后状态 = %d，want %d（age=0、berries=false）", got, want)
	}
	if got := caveVinesTestDroppedBerries(t, instance, world.DimensionOverworld); got != 1 {
		t.Errorf("采摘掉落发光浆果 = %d 个，want 1 个", got)
	}
}

// TestCaveVinesPickPlantBodyDropsBerries 验证藤蔓本体（cave_vines_plant）
// 同样可以采摘：只清除 berries（本体没有 age 属性），掉落 1 个发光浆果。
func TestCaveVinesPickPlantBodyDropsBerries(t *testing.T) {
	instance := newHopperTestServer(t)
	w := instance.testWorld()
	groundY := hopperTestPad(t, instance, 0, 0, 6)
	x, z := 0, 0
	y := groundY + 3

	body := caveVinesTestPlantState(t, true)
	caveVinesTestPlace(t, instance, x, y, z, body)

	if !instance.pickCaveVines(w, world.DimensionOverworld, x, y, z, body) {
		t.Fatal("带浆果的洞穴藤蔓本体应可采摘")
	}
	want := caveVinesTestPlantState(t, false)
	if got := w.BlockAt(x, y, z); got != want {
		t.Errorf("采摘后本体状态 = %d，want %d（berries=false）", got, want)
	}
	if got := caveVinesTestDroppedBerries(t, instance, world.DimensionOverworld); got != 1 {
		t.Errorf("采摘掉落发光浆果 = %d 个，want 1 个", got)
	}
}

// TestCaveVinesPickImmatureDoesNothing 验证未成熟藤蔓不可采摘：
// 返回 false、方块状态不变、没有掉落物。
func TestCaveVinesPickImmatureDoesNothing(t *testing.T) {
	instance := newHopperTestServer(t)
	w := instance.testWorld()
	groundY := hopperTestPad(t, instance, 0, 0, 6)
	x, z := 0, 0
	y := groundY + 3

	for _, immature := range []uint16{
		caveVinesTestHeadState(t, 7, false),
		caveVinesTestPlantState(t, false),
	} {
		caveVinesTestPlace(t, instance, x, y, z, immature)
		if instance.pickCaveVines(w, world.DimensionOverworld, x, y, z, immature) {
			t.Errorf("未成熟藤蔓（状态 %d）不应可采摘", immature)
		}
		if got := w.BlockAt(x, y, z); got != immature {
			t.Errorf("未成熟藤蔓状态被改为 %d，want %d", got, immature)
		}
	}
	if got := caveVinesTestDroppedBerries(t, instance, world.DimensionOverworld); got != 0 {
		t.Errorf("未成熟藤蔓采摘掉落 = %d 个发光浆果，want 0", got)
	}
}

// TestCaveVinesBreakDropsGlowBerries 验证破坏掉落：只有带浆果的藤蔓
// （尖端与本体）掉落 1 个发光浆果。
func TestCaveVinesBreakDropsGlowBerries(t *testing.T) {
	instance := newHopperTestServer(t)
	for _, tc := range []struct {
		name  string
		state uint16
		want  int32
	}{
		{"尖端带浆果", caveVinesTestHeadState(t, 12, true), 1},
		{"尖端无浆果", caveVinesTestHeadState(t, 12, false), 0},
		{"本体带浆果", caveVinesTestPlantState(t, true), 1},
		{"本体无浆果", caveVinesTestPlantState(t, false), 0},
	} {
		drops := instance.blockDrops(tc.state, item.Empty())
		var count int32
		for _, drop := range drops {
			if drop.Item != "minecraft:glow_berries" {
				t.Errorf("%s：掉落物 = %s，want minecraft:glow_berries", tc.name, drop.Item)
				continue
			}
			count += drop.Count
		}
		if count != tc.want {
			t.Errorf("%s：掉落发光浆果 = %d 个，want %d 个", tc.name, count, tc.want)
		}
	}
}

// TestCaveVinesRandomTickGrowsDownward 验证随机刻生长：cave_vines 尖端在下
// 方为空气时向下长出一格（age+1），原尖端变为 cave_vines_plant 本体，
// 新尖端登记到随机刻表。
func TestCaveVinesRandomTickGrowsDownward(t *testing.T) {
	instance := newHopperTestServer(t)
	w := instance.testWorld()
	groundY := hopperTestPad(t, instance, 0, 0, 6)
	x, z := 0, 0
	y := groundY + 4
	head := caveVinesTestHeadState(t, 24, false)
	caveVinesTestPlace(t, instance, x, y, z, head)
	key := containerKey{dim: world.DimensionOverworld, x: x, y: y, z: z}

	grown := false
	for i := 0; i < 4000 && !grown; i++ {
		state := w.BlockAt(x, y, z)
		name, ok := registry.BlockNameByState(state)
		if !ok || name != caveVinesBlockName {
			break // 已生长：本格变成 cave_vines_plant
		}
		instance.tickCaveVinesAt(w, key, state, name)
		grown = w.BlockAt(x, y-1, z) != world.AirBlock
	}
	if !grown {
		t.Fatal("随机刻 4000 次后洞穴藤蔓仍未向下生长")
	}

	lower := w.BlockAt(x, y-1, z)
	wantLower := caveVinesTestHeadState(t, 25, false)
	if lower != wantLower && lower != caveVinesTestHeadState(t, 25, true) {
		t.Errorf("新尖端状态 = %d，want %d 或 %d（age=25）",
			lower, caveVinesTestHeadState(t, 25, false), caveVinesTestHeadState(t, 25, true))
	}
	if got, want := w.BlockAt(x, y, z), caveVinesTestPlantState(t, false); got != want &&
		got != caveVinesTestPlantState(t, true) {
		t.Errorf("原尖端状态 = %d，want cave_vines_plant（%d 或 %d）",
			got, caveVinesTestPlantState(t, false), caveVinesTestPlantState(t, true))
	}
	instance.farmMu.Lock()
	_, registered := instance.crops[containerKey{dim: world.DimensionOverworld, x: x, y: y - 1, z: z}]
	instance.farmMu.Unlock()
	if !registered {
		t.Error("新长出的尖端未登记到随机刻表")
	}
}

// TestCaveVinesRandomTickStopsAtMaxAge 验证 age=25 的尖端不再向下生长，
// 方块保持为 cave_vines。
func TestCaveVinesRandomTickStopsAtMaxAge(t *testing.T) {
	instance := newHopperTestServer(t)
	w := instance.testWorld()
	groundY := hopperTestPad(t, instance, 0, 0, 6)
	x, z := 0, 0
	y := groundY + 4
	head := caveVinesTestHeadState(t, 25, false)
	caveVinesTestPlace(t, instance, x, y, z, head)
	key := containerKey{dim: world.DimensionOverworld, x: x, y: y, z: z}

	for i := 0; i < 4000; i++ {
		state := w.BlockAt(x, y, z)
		name, ok := registry.BlockNameByState(state)
		if !ok || name != caveVinesBlockName {
			t.Fatalf("age=25 的尖端应保持为 cave_vines，实际变为 %s", name)
		}
		instance.tickCaveVinesAt(w, key, state, name)
	}
	if got := w.BlockAt(x, y-1, z); got != world.AirBlock {
		t.Errorf("age=25 的尖端下方出现了方块 %d，want 空气", got)
	}
}

// TestCaveVinesDoesNotAffectNonVines 验证非洞穴藤蔓方块不受影响：
// 采摘路径对其它方块返回 false 且不修改方块/不产生掉落，随机刻路径
// 也不会改变相邻方块。
func TestCaveVinesDoesNotAffectNonVines(t *testing.T) {
	instance := newHopperTestServer(t)
	w := instance.testWorld()
	groundY := hopperTestPad(t, instance, 0, 0, 6)
	x, z := 0, 0
	y := groundY + 3

	bush, ok := registry.BlockStateIDs["minecraft:sweet_berry_bush"]
	if !ok {
		t.Fatal("缺少方块 minecraft:sweet_berry_bush")
	}
	caveVinesTestPlace(t, instance, x, y, z, bush)
	if instance.pickCaveVines(w, world.DimensionOverworld, x, y, z, bush) {
		t.Error("甜浆果丛不应被洞穴藤蔓采摘路径处理")
	}
	if got := w.BlockAt(x, y, z); got != bush {
		t.Errorf("甜浆果丛状态被改为 %d，want %d", got, bush)
	}
	if got := caveVinesTestDroppedBerries(t, instance, world.DimensionOverworld); got != 0 {
		t.Errorf("非洞穴藤蔓掉落 = %d 个发光浆果，want 0", got)
	}

	// 相邻的带浆果藤蔓被采摘后，甜浆果丛保持不变。
	vine := caveVinesTestHeadState(t, 3, true)
	caveVinesTestPlace(t, instance, x, y+1, z, vine)
	if !instance.pickCaveVines(w, world.DimensionOverworld, x, y+1, z, vine) {
		t.Fatal("相邻洞穴藤蔓应可采摘")
	}
	if got := w.BlockAt(x, y, z); got != bush {
		t.Errorf("采摘相邻藤蔓后甜浆果丛状态 = %d，want %d", got, bush)
	}

	// 随机刻路径：非洞穴藤蔓状态不会被 tickCaveVinesAt 修改。
	name, ok := registry.BlockNameByState(bush)
	if !ok {
		t.Fatal("甜浆果丛缺少方块名")
	}
	for i := 0; i < 200; i++ {
		instance.tickCaveVinesAt(w, containerKey{dim: world.DimensionOverworld, x: x, y: y, z: z}, bush, name)
	}
	if got := w.BlockAt(x, y, z); got != bush {
		t.Errorf("随机刻后甜浆果丛状态 = %d，want %d", got, bush)
	}
}

// TestCaveVinesBoneMealAddsBerriesThenGrowsVine 验证骨粉：无浆果时先补浆果，
// 已有浆果时向下长一格；已到 age=25 且已有浆果时骨粉不生效。
func TestCaveVinesBoneMealAddsBerriesThenGrowsVine(t *testing.T) {
	instance := newHopperTestServer(t)
	w := instance.testWorld()
	groundY := hopperTestPad(t, instance, 0, 0, 6)
	x, z := 0, 0
	y := groundY + 4

	bare := caveVinesTestHeadState(t, 20, false)
	caveVinesTestPlace(t, instance, x, y, z, bare)
	if !instance.applyBoneMeal(w, world.DimensionOverworld, [3]int{x, y, z}, bare) {
		t.Fatal("无浆果的洞穴藤蔓应可被骨粉催熟")
	}
	if got, want := w.BlockAt(x, y, z), caveVinesTestHeadState(t, 20, true); got != want {
		t.Fatalf("骨粉后状态 = %d，want %d（补浆果并保留 age）", got, want)
	}

	fed := w.BlockAt(x, y, z)
	if !instance.applyBoneMeal(w, world.DimensionOverworld, [3]int{x, y, z}, fed) {
		t.Fatal("带浆果的洞穴藤蔓应可被骨粉催长")
	}
	if got := w.BlockAt(x, y-1, z); got != caveVinesTestHeadState(t, 21, false) &&
		got != caveVinesTestHeadState(t, 21, true) {
		t.Errorf("骨粉生长出的尖端状态 = %d，want age=21", got)
	}
	if got, want := w.BlockAt(x, y, z), caveVinesTestPlantState(t, true); got != want {
		t.Errorf("原尖端状态 = %d，want %d（本体继承 berries）", got, want)
	}

	// 满龄 + 已有浆果 + 下方被挡住：骨粉不生效（调用方不消耗骨粉）。
	blocked := caveVinesTestHeadState(t, 25, true)
	caveVinesTestPlace(t, instance, x, y, z, blocked)
	caveVinesTestPlace(t, instance, x, y-1, z, world.StoneBlock)
	if instance.applyBoneMeal(w, world.DimensionOverworld, [3]int{x, y, z}, blocked) {
		t.Error("满龄且下方被挡住的洞穴藤蔓不应被骨粉催熟")
	}
	if got := w.BlockAt(x, y, z); got != blocked {
		t.Errorf("骨粉失败后状态 = %d，want %d", got, blocked)
	}
}
