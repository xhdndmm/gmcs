//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"strconv"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// F37 天气/时间残差回归测试：
//   - 雨天浇灭火焰必须跳过 infiniburn 标签上的永久燃烧（下界岩等）；
//   - 降雪群系只冻结静止水源，流动水/下落水保持原状；
//   - 闪电点燃的普通火必须自行排程计划刻，灵魂土上生成灵魂火且不排程；
//   - 睡眠跳夜跳到下一个清晨并保留天数，同时清除降雨/雷暴；
//   - 光照传感器从连续状态区间反解 power/inverted，按位置天空光输出；
//   - 光照传感器在没有天空光的维度（下界/末地）保持当前输出。

// TestF37WeatherFireInfiniburnRainExempt 验证下方方块属于
// infiniburn_overworld 时，普通火不会被降雨浇灭（原版 FireBlock.tick 的
// !blockState.is(infiniburn) 条件）。
func TestF37WeatherFireInfiniburnRainExempt(t *testing.T) {
	instance, w, dim, baseX, floorY, baseZ := fireTestSetup(t, "F37FireInfiniburn")
	netherrack, ok := registry.BlockStateIDs["minecraft:netherrack"]
	if !ok {
		t.Fatal("缺少下界岩方块状态")
	}
	if !registry.BlockTagContains("minecraft:infiniburn_overworld", netherrack) {
		t.Fatal("下界岩应属于 infiniburn_overworld")
	}
	firePos := [3]int{baseX, floorY, baseZ}
	// 该列必须露天，降雨判定才会命中火焰位置（清掉可能存在的树冠）。
	for dy := 0; dy <= 40; dy++ {
		w.SetBlock(firePos[0], firePos[1]+dy, firePos[2], world.AirBlock)
	}
	if !w.SetBlock(firePos[0], floorY-1, firePos[2], netherrack) {
		t.Fatal("放置下界岩失败")
	}
	fire, ok := fireStateForAge(fireBlockName, fireMaxAge)
	if !ok {
		t.Fatal("缺少火焰状态")
	}
	if !w.SetBlock(firePos[0], firePos[1], firePos[2], fire) {
		t.Fatal("放置火焰失败")
	}
	instance.setWeatherParameters(0, 6000, true, false)
	if !instance.isRainingAt(dim, firePos[0], firePos[1], firePos[2]) {
		t.Fatal("测试位置应处于降雨中")
	}

	// age=15 时每次推进的浇灭概率为 0.65；若没有 infiniburn 例外，200 次
	// 必然会把火焰移除。
	for i := 0; i < 200; i++ {
		instance.fireTickBody(w, dim, firePos, map[string]string{"age": "15"})
		if name, _, ok := registry.StateProps(w.BlockAt(firePos[0], firePos[1], firePos[2])); !ok || name != fireBlockName {
			t.Fatalf("infiniburn 上的火焰在第 %d 次推进后被移除", i+1)
		}
	}
}

// f37WaterState 返回指定 level 的水方块状态（0 为水源，1–8 为流动/下落）。
func f37WaterState(t *testing.T, level int) uint16 {
	t.Helper()
	state, ok := registry.BlockStateWithProps(waterBlockName, map[string]string{
		"level": strconv.Itoa(level),
	})
	if !ok {
		t.Fatalf("缺少 level=%d 的水方块状态", level)
	}
	return state
}

// TestF37WeatherFreezeOnlySourceWater 验证 Biome.shouldFreeze 的
// FluidState.isSource() 前提：降雪群系只冻结静止水源，流动水与下落水不结冰。
func TestF37WeatherFreezeOnlySourceWater(t *testing.T) {
	instance := newHopperTestServer(t)
	x, _, z := farmTestSpot(t, instance)
	setColumnBiome(t, instance, x, z, world.BiomeSnowyPlains)
	w := instance.testWorld()
	groundY := snowPad(t, instance, x, z)

	cases := []struct {
		name   string
		state  uint16
		freeze bool
	}{
		{name: "流动水 level=7", state: f37WaterState(t, 7), freeze: false},
		{name: "下落水 level=8", state: f37WaterState(t, 8), freeze: false},
		{name: "静止水源 level=0", state: f37WaterState(t, 0), freeze: true},
	}
	for _, tc := range cases {
		if !w.SetBlock(x, groundY+1, z, tc.state) {
			t.Fatalf("%s：放置流体失败", tc.name)
		}
		changed := instance.tryPrecipitation(w, x, z)
		if changed != tc.freeze {
			t.Fatalf("%s：tryPrecipitation = %v, want %v", tc.name, changed, tc.freeze)
		}
		got := w.BlockAt(x, groundY+1, z)
		if tc.freeze {
			ice, ok := registry.BlockStateIDs["minecraft:ice"]
			if !ok {
				t.Fatal("缺少冰方块状态")
			}
			if got != ice {
				t.Fatalf("%s：结冰后状态 = %d, want 冰 %d", tc.name, got, ice)
			}
		} else if got != tc.state {
			t.Fatalf("%s：不应结冰，状态 = %d, want %d", tc.name, got, tc.state)
		}
	}
}

// TestF37WeatherLightningFireScheduling 验证闪电点燃的普通火会像原版
// FireBlock.onPlace 一样排程下一次火焰 tick；灵魂土上落雷生成灵魂火，
// 灵魂火没有 tick，不应排程。
func TestF37WeatherLightningFireScheduling(t *testing.T) {
	instance := newHopperTestServer(t)
	w := instance.testWorld()
	instance.setWeatherParameters(0, 6000, true, true)

	// 普通落雷：石头地面上生成普通火并排程。
	x, z := 220, 220
	groundY := hopperTestPad(t, instance, x, z, 6)
	if !instance.isRainingAt(world.DimensionOverworld, x, groundY+1, z) {
		t.Fatal("普通落雷测试位置应处于降雨中")
	}
	instance.strikeLightning(x, z)
	firePos := [3]int{x, groundY + 1, z}
	if name, _, ok := registry.StateProps(w.BlockAt(firePos[0], firePos[1], firePos[2])); !ok || name != fireBlockName {
		t.Fatalf("落雷后火焰位置 = %q（ok=%v）, want minecraft:fire", name, ok)
	}
	if !instance.hasRedstoneTick(world.DimensionOverworld, firePos) {
		t.Fatal("落雷生成的普通火没有排程计划刻")
	}

	// 灵魂土上落雷：BaseFireBlock.getState 返回灵魂火，且不排程。
	x2, z2 := x+12, z
	groundY2 := hopperTestPad(t, instance, x2, z2, 6)
	soulSoil, ok := registry.BlockStateIDs["minecraft:soul_soil"]
	if !ok {
		t.Fatal("缺少灵魂土方块状态")
	}
	if !w.SetBlock(x2, groundY2, z2, soulSoil) {
		t.Fatal("放置灵魂土失败")
	}
	instance.strikeLightning(x2, z2)
	soulPos := [3]int{x2, groundY2 + 1, z2}
	if name, _, ok := registry.StateProps(w.BlockAt(soulPos[0], soulPos[1], soulPos[2])); !ok || name != soulFireBlockName {
		t.Fatalf("灵魂土落雷后状态 = %q（ok=%v）, want soul_fire", name, ok)
	}
	if instance.hasRedstoneTick(world.DimensionOverworld, soulPos) {
		t.Fatal("灵魂火不应排程火焰计划刻")
	}

	// 引雷三叉戟的指定点落雷走同一 helper，也必须排程。
	x3, z3 := x+24, z
	groundY3 := hopperTestPad(t, instance, x3, z3, 6)
	instance.strikeLightningAtPoint(world.DimensionOverworld,
		float64(x3)+0.5, float64(groundY3+1), float64(z3)+0.5)
	pointPos := [3]int{x3, groundY3 + 1, z3}
	if name, _, ok := registry.StateProps(w.BlockAt(pointPos[0], pointPos[1], pointPos[2])); !ok || name != fireBlockName {
		t.Fatalf("引雷命中后火焰位置 = %q（ok=%v）, want minecraft:fire", name, ok)
	}
	if !instance.hasRedstoneTick(world.DimensionOverworld, pointPos) {
		t.Fatal("引雷命中生成的普通火没有排程计划刻")
	}
}

// TestF37WeatherSleepSkipMorningAndClearWeather 验证睡眠跳夜按原版
// dayTime + 24000 向下取整跳到下一个清晨（保留天数），并清除降雨/雷暴。
func TestF37WeatherSleepSkipMorningAndClearWeather(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "F37Sleeper")
	defer conn.Close()
	defer instance.testWorld().Close()

	player := findSession(t, instance, "F37Sleeper")
	const today = int64(3)
	instance.worldAge.Store(today*worldDayLength + worldNightStart)
	instance.setWeatherParameters(0, 6000, true, true)
	if !instance.isRaining() || !instance.isThundering() {
		t.Fatal("测试前置：应处于下雨且打雷状态")
	}
	player.setSleeping(true)
	players := instance.playerSnapshot()
	for i := 0; i < sleepNightTicks; i++ {
		instance.tickSleep(players)
	}

	wantAge := (today + 1) * worldDayLength
	if got := instance.worldAge.Load(); got != wantAge {
		t.Fatalf("睡眠跳夜后 worldAge = %d, want %d（下一个清晨，保留天数）", got, wantAge)
	}
	if got := instance.worldAge.Load() % worldDayLength; got != 0 {
		t.Fatalf("睡眠跳夜后 dayTime = %d, want 0", got)
	}
	if instance.isRaining() || instance.isThundering() {
		t.Fatal("睡眠跳夜后应清除降雨与雷暴")
	}
	event, _ := decodeGameEvent(t, expectPlayPacket(t, conn, protocol.PlayPacketIDGameEvent))
	if event != gameEventStopRaining {
		t.Fatalf("睡眠放晴广播 Game Event = %d, want %d（停止下雨）", event, gameEventStopRaining)
	}
	if player.isSleeping() {
		t.Fatal("睡眠跳夜后玩家应醒来")
	}
}

// TestF37WeatherDaylightDetectorStateAndSkyLight 验证光照传感器的连续状态
// 区间反解、露天天光输出、方块遮挡降为 0、反相输出，以及无天空光维度
// （下界）保持当前输出。
func TestF37WeatherDaylightDetectorStateAndSkyLight(t *testing.T) {
	if _, ok := daylightDetectorStateRange(); !ok {
		t.Skip("daylight_detector 状态区间布局不可用")
	}
	// 先做 32 个状态的反解/构造往返，确认推断的区间布局自洽。
	for _, inverted := range []bool{false, true} {
		for power := 0; power < daylightDetectorPowerStates; power++ {
			state, ok := daylightDetectorStateWithPower(inverted, power)
			if !ok {
				t.Fatalf("构造状态失败：inverted=%v power=%d", inverted, power)
			}
			gotPower, gotInverted, ok := daylightDetectorStateOf(state)
			if !ok || gotPower != power || gotInverted != inverted {
				t.Fatalf("状态反解 = (%d,%v,%v), want (%d,%v,true)",
					gotPower, gotInverted, ok, power, inverted)
			}
		}
	}

	instance := newHopperTestServer(t)
	x, groundY, z := farmTestSpot(t, instance)
	w := instance.testWorld()
	instance.worldAge.Store(6000) // 正午：既有余弦曲线输出 15
	detectorPos := [3]int{x, groundY + 1, z}

	state, ok := daylightDetectorStateWithPower(false, 0)
	if !ok {
		t.Fatal("构造光照传感器状态失败")
	}
	if !w.SetBlock(detectorPos[0], detectorPos[1], detectorPos[2], state) {
		t.Fatal("放置光照传感器失败")
	}
	if got := w.LightAt(detectorPos[0], detectorPos[1], detectorPos[2], true); got != 15 {
		t.Fatalf("露天光照传感器的天空光 = %d, want 15", got)
	}
	instance.updateRedstoneAround(world.DimensionOverworld, detectorPos[0], detectorPos[1], detectorPos[2])
	if !instance.hasRedstoneTick(world.DimensionOverworld, detectorPos) {
		t.Fatal("光照传感器未排程计划刻")
	}
	for i := 0; i < daylightSensorInterval; i++ {
		instance.tickRedstone()
	}
	state = w.BlockAt(detectorPos[0], detectorPos[1], detectorPos[2])
	power, inverted, ok := daylightDetectorStateOf(state)
	if !ok || inverted || power != 15 {
		t.Fatalf("正午露天输出 = (%d,%v,%v), want (15,false,true)", power, inverted, ok)
	}
	if got := instance.blockOwnSignal(w, detectorPos, state, "up"); got != 15 {
		t.Fatalf("光照传感器红石信号 = %d, want 15", got)
	}

	// 用石头封死检测器上方与四个水平邻格：天空光只从六邻接方向传播，
	// 这样检测器位置的天空光才真正降到 0（只盖上方时仍会从侧面得到 14）。
	stone := world.StoneBlock
	for _, off := range [][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
		if !w.SetBlock(detectorPos[0]+off[0], detectorPos[1], detectorPos[2]+off[1], stone) {
			t.Fatal("放置遮挡方块失败")
		}
	}
	if !w.SetBlock(detectorPos[0], detectorPos[1]+1, detectorPos[2], stone) {
		t.Fatal("放置上方遮挡方块失败")
	}
	if got := w.LightAt(detectorPos[0], detectorPos[1], detectorPos[2], true); got != 0 {
		t.Fatalf("遮挡后光照传感器的天空光 = %d, want 0", got)
	}
	instance.updateRedstoneAround(world.DimensionOverworld, detectorPos[0], detectorPos[1], detectorPos[2])
	for i := 0; i < daylightSensorInterval; i++ {
		instance.tickRedstone()
	}
	state = w.BlockAt(detectorPos[0], detectorPos[1], detectorPos[2])
	power, inverted, ok = daylightDetectorStateOf(state)
	if !ok || inverted || power != 0 {
		t.Fatalf("遮挡后输出 = (%d,%v,%v), want (0,false,true)", power, inverted, ok)
	}

	// 反相：正午露天 15 反相后为 0。放到同一列上方的高空位置，
	// 避开相邻地表方块对天空光的水平影响。
	invPos := [3]int{x, groundY + 10, z}
	invertedState, ok := daylightDetectorStateWithPower(true, 15)
	if !ok {
		t.Fatal("构造反相光照传感器状态失败")
	}
	if !w.SetBlock(invPos[0], invPos[1], invPos[2], invertedState) {
		t.Fatal("放置反相光照传感器失败")
	}
	instance.updateRedstoneAround(world.DimensionOverworld, invPos[0], invPos[1], invPos[2])
	for i := 0; i < daylightSensorInterval; i++ {
		instance.tickRedstone()
	}
	invertedState = w.BlockAt(invPos[0], invPos[1], invPos[2])
	power, inverted, ok = daylightDetectorStateOf(invertedState)
	if !ok || !inverted || power != 0 {
		t.Fatalf("正午反相输出 = (%d,%v,%v), want (0,true,true)", power, inverted, ok)
	}

	// 下界没有天空光：调度仍在，但 power 保持放置时的值。
	nether := instance.worldFor(world.DimensionNether)
	if nether == nil {
		t.Fatal("下界世界不可用")
	}
	t.Cleanup(func() { _ = nether.Close() })
	netherState, ok := daylightDetectorStateWithPower(false, 7)
	if !ok {
		t.Fatal("构造下界光照传感器状态失败")
	}
	netherPos := [3]int{0, 100, 0}
	if !nether.SetBlock(netherPos[0], netherPos[1], netherPos[2], netherState) {
		t.Fatal("在下界放置光照传感器失败")
	}
	instance.updateRedstoneAround(world.DimensionNether, netherPos[0], netherPos[1], netherPos[2])
	for i := 0; i < daylightSensorInterval; i++ {
		instance.tickRedstone()
	}
	gotState := nether.BlockAt(netherPos[0], netherPos[1], netherPos[2])
	power, inverted, ok = daylightDetectorStateOf(gotState)
	if !ok || inverted || power != 7 {
		t.Fatalf("下界光照传感器输出 = (%d,%v,%v), want (7,false,true)", power, inverted, ok)
	}
	if !instance.hasRedstoneTick(world.DimensionNether, netherPos) {
		t.Fatal("下界光照传感器应继续排程采样")
	}
}
