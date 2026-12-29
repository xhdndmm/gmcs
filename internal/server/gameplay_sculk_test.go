//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"io"
	"testing"

	"gmcs/internal/config"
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

// TestSculk40GameEventsExactDDAOcclusionAndPerPlayerWarnings 验证：
// 1. 全部 40 种原版 GameEvent 常量均有有效振动频率（1–15）；
// 2. 三维体素 DDA 遮挡判定能拦截对角线羊毛墙；
// 3. 尖啸警告等级按玩家独立累计与独立衰减。
func TestSculk40GameEventsExactDDAOcclusionAndPerPlayerWarnings(t *testing.T) {
	if len(allSculkGameEvents) != 40 {
		t.Fatalf("allSculkGameEvents count = %d, want 40", len(allSculkGameEvents))
	}
	seen := make(map[vibrationKind]bool, 40)
	for _, ev := range allSculkGameEvents {
		if seen[ev] {
			t.Fatalf("duplicate GameEvent %q", ev)
		}
		seen[ev] = true
		freq := vibrationFrequency(ev)
		if freq < 1 || freq > 15 {
			t.Fatalf("GameEvent %q frequency = %d, want 1..15", ev, freq)
		}
	}

	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer instance.testWorld().Close()
	w := instance.testWorld()
	x, groundY, z := farmTestSpot(t, instance)
	y := groundY + 1

	// 2) 对角线羊毛遮挡：从 (x+0.5, y+0.5, z+0.5) 到 (x+2.5, y+0.5, z+2.5)，在 (x+1, y, z+1) 放白色羊毛
	wool, ok := registry.BlockStateIDs["minecraft:white_wool"]
	if !ok {
		t.Fatal("缺少 white_wool 状态")
	}
	w.SetBlock(x+1, y, z+1, wool)
	if !instance.sculkVibrationOccluded(w, float64(x)+0.5, float64(y)+0.5, float64(z)+0.5,
		float64(x)+2.5, float64(y)+0.5, float64(z)+2.5) {
		t.Fatal("3D DDA should detect diagonal white_wool occlusion")
	}
	w.SetBlock(x+1, y, z+1, world.AirBlock)
	if instance.sculkVibrationOccluded(w, float64(x)+0.5, float64(y)+0.5, float64(z)+0.5,
		float64(x)+2.5, float64(y)+0.5, float64(z)+2.5) {
		t.Fatal("clear path should not be occluded")
	}

	// 3) 玩家级独立警告等级
	pA := &session{server: instance, writer: io.Discard, name: "SculkA", entityID: 401, uuid: [16]byte{21}}
	pB := &session{server: instance, writer: io.Discard, name: "SculkB", entityID: 402, uuid: [16]byte{22}}
	pA.joined.Store(true)
	pB.joined.Store(true)
	pA.setDimension(world.DimensionOverworld)
	pB.setDimension(world.DimensionOverworld)
	pA.setPlayerPosition(float64(x)+2, float64(y), float64(z), 0, 0)
	pB.setPlayerPosition(float64(x)+100, float64(y), float64(z), 0, 0)
	instance.mu.Lock()
	instance.players[pA.uuid] = pA
	instance.players[pB.uuid] = pB
	instance.mu.Unlock()

	shriekerState := registry.BlockStateIDs["minecraft:sculk_shrieker"]
	instance.respondToShrieker(world.DimensionOverworld, [3]int{x, y, z}, shriekerState)
	instance.respondToShrieker(world.DimensionOverworld, [3]int{x, y, z}, shriekerState)
	if gotA, gotB := instance.playerSculkWarningLevel(pA), instance.playerSculkWarningLevel(pB); gotA != 2 || gotB != 0 {
		t.Fatalf("per-player warning levels = (A:%d, B:%d), want (2, 0)", gotA, gotB)
	}
	// 12000 tick 空闲后独立衰减 1 级
	instance.sculkMu.Lock()
	instance.sculkPlayerWarnings[pA.uuid].idleTicks = sculkWarningIdleDecayTicks - 1
	instance.sculkMu.Unlock()
	instance.tickSculk()
	if gotA := instance.playerSculkWarningLevel(pA); gotA != 1 {
		t.Fatalf("expected pA warning level to decay to 1, got %d", gotA)
	}
}
