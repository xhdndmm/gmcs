//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 避雷针的红石输出（原版 LightningRodBlock）：
//   - 雷击命中避雷针时置 powered=true（保留 facing/waterlogged）；
//   - powered 时向所有方向发射 15 信号；
//   - 计划刻在 8 tick 后把 powered 复位，重复雷击重新计时；
//   - 氧化只换方块家族名并保留属性，不打断计时。
//
// 客户端视觉（避雷针点亮贴图 / 法线动画）不在本文件验证范围。

// lightningRodTestServer 创建一个只含主世界、无生物的测试服务器。
func lightningRodTestServer(t *testing.T) *Server {
	t.Helper()
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { instance.testWorld().Close() })
	return instance
}

// placeLightningRodTestBlock 放置避雷针（未氧化、未打蜡）并广播方块更新，
// 让服务器把位置登记进避雷针索引。
func placeLightningRodTestBlock(t *testing.T, instance *Server, x, y, z int, facing, powered, waterlogged string) uint16 {
	t.Helper()
	state := placeState(t, instance, x, y, z, "minecraft:lightning_rod", map[string]string{
		"facing": facing, "powered": powered, "waterlogged": waterlogged,
	})
	instance.broadcastBlockUpdate(world.DimensionOverworld, x, y, z, int32(state))
	return state
}

// placeWireWithSupport 在 (x, y, z) 放置一根红石线，并在下方铺石块作为支撑。
func placeWireWithSupport(t *testing.T, instance *Server, x, y, z int) {
	t.Helper()
	w := instance.testWorld()
	stone, ok := registry.BlockStateIDs["minecraft:stone"]
	if !ok {
		t.Fatal("缺少 minecraft:stone")
	}
	w.SetBlock(x, y-1, z, stone)
	placeState(t, instance, x, y, z, wireName,
		map[string]string{"east": "none", "north": "none", "power": "0", "south": "none", "west": "none"})
}

// TestLightningRodPoweredByStrike 验证雷击被避雷针引导后避雷针进入 powered、
// 保留其它属性，并让相邻红石线/红石灯立刻收到 15 信号。
func TestLightningRodPoweredByStrike(t *testing.T) {
	instance := lightningRodTestServer(t)
	w := instance.testWorld()
	if !instance.lightningEnabled {
		t.Fatal("闪电系统未启用")
	}
	instance.setWeatherParameters(0, 6000, true, true)

	spawnX, spawnY, spawnZ := redstoneBase(instance)
	baseX, strikeY, baseZ := spawnX, spawnY, spawnZ
	for x := baseX - 8; x <= baseX+8; x++ {
		for z := baseZ - 8; z <= baseZ+8; z++ {
			w.SetBlock(x, strikeY, z, world.AirBlock)
		}
	}
	rodX, rodZ := baseX+5, baseZ
	placeLightningRodTestBlock(t, instance, rodX, strikeY, rodZ, "north", "false", "false")
	// 东侧红石线（自带支撑）与西侧红石灯，用于观察 15 信号。
	placeWireWithSupport(t, instance, rodX+1, strikeY, rodZ)
	placeState(t, instance, rodX-1, strikeY, rodZ, lampName, map[string]string{"lit": "false"})

	instance.strikeLightning(baseX, baseZ)

	name, props := blockProps(t, instance, rodX, strikeY, rodZ)
	if name != "minecraft:lightning_rod" || props["powered"] != "true" {
		t.Fatalf("避雷针被雷击后 = %s %v, want powered=true", name, props)
	}
	if props["facing"] != "north" || props["waterlogged"] != "false" {
		t.Fatalf("雷击改变了避雷针其它属性: %v", props)
	}
	for _, dir := range []string{"north", "south", "east", "west", "up", "down"} {
		if got := instance.emittedSignal(w, [3]int{rodX, strikeY, rodZ}, dir); got != 15 {
			t.Fatalf("powered 避雷针向 %s 发射 %d, want 15", dir, got)
		}
	}
	if power := wirePowerOf(w.BlockAt(rodX+1, strikeY, rodZ)); power != 15 {
		t.Fatalf("避雷针旁红石线 power = %d, want 15", power)
	}
	if _, lampProps := blockProps(t, instance, rodX-1, strikeY, rodZ); lampProps["lit"] != "true" {
		t.Fatalf("避雷针旁红石灯 = %v, want lit=true", lampProps)
	}
	if !instance.hasRedstoneTick(world.DimensionOverworld, [3]int{rodX, strikeY, rodZ}) {
		t.Fatal("雷击后没有安排复位计划刻")
	}
}

// TestLightningRodSignalExpiresAfterEightTicks 验证 powered 持续 8 tick 后由
// 计划刻复位为 false，红石线随之回到 0。
func TestLightningRodSignalExpiresAfterEightTicks(t *testing.T) {
	instance := lightningRodTestServer(t)
	w := instance.testWorld()
	baseX, baseY, baseZ := redstoneBase(instance)
	pos := [3]int{baseX, baseY + 1, baseZ}
	for dx := -1; dx <= 1; dx++ {
		w.SetBlock(baseX+dx, baseY+1, baseZ, world.AirBlock)
	}
	placeLightningRodTestBlock(t, instance, baseX, baseY+1, baseZ, "up", "false", "false")
	placeWireWithSupport(t, instance, baseX+1, baseY+1, baseZ)

	instance.powerLightningRod(w, pos)
	if _, props := blockProps(t, instance, baseX, baseY+1, baseZ); props["powered"] != "true" {
		t.Fatal("powerLightningRod 未置 powered=true")
	}
	if power := wirePowerOf(w.BlockAt(baseX+1, baseY+1, baseZ)); power != 15 {
		t.Fatalf("供电后红石线 power = %d, want 15", power)
	}

	for tick := 1; tick < lightningRodPoweredTicks; tick++ {
		instance.tickRedstone()
		if _, props := blockProps(t, instance, baseX, baseY+1, baseZ); props["powered"] != "true" {
			t.Fatalf("第 %d tick 避雷针提前复位", tick)
		}
	}
	instance.tickRedstone()
	if _, props := blockProps(t, instance, baseX, baseY+1, baseZ); props["powered"] != "false" {
		t.Fatalf("第 %d tick 避雷针 = %v, want powered=false", lightningRodPoweredTicks, props)
	}
	if power := wirePowerOf(w.BlockAt(baseX+1, baseY+1, baseZ)); power != 0 {
		t.Fatalf("复位后红石线 power = %d, want 0", power)
	}
	if instance.hasRedstoneTick(world.DimensionOverworld, pos) {
		t.Fatal("复位后仍残留计划刻")
	}
}

// TestLightningRodRepeatedStrikeRefreshesTimer 验证 powered 期间再次雷击会
// 重新计时（8 tick 从第二次雷击开始算），且不会残留第二个计划刻。
func TestLightningRodRepeatedStrikeRefreshesTimer(t *testing.T) {
	instance := lightningRodTestServer(t)
	w := instance.testWorld()
	baseX, baseY, baseZ := redstoneBase(instance)
	pos := [3]int{baseX, baseY + 1, baseZ}
	w.SetBlock(baseX, baseY+1, baseZ, world.AirBlock)
	placeLightningRodTestBlock(t, instance, baseX, baseY+1, baseZ, "up", "false", "false")

	instance.powerLightningRod(w, pos)
	for i := 0; i < 5; i++ {
		instance.tickRedstone()
	}
	instance.powerLightningRod(w, pos)
	for i := 0; i < 5; i++ {
		instance.tickRedstone()
	}
	if _, props := blockProps(t, instance, baseX, baseY+1, baseZ); props["powered"] != "true" {
		t.Fatalf("第二次雷击 5 tick 后 = %v, want powered=true（未刷新计时）", props)
	}
	for i := 0; i < 3; i++ {
		instance.tickRedstone()
	}
	if _, props := blockProps(t, instance, baseX, baseY+1, baseZ); props["powered"] != "false" {
		t.Fatalf("第二次雷击 8 tick 后 = %v, want powered=false", props)
	}
	if instance.hasRedstoneTick(world.DimensionOverworld, pos) {
		t.Fatal("刷新计时后残留多个计划刻")
	}
}

// TestLightningRodOxidationKeepsPowerAndSignal 验证氧化（换方块家族名、保留
// 属性）不会清掉 powered、信号或计时。
func TestLightningRodOxidationKeepsPowerAndSignal(t *testing.T) {
	instance := lightningRodTestServer(t)
	w := instance.testWorld()
	baseX, baseY, baseZ := redstoneBase(instance)
	pos := [3]int{baseX, baseY + 1, baseZ}
	w.SetBlock(baseX, baseY+1, baseZ, world.AirBlock)
	placeLightningRodTestBlock(t, instance, baseX, baseY+1, baseZ, "north", "false", "true")

	instance.powerLightningRod(w, pos)
	key := containerKey{dim: world.DimensionOverworld, x: baseX, y: baseY + 1, z: baseZ}
	if !instance.applyCopperOxidation(w, key, "minecraft:exposed_lightning_rod") {
		t.Fatal("氧化未生效")
	}
	name, props := blockProps(t, instance, baseX, baseY+1, baseZ)
	if name != "minecraft:exposed_lightning_rod" {
		t.Fatalf("氧化后方块 = %s, want minecraft:exposed_lightning_rod", name)
	}
	if props["powered"] != "true" || props["facing"] != "north" || props["waterlogged"] != "true" {
		t.Fatalf("氧化改变了避雷针属性: %v, want powered=true facing=north waterlogged=true", props)
	}
	if got := instance.emittedSignal(w, pos, "north"); got != 15 {
		t.Fatalf("氧化后的 powered 避雷针发射 %d, want 15", got)
	}
	if !instance.hasRedstoneTick(world.DimensionOverworld, pos) {
		t.Fatal("氧化后复位计划刻丢失")
	}
	for i := 0; i < lightningRodPoweredTicks; i++ {
		instance.tickRedstone()
	}
	name, props = blockProps(t, instance, baseX, baseY+1, baseZ)
	if name != "minecraft:exposed_lightning_rod" || props["powered"] != "false" {
		t.Fatalf("氧化后计划刻复位 = %s %v, want exposed_lightning_rod powered=false", name, props)
	}
	if props["waterlogged"] != "true" {
		t.Fatalf("复位改变了 waterlogged: %v", props)
	}
}

// TestLightningRodPoweredStatesEmitFifteen 覆盖避雷针家族的 8 个方块（未氧化/
// exposed/weathered/oxidized × 打蜡）× 24 个状态：powered=true 的 12 个状态
// 向六个方向都发射 15，powered=false 的 12 个状态发射 0。
func TestLightningRodPoweredStatesEmitFifteen(t *testing.T) {
	instance := lightningRodTestServer(t)
	w := instance.testWorld()
	pos := [3]int{0, 100, 0}
	dirs := []string{"north", "south", "east", "west", "up", "down"}
	total := 0
	poweredCount := 0
	for name := range lightningRodBlockNames {
		states := registry.BlockPropertyStates[name]
		if len(states) != 24 {
			t.Fatalf("%s 有 %d 个属性状态, want 24", name, len(states))
		}
		for _, state := range states {
			if !isLightningRodState(state.ID) {
				t.Fatalf("%s 的状态 %d 未被 isLightningRodState 覆盖", name, state.ID)
			}
			want := 0
			if state.Props["powered"] == "true" {
				want = 15
				poweredCount++
			}
			for _, dir := range dirs {
				if got := instance.blockOwnSignal(w, pos, state.ID, dir); got != want {
					t.Fatalf("%s 状态 %d (powered=%s) 向 %s 发射 %d, want %d",
						name, state.ID, state.Props["powered"], dir, got, want)
				}
			}
			total++
		}
	}
	if total != 8*24 || poweredCount != 8*12 {
		t.Fatalf("覆盖 %d 个状态（其中 powered %d 个）, want %d/%d",
			total, poweredCount, 8*24, 8*12)
	}
}
