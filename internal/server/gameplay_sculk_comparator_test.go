//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 幽匿传感器比较器回归测试：比较器读传感器的“最近一次振动频率”，而红石网络
// 仍然拿到固定 15（两套通道），并且相位/冷却逻辑不变。

// sculkComparatorFixture 放置一个 sculk_sensor 和它西侧朝东读取的比较器
// （facing=east 表示输入侧在东侧，即传感器本身）。
type sculkComparatorFixture struct {
	sensorPos     [3]int
	comparatorPos [3]int
}

func newSculkComparatorFixture(t *testing.T, instance *Server) sculkComparatorFixture {
	t.Helper()
	groundY := hopperTestPad(t, instance, 8, 8, 2)
	placeBlockAt(t, instance, 8, groundY+1, 8, sculkSensorBlockName)
	fixture := sculkComparatorFixture{
		sensorPos:     [3]int{8, groundY + 1, 8},
		comparatorPos: comparatorReadingEastChest(t, instance, 8, groundY+1, 8),
	}
	if kind := sculkBlockKindOf(instance.testWorld().BlockAt(fixture.sensorPos[0], fixture.sensorPos[1], fixture.sensorPos[2])); kind != sculkBlockSensor {
		t.Fatalf("传感器方块类别 = %v, want sculkBlockSensor", kind)
	}
	return fixture
}

// vibrateAtSensor 在传感器中心发出一次指定来源的振动。
func (f sculkComparatorFixture) vibrateAtSensor(instance *Server, kind vibrationKind) {
	x, y, z := f.sensorPos[0], f.sensorPos[1], f.sensorPos[2]
	instance.emitVibration(world.DimensionOverworld, float64(x)+0.5, float64(y)+0.5, float64(z)+0.5, kind)
}

// TestSculkSensorComparatorReadsVibrationFrequency 验证 step/放置/破坏三种振动
// 后比较器分别读到各自的频率，而传感器的红石强度始终是 15。
func TestSculkSensorComparatorReadsVibrationFrequency(t *testing.T) {
	instance := newHopperTestServer(t)
	fixture := newSculkComparatorFixture(t, instance)
	w := instance.testWorld()

	cases := []struct {
		kind vibrationKind
		name string
		want int
	}{
		{vibrationStep, "step", vibrationFrequencyStep},
		{vibrationBlockPlace, "block_place", vibrationFrequencyBlockPlace},
		{vibrationBlockDestroy, "block_destroy", vibrationFrequencyBlockDestroy},
	}
	// 频率表本身的三档必须互不相同且落在原版 1–15 范围内，否则下面的
	// “比较器读数 = 频率”断言无法区分来源。
	seen := make(map[int]string, len(cases))
	for _, tc := range cases {
		if tc.want < 1 || tc.want > 15 {
			t.Fatalf("%s 的频率 %d 不在 1–15", tc.name, tc.want)
		}
		if other, dup := seen[tc.want]; dup {
			t.Fatalf("%s 与 %s 的频率重复：%d", tc.name, other, tc.want)
		}
		seen[tc.want] = tc.name
	}

	for _, tc := range cases {
		fixture.vibrateAtSensor(instance, tc.kind)
		// 红石通道：激活期固定 15。
		if got := instance.sculkSensorSignal(world.DimensionOverworld, fixture.sensorPos); got != sculkSensorSignalStrength {
			t.Fatalf("%s：传感器红石输出 = %d, want %d", tc.name, got, sculkSensorSignalStrength)
		}
		if got := instance.blockOwnSignal(w, fixture.sensorPos, w.BlockAt(fixture.sensorPos[0], fixture.sensorPos[1], fixture.sensorPos[2]), "east"); got != sculkSensorSignalStrength {
			t.Fatalf("%s：传感器向东发射 = %d, want %d", tc.name, got, sculkSensorSignalStrength)
		}
		// 比较器通道：最近一次振动频率。
		comparatorState := w.BlockAt(fixture.comparatorPos[0], fixture.comparatorPos[1], fixture.comparatorPos[2])
		if got := instance.comparatorInputSignal(w, fixture.comparatorPos, comparatorState); got != tc.want {
			t.Fatalf("%s：比较器输入 = %d, want %d", tc.name, got, tc.want)
		}
		if got := comparatorSignalAt(t, instance, fixture.comparatorPos); got != tc.want {
			t.Fatalf("%s：比较器输出 = %d, want %d", tc.name, got, tc.want)
		}
		// 走完 active+cooldown，让传感器回到 inactive 才能接收下一次振动。
		for i := 0; i < sculkSensorActiveTicks+sculkSensorCooldownTicks; i++ {
			instance.tickSculk()
		}
		if phase, ok := sculkSensorPhaseOf(w.BlockAt(fixture.sensorPos[0], fixture.sensorPos[1], fixture.sensorPos[2])); !ok || phase != sculkSensorInactive {
			t.Fatalf("%s：相位 = %v ok=%v, want inactive", tc.name, phase, ok)
		}
	}
}

// TestSculkSensorComparatorWithoutVibrationIsZero 验证没有振动时比较器读 0，
// 而不是把传感器当成固定 15 的信号源。
func TestSculkSensorComparatorWithoutVibrationIsZero(t *testing.T) {
	instance := newHopperTestServer(t)
	fixture := newSculkComparatorFixture(t, instance)

	if got := instance.sculkSensorSignal(world.DimensionOverworld, fixture.sensorPos); got != 0 {
		t.Fatalf("未激活传感器红石输出 = %d, want 0", got)
	}
	if got := instance.sculkSensorAnalogSignal(world.DimensionOverworld, fixture.sensorPos); got != 0 {
		t.Fatalf("未振动传感器模拟输出 = %d, want 0", got)
	}
	if got := comparatorSignalAt(t, instance, fixture.comparatorPos); got != 0 {
		t.Fatalf("未振动时比较器输出 = %d, want 0", got)
	}
}

// TestSculkSensorComparatorHoldsFrequencyThroughCooldown 锁定相位与频率的
// 生命周期：冷却期振动被忽略、频率不变；回到 inactive 后频率（以及比较器
// 读数）归 0，且红石输出在 active 结束时先归 0。
func TestSculkSensorComparatorHoldsFrequencyThroughCooldown(t *testing.T) {
	instance := newHopperTestServer(t)
	fixture := newSculkComparatorFixture(t, instance)
	w := instance.testWorld()

	fixture.vibrateAtSensor(instance, vibrationStep)
	if got := comparatorSignalAt(t, instance, fixture.comparatorPos); got != vibrationFrequencyStep {
		t.Fatalf("step 振动后比较器输出 = %d, want %d", got, vibrationFrequencyStep)
	}

	// active 结束进入 cooldown：红石输出归 0，但比较器仍读到上次频率。
	for i := 0; i < sculkSensorActiveTicks; i++ {
		instance.tickSculk()
	}
	if got := instance.sculkSensorSignal(world.DimensionOverworld, fixture.sensorPos); got != 0 {
		t.Fatalf("冷却期传感器红石输出 = %d, want 0", got)
	}
	if phase, ok := sculkSensorPhaseOf(w.BlockAt(fixture.sensorPos[0], fixture.sensorPos[1], fixture.sensorPos[2])); !ok || phase != sculkSensorCooldown {
		t.Fatalf("相位 = %v ok=%v, want cooldown", phase, ok)
	}

	// 冷却期的振动被忽略：频率保持 step，而不是变成破坏方块的频率。
	fixture.vibrateAtSensor(instance, vibrationBlockDestroy)
	if got := instance.sculkSensorAnalogSignal(world.DimensionOverworld, fixture.sensorPos); got != vibrationFrequencyStep {
		t.Fatalf("冷却期振动后的模拟输出 = %d, want %d", got, vibrationFrequencyStep)
	}

	// cooldown 结束：运行时表项丢弃，比较器回到 0。
	for i := 0; i < sculkSensorCooldownTicks; i++ {
		instance.tickSculk()
	}
	if got := instance.sculkSensorAnalogSignal(world.DimensionOverworld, fixture.sensorPos); got != 0 {
		t.Fatalf("inactive 后模拟输出 = %d, want 0", got)
	}
	if got := comparatorSignalAt(t, instance, fixture.comparatorPos); got != 0 {
		t.Fatalf("inactive 后比较器输出 = %d, want 0", got)
	}
}

// TestSculkVibrationFrequencyTable 是频率表的守卫测试：传感器接收的三种来源
// 各有 1–15 内的非零频率，尖啸（不进传感器）没有频率。
func TestSculkVibrationFrequencyTable(t *testing.T) {
	cases := []struct {
		kind vibrationKind
		name string
	}{
		{vibrationStep, "step"},
		{vibrationBlockPlace, "block_place"},
		{vibrationBlockDestroy, "block_destroy"},
	}
	for _, tc := range cases {
		frequency := vibrationFrequency(tc.kind)
		if frequency < 1 || frequency > 15 {
			t.Fatalf("%s 的频率 = %d, 不在 1–15", tc.name, frequency)
		}
	}
	if got := vibrationFrequency(vibrationShriek); got != 0 {
		t.Fatalf("尖啸频率 = %d, want 0（尖啸不进入传感器）", got)
	}
}

// 保证传感器状态识别在测试世界里可用（区间表自校验失败会让上面的用例
// 静默退化成“没有振动”）。
func TestSculkComparatorFixtureRecognizesSensorState(t *testing.T) {
	state, ok := registry.BlockStateIDs[sculkSensorBlockName]
	if !ok {
		t.Fatal("缺少 sculk_sensor")
	}
	if kind := sculkBlockKindOf(state); kind != sculkBlockSensor {
		t.Fatalf("默认 sculk_sensor 状态类别 = %v, want sculkBlockSensor", kind)
	}
}
