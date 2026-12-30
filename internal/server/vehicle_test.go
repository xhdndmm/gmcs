//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"io"
	"math"
	"net"
	"testing"
	"time"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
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

func TestChestBoatContainer(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	w := instance.testWorld()
	defer w.Close()

	// 不启动服务器读循环：本测试直接验证容器/载具函数，所有会话字段只由
	// 测试 goroutine 访问。net.Pipe 只用于吞掉同步写包，避免 nil conn。
	serverConn, clientConn := net.Pipe()
	defer serverConn.Close()
	defer clientConn.Close()
	go func() { _, _ = io.Copy(io.Discard, clientConn) }()
	player := &session{server: instance, conn: serverConn, writer: serverConn, name: "ChestRider"}

	bx, _, bz := instance.spawnPositionFor(world.DimensionOverworld)
	x, z := int(math.Floor(bx))+4, int(math.Floor(bz))
	y := w.SurfaceY(x, z) + 1
	water, ok := fluidSourceState(waterBlockName)
	if !ok {
		t.Fatal("缺少水源")
	}
	w.SetBlock(x, y, z, water)
	player.setPlayerPosition(float64(x)+0.5, float64(y)+0.5, float64(z)+0.5, 0, 0)
	boat, err := item.FromName("minecraft:oak_chest_boat", 1)
	if err != nil {
		t.Fatal(err)
	}
	player.inventory.Set(player.selectedHotbarSlot(), boat)
	if !instance.tryPlaceVehicleItem(player, w, player.dimensionID(), "minecraft:oak_chest_boat",
		protocol.UseItemOn{X: x, Y: y, Z: z, Direction: 1}) {
		t.Fatal("箱子船放置失败")
	}
	instance.entityMu.Lock()
	var v *vehicle
	for _, candidate := range instance.vehicles {
		v = candidate
	}
	instance.entityMu.Unlock()
	if v == nil || len(v.Storage) != 27 {
		t.Fatalf("箱子船库存 = %d, want 27", len(v.Storage))
	}
	if !instance.tryOpenVehicleContainer(player, v.ID) {
		t.Fatal("箱子船库存未打开")
	}
	if player.connContainer() == nil || player.connContainer().vehicle != v {
		t.Fatal("箱子船窗口状态错误")
	}
	// 同一位置已有载具时不能再次叠加。
	player.inventory.Set(player.selectedHotbarSlot(), boat)
	if instance.tryPlaceVehicleItem(player, w, player.dimensionID(), "minecraft:oak_chest_boat",
		protocol.UseItemOn{X: x, Y: y, Z: z, Direction: 1}) {
		t.Fatal("同一位置的第二个载具不应放置成功")
	}
}

// TestChestMinecartContainer 验证箱子矿车可放置、打开 27 格库存并被持久化。
func TestChestMinecartContainer(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	w := instance.testWorld()
	defer w.Close()

	serverConn, clientConn := net.Pipe()
	defer serverConn.Close()
	defer clientConn.Close()
	go func() { _, _ = io.Copy(io.Discard, clientConn) }()
	player := &session{server: instance, conn: serverConn, writer: serverConn, name: "MinecartRider"}

	bx, _, bz := instance.spawnPositionFor(world.DimensionOverworld)
	x, z := int(math.Floor(bx))+5, int(math.Floor(bz))
	y := w.SurfaceY(x, z) + 1
	railState, ok := registry.BlockStateIDs["minecraft:rail"]
	if !ok {
		t.Fatal("缺少铁轨方块状态")
	}
	if !w.SetBlock(x, y, z, railState) {
		t.Fatal("无法放置铁轨")
	}
	player.setPlayerPosition(float64(x)+0.5, float64(y)+0.5, float64(z)+0.5, 0, 0)
	minecart, err := item.FromName("minecraft:chest_minecart", 1)
	if err != nil {
		t.Fatal(err)
	}
	player.inventory.Set(player.selectedHotbarSlot(), minecart)
	if !instance.tryPlaceVehicleItem(player, w, player.dimensionID(), "minecraft:chest_minecart",
		protocol.UseItemOn{X: x, Y: y, Z: z, Direction: 1}) {
		t.Fatal("箱子矿车放置失败")
	}
	instance.entityMu.Lock()
	var v *vehicle
	for _, candidate := range instance.vehicles {
		v = candidate
	}
	instance.entityMu.Unlock()
	if v == nil || v.Kind != vehicleMinecart || len(v.Storage) != 27 {
		t.Fatalf("箱子矿车 = %+v, want minecart with 27 slots", v)
	}
	if !instance.tryOpenVehicleContainer(player, v.ID) {
		t.Fatal("箱子矿车库存未打开")
	}
	if player.connContainer() == nil || player.connContainer().def == nil || player.connContainer().def.Title != "Chest Minecart" {
		t.Fatalf("箱子矿车窗口状态错误：%+v", player.connContainer())
	}
}

func TestMinecartRailShapeVelocity(t *testing.T) {
	v := &vehicle{Kind: vehicleMinecart, X: 10.75, Y: 64, Z: 10.25, VelX: 0.2, VelZ: 0.15}
	applyRailVelocity(v, railInfo{baseY: 64, shape: "north_south"})
	if v.VelX != 0 || v.X != 10.5 || v.Y != 64+minecartRailHeight || v.VelZ == 0 {
		t.Fatalf("直轨约束错误：x=%v z=%v y=%v vx=%v vz=%v", v.X, v.Z, v.Y, v.VelX, v.VelZ)
	}

	v = &vehicle{Kind: vehicleMinecart, X: 10.75, Y: 64, Z: 10.25, VelX: 0.2, VelZ: 0.01}
	applyRailVelocity(v, railInfo{baseY: 64, shape: "south_east"})
	if v.VelX != 0 || v.VelZ <= 0 {
		t.Fatalf("弯轨未转向南：vx=%v vz=%v", v.VelX, v.VelZ)
	}

	v = &vehicle{Kind: vehicleMinecart, X: 10.75, Y: 64, Z: 10.25, VelX: 0.2}
	applyRailVelocity(v, railInfo{baseY: 64, shape: "ascending_east"})
	if v.Y <= 64+minecartRailHeight || v.Y > 65 {
		t.Fatalf("上坡高度 = %v", v.Y)
	}
	v = &vehicle{Kind: vehicleMinecart, X: 10.75, Y: 64, Z: 10.25, VelX: -0.2}
	applyRailVelocity(v, railInfo{baseY: 64, shape: "ascending_west"})
	if v.Y <= 64+minecartRailHeight || v.Y > 65 {
		t.Fatalf("西向上坡高度 = %v", v.Y)
	}
}

func TestChestBoatPersists(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "BoatSaver")
	defer conn.Close()
	processBarrier(t, conn)
	stone := testStack(t, "minecraft:stone", 7)
	v := &vehicle{
		ID: 12345, UUID: newEntityUUID(), Kind: vehicleBoat, ItemName: "minecraft:oak_chest_boat",
		Dim: world.DimensionOverworld, X: 10.5, Y: 64, Z: 10.5, Storage: make([]item.Stack, 27),
	}
	v.Storage[3] = stone
	instance.entityMu.Lock()
	if instance.vehicles == nil {
		instance.vehicles = make(map[int32]*vehicle)
	}
	instance.vehicles[v.ID] = v
	instance.entityMu.Unlock()
	if err := instance.saveEntities(); err != nil {
		t.Fatal(err)
	}
	instance.entityMu.Lock()
	delete(instance.vehicles, v.ID)
	instance.entityMu.Unlock()
	if err := instance.loadEntitiesFor(world.DimensionOverworld); err != nil {
		t.Fatal(err)
	}
	instance.entityMu.Lock()
	var got *vehicle
	for _, candidate := range instance.vehicles {
		if candidate.ItemName == "minecraft:oak_chest_boat" {
			got = candidate
		}
	}
	instance.entityMu.Unlock()
	if got == nil || len(got.Storage) != 27 || got.Storage[3].Count != 7 || got.Storage[3].ItemID != stone.ItemID {
		t.Fatalf("箱子船库存未持久化：%+v", got)
	}
}

func TestAttackVehicleDropsStorage(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "BoatBreaker")
	defer conn.Close()
	processBarrier(t, conn)
	player := findSession(t, instance, "BoatBreaker")
	px, py, pz, _, _ := player.playerPosition()
	stone := testStack(t, "minecraft:stone", 2)
	v := &vehicle{
		ID: 23456, UUID: newEntityUUID(), Kind: vehicleBoat, ItemName: "minecraft:oak_boat",
		Dim: player.dimensionID(), X: px, Y: py, Z: pz, Storage: []item.Stack{stone},
		// 预置 40 点伤害，让下一次攻击越过 VehicleEntity 的摧毁阈值。
		Damage: f26VehicleDestroyDamage,
	}
	instance.entityMu.Lock()
	if instance.vehicles == nil {
		instance.vehicles = make(map[int32]*vehicle)
	}
	instance.vehicles[v.ID] = v
	instance.entityMu.Unlock()
	instance.handleAttack(player, v.ID)
	instance.entityMu.Lock()
	if _, ok := instance.vehicles[v.ID]; ok {
		instance.entityMu.Unlock()
		t.Fatal("攻击后载具仍存在")
	}
	drops := 0
	for _, e := range instance.items {
		if e.Dim == v.Dim && math.Hypot(e.X-v.X, e.Z-v.Z) < 2 {
			drops++
		}
	}
	instance.entityMu.Unlock()
	if drops < 2 {
		t.Fatalf("攻击载具掉落 = %d，want 载具 + 内容物", drops)
	}
}

func TestBoatPaddleStateAndReset(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "Paddler")
	defer conn.Close()
	player := findSession(t, instance, "Paddler")
	px, py, pz, _, _ := player.playerPosition()
	v := &vehicle{
		ID: 34567, UUID: newEntityUUID(), Kind: vehicleBoat, ItemName: "minecraft:oak_boat",
		Dim: player.dimensionID(), X: px, Y: py, Z: pz, Passenger: player,
	}
	instance.entityMu.Lock()
	if instance.vehicles == nil {
		instance.vehicles = make(map[int32]*vehicle)
	}
	instance.vehicles[v.ID] = v
	instance.entityMu.Unlock()
	player.mountedVehicle.Store(v.ID)
	instance.handlePaddleBoat(player, true, false)
	instance.entityMu.Lock()
	if !v.PaddleLeft || v.PaddleRight {
		instance.entityMu.Unlock()
		t.Fatalf("左桨状态错误：left=%v right=%v", v.PaddleLeft, v.PaddleRight)
	}
	instance.entityMu.Unlock()
	instance.dismountVehicle(player)
	instance.entityMu.Lock()
	if v.PaddleLeft || v.PaddleRight {
		instance.entityMu.Unlock()
		t.Fatal("下船后船桨状态未清除")
	}
	instance.entityMu.Unlock()
}

// TestPaddleBoatServerboundWithoutEntityID 验证 1.21.11
// ServerboundPaddleBoatPacket 只有 left/right 两个布尔：服务端用玩家当前
// 骑乘的载具定位船。旧实现多读一个 VarInt 当 entity ID，真实客户端的
// 划桨包会逐包解码失败；尾部多余字节（旧布局形态）必须被拒绝。
func TestPaddleBoatServerboundWithoutEntityID(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "WirePaddler")
	defer conn.Close()
	player := findSession(t, instance, "WirePaddler")
	px, py, pz, _, _ := player.playerPosition()
	v := &vehicle{
		ID: 45678, UUID: newEntityUUID(), Kind: vehicleBoat, ItemName: "minecraft:oak_boat",
		Dim: player.dimensionID(), X: px, Y: py, Z: pz, Passenger: player,
	}
	instance.entityMu.Lock()
	if instance.vehicles == nil {
		instance.vehicles = make(map[int32]*vehicle)
	}
	instance.vehicles[v.ID] = v
	instance.entityMu.Unlock()
	player.mountedVehicle.Store(v.ID)

	packet := protocol.AppendVarInt(nil, protocol.PlayServerboundPacketIDPaddleBoat)
	packet = protocol.AppendBool(packet, true)
	packet = protocol.AppendBool(packet, false)
	if err := protocol.WritePacketWithCompression(conn, packet, compressionThreshold); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		instance.entityMu.Lock()
		left, right := v.PaddleLeft, v.PaddleRight
		instance.entityMu.Unlock()
		if left && !right {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("划桨包未生效：left=%v right=%v", left, right)
		}
		time.Sleep(5 * time.Millisecond)
	}

	trailing := protocol.AppendVarInt(nil, protocol.PlayServerboundPacketIDPaddleBoat)
	trailing = protocol.AppendBool(trailing, true)
	trailing = protocol.AppendBool(trailing, true)
	trailing = append(trailing, 0x00)
	if err := protocol.WritePacketWithCompression(conn, trailing, compressionThreshold); err != nil {
		t.Fatal(err)
	}
	// 尾随字节的包被解析层拒绝；右桨若被置位说明多余字节被当成字段读入。
	time.Sleep(200 * time.Millisecond)
	instance.entityMu.Lock()
	left, right := v.PaddleLeft, v.PaddleRight
	instance.entityMu.Unlock()
	if !left || right {
		t.Fatalf("带尾随字节的划桨包不应生效：left=%v right=%v", left, right)
	}
}

func TestPigSaddleMountMoveDismount(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "PigRider")
	defer conn.Close()
	player := findSession(t, instance, "PigRider")
	px, py, pz, _, _ := player.playerPosition()
	pig := instance.addMob(world.DimensionOverworld, mobPig, px, py, pz)
	if pig == nil {
		t.Fatal("无法生成猪")
	}
	player.inventory.Set(item.SlotHotbarStart, testStack(t, "minecraft:saddle", 1))
	if !instance.tryPigInteraction(player, pig.ID) {
		t.Fatal("给猪上鞍失败")
	}
	instance.entityMu.Lock()
	saddled := pig.Saddle
	instance.entityMu.Unlock()
	if !saddled {
		t.Fatal("猪未记录鞍")
	}
	if !instance.tryPigInteraction(player, pig.ID) {
		t.Fatal("骑乘猪失败")
	}
	instance.entityMu.Lock()
	mounted := pig.Passenger == player
	instance.entityMu.Unlock()
	if !mounted || player.mountedVehicle.Load() != pig.ID {
		t.Fatal("猪坐骑状态错误")
	}
	instance.handleMoveVehicle(player, protocol.MoveVehicle{
		X: pig.X + 1, Y: pig.Y, Z: pig.Z, Yaw: 0, Pitch: 0, OnGround: true,
	})
	instance.entityMu.Lock()
	moved := pig.X
	instance.entityMu.Unlock()
	if math.Abs(moved-(px+1)) > 1e-9 {
		t.Fatalf("猪未随 Move Vehicle 移动：%v", moved)
	}
	instance.dismountVehicle(player)
	instance.entityMu.Lock()
	if pig.Passenger != nil {
		instance.entityMu.Unlock()
		t.Fatal("下猪后仍保留乘客")
	}
	instance.entityMu.Unlock()
}

func TestPigDeathDismountsRider(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "PigDeathRider")
	defer conn.Close()
	player := findSession(t, instance, "PigDeathRider")
	px, py, pz, _, _ := player.playerPosition()
	pig := instance.addMob(world.DimensionOverworld, mobPig, px, py, pz)
	if pig == nil {
		t.Fatal("无法生成猪")
	}
	player.inventory.Set(item.SlotHotbarStart, testStack(t, "minecraft:saddle", 1))
	if !instance.tryPigInteraction(player, pig.ID) {
		t.Fatal("给猪装鞍失败")
	}
	if !instance.tryPigInteraction(player, pig.ID) {
		t.Fatal("骑乘猪失败")
	}

	instance.entityMu.Lock()
	env := mobEnvironment{dim: pig.Dim, kind: pig.Kind, x: pig.X, z: pig.Z}
	if !instance.damageMob(pig, 1e9, instance.mobAttackDamageTypeID, &env) {
		instance.entityMu.Unlock()
		t.Fatal("猪死亡伤害未结算")
	}
	instance.entityMu.Unlock()
	runTicks(instance, 1)

	instance.entityMu.Lock()
	passenger := pig.Passenger
	instance.entityMu.Unlock()
	if passenger != nil {
		t.Fatal("死亡猪仍保留乘客")
	}
	if player.mountedVehicle.Load() != 0 {
		t.Fatalf("死亡坐骑后 mountedVehicle = %d", player.mountedVehicle.Load())
	}
}

func TestMobInteractionUsesEntityInteractionRange(t *testing.T) {
	instance, player, _ := newExecuteTestServer(t)
	player.setPlayerPosition(0.5, 64, 0.5, 0, 0)
	pig := instance.addMob(world.DimensionOverworld, mobPig, 4.5, 64, 0.5)
	if pig == nil {
		t.Fatal("无法生成猪")
	}
	instance.entityMu.Lock()
	pig.Saddle = true
	instance.entityMu.Unlock()

	if instance.tryPigInteraction(player, pig.ID) {
		t.Fatal("生存模式在四格外骑乘了猪")
	}
	player.setGameMode(uint8(config.GameModeCreative))
	if !instance.tryPigInteraction(player, pig.ID) {
		t.Fatal("创造模式在四格内未能骑乘猪")
	}
	instance.dismountVehicle(player)
}

// TestHorseRiding 验证马/骆驼等可骑乘生物复用猪的简化鞍/座位路径。
func TestHorseRiding(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "HorseRider")
	defer conn.Close()
	player := findSession(t, instance, "HorseRider")
	px, py, pz, _, _ := player.playerPosition()
	horse := instance.addMob(world.DimensionOverworld, mobHorse, px, py, pz)
	if horse == nil {
		t.Fatal("无法生成马")
	}
	player.inventory.Set(item.SlotHotbarStart, testStack(t, "minecraft:saddle", 1))
	if !instance.tryPigInteraction(player, horse.ID) {
		t.Fatal("给马上鞍失败")
	}
	if !instance.tryPigInteraction(player, horse.ID) {
		t.Fatal("骑乘马失败")
	}
	instance.entityMu.Lock()
	mounted := horse.Passenger == player
	instance.entityMu.Unlock()
	if !mounted || player.mountedVehicle.Load() != horse.ID {
		t.Fatal("马坐骑状态错误")
	}
	instance.handleMoveVehicle(player, protocol.MoveVehicle{
		X: horse.X + 1, Y: horse.Y, Z: horse.Z, Yaw: 0, Pitch: 0, OnGround: true,
	})
	instance.entityMu.Lock()
	moved := horse.X
	instance.entityMu.Unlock()
	if math.Abs(moved-(px+1)) > 1e-9 {
		t.Fatalf("马未随 Move Vehicle 移动：%v", moved)
	}
	instance.dismountVehicle(player)
}

// TestPigSaddleMetadata 验证猪鞍走 SADDLE 装备槽（协议槽 7）的 Set Equipment
// 包：1.21.11 的 Pig 没有鞍元数据字段，索引 17 是 DATA_BOOST_TIME（VarInt），
// 向它发送鞍状态会写进客户端的胡萝卜钓竿加速计时而不是渲染鞍。
func TestPigSaddleMetadata(t *testing.T) {
	packets := mobMetadataPackets(&mob{ID: 77, Kind: mobPig, Saddle: true})
	if len(packets) == 0 {
		t.Fatal("已上鞍猪没有生成同步包")
	}
	var saddle []byte
	for _, packet := range packets {
		// Set Equipment：包 ID 0x64(100) + 实体 ID + 槽位 + 数量 + 物品 ID。
		if packetField(t, packet, 1) == protocol.PlayPacketIDSetEquipment && packetField(t, packet, 3) == 7 {
			saddle = packet
			break
		}
	}
	if saddle == nil {
		t.Fatal("已上鞍猪缺少 SADDLE 槽（7）的 Set Equipment 包")
	}
	saddleID, err := registry.ItemID("minecraft:saddle")
	if err != nil {
		t.Fatalf("registry 缺少 minecraft:saddle: %v", err)
	}
	if count := packetField(t, saddle, 4); count != 1 {
		t.Fatalf("鞍物品数量 = %d，want 1", count)
	}
	if itemID := packetField(t, saddle, 5); itemID != saddleID {
		t.Fatalf("鞍物品 ID = %d，want %d（minecraft:saddle）", itemID, saddleID)
	}
	// 猪的实体元数据不得出现索引 17（DATA_BOOST_TIME）。
	for _, packet := range packets {
		if packetField(t, packet, 1) != protocol.PlayPacketIDEntityMetadata {
			continue
		}
		if packetField(t, packet, 3) == 17 {
			t.Fatal("猪鞍不应再通过索引 17 的实体元数据发送（原版为 DATA_BOOST_TIME）")
		}
	}
	// 未上鞍时不应发送 SADDLE 装备包。
	for _, packet := range mobMetadataPackets(&mob{ID: 78, Kind: mobPig}) {
		if packetField(t, packet, 1) == protocol.PlayPacketIDSetEquipment && packetField(t, packet, 3) == 7 {
			t.Fatal("未上鞍猪不应发送 SADDLE 装备包")
		}
	}
}

func TestPigSaddlePersists(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "SaddleSaver")
	defer conn.Close()
	pig := instance.addMob(world.DimensionOverworld, mobPig, 8.5, 64, 8.5)
	if pig == nil {
		t.Fatal("无法生成猪")
	}
	instance.entityMu.Lock()
	pig.Saddle = true
	instance.entityMu.Unlock()
	if err := instance.saveEntities(); err != nil {
		t.Fatal(err)
	}
	instance.entityMu.Lock()
	clear(instance.mobs)
	instance.entityMu.Unlock()
	if err := instance.loadEntitiesFor(world.DimensionOverworld); err != nil {
		t.Fatal(err)
	}
	instance.entityMu.Lock()
	found := false
	for _, m := range instance.mobs {
		if m.Kind == mobPig && m.Saddle {
			found = true
		}
	}
	instance.entityMu.Unlock()
	if !found {
		t.Fatal("猪鞍未持久化")
	}
}

func TestMountedSeatHeights(t *testing.T) {
	cases := map[mobKind]float64{
		mobHorse: 1.1, mobDonkey: 1.1, mobMule: 1.1,
		mobCamel: 1.7, mobLlama: 1.3, mobStrider: 1.2,
		mobPig: 0.6, mobHappyGhast: 4.0,
	}
	for kind, want := range cases {
		if got := mountedMobSeatHeightFor(kind); got != want {
			t.Fatalf("%s seat height = %v, want %v", mobKinds[kind].name, got, want)
		}
	}
}

func TestBoatIceAndBubbleColumn(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "BoatPhysics")
	defer conn.Close()
	w := instance.testWorld()
	x, y, z := 10, 64, 10
	ice := registry.BlockStateIDs["minecraft:ice"]
	w.SetBlock(x, y-1, z, ice)
	for dx := -1; dx <= 1; dx++ {
		for dz := -1; dz <= 1; dz++ {
			w.SetBlock(x+dx, y-1, z+dz, ice)
			for dy := 0; dy <= 2; dy++ {
				w.SetBlock(x+dx, y+dy, z+dz, world.AirBlock)
			}
		}
	}
	boatState, ok := registry.BlockStateIDs["minecraft:oak_boat"]
	_ = boatState
	_ = ok
	v := &vehicle{
		ID: instance.entityIDs.Add(1), UUID: newEntityUUID(), Kind: vehicleBoat,
		ItemName: "minecraft:oak_boat", Dim: world.DimensionOverworld,
		X: float64(x) + 0.5, Y: float64(y), Z: float64(z) + 0.5, VelX: 0.2,
	}
	instance.entityMu.Lock()
	if instance.vehicles == nil {
		instance.vehicles = make(map[int32]*vehicle)
	}
	instance.vehicles[v.ID] = v
	instance.entityMu.Unlock()
	instance.tickVehicles(instance.playerSnapshot())
	if v.X <= float64(x)+0.5 {
		t.Fatalf("boat did not slide on ice: x=%v", v.X)
	}
	// 气泡柱推动船上升。
	bubble := registry.BlockStateIDs["minecraft:bubble_column"]
	w.SetBlock(x, y, z, bubble)
	v.Y = float64(y)
	v.VelX = 0
	instance.tickVehicles(instance.playerSnapshot())
	if v.Y <= float64(y) {
		t.Fatalf("boat did not rise in bubble column: y=%v", v.Y)
	}
}
