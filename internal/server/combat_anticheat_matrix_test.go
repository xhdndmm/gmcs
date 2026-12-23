//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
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

func combatMatrixFixture(t *testing.T, name string) (*Server, net.Conn, *session, int, int, int) {
	t.Helper()
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, name)
	player := findSession(t, instance, name)
	x, y, z, _, _ := player.playerPosition()
	baseX, baseY, baseZ := int(math.Floor(x)), int(math.Floor(y)), int(math.Floor(z))
	flattenTestArea(instance, baseX, baseY, baseZ, 10)
	player.setPlayerPosition(float64(baseX)+0.5, float64(baseY), float64(baseZ)+0.5, 0, 0)
	player.stateMu.Lock()
	player.health = maxPlayerHealth
	player.dead.Store(false)
	player.stateMu.Unlock()
	matrixSync(t, conn)
	return instance, conn, player, baseX, baseY, baseZ
}

func combatMatrixSpawnZombie(t *testing.T, instance *Server, baseX, baseY, baseZ, dx, dz int) *mob {
	t.Helper()
	m := instance.addMobSpawnConfigured(world.DimensionOverworld, mobZombie,
		float64(baseX+dx)+0.5, float64(baseY), float64(baseZ+dz)+0.5, 0, false,
		func(m *mob) {
			m.NoAI = true
			m.PersistenceRequired = true
			m.Health = 100
			m.PrevHealth = 100
			m.HurtCooldown = 0
		})
	if m == nil {
		t.Fatal("生成测试僵尸失败")
	}
	return m
}

func combatMobHealth(instance *Server, m *mob) float32 {
	instance.entityMu.Lock()
	defer instance.entityMu.Unlock()
	return m.Health
}

func combatSyncNoResync(t *testing.T, conn net.Conn) bool {
	t.Helper()
	value := time.Now().UnixNano()
	packet := protocol.AppendVarInt(nil, protocol.PlayServerboundPacketIDPingRequest)
	packet = protocol.AppendInt64(packet, value)
	if err := protocol.WritePacketWithCompression(conn, packet, compressionThreshold); err != nil {
		t.Fatal(err)
	}
	sawResync := false
	var resyncID int32
	expectPlayPacketObserved(t, conn, protocol.PlayPacketIDPongResponse, func(id int32, payload []byte) {
		if id != protocol.PlayPacketIDSynchronizePlayerPos || sawResync {
			return
		}
		_, offset, err := protocol.DecodeVarInt(payload)
		if err != nil {
			return
		}
		resyncID, _, err = protocol.DecodeVarInt(payload[offset:])
		if err == nil {
			sawResync = true
		}
	})
	if sawResync {
		combatSendConfirmTeleport(t, conn, resyncID)
	}
	return !sawResync
}

func combatExpectResyncID(t *testing.T, conn net.Conn) (int32, float64, float64, float64) {
	t.Helper()
	payload := expectPlayPacket(t, conn, protocol.PlayPacketIDSynchronizePlayerPos)
	_, offset, err := protocol.DecodeVarInt(payload)
	if err != nil {
		t.Fatal(err)
	}
	id, size, err := protocol.DecodeVarInt(payload[offset:])
	if err != nil {
		t.Fatal(err)
	}
	offset += size
	x, offset, err := protocol.DecodeFloat64(payload, offset)
	if err != nil {
		t.Fatal(err)
	}
	y, offset, err := protocol.DecodeFloat64(payload, offset)
	if err != nil {
		t.Fatal(err)
	}
	z, _, err := protocol.DecodeFloat64(payload, offset)
	if err != nil {
		t.Fatal(err)
	}
	return id, x, y, z
}

func combatSendConfirmTeleport(t *testing.T, conn net.Conn, id int32) {
	t.Helper()
	packet := protocol.AppendVarInt(nil, protocol.PlayServerboundPacketIDConfirmTeleportation)
	packet = protocol.AppendVarInt(packet, id)
	if err := protocol.WritePacketWithCompression(conn, packet, compressionThreshold); err != nil {
		t.Fatal(err)
	}
}

// TestCombatAntiCheatNetworkAttackMatrix 用真实 Interact(Attack) 网络包覆盖：
//   - 生存攻击距离边界（3 格内命中，3 格外丢弃）；
//   - 隔墙攻击被路径遮挡检查拒绝，拆墙后恢复命中；
//   - 挥空（不存在实体 ID）不改变任何实体状态与攻击蓄力；
//   - 受击无敌帧内重复攻击被忽略，冷却未满时为弱击；
//   - 攻速差异（剑 1.6 与斧 0.8 在相同蓄力 tick 下伤害不同）；
//   - 创造模式 5 格豁免/旁观模式完全不能攻击/切回生存恢复 3 格限制。
func TestCombatAntiCheatNetworkAttackMatrix(t *testing.T) {
	instance, conn, player, bx, by, bz := combatMatrixFixture(t, "CombatMatrix")
	defer conn.Close()
	sword, err := item.FromName("minecraft:diamond_sword", 1)
	if err != nil {
		t.Fatal(err)
	}
	player.inventory.Set(player.selectedHotbarSlot(), sword)

	// 1. 攻击距离：4 格外的僵尸不掉血；2.5 格内命中。
	far := combatMatrixSpawnZombie(t, instance, bx, by, bz, 4, 0)
	sendAttack(t, conn, far.ID)
	matrixSync(t, conn)
	if got := combatMobHealth(instance, far); got != 100 {
		t.Fatalf("3 格外攻击不应造成伤害：health=%v", got)
	}
	near := combatMatrixSpawnZombie(t, instance, bx, by, bz, 2, 0)
	player.hasAttacked.Store(false)
	sendAttack(t, conn, near.ID)
	matrixSync(t, conn)
	if got := combatMobHealth(instance, near); got >= 100 {
		t.Fatalf("3 格内攻击未造成伤害：health=%v", got)
	}

	// 2. 隔墙攻击：石墙挡住视线时忽略，拆墙后命中。
	wallZombie := combatMatrixSpawnZombie(t, instance, bx, by, bz, -2, 0)
	for dy := 0; dy <= 2; dy++ {
		instance.testWorld().SetBlock(bx-1, by+dy, bz, world.StoneBlock)
	}
	player.hasAttacked.Store(false)
	sendAttack(t, conn, wallZombie.ID)
	matrixSync(t, conn)
	if got := combatMobHealth(instance, wallZombie); got != 100 {
		t.Fatalf("隔墙攻击不应造成伤害：health=%v", got)
	}
	for dy := 0; dy <= 2; dy++ {
		instance.testWorld().SetBlock(bx-1, by+dy, bz, world.AirBlock)
	}
	player.hasAttacked.Store(false)
	sendAttack(t, conn, wallZombie.ID)
	matrixSync(t, conn)
	if got := combatMobHealth(instance, wallZombie); got >= 100 {
		t.Fatalf("拆墙后攻击未造成伤害：health=%v", got)
	}

	// 3. 挥空：攻击不存在实体 ID 不产生状态变化，也不消耗攻击蓄力。
	player.hasAttacked.Store(true)
	player.attackChargeTicks.Store(7)
	sendAttack(t, conn, 999999)
	matrixSync(t, conn)
	if got := player.attackChargeTicks.Load(); got != 7 {
		t.Fatalf("挥空改变了攻击蓄力：%d, want 7", got)
	}
	if !player.hasAttacked.Load() {
		t.Fatal("挥空不应清除已攻击标记")
	}

	// 4. 受击无敌帧与冷却：第一次满蓄力命中后，无敌帧内第二次攻击忽略；
	// 清理无敌帧后，仅 5 tick 蓄力的攻击伤害低于满蓄力。
	cooldownZombie := combatMatrixSpawnZombie(t, instance, bx, by, bz, 1, -1)
	player.hasAttacked.Store(false)
	before := combatMobHealth(instance, cooldownZombie)
	sendAttack(t, conn, cooldownZombie.ID)
	matrixSync(t, conn)
	fullDelta := before - combatMobHealth(instance, cooldownZombie)
	if fullDelta <= 0 {
		t.Fatalf("满蓄力伤害 = %v, want >0", fullDelta)
	}
	// 无敌帧内再次攻击：应被忽略（HP 不再变化）。
	sendAttack(t, conn, cooldownZombie.ID)
	matrixSync(t, conn)
	if got := combatMobHealth(instance, cooldownZombie); math.Abs(float64(got-(before-fullDelta))) > 1e-6 {
		t.Fatalf("受击无敌帧内重复攻击生效：health=%v, want %v", got, before-fullDelta)
	}
	instance.entityMu.Lock()
	cooldownZombie.HurtCooldown = 0
	instance.entityMu.Unlock()
	player.attackChargeTicks.Store(0)
	for i := 0; i < 5; i++ {
		instance.tickPlayerAttackCharge([]*session{player})
	}
	beforeWeak := combatMobHealth(instance, cooldownZombie)
	sendAttack(t, conn, cooldownZombie.ID)
	matrixSync(t, conn)
	weakDelta := beforeWeak - combatMobHealth(instance, cooldownZombie)
	if weakDelta <= 0 || weakDelta >= fullDelta {
		t.Fatalf("5 tick 弱击伤害 = %v, want 0 < dmg < 满蓄力 %v", weakDelta, fullDelta)
	}

	// 5. 攻速：相同 5 tick 蓄力下，剑(1.6)伤害高于斧(0.8)。
	axe, err := item.FromName("minecraft:wooden_axe", 1)
	if err != nil {
		t.Fatal(err)
	}
	swordTarget := combatMatrixSpawnZombie(t, instance, bx, by, bz, 2, 1)
	axeTarget := combatMatrixSpawnZombie(t, instance, bx, by, bz, 2, -1)
	player.inventory.Set(player.selectedHotbarSlot(), sword)
	player.hasAttacked.Store(true)
	player.attackChargeTicks.Store(5)
	sendAttack(t, conn, swordTarget.ID)
	matrixSync(t, conn)
	swordDelta := 100 - combatMobHealth(instance, swordTarget)
	player.inventory.Set(player.selectedHotbarSlot(), axe)
	player.hasAttacked.Store(true)
	player.attackChargeTicks.Store(5)
	sendAttack(t, conn, axeTarget.ID)
	matrixSync(t, conn)
	axeDelta := 100 - combatMobHealth(instance, axeTarget)
	if swordDelta <= 0 || axeDelta <= 0 || swordDelta <= axeDelta {
		t.Fatalf("攻速伤害 sword=%v axe=%v, want sword > axe > 0", swordDelta, axeDelta)
	}

	// 6. 创造 5 格豁免、旁观禁止攻击、生存恢复 3 格限制。
	creativeTarget := combatMatrixSpawnZombie(t, instance, bx, by, bz, 0, 4)
	player.setGameMode(uint8(config.GameModeCreative))
	player.hasAttacked.Store(false)
	sendAttack(t, conn, creativeTarget.ID)
	matrixSync(t, conn)
	if got := combatMobHealth(instance, creativeTarget); got >= 100 {
		t.Fatalf("创造模式 4.5 格攻击未生效：health=%v", got)
	}
	spectatorTarget := combatMatrixSpawnZombie(t, instance, bx, by, bz, 1, -4)
	player.setGameMode(uint8(config.GameModeSpectator))
	player.hasAttacked.Store(false)
	sendAttack(t, conn, spectatorTarget.ID)
	matrixSync(t, conn)
	if got := combatMobHealth(instance, spectatorTarget); got != 100 {
		t.Fatalf("旁观模式不应造成伤害：health=%v", got)
	}
	player.setGameMode(uint8(config.GameModeSurvival))
	player.hasAttacked.Store(false)
	beforeSurvival := combatMobHealth(instance, creativeTarget)
	sendAttack(t, conn, creativeTarget.ID)
	matrixSync(t, conn)
	if got := combatMobHealth(instance, creativeTarget); got != beforeSurvival {
		t.Fatalf("切回生存后 4 格攻击不应生效：health=%v, want %v", got, beforeSurvival)
	}
}

// TestCombatKnockbackNetworkSequence 验证服务端下发 Set Entity Motion 击退后，
// 客户端按固定击退弧回传的 Position 包被接受且不触发回拉。
func TestCombatKnockbackNetworkSequence(t *testing.T) {
	instance, conn, player, bx, by, bz := combatMatrixFixture(t, "KnockbackSeq")
	defer conn.Close()
	_ = instance
	x := float64(bx) + 0.5
	y := float64(by)
	z := float64(bz) + 0.5
	player.setPlayerPosition(x, y, z, 0, 0)
	instance.applyPlayerKnockback(player, 0, 1, 0.4)
	packet := expectPlayPacket(t, conn, protocol.PlayPacketIDEntityVelocity)
	if len(packet) == 0 {
		t.Fatal("未收到击退速度包")
	}
	// 固定 5 tick 客户端回包序列：沿 +Z 击退并受重力上升后落地。
	seq := []struct {
		dz, dy float64
		ground bool
	}{
		{0.4, 0.4, false},
		{0.72, 0.68, false},
		{0.94, 0.82, false},
		{1.06, 0.80, false},
		{1.06, 0.0, true},
	}
	for _, step := range seq {
		sendPlayerPosition(t, conn, x, y+step.dy, z+step.dz, step.ground)
	}
	if !combatSyncNoResync(t, conn) {
		t.Fatal("击退后的合法客户端位移序列被回拉")
	}
	px, py, pz, _, _ := player.playerPosition()
	if math.Abs(px-x) > 1e-6 || math.Abs(py-y) > 1e-6 || math.Abs(pz-(z+1.06)) > 1e-6 {
		t.Fatalf("击退后位置 = (%.3f,%.3f,%.3f), want (%.3f,%.3f,%.3f)",
			px, py, pz, x, y, z+1.06)
	}
}

// TestCombatUseItemReleaseRestoresMovement 验证拉弓/进食/盾牌格挡期间超速被拒，
// 发送 RELEASE_USE_ITEM 后下一包 3 格移动立即恢复可接受（使用状态已清理）。
func TestCombatUseItemReleaseRestoresMovement(t *testing.T) {
	cases := []struct {
		name  string
		item  string
		setup func(player *session)
	}{
		{name: "bow", item: "minecraft:bow"},
		{name: "eating", item: "minecraft:bread", setup: func(player *session) {
			player.stateMu.Lock()
			player.health = maxPlayerHealth - 4
			player.food = 10
			player.saturation = 0
			player.stateMu.Unlock()
		}},
		{name: "shield", item: "minecraft:shield"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			instance, conn, player, bx, by, bz := combatMatrixFixture(t, "UseRelease"+tc.name)
			defer conn.Close()
			x := float64(bx) + 0.5
			y := float64(by)
			z := float64(bz) + 0.5
			stack, err := item.FromName(tc.item, 1)
			if err != nil {
				t.Fatal(err)
			}
			player.inventory.Set(player.selectedHotbarSlot(), stack)
			if tc.setup != nil {
				tc.setup(player)
			}
			sendUseItem(t, conn)
			matrixSync(t, conn)
			// 使用物品期间 3 格单包超过 2 格上限，应被回拉。
			sendPlayerPosition(t, conn, x+3, y, z, true)
			resyncID, rx, ry, rz := combatExpectResyncID(t, conn)
			combatSendConfirmTeleport(t, conn, resyncID)
			if math.Abs(rx-x) > 1e-6 || math.Abs(ry-y) > 1e-6 || math.Abs(rz-z) > 1e-6 {
				t.Fatalf("使用物品期间超速未被回拉: (%.3f,%.3f,%.3f)", rx, ry, rz)
			}
			matrixSync(t, conn)
			sendMatrixReleaseUse(t, conn)
			matrixSync(t, conn)
			// 释放后的下一包 3 格移动应被接受。
			sendPlayerPosition(t, conn, x+3, y, z, true)
			if !combatSyncNoResync(t, conn) {
				t.Fatal("释放使用键后的下一包移动仍被拒绝")
			}
			px, _, pz, _, _ := player.playerPosition()
			if math.Abs(px-(x+3)) > 1e-6 || math.Abs(pz-z) > 1e-6 {
				t.Fatalf("释放后位置 = (%.3f,%.3f), want (%.3f,%.3f)", px, pz, x+3, z)
			}
			_ = instance
		})
	}
}

// TestMovementFloodTeleportConfirmAndSegmentedRise 覆盖移动包洪泛限流、服务器
// 传送确认 ID 与回拉后的分段上升作弊：回拉不清空 airRise，继续爬升仍被拒。
func TestMovementFloodTeleportConfirmAndSegmentedRise(t *testing.T) {
	_, conn, player, bx, by, bz := combatMatrixFixture(t, "FloodTeleport")
	defer conn.Close()
	x := float64(bx) + 0.5
	y := float64(by)
	z := float64(bz) + 0.5

	// 1. 传送确认：非法移动触发回拉，stale ID 不清除待确认，正确 ID 才确认。
	player.setPlayerPosition(x, y, z, 0, 0)
	player.lastMoveTime = time.Time{}
	sendPlayerPosition(t, conn, x+20, y, z, true)
	id, rx, ry, rz := combatExpectResyncID(t, conn)
	if math.Abs(rx-x) > 1e-6 || math.Abs(ry-y) > 1e-6 || math.Abs(rz-z) > 1e-6 {
		t.Fatalf("回拉位置 = (%.3f,%.3f,%.3f)", rx, ry, rz)
	}
	if !player.teleportAwaitingConfirmation() {
		t.Fatal("回拉后未记录待确认传送 ID")
	}
	combatSendConfirmTeleport(t, conn, id+7)
	matrixSync(t, conn)
	if !player.teleportAwaitingConfirmation() {
		t.Fatal("错误的传送确认 ID 清除了待确认状态")
	}
	combatSendConfirmTeleport(t, conn, id)
	matrixSync(t, conn)
	if player.teleportAwaitingConfirmation() {
		t.Fatal("正确传送确认 ID 未清除待确认状态")
	}

	// 2. 回拉后分段作弊：正常跳跃到弧顶后继续上升触发回拉；保留 airRise，
	// 回拉后的下一段 0.1 格上升仍必须被拒绝并回拉到同一位置。
	player.setPlayerPosition(x, y, z, 0, 0)
	player.lastMoveTime = time.Time{}
	player.airRise = 0
	player.airHoverTicks = 0
	apex := 0.0
	for _, dy := range []float64{0.42, 0.7532, 1.001336, 1.166109, 1.249187, 1.252223} {
		sendPlayerPosition(t, conn, x, y+dy, z, false)
		apex = dy
	}
	matrixSync(t, conn)
	sendPlayerPosition(t, conn, x, y+apex+0.3, z, false)
	id2, _, ry2, _ := combatExpectResyncID(t, conn)
	if math.Abs(ry2-(y+apex)) > 1e-6 {
		t.Fatalf("首次上升作弊回拉 Y = %v, want %v", ry2, y+apex)
	}
	combatSendConfirmTeleport(t, conn, id2)
	matrixSync(t, conn)
	sendPlayerPosition(t, conn, x, y+apex+0.1, z, false)
	id3, _, ry3, _ := combatExpectResyncID(t, conn)
	if math.Abs(ry3-(y+apex)) > 1e-6 {
		t.Fatalf("回拉后分段上升未被拒绝: 回拉 Y=%v, want %v（airRise 未重置）", ry3, y+apex)
	}
	combatSendConfirmTeleport(t, conn, id3)
	matrixSync(t, conn)

	// 3. 高频移动包：连续 600 个 0.1 格包远超 80 突发桶，超限静默丢弃，
	// 服务器位置只推进到限流允许的少量包，连接保持正常。
	player.setPlayerPosition(x, y, z, 0, 0)
	player.lastMoveTime = time.Time{}
	startX, _, _, _, _ := player.playerPosition()
	for i := 1; i <= 600; i++ {
		sendPlayerPosition(t, conn, startX+0.1*float64(i), y, z, true)
	}
	if !combatSyncNoResync(t, conn) {
		// 高频包可能因预算累计触发回拉，主动确认但连接必须仍可响应 Pong。
	}
	px, _, _, _, _ := player.playerPosition()
	advance := px - startX
	if advance <= 0 {
		t.Fatalf("高频移动包全部被丢弃，位置未推进: %.3f", advance)
	}
	if advance >= 30 {
		t.Fatalf("高频移动包未被限流：600 包推进 %.3f 格", advance)
	}
	// 释放令牌桶后仍可正常移动。
	time.Sleep(120 * time.Millisecond)
	player.setPlayerPosition(startX, y, z, 0, 0)
	player.lastMoveTime = time.Time{}
	if !combatSyncNoResync(t, conn) {
		t.Fatal("高频包后连接/移动同步异常")
	}
	sendPlayerPosition(t, conn, startX+0.2, y, z, true)
	if !combatSyncNoResync(t, conn) {
		t.Fatal("高频包限流后正常移动仍被拒绝")
	}
	if got, _, _, _, _ := player.playerPosition(); math.Abs(got-(startX+0.2)) > 1e-6 {
		t.Fatalf("限流后正常移动位置 = %.3f, want %.3f", got, startX+0.2)
	}
}

// TestPacketBudgetBurstRefill 用固定时间验证移动包令牌桶参数（80 突发、60/s）。
func TestPacketBudgetBurstRefill(t *testing.T) {
	var b packetBudget
	now := time.Unix(1000, 0)
	for i := 0; i < int(moveBurst); i++ {
		if !b.allow(now, moveRate, moveBurst) {
			t.Fatalf("突发桶第 %d 个包被拒绝", i+1)
		}
	}
	if b.allow(now, moveRate, moveBurst) {
		t.Fatal("超过突发容量 80 的移动包仍被接受")
	}
	// 经过 1 秒补充 60 个令牌。
	later := now.Add(time.Second)
	for i := 0; i < int(moveRate); i++ {
		if !b.allow(later, moveRate, moveBurst) {
			t.Fatalf("1 秒补充后第 %d 个包被拒绝", i+1)
		}
	}
	if b.allow(later, moveRate, moveBurst) {
		t.Fatal("补充的 60 个令牌用完后仍接受额外包")
	}
	// 交互/攻击包使用独立令牌桶：50/s 速率、100 突发容量。
	var action packetBudget
	for i := 0; i < int(actionBurst); i++ {
		if !action.allow(now, actionRate, actionBurst) {
			t.Fatalf("交互突发桶第 %d 个包被拒绝", i+1)
		}
	}
	if action.allow(now, actionRate, actionBurst) {
		t.Fatal("超过交互突发容量 100 的包仍被接受")
	}
	actionLater := now.Add(time.Second)
	for i := 0; i < int(actionRate); i++ {
		if !action.allow(actionLater, actionRate, actionBurst) {
			t.Fatalf("1 秒补充后交互第 %d 个包被拒绝", i+1)
		}
	}
	if action.allow(actionLater, actionRate, actionBurst) {
		t.Fatal("补充的 50 个交互令牌用完后仍接受额外包")
	}
}

// 保留 registry 在本文件测试筛选下的引用（供武器/物品名称兼容检查）。
var _ = registry.ItemIDs
