//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 农业/骨粉行为回归测试（F27 farm 批次）：
//   - 可可豆骨粉只提升一级并保留 facing；
//   - 西瓜/南瓜茎结果接受耕地支撑，并要求光照与生长速度判定；
//   - 竹子骨粉追加 1–2 格且总高度不超过 16；
//   - 甘蔗骨粉在三格高度处停止；
//   - 垂泪藤/缠怨藤骨粉沿生长方向追加若干格。
//
// 审计结果：候选 1（胡萝卜/马铃薯/甜菜骨粉）已由 applyBoneMeal 的通用
// CropBlock 路径实现，候选 3（下界疣生长）已由 netherWartRandomTick 的
// 1/10 规则实现；按“已实现则替换同子系统项”的要求，本批改为补齐缺失的
// 垂泪藤/缠怨藤骨粉（同为 farming.go 的随机刻植物）。
//
// 这些测试使用无玩家服务器，直接调用 applyBoneMeal/tryGrowStemFruit，
// 避免依赖网络交互与随机刻选中概率。

// TestF27FarmCocoaBoneMealGrowsOneStage 验证可可豆骨粉每次只提升 1 级
// （原版 CocoaBlock.performBonemeal），并保持 facing；满龄不接受骨粉。
func TestF27FarmCocoaBoneMealGrowsOneStage(t *testing.T) {
	instance := newHopperTestServer(t)
	w := instance.testWorld()
	const x, y, z = 20, 80, 20
	state, ok := cocoaStateWithFacing(0, 3) // age=0、facing=east
	if !ok {
		t.Fatal("缺少 age=0/facing=east 的可可豆状态")
	}
	if !w.SetBlock(x, y, z, state) {
		t.Fatal("放置可可豆失败")
	}
	if !instance.applyBoneMeal(w, world.DimensionOverworld, [3]int{x, y, z}, state) {
		t.Fatal("age=0 的可可豆应接受骨粉")
	}
	wantAgeOne, _ := cocoaStateWithFacing(1, 3)
	if got := w.BlockAt(x, y, z); got != wantAgeOne {
		t.Fatalf("骨粉后可可豆 = %d, want %d（age=1、facing 不变）", got, wantAgeOne)
	}
	if !instance.applyBoneMeal(w, world.DimensionOverworld, [3]int{x, y, z}, wantAgeOne) {
		t.Fatal("age=1 的可可豆应接受骨粉")
	}
	wantAgeTwo, _ := cocoaStateWithFacing(2, 3)
	if got := w.BlockAt(x, y, z); got != wantAgeTwo {
		t.Fatalf("第二次骨粉后可可豆 = %d, want %d（age=2、facing 不变）", got, wantAgeTwo)
	}
	if instance.applyBoneMeal(w, world.DimensionOverworld, [3]int{x, y, z}, wantAgeTwo) {
		t.Fatal("满龄可可豆不应接受骨粉")
	}
	if got := w.BlockAt(x, y, z); got != wantAgeTwo {
		t.Fatalf("满龄可可豆状态被改变：%d, want %d", got, wantAgeTwo)
	}
}

// TestF27FarmStemFruitUsesFarmlandSupport 验证西瓜茎结果接受耕地支撑
// （原版 StemBlock 结果判定为 FARMLAND 或 #minecraft:dirt）。
func TestF27FarmStemFruitUsesFarmlandSupport(t *testing.T) {
	instance := newHopperTestServer(t)
	x, groundY, z := farmTestSpot(t, instance)
	w := instance.testWorld()
	for dx := -1; dx <= 1; dx++ {
		for dz := -1; dz <= 1; dz++ {
			setFarmland(t, instance, x+dx, groundY, z+dz, 7)
			if !w.SetBlock(x+dx, groundY+1, z+dz, world.AirBlock) {
				t.Fatal("清空茎周围空气失败")
			}
		}
	}
	stemDefault, ok := registry.BlockStateIDs["minecraft:melon_stem"]
	if !ok {
		t.Fatal("缺少 minecraft:melon_stem")
	}
	stem, ok := registry.BlockStateWithAge(stemDefault, 7)
	if !ok || !w.SetBlock(x, groundY+1, z, stem) {
		t.Fatal("放置 age=7 西瓜茎失败")
	}
	key := containerKey{dim: world.DimensionOverworld, x: x, y: groundY + 1, z: z}
	attached := stem
	grew := false
	for attempt := 0; attempt < 2000 && !grew; attempt++ {
		next, ok := instance.tryGrowStemFruit(w, key, stem)
		if ok {
			attached = next
			grew = true
		}
	}
	if !grew {
		t.Fatal("耕地上方的西瓜茎未结果")
	}
	if name := blockNameOfState(attached); name != "minecraft:attached_melon_stem" {
		t.Fatalf("结果后茎 = %q, want minecraft:attached_melon_stem", name)
	}
	fruit, ok := registry.BlockStateIDs["minecraft:melon"]
	if !ok {
		t.Fatal("缺少 minecraft:melon")
	}
	found := false
	for _, direction := range [][2]int{{0, -1}, {0, 1}, {-1, 0}, {1, 0}} {
		fx, fz := x+direction[0], z+direction[1]
		if w.BlockAt(fx, groundY+1, fz) != fruit {
			continue
		}
		if !isFarmlandState(w.BlockAt(fx, groundY, fz)) {
			t.Fatalf("西瓜 (%d,%d) 下方不是耕地", fx, fz)
		}
		found = true
	}
	if !found {
		t.Fatal("未在茎的相邻位置找到西瓜")
	}
}

// TestF27FarmStemFruitRequiresLight 验证无光时南瓜茎不会结果：原版
// StemBlock.randomTick 在 age=7 时仍要求 rawBrightness >= 9。
func TestF27FarmStemFruitRequiresLight(t *testing.T) {
	instance := newHopperTestServer(t)
	x, z := 40, 40
	groundY := darkFarmSpot(t, instance, x, z)
	w := instance.testWorld()
	dirt, ok := registry.BlockStateIDs["minecraft:dirt"]
	if !ok {
		t.Fatal("缺少 minecraft:dirt")
	}
	// 用泥土支撑隔离光照门槛（耕地支撑已由上一个测试覆盖）。
	for dx := -1; dx <= 1; dx++ {
		for dz := -1; dz <= 1; dz++ {
			if !w.SetBlock(x+dx, groundY, z+dz, dirt) ||
				!w.SetBlock(x+dx, groundY+1, z+dz, world.AirBlock) {
				t.Fatal("布置无光茎测试场地失败")
			}
		}
	}
	stemDefault, ok := registry.BlockStateIDs["minecraft:pumpkin_stem"]
	if !ok {
		t.Fatal("缺少 minecraft:pumpkin_stem")
	}
	stem, ok := registry.BlockStateWithAge(stemDefault, 7)
	if !ok || !w.SetBlock(x, groundY+1, z, stem) {
		t.Fatal("放置 age=7 南瓜茎失败")
	}
	if light := cropLightLevel(w, x, groundY+1, z); light >= cropGrowthLight {
		t.Fatalf("无光测试场地仍有光照：%d", light)
	}
	key := containerKey{dim: world.DimensionOverworld, x: x, y: groundY + 1, z: z}
	for attempt := 0; attempt < 200; attempt++ {
		if _, ok := instance.tryGrowStemFruit(w, key, stem); ok {
			t.Fatal("无光处的南瓜茎不应结果")
		}
	}
	if got := w.BlockAt(x, groundY+1, z); got != stem {
		t.Fatalf("无光处的南瓜茎状态被改变：%d, want %d", got, stem)
	}
	for _, direction := range [][2]int{{0, -1}, {0, 1}, {-1, 0}, {1, 0}} {
		if got := w.BlockAt(x+direction[0], groundY+1, z+direction[1]); got != world.AirBlock {
			t.Fatalf("无光处生成了南瓜：state=%d", got)
		}
	}
}

// TestF27FarmBambooBoneMealCap 验证竹子骨粉每次追加 1–2 格，总高度不超过
// 原版 BambooStalkBlock.MAX_HEIGHT=16；顶格 stage=1 时停止生长。
func TestF27FarmBambooBoneMealCap(t *testing.T) {
	instance := newHopperTestServer(t)
	w := instance.testWorld()
	const x, z = 30, 30
	groundY := hopperTestPad(t, instance, x, z, 40)
	base, ok := registry.BlockStateIDs[bambooBlockName]
	if !ok {
		t.Fatal("缺少 minecraft:bamboo")
	}
	y0 := groundY + 1
	for i := 0; i < 10; i++ {
		if !w.SetBlock(x, y0+i, z, base) {
			t.Fatalf("放置第 %d 格竹子失败", i)
		}
	}
	pos := [3]int{x, y0, z}
	if !instance.applyBoneMeal(w, world.DimensionOverworld, pos, base) {
		t.Fatal("竹子应接受骨粉")
	}
	if height := bambooColumnHeight(w, x, y0, z); height < 11 || height > 12 {
		t.Fatalf("一次竹子骨粉后高度 = %d, want 11–12（追加 1–2 格）", height)
	}
	for attempt := 0; attempt < 20 && bambooColumnHeight(w, x, y0, z) < bambooMaxHeight; attempt++ {
		instance.applyBoneMeal(w, world.DimensionOverworld, pos, base)
	}
	if height := bambooColumnHeight(w, x, y0, z); height != bambooMaxHeight {
		t.Fatalf("竹子骨粉后高度 = %d, want %d", height, bambooMaxHeight)
	}
	if instance.applyBoneMeal(w, world.DimensionOverworld, pos, base) {
		t.Fatal("达到高度上限的竹子不应继续接受骨粉")
	}

	// 顶格 stage=1（停止生长）时，即使总高度未满也不应追加。
	sx := x + 1
	for i := 0; i < 4; i++ {
		if !w.SetBlock(sx, y0+i, z, base) {
			t.Fatalf("放置 stage 测试竹子失败（%d）", i)
		}
	}
	stageOne := base + 1 // age=0、leaves=none、stage=1
	if !w.SetBlock(sx, y0+3, z, stageOne) {
		t.Fatal("设置 stage=1 顶格失败")
	}
	if instance.applyBoneMeal(w, world.DimensionOverworld, [3]int{sx, y0, z}, base) {
		t.Fatal("stage=1 的竹子顶格不应接受骨粉")
	}
}

// TestF27FarmSugarCaneBoneMealCap 验证甘蔗骨粉在三格高度处停止（与随机刻
// 的三格上限一致）。
func TestF27FarmSugarCaneBoneMealCap(t *testing.T) {
	instance := newHopperTestServer(t)
	w := instance.testWorld()
	const x, z = 32, 32
	groundY := hopperTestPad(t, instance, x, z, 10)
	base, ok := registry.BlockStateIDs[sugarCaneBlockName]
	if !ok {
		t.Fatal("缺少 minecraft:sugar_cane")
	}
	y0 := groundY + 1
	for i := 0; i < 3; i++ {
		if !w.SetBlock(x, y0+i, z, base) {
			t.Fatalf("放置第 %d 格甘蔗失败", i)
		}
	}
	if instance.applyBoneMeal(w, world.DimensionOverworld, [3]int{x, y0, z}, base) {
		t.Fatal("三格高的甘蔗不应继续接受骨粉")
	}
	if got := w.BlockAt(x, y0+3, z); got != world.AirBlock {
		t.Fatalf("三格高甘蔗上方出现了新方块：%d", got)
	}

	// 两格高时补到三格，之后不再增长。
	if !w.SetBlock(x, y0+2, z, world.AirBlock) {
		t.Fatal("移除第三格甘蔗失败")
	}
	if !instance.applyBoneMeal(w, world.DimensionOverworld, [3]int{x, y0 + 1, z}, base) {
		t.Fatal("两格高的甘蔗应接受骨粉")
	}
	if got := w.BlockAt(x, y0+2, z); got != base {
		t.Fatalf("甘蔗第三格 = %d, want %d", got, base)
	}
	if instance.applyBoneMeal(w, world.DimensionOverworld, [3]int{x, y0 + 2, z}, base) {
		t.Fatal("补到三格后的甘蔗不应继续接受骨粉")
	}
}

// TestF27FarmGrowingVinesBoneMeal 验证垂泪藤/缠怨藤骨粉沿生长方向追加
// 若干格，并保持 age 逐格递增、原尖端变为本体。
func TestF27FarmGrowingVinesBoneMeal(t *testing.T) {
	instance := newHopperTestServer(t)
	w := instance.testWorld()
	const x, z = 50, 50
	groundY := hopperTestPad(t, instance, x, z, 40)

	// 垂泪藤向下生长。
	weeping, ok := growingVinesStateWithAge(weepingVinesBlockName, 0)
	if !ok {
		t.Fatal("缺少 weeping_vines age=0 状态")
	}
	weepingY := groundY + 28
	if !w.SetBlock(x, weepingY, z, weeping) {
		t.Fatal("放置垂泪藤尖端失败")
	}
	if !instance.applyBoneMeal(w, world.DimensionOverworld, [3]int{x, weepingY, z}, weeping) {
		t.Fatal("垂泪藤应接受骨粉")
	}
	if name := blockNameOfState(w.BlockAt(x, weepingY, z)); name != weepingVinesPlantBlockName {
		t.Fatalf("垂泪藤原尖端 = %q, want %q", name, weepingVinesPlantBlockName)
	}
	weepingAge := 0
	for dy := 1; dy <= growingVinesMaxAge; dy++ {
		state := w.BlockAt(x, weepingY-dy, z)
		name := blockNameOfState(state)
		if name == weepingVinesBlockName {
			age, ok := growingVinesAgeOf(state, weepingVinesBlockName)
			if !ok || age != dy {
				t.Fatalf("垂泪藤尖端 age = %d ok=%v, want %d", age, ok, dy)
			}
			weepingAge = age
		} else if name != weepingVinesPlantBlockName {
			break
		}
	}
	if weepingAge < 1 {
		t.Fatal("垂泪藤骨粉未向下生长")
	}

	// 缠怨藤向上生长。
	twisting, ok := growingVinesStateWithAge(twistingVinesBlockName, 0)
	if !ok {
		t.Fatal("缺少 twisting_vines age=0 状态")
	}
	twistingX := x + 1
	twistingY := groundY + 1
	if !w.SetBlock(twistingX, twistingY, z, twisting) {
		t.Fatal("放置缠怨藤尖端失败")
	}
	if !instance.applyBoneMeal(w, world.DimensionOverworld, [3]int{twistingX, twistingY, z}, twisting) {
		t.Fatal("缠怨藤应接受骨粉")
	}
	if name := blockNameOfState(w.BlockAt(twistingX, twistingY, z)); name != twistingVinesPlantBlockName {
		t.Fatalf("缠怨藤原尖端 = %q, want %q", name, twistingVinesPlantBlockName)
	}
	twistingAge := 0
	for dy := 1; dy <= growingVinesMaxAge; dy++ {
		state := w.BlockAt(twistingX, twistingY+dy, z)
		name := blockNameOfState(state)
		if name == twistingVinesBlockName {
			age, ok := growingVinesAgeOf(state, twistingVinesBlockName)
			if !ok || age != dy {
				t.Fatalf("缠怨藤尖端 age = %d ok=%v, want %d", age, ok, dy)
			}
			twistingAge = age
		} else if name != twistingVinesPlantBlockName {
			break
		}
	}
	if twistingAge < 1 {
		t.Fatal("缠怨藤骨粉未向上生长")
	}
}
