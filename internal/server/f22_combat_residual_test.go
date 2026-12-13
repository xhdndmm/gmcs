//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"math"
	"testing"
	"time"

	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// F22 战斗残差回归测试：
//
//   - 穿透附魔（pierce_level > 0）的箭矢无视盾牌；
//   - 盾牌格挡箭矢时不施加击退、插箭数与火矢/药水等附加效果；
//   - 激流弹射生成近似的 splash 粒子簇/拖尾；
//   - 服务端滑翔补算的撞墙伤害（minecraft:fly_into_wall）；
//   - 重锤下落攻击命中后的音效与粒子。
//
// 原版依据与近似说明见 combat_items.go / arrows.go / player_physics.go
// 中对应函数注释。

// f22CombatReadPackets 解码缓冲区中所有已写出的数据包（同时支持压缩帧与
// 低于压缩阈值的未压缩帧）；读到帧尾或损坏帧时返回已成功解析的包。
func f22CombatReadPackets(t *testing.T, buf *bytes.Buffer) [][]byte {
	t.Helper()
	var packets [][]byte
	for {
		packet, err := protocol.ReadPacketWithCompression(buf, compressionThreshold)
		if err != nil {
			return packets
		}
		packets = append(packets, packet)
	}
}

// f22CombatLevelParticle 是 Level Particles 包中测试关心的字段。
type f22CombatLevelParticle struct {
	particleID int32
	count      int32
	x, y, z    float64
}

// f22CombatDecodeLevelParticle 解析 Level Particles 包；非该类型时 ok=false。
func f22CombatDecodeLevelParticle(packet []byte) (f22CombatLevelParticle, bool) {
	id, offset, err := protocol.DecodeVarInt(packet)
	if err != nil || id != protocol.PlayPacketIDLevelParticles {
		return f22CombatLevelParticle{}, false
	}
	if len(packet) < offset+2 {
		return f22CombatLevelParticle{}, false
	}
	offset += 2 // force + always show
	var position [3]float64
	for i := range position {
		value, next, err := protocol.DecodeFloat64(packet, offset)
		if err != nil {
			return f22CombatLevelParticle{}, false
		}
		position[i] = value
		offset = next
	}
	for i := 0; i < 4; i++ { // distX/distY/distZ/maxSpeed
		_, next, err := protocol.DecodeFloat32(packet, offset)
		if err != nil {
			return f22CombatLevelParticle{}, false
		}
		offset = next
	}
	count, next, err := protocol.DecodeInt32(packet, offset)
	if err != nil {
		return f22CombatLevelParticle{}, false
	}
	offset = next
	particleID, _, err := protocol.DecodeVarInt(packet[offset:])
	if err != nil {
		return f22CombatLevelParticle{}, false
	}
	return f22CombatLevelParticle{
		particleID: particleID,
		count:      count,
		x:          position[0],
		y:          position[1],
		z:          position[2],
	}, true
}

// f22CombatDecodeSoundEffect 解析 Sound Effect 包并返回音效注册表 ID。
func f22CombatDecodeSoundEffect(packet []byte) (int32, bool) {
	id, offset, err := protocol.DecodeVarInt(packet)
	if err != nil || id != protocol.PlayPacketIDSoundEffect {
		return 0, false
	}
	soundID, _, err := protocol.DecodeVarInt(packet[offset:])
	if err != nil {
		return 0, false
	}
	return soundID - 1, true
}

// f22CombatNewShieldTarget 返回一名面向 +Z（yaw 0）、正处于盾牌格挡状态的
// 离线玩家，并返回其输出缓冲区（用于断言广播包）。
func f22CombatNewShieldTarget(t *testing.T, instance *Server, name string, uuidByte byte) (*session, *bytes.Buffer) {
	t.Helper()
	var buf bytes.Buffer
	player := newOfflineTestSession(t, instance, name, uuidByte, &buf)
	player.setPlayerPosition(0.5, 100, 0.5, 0, 0)
	shieldID := mustItemID(t, "minecraft:shield")
	player.inventory.Set(0, item.Stack{ItemID: shieldID, Count: 1})
	player.blocking.Store(true)
	player.blockSlot.Store(0)
	player.blockItemID.Store(shieldID)
	return player, &buf
}

// f22CombatFrontArrowHit 构造一支从玩家正前方（+Z）射来的箭矢命中。
func f22CombatFrontArrowHit(player *session, damage float32) arrowHit {
	px, py, pz, _, _ := player.playerPosition()
	return arrowHit{
		player: player,
		damage: damage,
		srcX:   px,
		srcY:   py + player.eyeHeight(),
		srcZ:   pz + 1,
		velX:   0,
		velZ:   1,
	}
}

// TestF22CombatPiercingArrowIgnoresShield 验证穿透（pierce_level > 0）箭矢
// 无视盾牌：格挡中的玩家仍然掉血，且盾牌耐久不变。
// 原版依据：LivingEntity.hurt 的投射物格挡分支只在箭矢 getPierceLevel()==0
// 时把伤害交给盾牌，pierce_level > 0 的箭矢直接穿透。
func TestF22CombatPiercingArrowIgnoresShield(t *testing.T) {
	instance := newHopperTestServer(t)
	target, _ := f22CombatNewShieldTarget(t, instance, "F22PierceShield", 41)

	hit := f22CombatFrontArrowHit(target, 6)
	hit.pierce = 1
	instance.applyArrowPlayerHit(hit)

	if health, _, _ := target.healthStatus(); health != maxPlayerHealth-6 {
		t.Fatalf("穿透箭命中后生命 = %v, want %v", health, float32(maxPlayerHealth-6))
	}
	if got := target.inventory.Get(0).Damage; got != 0 {
		t.Fatalf("穿透箭不应损耗盾牌耐久：%d", got)
	}
}

// TestF22CombatShieldedArrowSkipsHitEffects 验证盾牌格挡箭矢时只扣盾牌耐久：
// 不施加击退、插箭数、火矢、中毒与光灵效果。
// 原版依据：格挡时 LivingEntity.hurt 返回 false，AbstractArrow 的
// doKnockback 与命中附加效果分支都不会执行。
func TestF22CombatShieldedArrowSkipsHitEffects(t *testing.T) {
	instance := newHopperTestServer(t)
	target, buf := f22CombatNewShieldTarget(t, instance, "F22ShieldedArrow", 42)

	hit := f22CombatFrontArrowHit(target, 6)
	hit.flame = true
	hit.knockback = 2
	hit.poisonTicks = 100
	hit.spectral = true
	instance.applyArrowPlayerHit(hit)

	if health, _, _ := target.healthStatus(); health != maxPlayerHealth {
		t.Fatalf("格挡后生命 = %v, want %v", health, float32(maxPlayerHealth))
	}
	if got := target.inventory.Get(0).Damage; got != 7 {
		t.Fatalf("盾牌耐久损耗 = %d, want 7（1+floor(6)）", got)
	}
	if got := target.arrowCount.Load(); got != 0 {
		t.Fatalf("格挡后的箭矢不应增加插箭数：%d", got)
	}
	if got := target.fireTicks.Load(); got != 0 {
		t.Fatalf("格挡后的火矢不应点火：fireTicks=%d", got)
	}
	if target.hasEffect(registry.MobEffectPoison) {
		t.Fatal("格挡后的毒箭不应施加中毒")
	}
	if target.hasEffect(registry.MobEffectGlowing) {
		t.Fatal("格挡后的光灵箭不应施发光")
	}
	for _, packet := range f22CombatReadPackets(t, buf) {
		id, _, err := protocol.DecodeVarInt(packet)
		if err == nil && id == protocol.PlayPacketIDEntityVelocity {
			t.Fatal("格挡后的箭矢不应施加击退（Set Entity Motion）")
		}
	}
}

// TestF22CombatRiptideSplashParticles 验证激流弹射会广播 minecraft:splash
// 粒子（首个采样点位于玩家眼睛处）。原版旋转攻击期间每 tick 在玩家周围
// 生成 SPLASH 粒子；gmcs 用弹射瞬间的粒子簇与拖尾近似。
func TestF22CombatRiptideSplashParticles(t *testing.T) {
	instance := newHopperTestServer(t)
	floor := hopperTestPad(t, instance, 40, 40, 24)
	feet := float64(floor + 1)
	var buf bytes.Buffer
	player := newOfflineTestSession(t, instance, "F22RiptideParticles", 61, &buf)
	player.setPlayerPosition(40.5, feet, 40.5, 0, 0)
	instance.testWorld().SetBlock(40, floor+1, 40, world.WaterBlock)
	trident := testStack(t, "minecraft:trident", 1).WithEnchantment(enchants().riptide, 1)
	slot := player.selectedHotbarSlot()
	player.inventory.Set(slot, trident)
	player.tridentSlot = slot
	player.tridentItemID = trident.ItemID
	player.tridentStart = time.Now().Add(-2 * time.Second)

	instance.firePlayerTrident(player)

	splashID, ok := registry.StaticEntryID("minecraft:particle_type", "minecraft:splash")
	if !ok {
		t.Fatal("缺少 minecraft:splash 粒子类型")
	}
	var splashes []f22CombatLevelParticle
	for _, packet := range f22CombatReadPackets(t, &buf) {
		particle, ok := f22CombatDecodeLevelParticle(packet)
		if ok && particle.particleID == splashID {
			splashes = append(splashes, particle)
		}
	}
	if len(splashes) == 0 {
		t.Fatal("激流弹射未广播 minecraft:splash 粒子")
	}
	if splashes[0].count <= 0 {
		t.Fatalf("激流 splash 粒子数量 = %d, want > 0", splashes[0].count)
	}
	if math.Abs(splashes[0].x-40.5) > 1e-6 || math.Abs(splashes[0].z-40.5) > 1e-6 {
		t.Fatalf("首个激流粒子坐标 = (%v,%v), want 玩家位置 (40.5,40.5)", splashes[0].x, splashes[0].z)
	}
}

// TestF22CombatElytraWallCrashDamage 验证服务端滑翔补算撞墙时按“碰撞前
// 水平速度 - 碰撞后水平速度”结算 minecraft:fly_into_wall 伤害，低速撞墙不受伤。
// 原版依据：LivingEntity.handleFallFlyingCollisions，水平碰撞时
// damage = (旧水平速度 - 新水平速度)×10 - 3（>0 才结算）。
func TestF22CombatElytraWallCrashDamage(t *testing.T) {
	instance := newHopperTestServer(t)
	floor := hopperTestPad(t, instance, 60, 60, 8)
	gameWorld := instance.testWorld()
	feet := float64(floor + 1)
	// 玩家朝 +Z 滑翔，前方 z=61 放一整列墙。
	for y := floor + 1; y <= floor+4; y++ {
		gameWorld.SetBlock(60, y, 61, world.StoneBlock)
	}
	newGlider := func(name string, uuidByte byte, pitch float32, forward float64) *session {
		player := newOfflineTestSession(t, instance, name, uuidByte, nil)
		player.setPlayerPosition(60.5, feet, 60.5, 0, pitch)
		player.elytraGliding.Store(true)
		player.horizontalVelocityZ = forward
		return player
	}

	// 高速俯冲撞墙：期望水平速度（滑翔模型一步迭代结果）被墙截断，损失速度
	// 决定伤害。墙在 z=61，滑翔姿态碰撞盒 MaxZ=60.8，因此实际只能前进 0.2。
	const wallGap = 0.2
	const forward = 1.5
	crasher := newGlider("F22ElytraCrasher", 62, 45, forward)
	intended := elytraFallFlyingStep(elytraVelocity{z: forward}, 0, 45, playerGravity)
	instance.tickElytraGlide(crasher, gameWorld, 60.5, feet, 60.5, 0, 45)
	lost := math.Hypot(intended.x, intended.z) - wallGap
	wantHealth := float32(maxPlayerHealth) - float32(lost*10-3)
	health, _, _ := crasher.healthStatus()
	if math.Abs(float64(health-wantHealth)) > 1e-4 {
		t.Fatalf("撞墙后生命 = %v, want %v（损失速度 %v）", health, wantHealth, lost)
	}

	// 低速滑翔撞墙：期望位移不足墙距，不会被截断，因此没有损失速度不受伤。
	level := newGlider("F22ElytraLevel", 63, 0, 0.05)
	instance.tickElytraGlide(level, gameWorld, 60.5, feet, 60.5, 0, 0)
	if health, _, _ := level.healthStatus(); health != maxPlayerHealth {
		t.Fatalf("低速滑翔撞墙不应受伤：生命 = %v, want %v", health, float32(maxPlayerHealth))
	}
}

// TestF22CombatMaceSmashEffects 验证重锤下落攻击命中后广播音效与粒子：
// 落距大于 5 格使用 heavy 音效与 explosion_emitter 粒子，落距不足 1.5 格
// 时只更新下落起点、不广播效果。
// 原版依据：MaceItem 在下落攻击命中后播放下落/落地音效并生成命中特效；
// 具体粒子类型与空中目标音效为近似（见 combat_items.go）。
func TestF22CombatMaceSmashEffects(t *testing.T) {
	if got := maceSmashSoundName(maceSmashHeavyFall + 0.01); got != "minecraft:item.mace.smash_ground_heavy" {
		t.Fatalf("重落距音效 = %q, want heavy", got)
	}
	if got := maceSmashSoundName(maceSmashMinFall + 0.5); got != "minecraft:item.mace.smash_ground" {
		t.Fatalf("普通落距音效 = %q, want smash_ground", got)
	}

	instance := newHopperTestServer(t)
	var buf bytes.Buffer
	player := newOfflineTestSession(t, instance, "F22MaceEffects", 71, &buf)
	player.setPlayerPosition(0.5, 100, 0.5, 0, 0)
	player.fallStartY = 106

	player.resetFallForSmash(100)
	if player.fallStartY != 100 {
		t.Fatalf("下落起点 = %v, want 100", player.fallStartY)
	}

	heavyParticleID, ok := registry.StaticEntryID("minecraft:particle_type", "minecraft:explosion_emitter")
	if !ok {
		t.Fatal("缺少 minecraft:explosion_emitter 粒子类型")
	}
	heavySoundID, ok := registry.StaticEntryID("minecraft:sound_event", "minecraft:item.mace.smash_ground_heavy")
	if !ok {
		t.Fatal("缺少 minecraft:item.mace.smash_ground_heavy 音效")
	}
	var particleOK, soundOK bool
	for _, packet := range f22CombatReadPackets(t, &buf) {
		if particle, ok := f22CombatDecodeLevelParticle(packet); ok && particle.particleID == heavyParticleID {
			particleOK = true
		}
		if id, ok := f22CombatDecodeSoundEffect(packet); ok && id == heavySoundID {
			soundOK = true
		}
	}
	if !particleOK {
		t.Fatal("下落攻击未广播 heavy 粒子")
	}
	if !soundOK {
		t.Fatal("下落攻击未广播 heavy 音效")
	}

	// 落距不足 1.5 格：只更新下落起点，不广播音效/粒子。
	var quiet bytes.Buffer
	other := newOfflineTestSession(t, instance, "F22MaceQuiet", 72, &quiet)
	other.setPlayerPosition(0.5, 100, 0.5, 0, 0)
	other.fallStartY = 101
	other.resetFallForSmash(100)
	if packets := f22CombatReadPackets(t, &quiet); len(packets) != 0 {
		t.Fatalf("落距不足 1.5 格时广播了 %d 个包，want 0", len(packets))
	}
}
