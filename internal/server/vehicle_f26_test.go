//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"math"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/world"
)

// f26VehicleTestSession 创建一个把出站包写入缓冲的会话，便于检查
// Set Entity Motion 等载具交互包；不注册到在线玩家表。
func f26VehicleTestSession(t *testing.T, instance *Server, name string, entityID int32, x, y, z float64) (*session, *bytes.Buffer) {
	t.Helper()
	buffer := &bytes.Buffer{}
	player := &session{
		server:   instance,
		name:     name,
		entityID: entityID,
		writer:   buffer,
	}
	player.setPlayerPosition(x, y, z, 0, 0)
	return player, buffer
}

// f26VehicleTestAdd 直接在实体表里放入一辆载具，绕过放置物品路径。
func f26VehicleTestAdd(instance *Server, itemName string, kind vehicleKind, x, y, z float64) *vehicle {
	v := &vehicle{
		ID: instance.entityIDs.Add(1), UUID: newEntityUUID(), Kind: kind,
		ItemName: itemName, Dim: world.DimensionOverworld, X: x, Y: y, Z: z,
	}
	if slots := vehicleTransferSlots(itemName); slots > 0 {
		v.Storage = make([]item.Stack, slots)
	}
	instance.entityMu.Lock()
	if instance.vehicles == nil {
		instance.vehicles = make(map[int32]*vehicle)
	}
	instance.vehicles[v.ID] = v
	instance.entityMu.Unlock()
	return v
}

// f26VehicleTestFirstPacket 解开一帧未压缩的客户端包。
func f26VehicleTestFirstPacket(t *testing.T, buffer *bytes.Buffer) []byte {
	t.Helper()
	data := buffer.Bytes()
	length, size, err := protocol.DecodeVarInt(data)
	if err != nil {
		t.Fatalf("decode frame length: %v", err)
	}
	if length < 0 || size+int(length) > len(data) {
		t.Fatalf("frame length = %d, buffer = %d", length, len(data))
	}
	body := data[size : size+int(length)]
	dataLength, offset, err := protocol.DecodeVarInt(body)
	if err != nil {
		t.Fatalf("decode frame data length: %v", err)
	}
	if dataLength != 0 {
		t.Fatalf("frame data length = %d, want uncompressed (0)", dataLength)
	}
	return body[offset:]
}

// TestF26VehiclePushOffsetMatchesEntityPush 验证载具碰撞位移使用原版
// Entity.push 的 0.05 格/次归一化口径，中心重合时不推。
func TestF26VehiclePushOffsetMatchesEntityPush(t *testing.T) {
	dx, dz := f26VehiclePushOffset(0, 0, 1, 0)
	if math.Abs(dx-0.05) > 1e-9 || dz != 0 {
		t.Fatalf("push offset = (%v,%v), want (0.05,0)", dx, dz)
	}
	if dx, dz := f26VehiclePushOffset(0, 0, 0.5, 0.5); math.Abs(dx-0.03535533905932738) > 1e-9 || math.Abs(dz-0.03535533905932738) > 1e-9 {
		t.Fatalf("diagonal push offset = (%v,%v)", dx, dz)
	}
	if dx, dz := f26VehiclePushOffset(0, 0, 0.005, 0); dx != 0 || dz != 0 {
		t.Fatalf("centered push offset = (%v,%v), want zero", dx, dz)
	}
}

// TestF26VehiclePushesPlayerAndMob 验证移动中的船/矿车把重叠的玩家与
// 生物沿中心差方向推开：玩家收到 Set Entity Motion，生物位置同步。
func TestF26VehiclePushesPlayerAndMob(t *testing.T) {
	instance := newHopperTestServer(t)
	groundY := hopperTestPad(t, instance, 8, 8, 3)
	y := float64(groundY + 1)
	boat := f26VehicleTestAdd(instance, "minecraft:oak_boat", vehicleBoat, 8.5, y, 8.5)
	boat.VelX = 0.2
	mob := instance.addMob(world.DimensionOverworld, mobCow, 9.1, y, 8.5)
	if mob == nil {
		t.Fatal("无法生成测试生物")
	}
	player, buffer := f26VehicleTestSession(t, instance, "Pushed", 501, 9.1, y, 8.5)

	instance.tickVehicles([]*session{player})

	if mob.X <= 9.1 {
		t.Fatalf("mob X = %v, want pushed east by boat", mob.X)
	}
	entityID, velocity := decodeBreezeTestVelocity(t, f26VehicleTestFirstPacket(t, buffer))
	if entityID != player.entityID {
		t.Fatalf("velocity entity = %d, want %d", entityID, player.entityID)
	}
	if velocity[0] <= 0 || math.Abs(velocity[1]) > 1e-9 {
		t.Fatalf("player velocity = %v, want eastward horizontal push", velocity)
	}
}

// TestF26VehicleRailSlopeExitOntoCurve 验证坡道顶端能跨入上方一格的
// 弯轨/平轨：旧实现按脚部 Y 查找铁轨，会在坡顶丢失上方轨道并脱轨。
func TestF26VehicleRailSlopeExitOntoCurve(t *testing.T) {
	instance := newHopperTestServer(t)
	x, z := 8, 8
	groundY := hopperTestPad(t, instance, x, z, 4)
	railY := groundY + 1
	w := instance.testWorld()
	if !w.SetBlock(x, railY, z, railTestState(t, "east_west")) ||
		!w.SetBlock(x+1, railY, z, railTestState(t, "ascending_east")) ||
		!w.SetBlock(x+2, railY+1, z, railTestState(t, "south_east")) {
		t.Fatal("无法放置坡道/弯轨")
	}
	cart := f26VehicleTestAdd(instance, "minecraft:minecart", vehicleMinecart,
		float64(x)+0.5, float64(railY), float64(z)+0.5)
	cart.VelX = 0.2
	cart.OnGround = true

	maxY := cart.Y
	sawCurve := false
	for i := 0; i < 24; i++ {
		instance.tickVehicles(nil)
		if cart.Y > maxY {
			maxY = cart.Y
		}
		if cart.VelZ > 0.01 {
			sawCurve = true
		}
	}
	wantY := float64(railY) + 1 + minecartRailHeight
	if math.Abs(maxY-wantY) > 1e-9 {
		t.Fatalf("minecart max Y = %v, want slope-top rail height %v", maxY, wantY)
	}
	if !sawCurve {
		t.Fatal("minecart did not enter the curve above the slope")
	}
}

// TestF26VehicleRailDownhillFromFlat 验证高处平轨能进入下方一格的
// 坡道：旧实现只在脚部 Y 查找铁轨，会在高差处脱轨。
func TestF26VehicleRailDownhillFromFlat(t *testing.T) {
	instance := newHopperTestServer(t)
	x, z := 8, 8
	groundY := hopperTestPad(t, instance, x, z, 4)
	railY := groundY + 1
	w := instance.testWorld()
	if !w.SetBlock(x, railY+1, z, railTestState(t, "east_west")) ||
		!w.SetBlock(x+1, railY, z, railTestState(t, "ascending_west")) {
		t.Fatal("无法放置高处平轨/下坡")
	}
	cart := f26VehicleTestAdd(instance, "minecraft:minecart", vehicleMinecart,
		float64(x)+0.5, float64(railY+1), float64(z)+0.5)
	cart.VelX = 0.2
	cart.OnGround = true

	observed := false
	minY := math.Inf(1)
	for i := 0; i < 20; i++ {
		instance.tickVehicles(nil)
		if cart.X > float64(x+1)+0.05 && cart.X < float64(x+1)+0.45 {
			observed = true
			if cart.Y < minY {
				minY = cart.Y
			}
		}
	}
	if !observed {
		t.Fatal("cart never reached the downhill rail position")
	}
	// 位置吸附可能比水平跨格晚一 tick；只要求在下坡格内最终降到低轨高度，
	// 但不能直接掉到地面（应沿坡道，而不是自由落体）。
	if minY >= float64(railY+1) {
		t.Fatalf("cart did not descend into the slope: min y=%v", minY)
	}
	if minY < float64(railY)+0.2 {
		t.Fatalf("cart fell instead of following the slope: min y=%v", minY)
	}
}

// TestF26VehicleAttackKeepsChargeForNonVehicle 验证攻击非载具目标不会
// 消耗攻击蓄力（tryAttackVehicle 在目标校验前不得调用 HitDamage）。
func TestF26VehicleAttackKeepsChargeForNonVehicle(t *testing.T) {
	instance := newHopperTestServer(t)
	player, _ := f26VehicleTestSession(t, instance, "Miss", 801, 8.5, 64, 8.5)
	player.hasAttacked.Store(true)
	player.attackChargeTicks.Store(attackChargeMaxTicks)
	if instance.tryAttackVehicle(player, 999999) {
		t.Fatal("unknown target treated as a vehicle")
	}
	if got := player.attackChargeTicks.Load(); got != attackChargeMaxTicks {
		t.Fatalf("attack charge ticks = %d, want %d", got, attackChargeMaxTicks)
	}
}

// TestF26VehicleDamageAndCreativeDestruction 验证载具按 VehicleEntity 的
// 40 点受击耐久累积伤害；超过阈值摧毁并掉落，创造模式直接移除且不掉落。
func TestF26VehicleDamageAndCreativeDestruction(t *testing.T) {
	instance := newHopperTestServer(t)
	groundY := hopperTestPad(t, instance, 8, 8, 3)
	y := float64(groundY + 1)
	player, _ := f26VehicleTestSession(t, instance, "Hitter", 601, 8.5, y, 8.5)
	boat := f26VehicleTestAdd(instance, "minecraft:oak_boat", vehicleBoat, 8.5, y, 8.5)

	if !instance.tryAttackVehicle(player, boat.ID) {
		t.Fatal("first hit did not reach the boat")
	}
	instance.entityMu.Lock()
	_, alive := instance.vehicles[boat.ID]
	damage := boat.Damage
	instance.entityMu.Unlock()
	if !alive {
		t.Fatal("boat destroyed before reaching 40 damage")
	}
	if damage <= 0 {
		t.Fatalf("boat damage = %v, want positive", damage)
	}

	boat.Damage = f26VehicleDestroyDamage
	if !instance.tryAttackVehicle(player, boat.ID) {
		t.Fatal("threshold hit did not reach the boat")
	}
	instance.entityMu.Lock()
	_, alive = instance.vehicles[boat.ID]
	instance.entityMu.Unlock()
	if alive {
		t.Fatal("boat survived damage above the 40 point threshold")
	}

	creative, _ := f26VehicleTestSession(t, instance, "CreativeHitter", 602, 12.5, y, 8.5)
	creative.setGameMode(uint8(config.GameModeCreative))
	cart := f26VehicleTestAdd(instance, "minecraft:minecart", vehicleMinecart, 12.5, y, 8.5)
	dropsBefore := len(instance.items)
	if !instance.tryAttackVehicle(creative, cart.ID) {
		t.Fatal("creative hit did not reach the minecart")
	}
	instance.entityMu.Lock()
	_, alive = instance.vehicles[cart.ID]
	dropsAfter := len(instance.items)
	instance.entityMu.Unlock()
	if alive {
		t.Fatal("creative hit did not remove the minecart")
	}
	if dropsAfter != dropsBefore {
		t.Fatalf("creative removal dropped %d items, want 0", dropsAfter-dropsBefore)
	}
}

// TestF26VehicleBoatSecondPassengerSeat 验证普通船两名乘客：后座本地
// Z=-0.4、主乘客离开后后座前移；箱子船仍只有一名乘客。
func TestF26VehicleBoatSecondPassengerSeat(t *testing.T) {
	instance := newHopperTestServer(t)
	groundY := hopperTestPad(t, instance, 8, 8, 3)
	y := float64(groundY + 1)
	boat := f26VehicleTestAdd(instance, "minecraft:oak_boat", vehicleBoat, 8.5, y, 8.5)
	p1, _ := f26VehicleTestSession(t, instance, "Driver", 701, 8.5, y, 8.5)
	p2, _ := f26VehicleTestSession(t, instance, "RearSeat", 702, 8.5, y, 8.5)
	p3, _ := f26VehicleTestSession(t, instance, "ThirdWheel", 703, 8.5, y, 8.5)

	if !instance.tryMountVehicle(p1, boat.ID) || !instance.tryMountVehicle(p2, boat.ID) {
		t.Fatal("boat did not accept two passengers")
	}
	if instance.tryMountVehicle(p3, boat.ID) {
		t.Fatal("boat accepted a third passenger")
	}
	instance.entityMu.Lock()
	driver, rear := boat.Passenger, boat.Passenger2
	ids := f26VehiclePassengerIDs(boat)
	instance.entityMu.Unlock()
	if driver != p1 || rear != p2 || len(ids) != 2 {
		t.Fatalf("boat passengers = %v/%v ids=%v", driver, rear, ids)
	}
	rx, ry, rz, _, _ := p2.playerPosition()
	if math.Abs(rx-8.5) > 1e-9 || math.Abs(ry-(y+vehicleSeatHeight)) > 1e-9 ||
		math.Abs(rz-(8.5+f26VehicleSecondSeatZ)) > 1e-9 {
		t.Fatalf("rear seat = (%v,%v,%v), want (%v,%v,%v)",
			rx, ry, rz, 8.5, y+vehicleSeatHeight, 8.5+f26VehicleSecondSeatZ)
	}

	instance.dismountVehicle(p1)
	instance.entityMu.Lock()
	driver, rear = boat.Passenger, boat.Passenger2
	instance.entityMu.Unlock()
	if driver != p2 || rear != nil {
		t.Fatal("rear passenger was not promoted after the driver dismounted")
	}
	rx, _, rz, _, _ = p2.playerPosition()
	if math.Abs(rx-8.5) > 1e-9 || math.Abs(rz-8.5) > 1e-9 {
		t.Fatalf("promoted passenger seat = (%v,%v), want boat center", rx, rz)
	}
	if !instance.tryMountVehicle(p1, boat.ID) {
		t.Fatal("driver could not re-mount the rear seat")
	}
	instance.entityMu.Lock()
	driver, rear = boat.Passenger, boat.Passenger2
	instance.entityMu.Unlock()
	if driver != p2 || rear != p1 {
		t.Fatal("re-mount did not use the rear seat")
	}
	instance.dismountVehicle(p2)
	instance.entityMu.Lock()
	driver, rear = boat.Passenger, boat.Passenger2
	instance.entityMu.Unlock()
	if driver != p1 || rear != nil {
		t.Fatal("rear seat was not promoted after the new driver dismounted")
	}

	chest := f26VehicleTestAdd(instance, "minecraft:oak_chest_boat", vehicleBoat, 12.5, y, 8.5)
	p4, _ := f26VehicleTestSession(t, instance, "ChestDriver", 704, 12.5, y, 8.5)
	p5, _ := f26VehicleTestSession(t, instance, "ChestRear", 705, 12.5, y, 8.5)
	if !instance.tryMountVehicle(p4, chest.ID) {
		t.Fatal("chest boat did not accept its single passenger")
	}
	if instance.tryMountVehicle(p5, chest.ID) {
		t.Fatal("chest boat accepted a second passenger")
	}
}

// TestF26VehicleHopperStoragePersists 验证漏斗矿车的 5 格库存随
// entities.json 持久化；旧加载路径只重建箱子船/箱子矿车的 27 格库存。
func TestF26VehicleHopperStoragePersists(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	w := instance.testWorld()
	defer w.Close()

	cart := f26VehicleTestAdd(instance, "minecraft:hopper_minecart", vehicleMinecart, 8.5, 64.5, 8.5)
	stone := testStack(t, "minecraft:stone", 3)
	cart.Storage[0] = stone
	if err := instance.saveEntities(); err != nil {
		t.Fatal(err)
	}
	instance.entityMu.Lock()
	delete(instance.vehicles, cart.ID)
	instance.entityMu.Unlock()
	if err := instance.loadEntitiesFor(world.DimensionOverworld); err != nil {
		t.Fatal(err)
	}
	instance.entityMu.Lock()
	var restored *vehicle
	for _, candidate := range instance.vehicles {
		if candidate.ItemName == "minecraft:hopper_minecart" {
			restored = candidate
			break
		}
	}
	instance.entityMu.Unlock()
	if restored == nil || len(restored.Storage) != hopperSlots {
		t.Fatalf("restored hopper storage = %+v, want %d slots", restored, hopperSlots)
	}
	if got := restored.Storage[0]; got.ItemID != stone.ItemID || got.Count != 3 {
		t.Fatalf("restored hopper slot = %+v, want 3 stone", got)
	}
}

// TestF26VehicleMotionPersists 验证载具速度与着地状态随 entities.json
// 持久化（原版实体 NBT 的 Motion/OnGround）。
func TestF26VehicleMotionPersists(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	w := instance.testWorld()
	defer w.Close()

	cart := f26VehicleTestAdd(instance, "minecraft:minecart", vehicleMinecart, 8.5, 64.5, 8.5)
	cart.VelX, cart.VelY, cart.VelZ = 0.12, -0.08, -0.2
	cart.OnGround = true
	if err := instance.saveEntities(); err != nil {
		t.Fatal(err)
	}
	instance.entityMu.Lock()
	delete(instance.vehicles, cart.ID)
	instance.entityMu.Unlock()
	if err := instance.loadEntitiesFor(world.DimensionOverworld); err != nil {
		t.Fatal(err)
	}
	instance.entityMu.Lock()
	var restored *vehicle
	for _, candidate := range instance.vehicles {
		if candidate.ItemName == "minecraft:minecart" {
			restored = candidate
			break
		}
	}
	instance.entityMu.Unlock()
	if restored == nil {
		t.Fatal("minecart was not restored")
	}
	if math.Abs(restored.VelX-0.12) > 1e-9 || math.Abs(restored.VelY+0.08) > 1e-9 ||
		math.Abs(restored.VelZ+0.2) > 1e-9 || !restored.OnGround {
		t.Fatalf("restored motion = (%v,%v,%v,onGround=%v)", restored.VelX, restored.VelY, restored.VelZ, restored.OnGround)
	}
}

// TestF26CamelSecondSeatAndCleanup 验证骆驼两名乘客的 1.21.11 座位偏移
// （第一乘客 Z=+0.5、第二乘客 Z=-0.7，高度 2.0），以及前排离开后的座位
// 前移与死亡/断线清理路径（clearVehiclePassenger）。
func TestF26CamelSecondSeatAndCleanup(t *testing.T) {
	instance := newHopperTestServer(t)
	const x, z = 12, 12
	groundY := hopperTestPad(t, instance, x, z, 3)
	y := float64(groundY + 1)
	camel := instance.addMob(world.DimensionOverworld, mobCamel, float64(x)+0.5, y, float64(z)+0.5)
	if camel == nil {
		t.Fatal("无法生成骆驼")
	}
	instance.entityMu.Lock()
	camel.Baby = false
	camel.Tamed = true
	camel.Saddle = true
	instance.entityMu.Unlock()
	p1 := newEntityTestSession(t, instance, "CamelA", 711)
	p2 := newEntityTestSession(t, instance, "CamelB", 712)
	p1.setPlayerPosition(float64(x)+0.5, y, float64(z)+0.5, 0, 0)
	p2.setPlayerPosition(float64(x)+0.5, y, float64(z)+0.5, 0, 0)

	if !instance.tryPigInteraction(p1, camel.ID) {
		t.Fatal("第一名乘客未能骑乘骆驼")
	}
	if !instance.tryPigInteraction(p2, camel.ID) {
		t.Fatal("第二名乘客未能骑乘骆驼")
	}
	// 第三名乘客被拒绝（Camel.mobInteract passengers.size() < 2）。
	p3 := newEntityTestSession(t, instance, "CamelC", 713)
	p3.setPlayerPosition(float64(x)+0.5, y, float64(z)+0.5, 0, 0)
	if instance.tryPigInteraction(p3, camel.ID) {
		t.Fatal("骆驼接受了第三名乘客")
	}
	rx1, ry1, rz1, _, _ := p1.playerPosition()
	rx2, ry2, rz2, _, _ := p2.playerPosition()
	wantY := y + camelSeatHeight
	if math.Abs(rx1-(float64(x)+0.5)) > 1e-9 || math.Abs(ry1-wantY) > 1e-9 ||
		math.Abs(rz1-(float64(z)+0.5+camelFirstSeatZ)) > 1e-9 {
		t.Fatalf("骆驼第一座位 = (%v,%v,%v)", rx1, ry1, rz1)
	}
	if math.Abs(rx2-(float64(x)+0.5)) > 1e-9 || math.Abs(ry2-wantY) > 1e-9 ||
		math.Abs(rz2-(float64(z)+0.5+camelSecondSeatZ)) > 1e-9 {
		t.Fatalf("骆驼第二座位 = (%v,%v,%v)", rx2, ry2, rz2)
	}

	// 第一名乘客断线/死亡清理：第二名前移到第一座位。
	instance.clearVehiclePassenger(p1)
	if p1.mountedVehicle.Load() != 0 {
		t.Fatalf("清理后 p1 mountedVehicle = %d", p1.mountedVehicle.Load())
	}
	instance.entityMu.Lock()
	first, second := camel.Passenger, camel.Passenger2
	instance.entityMu.Unlock()
	if first != p2 || second != nil {
		t.Fatal("骆驼后座乘客未在前排清理后前移")
	}
	rx2, _, rz2, _, _ = p2.playerPosition()
	if math.Abs(rx2-(float64(x)+0.5)) > 1e-9 ||
		math.Abs(rz2-(float64(z)+0.5+camelFirstSeatZ)) > 1e-9 {
		t.Fatalf("前移后骆驼座位 = (%v,%v)", rx2, rz2)
	}
}
