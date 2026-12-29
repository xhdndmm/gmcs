//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"math"
	"testing"

	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
)

func TestVehiclePhysicsMinecartSlopeAndNaturalDrag(t *testing.T) {
	instance := newHopperTestServer(t)
	groundY := hopperTestPad(t, instance, 8, 8, 6)
	railY := groundY + 1
	w := instance.testWorld()
	// 清空轨道上方空间
	for x := 6; x <= 14; x++ {
		w.SetBlock(x, railY, 8, 0)
		w.SetBlock(x, railY+1, 8, 0)
	}
	// 1. 坡道重力：东向上坡减速，西向下坡加速
	if !w.SetBlock(8, railY, 8, railTestState(t, "ascending_east")) {
		t.Fatal("设置上坡铁轨失败")
	}
	upCart := addRailPackMinecart(instance, "minecraft:minecart", 8.2, float64(railY), 8.5, 0.2, 0)
	instance.tickVehicles(nil)
	if upCart.VelX >= 0.2*minecartRailDragEmpty {
		t.Fatalf("上坡应受坡道重力减速：VelX=%v", upCart.VelX)
	}
	if upCart.Pitch != -45 {
		t.Fatalf("上坡 Pitch = %v, want -45", upCart.Pitch)
	}

	instance.entityMu.Lock()
	delete(instance.vehicles, upCart.ID)
	instance.entityMu.Unlock()
	downCart := addRailPackMinecart(instance, "minecraft:minecart", 8.8, float64(railY), 8.5, -0.2, 0)
	instance.tickVehicles(nil)
	if downCart.VelX >= -0.2*minecartRailDragEmpty {
		t.Fatalf("下坡应受坡道重力加速（更负）：VelX=%v", downCart.VelX)
	}
	if downCart.Pitch != 45 {
		t.Fatalf("下坡 Pitch = %v, want 45", downCart.Pitch)
	}

	// 2. 普通平轨自然衰减最终刹停（无伪造的无限滑行下限）
	for x := 6; x <= 14; x++ {
		w.SetBlock(x, railY, 9, railTestState(t, "east_west"))
	}
	flatCart := addRailPackMinecart(instance, "minecraft:minecart", 6.5, float64(railY), 9.5, 0.05, 0)
	for i := 0; i < 200; i++ {
		instance.tickVehicles(nil)
	}
	if flatCart.VelX != 0 {
		t.Fatalf("普通平轨矿车应自然衰减至静止：VelX=%v", flatCart.VelX)
	}
}

func TestVehiclePhysicsMinecartPoweredLaunchBrakeAndWallStop(t *testing.T) {
	instance := newHopperTestServer(t)
	groundY := hopperTestPad(t, instance, 8, 8, 6)
	railY := groundY + 1
	w := instance.testWorld()
	stone := registry.BlockStateIDs["minecraft:stone"]
	for x := 6; x <= 14; x++ {
		w.SetBlock(x, railY, 8, 0)
	}

	// 1. 静止靠墙在通电动力铁轨上应向远离墙的方向起步
	w.SetBlock(7, railY, 8, stone)
	w.SetBlock(8, railY, 8, railPackState(t, "minecraft:powered_rail", "east_west", true))
	w.SetBlock(9, railY, 8, railPackState(t, "minecraft:powered_rail", "east_west", true))
	launchCart := addRailPackMinecart(instance, "minecraft:minecart", 8.5, float64(railY), 8.5, 0, 0)
	instance.tickVehicles(nil)
	if launchCart.VelX <= 0 {
		t.Fatalf("通电动力铁轨靠西侧实心墙应向东起步：VelX=%v", launchCart.VelX)
	}

	// 2. 未通电动力铁轨低速直接刹停、高速减半
	w.SetBlock(10, railY, 8, railPackState(t, "minecraft:powered_rail", "east_west", false))
	slowCart := addRailPackMinecart(instance, "minecraft:minecart", 10.5, float64(railY), 8.5, 0.02, 0)
	instance.tickVehicles(nil)
	if slowCart.VelX != 0 {
		t.Fatalf("未通电动力铁轨低于 0.03 应直接刹停：VelX=%v", slowCart.VelX)
	}
	instance.entityMu.Lock()
	delete(instance.vehicles, slowCart.ID)
	instance.entityMu.Unlock()
	fastCart := addRailPackMinecart(instance, "minecraft:minecart", 10.5, float64(railY), 8.5, 0.2, 0)
	instance.tickVehicles(nil)
	if math.Abs(fastCart.VelX-0.1) > 1e-6 {
		t.Fatalf("未通电动力铁轨高于 0.03 应减半：VelX=%v, want 0.1", fastCart.VelX)
	}

	// 3. 平轨前方遇实心墙应碰撞停止而不穿墙
	w.SetBlock(12, railY, 8, railTestState(t, "east_west"))
	w.SetBlock(13, railY, 8, stone)
	wallCart := addRailPackMinecart(instance, "minecraft:minecart", 12.5, float64(railY), 8.5, 0.4, 0)
	instance.tickVehicles(nil)
	if wallCart.VelX != 0 || wallCart.X >= 13.0 {
		t.Fatalf("平轨撞墙应停止且不穿墙：X=%v VelX=%v", wallCart.X, wallCart.VelX)
	}
}

func TestVehiclePhysicsContainerDragCommandCartAndCollisionSync(t *testing.T) {
	instance := newHopperTestServer(t)
	groundY := hopperTestPad(t, instance, 8, 8, 6)
	railY := groundY + 1
	w := instance.testWorld()
	for x := 6; x <= 14; x++ {
		w.SetBlock(x, railY, 8, railTestState(t, "east_west"))
	}

	// 1. 容器矿车满度越高阻力越小（0.965..0.98）
	emptyChest := &vehicle{Storage: make([]item.Stack, 27)}
	fullChest := &vehicle{Storage: make([]item.Stack, 27)}
	stoneID, _ := registry.ItemID("minecraft:stone")
	for i := range fullChest.Storage {
		fullChest.Storage[i] = item.Stack{ItemID: stoneID, Count: 64}
	}
	if dEmpty, dFull := minecartContainerDrag(emptyChest), minecartContainerDrag(fullChest); dFull <= dEmpty {
		t.Fatalf("满载箱子矿车阻力系数应大于空载：empty=%v full=%v", dEmpty, dFull)
	}

	// 2. 命令方块矿车在通电激活铁轨上触发 4 tick 冷却
	w.SetBlock(8, railY, 9, railPackState(t, "minecraft:activator_rail", "east_west", true))
	cmdCart := addRailPackMinecart(instance, "minecraft:command_block_minecart", 8.5, float64(railY), 9.5, 0, 0)
	instance.tickVehicles(nil)
	if cmdCart.CommandCooldown != minecartCommandCooldown {
		t.Fatalf("命令方块矿车激活冷却 = %d, want %d", cmdCart.CommandCooldown, minecartCommandCooldown)
	}
	// 下一 tick 递减冷却
	w.SetBlock(8, railY, 9, railPackState(t, "minecraft:activator_rail", "east_west", false))
	instance.tickVehicles(nil)
	if cmdCart.CommandCooldown != minecartCommandCooldown-1 {
		t.Fatalf("命令方块矿车冷却应递减 = %d, want %d", cmdCart.CommandCooldown, minecartCommandCooldown-1)
	}

	// 3. 载具间碰撞动量传递 + 无人矿车移动后广播 EntityPositionSync
	c1 := addRailPackMinecart(instance, "minecraft:minecart", 9.0, float64(railY), 8.5, 0.2, 0)
	c2 := addRailPackMinecart(instance, "minecraft:minecart", 9.4, float64(railY), 8.5, 0.0, 0)
	observer, buf := f26VehicleTestSession(t, instance, "CartObs", 701, 9.0, float64(railY), 12.0)
	instance.tickVehicles([]*session{observer})
	if c2.VelX <= 0 {
		t.Fatalf("矿车碰撞后静止矿车应获得正向速度：c1.VelX=%v c2.VelX=%v", c1.VelX, c2.VelX)
	}
	raw := f26VehicleTestFirstPacket(t, buf)
	pktID, err := protocol.ReadVarInt(bytes.NewReader(raw))
	if err != nil || pktID != protocol.PlayPacketIDEntityPositionSync {
		t.Fatalf("无人矿车移动后应广播 EntityPositionSync(0x%x)，got 0x%x err=%v", protocol.PlayPacketIDEntityPositionSync, pktID, err)
	}
}

func TestVehiclePhysicsBoatBuoyancySinkEjectAndTurning(t *testing.T) {
	instance := newHopperTestServer(t)
	groundY := hopperTestPad(t, instance, 8, 8, 6)
	water := registry.BlockStateIDs["minecraft:water"]
	w := instance.testWorld()
	// 构造 3 格深水池：groundY+1 .. groundY+3 都是水
	for x := 6; x <= 10; x++ {
		for z := 6; z <= 10; z++ {
			w.SetBlock(x, groundY+1, z, water)
			w.SetBlock(x, groundY+2, z, water)
			w.SetBlock(x, groundY+3, z, water)
			w.SetBlock(x, groundY+4, z, 0)
		}
	}

	// 1. 水面船浮力与划桨角速度转向
	surfBoat := f26VehicleTestAdd(instance, "minecraft:oak_boat", vehicleBoat, 8.5, float64(groundY+3)+0.2, 8.5)
	surfBoat.PaddleRight = true
	yaw0 := surfBoat.Yaw
	instance.tickVehicles(nil)
	if surfBoat.Yaw <= yaw0 || surfBoat.DeltaRotation == 0 {
		t.Fatalf("右桨应产生正向角速度转向：yaw0=%v yaw=%v delta=%v", yaw0, surfBoat.Yaw, surfBoat.DeltaRotation)
	}
	// 松开船桨后角速度应按 0.9 衰减
	surfBoat.PaddleRight = false
	dr1 := surfBoat.DeltaRotation
	instance.tickVehicles(nil)
	if surfBoat.DeltaRotation >= dr1 || surfBoat.DeltaRotation <= 0 {
		t.Fatalf("松桨后角速度应平滑衰减：dr1=%v dr2=%v", dr1, surfBoat.DeltaRotation)
	}

	// 2. 水下完全淹没的船下沉并在 60 tick 后弹出乘客
	subBoat := f26VehicleTestAdd(instance, "minecraft:oak_boat", vehicleBoat, 7.5, float64(groundY+1)+0.1, 7.5)
	rider, _ := f26VehicleTestSession(t, instance, "SubRider", 702, 7.5, float64(groundY+1)+0.5, 7.5)
	subBoat.Passenger = rider
	rider.mountedVehicle.Store(subBoat.ID)
	for i := 0; i < boatUnderwaterEjectTicks; i++ {
		instance.tickVehicles([]*session{rider})
	}
	if subBoat.Passenger != nil || rider.mountedVehicle.Load() != 0 {
		t.Fatalf("水下船连续淹没 %d tick 后应弹出乘客：passenger=%v mounted=%d",
			boatUnderwaterEjectTicks, subBoat.Passenger, rider.mountedVehicle.Load())
	}
}
