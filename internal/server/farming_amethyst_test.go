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

// 紫水晶母岩与紫水晶芽/簇的测试。
//
// 规则（见 tickBuddingAmethystAt / blockDrops）：
//   - 紫水晶母岩的随机刻按 1/5 概率随机选一个方向，把该方向上的
//     空气/满水位水 → 小芽 → 中芽 → 大芽 → 成熟簇推进一级；
//   - 新方块保留 facing（母岩 → 芽的方向）与 waterlogged（目标位置是否为水），
//     含水的芽不再继续生长；
//   - 成熟簇无精准采集掉 2–4 个紫水晶碎片（时运按 ore_drops 放大），
//     未成熟的芽无精准采集不掉落；精准采集掉方块本身。

// amethystFacingOrder 是紫水晶芽/簇方块状态中 facing 的属性顺序
// （blocks.json 的枚举顺序）。
var amethystFacingOrder = [...]string{"north", "east", "south", "west", "up", "down"}

// amethystTestState 返回紫水晶芽/簇指定朝向与含水状态的方块状态。
func amethystTestState(t *testing.T, name, facing string, waterlogged bool) uint16 {
	t.Helper()
	facingIndex := -1
	for i, candidate := range amethystFacingOrder {
		if candidate == facing {
			facingIndex = i
			break
		}
	}
	if facingIndex < 0 {
		t.Fatalf("未知朝向 %s", facing)
	}
	state, ok := amethystState(name, facingIndex, waterlogged)
	if !ok {
		t.Fatalf("缺少 %s 的 facing=%s waterlogged=%v 状态", name, facing, waterlogged)
	}
	return state
}

// amethystTestSpot 在出生点上方清出一块场地，返回母岩的放置坐标
// （六个相邻位置都是空气）。
func amethystTestSpot(t *testing.T, instance *Server) (x, y, z int) {
	t.Helper()
	bx, _, bz := instance.spawnPositionFor(world.DimensionOverworld)
	x, z = int(math.Floor(bx)), int(math.Floor(bz))
	groundY := hopperTestPad(t, instance, x, z, 8)
	placeBlockAt(t, instance, x, groundY+3, z, buddingAmethystName)
	return x, groundY + 3, z
}

// amethystBudDirection 返回母岩某个方向上出现的紫水晶芽/簇：
// 返回方向下标（amethystDirections 的顺序）、方块名与位置。
func amethystBudDirection(instance *Server, w *world.World, x, y, z int) (dirIndex int, name string, pos [3]int, ok bool) {
	for d, dir := range amethystDirections {
		p := [3]int{x + dir.offset[0], y + dir.offset[1], z + dir.offset[2]}
		state := w.BlockAt(p[0], p[1], p[2])
		stateName, hasName := instance.blockNameOf(state)
		if !hasName || !isAmethystGrowthState(stateName) {
			continue
		}
		return d, stateName, p, true
	}
	return 0, "", [3]int{}, false
}

// isAmethystGrowthState 报告方块名是否为紫水晶芽/簇。
func isAmethystGrowthState(name string) bool {
	switch name {
	case smallAmethystBudName, mediumAmethystBudName, largeAmethystBudName,
		amethystClusterName:
		return true
	}
	return false
}

// TestAmethystStateMappingMatchesGeneratedStates 校验 facing/waterlogged 的
// 状态推导：四个方块各 12 个状态互不相同，up + 不含水正是 blocks.json 的
// 默认状态（registry.BlockStateIDs），含水状态由 waterlogged 位标记。
func TestAmethystStateMappingMatchesGeneratedStates(t *testing.T) {
	for _, name := range []string{smallAmethystBudName, mediumAmethystBudName,
		largeAmethystBudName, amethystClusterName} {
		seen := make(map[uint16]string, len(amethystFacingOrder)*2)
		for _, facing := range amethystFacingOrder {
			for _, waterlogged := range []bool{false, true} {
				state := amethystTestState(t, name, facing, waterlogged)
				if got, ok := registry.BlockNameByState(state); !ok || got != name {
					t.Errorf("%s facing=%s waterlogged=%v → 方块 %q", name, facing, waterlogged, got)
				}
				if got := registry.BlockStateWaterlogged(state); got != waterlogged {
					t.Errorf("%s facing=%s waterlogged=%v → 状态位 %v", name, facing, waterlogged, got)
				}
				if other, dup := seen[state]; dup {
					t.Errorf("%s 的状态 %d 同时对应 facing=%s 与 facing=%s", name, state, other, facing)
				}
				seen[state] = facing
			}
		}
		if len(seen) != 12 {
			t.Errorf("%s 状态数 = %d, want 12", name, len(seen))
		}
		defaultState, ok := registry.BlockStateIDs[name]
		if !ok {
			t.Fatalf("缺少方块 %s", name)
		}
		if got := amethystTestState(t, name, "up", false); got != defaultState {
			t.Errorf("%s 的 up+不含水状态 = %d, want 默认状态 %d", name, got, defaultState)
		}
	}
}

// TestBuddingAmethystGrowsBudStages 验证母岩的随机刻沿同一方向把小芽推进到
// 中芽、大芽、成熟簇，并且每一步都保留 facing、保持不含水；成熟簇不再变化。
func TestBuddingAmethystGrowsBudStages(t *testing.T) {
	instance := newHopperTestServer(t)
	w := instance.testWorld()
	x, y, z := amethystTestSpot(t, instance)
	key := containerKey{dim: world.DimensionOverworld, x: x, y: y, z: z}

	// 走完整随机刻路径（登记表 + 3/4096 选中 + 分发）等到第一个小芽。
	instance.registerCrop(world.DimensionOverworld, x, y, z)
	if !isGrowableCropState(w.BlockAt(x, y, z)) {
		t.Fatal("紫水晶母岩未登记为随机刻方块")
	}
	budPos := [3]int{}
	dirIndex := -1
	for i := 0; i < 400000 && dirIndex < 0; i++ {
		instance.tickCrops()
		if d, name, pos, ok := amethystBudDirection(instance, w, x, y, z); ok && name == smallAmethystBudName {
			dirIndex, budPos = d, pos
		}
	}
	if dirIndex < 0 {
		t.Fatal("紫水晶母岩在 400000 tick 内没有长出小紫水晶芽")
	}
	facing := amethystFacingOrder[amethystDirections[dirIndex].facingIndex]
	wantSmall := amethystTestState(t, smallAmethystBudName, facing, false)
	if got := w.BlockAt(budPos[0], budPos[1], budPos[2]); got != wantSmall {
		t.Fatalf("小芽状态 = %d, want %d（facing=%s，不含水）", got, wantSmall, facing)
	}

	for _, want := range []string{mediumAmethystBudName, largeAmethystBudName, amethystClusterName} {
		grew := false
		for i := 0; i < 200000 && !grew; i++ {
			instance.tickBuddingAmethystAt(w, key)
			name, ok := instance.blockNameOf(w.BlockAt(budPos[0], budPos[1], budPos[2]))
			grew = ok && name == want
		}
		if !grew {
			t.Fatalf("紫水晶芽在 200000 次随机刻内没有推进到 %s", want)
		}
		wantState := amethystTestState(t, want, facing, false)
		if got := w.BlockAt(budPos[0], budPos[1], budPos[2]); got != wantState {
			t.Fatalf("%s 状态 = %d, want %d（facing=%s，不含水）", want, got, wantState, facing)
		}
	}

	// 成熟簇是终点：继续随机刻不再改变。
	cluster := amethystTestState(t, amethystClusterName, facing, false)
	for i := 0; i < 20000; i++ {
		instance.tickBuddingAmethystAt(w, key)
	}
	if got := w.BlockAt(budPos[0], budPos[1], budPos[2]); got != cluster {
		t.Fatalf("成熟簇在继续随机刻后变为 %d, want %d", got, cluster)
	}
}

// TestBuddingAmethystWaterloggedBudStopsGrowing 验证水源中长出的芽带
// waterlogged=true，且含水的芽不再推进（原版 randomTick 要求目标芽未含水）。
func TestBuddingAmethystWaterloggedBudStopsGrowing(t *testing.T) {
	instance := newHopperTestServer(t)
	w := instance.testWorld()
	x, y, z := amethystTestSpot(t, instance)
	key := containerKey{dim: world.DimensionOverworld, x: x, y: y, z: z}
	for _, dir := range amethystDirections {
		if !w.SetBlock(x+dir.offset[0], y+dir.offset[1], z+dir.offset[2], world.WaterBlock) {
			t.Fatal("放置水源失败")
		}
	}
	if info, ok := fluidInfoOf(world.WaterBlock); !ok || !info.source {
		t.Fatal("world.WaterBlock 不是水源")
	}

	dirIndex := -1
	budPos := [3]int{}
	for i := 0; i < 200000 && dirIndex < 0; i++ {
		instance.tickBuddingAmethystAt(w, key)
		if d, name, pos, ok := amethystBudDirection(instance, w, x, y, z); ok && name == smallAmethystBudName {
			dirIndex, budPos = d, pos
		}
	}
	if dirIndex < 0 {
		t.Fatal("水源中的紫水晶母岩没有长出小芽")
	}
	facing := amethystFacingOrder[amethystDirections[dirIndex].facingIndex]
	wantWet := amethystTestState(t, smallAmethystBudName, facing, true)
	if got := w.BlockAt(budPos[0], budPos[1], budPos[2]); got != wantWet {
		t.Fatalf("含水的芽状态 = %d, want %d（facing=%s，waterlogged=true）", got, wantWet, facing)
	}

	for i := 0; i < 20000; i++ {
		instance.tickBuddingAmethystAt(w, key)
	}
	if got := w.BlockAt(budPos[0], budPos[1], budPos[2]); got != wantWet {
		t.Fatalf("含水的芽在继续随机刻后变为 %d, want %d", got, wantWet)
	}
}

// TestAmethystBuddingIgnoresOtherBlocks 验证母岩的随机刻只推进紫水晶芽/簇：
// 石头与作物邻居保持不变，紫水晶芽本身不参与随机刻登记。
func TestAmethystBuddingIgnoresOtherBlocks(t *testing.T) {
	instance := newHopperTestServer(t)
	w := instance.testWorld()
	x, y, z := amethystTestSpot(t, instance)
	key := containerKey{dim: world.DimensionOverworld, x: x, y: y, z: z}
	wheat, ok := registry.BlockStateIDs["minecraft:wheat"]
	if !ok {
		t.Fatal("缺少小麦方块状态")
	}
	for _, dir := range amethystDirections {
		px, py, pz := x+dir.offset[0], y+dir.offset[1], z+dir.offset[2]
		state := world.StoneBlock
		if dir.offset == [3]int{0, 1, 0} {
			state = wheat
		}
		if !w.SetBlock(px, py, pz, state) {
			t.Fatalf("放置邻居方块失败 (%d,%d,%d)", px, py, pz)
		}
	}
	for i := 0; i < 20000; i++ {
		instance.tickBuddingAmethystAt(w, key)
	}
	for _, dir := range amethystDirections {
		px, py, pz := x+dir.offset[0], y+dir.offset[1], z+dir.offset[2]
		want := world.StoneBlock
		if dir.offset == [3]int{0, 1, 0} {
			want = wheat
		}
		if got := w.BlockAt(px, py, pz); got != want {
			t.Errorf("邻居 (%d,%d,%d) = %d, want %d", px, py, pz, got, want)
		}
	}
	if got := w.BlockAt(x, y, z); got != registry.BlockStateIDs[buddingAmethystName] {
		t.Errorf("母岩本身 = %d, want %d", got, registry.BlockStateIDs[buddingAmethystName])
	}
	if isGrowableCropState(amethystTestState(t, amethystClusterName, "up", false)) {
		t.Error("紫水晶簇不应参与随机刻登记")
	}
	if isGrowableCropState(world.StoneBlock) {
		t.Error("石头不应参与随机刻登记")
	}
}

// TestAmethystClusterDropsShards 验证成熟簇的掉落：无精准采集掉 2–4 个
// 紫水晶碎片，时运 III 按 ore_drops 公式放大（数量必须是 base×倍数 的形式），
// 精准采集掉紫水晶簇本身。
func TestAmethystClusterDropsShards(t *testing.T) {
	instance := newHopperTestServer(t)
	cluster := amethystTestState(t, amethystClusterName, "up", false)

	for i := 0; i < 64; i++ {
		drops := instance.blockDrops(cluster, item.Empty())
		if len(drops) != 1 || drops[0].Item != "minecraft:amethyst_shard" {
			t.Fatalf("成熟簇掉落 = %+v, want minecraft:amethyst_shard", drops)
		}
		if drops[0].Count < 2 || drops[0].Count > 4 {
			t.Fatalf("成熟簇掉落数量 = %d, want 2–4", drops[0].Count)
		}
	}

	fortune := item.Stack{
		ItemID: mustItemID(t, "minecraft:diamond_pickaxe"),
		Count:  1,
		Enchantments: []item.EnchantmentEntry{{
			ID:    mustEnchantmentID(t, "minecraft:fortune"),
			Level: 3,
		}},
	}
	boosted := false
	for i := 0; i < 64; i++ {
		drops := instance.blockDrops(cluster, fortune)
		if len(drops) != 1 || drops[0].Item != "minecraft:amethyst_shard" {
			t.Fatalf("时运 III 掉落 = %+v, want minecraft:amethyst_shard", drops)
		}
		count := drops[0].Count
		if count < 2 || count > 16 {
			t.Fatalf("时运 III 掉落数量 = %d, want 2–16（2–4 × ore_drops 1–4）", count)
		}
		// 结果必须是 base（2–4）× ore_drops 倍数（1–4）。
		valid := false
		for base := int32(2); base <= 4; base++ {
			for multiplier := int32(1); multiplier <= 4; multiplier++ {
				if base*multiplier == count {
					valid = true
				}
			}
		}
		if !valid {
			t.Fatalf("时运 III 掉落数量 = %d 不是 base×倍数 的形式", count)
		}
		if count > 4 {
			boosted = true
		}
	}
	if !boosted {
		t.Error("时运 III 在 64 次结算中没有放大任何一次掉落")
	}

	silk := item.Stack{
		ItemID: mustItemID(t, "minecraft:diamond_pickaxe"),
		Count:  1,
		Enchantments: []item.EnchantmentEntry{{
			ID:    mustEnchantmentID(t, "minecraft:silk_touch"),
			Level: 1,
		}},
	}
	drops := instance.blockDrops(cluster, silk)
	if len(drops) != 1 || drops[0].Item != "minecraft:amethyst_cluster" || drops[0].Count != 1 {
		t.Errorf("精准采集掉落 = %+v, want minecraft:amethyst_cluster×1", drops)
	}
}

// TestAmethystBudsDropNothing 验证未成熟的芽无精准采集时没有掉落，
// 精准采集掉方块本身；紫水晶母岩无论如何都不掉落。
func TestAmethystBudsDropNothing(t *testing.T) {
	instance := newHopperTestServer(t)
	silk := item.Stack{
		ItemID: mustItemID(t, "minecraft:diamond_pickaxe"),
		Count:  1,
		Enchantments: []item.EnchantmentEntry{{
			ID:    mustEnchantmentID(t, "minecraft:silk_touch"),
			Level: 1,
		}},
	}
	for _, name := range []string{smallAmethystBudName, mediumAmethystBudName, largeAmethystBudName} {
		for _, waterlogged := range []bool{false, true} {
			state := amethystTestState(t, name, "north", waterlogged)
			if drops := instance.blockDrops(state, item.Empty()); len(drops) != 0 {
				t.Errorf("%s（waterlogged=%v）无精准采集掉落 = %+v, want 无掉落",
					name, waterlogged, drops)
			}
			drops := instance.blockDrops(state, silk)
			if len(drops) != 1 || drops[0].Item != name || drops[0].Count != 1 {
				t.Errorf("%s（waterlogged=%v）精准采集掉落 = %+v, want %s×1",
					name, waterlogged, drops, name)
			}
		}
	}
	budding, ok := registry.BlockStateIDs[buddingAmethystName]
	if !ok {
		t.Fatalf("缺少方块 %s", buddingAmethystName)
	}
	if drops := instance.blockDrops(budding, silk); len(drops) != 0 {
		t.Errorf("紫水晶母岩掉落 = %+v, want 无掉落", drops)
	}
}

// mustEnchantmentID 返回附魔注册表 ID。
func mustEnchantmentID(t *testing.T, name string) int32 {
	t.Helper()
	id, ok := registry.EnchantmentID(name)
	if !ok {
		t.Fatalf("缺少附魔 %s", name)
	}
	return id
}
