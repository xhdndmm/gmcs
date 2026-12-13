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
	"gmcs/internal/world"
)

// 末影龙火球的龙息区域云（内部 dragon_breath.go：独立
// minecraft:area_effect_cloud 客户端实体 + 服务端伤害）。
// 原版数值按资料近似、未逐行比对 jar：
//   - 火球命中后在命中点生成半径 3、持续 600 tick 的效果云；
//   - 云内玩家每 20 tick 受到一次 2 点龙息伤害，云外与异维度玩家不受影响；
//   - 半径每 tick 线性收缩，600 tick 后云被移除；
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
	if cloud.remaining <= 0 || cloud.remaining > dragonBreathCloudDuration {
		t.Fatalf("龙息云剩余 tick = %d, want (0, %d]", cloud.remaining, dragonBreathCloudDuration)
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
		remaining: dragonBreathCloudDuration,
		nextTick:  1, ownerID: 9,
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

	instance.tickDragonBreath(players)
	if want := float32(maxPlayerHealth - dragonBreathDamage); inside.health != want {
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
	for i := 0; i < dragonBreathInterval; i++ {
		instance.tickDragonBreath(players)
	}
	if want := float32(maxPlayerHealth - 2*dragonBreathDamage); inside.health != want {
		t.Fatalf("两个周期后云内玩家生命 = %v, want %v", inside.health, want)
	}
}

// TestDragonBreathCloudShrinksAndExpires 验证半径线性收缩并在持续时间结束后
// 移除。
func TestDragonBreathCloudShrinksAndExpires(t *testing.T) {
	instance := &Server{}
	dragon := &dragonEntity{ID: 9, Dim: world.DimensionEnd, BreathClouds: []*dragonBreathCloud{{
		dim: world.DimensionEnd, x: 0, y: 70, z: 0,
		radius:    dragonBreathCloudRadius,
		remaining: dragonBreathCloudDuration,
		nextTick:  dragonBreathInterval, ownerID: 9,
	}}}
	instance.dragon = dragon

	half := dragonBreathCloudDuration / 2
	for i := 0; i < half; i++ {
		instance.tickDragonBreath(nil)
	}
	if len(dragon.BreathClouds) != 1 {
		t.Fatalf("半程后龙息云数量 = %d, want 1", len(dragon.BreathClouds))
	}
	if radius := dragon.BreathClouds[0].radius; math.Abs(radius-dragonBreathCloudRadius/2) > 0.05 {
		t.Fatalf("半程半径 = %v, want ≈ %v", radius, dragonBreathCloudRadius/2)
	}

	// 倒数第二 tick：仍在但已收缩到接近 0。
	for i := 0; i < dragonBreathCloudDuration-half-1; i++ {
		instance.tickDragonBreath(nil)
	}
	if len(dragon.BreathClouds) != 1 {
		t.Fatalf("第 %d tick 时龙息云已消失", dragonBreathCloudDuration-1)
	}
	if radius := dragon.BreathClouds[0].radius; radius > 0.05 {
		t.Fatalf("过期前半径 = %v, want 接近 0", radius)
	}
	instance.tickDragonBreath(nil)
	if len(dragon.BreathClouds) != 0 {
		t.Fatalf("第 %d tick 后龙息云仍存在: %d 片", dragonBreathCloudDuration, len(dragon.BreathClouds))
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
