//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/item"
	"gmcs/internal/world"
)

// addTestMinecart 在指定方块位置放一个带库存的矿车。
func addTestMinecart(t *testing.T, instance *Server, x, y, z int, name string) *vehicle {
	t.Helper()
	typeID, ok := instance.vehicleTypeID(vehicleEntityName(name))
	if !ok {
		t.Fatalf("missing entity type %s", name)
	}
	slots := vehicleTransferSlots(name)
	if slots == 0 {
		t.Fatalf("%s has no transfer storage", name)
	}
	v := &vehicle{
		ID: instance.entityIDs.Add(1), UUID: newEntityUUID(), TypeID: typeID,
		Kind: vehicleMinecart, ItemName: name,
		Dim: world.DimensionOverworld, X: float64(x) + 0.5, Y: float64(y), Z: float64(z) + 0.5,
		Storage: make([]item.Stack, slots),
	}
	instance.entityMu.Lock()
	if instance.vehicles == nil {
		instance.vehicles = make(map[int32]*vehicle)
	}
	instance.vehicles[v.ID] = v
	instance.entityMu.Unlock()
	return v
}

// TestHopperMinecartTransfer 验证漏斗向箱子矿车/漏斗矿车推出，以及从上方
// 漏斗矿车吸入物品。
func TestHopperMinecartTransfer(t *testing.T) {
	instance := newHopperTestServer(t)
	x, z := 8, 8
	groundY := hopperTestPad(t, instance, x, z, 4)
	hopper := hopperAt(t, instance, x, groundY+2, z, "down")
	chest := addTestMinecart(t, instance, x, groundY+1, z, "minecraft:chest_minecart")
	stone, err := item.FromName("minecraft:stone", 2)
	if err != nil {
		t.Fatal(err)
	}
	setHopperSlot(hopper, 0, stone)
	for i := 0; i < 3*(hopperMoveItemSpeed+2); i++ {
		instance.tickHoppers()
	}
	instance.entityMu.Lock()
	got := append([]item.Stack(nil), chest.Storage...)
	instance.entityMu.Unlock()
	if got[0].ItemID != stone.ItemID || got[0].Count != 2 {
		t.Fatalf("chest minecart storage = %+v, want 2 stone", got[0])
	}

	// 从上方漏斗矿车吸入下方漏斗（另建一个下方没有容器的漏斗，避免推出
	// 与吸入互相抵消）。
	sx := x + 3
	suctionHopper := hopperAt(t, instance, sx, groundY+2, z, "down")
	upper := addTestMinecart(t, instance, sx, groundY+3, z, "minecraft:hopper_minecart")
	upper.Storage[0] = stone
	for i := 0; i < 3*(hopperMoveItemSpeed+2); i++ {
		instance.tickHoppers()
	}
	if stack := hopperSlotAt(suctionHopper, 0); stack.ItemID != stone.ItemID || stack.Count != 2 {
		t.Fatalf("hopper suction = %+v, want 2 stone", stack)
	}
}
