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

func railTestState(t *testing.T, shape string) uint16 {
	t.Helper()
	base, ok := registry.BlockStateIDs["minecraft:rail"]
	if !ok {
		t.Fatal("缺少铁轨方块状态")
	}
	return railStateWithShape("minecraft:rail", base, shape)
}

func TestRailConnectionShapes(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "RailShape")
	defer conn.Close()
	w := instance.testWorld()
	x, y, z := 10, 64, 10
	for dx := -1; dx <= 1; dx++ {
		for dz := -1; dz <= 1; dz++ {
			for dy := 0; dy <= 1; dy++ {
				w.SetBlock(x+dx, y+dy, z+dz, world.AirBlock)
			}
		}
	}
	set := func(dx, dz, dy int, shape string) {
		if ok := w.SetBlock(x+dx, y+dy, z+dz, railTestState(t, shape)); !ok {
			t.Fatalf("设置铁轨失败 (%d,%d,%d)", dx, dy, dz)
		}
	}
	// 直轨：南北、东西。
	set(0, -1, 0, "north_south")
	set(0, 1, 0, "north_south")
	if got := desiredRailShape(w, x, y, z); got != "north_south" {
		t.Fatalf("南北直轨 shape=%q", got)
	}
	w.SetBlock(x, y, z-1, world.AirBlock)
	w.SetBlock(x, y, z+1, world.AirBlock)
	set(-1, 0, 0, "east_west")
	set(1, 0, 0, "east_west")
	if got := desiredRailShape(w, x, y, z); got != "east_west" {
		t.Fatalf("东西直轨 shape=%q", got)
	}
	// 弯轨：北 + 东。
	w.SetBlock(x-1, y, z, world.AirBlock)
	set(1, 0, 0, "east_west")
	set(0, -1, 0, "north_east")
	if got := desiredRailShape(w, x, y, z); got != "north_east" {
		t.Fatalf("东北弯轨 shape=%q", got)
	}
	// 坡道：北侧高一格。
	w.SetBlock(x+1, y, z, world.AirBlock)
	w.SetBlock(x, y, z-1, world.AirBlock)
	set(0, -1, 1, "north_south")
	if got := desiredRailShape(w, x, y, z); got != "ascending_north" {
		t.Fatalf("北坡 shape=%q", got)
	}
}

func TestRailPlacementAndNeighborUpdate(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "RailPlace")
	defer conn.Close()
	w := instance.testWorld()
	x, y, z := 10, 64, 10
	stone, ok := registry.BlockStateIDs["minecraft:stone"]
	if !ok {
		t.Fatal("缺少石头方块")
	}
	w.SetBlock(x, y-1, z, stone)
	if !instance.railCanSurvive(w, x, y, z) {
		t.Fatal("石头上方的铁轨应可放置")
	}
	if instance.railCanSurvive(w, x, y+2, z) {
		t.Fatal("悬空位置不应可放置铁轨")
	}
	// 先放东西直轨，再放中心铁轨；中心应形成东西直轨。
	w.SetBlock(x-1, y, z, railTestState(t, "east_west"))
	w.SetBlock(x+1, y, z, railTestState(t, "east_west"))
	base := registry.BlockStateIDs["minecraft:rail"]
	state := instance.railPlacementState(w, x, y, z, "minecraft:rail", base)
	if shape, ok := railStateShape(state); !ok || shape != "east_west" {
		t.Fatalf("放置状态 shape=%q ok=%v", shape, ok)
	}
	w.SetBlock(x, y, z, state)
	// 增加北侧铁轨后，中心应变为东北弯轨；更新邻居即可完成。
	w.SetBlock(x, y, z-1, railTestState(t, "north_south"))
	instance.updateRailNeighbors(world.DimensionOverworld, w, x, y, z-1)
	if shape, _ := railStateShape(w.BlockAt(x, y, z)); shape != "north_east" {
		t.Fatalf("邻居更新后中心 shape=%q，want north_east", shape)
	}
	// 移除北侧后恢复东西直轨。
	w.SetBlock(x, y, z-1, world.AirBlock)
	instance.updateRailsAround(world.DimensionOverworld, w, x, y, z-1)
	if shape, _ := railStateShape(w.BlockAt(x, y, z)); shape != "east_west" {
		t.Fatalf("移除邻居后中心 shape=%q，want east_west", shape)
	}
}

func TestRailStateMultiSegmentPropagation(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "RailMulti")
	defer conn.Close()
	w := instance.testWorld()
	x, y, z := 20, 80, 20
	for dx := 0; dx <= 3; dx++ {
		if !w.SetBlock(x+dx, y, z, railTestState(t, "east_west")) {
			t.Fatalf("设置平台铁轨失败 dx=%d", dx)
		}
	}
	if !w.SetBlock(x+4, y+1, z, railTestState(t, "north_south")) {
		t.Fatal("设置坡道铁轨失败")
	}
	if shape := desiredRailShape(w, x+3, y, z); shape != "ascending_east" {
		t.Fatalf("坡道设置后低端 desired shape=%q, want ascending_east", shape)
	}
	instance.updateRailNeighbors(world.DimensionOverworld, w, x+4, y+1, z)
	if shape, _ := railStateShape(w.BlockAt(x+3, y, z)); shape != "ascending_east" {
		t.Fatalf("低端坡道 shape=%q, want ascending_east", shape)
	}
	if shape, _ := railStateShape(w.BlockAt(x+4, y+1, z)); shape != "ascending_east" {
		t.Fatalf("高端坡道 shape=%q, want ascending_east", shape)
	}
	for dx := 0; dx <= 2; dx++ {
		if shape, _ := railStateShape(w.BlockAt(x+dx, y, z)); shape != "east_west" {
			t.Fatalf("远处平台铁轨 dx=%d shape=%q, want east_west", dx, shape)
		}
	}
	w.SetBlock(x+4, y+1, z, world.AirBlock)
	instance.updateRailsAround(world.DimensionOverworld, w, x+4, y+1, z)
	if shape, _ := railStateShape(w.BlockAt(x+3, y, z)); shape != "east_west" {
		t.Fatalf("移除坡道后 shape=%q, want east_west", shape)
	}
}

func TestPoweredRailRefreshesFromRedstone(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "PoweredRail")
	defer conn.Close()
	w := instance.testWorld()
	x, y, z := 10, 64, 10
	stone := registry.BlockStateIDs["minecraft:stone"]
	w.SetBlock(x, y-1, z, stone)
	base := registry.BlockStateIDs["minecraft:powered_rail"]
	w.SetBlock(x, y, z, base)
	redstone := registry.BlockStateIDs["minecraft:redstone_block"]
	w.SetBlock(x+1, y, z, redstone)
	instance.updateRedstoneAround(world.DimensionOverworld, x, y, z)
	_, props, ok := registry.StateProps(w.BlockAt(x, y, z))
	if !ok || props["powered"] != "true" {
		t.Fatalf("powered rail props=%v ok=%v, want powered", props, ok)
	}
}

func TestDetectorRailPulsesUnderMinecart(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "DetectorRail")
	defer conn.Close()
	w := instance.testWorld()
	x, y, z := 10, 64, 10
	stone := registry.BlockStateIDs["minecraft:stone"]
	w.SetBlock(x, y-1, z, stone)
	base := registry.BlockStateIDs["minecraft:detector_rail"]
	w.SetBlock(x, y, z, base)
	v := &vehicle{
		ID: instance.entityIDs.Add(1), UUID: newEntityUUID(), Kind: vehicleMinecart,
		ItemName: "minecraft:minecart", Dim: world.DimensionOverworld,
		X: float64(x) + 0.5, Y: float64(y), Z: float64(z) + 0.5,
	}
	instance.entityMu.Lock()
	if instance.vehicles == nil {
		instance.vehicles = make(map[int32]*vehicle)
	}
	instance.vehicles[v.ID] = v
	instance.entityMu.Unlock()
	instance.tickVehicles(instance.playerSnapshot())
	_, props, ok := registry.StateProps(w.BlockAt(x, y, z))
	if !ok || props["powered"] != "true" {
		t.Fatalf("detector rail props=%v ok=%v, want powered", props, ok)
	}
}
