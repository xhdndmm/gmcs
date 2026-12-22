//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// F27 天气/火焰行为回归测试：
//   - 闪电点火要求下方顶面完整（原版 LightningBolt 的 isFaceSturdy(UP)）；
//   - 火焰自身位置下雨时不再向周围空气蔓延；
//   - checkBurnOut/蔓延新生成的火方块必须自行排程，否则永远不会推进；
//   - 雪层不能落在 snow_layer_cannot_survive_on（冰/浮冰/屏障）上；
//   - 雪层融化在所有维度生效，而不只是主世界。

// TestF27WeatherLightningFireRequiresSturdyTop 验证闪电只在下方方块顶面完整
// 时点火：栅栏顶面不完整，不应生成火；石头顶面完整，应生成火。普通落雷与
// 引雷三叉戟的命中点两条路径都覆盖。
func TestF27WeatherLightningFireRequiresSturdyTop(t *testing.T) {
	instance := newHopperTestServer(t)
	w := instance.testWorld()
	instance.setWeatherParameters(0, 6000, true, true)

	x, z := 100, 100
	groundY := hopperTestPad(t, instance, x, z, 3)
	fence, ok := registry.BlockStateIDs["minecraft:oak_fence"]
	if !ok {
		t.Fatal("缺少栅栏方块状态")
	}

	// 普通落雷：空气下方是栅栏（顶面不完整）→ 不点火。
	if !w.SetBlock(x, groundY+1, z, fence) {
		t.Fatal("放置栅栏失败")
	}
	instance.strikeLightning(x, z)
	if got := w.BlockAt(x, groundY+2, z); got != world.AirBlock {
		t.Fatalf("栅栏上方被点燃：方块 = %d, want 空气", got)
	}

	// 对照：空气下方是石头（顶面完整）→ 点火。
	if !w.SetBlock(x+2, groundY+1, z, world.StoneBlock) {
		t.Fatal("放置石头失败")
	}
	instance.strikeLightning(x+2, z)
	if got := w.BlockAt(x+2, groundY+2, z); got == world.AirBlock {
		t.Fatal("石头顶面完整，闪电应点火")
	}

	// 引雷三叉戟的指定点落雷走同一支撑判定。
	if !w.SetBlock(x-2, groundY+1, z, fence) {
		t.Fatal("放置栅栏失败")
	}
	instance.strikeLightningAtPoint(world.DimensionOverworld, float64(x-2)+0.5, float64(groundY+2), float64(z)+0.5)
	if got := w.BlockAt(x-2, groundY+2, z); got != world.AirBlock {
		t.Fatalf("引雷命中点栅栏上方被点燃：方块 = %d, want 空气", got)
	}
}

// TestF27WeatherRainBlocksFireSpread 验证火焰自身位置下雨时不向周围空气蔓延
// （原版 FireBlock.tick 的蔓延循环受 isRainingAt(pos) 门控）。布局与既有
// 蔓延测试一致：火旁有干草块保证火焰不会因无燃料熄灭，观察的空气位在
// 干草块旁；雨天反复推进也不能出现新火。
func TestF27WeatherRainBlocksFireSpread(t *testing.T) {
	instance, w, dim, baseX, floorY, baseZ := fireTestSetup(t, "F27RainSpread")

	hay, err := registry.BlockStateID("minecraft:hay_block")
	if err != nil {
		t.Fatal(err)
	}
	firePos := [3]int{baseX, floorY, baseZ}
	hayPos := [3]int{baseX + 1, floorY, baseZ}
	targetPos := [3]int{baseX + 1, floorY, baseZ - 1}
	// 保证火焰所在列露天（fluidBase 只清空平台上方 4 格，树冠可能仍在更高处）。
	for _, pos := range [][3]int{firePos, hayPos, targetPos} {
		for dy := 0; dy <= 40; dy++ {
			w.SetBlock(pos[0], pos[1]+dy, pos[2], world.AirBlock)
		}
	}
	if !w.SetBlock(hayPos[0], hayPos[1], hayPos[2], hay) {
		t.Fatal("放置干草块失败")
	}
	if !w.SetBlock(targetPos[0], targetPos[1], targetPos[2], world.AirBlock) {
		t.Fatal("清空目标位置失败")
	}
	instance.setWeatherParameters(0, 6000, true, false)
	if !instance.isRainingAt(dim, firePos[0], firePos[1], firePos[2]) {
		t.Fatal("测试位置应处于降雨中")
	}

	fire, ok := fireStateForAge(fireBlockName, 0)
	if !ok {
		t.Fatal("缺少火焰状态")
	}
	for i := 0; i < 20000; i++ {
		if w.BlockAt(hayPos[0], hayPos[1], hayPos[2]) != hay {
			w.SetBlock(hayPos[0], hayPos[1], hayPos[2], hay)
		}
		w.SetBlock(firePos[0], firePos[1], firePos[2], fire)
		instance.fireTickBody(w, dim, firePos, map[string]string{"age": "0"})
		if name, _, ok := registry.StateProps(w.BlockAt(targetPos[0], targetPos[1], targetPos[2])); ok && name == fireBlockName {
			t.Fatalf("雨天火焰蔓延到了 %v", targetPos)
		}
	}
}

// TestF27WeatherNewFireSchedulesTick 验证 checkBurnOut 点燃的方块与蔓延新生成的
// 火方块都会排程自己的计划刻（原版 FireBlock.onPlace）。没有排程时新火永远
// 不会推进/熄灭。
func TestF27WeatherNewFireSchedulesTick(t *testing.T) {
	instance, w, dim, baseX, floorY, baseZ := fireTestSetup(t, "F27FireSched")

	hay, err := registry.BlockStateID("minecraft:hay_block")
	if err != nil {
		t.Fatal(err)
	}
	firePos := [3]int{baseX, floorY, baseZ}
	hayPos := [3]int{baseX + 1, floorY, baseZ}
	targetPos := [3]int{baseX + 1, floorY, baseZ - 1}
	if !w.SetBlock(hayPos[0], hayPos[1], hayPos[2], hay) {
		t.Fatal("放置干草块失败")
	}
	if !w.SetBlock(targetPos[0], targetPos[1], targetPos[2], world.AirBlock) {
		t.Fatal("清空目标位置失败")
	}

	fire, ok := fireStateForAge(fireBlockName, 0)
	if !ok {
		t.Fatal("缺少火焰状态")
	}
	spread := false
	for i := 0; i < 20000 && !spread; i++ {
		if w.BlockAt(hayPos[0], hayPos[1], hayPos[2]) != hay {
			w.SetBlock(hayPos[0], hayPos[1], hayPos[2], hay)
		}
		w.SetBlock(firePos[0], firePos[1], firePos[2], fire)
		instance.fireTickBody(w, dim, firePos, map[string]string{"age": "0"})
		if name, _, ok := registry.StateProps(w.BlockAt(targetPos[0], targetPos[1], targetPos[2])); ok && name == fireBlockName {
			spread = true
		}
	}
	if !spread {
		t.Fatal("20000 次推进后火焰未蔓延到目标位置")
	}

	key := scheduledTickKey{
		containerKey: containerKey{dim: dim, x: targetPos[0], y: targetPos[1], z: targetPos[2]},
		kind:         fireBlockName,
	}
	instance.redstoneMu.Lock()
	ticks, scheduled := instance.redstoneTicks[key]
	instance.redstoneMu.Unlock()
	if !scheduled {
		t.Fatal("蔓延生成的火方块没有排程计划刻")
	}
	if ticks < 30 || ticks > 39 {
		t.Fatalf("新火计划刻延迟 = %d, want 30–39（fireTickDelay）", ticks)
	}

	// checkBurnOut 直接点燃相邻可燃方块的路径也必须排程。
	ignitePos := [3]int{baseX - 4, floorY, baseZ}
	planks, err := registry.BlockStateID("minecraft:oak_planks")
	if err != nil {
		t.Fatal(err)
	}
	ignited := false
	for i := 0; i < 2000 && !ignited; i++ {
		if w.BlockAt(ignitePos[0], ignitePos[1], ignitePos[2]) != planks {
			w.SetBlock(ignitePos[0], ignitePos[1], ignitePos[2], planks)
		}
		instance.fireCheckBurnOut(w, dim, ignitePos, 300, 0)
		if name, _, ok := registry.StateProps(w.BlockAt(ignitePos[0], ignitePos[1], ignitePos[2])); ok && name == fireBlockName {
			ignited = true
		}
	}
	if !ignited {
		t.Fatal("2000 次燃烧判定后可燃方块未被点燃")
	}
	igniteKey := scheduledTickKey{
		containerKey: containerKey{dim: dim, x: ignitePos[0], y: ignitePos[1], z: ignitePos[2]},
		kind:         fireBlockName,
	}
	instance.redstoneMu.Lock()
	igniteTicks, igniteScheduled := instance.redstoneTicks[igniteKey]
	instance.redstoneMu.Unlock()
	if !igniteScheduled {
		t.Fatal("checkBurnOut 点燃的火方块没有排程计划刻")
	}
	if igniteTicks < 30 || igniteTicks > 39 {
		t.Fatalf("checkBurnOut 新火计划刻延迟 = %d, want 30–39（fireTickDelay）", igniteTicks)
	}
}

// TestF27WeatherSnowRequiresSurvivableSupport 验证新落雪遵守原版
// SnowLayerBlock.canSurvive 的方块标签：冰、浮冰、屏障不能承载雪层；灵魂沙
// 通过 snow_layer_can_survive_on 标签承载雪层。
func TestF27WeatherSnowRequiresSurvivableSupport(t *testing.T) {
	instance := newHopperTestServer(t)
	x, z := 160, 160
	groundY := hopperTestPad(t, instance, x, z, 3)
	setColumnBiome(t, instance, x, z, world.BiomeSnowyPlains)
	w := instance.testWorld()

	for _, name := range []string{"minecraft:ice", "minecraft:packed_ice", "minecraft:barrier"} {
		state, ok := registry.BlockStateIDs[name]
		if !ok {
			t.Fatalf("缺少方块状态 %s", name)
		}
		if !w.SetBlock(x, groundY, z, state) {
			t.Fatalf("放置 %s 失败", name)
		}
		if instance.tryPrecipitation(w, x, z) {
			t.Fatalf("%s 上不应落雪", name)
		}
		if got := w.BlockAt(x, groundY+1, z); got != world.AirBlock {
			t.Fatalf("%s 上方出现方块 %d，want 空气", name, got)
		}
	}

	soulSand, ok := registry.BlockStateIDs["minecraft:soul_sand"]
	if !ok {
		t.Fatal("缺少灵魂沙方块状态")
	}
	if !w.SetBlock(x, groundY, z, soulSand) {
		t.Fatal("放置灵魂沙失败")
	}
	if !instance.tryPrecipitation(w, x, z) {
		t.Fatal("灵魂沙属于 snow_layer_can_survive_on，应能落雪")
	}
	snow, ok := snowLayerState(1)
	if !ok {
		t.Fatal("缺少雪层方块状态")
	}
	if got := w.BlockAt(x, groundY+1, z); got != snow {
		t.Fatalf("灵魂沙上方方块 = %d, want 雪层 %d", got, snow)
	}
}

// TestF27WeatherSnowMeltOutsideOverworld 验证雪层融化在所有维度生效：末地中
// 被方块光照亮的雪层也应融化，而不是只有主世界。
func TestF27WeatherSnowMeltOutsideOverworld(t *testing.T) {
	instance := newHopperTestServer(t)
	end := instance.worldFor(world.DimensionEnd)
	if end == nil {
		t.Fatal("末地世界不可用")
	}
	t.Cleanup(func() { _ = end.Close() })

	// 末地原点附近的高空方块位置（避免依赖出生点搜索）。
	x, y, z := 0, 100, 0
	snow, ok := snowLayerState(2)
	if !ok {
		t.Fatal("缺少雪层方块状态")
	}
	if !end.SetBlock(x, y, z, snow) {
		t.Fatal("在末地放置雪层失败")
	}
	glowstone, ok := registry.BlockStateIDs["minecraft:glowstone"]
	if !ok {
		t.Fatal("缺少荧石方块状态")
	}
	if !end.SetBlock(x+1, y, z, glowstone) {
		t.Fatal("在末地放置荧石失败")
	}
	if light := end.LightAt(x, y, z, false); light <= snowMeltBlockLight {
		t.Fatalf("末地雪层方块光 = %d, want > %d", light, snowMeltBlockLight)
	}
	instance.tryMeltSample(world.DimensionEnd, end, x, y, z)
	if got := end.BlockAt(x, y, z); got != world.AirBlock {
		t.Fatalf("融化后末地方块 = %d, want 空气", got)
	}
}
