//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"strconv"
	"testing"

	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 幽匿传感器频率表与 calibrated_sculk_sensor 过滤的回归测试。
//
// 期望值来自 1.21.11 server.jar 反编译的 VibrationSystem
// （VIBRATION_FREQUENCY_FOR_EVENT）与
// CalibratedSculkSensorBlockEntity.VibrationListener#canReceiveVibration：
// 校准输入非 0 时只接收频率等于输入的振动，输入为 0 时接收全部频率。

// TestVibrationFrequencyTableMatchesVanilla 逐项锁定原版 GameEvent 频率表
// （含 resonate_1..resonate_15），并确认原版表中没有频率的事件返回 0。
func TestVibrationFrequencyTableMatchesVanilla(t *testing.T) {
	want := map[vibrationKind]int{
		"block_activate":       10,
		"block_attach":         10,
		"block_change":         11,
		"block_close":          9,
		"block_deactivate":     9,
		"block_destroy":        12,
		"block_detach":         9,
		"block_open":           10,
		"block_place":          13,
		"container_close":      9,
		"container_open":       10,
		"drink":                8,
		"eat":                  8,
		"elytra_glide":         4,
		"entity_action":        4,
		"entity_damage":        7,
		"entity_die":           15,
		"entity_dismount":      5,
		"entity_interact":      6,
		"entity_mount":         6,
		"entity_place":         14,
		"equip":                5,
		"explode":              15,
		"flap":                 1,
		"fluid_pickup":         12,
		"fluid_place":          13,
		"hit_ground":           2,
		"instrument_play":      3,
		"item_interact_finish": 3,
		"lightning_strike":     14,
		"note_block_play":      10,
		"prime_fuse":           10,
		"projectile_land":      2,
		"projectile_shoot":     3,
		"shear":                6,
		"splash":               2,
		"step":                 1,
		"swim":                 1,
		"teleport":             14,
		"unequip":              4,
	}
	for i := 1; i <= 15; i++ {
		want[vibrationKind("resonate_"+strconv.Itoa(i))] = i
	}

	for kind, frequency := range want {
		if got := vibrationFrequency(kind); got != frequency {
			t.Errorf("vibrationFrequency(%q) = %d, want %d", kind, got, frequency)
		}
	}
	if len(vibrationFrequencies) != len(want) {
		t.Fatalf("频率表条目数 = %d, want %d", len(vibrationFrequencies), len(want))
	}

	// 原版频率表（VIBRATION_FREQUENCY_FOR_EVENT）中没有这些事件；普通传感器
	// 在 getGameEventFrequency == 0 时拒收。未知名字同样返回 0。
	for _, kind := range []vibrationKind{
		"item_interact_start",
		"jukebox_play",
		"jukebox_stop_play",
		"sculk_sensor_tendrils_clicking",
		vibrationShriek,
		"not_a_game_event",
	} {
		if got := vibrationFrequency(kind); got != 0 {
			t.Errorf("vibrationFrequency(%q) = %d, want 0（原版无频率）", kind, got)
		}
	}
}

// TestVibrationEmittingKindsUseVerifiedFrequencies 确认 gmcs 目前会发出的
// 振动来源都落在 VibrationSystem 表里，且频率常数与表一致。
func TestVibrationEmittingKindsUseVerifiedFrequencies(t *testing.T) {
	cases := []struct {
		kind vibrationKind
		want int
	}{
		{vibrationStep, vibrationFrequencyStep},
		{vibrationBlockPlace, vibrationFrequencyBlockPlace},
		{vibrationBlockDestroy, vibrationFrequencyBlockDestroy},
		{vibrationSwim, vibrationFrequencyStep},
		{vibrationSplash, vibrationFrequencyProjectile},
		{vibrationProjectileLand, vibrationFrequencyProjectile},
		{vibrationEntityInteract, vibrationFrequencyEntityInteract},
		{vibrationItemInteractFinish, vibrationFrequencyItemInteract},
		{vibrationEat, vibrationFrequencyDrink},
		{vibrationDrink, vibrationFrequencyDrink},
	}
	for _, tc := range cases {
		if got := vibrationFrequency(tc.kind); got != tc.want {
			t.Fatalf("vibrationFrequency(%q) = %d, want %d", tc.kind, got, tc.want)
		}
	}
}

// TestCalibratedSculkSensorFacingOfState 验证 calibrated_sculk_sensor 的
// facing 属性位于状态最外层（每 facing 96 个状态）；原版 EnumProperty 按
// Direction 枚举顺序过滤 Plane.HORIZONTAL，取值顺序为 north、south、
// west、east（对照同一属性的 furnace）。
func TestCalibratedSculkSensorFacingOfState(t *testing.T) {
	defaultState, ok := registry.BlockStateIDs[calibratedSculkSensorBlockName]
	if !ok {
		t.Fatal("缺少 calibrated_sculk_sensor")
	}
	r, ok := registry.BlockStateRangeOf(defaultState)
	if !ok || r.End-r.Start != 383 {
		t.Fatalf("calibrated_sculk_sensor 状态区间 = %+v ok=%v, want 384 个状态", r, ok)
	}
	// 默认状态 facing=north、power=0、phase=inactive、waterlogged=false，
	// 是每个 facing 组内偏移 1 的状态。
	if got, ok := calibratedSculkSensorFacingOf(defaultState); !ok || got != "north" {
		t.Fatalf("默认状态 facing = %q ok=%v, want north", got, ok)
	}
	for index, want := range [...]string{"north", "south", "west", "east"} {
		state := r.Start + uint16(index*96) + 1
		got, ok := calibratedSculkSensorFacingOf(state)
		if !ok || got != want {
			t.Fatalf("状态 %d 的 facing = %q ok=%v, want %q", state, got, ok, want)
		}
	}
	// 非 calibrated 传感器或区间外状态不猜布局。
	normal, ok := registry.BlockStateIDs[sculkSensorBlockName]
	if !ok {
		t.Fatal("缺少 sculk_sensor")
	}
	if facing, ok := calibratedSculkSensorFacingOf(normal); ok || facing != "" {
		t.Fatalf("普通传感器被解析出 facing = %q ok=%v", facing, ok)
	}
	if facing, ok := calibratedSculkSensorFacingOf(r.Start - 1); ok || facing != "" {
		t.Fatalf("区间外状态被解析出 facing = %q ok=%v", facing, ok)
	}
}

// TestCalibratedSculkSensorAcceptsFrequency 是过滤判定的纯函数测试：
// 校准输入 0 不过滤，非 0 时频率必须完全相等。
func TestCalibratedSculkSensorAcceptsFrequency(t *testing.T) {
	cases := []struct {
		frequency        int
		calibrationInput int
		want             bool
	}{
		{1, 0, true},
		{13, 0, true},
		{15, 0, true},
		{0, 0, true},
		{1, 1, true},
		{13, 13, true},
		{15, 15, true},
		{1, 15, false},
		{13, 15, false},
		{15, 13, false},
		{0, 15, false},
	}
	for _, tc := range cases {
		if got := calibratedSculkSensorAcceptsFrequency(tc.frequency, tc.calibrationInput); got != tc.want {
			t.Fatalf("accepts(frequency=%d, input=%d) = %v, want %v", tc.frequency, tc.calibrationInput, got, tc.want)
		}
	}
}

// setSculkSensorStateAt 直接写入一个指定的传感器状态。
func setSculkSensorStateAt(t *testing.T, instance *Server, x, y, z int, state uint16) {
	t.Helper()
	if !instance.testWorld().SetBlock(x, y, z, state) {
		t.Fatalf("SetBlock failed at (%d,%d,%d)", x, y, z)
	}
}

// calibratedSculkSensorStateWithFacing 返回指定 facing 的 calibrated_sculk_sensor
// 默认状态（power=0、phase=inactive、waterlogged=false）。
func calibratedSculkSensorStateWithFacing(t *testing.T, facing string) uint16 {
	t.Helper()
	defaultState, ok := registry.BlockStateIDs[calibratedSculkSensorBlockName]
	if !ok {
		t.Fatal("缺少 calibrated_sculk_sensor")
	}
	r, ok := registry.BlockStateRangeOf(defaultState)
	if !ok || r.End-r.Start != 383 {
		t.Fatalf("calibrated_sculk_sensor 状态区间 = %+v ok=%v", r, ok)
	}
	for index, name := range [...]string{"north", "south", "west", "east"} {
		if name == facing {
			return r.Start + uint16(index*96) + 1
		}
	}
	t.Fatalf("未知 facing：%s", facing)
	return 0
}

// TestCalibratedSculkSensorFiltersByCalibrationSignal 验证校准输入非 0 时
// 传感器只接收频率相同的振动，输入移除后恢复“接收全部频率”。
func TestCalibratedSculkSensorFiltersByCalibrationSignal(t *testing.T) {
	instance := newHopperTestServer(t)
	groundY := hopperTestPad(t, instance, 8, 8, 2)
	sensorPos := [3]int{8, groundY + 1, 8}
	sensorState := calibratedSculkSensorStateWithFacing(t, "north")
	setSculkSensorStateAt(t, instance, sensorPos[0], sensorPos[1], sensorPos[2], sensorState)
	// facing=north 的校准输入在 z-1 侧；红石块向所有方向发射 15。
	inputPos := [3]int{sensorPos[0], sensorPos[1], sensorPos[2] - 1}
	placeBlockAt(t, instance, inputPos[0], inputPos[1], inputPos[2], redstoneBlockName)

	w := instance.testWorld()
	if got := instance.calibratedSculkSensorCalibrationSignal(w, sensorPos, sensorState); got != 15 {
		t.Fatalf("校准输入 = %d, want 15", got)
	}

	vibrateAt := func(kind vibrationKind) {
		instance.emitVibration(world.DimensionOverworld,
			float64(sensorPos[0])+0.5, float64(sensorPos[1])+0.5, float64(sensorPos[2])+0.5, kind)
	}

	// block_place 频率 13 != 15：被过滤，传感器保持 inactive。
	vibrateAt(vibrationBlockPlace)
	if got := instance.sculkSensorAnalogSignal(world.DimensionOverworld, sensorPos); got != 0 {
		t.Fatalf("频率不匹配时模拟输出 = %d, want 0", got)
	}
	if got := instance.sculkSensorSignal(world.DimensionOverworld, sensorPos); got != 0 {
		t.Fatalf("频率不匹配时红石输出 = %d, want 0", got)
	}

	// entity_die 频率 15 == 15：接收并写入比较器频率。
	vibrateAt("entity_die")
	if got := instance.sculkSensorAnalogSignal(world.DimensionOverworld, sensorPos); got != vibrationFrequencyEntityDie {
		t.Fatalf("频率匹配时模拟输出 = %d, want %d", got, vibrationFrequencyEntityDie)
	}
	if got := instance.sculkSensorSignal(world.DimensionOverworld, sensorPos); got != sculkSensorSignalStrength {
		t.Fatalf("频率匹配时红石输出 = %d, want %d", got, sculkSensorSignalStrength)
	}

	// 走完 active+cooldown 回到 inactive，再移除校准输入。
	for i := 0; i < sculkSensorActiveTicks+sculkSensorCooldownTicks; i++ {
		instance.tickSculk()
	}
	if phase, ok := sculkSensorPhaseOf(w.BlockAt(sensorPos[0], sensorPos[1], sensorPos[2])); !ok || phase != sculkSensorInactive {
		t.Fatalf("相位 = %v ok=%v, want inactive", phase, ok)
	}
	instance.testWorld().SetBlock(inputPos[0], inputPos[1], inputPos[2], world.AirBlock)
	if got := instance.calibratedSculkSensorCalibrationSignal(w, sensorPos, sensorState); got != 0 {
		t.Fatalf("移除校准输入后的输入 = %d, want 0", got)
	}
	vibrateAt(vibrationStep)
	if got := instance.sculkSensorAnalogSignal(world.DimensionOverworld, sensorPos); got != vibrationFrequencyStep {
		t.Fatalf("无校准输入时模拟输出 = %d, want %d", got, vibrationFrequencyStep)
	}
}

// TestCalibratedSculkSensorReadsInputOnFacingSide 验证校准输入读取的是
// facing 方向的相邻方块，而不是固定一侧。
func TestCalibratedSculkSensorReadsInputOnFacingSide(t *testing.T) {
	instance := newHopperTestServer(t)
	groundY := hopperTestPad(t, instance, 8, 8, 2)
	sensorPos := [3]int{8, groundY + 1, 8}
	// facing=east：输入侧在 x+1；北侧放红石块不应被读取。
	sensorState := calibratedSculkSensorStateWithFacing(t, "east")
	setSculkSensorStateAt(t, instance, sensorPos[0], sensorPos[1], sensorPos[2], sensorState)
	placeBlockAt(t, instance, sensorPos[0], sensorPos[1], sensorPos[2]-1, redstoneBlockName)

	w := instance.testWorld()
	if got := instance.calibratedSculkSensorCalibrationSignal(w, sensorPos, sensorState); got != 0 {
		t.Fatalf("北侧红石块不应被 facing=east 读到，输入 = %d", got)
	}
	placeBlockAt(t, instance, sensorPos[0]+1, sensorPos[1], sensorPos[2], redstoneBlockName)
	if got := instance.calibratedSculkSensorCalibrationSignal(w, sensorPos, sensorState); got != 15 {
		t.Fatalf("东侧红石块的校准输入 = %d, want 15", got)
	}
}

// TestSculkSensorWithoutCalibrationAcceptsAllFrequencies 验证普通传感器没有
// 校准过滤，频率表中任意频率都会写入比较器通道。
func TestSculkSensorWithoutCalibrationAcceptsAllFrequencies(t *testing.T) {
	instance := newHopperTestServer(t)
	groundY := hopperTestPad(t, instance, 8, 8, 2)
	sensorPos := [3]int{8, groundY + 1, 8}
	placeBlockAt(t, instance, sensorPos[0], sensorPos[1], sensorPos[2], sculkSensorBlockName)

	for _, tc := range []struct {
		kind vibrationKind
		want int
	}{
		{vibrationStep, vibrationFrequencyStep},
		{vibrationBlockPlace, vibrationFrequencyBlockPlace},
		{"entity_die", vibrationFrequencyEntityDie},
	} {
		instance.emitVibration(world.DimensionOverworld,
			float64(sensorPos[0])+0.5, float64(sensorPos[1])+0.5, float64(sensorPos[2])+0.5, tc.kind)
		if got := instance.sculkSensorAnalogSignal(world.DimensionOverworld, sensorPos); got != tc.want {
			t.Fatalf("%q 的模拟输出 = %d, want %d", tc.kind, got, tc.want)
		}
		for i := 0; i < sculkSensorActiveTicks+sculkSensorCooldownTicks; i++ {
			instance.tickSculk()
		}
	}
}
