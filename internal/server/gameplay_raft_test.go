//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/world"
)

// 竹筏测试：竹筏/带箱竹筏放入水中生成 boat 类载具，带箱竹筏有 27 格库存。

func raftArena(t *testing.T, name string) (*Server, *session, int, int, int) {
	t.Helper()
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.GameMode = "creative"
	instance, _ := joinServer(t, cfg, name)
	player := findSession(t, instance, name)
	w := instance.testWorld()
	baseX, _, baseZ := instance.spawnPositionFor(world.DimensionOverworld)
	x, z := int(math.Floor(baseX))+3, int(math.Floor(baseZ))
	y := w.SurfaceY(x, z) + 1
	water, ok := fluidSourceState(waterBlockName)
	if !ok || !w.SetBlock(x, y, z, water) {
		t.Fatal("无法放置测试水方块")
	}
	return instance, player, x, y, z
}

// TestBambooRaftPlacement 验证竹筏放置为 boat 类实体。
func TestBambooRaftPlacement(t *testing.T) {
	instance, player, x, y, z := raftArena(t, "Raft")
	raft, err := item.FromName("minecraft:bamboo_raft", 1)
	if err != nil {
		t.Fatal(err)
	}
	player.inventory.Set(player.selectedHotbarSlot(), raft)
	if !instance.tryPlaceVehicleItem(player, instance.testWorld(), world.DimensionOverworld, "minecraft:bamboo_raft",
		protocol.UseItemOn{X: x, Y: y, Z: z, Direction: 1}) {
		t.Fatal("竹筏放置失败")
	}
	instance.entityMu.Lock()
	var v *vehicle
	for _, candidate := range instance.vehicles {
		v = candidate
	}
	instance.entityMu.Unlock()
	if v == nil || v.Kind != vehicleBoat || v.ItemName != "minecraft:bamboo_raft" || len(v.Storage) != 0 {
		t.Fatalf("竹筏 = %+v, want boat without storage", v)
	}
}

// TestBambooChestRaftStorage 验证带箱竹筏有 27 格库存且可打开。
func TestBambooChestRaftStorage(t *testing.T) {
	instance, player, x, y, z := raftArena(t, "ChestRaft")
	raft, err := item.FromName("minecraft:bamboo_chest_raft", 1)
	if err != nil {
		t.Fatal(err)
	}
	player.inventory.Set(player.selectedHotbarSlot(), raft)
	if !instance.tryPlaceVehicleItem(player, instance.testWorld(), world.DimensionOverworld, "minecraft:bamboo_chest_raft",
		protocol.UseItemOn{X: x, Y: y, Z: z, Direction: 1}) {
		t.Fatal("带箱竹筏放置失败")
	}
	instance.entityMu.Lock()
	var v *vehicle
	for _, candidate := range instance.vehicles {
		v = candidate
	}
	instance.entityMu.Unlock()
	if v == nil || v.Kind != vehicleBoat || len(v.Storage) != 27 {
		t.Fatalf("带箱竹筏 = %+v, want 27 slots", v)
	}
}
