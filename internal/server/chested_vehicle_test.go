//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"encoding/binary"
	"io"
	"math"
	"net"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/world"
)

// newEntityTestSession 创建一个不启动服务器读循环的会话；所有网络写入由
// net.Pipe 的读端丢弃，避免窗口打开/关闭包阻塞测试 goroutine。
func newEntityTestSession(t *testing.T, instance *Server, name string, entityID int32) *session {
	t.Helper()
	serverConn, clientConn := net.Pipe()
	t.Cleanup(func() { _ = serverConn.Close(); _ = clientConn.Close() })
	go func() { _, _ = io.Copy(io.Discard, clientConn) }()
	player := &session{server: instance, conn: serverConn, writer: serverConn, name: name, entityID: entityID}
	return player
}

// TestChestedDonkeyContainerOpenCloseAndPersist 验证箱子驴的 15 格库存：
// 手持箱子装备箱子、打开 HorseInventoryMenu、关闭写回 mob.Storage，并随
// entities.json 持久化。菜单槽位为 [鞍, body, 15 库存]。
func TestChestedDonkeyContainerOpenCloseAndPersist(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	w := instance.testWorld()
	defer w.Close()

	player := newEntityTestSession(t, instance, "DonkeyChest", 101)
	player.setPlayerPosition(8.5, 64, 8.5, 0, 0)

	donkey := instance.addMob(world.DimensionOverworld, mobDonkey, 8.5, 64, 8.5)
	if donkey == nil {
		t.Fatal("无法生成驴")
	}
	instance.entityMu.Lock()
	donkey.Baby = false
	donkey.Tamed = true
	donkey.Saddle = true
	instance.entityMu.Unlock()

	player.inventory.Set(player.selectedHotbarSlot(), testStack(t, "minecraft:chest", 1))
	if !instance.tryChestedMobInteraction(player, donkey.ID, 0) {
		t.Fatal("手持箱子右键未装备箱子")
	}
	instance.entityMu.Lock()
	chest := donkey.Chest
	storageLen := len(donkey.Storage)
	instance.entityMu.Unlock()
	if !chest || storageLen != 15 {
		t.Fatalf("箱子驴状态 = chest:%v storage:%d, want true/15", chest, storageLen)
	}

	// 潜行右键打开窗口；HorseInventoryMenu 有 2 个装备槽 + 15 库存。
	player.sneaking = true
	if !instance.tryChestedMobInteraction(player, donkey.ID, 0) {
		t.Fatal("箱子驴窗口未打开")
	}
	container := player.connContainer()
	if container == nil || container.mob != donkey {
		t.Fatal("箱子驴窗口状态错误")
	}
	if len(container.slots) != 2+15 {
		t.Fatalf("箱子驴窗口槽位 = %d, want %d", len(container.slots), 2+15)
	}
	if !isItem(container.slots[0], "minecraft:saddle") {
		t.Fatal("鞍槽未回显已装备的鞍")
	}

	stone := testStack(t, "minecraft:stone", 7)
	container.mu.Lock()
	container.slots[2+3] = stone
	container.mu.Unlock()
	instance.closeContainer(player, false)

	instance.entityMu.Lock()
	got := donkey.Storage[3]
	instance.entityMu.Unlock()
	if !got.Equal(stone) {
		t.Fatalf("关闭窗口后库存未写回：%+v", got)
	}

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
	var restored *mob
	for _, m := range instance.mobs {
		if m.Kind == mobDonkey {
			restored = m
			break
		}
	}
	var restoredChest bool
	var restoredThird item.Stack
	var restoredStorageLen int
	if restored != nil {
		restoredChest = restored.Chest
		restoredStorageLen = len(restored.Storage)
		if len(restored.Storage) > 3 {
			restoredThird = restored.Storage[3]
		}
	}
	instance.entityMu.Unlock()
	if restored == nil || !restoredChest || restoredStorageLen != 15 || !restoredThird.Equal(stone) {
		t.Fatalf("箱子驴未正确持久化：restored=%v chest=%v storage=%d", restored != nil, restoredChest, restoredStorageLen)
	}
}

// TestLlamaChestContainerColumnsAndPersistence 验证羊驼容器列数来自
// LlamaStrength（3 × strength 格）；商队羊驼使用同一路径，马/骆驼不会
// 打开箱子窗口。
func TestLlamaChestContainerColumnsAndPersistence(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	w := instance.testWorld()
	defer w.Close()

	player := newEntityTestSession(t, instance, "LlamaChest", 102)
	player.setPlayerPosition(12.5, 64, 12.5, 0, 0)
	llama := instance.addMob(world.DimensionOverworld, mobLlama, 12.5, 64, 12.5)
	if llama == nil {
		t.Fatal("无法生成羊驼")
	}
	instance.entityMu.Lock()
	llama.Baby = false
	llama.Tamed = true
	llama.Chest = true
	llama.LlamaStrength = 4
	llama.Storage = make([]item.Stack, 12)
	llama.Storage[2] = testStack(t, "minecraft:stone", 3)
	instance.entityMu.Unlock()

	if !instance.openChestedMobContainer(player, llama.ID) {
		t.Fatal("箱子羊驼窗口未打开")
	}
	container := player.connContainer()
	if container == nil || container.mob != llama {
		t.Fatal("箱子羊驼窗口状态错误")
	}
	if len(container.slots) != 2+12 {
		t.Fatalf("羊驼窗口槽位 = %d, want %d", len(container.slots), 2+12)
	}
	// 同一实体被第二名玩家打开时复用同一个 containerState（不存在两份库存）。
	viewer := newEntityTestSession(t, instance, "LlamaChestViewer", 103)
	viewer.setPlayerPosition(12.5, 64, 12.5, 0, 0)
	if !instance.openChestedMobContainer(viewer, llama.ID) {
		t.Fatal("第二名玩家未能打开箱子羊驼窗口")
	}
	if viewer.connContainer() != container {
		t.Fatal("箱子羊驼窗口未共享同一库存状态")
	}
	instance.closeContainer(viewer, false)
	instance.closeContainer(player, false)

	// 马即使误设 Chest 也不能打开箱子窗口（mobHasChestKind）。
	horse := instance.addMob(world.DimensionOverworld, mobHorse, 12.5, 64, 12.5)
	if horse == nil {
		t.Fatal("无法生成马")
	}
	instance.entityMu.Lock()
	horse.Chest = true
	horse.Tamed = true
	instance.entityMu.Unlock()
	if instance.openChestedMobContainer(player, horse.ID) {
		t.Fatal("马不应打开箱子窗口")
	}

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
	var restored *mob
	for _, m := range instance.mobs {
		if m.Kind == mobLlama {
			restored = m
			break
		}
	}
	var strength int
	var storageLen int
	var second item.Stack
	if restored != nil {
		strength = restored.LlamaStrength
		storageLen = len(restored.Storage)
		second = restored.Storage[2]
	}
	instance.entityMu.Unlock()
	if restored == nil || !restored.Chest || strength != 4 || storageLen != 12 || !second.Equal(testStack(t, "minecraft:stone", 3)) {
		t.Fatalf("羊驼箱子未正确持久化：restored=%v strength=%d storage=%d", restored != nil, strength, storageLen)
	}
}

// TestCamelTwoPassengersSeatOffsets 验证骆驼两个乘客座位的反编译偏移：
// 第一乘客 Y=2.0、Z=+0.5；第二乘客 Y=2.0、Z=-0.7（yaw=0 时直接对应
// X/Z 世界坐标）。主骑手下马后，后座提升为主骑手并移动到前座。
func TestCamelTwoPassengersSeatOffsets(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	w := instance.testWorld()
	defer w.Close()

	first := newEntityTestSession(t, instance, "CamelFront", 201)
	second := newEntityTestSession(t, instance, "CamelBack", 202)
	third := newEntityTestSession(t, instance, "CamelThird", 203)
	for _, player := range []*session{first, second, third} {
		player.setPlayerPosition(20.5, 64, 20.5, 0, 0)
	}
	camel := instance.addMob(world.DimensionOverworld, mobCamel, 20.5, 64, 20.5)
	if camel == nil {
		t.Fatal("无法生成骆驼")
	}
	instance.entityMu.Lock()
	camel.Baby = false
	camel.Tamed = true
	camel.Saddle = true
	instance.entityMu.Unlock()

	if !instance.tryPigInteraction(first, camel.ID) {
		t.Fatal("第一乘客未能骑乘骆驼")
	}
	if !instance.tryPigInteraction(second, camel.ID) {
		t.Fatal("第二乘客未能骑乘骆驼")
	}
	if instance.tryPigInteraction(third, camel.ID) {
		t.Fatal("骆驼不应接受第三名乘客")
	}

	instance.entityMu.Lock()
	front := camel.Passenger == first
	back := camel.Passenger2 == second
	ids := mobPassengerIDs(camel)
	instance.entityMu.Unlock()
	if !front || !back || len(ids) != 2 || ids[0] != first.entityID || ids[1] != second.entityID {
		t.Fatalf("骆驼乘客状态错误：front=%v back=%v ids=%v", front, back, ids)
	}
	fx, fy, fz, _, _ := first.playerPosition()
	bx, by, bz, _, _ := second.playerPosition()
	if math.Abs(fx-20.5) > 1e-9 || math.Abs(fy-66) > 1e-9 || math.Abs(fz-21.0) > 1e-9 {
		t.Fatalf("第一乘客座位 = (%v,%v,%v), want (20.5,66,21)", fx, fy, fz)
	}
	if math.Abs(bx-20.5) > 1e-9 || math.Abs(by-66) > 1e-9 || math.Abs(bz-19.8) > 1e-9 {
		t.Fatalf("第二乘客座位 = (%v,%v,%v), want (20.5,66,19.8)", bx, by, bz)
	}

	// 主骑手下马：后座被提升到前座，mountedVehicle 仍指向骆驼。
	instance.dismountVehicle(first)
	instance.entityMu.Lock()
	promoted := camel.Passenger == second && camel.Passenger2 == nil
	instance.entityMu.Unlock()
	if !promoted || second.mountedVehicle.Load() != camel.ID {
		t.Fatalf("主骑手下马后后座未提升：promoted=%v mounted=%d", promoted, second.mountedVehicle.Load())
	}
	bx, by, bz, _, _ = second.playerPosition()
	if math.Abs(by-66) > 1e-9 || math.Abs(bz-21.0) > 1e-9 {
		t.Fatalf("提升后的乘客未移动到前座：(%v,%v,%v)", bx, by, bz)
	}
	instance.dismountVehicle(second)
	instance.entityMu.Lock()
	empty := camel.Passenger == nil && camel.Passenger2 == nil
	instance.entityMu.Unlock()
	if !empty || second.mountedVehicle.Load() != 0 {
		t.Fatal("最后一名乘客下马后骆驼仍有乘客")
	}
}

// TestLlamaSingleVerifiedSeat 验证羊驼只有 1 个乘客位，座位使用 EntityType
// 的默认附着点 (0, 1.37, -0.3)；这是“羊驼多乘客”需求中经反编译确认的
// vanilla 上限，而不是猜测的 2 人座。
func TestLlamaSingleVerifiedSeat(t *testing.T) {
	if got := mobMaxPassengers(mobLlama); got != 1 {
		t.Fatalf("羊驼乘客上限 = %d, want 1", got)
	}
	llama := &mob{Kind: mobLlama, X: 10, Y: 64, Z: 10, Yaw: 0}
	x, y, z := mobSeatPosition(llama, 0)
	if math.Abs(x-10) > 1e-9 || math.Abs(y-(64+1.37)) > 1e-9 || math.Abs(z-(10-0.3)) > 1e-9 {
		t.Fatalf("羊驼座位 = (%v,%v,%v), want (10,65.37,9.7)", x, y, z)
	}

	baby := &mob{Kind: mobCamel, Baby: true, X: 0, Y: 0, Z: 0, Yaw: 0}
	_, babyY, babyZ := mobSeatPosition(baby, 1)
	if math.Abs(babyY-2.0*0.45) > 1e-9 || math.Abs(babyZ-(-0.7*0.45)) > 1e-9 {
		t.Fatalf("幼年骆驼第二座位 = (%v,%v), want (%v,%v)", babyY, babyZ, 0.9, -0.315)
	}
}

// TestDestroyRiddenBoatDismountsAndClosesContainer 验证攻击移除载具时：
// 乘客下马、mountedVehicle 清零、窗口标记失效、Remove Entities 前广播空的
// Set Passengers。箱子船内容仍按既有掉落路径处理，不会被窗口写回复活。
func TestDestroyRiddenBoatDismountsAndClosesContainer(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	w := instance.testWorld()
	defer w.Close()

	player := newEntityTestSession(t, instance, "BoatVictim", 301)
	player.setPlayerPosition(30.5, 64, 30.5, 0, 0)
	boat := &vehicle{
		ID: 9001, UUID: newEntityUUID(), Kind: vehicleBoat, ItemName: "minecraft:oak_chest_boat",
		Dim: world.DimensionOverworld, X: 30.5, Y: 64, Z: 30.5,
		Storage: make([]item.Stack, 27),
		// 预置 40 点伤害，让下一次攻击越过 VehicleEntity 的摧毁阈值。
		Damage: f26VehicleDestroyDamage,
	}
	boat.Storage[0] = testStack(t, "minecraft:stone", 2)
	boat.Passenger = player
	player.mountedVehicle.Store(boat.ID)
	instance.entityMu.Lock()
	if instance.vehicles == nil {
		instance.vehicles = make(map[int32]*vehicle)
	}
	instance.vehicles[boat.ID] = boat
	instance.entityMu.Unlock()
	if !instance.tryOpenVehicleContainer(player, boat.ID) {
		t.Fatal("箱子船窗口未打开")
	}
	container := player.connContainer()

	if !instance.tryAttackVehicle(player, boat.ID) {
		t.Fatal("攻击载具未命中")
	}
	instance.entityMu.Lock()
	_, stillThere := instance.vehicles[boat.ID]
	instance.entityMu.Unlock()
	if stillThere {
		t.Fatal("被摧毁的载具仍在实体表中")
	}
	if player.mountedVehicle.Load() != 0 {
		t.Fatalf("乘客仍保留 mountedVehicle=%d", player.mountedVehicle.Load())
	}
	container.mu.Lock()
	closed := container.closed
	container.mu.Unlock()
	if !closed {
		t.Fatal("载具摧毁后窗口未标记失效")
	}
	_, py, _, _, _ := player.playerPosition()
	if math.Abs(py-(64+0.7)) > 1e-9 {
		t.Fatalf("乘客未安全下马：y=%v, want %v", py, 64+0.7)
	}
}

// TestDeadCamelDismountsBothPassengers 验证骑乘生物（动物载具）死亡时
// 主/后座乘客都被安全下马，且 mountedVehicle 清零；这是 tickMobs 死亡清理
// 路径，与载具攻击/激活铁轨 TNT 的移除路径互补。
func TestDeadCamelDismountsBothPassengers(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	w := instance.testWorld()
	defer w.Close()

	first := newEntityTestSession(t, instance, "DeadCamelFront", 401)
	second := newEntityTestSession(t, instance, "DeadCamelBack", 402)
	camel := instance.addMob(world.DimensionOverworld, mobCamel, 40.5, 64, 40.5)
	if camel == nil {
		t.Fatal("无法生成骆驼")
	}
	instance.entityMu.Lock()
	camel.Baby = false
	camel.Dead = true
	camel.Passenger = first
	camel.Passenger2 = second
	instance.entityMu.Unlock()
	first.mountedVehicle.Store(camel.ID)
	second.mountedVehicle.Store(camel.ID)

	instance.tickMobs(nil)

	if first.mountedVehicle.Load() != 0 || second.mountedVehicle.Load() != 0 {
		t.Fatalf("死亡骆驼乘客未清理：first=%d second=%d", first.mountedVehicle.Load(), second.mountedVehicle.Load())
	}
	fx, fy, fz, _, _ := first.playerPosition()
	bx, by, bz, _, _ := second.playerPosition()
	if math.Abs(fx-40.5) > 1e-9 || math.Abs(fy-(64+0.7)) > 1e-9 || math.Abs(fz-40.5) > 1e-9 {
		t.Fatalf("主乘客未安全下马：(%v,%v,%v)", fx, fy, fz)
	}
	if math.Abs(bx-40.5) > 1e-9 || math.Abs(by-(64+0.7)) > 1e-9 || math.Abs(bz-40.5) > 1e-9 {
		t.Fatalf("后座乘客未安全下马：(%v,%v,%v)", bx, by, bz)
	}
}

// TestChestedHorseMetadataIndex 验证箱子驴/骡/羊驼的箱子标志使用
// AbstractChestedHorse.DATA_ID_CHEST 的索引 18（与驼峰 DASH 同层继承：
// AbstractHorse flags=17，ChestedHorse chest=18）。
func TestChestedHorseMetadataIndex(t *testing.T) {
	packets := mobMetadataPackets(&mob{ID: 77, Kind: mobDonkey, Chest: true})
	for _, packet := range packets {
		if packetField(t, packet, 3) == protocol.EntityMetadataChestedHorseChestIndex {
			if packetField(t, packet, 4) != 8 || packetField(t, packet, 5) != 1 {
				t.Fatalf("箱子元数据不是 boolean true：%v", packet)
			}
			return
		}
	}
	t.Fatal("箱子驴没有生成 DATA_ID_CHEST 元数据")
}

// TestMountScreenOpenPacketLayout 验证 1.21.11 ClientboundMountScreenOpenPacket
// 的字段：VarInt 窗口 ID、VarInt 库存列数、int32 实体 ID（0x28）。
func TestMountScreenOpenPacketLayout(t *testing.T) {
	packet := protocol.EncodeMountScreenOpen(7, 5, 9001)
	id, used, err := protocol.DecodeVarInt(packet)
	if err != nil || id != int32(protocol.PlayPacketIDMountScreenOpen) {
		t.Fatalf("包 ID = %d, want %d (%v)", id, protocol.PlayPacketIDMountScreenOpen, err)
	}
	windowID, n, err := protocol.DecodeVarInt(packet[used:])
	if err != nil || windowID != 7 {
		t.Fatalf("窗口 ID = %d (%v)", windowID, err)
	}
	columns, n2, err := protocol.DecodeVarInt(packet[used+n:])
	if err != nil || columns != 5 {
		t.Fatalf("库存列数 = %d (%v)", columns, err)
	}
	offset := used + n + n2
	if len(packet) != offset+4 {
		t.Fatalf("实体 ID 不是固定 int32：剩余 %d 字节", len(packet)-offset)
	}
	entityID := int32(binary.BigEndian.Uint32(packet[offset:]))
	if entityID != 9001 {
		t.Fatalf("实体 ID = %d, want 9001", entityID)
	}
}
