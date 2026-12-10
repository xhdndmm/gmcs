//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 幽匿测试：玩家 step 振动激活传感器并发出尖啸；尖啸累计 4 次后在
// can_summon=true 的尖啸者上方召唤监守者。

// TestSculkSensorTriggersShriekerAndWarden 验证 sensor→shrieker→warden 链路。
func TestSculkSensorTriggersShriekerAndWarden(t *testing.T) {
	instance := newHopperTestServer(t)
	groundY := hopperTestPad(t, instance, 8, 8, 8)
	w := instance.testWorld()
	sensorState, ok := registry.BlockStateIDs[sculkSensorBlockName]
	if !ok {
		t.Fatal("缺少 sculk_sensor")
	}
	shriekerState, ok := sculkShriekerStateFor(true, false, false)
	if !ok {
		t.Fatal("无法构造 can_summon 尖啸者状态")
	}
	if !w.SetBlock(8, groundY+1, 8, sensorState) || !w.SetBlock(10, groundY+1, 8, shriekerState) {
		t.Fatal("无法放置幽匿方块")
	}
	if sculkBlockKindOf(sensorState) != sculkBlockSensor || sculkBlockKindOf(shriekerState) != sculkBlockShrieker {
		t.Fatal("幽匿方块状态识别失败")
	}

	// 传感器附近的 step 振动：激活传感器并投递一次尖啸。
	instance.emitVibration(world.DimensionOverworld, 8.5, float64(groundY)+1.5, 8.5, vibrationStep)
	if got := instance.sculkSensorSignal(world.DimensionOverworld, [3]int{8, groundY + 1, 8}); got != sculkSensorSignalStrength {
		t.Fatalf("传感器红石输出 = %d, want %d", got, sculkSensorSignalStrength)
	}
	if phase, ok := sculkSensorPhaseOf(w.BlockAt(8, groundY+1, 8)); !ok || phase != sculkSensorActive {
		t.Fatalf("传感器方块相位 = %v ok=%v, want active", phase, ok)
	}
	if _, shrieking, _, ok := sculkShriekerFlags(w.BlockAt(10, groundY+1, 8)); !ok || !shrieking {
		t.Fatal("尖啸者方块状态没有写入 shrieking=true")
	}
	for i := 0; i < sculkShriekerShriekingTicks; i++ {
		instance.tickSculk()
	}
	if _, shrieking, _, ok := sculkShriekerFlags(w.BlockAt(10, groundY+1, 8)); !ok || shrieking {
		t.Fatal("尖啸结束后 shrieking 没有清除")
	}

	// 完成剩余 3 次尖啸（前 3 次累计警告，第 4 次召唤）。
	for i := 0; i < sculkShriekerMaxWarningLevel-1; i++ {
		instance.respondToShrieker(world.DimensionOverworld, [3]int{10, groundY + 1, 8}, shriekerState)
	}
	if count := countMobsOfKind(instance, mobWarden); count != 1 {
		t.Fatalf("监守者数量 = %d, want 1", count)
	}
}

// TestSculkSensorPhaseExpires 验证传感器 active→cooldown→inactive 的红石输出。
func TestSculkSensorPhaseExpires(t *testing.T) {
	instance := newHopperTestServer(t)
	groundY := hopperTestPad(t, instance, 4, 4, 4)
	sensorState, ok := registry.BlockStateIDs[sculkSensorBlockName]
	if !ok || !instance.testWorld().SetBlock(4, groundY+1, 4, sensorState) {
		t.Fatal("无法放置 sculk_sensor")
	}
	instance.activateSculkSensor(world.DimensionOverworld, [3]int{4, groundY + 1, 4}, 0, sculkSensorListenerRadius, vibrationFrequencyStep)
	if got := instance.sculkSensorSignal(world.DimensionOverworld, [3]int{4, groundY + 1, 4}); got == 0 {
		t.Fatal("激活期传感器没有输出")
	}
	for i := 0; i < sculkSensorActiveTicks; i++ {
		instance.tickSculk()
	}
	if got := instance.sculkSensorSignal(world.DimensionOverworld, [3]int{4, groundY + 1, 4}); got != 0 {
		t.Fatalf("active 结束后的传感器输出 = %d, want 0", got)
	}
}
