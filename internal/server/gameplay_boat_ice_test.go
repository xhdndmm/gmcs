//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"testing"

	"gmcs/internal/world"
)

const (
	boatSlideInitialSpeed = 0.1
	boatSlideTicks        = 30
)

// boatSlideArena 在测试平台上铺一条指定方块的水平滑道，并把一艘船以固定
// 初速度放到滑道起点，供 tickVehicles 推进。
func boatSlideArena(t *testing.T, surface string) (*Server, *vehicle) {
	t.Helper()
	instance := newHopperTestServer(t)
	const x0, z = 8, 8
	groundY := hopperTestPad(t, instance, x0, z, 3)
	for x := x0; x <= x0+5; x++ {
		placeBlockAt(t, instance, x, groundY, z, surface)
	}
	boat := &vehicle{
		ID: 4001, UUID: newEntityUUID(), Kind: vehicleBoat,
		ItemName: "minecraft:oak_boat", Dim: world.DimensionOverworld,
		X: float64(x0) + 0.5, Y: float64(groundY) + 1, Z: float64(z) + 0.5,
		VelX: boatSlideInitialSpeed, OnGround: true,
	}
	instance.entityMu.Lock()
	instance.vehicles = map[int32]*vehicle{boat.ID: boat}
	instance.entityMu.Unlock()
	return instance, boat
}

// boatWaterSlideArena 与 boatSlideArena 类似，但水面滑道位于船的脚部方块
// （船浮在水面内），用于验证水中既有摩擦未被改动。
func boatWaterSlideArena(t *testing.T) (*Server, *vehicle) {
	t.Helper()
	instance := newHopperTestServer(t)
	w := instance.testWorld()
	const x0, z = 8, 8
	groundY := hopperTestPad(t, instance, x0, z, 3)
	water, ok := fluidSourceState(waterBlockName)
	if !ok {
		t.Fatal("缺少水源方块")
	}
	for x := x0 - 1; x <= x0+5; x++ {
		for zc := z - 1; zc <= z+1; zc++ {
			// 船宽 1.375，碰撞盒会跨入相邻 z 列；相邻列也必须是水，
			// 否则测试平台的石块会在水平碰撞中拦住船。
			if !w.SetBlock(x, groundY, zc, water) {
				t.Fatalf("放置水源失败 (%d,%d,%d)", x, groundY, zc)
			}
		}
	}
	boat := &vehicle{
		ID: 4002, UUID: newEntityUUID(), Kind: vehicleBoat,
		ItemName: "minecraft:oak_boat", Dim: world.DimensionOverworld,
		X: float64(x0) + 0.5, Y: float64(groundY) + 0.1, Z: float64(z) + 0.5,
		VelX: boatSlideInitialSpeed, OnGround: true,
	}
	instance.entityMu.Lock()
	instance.vehicles = map[int32]*vehicle{boat.ID: boat}
	instance.entityMu.Unlock()
	return instance, boat
}

// boatSlideDistance 推进 ticks 个载具 tick 并返回船沿 X 轴的滑行距离。
func boatSlideDistance(instance *Server, boat *vehicle, ticks int) float64 {
	start := boat.X
	for i := 0; i < ticks; i++ {
		instance.tickVehicles(nil)
	}
	return boat.X - start
}

// TestBoatIceSlidesFartherThanStone 验证相同初速度下冰面比石头滑得更远。
func TestBoatIceSlidesFartherThanStone(t *testing.T) {
	iceServer, iceBoat := boatSlideArena(t, "minecraft:ice")
	stoneServer, stoneBoat := boatSlideArena(t, "minecraft:stone")
	iceDistance := boatSlideDistance(iceServer, iceBoat, boatSlideTicks)
	stoneDistance := boatSlideDistance(stoneServer, stoneBoat, boatSlideTicks)
	if iceDistance <= stoneDistance {
		t.Fatalf("冰面滑行距离 = %v，石头 = %v；want 冰面更远", iceDistance, stoneDistance)
	}
}

// TestBoatIceSurfaceOrdering 验证滑行距离顺序：蓝冰 > 冰/浮冰 > 石头。
func TestBoatIceSurfaceOrdering(t *testing.T) {
	surfaces := []string{"minecraft:blue_ice", "minecraft:ice", "minecraft:packed_ice", "minecraft:stone"}
	distances := make(map[string]float64, len(surfaces))
	for _, surface := range surfaces {
		instance, boat := boatSlideArena(t, surface)
		distances[surface] = boatSlideDistance(instance, boat, boatSlideTicks)
	}
	if distances["minecraft:blue_ice"] <= distances["minecraft:ice"] {
		t.Fatalf("蓝冰滑行距离 = %v，冰 = %v；want 蓝冰更远",
			distances["minecraft:blue_ice"], distances["minecraft:ice"])
	}
	if distances["minecraft:ice"] <= distances["minecraft:stone"] {
		t.Fatalf("冰滑行距离 = %v，石头 = %v；want 冰更远",
			distances["minecraft:ice"], distances["minecraft:stone"])
	}
	if math.Abs(distances["minecraft:packed_ice"]-distances["minecraft:ice"]) > 1e-9 {
		t.Fatalf("浮冰滑行距离 = %v，冰 = %v；want 相同摩擦",
			distances["minecraft:packed_ice"], distances["minecraft:ice"])
	}
	if distances["minecraft:packed_ice"] <= distances["minecraft:stone"] {
		t.Fatalf("浮冰滑行距离 = %v，石头 = %v；want 浮冰更远",
			distances["minecraft:packed_ice"], distances["minecraft:stone"])
	}
}

// TestBoatWaterFrictionUnchanged 验证水面仍沿用既有 0.9 水平摩擦与 0.4
// 速度上限（初速度低于上限时速度按 0.9 每 tick 衰减）。
func TestBoatWaterFrictionUnchanged(t *testing.T) {
	instance, boat := boatWaterSlideArena(t)
	const ticks = 20
	distance := boatSlideDistance(instance, boat, ticks)
	wantVelocity := boatSlideInitialSpeed * math.Pow(0.9, ticks)
	if math.Abs(boat.VelX-wantVelocity) > 1e-9 {
		t.Fatalf("水面 %d tick 后速度 = %v，want %v", ticks, boat.VelX, wantVelocity)
	}
	wantDistance := boatSlideInitialSpeed * (1 - math.Pow(0.9, ticks)) / (1 - 0.9)
	if math.Abs(distance-wantDistance) > 1e-9 {
		t.Fatalf("水面滑行距离 = %v，want %v", distance, wantDistance)
	}
}

// TestBoatIceKeepsPassenger 验证冰面滑行时乘客仍固定在船座位上，不会被
// 物理推进逻辑弹出。
func TestBoatIceKeepsPassenger(t *testing.T) {
	instance, boat := boatSlideArena(t, "minecraft:blue_ice")
	player := newEntityTestSession(t, instance, "IceRider", 401)
	player.setPlayerPosition(boat.X, boat.Y+vehicleSeatHeight, boat.Z, 0, 0)
	boat.Passenger = player
	player.mountedVehicle.Store(boat.ID)

	for i := 0; i < 10; i++ {
		instance.tickVehicles(nil)
	}

	if boat.Passenger != player {
		t.Fatal("冰面滑行后船丢失乘客")
	}
	if player.mountedVehicle.Load() != boat.ID {
		t.Fatalf("乘客 mountedVehicle = %d，want %d", player.mountedVehicle.Load(), boat.ID)
	}
	instance.entityMu.Lock()
	_, stillThere := instance.vehicles[boat.ID]
	instance.entityMu.Unlock()
	if !stillThere {
		t.Fatal("冰面滑行后船被移除")
	}
	x, y, z, _, _ := player.playerPosition()
	if math.Abs(x-boat.X) > 1e-9 || math.Abs(y-(boat.Y+vehicleSeatHeight)) > 1e-9 || math.Abs(z-boat.Z) > 1e-9 {
		t.Fatalf("乘客位置 = (%v,%v,%v)，want 船座位 (%v,%v,%v)",
			x, y, z, boat.X, boat.Y+vehicleSeatHeight, boat.Z)
	}
}

// TestF26BoatBubbleColumnVerticalPhysics 验证船在气泡柱中受方向性垂直推动：
// 灵魂沙柱上升、岩浆块柱下降，位移经过 ClipMove 不会穿过天花板/地面，
// 且垂直速度保持有界。旧实现只按固定 +0.2 上升且不做碰撞。
func TestF26BoatBubbleColumnVerticalPhysics(t *testing.T) {
	build := func(t *testing.T, baseName string) (*Server, *vehicle, int) {
		t.Helper()
		instance := newHopperTestServer(t)
		const x, z = 10, 10
		groundY := hopperTestPad(t, instance, x, z, 4)
		placeBlockAt(t, instance, x, groundY, z, baseName)
		for dy := 1; dy <= 4; dy++ {
			placeBlockAt(t, instance, x, groundY+dy, z, "minecraft:bubble_column")
		}
		boat := &vehicle{
			ID: 4310, UUID: newEntityUUID(), Kind: vehicleBoat,
			ItemName: "minecraft:oak_boat", Dim: world.DimensionOverworld,
			X: float64(x) + 0.5, Y: float64(groundY) + 2, Z: float64(z) + 0.5,
			OnGround: true,
		}
		instance.entityMu.Lock()
		instance.vehicles = map[int32]*vehicle{boat.ID: boat}
		instance.entityMu.Unlock()
		return instance, boat, groundY
	}

	t.Run("soul_sand_rises", func(t *testing.T) {
		instance, boat, groundY := build(t, "minecraft:soul_sand")
		startY := boat.Y
		for i := 0; i < 10; i++ {
			instance.tickVehicles(nil)
			if boat.VelY > boatBubbleCap+1e-9 {
				t.Fatalf("tick %d: boat vertical velocity %v exceeds cap %v", i, boat.VelY, boatBubbleCap)
			}
		}
		if boat.Y <= startY {
			t.Fatalf("船在灵魂沙气泡柱中未上升: start=%v now=%v", startY, boat.Y)
		}
		if boat.Y > float64(groundY)+1+4+1e-9 {
			t.Fatalf("船越过气泡柱顶: y=%v", boat.Y)
		}
	})

	t.Run("magma_sinks_and_clips_floor", func(t *testing.T) {
		instance, boat, groundY := build(t, "minecraft:magma_block")
		startY := boat.Y
		for i := 0; i < 20; i++ {
			instance.tickVehicles(nil)
			if boat.VelY < -boatBubbleCap-1e-9 {
				t.Fatalf("tick %d: boat vertical velocity %v below cap %v", i, boat.VelY, -boatBubbleCap)
			}
		}
		if boat.Y >= startY {
			t.Fatalf("船在岩浆块气泡柱中未下沉: start=%v now=%v", startY, boat.Y)
		}
		// 柱底是地面（顶面 groundY+1），船底不应穿入方块。
		if boat.Y < float64(groundY)+1-1e-9 {
			t.Fatalf("船穿过柱底方块: y=%v floorTop=%v", boat.Y, groundY+1)
		}
	})

	t.Run("ceiling_clips_rise", func(t *testing.T) {
		instance, boat, groundY := build(t, "minecraft:soul_sand")
		// 在柱顶上方放天花板（底面 groundY+5）。
		placeBlockAt(t, instance, 10, groundY+5, 10, "minecraft:stone")
		for i := 0; i < 30; i++ {
			instance.tickVehicles(nil)
		}
		top := boat.Y + 0.5625
		if top > float64(groundY+5)+1e-9 {
			t.Fatalf("船穿过天花板: topY=%v ceiling=%v", top, groundY+5)
		}
		if boat.VelY != 0 {
			t.Fatalf("船顶到天花板后垂直速度未清零: %v", boat.VelY)
		}
	})
}
