//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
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

func TestHopperVehicleNonSnapshotTransaction(t *testing.T) {
	instance := newHopperTestServer(t)
	defer instance.closeWorlds()

	stone, err := item.FromName("minecraft:stone", 10)
	if err != nil {
		t.Fatal(err)
	}
	cart := &vehicle{
		ID:       901,
		Dim:      world.DimensionOverworld,
		ItemName: "minecraft:chest_minecart",
		X:        4.5,
		Y:        64.0,
		Z:        4.5,
		Storage:  make([]item.Stack, 27),
	}
	cart.Storage[0] = stone
	instance.entityMu.Lock()
	if instance.vehicles == nil {
		instance.vehicles = make(map[int32]*vehicle)
	}
	instance.vehicles[cart.ID] = cart
	instance.entityMu.Unlock()

	// 未打开窗口时：acquireVehicleTransfer 直接返回 cart.Storage 底层切片并持锁，
	// 原地修改立即可见，无快照副本覆盖风险。
	target := instance.acquireVehicleTransfer(world.DimensionOverworld, [3]int{4, 64, 4})
	if target == nil {
		t.Fatal("expected non-nil vehicle transfer target")
	}
	if &target.items[0] != &cart.Storage[0] {
		target.close()
		t.Fatal("expected non-snapshot backing slice sharing cart.Storage")
	}
	target.removeOne(0)
	target.commit()
	target.close()
	if cart.Storage[0].Count != 9 {
		t.Fatalf("cart.Storage[0].Count = %d, want 9", cart.Storage[0].Count)
	}

	// 打开载具窗口时：acquireVehicleTransfer 直接持有 container.mu 并共享 container.slots。
	container := &containerState{
		vehicle: cart,
		slots:   append([]item.Stack(nil), cart.Storage...),
		viewers: map[*session]struct{}{{server: instance, writer: &bytes.Buffer{}, name: "Viewer"}: {}},
	}
	key := entityContainerKey(world.DimensionOverworld, cart.ID)
	instance.containerMu.Lock()
	if instance.containers == nil {
		instance.containers = make(map[containerKey]*containerState)
	}
	instance.containers[key] = container
	instance.containerMu.Unlock()

	target = instance.acquireVehicleTransfer(world.DimensionOverworld, [3]int{4, 64, 4})
	if target == nil {
		t.Fatal("expected non-nil open container vehicle transfer target")
	}
	if &target.items[0] != &container.slots[0] {
		target.close()
		t.Fatal("expected non-snapshot backing slice sharing container.slots")
	}
	target.removeOne(0)
	target.commit()
	target.close()
	if container.slots[0].Count != 8 {
		t.Fatalf("container.slots[0].Count = %d, want 8", container.slots[0].Count)
	}
}
