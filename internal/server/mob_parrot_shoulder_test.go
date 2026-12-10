//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"math"
	"net"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/protocol"
	"gmcs/internal/world"
)

// parrotShoulderTestConfig 返回肩乘测试使用的最小服务器配置：关闭自然刷怪、
// 不发放初始物品（上肩要求空手），并设置 joinAt 依赖的小视距。
func parrotShoulderTestConfig(t *testing.T) config.Config {
	t.Helper()
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.ViewDistance = 2
	cfg.StartingItems = nil
	return cfg
}

// parrotShoulderMobs 返回当前世界中的全部鹦鹉实体。
func parrotShoulderMobs(instance *Server) []*mob {
	instance.entityMu.Lock()
	defer instance.entityMu.Unlock()
	mobs := make([]*mob, 0, 2)
	for _, m := range instance.mobs {
		if m.Kind == mobParrot && !m.Dead {
			mobs = append(mobs, m)
		}
	}
	return mobs
}

func parrotShoulderInteract(targetID int32) protocol.InteractDetails {
	return protocol.InteractDetails{
		TargetID: targetID,
		Action:   protocol.InteractActionInteract,
		Hand:     0,
	}
}

// parrotShoulderReadMetadata 读取一个 Set Entity Data 包并解析单条元数据。
func parrotShoulderReadMetadata(t *testing.T, conn net.Conn) (entityID int32, index uint8, dataType int32, value int32) {
	t.Helper()
	packet := expectPlayPacket(t, conn, protocol.PlayPacketIDEntityMetadata)
	_, offset, err := protocol.DecodeVarInt(packet)
	if err != nil {
		t.Fatalf("解析元数据包 ID: %v", err)
	}
	decodedEntityID, n, err := protocol.DecodeVarInt(packet[offset:])
	if err != nil {
		t.Fatalf("解析元数据实体 ID: %v", err)
	}
	offset += n
	if offset >= len(packet) {
		t.Fatal("元数据包缺少索引")
	}
	index = packet[offset]
	offset++
	dataType, n, err = protocol.DecodeVarInt(packet[offset:])
	if err != nil {
		t.Fatalf("解析元数据类型: %v", err)
	}
	offset += n
	value, n, err = protocol.DecodeVarInt(packet[offset:])
	if err != nil {
		t.Fatalf("解析元数据值: %v", err)
	}
	offset += n
	if offset >= len(packet) || packet[offset] != 0xFF {
		t.Fatal("元数据包缺少结束标记")
	}
	return int32(decodedEntityID), index, dataType, value
}

// parrotShoulderMetadataValue 读取直到出现指定玩家实体的肩部元数据。
// 期间会跳过鹦鹉实体自身的驯服 flags、Keep Alive 等无关包。
func parrotShoulderMetadataValue(t *testing.T, conn net.Conn, entityID int32, index uint8) int32 {
	t.Helper()
	for {
		gotEntity, gotIndex, dataType, value := parrotShoulderReadMetadata(t, conn)
		if gotEntity != entityID || gotIndex != index {
			continue
		}
		if dataType != protocol.EntityMetadataOptionalIntType {
			t.Fatalf("肩部元数据类型 = %d, want %d", dataType, protocol.EntityMetadataOptionalIntType)
		}
		return value
	}
}

// TestParrotShoulderMountMetadataAndDismount 验证：
//   - 右键已驯服鹦鹉后实体从世界移除，观察者收到玩家左右肩的 OPTIONAL_INT
//     元数据（左肩优先、右肩其次）；
//   - 下肩时在玩家位置上方 0.7 格重建鹦鹉，保留 UUID/生命/自定义名/坐下；
//   - 肩部元数据清空，世界中没有重复鹦鹉。
func TestParrotShoulderMountMetadataAndDismount(t *testing.T) {
	cfg := parrotShoulderTestConfig(t)
	instance, conn := joinServer(t, cfg, "Owner")
	player := findSession(t, instance, "Owner")
	processBarrier(t, conn)
	observerConn := joinAt(t, cfg, conn.RemoteAddr().String(), "Observer")
	observer := findSession(t, instance, "Observer")
	processBarrier(t, observerConn)

	x, y, z, _, _ := player.playerPosition()
	first := instance.addMob(world.DimensionOverworld, mobParrot, x, y, z)
	second := instance.addMob(world.DimensionOverworld, mobParrot, x, y, z)
	if first == nil || second == nil {
		t.Fatal("生成鹦鹉失败")
	}
	instance.entityMu.Lock()
	first.Tamed, first.Owner, first.Health, first.CustomName = true, "Owner", 5, "Polly"
	second.Tamed, second.Owner, second.Health, second.Sitting = true, "Owner", 4, true
	firstUUID, secondUUID := first.UUID, second.UUID
	firstID, secondID := first.ID, second.ID
	instance.entityMu.Unlock()

	if !instance.tryMountParrot(player, parrotShoulderInteract(firstID)) {
		t.Fatal("第一只鹦鹉上肩失败")
	}
	if _, _, hasLeft, hasRight := shoulderParrotVariants(player); !hasLeft || hasRight {
		t.Fatalf("首次上肩状态 left=%v right=%v, want left only", hasLeft, hasRight)
	}
	instance.entityMu.Lock()
	firstRemoved := instance.mobs[firstID] == nil
	instance.entityMu.Unlock()
	if !firstRemoved {
		t.Fatal("上肩后鹦鹉仍留在世界实体表")
	}
	if got := parrotShoulderMetadataValue(t, observerConn, player.entityID,
		protocol.EntityMetadataPlayerShoulderParrotLeftIndex); got != 1 {
		t.Fatalf("左肩 OptionalInt = %d, want 1（变体 0 的 value+1）", got)
	}
	if got := parrotShoulderMetadataValue(t, observerConn, player.entityID,
		protocol.EntityMetadataPlayerShoulderParrotRightIndex); got != 0 {
		t.Fatalf("右肩 OptionalInt = %d, want 0（缺席）", got)
	}

	if !instance.tryMountParrot(player, parrotShoulderInteract(secondID)) {
		t.Fatal("第二只鹦鹉上肩失败")
	}
	if _, _, hasLeft, hasRight := shoulderParrotVariants(player); !hasLeft || !hasRight {
		t.Fatalf("第二只上肩后状态 left=%v right=%v, want both", hasLeft, hasRight)
	}
	if got := parrotShoulderMetadataValue(t, observerConn, player.entityID,
		protocol.EntityMetadataPlayerShoulderParrotLeftIndex); got != 1 {
		t.Fatalf("双肩上肩后左肩 OptionalInt = %d, want 1", got)
	}
	if got := parrotShoulderMetadataValue(t, observerConn, player.entityID,
		protocol.EntityMetadataPlayerShoulderParrotRightIndex); got != 1 {
		t.Fatalf("双肩上肩后右肩 OptionalInt = %d, want 1", got)
	}

	if !instance.dismountShoulderParrots(player) {
		t.Fatal("下肩失败")
	}
	if _, _, hasLeft, hasRight := shoulderParrotVariants(player); hasLeft || hasRight {
		t.Fatal("下肩后肩槽未清空")
	}
	if got := parrotShoulderMetadataValue(t, observerConn, player.entityID,
		protocol.EntityMetadataPlayerShoulderParrotLeftIndex); got != 0 {
		t.Fatalf("下肩后左肩 OptionalInt = %d, want 0", got)
	}
	if got := parrotShoulderMetadataValue(t, observerConn, player.entityID,
		protocol.EntityMetadataPlayerShoulderParrotRightIndex); got != 0 {
		t.Fatalf("下肩后右肩 OptionalInt = %d, want 0", got)
	}

	mobs := parrotShoulderMobs(instance)
	if len(mobs) != 2 {
		t.Fatalf("下肩后鹦鹉数 = %d, want 2", len(mobs))
	}
	restored := make(map[[16]byte]*mob, len(mobs))
	for _, m := range mobs {
		restored[m.UUID] = m
	}
	firstRestored := restored[firstUUID]
	secondRestored := restored[secondUUID]
	if firstRestored == nil || secondRestored == nil {
		t.Fatalf("下肩后未按 UUID 恢复鹦鹉：%v", restored)
	}
	if firstRestored.ID == firstID || secondRestored.ID == secondID {
		t.Fatal("下肩重建鹦鹉复用了已移除的实体 ID")
	}
	if firstRestored.Health != 5 || !firstRestored.Tamed || firstRestored.Owner != "Owner" ||
		firstRestored.CustomName != "Polly" {
		t.Fatalf("第一只鹦鹉状态 = %+v", firstRestored)
	}
	if secondRestored.Health != 4 || !secondRestored.Tamed || secondRestored.Owner != "Owner" ||
		!secondRestored.Sitting {
		t.Fatalf("第二只鹦鹉状态 = %+v", secondRestored)
	}
	if math.Abs(firstRestored.Y-(y+0.7)) > 1e-9 || math.Abs(secondRestored.Y-(y+0.7)) > 1e-9 {
		t.Fatalf("下肩位置 Y = %v/%v, want %v", firstRestored.Y, secondRestored.Y, y+0.7)
	}
}

// TestParrotShoulderRejectsNonOwnerNonTamedAndFull 验证肩乘只接受主人自己的
// 已驯服鹦鹉；两肩都满时拒绝第三只，且不删除世界实体。创造模式仍可上肩。
func TestParrotShoulderRejectsNonOwnerNonTamedAndFull(t *testing.T) {
	cfg := parrotShoulderTestConfig(t)
	instance, conn := joinServer(t, cfg, "Owner")
	player := findSession(t, instance, "Owner")
	processBarrier(t, conn)

	x, y, z, _, _ := player.playerPosition()
	nonTamed := instance.addMob(world.DimensionOverworld, mobParrot, x, y, z)
	otherOwner := instance.addMob(world.DimensionOverworld, mobParrot, x, y, z)
	firstOwned := instance.addMob(world.DimensionOverworld, mobParrot, x, y, z)
	secondOwned := instance.addMob(world.DimensionOverworld, mobParrot, x, y, z)
	thirdOwned := instance.addMob(world.DimensionOverworld, mobParrot, x, y, z)
	if nonTamed == nil || otherOwner == nil || firstOwned == nil || secondOwned == nil || thirdOwned == nil {
		t.Fatal("生成鹦鹉失败")
	}
	instance.entityMu.Lock()
	otherOwner.Tamed, otherOwner.Owner = true, "Other"
	firstOwned.Tamed, firstOwned.Owner = true, "Owner"
	secondOwned.Tamed, secondOwned.Owner = true, "Owner"
	thirdOwned.Tamed, thirdOwned.Owner = true, "Owner"
	instance.entityMu.Unlock()

	if instance.tryMountParrot(player, parrotShoulderInteract(nonTamed.ID)) {
		t.Fatal("未驯服鹦鹉不应能上肩")
	}
	if instance.tryMountParrot(player, parrotShoulderInteract(otherOwner.ID)) {
		t.Fatal("其他玩家的鹦鹉不应能上肩")
	}
	if !instance.tryMountParrot(player, parrotShoulderInteract(firstOwned.ID)) {
		t.Fatal("第一只主人鹦鹉上肩失败")
	}
	if !instance.tryMountParrot(player, parrotShoulderInteract(secondOwned.ID)) {
		t.Fatal("第二只主人鹦鹉上肩失败")
	}
	if instance.tryMountParrot(player, parrotShoulderInteract(thirdOwned.ID)) {
		t.Fatal("两肩已满时第三只鹦鹉仍能上肩")
	}
	instance.entityMu.Lock()
	thirdStillPresent := instance.mobs[thirdOwned.ID] == thirdOwned
	instance.entityMu.Unlock()
	if !thirdStillPresent {
		t.Fatal("上肩失败的鹦鹉被错误地从世界实体表删除")
	}
	if !instance.dismountShoulderParrots(player) {
		t.Fatal("清理肩乘鹦鹉失败")
	}
	// 创造模式同样允许上肩（原版 setEntityOnShoulder 不检查游戏模式）。
	player.setGameMode(uint8(config.GameModeCreative))
	if !instance.tryMountParrot(player, parrotShoulderInteract(thirdOwned.ID)) {
		t.Fatal("创造模式上肩失败")
	}
	if !instance.dismountShoulderParrots(player) {
		t.Fatal("创造模式清理肩乘鹦鹉失败")
	}
}

// TestParrotShoulderSneakAndDamageDismount 验证潜行与受伤都会让鹦鹉下肩。
func TestParrotShoulderSneakAndDamageDismount(t *testing.T) {
	cfg := parrotShoulderTestConfig(t)
	instance, conn := joinServer(t, cfg, "Owner")
	player := findSession(t, instance, "Owner")
	processBarrier(t, conn)

	x, y, z, _, _ := player.playerPosition()
	parrot := instance.addMob(world.DimensionOverworld, mobParrot, x, y, z)
	if parrot == nil {
		t.Fatal("生成鹦鹉失败")
	}
	instance.entityMu.Lock()
	parrot.Tamed, parrot.Owner, parrot.Health = true, "Owner", 5
	instance.entityMu.Unlock()
	if !instance.tryMountParrot(player, parrotShoulderInteract(parrot.ID)) {
		t.Fatal("鹦鹉上肩失败")
	}

	// 潜行：Player Input 的 shift 位（读循环写入 vehicleInput）在下一帧
	// 肩部 Tick 中触发放回。
	player.vehicleInput.Store(uint32(protocol.PlayerInputShift))
	instance.tickPlayerShoulders([]*session{player})
	if _, _, hasLeft, hasRight := shoulderParrotVariants(player); hasLeft || hasRight {
		t.Fatal("潜行后肩槽未清空")
	}
	mobs := parrotShoulderMobs(instance)
	if len(mobs) != 1 {
		t.Fatalf("潜行下肩后鹦鹉数 = %d, want 1", len(mobs))
	}

	// 重新上肩后受伤：damagePlayer 在伤害实际生效后立即下肩。
	player.vehicleInput.Store(0)
	parrot = mobs[0]
	if !instance.tryMountParrot(player, parrotShoulderInteract(parrot.ID)) {
		t.Fatal("鹦鹉重新上肩失败")
	}
	clearHurtCooldown(player)
	if !instance.damagePlayer(player, 1, "test", 0, instance.mobAttackDamageTypeID, nil) {
		t.Fatal("测试伤害未生效")
	}
	if _, _, hasLeft, hasRight := shoulderParrotVariants(player); hasLeft || hasRight {
		t.Fatal("受伤后肩槽未清空")
	}
	if mobs = parrotShoulderMobs(instance); len(mobs) != 1 {
		t.Fatalf("受伤下肩后鹦鹉数 = %d, want 1", len(mobs))
	}
}

// TestParrotShoulderDisconnectCleanup 验证死亡/断线共用的 clearVehiclePassenger
// 会把肩乘鹦鹉放回世界，且重复清理不会复制鹦鹉。
func TestParrotShoulderDisconnectCleanup(t *testing.T) {
	cfg := parrotShoulderTestConfig(t)
	instance, conn := joinServer(t, cfg, "Owner")
	player := findSession(t, instance, "Owner")
	processBarrier(t, conn)

	x, y, z, _, _ := player.playerPosition()
	parrot := instance.addMob(world.DimensionOverworld, mobParrot, x, y, z)
	if parrot == nil {
		t.Fatal("生成鹦鹉失败")
	}
	instance.entityMu.Lock()
	parrot.Tamed, parrot.Owner, parrot.Health = true, "Owner", 3
	instance.entityMu.Unlock()
	if !instance.tryMountParrot(player, parrotShoulderInteract(parrot.ID)) {
		t.Fatal("鹦鹉上肩失败")
	}
	instance.clearVehiclePassenger(player)
	if _, _, hasLeft, hasRight := shoulderParrotVariants(player); hasLeft || hasRight {
		t.Fatal("断线清理解除后肩槽未清空")
	}
	mobs := parrotShoulderMobs(instance)
	if len(mobs) != 1 {
		t.Fatalf("断线清理后鹦鹉数 = %d, want 1", len(mobs))
	}
	if !mobs[0].Tamed || mobs[0].Owner != "Owner" || mobs[0].Health != 3 {
		t.Fatalf("放回世界的鹦鹉状态 = %+v", mobs[0])
	}
	instance.clearVehiclePassenger(player)
	if mobs = parrotShoulderMobs(instance); len(mobs) != 1 {
		t.Fatalf("重复断线清理复制了鹦鹉：%d", len(mobs))
	}
}

// TestEncodeEntityMetadataOptionalIntWireFormat 校验 OptionalInt 元数据线上
// 编码：缺席 0，存在 value+1；类型 19，左右肩索引 19/20。
func TestEncodeEntityMetadataOptionalIntWireFormat(t *testing.T) {
	if protocol.EntityMetadataPlayerShoulderParrotLeftIndex != 19 ||
		protocol.EntityMetadataPlayerShoulderParrotRightIndex != 20 {
		t.Fatalf("肩部元数据索引 = %d/%d, want 19/20",
			protocol.EntityMetadataPlayerShoulderParrotLeftIndex,
			protocol.EntityMetadataPlayerShoulderParrotRightIndex)
	}
	present := int32(2)
	got := protocol.EncodeEntityMetadataOptionalInt(42, protocol.EntityMetadataPlayerShoulderParrotLeftIndex, &present)
	want := []byte{
		byte(protocol.PlayPacketIDEntityMetadata), 42,
		protocol.EntityMetadataPlayerShoulderParrotLeftIndex,
		byte(protocol.EntityMetadataOptionalIntType), 3, 0xFF,
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("OptionalInt present = % x, want % x", got, want)
	}
	got = protocol.EncodeEntityMetadataOptionalInt(42, protocol.EntityMetadataPlayerShoulderParrotRightIndex, nil)
	want = []byte{
		byte(protocol.PlayPacketIDEntityMetadata), 42,
		protocol.EntityMetadataPlayerShoulderParrotRightIndex,
		byte(protocol.EntityMetadataOptionalIntType), 0, 0xFF,
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("OptionalInt absent = % x, want % x", got, want)
	}
}
