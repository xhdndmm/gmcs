//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

// [#0000]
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

func TestPvPNetworkReachCooldownShieldAndAxeDisable(t *testing.T) {
	instance, conn, attacker, bx, by, bz := combatMatrixFixture(t, "PvPAttacker")
	defer conn.Close()
	sword, _ := item.FromName("minecraft:diamond_sword", 1)
	axe, _ := item.FromName("minecraft:diamond_axe", 1)
	shield, _ := item.FromName("minecraft:shield", 1)
	attacker.inventory.Set(attacker.selectedHotbarSlot(), sword)
	ax := float64(bx) + 0.5
	ay := float64(by)
	az := float64(bz) + 0.5
	attacker.setPlayerPosition(ax, ay, az, 0, 0)

	newVictim := func(name string, dx, dz float64, yaw float32) *session {
		v := newOfflineTestSession(t, instance, name, byte(len(name)+len("vit")), nil)
		// newOfflineTestSession 放到 0.5,100；显式移到测试场地。
		v.entityID = instance.entityIDs.Add(1)
		v.setPlayerPosition(ax+dx, ay, az+dz, yaw, 0)
		instance.playersSnap.Store(nil)
		return v
	}
	// PvP 距离边界：4 格外攻击不生效，2.5 格内生效。
	far := newVictim("PvPFar", 4, 0, 0)
	attacker.hasAttacked.Store(false)
	sendAttack(t, conn, far.entityID)
	matrixSync(t, conn)
	if h, _, _ := far.healthStatus(); h != maxPlayerHealth {
		t.Fatalf("PvP 4 格攻击不应命中：health=%v", h)
	}
	near := newVictim("PvPNear", 2.5, 0, 0)
	attacker.hasAttacked.Store(false)
	sendAttack(t, conn, near.entityID)
	matrixSync(t, conn)
	h1, _, _ := near.healthStatus()
	if h1 >= maxPlayerHealth {
		t.Fatalf("PvP 2.5 格攻击未命中：health=%v", h1)
	}
	// 受击无敌帧内第二次攻击不再扣血；清冷却并弱蓄力后伤害较低。
	sendAttack(t, conn, near.entityID)
	matrixSync(t, conn)
	h2, _, _ := near.healthStatus()
	if math.Abs(float64(h2-h1)) > 1e-6 {
		t.Fatalf("PvP 无敌帧内重复攻击生效: %v -> %v", h1, h2)
	}
	near.stateMu.Lock()
	near.lastHurt = time.Time{}
	near.stateMu.Unlock()
	attacker.attackChargeTicks.Store(2)
	attacker.hasAttacked.Store(true)
	sendAttack(t, conn, near.entityID)
	matrixSync(t, conn)
	h3, _, _ := near.healthStatus()
	if h3 >= h2 {
		t.Fatalf("PvP 冷却弱击未生效: %v -> %v", h2, h3)
	}
	fullDmg := maxPlayerHealth - h1
	weakDmg := h2 - h3
	if weakDmg <= 0 || weakDmg >= fullDmg {
		t.Fatalf("PvP 弱击伤害=%v 满蓄力=%v", weakDmg, fullDmg)
	}

	// 盾牌正面：普通攻击被格挡且伤害为 0；斧头正面命中禁用盾牌且不扣血。
	shielded := newVictim("PvPShield", 0, 2, 180) // 面向 -Z 攻击者
	shielded.inventory.Set(0, shield)
	shielded.blocking.Store(true)
	shielded.blockSlot.Store(0)
	shielded.blockItemID.Store(shield.ItemID)
	attacker.setPlayerPosition(ax, ay, az, 0, 0)
	attacker.hasAttacked.Store(false)
	sendAttack(t, conn, shielded.entityID)
	matrixSync(t, conn)
	if h, _, _ := shielded.healthStatus(); h != maxPlayerHealth {
		t.Fatalf("盾牌正面格挡失败：health=%v", h)
	}
	shielded.stateMu.Lock()
	shielded.lastHurt = time.Time{}
	shielded.stateMu.Unlock()
	shielded.blocking.Store(true)
	attacker.inventory.Set(attacker.selectedHotbarSlot(), axe)
	attacker.hasAttacked.Store(false)
	sendAttack(t, conn, shielded.entityID)
	matrixSync(t, conn)
	if shielded.blocking.Load() {
		t.Fatal("斧头正面命中未禁用盾牌")
	}
	if h, _, _ := shielded.healthStatus(); h != maxPlayerHealth {
		t.Fatalf("斧头命中正面盾牌仍扣血：health=%v", h)
	}
	// 背面：斧头既不格挡也不禁用盾牌，直接造成伤害。
	shielded2 := newVictim("PvPShieldBack", 0, 2, 0) // 面向 +Z，攻击者在 -Z 背后
	shielded2.inventory.Set(0, shield)
	shielded2.blocking.Store(true)
	shielded2.blockSlot.Store(0)
	shielded2.blockItemID.Store(shield.ItemID)
	attacker.inventory.Set(attacker.selectedHotbarSlot(), axe)
	attacker.hasAttacked.Store(false)
	sendAttack(t, conn, shielded2.entityID)
	matrixSync(t, conn)
	if h, _, _ := shielded2.healthStatus(); h >= maxPlayerHealth {
		t.Fatalf("背对攻击者时盾牌不应格挡：health=%v", h)
	}
	if !shielded2.blocking.Load() {
		t.Fatal("背面受击不应禁用盾牌")
	}
	_ = registry.ItemIDs
	_ = world.DimensionOverworld
	_ = protocol.PlayPacketIDSynchronizePlayerPos
}

func TestTeleportConfirmationIgnoresUnconfirmedMovement(t *testing.T) {
	_, conn, player, bx, by, bz := combatMatrixFixture(t, "ConfirmGate")
	defer conn.Close()
	x := float64(bx) + 0.5
	y := float64(by)
	z := float64(bz) + 0.5
	player.setPlayerPosition(x, y, z, 0, 0)
	player.lastMoveTime = time.Time{}
	// 越距触发回拉，进入等待确认状态。
	sendPlayerPosition(t, conn, x+20, y, z, true)
	id, rx, ry, rz := combatExpectResyncID(t, conn)
	if math.Abs(rx-x) > 1e-6 || math.Abs(ry-y) > 1e-6 || math.Abs(rz-z) > 1e-6 {
		t.Fatalf("回拉位置 = (%.3f,%.3f,%.3f)", rx, ry, rz)
	}
	if !player.teleportAwaitingConfirmation() {
		t.Fatal("回拉后未进入等待传送确认状态")
	}
	// 未确认前发送合法移动：必须被忽略，位置保持不变。
	sendPlayerPosition(t, conn, x+1, y, z, true)
	matrixSync(t, conn)
	if px, _, _, _, _ := player.playerPosition(); math.Abs(px-x) > 1e-6 {
		t.Fatalf("等待确认期间移动未被忽略：x=%.3f want %.3f", px, x)
	}
	// 确认后同一合法移动恢复接受。
	combatSendConfirmTeleport(t, conn, id)
	matrixSync(t, conn)
	sendPlayerPosition(t, conn, x+1, y, z, true)
	if !combatSyncNoResync(t, conn) {
		t.Fatal("确认传送后的合法移动被回拉")
	}
	if px, _, _, _, _ := player.playerPosition(); math.Abs(px-(x+1)) > 1e-6 {
		t.Fatalf("确认后移动位置 = %.3f, want %.3f", px, x+1)
	}
}

func TestVehicleSpeedAndPassengerCoordinateAntiCheat(t *testing.T) {
	instance, conn, player, bx, by, bz := combatMatrixFixture(t, "VehicleCheat")
	defer conn.Close()
	x := float64(bx) + 0.5
	y := float64(by)
	z := float64(bz) + 0.5
	player.setPlayerPosition(x, y, z, 0, 0)
	matrixSync(t, conn)
	boat := f26VehicleTestAdd(instance, "minecraft:oak_boat", vehicleBoat, x, y, z)
	if !instance.tryMountVehicle(player, boat.ID) {
		t.Fatal("上船失败")
	}
	matrixSync(t, conn)
	// 单包 20 格水平瞬移超过逐 tick 速度上限，拒绝并回拉。
	sendServerboundMoveVehicle(t, conn, x+20, y, z, 0, 0, true)
	resyncID, rx, _, _ := combatExpectResyncID(t, conn)
	if math.Abs(rx-x) > 1e-6 {
		t.Fatalf("高速载具位移未被回拉：x=%.3f want %.3f", rx, x)
	}
	instance.entityMu.Lock()
	boatX := boat.X
	instance.entityMu.Unlock()
	if math.Abs(boatX-x) > 1e-6 {
		t.Fatalf("高速载具包修改了船位置：%v want %v", boatX, x)
	}
	// 合法移动更新船与座位；骑乘期间普通玩家位置包不得修改乘客坐标。
	combatSendConfirmTeleport(t, conn, resyncID)
	sendServerboundMoveVehicle(t, conn, x+1, y, z+1, 90, 0, true)
	matrixSync(t, conn)
	instance.entityMu.Lock()
	boatX, boatZ := boat.X, boat.Z
	boatY := boat.Y
	instance.entityMu.Unlock()
	if math.Abs(boatX-(x+1)) > 1e-6 || math.Abs(boatZ-(z+1)) > 1e-6 {
		t.Fatalf("合法 Move Vehicle 未生效：(%v,%v)", boatX, boatZ)
	}
	seatX, seatY, seatZ, _, _ := player.playerPosition()
	if math.Abs(seatX-boatX) > 1e-6 || math.Abs(seatY-(boatY+vehicleSeatHeight)) > 1e-6 || math.Abs(seatZ-boatZ) > 1e-6 {
		t.Fatalf("骑手座位坐标 = (%v,%v,%v)", seatX, seatY, seatZ)
	}
	sendPlayerPosition(t, conn, seatX+10, seatY, seatZ, true)
	matrixSync(t, conn)
	px, py, pz, _, _ := player.playerPosition()
	if math.Abs(px-(boatX)) > 1e-6 || math.Abs(py-(boatY+vehicleSeatHeight)) > 1e-6 || math.Abs(pz-boatZ) > 1e-6 {
		t.Fatalf("骑乘期间普通位置包篡改乘客坐标: (%v,%v,%v)", px, py, pz)
	}
	_ = config.GameModeSurvival
}
