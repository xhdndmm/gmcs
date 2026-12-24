//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"math"
	"testing"
	"time"

	"gmcs/internal/config"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 末影龙火球的龙息区域云（内部 dragon_breath.go：独立
// minecraft:area_effect_cloud 客户端实体 + 服务端伤害）。
// 原版依据（1.21.11 den DragonFireball / cga AreaEffectCloud）：
//   - 火球命中不爆炸/不破坏方块，在命中点生成半径 3、duration 600、
//     waitTime 20 的效果云（总寿命 620 tick）；
//   - waitTime 后半径每 tick 按 (7-3)/600 扩张，最终达到 7；
//   - 云内玩家从 age=20 起每 20 tick 受到一次 6 点龙息伤害，云外与异维度不受影响；
//   - 只有末影龙火球会生成云：同样爆炸的恶魂大火球不会。

// TestDragonFireballHitCreatesBreathCloud 验证末影龙火球命中方块后，在命中点
// 生成一片龙息云并消耗掉火球跟踪项。
func TestDragonFireballHitCreatesBreathCloud(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "DragonBreath")
	if instance.dragonFireballTypeID == 0 || !instance.arrowsEnabled {
		t.Skip("dragon_fireball entity type missing")
	}
	end := instance.worldFor(world.DimensionEnd)
	t.Cleanup(func() { _ = end.Close() })
	// 在末地 (8, 68, 8) 铺一块石台并清空上方：火球竖直向下命中石台。
	for dx := -1; dx <= 1; dx++ {
		for dz := -1; dz <= 1; dz++ {
			end.SetBlock(8+dx, 68, 8+dz, world.StoneBlock)
			for dy := 1; dy <= 3; dy++ {
				end.SetBlock(8+dx, 68+dy, 8+dz, world.AirBlock)
			}
		}
	}
	dragon := &dragonEntity{
		ID: 9, UUID: [16]byte{9}, Dim: world.DimensionEnd,
		X: 8.5, Y: 71, Z: 8.5, Health: dragonMaxHealth,
	}
	instance.entityMu.Lock()
	instance.dragon = dragon
	instance.entityMu.Unlock()

	if arrow := instance.spawnDragonFireball(dragon.ID, 8.5, 71, 8.5, 8.5, 68, 8.5); arrow == nil {
		t.Fatal("龙火球没有生成")
	}
	cloudCount := func() int {
		instance.entityMu.Lock()
		defer instance.entityMu.Unlock()
		return len(dragon.BreathClouds)
	}
	if got := cloudCount(); got != 0 {
		t.Fatalf("刚生成的龙火球已有 %d 片龙息云, want 0", got)
	}
	instance.entityMu.Lock()
	tracked := len(dragon.Fireballs)
	instance.entityMu.Unlock()
	if tracked != 1 {
		t.Fatalf("龙火球跟踪项 = %d, want 1", tracked)
	}

	for i := 0; i < 40 && cloudCount() == 0; i++ {
		instance.tick()
	}
	instance.entityMu.Lock()
	clouds := append([]*dragonBreathCloud(nil), dragon.BreathClouds...)
	tracked = len(dragon.Fireballs)
	instance.entityMu.Unlock()
	if len(clouds) != 1 {
		t.Fatalf("命中后龙息云数量 = %d, want 1", len(clouds))
	}
	cloud := clouds[0]
	if cloud.dim != world.DimensionEnd {
		t.Fatalf("龙息云维度 = %v, want %v", cloud.dim, world.DimensionEnd)
	}
	if math.Abs(cloud.x-8.5) > 0.5 || math.Abs(cloud.z-8.5) > 0.5 || cloud.y < 68.5 || cloud.y > 71.5 {
		t.Fatalf("龙息云位置 = (%v,%v,%v), want 命中点附近 (8.5,~69,8.5)", cloud.x, cloud.y, cloud.z)
	}
	if cloud.radius <= 0 || cloud.radius > dragonBreathCloudRadius {
		t.Fatalf("龙息云半径 = %v, want (0, %v]", cloud.radius, dragonBreathCloudRadius)
	}
	if cloud.remaining <= 0 || cloud.remaining > dragonBreathCloudWaitTicks+dragonBreathCloudDuration {
		t.Fatalf("龙息云剩余 tick = %d, want (0, %d]", cloud.remaining, dragonBreathCloudWaitTicks+dragonBreathCloudDuration)
	}
	// 原版 DragonFireball.onHit 不破坏方块：石台必须仍在。
	if got := end.BlockAt(8, 68, 8); got != world.StoneBlock {
		t.Fatalf("龙火球命中后石台方块 = %d, want StoneBlock（龙火球不爆炸破坏方块）", got)
	}
	if tracked != 0 {
		t.Fatalf("命中后仍有 %d 个火球跟踪项, want 0", tracked)
	}
}

// TestDragonBreathCloudDamagesPlayersInside 验证云只对范围内、同维度的玩家
// 每 20 tick 结算一次龙息伤害。
func TestDragonBreathCloudDamagesPlayersInside(t *testing.T) {
	instance := &Server{}
	dragon := &dragonEntity{ID: 9, Dim: world.DimensionEnd, BreathClouds: []*dragonBreathCloud{{
		dim: world.DimensionEnd, x: 0, y: 70, z: 0,
		radius:    dragonBreathCloudRadius,
		remaining: dragonBreathCloudWaitTicks + dragonBreathCloudDuration,
		ownerID:   9,
	}}}
	instance.dragon = dragon
	newPlayer := func(dim world.Dimension, x, y, z float64) *session {
		player := &session{writer: &bytes.Buffer{}, server: instance, health: maxPlayerHealth, food: maxPlayerFood}
		player.joined.Store(true)
		player.pose.Store(&playerPose{dim: dim, x: x, y: y, z: z})
		return player
	}
	inside := newPlayer(world.DimensionEnd, 1, 70, 0)
	outside := newPlayer(world.DimensionEnd, 4, 70, 0)
	otherDim := newPlayer(world.DimensionOverworld, 0, 70, 0)
	players := []*session{inside, outside, otherDim}

	// waitTime 内不结算伤害。
	for i := 0; i < dragonBreathCloudWaitTicks-1; i++ {
		instance.tickDragonBreath(players)
	}
	if inside.health != maxPlayerHealth {
		t.Fatalf("waitTime 内云内玩家生命 = %v, want %v（waitTime 前不受伤）", inside.health, maxPlayerHealth)
	}
	instance.tickDragonBreath(players) // age=20：首次结算
	if want := float32(maxPlayerHealth - dragonBreathCloudDamage); inside.health != want {
		t.Fatalf("云内玩家生命 = %v, want %v", inside.health, want)
	}
	if outside.health != maxPlayerHealth {
		t.Fatalf("云外玩家生命 = %v, want %v（半径 %v 之外不应受伤）", outside.health, maxPlayerHealth, dragonBreathCloudRadius)
	}
	if otherDim.health != maxPlayerHealth {
		t.Fatalf("异维度玩家生命 = %v, want %v", otherDim.health, maxPlayerHealth)
	}

	// 下一次结算在 20 tick 后；清除受伤无敌帧后应再次掉血。
	inside.lastHurt = time.Time{}
	for i := 0; i < dragonBreathCloudReapplyTicks; i++ {
		instance.tickDragonBreath(players)
	}
	if want := float32(maxPlayerHealth - 2*dragonBreathCloudDamage); inside.health != want {
		t.Fatalf("两个周期后云内玩家生命 = %v, want %v", inside.health, want)
	}
}

// TestDragonBreathCloudExpandsAndExpires 验证原版 AreaEffectCloud 生命
// 周期：waitTime 内半径保持 3，之后线性扩张到 7；总寿命 620 tick 后移除。
func TestDragonBreathCloudExpandsAndExpires(t *testing.T) {
	instance := &Server{}
	dragon := &dragonEntity{ID: 9, Dim: world.DimensionEnd, BreathClouds: []*dragonBreathCloud{{
		dim: world.DimensionEnd, x: 0, y: 70, z: 0,
		radius:    dragonBreathCloudRadius,
		remaining: dragonBreathCloudWaitTicks + dragonBreathCloudDuration, ownerID: 9,
	}}}
	instance.dragon = dragon

	for i := 0; i < dragonBreathCloudWaitTicks-1; i++ {
		instance.tickDragonBreath(nil)
	}
	if len(dragon.BreathClouds) != 1 {
		t.Fatalf("waitTime 中龙息云数量 = %d, want 1", len(dragon.BreathClouds))
	}
	if radius := dragon.BreathClouds[0].radius; math.Abs(radius-dragonBreathCloudRadius) > 1e-9 {
		t.Fatalf("waitTime 内半径 = %v, want %v", radius, dragonBreathCloudRadius)
	}
	instance.tickDragonBreath(nil) // age=20：开始扩张
	if radius := dragon.BreathClouds[0].radius; radius <= dragonBreathCloudRadius {
		t.Fatalf("waitTime 后半径未开始扩张: %v", radius)
	}
	half := dragonBreathCloudDuration / 2
	for i := 0; i < half-1; i++ {
		instance.tickDragonBreath(nil)
	}
	wantHalf := dragonBreathCloudRadius + dragonBreathCloudRadiusPerTick*float64(half)
	if radius := dragon.BreathClouds[0].radius; math.Abs(radius-wantHalf) > 0.01 {
		t.Fatalf("半程半径 = %v, want ≈ %v", radius, wantHalf)
	}
	// 走到 age=619（wait+600-1）：仍在，半径接近 7；下一 tick 移除。
	for i := 0; i < dragonBreathCloudDuration-half; i++ {
		instance.tickDragonBreath(nil)
	}
	if len(dragon.BreathClouds) != 1 {
		t.Fatalf("第 %d tick 时龙息云已消失", dragonBreathCloudWaitTicks+dragonBreathCloudDuration-1)
	}
	if radius := dragon.BreathClouds[0].radius; radius < dragonBreathCloudMaxRadius-0.05 {
		t.Fatalf("过期前半径 = %v, want 接近 %v", radius, dragonBreathCloudMaxRadius)
	}
	instance.tickDragonBreath(nil)
	if len(dragon.BreathClouds) != 0 {
		t.Fatalf("第 %d tick 后龙息云仍存在: %d 片",
			dragonBreathCloudWaitTicks+dragonBreathCloudDuration, len(dragon.BreathClouds))
	}
}

// TestDragonBreathCloudWaitingMetadataTransition 验证独立区域云在等待阶段
// 结束时向附近玩家补发 DATA_WAITING=false，避免客户端停留在 waiting=true。
func TestDragonBreathCloudWaitingMetadataTransition(t *testing.T) {
	instance := &Server{}
	cloud := &dragonBreathCloud{
		ID: 88, UUID: [16]byte{88}, dim: world.DimensionEnd,
		x: 0, y: 70, z: 0, radius: 3, remaining: 30,
		configured: true, waitTicks: 3, reapplyTicks: 3,
		radiusPerTick: 0.01, spawnParticle: "minecraft:dragon_breath",
	}
	instance.areaEffectClouds = []*dragonBreathCloud{cloud}
	buffer := &bytes.Buffer{}
	player := &session{writer: buffer, server: instance, health: maxPlayerHealth, food: maxPlayerFood}
	player.joined.Store(true)
	player.pose.Store(&playerPose{dim: world.DimensionEnd, x: 0, y: 70, z: 0})
	players := []*session{player}
	for i := 0; i < 2; i++ {
		instance.tickDragonBreath(players)
	}
	buffer.Reset()
	instance.tickDragonBreath(players) // age == waitTicks：等待结束
	if cloud.age != 3 {
		t.Fatalf("cloud age = %d, want 3", cloud.age)
	}
	if !bytes.Contains(buffer.Bytes(), dragonBreathCloudWaitingPacket(cloud)) {
		t.Fatalf("等待结束时未广播 DATA_WAITING=false（缓冲 %d 字节）", buffer.Len())
	}
	if packet := dragonBreathCloudWaitingPacket(cloud); len(packet) == 0 || packet[len(packet)-2] != 0 {
		t.Fatalf("等待结束后 waiting 元数据值不是 false：%x", packet)
	}
}

// TestNonDragonFireballDoesNotCreateBreathCloud 是对照用例：同样命中并爆炸
// 的恶魂大火球不会生成龙息云（只有登记过的末影龙火球会）。
func TestNonDragonFireballDoesNotCreateBreathCloud(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "NoDragonBreath")
	if instance.largeFireballTypeID == 0 || !instance.arrowsEnabled {
		t.Skip("large_fireball entity type missing")
	}
	end := instance.worldFor(world.DimensionEnd)
	t.Cleanup(func() { _ = end.Close() })
	for dx := -1; dx <= 1; dx++ {
		for dz := -1; dz <= 1; dz++ {
			end.SetBlock(8+dx, 68, 8+dz, world.StoneBlock)
			for dy := 1; dy <= 3; dy++ {
				end.SetBlock(8+dx, 68+dy, 8+dz, world.AirBlock)
			}
		}
	}
	dragon := &dragonEntity{
		ID: 9, UUID: [16]byte{9}, Dim: world.DimensionEnd,
		X: 8.5, Y: 71, Z: 8.5, Health: dragonMaxHealth,
	}
	instance.entityMu.Lock()
	instance.dragon = dragon
	instance.entityMu.Unlock()

	projectile := instance.spawnProjectile(world.DimensionEnd,
		8.5, 71, 8.5, 0, -1, 0, 6, 0, 0, true, 0,
		instance.largeFireballTypeID, 0, "a fireball")
	if projectile == nil {
		t.Fatal("恶魂大火球没有生成")
	}
	instance.entityMu.Lock()
	projectile.Explode = true
	instance.entityMu.Unlock()
	for i := 0; i < 40; i++ {
		instance.tick()
	}
	// 火球确实命中并爆炸（石台被摧毁）。
	if got := end.BlockAt(8, 68, 8); got != world.AirBlock {
		t.Fatalf("大火球没有命中石台：方块状态 = %d", got)
	}
	instance.entityMu.Lock()
	clouds, tracked := len(dragon.BreathClouds), len(dragon.Fireballs)
	instance.entityMu.Unlock()
	if clouds != 0 || tracked != 0 {
		t.Fatalf("非龙火球生成了龙息云：云 %d 片、跟踪项 %d 个, want 0/0", clouds, tracked)
	}
}

// TestDragonBreathCloudMetadataLayout 校验下发给客户端的 area_effect_cloud
// 元数据布局（Set Entity Data）：
//   - 半径是索引 8、EntityDataSerializers.FLOAT（3）；
//   - waiting 是索引 9、Boolean（8）；
//   - DRAGON_BREATH 粒子是索引 10（1.21.11 的 AreaEffectCloud 在 Entity 基类
//     0–7 之后只有 8=半径、9=waiting、10=粒子，索引 11 越界会让客户端断线）、
//     serializer PARTICLE（16），负载为 minecraft:particle_type 注册表 ID 加
//     PowerParticleOption 的 power（float32，默认 1.0）。
func TestDragonBreathCloudMetadataLayout(t *testing.T) {
	particleID, ok := registry.StaticEntryID("minecraft:particle_type", "minecraft:dragon_breath")
	if !ok {
		t.Skip("dragon_breath particle missing")
	}
	if _, ok := registry.StaticEntryID("minecraft:entity_type", "minecraft:area_effect_cloud"); !ok {
		t.Skip("area_effect_cloud entity type missing")
	}
	cloud := &dragonBreathCloud{ID: 77, radius: 2.5}
	packets := dragonBreathCloudAddPackets(cloud)
	if len(packets) != 4 {
		t.Fatalf("Add Entity 批次 = %d 个包, want 4（Add Entity + 半径 + waiting + 粒子）", len(packets))
	}
	if !bytes.Equal(packets[1], dragonBreathCloudRadiusPacket(cloud)) ||
		!bytes.Equal(packets[2], dragonBreathCloudWaitingPacket(cloud)) ||
		!bytes.Equal(packets[3], dragonBreathCloudParticlePacket(cloud)) {
		t.Fatal("Add Entity 批次的顺序不是 Add Entity、半径、waiting、粒子元数据")
	}

	// varIntReader 返回从 packet 解码下一个 VarInt 并推进 offset 的闭包。
	varIntReader := func(packet []byte, offset *int) func(string) int32 {
		return func(field string) int32 {
			t.Helper()
			value, size, err := protocol.DecodeVarInt(packet[*offset:])
			if err != nil {
				t.Fatalf("%s VarInt 解码失败（偏移 %d）：%v", field, *offset, err)
			}
			*offset += size
			return value
		}
	}

	// 半径元数据：包 ID + 实体 ID + 索引 8 + FLOAT(3) + float32 + 结束符。
	radius := packets[1]
	offset := 0
	nextRadiusField := varIntReader(radius, &offset)
	if got := nextRadiusField("半径包 ID"); got != protocol.PlayPacketIDEntityMetadata {
		t.Fatalf("半径元数据包 ID = %#x, want %#x", got, protocol.PlayPacketIDEntityMetadata)
	}
	if got := nextRadiusField("半径实体 ID"); got != cloud.ID {
		t.Fatalf("半径元数据实体 ID = %d, want %d", got, cloud.ID)
	}
	if got := radius[offset]; got != 8 {
		t.Fatalf("半径元数据索引 = %d, want 8", got)
	}
	offset++
	if got := nextRadiusField("半径元数据类型"); got != 3 {
		t.Fatalf("半径元数据类型 = %d, want 3（FLOAT）", got)
	}
	radiusValue, next, err := protocol.DecodeFloat32(radius, offset)
	if err != nil {
		t.Fatalf("半径 float32 解码失败：%v", err)
	}
	offset = next
	if radiusValue != 2.5 {
		t.Fatalf("下发的半径 = %v, want 2.5", radiusValue)
	}
	if got := radius[offset]; got != 0xFF {
		t.Fatalf("半径元数据结束符 = %#x, want 0xFF", got)
	}
	offset++
	if offset != len(radius) {
		t.Fatalf("半径元数据包尾多出 %d 字节", len(radius)-offset)
	}

	// waiting 元数据：包 ID + 实体 ID + 索引 9 + BOOLEAN(8) + 1 字节 + 结束符。
	waiting := packets[2]
	offset = 0
	nextWaitingField := varIntReader(waiting, &offset)
	if got := nextWaitingField("waiting 包 ID"); got != protocol.PlayPacketIDEntityMetadata {
		t.Fatalf("waiting 元数据包 ID = %#x, want %#x", got, protocol.PlayPacketIDEntityMetadata)
	}
	if got := nextWaitingField("waiting 实体 ID"); got != cloud.ID {
		t.Fatalf("waiting 元数据实体 ID = %d, want %d", got, cloud.ID)
	}
	if got := waiting[offset]; got != 9 {
		t.Fatalf("waiting 元数据索引 = %d, want 9", got)
	}
	if got := dragonBreathCloudWaitingMetadataIndex; got != 9 {
		t.Fatalf("dragonBreathCloudWaitingMetadataIndex = %d, want 9", got)
	}
	offset++
	if got := nextWaitingField("waiting 元数据类型"); got != 8 {
		t.Fatalf("waiting 元数据类型 = %d, want 8（BOOLEAN）", got)
	}
	if waiting[offset] != 1 {
		t.Fatalf("初始 waiting 值 = %d, want 1", waiting[offset])
	}
	offset++
	if got := waiting[offset]; got != 0xFF {
		t.Fatalf("waiting 元数据结束符 = %#x, want 0xFF", got)
	}
	offset++
	if offset != len(waiting) {
		t.Fatalf("waiting 元数据包尾多出 %d 字节", len(waiting)-offset)
	}

	// 粒子元数据：包 ID + 实体 ID + 索引 10 + PARTICLE(16) + 粒子 ID + power + 结束符。
	particle := packets[3]
	offset = 0
	nextParticleField := varIntReader(particle, &offset)
	if got := nextParticleField("粒子包 ID"); got != protocol.PlayPacketIDEntityMetadata {
		t.Fatalf("粒子元数据包 ID = %#x, want %#x", got, protocol.PlayPacketIDEntityMetadata)
	}
	if got := nextParticleField("粒子实体 ID"); got != cloud.ID {
		t.Fatalf("粒子元数据实体 ID = %d, want %d", got, cloud.ID)
	}
	if got := particle[offset]; got != 10 {
		t.Fatalf("粒子元数据索引 = %d, want 10（索引 11 越界会让客户端断线）", got)
	}
	if got := dragonBreathCloudParticleMetadataIndex; got != 10 {
		t.Fatalf("dragonBreathCloudParticleMetadataIndex = %d, want 10", got)
	}
	offset++
	if got := nextParticleField("粒子元数据类型"); got != 16 {
		t.Fatalf("粒子元数据类型 = %d, want 16（PARTICLE）", got)
	}
	if got := nextParticleField("粒子注册表 ID"); got != particleID {
		t.Fatalf("粒子注册表 ID = %d, want %d（minecraft:dragon_breath）", got, particleID)
	}
	power, next, err := protocol.DecodeFloat32(particle, offset)
	if err != nil {
		t.Fatalf("PowerParticleOption power 解码失败：%v", err)
	}
	offset = next
	if power != float32(dragonBreathCloudParticlePower) {
		t.Fatalf("PowerParticleOption power = %v, want %v", power, float32(dragonBreathCloudParticlePower))
	}
	if got := particle[offset]; got != 0xFF {
		t.Fatalf("粒子元数据结束符 = %#x, want 0xFF", got)
	}
	offset++
	if offset != len(particle) {
		t.Fatalf("粒子元数据包尾多出 %d 字节", len(particle)-offset)
	}
}
