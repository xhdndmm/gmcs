//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// railPackState 构造指定铁轨形状与 powered 属性的方块状态。
func railPackState(t *testing.T, name, shape string, powered bool) uint16 {
	t.Helper()
	base, ok := registry.BlockStateIDs[name]
	if !ok {
		t.Fatalf("缺少方块状态 %s", name)
	}
	state := railStateWithShape(name, base, shape)
	_, props, ok := registry.StateProps(state)
	if !ok {
		t.Fatalf("缺少方块属性 %s", name)
	}
	next := cloneProps(props)
	next["powered"] = boolString(powered)
	updated, ok := registry.BlockStateWithProps(name, next)
	if !ok {
		t.Fatalf("无法构造 %s powered=%v", name, powered)
	}
	return updated
}

// addRailPackMinecart 把矿车放进实例的载具表，供 tickVehicles 推进。
func addRailPackMinecart(instance *Server, itemName string, x, y, z, velX, velZ float64) *vehicle {
	v := &vehicle{
		ID: instance.entityIDs.Add(1), UUID: newEntityUUID(), Kind: vehicleMinecart,
		ItemName: itemName, Dim: world.DimensionOverworld,
		X: x, Y: y, Z: z, VelX: velX, VelZ: velZ,
	}
	instance.entityMu.Lock()
	if instance.vehicles == nil {
		instance.vehicles = make(map[int32]*vehicle)
	}
	instance.vehicles[v.ID] = v
	instance.entityMu.Unlock()
	return v
}

// TestDetectorRailPowersWhileOccupiedAndClearsWhenEmpty 覆盖探测铁轨在矿车
// 持续压轨时保持 15，以及矿车移除后计划刻清零。
func TestDetectorRailPowersWhileOccupiedAndClearsWhenEmpty(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "DetectorRailPack")
	defer conn.Close()
	w := instance.testWorld()
	x, y, z := 10, 64, 10
	stone := registry.BlockStateIDs["minecraft:stone"]
	w.SetBlock(x, y-1, z, stone)
	if !w.SetBlock(x, y, z, railPackState(t, "minecraft:detector_rail", "north_south", false)) {
		t.Fatal("设置探测铁轨失败")
	}
	v := addRailPackMinecart(instance, "minecraft:minecart", float64(x)+0.5, float64(y), float64(z)+0.5, 0, 0)
	// 每 tick 先推进矿车再结算红石计划刻；持续压轨超过 20 tick 仍应供电。
	for i := 0; i < detectorRailPulseTicks; i++ {
		instance.tickVehicles(nil)
		instance.tickRedstone()
	}
	_, props, ok := registry.StateProps(w.BlockAt(x, y, z))
	if !ok || props["powered"] != "true" {
		t.Fatalf("矿车压轨时探测铁轨 props=%v ok=%v，want powered=true", props, ok)
	}
	if signal := instance.bestNeighborSignal(w, [3]int{x, y, z + 1}); signal != 15 {
		t.Fatalf("探测铁轨相邻位置信号=%d，want 15", signal)
	}
	// 移除矿车后，探测铁轨在计划刻到点时卸压。
	instance.entityMu.Lock()
	delete(instance.vehicles, v.ID)
	instance.entityMu.Unlock()
	for i := 0; i < detectorRailPulseTicks; i++ {
		instance.tickRedstone()
	}
	_, props, ok = registry.StateProps(w.BlockAt(x, y, z))
	if !ok || props["powered"] != "false" {
		t.Fatalf("矿车移除后探测铁轨 props=%v ok=%v，want powered=false", props, ok)
	}
	if signal := instance.bestNeighborSignal(w, [3]int{x, y, z + 1}); signal != 0 {
		t.Fatalf("矿车移除后探测铁轨相邻位置信号=%d，want 0", signal)
	}
}

// TestDetectorRailDoesNotTractionMinecart 固定探测铁轨不是动力铁轨：即使
// 自身 powered=true，也不提供 1.04 加速度。
func TestDetectorRailDoesNotTractionMinecart(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "RailTraction")
	defer conn.Close()
	w := instance.testWorld()
	x, y, z := 10, 64, 10
	stone := registry.BlockStateIDs["minecraft:stone"]
	w.SetBlock(x, y-1, z, stone)
	if !w.SetBlock(x, y, z, railPackState(t, "minecraft:detector_rail", "north_south", false)) {
		t.Fatal("设置探测铁轨失败")
	}
	v := addRailPackMinecart(instance, "minecraft:minecart", float64(x)+0.5, float64(y), float64(z)+0.5, 0, 0.1)
	instance.tickVehicles(nil)
	instance.tickVehicles(nil)
	if speed := math.Hypot(v.VelX, v.VelZ); speed >= 0.1 {
		t.Fatalf("探测铁轨不应加速矿车：speed=%v", speed)
	}
}

// TestPoweredRailAcceleratesAndUnpoweredRailBrakes 覆盖动力铁轨通电加速、
// 最高速度钳制，以及断电动力铁轨减速。
func TestPoweredRailAcceleratesAndUnpoweredRailBrakes(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "PoweredRailPack")
	defer conn.Close()
	w := instance.testWorld()
	x, y, z := 10, 64, 10
	stone := registry.BlockStateIDs["minecraft:stone"]
	w.SetBlock(x, y-1, z, stone)
	w.SetBlock(x+1, y, z, 0)
	w.SetBlock(x+2, y, z, 0)
	if !w.SetBlock(x, y, z, railPackState(t, "minecraft:powered_rail", "east_west", true)) {
		t.Fatal("设置动力铁轨失败")
	}
	v := addRailPackMinecart(instance, "minecraft:minecart", float64(x)+0.5, float64(y), float64(z)+0.5, 0.1, 0)
	instance.tickVehicles(nil)
	if v.VelX <= 0.1 {
		t.Fatalf("通电动力铁轨应加速：VelX=%v，want > 0.1", v.VelX)
	}
	// 加速不超过矿车最高速度 0.8。
	v.X, v.Y, v.Z, v.VelX, v.VelZ = float64(x)+0.5, float64(y), float64(z)+0.5, 0.79, 0
	instance.tickVehicles(nil)
	if math.Abs(v.VelX-minecartMaxSpeed) > 1e-9 {
		t.Fatalf("动力铁轨超速：VelX=%v，want %v", v.VelX, minecartMaxSpeed)
	}
	// 断电动力铁轨制动。
	if !w.SetBlock(x, y, z, railPackState(t, "minecraft:powered_rail", "east_west", false)) {
		t.Fatal("断电动力铁轨设置失败")
	}
	v.X, v.Y, v.Z, v.VelX, v.VelZ = float64(x)+0.5, float64(y), float64(z)+0.5, 0.1, 0
	instance.tickVehicles(nil)
	if v.VelX >= 0.1 {
		t.Fatalf("断电动力铁轨应减速：VelX=%v，want < 0.1", v.VelX)
	}
}
