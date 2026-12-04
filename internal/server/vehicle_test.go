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

func TestVehiclePlacementMountMoveAndDismount(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.GameMode = "creative"
	instance, conn := joinServer(t, cfg, "Rider")
	player := findSession(t, instance, "Rider")
	processBarrier(t, conn)

	w := instance.testWorld()
	baseX, _, baseZ := instance.spawnPositionFor(world.DimensionOverworld)
	rx, _, rz := int(math.Floor(baseX))+3, 0, int(math.Floor(baseZ))
	ry := w.SurfaceY(rx, rz) + 1
	water, ok := fluidSourceState(waterBlockName)
	if !ok {
		t.Fatal("缺少水源方块")
	}
	w.SetBlock(rx, ry, rz, water)
	boat, err := item.FromName("minecraft:oak_boat", 1)
	if err != nil {
		t.Fatal(err)
	}
	slot := player.selectedHotbarSlot()
	player.inventory.Set(slot, boat)
	if !instance.tryPlaceVehicleItem(player, w, player.dimensionID(), "minecraft:oak_boat",
		protocol.UseItemOn{X: rx, Y: ry, Z: rz, Direction: 1}) {
		t.Fatal("船放置失败")
	}
	instance.entityMu.Lock()
	var v *vehicle
	for _, candidate := range instance.vehicles {
		v = candidate
	}
	instance.entityMu.Unlock()
	if v == nil || v.Kind != vehicleBoat {
		t.Fatal("未生成船实体")
	}
	// 右键船：空手也应能上船。
	if !instance.tryMountVehicle(player, v.ID) {
		t.Fatal("上船失败")
	}
	if player.mountedVehicle.Load() != v.ID {
		t.Fatalf("mountedVehicle = %d, want %d", player.mountedVehicle.Load(), v.ID)
	}
	oldX, oldZ := v.X, v.Z
	instance.handleMoveVehicle(player, protocol.MoveVehicle{
		X: oldX + 1, Y: v.Y, Z: oldZ + 1, Yaw: 90, Pitch: 0, OnGround: true,
	})
	instance.entityMu.Lock()
	movedX, movedZ := v.X, v.Z
	instance.entityMu.Unlock()
	if math.Abs(movedX-(oldX+1)) > 1e-9 || math.Abs(movedZ-(oldZ+1)) > 1e-9 {
		t.Fatalf("载具位置未更新：%v,%v", movedX, movedZ)
	}
	playerX, playerY, playerZ, _, _ := player.playerPosition()
	if math.Abs(playerX-v.X) > 1e-9 || math.Abs(playerY-(v.Y+vehicleSeatHeight)) > 1e-9 || math.Abs(playerZ-v.Z) > 1e-9 {
		t.Fatalf("骑手未跟随载具：%v,%v,%v", playerX, playerY, playerZ)
	}

	instance.dismountVehicle(player)
	if player.mountedVehicle.Load() != 0 {
		t.Fatalf("下船后 mountedVehicle = %d", player.mountedVehicle.Load())
	}
	instance.entityMu.Lock()
	if v.Passenger != nil {
		t.Fatal("下船后载具仍保留乘客")
	}
	instance.entityMu.Unlock()
}
