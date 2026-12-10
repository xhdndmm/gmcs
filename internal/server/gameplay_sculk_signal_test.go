//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/world"
)

// 幽匿传感器红石强度随距离衰减的回归测试：公式取公开近似
// max(1, 15 - floor(15 / detectionRange * distance))，普通传感器监听半径 8、
// calibrated_sculk_sensor 半径 16；比较器频率通道不随距离改变。

// sculkSignalFixture 放置一个传感器并清空其正东方 8 格、y=groundY+1 的走廊，
// 便于按精确距离触发振动且避免遮挡判定干扰。
type sculkSignalFixture struct {
	instance  *Server
	sensorPos [3]int
}

func newSculkSignalFixture(t *testing.T, sensorName string) sculkSignalFixture {
	t.Helper()
	instance := newHopperTestServer(t)
	groundY := hopperTestPad(t, instance, 8, 8, 2)
	w := instance.testWorld()
	// 清空东侧走廊：既保证振动路径无遮挡，也顺带加载对应区块（距离 8 会
	// 触及第二个区块）。
	for dx := 0; dx <= 8; dx++ {
		if !w.SetBlock(8+dx, groundY+1, 8, world.AirBlock) {
			t.Fatalf("清空走廊失败：(%d,%d,%d)", 8+dx, groundY+1, 8)
		}
	}
	placeBlockAt(t, instance, 8, groundY+1, 8, sensorName)
	return sculkSignalFixture{
		instance:  instance,
		sensorPos: [3]int{8, groundY + 1, 8},
	}
}

// vibrateAtDistance 在传感器中心正东方 distance 格处发出一次 step 振动。
func (f sculkSignalFixture) vibrateAtDistance(distance float64) {
	sx, sy, sz := float64(f.sensorPos[0])+0.5, float64(f.sensorPos[1])+0.5, float64(f.sensorPos[2])+0.5
	f.instance.emitVibration(world.DimensionOverworld, sx+distance, sy, sz, vibrationStep)
}

// tickThroughPhase 走完 active+cooldown，让传感器回到 inactive。
func (f sculkSignalFixture) tickThroughPhase() {
	for i := 0; i < sculkSensorActiveTicks+sculkSensorCooldownTicks; i++ {
		f.instance.tickSculk()
	}
}

// TestSculkSensorSignalScalesWithDistance 验证距离只影响红石强度通道：
// 传感器位置为 15、半径 8 时距离 4 为 8、距离 8 为 1，calibrated 半径 16 时
// 距离 8 为 8；相位走完后信号归 0。
func TestSculkSensorSignalScalesWithDistance(t *testing.T) {
	cases := []struct {
		name       string
		sensorName string
		distance   float64
		want       int
	}{
		{"传感器位置（距离 0）", sculkSensorBlockName, 0, 15},
		{"距离 4（半径 8）", sculkSensorBlockName, 4, 8},
		{"距离 8（半径 8）", sculkSensorBlockName, 8, 1},
		{"距离 8（calibrated 半径 16）", calibratedSculkSensorBlockName, 8, 8},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fixture := newSculkSignalFixture(t, tc.sensorName)
			fixture.vibrateAtDistance(tc.distance)
			if got := fixture.instance.sculkSensorSignal(world.DimensionOverworld, fixture.sensorPos); got != tc.want {
				t.Fatalf("距离 %g 的红石输出 = %d, want %d", tc.distance, got, tc.want)
			}
			// active 结束、cooldown 也结束后信号归 0，生命周期不变。
			fixture.tickThroughPhase()
			if got := fixture.instance.sculkSensorSignal(world.DimensionOverworld, fixture.sensorPos); got != 0 {
				t.Fatalf("inactive 后红石输出 = %d, want 0", got)
			}
		})
	}
}

// TestSculkSensorSignalStrengthFormula 直接锁定距离→强度公式的取值。
func TestSculkSensorSignalStrengthFormula(t *testing.T) {
	cases := []struct {
		distance float64
		radius   int
		want     int
	}{
		{0, sculkSensorListenerRadius, 15},
		{1, sculkSensorListenerRadius, 14},
		{4, sculkSensorListenerRadius, 8},
		{7, sculkSensorListenerRadius, 2},
		{8, sculkSensorListenerRadius, 1},
		{0, calibratedSculkSensorListenerRadius, 15},
		{8, calibratedSculkSensorListenerRadius, 8},
		{16, calibratedSculkSensorListenerRadius, 1},
	}
	for _, tc := range cases {
		if got := sculkSensorSignalStrengthFor(tc.distance, tc.radius); got != tc.want {
			t.Fatalf("distance=%g radius=%d: strength = %d, want %d", tc.distance, tc.radius, got, tc.want)
		}
	}
}

// TestSculkSensorSignalStaysWithinRange 验证半径内任意距离都夹在 1..15。
func TestSculkSensorSignalStaysWithinRange(t *testing.T) {
	for distance := 0.0; distance <= float64(calibratedSculkSensorListenerRadius); distance += 0.25 {
		for _, radius := range []int{sculkSensorListenerRadius, calibratedSculkSensorListenerRadius} {
			if got := sculkSensorSignalStrengthFor(distance, radius); got < 1 || got > sculkSensorSignalStrength {
				t.Fatalf("distance=%g radius=%d: strength = %d, 不在 1..%d", distance, radius, got, sculkSensorSignalStrength)
			}
		}
	}
}

// TestSculkSensorComparatorIgnoresDistance 验证距离只影响红石强度通道，比较器
// 读到的振动频率不随距离改变。
func TestSculkSensorComparatorIgnoresDistance(t *testing.T) {
	instance := newHopperTestServer(t)
	groundY := hopperTestPad(t, instance, 8, 8, 2)
	w := instance.testWorld()
	// 清空传感器东侧 4 格走廊。
	for dx := 0; dx <= 4; dx++ {
		if !w.SetBlock(8+dx, groundY+1, 8, world.AirBlock) {
			t.Fatalf("清空走廊失败：(%d,%d,%d)", 8+dx, groundY+1, 8)
		}
	}
	placeBlockAt(t, instance, 8, groundY+1, 8, sculkSensorBlockName)
	sensorPos := [3]int{8, groundY + 1, 8}
	comparatorPos := comparatorReadingEastChest(t, instance, 8, groundY+1, 8)

	// 距离 4 的 step 振动：红石强度衰减到 8，比较器仍读 step 频率。
	instance.emitVibration(world.DimensionOverworld, 8.5+4, float64(groundY)+1.5, 8.5, vibrationStep)
	if got := instance.sculkSensorSignal(world.DimensionOverworld, sensorPos); got != 8 {
		t.Fatalf("距离 4 传感器红石输出 = %d, want 8", got)
	}
	if got := instance.sculkSensorAnalogSignal(world.DimensionOverworld, sensorPos); got != vibrationFrequencyStep {
		t.Fatalf("距离 4 传感器模拟输出 = %d, want %d", got, vibrationFrequencyStep)
	}
	if got := comparatorSignalAt(t, instance, comparatorPos); got != vibrationFrequencyStep {
		t.Fatalf("距离 4 比较器输出 = %d, want %d", got, vibrationFrequencyStep)
	}
}
