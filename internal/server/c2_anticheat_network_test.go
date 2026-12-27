//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"testing"
	"time"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// TestPvPOcclusionDimensionAndGameModeExemptions 验证 PvP 攻击的路径遮挡、
// 跨维度拒绝以及创造/旁观目标不可被攻击。
func TestPvPOcclusionDimensionAndGameModeExemptions(t *testing.T) {
	instance, conn, attacker, bx, by, bz := combatMatrixFixture(t, "PvPExempt")
	defer conn.Close()
	sword, err := item.FromName("minecraft:diamond_sword", 1)
	if err != nil {
		t.Fatal(err)
	}
	attacker.inventory.Set(attacker.selectedHotbarSlot(), sword)
	ax := float64(bx) + 0.5
	ay := float64(by)
	az := float64(bz) + 0.5
	attacker.setPlayerPosition(ax, ay, az, 0, 0)

	newVictim := func(name string, dx, dz float64) *session {
		v := newOfflineTestSession(t, instance, name, byte(len(name)+len("c2")), nil)
		v.entityID = instance.entityIDs.Add(1)
		v.setPlayerPosition(ax+dx, ay, az+dz, 0, 0)
		instance.playersSnap.Store(nil)
		return v
	}
	health := func(v *session) float32 {
		h, _, _ := v.healthStatus()
		return h
	}

	// 1. 路径遮挡：石墙挡住射线时 2.5 格目标不受伤；拆墙后命中。
	wallTarget := newVictim("PvPWall", 2.5, 0)
	for dy := 0; dy <= 2; dy++ {
		instance.testWorld().SetBlock(bx+1, by+dy, bz, world.StoneBlock)
	}
	attacker.hasAttacked.Store(false)
	sendAttack(t, conn, wallTarget.entityID)
	matrixSync(t, conn)
	if got := health(wallTarget); got != maxPlayerHealth {
		t.Fatalf("隔墙 PvP 攻击不应命中：health=%v", got)
	}
	for dy := 0; dy <= 2; dy++ {
		instance.testWorld().SetBlock(bx+1, by+dy, bz, world.AirBlock)
	}
	attacker.hasAttacked.Store(false)
	sendAttack(t, conn, wallTarget.entityID)
	matrixSync(t, conn)
	if got := health(wallTarget); got >= maxPlayerHealth {
		t.Fatalf("拆墙后 PvP 攻击未命中：health=%v", got)
	}

	// 2. 跨维度：目标在末地，主世界攻击忽略。
	otherDim := newVictim("PvPOtherDim", 2, 0)
	otherDim.setDimension(world.DimensionEnd)
	attacker.hasAttacked.Store(false)
	sendAttack(t, conn, otherDim.entityID)
	matrixSync(t, conn)
	if got := health(otherDim); got != maxPlayerHealth {
		t.Fatalf("跨维度 PvP 攻击不应命中：health=%v", got)
	}

	// 3. 创造/旁观目标免疫；切回生存后恢复可攻击。
	creativeTarget := newVictim("PvPCreative", 2, 0)
	creativeTarget.setGameMode(uint8(config.GameModeCreative))
	attacker.hasAttacked.Store(false)
	sendAttack(t, conn, creativeTarget.entityID)
	matrixSync(t, conn)
	if got := health(creativeTarget); got != maxPlayerHealth {
		t.Fatalf("创造模式目标不应受伤：health=%v", got)
	}
	spectatorTarget := newVictim("PvPSpectator", 2, 0)
	spectatorTarget.setGameMode(uint8(config.GameModeSpectator))
	attacker.hasAttacked.Store(false)
	sendAttack(t, conn, spectatorTarget.entityID)
	matrixSync(t, conn)
	if got := health(spectatorTarget); got != maxPlayerHealth {
		t.Fatalf("旁观模式目标不应受伤：health=%v", got)
	}
	creativeTarget.setGameMode(uint8(config.GameModeSurvival))
	attacker.hasAttacked.Store(false)
	sendAttack(t, conn, creativeTarget.entityID)
	matrixSync(t, conn)
	if got := health(creativeTarget); got >= maxPlayerHealth {
		t.Fatalf("切回生存后目标应可受伤：health=%v", got)
	}

	// 4. 旁观模式攻击者不能攻击任何目标，切回生存后可命中。
	spectatorAttacker := newVictim("PvPSpecAttacker", 2.5, 0)
	attacker.setGameMode(uint8(config.GameModeSpectator))
	attacker.hasAttacked.Store(false)
	sendAttack(t, conn, spectatorAttacker.entityID)
	matrixSync(t, conn)
	if got := health(spectatorAttacker); got != maxPlayerHealth {
		t.Fatalf("旁观模式攻击者不应命中：health=%v", got)
	}
	attacker.setGameMode(uint8(config.GameModeSurvival))
	attacker.hasAttacked.Store(false)
	sendAttack(t, conn, spectatorAttacker.entityID)
	matrixSync(t, conn)
	if got := health(spectatorAttacker); got >= maxPlayerHealth {
		t.Fatalf("切回生存后攻击未命中：health=%v", got)
	}
}

// TestTeleportConfirmOutOfOrderDuplicateAndBurst 验证传送确认 ID 乱序/重复、
// 待确认期间高速包组合被忽略且不产生新回拉。
func TestTeleportConfirmOutOfOrderDuplicateAndBurst(t *testing.T) {
	_, conn, player, bx, by, bz := combatMatrixFixture(t, "TeleportOrder")
	defer conn.Close()
	x := float64(bx) + 0.5
	y := float64(by)
	z := float64(bz) + 0.5
	player.setPlayerPosition(x, y, z, 0, 0)
	player.lastMoveTime = time.Time{}
	sendPlayerPosition(t, conn, x+20, y, z, true)
	id1, rx, ry, rz := combatExpectResyncID(t, conn)
	if math.Abs(rx-x) > 1e-6 || math.Abs(ry-y) > 1e-6 || math.Abs(rz-z) > 1e-6 {
		t.Fatalf("首次回拉位置 = (%.3f,%.3f,%.3f)", rx, ry, rz)
	}
	// 错误 ID 与重复旧 ID 均不能清除待确认状态。
	for _, stale := range []int32{id1 + 7, id1 - 1, 0} {
		combatSendConfirmTeleport(t, conn, stale)
		matrixSync(t, conn)
		if !player.teleportAwaitingConfirmation() {
			t.Fatalf("错误/旧 ID %d 清除了待确认状态", stale)
		}
	}
	combatSendConfirmTeleport(t, conn, id1)
	matrixSync(t, conn)
	if player.teleportAwaitingConfirmation() {
		t.Fatal("正确 ID 未清除待确认状态")
	}
	// 重复发送已确认 ID 不应产生副作用。
	combatSendConfirmTeleport(t, conn, id1)
	matrixSync(t, conn)
	if player.teleportAwaitingConfirmation() {
		t.Fatal("重复正确 ID 产生了新的待确认状态")
	}

	// 待确认期间混合高速位置/朝向/连续越界包都被忽略，不触发第二次回拉。
	player.lastMoveTime = time.Time{}
	sendPlayerPosition(t, conn, x+30, y, z, true)
	id2, _, _, _ := combatExpectResyncID(t, conn)
	if id2 == id1 {
		t.Fatalf("第二次回拉 ID 未递增: %d", id2)
	}
	player.setPlayerPosition(x, y, z, 0, 0)
	for i := 0; i < 12; i++ {
		// 交替发送高速移动与 rotation-only 包；均应被确认门忽略。
		sendPlayerPosition(t, conn, x+float64(i+1)*8, y+float64(i+1), z, true)
		rot := protocol.AppendVarInt(nil, protocol.PlayServerboundPacketIDPlayerRotation)
		rot = protocol.AppendFloat32(rot, 0)
		rot = protocol.AppendFloat32(rot, 45)
		rot = protocol.AppendBool(rot, true)
		if err := protocol.WritePacketWithCompression(conn, rot, compressionThreshold); err != nil {
			t.Fatal(err)
		}
	}
	if !combatSyncNoResync(t, conn) {
		t.Fatal("待确认期间高速包组合触发了额外回拉")
	}
	if px, py, pz, _, _ := player.playerPosition(); math.Abs(px-x) > 1e-6 || math.Abs(py-y) > 1e-6 || math.Abs(pz-z) > 1e-6 {
		t.Fatalf("待确认期间位置被修改: (%.3f,%.3f,%.3f), want (%.3f,%.3f,%.3f)", px, py, pz, x, y, z)
	}
	// 旧 ID 不清除新的待确认 ID；新 ID 才清除。
	combatSendConfirmTeleport(t, conn, id1)
	matrixSync(t, conn)
	if !player.teleportAwaitingConfirmation() {
		t.Fatal("旧 ID 清除了第二次待确认状态")
	}
	combatSendConfirmTeleport(t, conn, id2)
	matrixSync(t, conn)
	if player.teleportAwaitingConfirmation() {
		t.Fatal("新 ID 未清除第二次待确认状态")
	}
}

// TestActionPacketFloodRateLimit 通过真实 SetCreativeSlot 包洪泛验证网络级
// actionBudget 限流：超过 100 突发后多余包被丢弃，不会全部生效。
func TestActionPacketFloodRateLimit(t *testing.T) {
	instance, conn, player, _, _, _ := combatMatrixFixture(t, "ActionFlood")
	defer conn.Close()
	player.setGameMode(uint8(config.GameModeCreative))
	player.actionBudget = packetBudget{}
	player.actionBudget.last = time.Now()
	player.actionBudget.tokens = actionBurst
	stoneID, err := registry.ItemID("minecraft:stone")
	if err != nil {
		t.Fatal(err)
	}
	const total = 160
	for i := 1; i <= total; i++ {
		packet := protocol.AppendVarInt(nil, protocol.PlayServerboundPacketIDSetCreativeSlot)
		packet = protocol.AppendInt16(packet, 0)
		packet = protocol.AppendVarInt(packet, 1) // count
		packet = protocol.AppendVarInt(packet, stoneID)
		packet = protocol.AppendVarInt(packet, 0) // added components
		packet = protocol.AppendVarInt(packet, 0) // removed components
		_ = i
		if err := protocol.WritePacketWithCompression(conn, packet, compressionThreshold); err != nil {
			t.Fatal(err)
		}
	}
	// 发送超过突发桶的包后令牌桶应接近耗尽；后续命令仍可用（连接未断）。
	if !combatSyncNoResync(t, conn) {
		t.Fatal("交互洪泛后移动同步异常")
	}
	if player.actionBudget.tokens >= actionBurst/2 {
		t.Fatalf("交互包洪泛未被限流：剩余令牌 = %v", player.actionBudget.tokens)
	}
	_ = instance
}

// TestVehicleMultiPassengerAndRemoteControl 验证双人船第二乘客位置随
// Move Vehicle 同步、容量上限、非乘客/远程玩家不能操控载具、非法下车无效。
func TestVehicleMultiPassengerAndRemoteControl(t *testing.T) {
	instance, conn, rider, bx, by, bz := combatMatrixFixture(t, "BoatSeats")
	defer conn.Close()
	x := float64(bx) + 0.5
	y := float64(by)
	z := float64(bz) + 0.5
	rider.setPlayerPosition(x, y, z, 0, 0)
	boat := f26VehicleTestAdd(instance, "minecraft:oak_boat", vehicleBoat, x, y, z)
	if !instance.tryMountVehicle(rider, boat.ID) {
		t.Fatal("主乘客上船失败")
	}
	second := newOfflineTestSession(t, instance, "BoatSecond", 201, nil)
	second.setPlayerPosition(x+0.5, y, z, 0, 0)
	if !instance.tryMountVehicle(second, boat.ID) {
		t.Fatal("第二乘客上船失败")
	}
	third := newOfflineTestSession(t, instance, "BoatThird", 202, nil)
	third.setPlayerPosition(x, y, z, 0, 0)
	if instance.tryMountVehicle(third, boat.ID) {
		t.Fatal("普通船不应允许第三名乘客")
	}
	// 远程/未上船玩家不能通过 Move Vehicle 移动他人载具。
	remote := newOfflineTestSession(t, instance, "BoatRemote", 203, nil)
	remote.setPlayerPosition(x+12, y, z, 0, 0)
	if instance.tryMountVehicle(remote, boat.ID) {
		t.Fatal("超出距离的远程玩家不应能上船")
	}
	instance.handleMoveVehicle(remote, protocol.MoveVehicle{X: x + 5, Y: y, Z: z + 5})
	if boat.X != x || boat.Z != z {
		t.Fatalf("未上船玩家操控了载具: (%v,%v)", boat.X, boat.Z)
	}
	// 主乘客发送 Move Vehicle：船与双乘客座位同步（第二座位按 yaw 旋转偏移）。
	sendServerboundMoveVehicle(t, conn, x+1, y, z+1, 90, 0, true)
	matrixSync(t, conn)
	instance.entityMu.Lock()
	vx, vy, vz, yaw := boat.X, boat.Y, boat.Z, boat.Yaw
	instance.entityMu.Unlock()
	if math.Abs(vx-(x+1)) > 1e-6 || math.Abs(vz-(z+1)) > 1e-6 || yaw != 90 {
		t.Fatalf("船状态 = (%v,%v,%v yaw=%v)", vx, vy, vz, yaw)
	}
	sx, sy, sz, _, _ := second.playerPosition()
	ex, ey, ez := f26VehicleSeatPosition(boat, 1)
	if math.Abs(sx-ex) > 1e-6 || math.Abs(sy-ey) > 1e-6 || math.Abs(sz-ez) > 1e-6 {
		t.Fatalf("第二乘客座位 = (%.3f,%.3f,%.3f), want (%.3f,%.3f,%.3f)", sx, sy, sz, ex, ey, ez)
	}
	// 第二乘客不是主操控者，直接发送 Move Vehicle 被忽略。
	oldX, oldZ := boat.X, boat.Z
	instance.handleMoveVehicle(second, protocol.MoveVehicle{X: oldX + 2, Y: y, Z: oldZ + 2, Yaw: 0})
	if boat.X != oldX || boat.Z != oldZ {
		t.Fatalf("第二乘客操控了载具: (%v,%v)", boat.X, boat.Z)
	}
	// 未上船的第三方调用下车不会影响船上的乘客。
	instance.dismountVehicle(remote)
	if rider.mountedVehicle.Load() != boat.ID || second.mountedVehicle.Load() != boat.ID {
		t.Fatal("未上船玩家的下车操作影响了船上乘客")
	}
	// 主乘客下车后第二乘客留在船上并前移到座位 0（原版乘客列表顺序）。
	instance.dismountVehicle(rider)
	if second.mountedVehicle.Load() != boat.ID {
		t.Fatalf("主乘客离开后第二乘客应仍在载具: %d", second.mountedVehicle.Load())
	}
	instance.entityMu.Lock()
	frontSeat := boat.Passenger == second && boat.Passenger2 == nil
	instance.entityMu.Unlock()
	if !frontSeat {
		t.Fatal("主乘客离开后第二乘客未前移到主座位")
	}
	seatX, seatY, seatZ, _, _ := second.playerPosition()
	wantX, wantY, wantZ := f26VehicleSeatPosition(boat, 0)
	if math.Abs(seatX-wantX) > 1e-6 || math.Abs(seatY-wantY) > 1e-6 || math.Abs(seatZ-wantZ) > 1e-6 {
		t.Fatalf("第二乘客前移后位置 = (%.3f,%.3f,%.3f), want (%.3f,%.3f,%.3f)", seatX, seatY, seatZ, wantX, wantY, wantZ)
	}
}

// TestActionBudgetDropStillAcksBlockChanged 验证交互限流丢弃 UseItemOn 与
// PlayerAction（破坏）时仍会记录 BlockChangedAck 序号，确保客户端回滚本地预测、
// 不在高频点击/滚轮交互下留下大量幽灵方块，同时方块本体确实未被限流包修改。
func TestActionBudgetDropStillAcksBlockChanged(t *testing.T) {
	instance, conn, player, bx, by, bz := combatMatrixFixture(t, "GhostBlockAck")
	defer conn.Close()
	player.setGameMode(uint8(config.GameModeCreative))
	stoneID, err := registry.ItemID("minecraft:stone")
	if err != nil {
		t.Fatal(err)
	}
	player.inventory.Set(player.selectedHotbarSlot(), item.Stack{ItemID: stoneID, Count: 64})
	w := instance.worldFor(player.dimensionID())
	w.SetBlock(bx, by-1, bz, world.StoneBlock)
	w.SetBlock(bx, by, bz, world.AirBlock)

	// 耗尽 actionBudget，模拟滚轮连点/高频交互触发限流。
	player.actionBudget = packetBudget{tokens: 0, last: time.Now()}
	_ = player.takeBlockChangedAck()

	// 发送被限流的 UseItemOn（sequence=41）与 PlayerAction START_DESTROY（sequence=42）。
	usePkt := protocol.AppendVarInt(nil, protocol.PlayServerboundPacketIDUseItemOn)
	usePkt = protocol.AppendVarInt(usePkt, 0) // hand
	usePkt = protocol.AppendInt64(usePkt, protocol.PackPosition(bx, by-1, bz))
	usePkt = protocol.AppendVarInt(usePkt, 1) // top face
	usePkt = protocol.AppendFloat32(usePkt, 0.5)
	usePkt = protocol.AppendFloat32(usePkt, 1.0)
	usePkt = protocol.AppendFloat32(usePkt, 0.5)
	usePkt = protocol.AppendBool(usePkt, false)
	usePkt = protocol.AppendBool(usePkt, false)
	usePkt = protocol.AppendVarInt(usePkt, 41)
	if err := protocol.WritePacketWithCompression(conn, usePkt, compressionThreshold); err != nil {
		t.Fatal(err)
	}

	breakPkt := protocol.AppendVarInt(nil, protocol.PlayServerboundPacketIDPlayerAction)
	breakPkt = protocol.AppendVarInt(breakPkt, statusStartDestroy)
	breakPkt = protocol.AppendInt64(breakPkt, protocol.PackPosition(bx, by-1, bz))
	breakPkt = append(breakPkt, 1) // face
	breakPkt = protocol.AppendVarInt(breakPkt, 42)
	if err := protocol.WritePacketWithCompression(conn, breakPkt, compressionThreshold); err != nil {
		t.Fatal(err)
	}

	if !combatSyncNoResync(t, conn) {
		t.Fatal("限流交互后连接同步异常")
	}
	if got := w.BlockAtNoLoad(bx, by, bz); got != world.AirBlock {
		t.Fatalf("被限流的 UseItemOn 不应放置方块：got %d", got)
	}
	if got := w.BlockAtNoLoad(bx, by-1, bz); got != world.StoneBlock {
		t.Fatalf("被限流的 PlayerAction 不应破坏方块：got %d", got)
	}
	if ack := player.takeBlockChangedAck(); ack != 42 {
		t.Fatalf("限流丢弃交互包后 BlockChangedAck 序号 = %d，want 42", ack)
	}
}
