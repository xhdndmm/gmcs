//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"math"
	"testing"

	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// TestArmadilloMetadataPacketPayload 验证 1.21.11 Armadillo.DATA_STATE 的
// 元数据索引、序列化器 ID 与完整 Set Entity Data 负载。
func TestArmadilloMetadataPacketPayload(t *testing.T) {
	if protocol.EntityMetadataArmadilloStateIndex != 17 {
		t.Fatalf("Armadillo DATA_STATE 索引 = %d, want 17",
			protocol.EntityMetadataArmadilloStateIndex)
	}
	if protocol.EntityMetadataArmadilloStateType != 32 {
		t.Fatalf("Armadillo DATA_STATE 序列化器 = %d, want 32",
			protocol.EntityMetadataArmadilloStateType)
	}
	got := protocol.EncodeEntityMetadataArmadilloState(42, int32(armadilloScared))
	want := []byte{
		byte(protocol.PlayPacketIDEntityMetadata),
		42, // entity id
		17, // DATA_STATE index
		32, // ARMADILLO_STATE serializer
		2,  // scared
		0xFF,
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("Armadillo DATA_STATE 包 = %x, want %x", got, want)
	}
}

// TestArmadilloStateMetadataOnSpawnAndTracking 验证生成包构造与
// sendExistingEntities 跟踪补发都会带上当前 DATA_STATE。
func TestArmadilloStateMetadataOnSpawnAndTracking(t *testing.T) {
	instance := newHopperTestServer(t)
	groundY := hopperTestPad(t, instance, 8, 8, 6)
	armadillo := instance.addMob(world.DimensionOverworld, mobArmadillo,
		8.5, float64(groundY+1), 8.5)
	if armadillo == nil {
		t.Fatal("生成犰狳失败")
	}
	idlePacket := armadilloStateMetadata(armadillo.ID, armadilloIdle)
	if !armadilloContainsPacket(mobMetadataPackets(armadillo), idlePacket) {
		t.Fatal("生成元数据缺少 DATA_STATE=idle")
	}

	instance.entityMu.Lock()
	armadillo.ArmadilloState = armadilloScared
	armadillo.ArmadilloStateTicks = 0
	instance.entityMu.Unlock()
	trackedPacket := armadilloStateMetadata(armadillo.ID, armadilloScared)

	player := trialChamberTestPlayer(t, instance, 8.5, float64(groundY+1), 8.5)
	if err := instance.sendExistingEntities(player); err != nil {
		t.Fatalf("sendExistingEntities: %v", err)
	}
	buffer, ok := player.writer.(*bytes.Buffer)
	if !ok {
		t.Fatalf("测试会话写缓冲类型 = %T, want *bytes.Buffer", player.writer)
	}
	if !bytes.Contains(buffer.Bytes(), trackedPacket) {
		t.Fatalf("跟踪补发缺少 DATA_STATE=scared 包 %x", trackedPacket)
	}
}

// TestArmadilloRollPeekUnroll 验证威胁进入 rolling、rolling 后 scared、
// scared 期间 peek 事件、以及威胁消失后 unrolling → idle 的完整状态迁移；
// 状态不变时不得重复发送 DATA_STATE。
func TestArmadilloRollPeekUnroll(t *testing.T) {
	instance := newHopperTestServer(t)
	groundY := hopperTestPad(t, instance, 8, 8, 6)
	armadillo := instance.addMob(world.DimensionOverworld, mobArmadillo,
		8.5, float64(groundY+1), 8.5)
	if armadillo == nil {
		t.Fatal("生成犰狳失败")
	}
	instance.entityMu.Lock()
	armadillo.NoAI = true
	instance.entityMu.Unlock()
	player := trialChamberTestPlayer(t, instance, 10.5, float64(groundY+1), 8.5)

	tickArmadilloFrame(t, instance, player)
	if got := armadilloTestState(t, instance, armadillo.ID); got != armadilloIdle {
		t.Fatalf("普通行走玩家附近的状态 = %d, want idle", got)
	}
	if got := armadilloStatePacketCount(t, player, armadillo.ID, armadilloRolling); got != 0 {
		t.Fatalf("普通行走玩家触发了 rolling 元数据 %d 次", got)
	}

	player.setSprinting(true)
	rollingPackets, scaredPackets := 0, 0
	for i := 0; i < 20; i++ {
		tickArmadilloFrame(t, instance, player)
		rollingPackets += armadilloStatePacketCount(t, player, armadillo.ID, armadilloRolling)
		scaredPackets += armadilloStatePacketCount(t, player, armadillo.ID, armadilloScared)
	}
	if got := armadilloTestState(t, instance, armadillo.ID); got != armadilloScared {
		t.Fatalf("持续威胁后的状态 = %d, want scared", got)
	}
	if rollingPackets != 1 || scaredPackets != 1 {
		t.Fatalf("状态元数据包数 rolling=%d scared=%d, want 1/1（不能每 tick 重发）",
			rollingPackets, scaredPackets)
	}
	for i := 0; i < 5; i++ {
		tickArmadilloFrame(t, instance, player)
		rollingPackets += armadilloStatePacketCount(t, player, armadillo.ID, armadilloRolling)
		scaredPackets += armadilloStatePacketCount(t, player, armadillo.ID, armadilloScared)
	}
	if rollingPackets != 1 || scaredPackets != 1 {
		t.Fatalf("状态不变时重复发送元数据 rolling=%d scared=%d", rollingPackets, scaredPackets)
	}

	// 把 peek 倒计时压到 1，确定性地验证 scared 状态的实体事件 64。
	instance.entityMu.Lock()
	armadillo.ArmadilloPeekTicks = 1
	instance.entityMu.Unlock()
	tickArmadilloFrame(t, instance, player)
	if got := armadilloEventCount(t, player, armadillo.ID); got != 1 {
		t.Fatalf("peek 实体事件数 = %d, want 1", got)
	}
	tickArmadilloFrame(t, instance, player)
	if got := armadilloEventCount(t, player, armadillo.ID); got != 0 {
		t.Fatalf("peek 后下一 tick 重复发送实体事件 %d 次", got)
	}

	player.setSprinting(false)
	unrollingPackets, idlePackets := 0, 0
	for i := 0; i < 130; i++ {
		tickArmadilloFrame(t, instance, player)
		unrollingPackets += armadilloStatePacketCount(t, player, armadillo.ID, armadilloUnrolling)
		idlePackets += armadilloStatePacketCount(t, player, armadillo.ID, armadilloIdle)
		if armadilloTestState(t, instance, armadillo.ID) == armadilloIdle {
			break
		}
	}
	if got := armadilloTestState(t, instance, armadillo.ID); got != armadilloIdle {
		t.Fatalf("威胁消失后的状态 = %d, want idle", got)
	}
	if unrollingPackets != 1 || idlePackets != 1 {
		t.Fatalf("展开元数据包数 unrolling=%d idle=%d, want 1/1",
			unrollingPackets, idlePackets)
	}
}

// TestArmadilloRolledDamageReduction 验证蜷缩状态按原版 (amount-1)/2 减伤，
// 包括减到 0 时不进入受击结算。
func TestArmadilloRolledDamageReduction(t *testing.T) {
	instance := newHopperTestServer(t)
	groundY := hopperTestPad(t, instance, 8, 8, 4)
	armadillo := instance.addMob(world.DimensionOverworld, mobArmadillo,
		8.5, float64(groundY+1), 8.5)
	if armadillo == nil {
		t.Fatal("生成犰狳失败")
	}

	cases := []struct {
		state armadilloState
		want  float32
	}{
		{armadilloIdle, 7},
		{armadilloRolling, 10},
		{armadilloScared, 10},
		{armadilloUnrolling, 10},
	}
	for _, tc := range cases {
		instance.entityMu.Lock()
		armadillo.Health = 12
		armadillo.Dead = false
		armadillo.HurtCooldown = 0
		armadillo.ArmadilloState = tc.state
		var env mobEnvironment
		applied := instance.damageMob(armadillo, 5, instance.mobAttackDamageTypeID, &env)
		health := armadillo.Health
		instance.entityMu.Unlock()
		if !applied {
			t.Fatalf("状态 %d：5 点伤害未生效", tc.state)
		}
		if math.Abs(float64(health-tc.want)) > 1e-6 {
			t.Fatalf("状态 %d：5 点伤害后生命 = %v, want %v", tc.state, health, tc.want)
		}
	}

	instance.entityMu.Lock()
	armadillo.Health = 12
	armadillo.Dead = false
	armadillo.HurtCooldown = 0
	armadillo.ArmadilloState = armadilloRolling
	var env mobEnvironment
	applied := instance.damageMob(armadillo, 1, instance.mobAttackDamageTypeID, &env)
	health := armadillo.Health
	cooldown := armadillo.HurtCooldown
	instance.entityMu.Unlock()
	if applied {
		t.Fatal("蜷缩时 1 点伤害减到 0 后仍被结算")
	}
	if health != 12 || cooldown != 0 {
		t.Fatalf("减到 0 后生命 = %v, 无敌帧 = %d, want 12/0", health, cooldown)
	}
}

// TestArmadilloMobAttackRollsAndEnvironmentalDamageUnrolls 验证生物攻击会
// 让 idle 犰狳进入 rolling 并广播状态，而 panic_environmental_causes 伤害
// 会强制展开。
func TestArmadilloMobAttackRollsAndEnvironmentalDamageUnrolls(t *testing.T) {
	instance := newHopperTestServer(t)
	groundY := hopperTestPad(t, instance, 8, 8, 4)
	armadillo := instance.addMob(world.DimensionOverworld, mobArmadillo,
		8.5, float64(groundY+1), 8.5)
	if armadillo == nil {
		t.Fatal("生成犰狳失败")
	}
	source := &mob{
		ID: 9999, Kind: mobZombie, Dim: world.DimensionOverworld,
		X: armadillo.X + 1, Y: armadillo.Y, Z: armadillo.Z,
	}
	instance.entityMu.Lock()
	var env mobEnvironment
	applied := instance.damageMobFrom(source, armadillo, 5, instance.mobAttackDamageTypeID, &env)
	state := armadillo.ArmadilloState
	health := armadillo.Health
	rollingPacket := armadilloStateMetadata(armadillo.ID, armadilloRolling)
	instance.entityMu.Unlock()
	if !applied || health != 7 {
		t.Fatalf("生物攻击结算 = %v, 生命 = %v, want true/7", applied, health)
	}
	if state != armadilloRolling {
		t.Fatalf("生物攻击后状态 = %d, want rolling", state)
	}
	if !armadilloContainsPacket(env.packets, rollingPacket) {
		t.Fatal("生物攻击后缺少 rolling 元数据包")
	}

	if !registry.DamageTypeInTag("minecraft:panic_environmental_causes", instance.cactusDamageTypeID) {
		t.Fatalf("minecraft:cactus 不在 panic_environmental_causes 标签内")
	}
	instance.entityMu.Lock()
	armadillo.Health = 12
	armadillo.Dead = false
	armadillo.HurtCooldown = 0
	armadillo.ArmadilloState = armadilloScared
	var env2 mobEnvironment
	applied = instance.damageMob(armadillo, 5, instance.cactusDamageTypeID, &env2)
	state = armadillo.ArmadilloState
	health = armadillo.Health
	idlePacket := armadilloStateMetadata(armadillo.ID, armadilloIdle)
	instance.entityMu.Unlock()
	if !applied || health != 10 {
		t.Fatalf("仙人掌伤害结算 = %v, 生命 = %v, want true/10", applied, health)
	}
	if state != armadilloIdle {
		t.Fatalf("panic 环境伤害后状态 = %d, want idle", state)
	}
	if !armadilloContainsPacket(env2.packets, idlePacket) {
		t.Fatal("panic 环境伤害后缺少 idle 元数据包")
	}
}

// tickArmadilloFrame 清空测试会话写缓冲并推进一帧生物 Tick。
func tickArmadilloFrame(t *testing.T, instance *Server, player *session) {
	t.Helper()
	buffer, ok := player.writer.(*bytes.Buffer)
	if !ok {
		t.Fatalf("测试会话写缓冲类型 = %T, want *bytes.Buffer", player.writer)
	}
	buffer.Reset()
	instance.tickMobs([]*session{player})
}

// armadilloStatePacketCount 返回本帧写缓冲中指定状态元数据包的数量。
func armadilloStatePacketCount(t *testing.T, player *session, id int32, state armadilloState) int {
	t.Helper()
	buffer, ok := player.writer.(*bytes.Buffer)
	if !ok {
		t.Fatalf("测试会话写缓冲类型 = %T, want *bytes.Buffer", player.writer)
	}
	return bytes.Count(buffer.Bytes(), armadilloStateMetadata(id, state))
}

// armadilloEventCount 返回本帧写缓冲中犰狳 peek 实体事件的数量。
func armadilloEventCount(t *testing.T, player *session, id int32) int {
	t.Helper()
	buffer, ok := player.writer.(*bytes.Buffer)
	if !ok {
		t.Fatalf("测试会话写缓冲类型 = %T, want *bytes.Buffer", player.writer)
	}
	return bytes.Count(buffer.Bytes(), protocol.EncodeEntityEvent(id, protocol.EntityEventArmadilloPeek))
}

// armadilloTestState 读取指定犰狳的当前状态。
func armadilloTestState(t *testing.T, instance *Server, id int32) armadilloState {
	t.Helper()
	instance.entityMu.Lock()
	defer instance.entityMu.Unlock()
	m := instance.mobs[id]
	if m == nil {
		t.Fatalf("犰狳 %d 不存在", id)
	}
	return m.ArmadilloState
}

// armadilloContainsPacket 报告包列表中是否含指定包。
func armadilloContainsPacket(packets [][]byte, want []byte) bool {
	for _, packet := range packets {
		if bytes.Equal(packet, want) {
			return true
		}
	}
	return false
}
