//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"math"
	"testing"

	"gmcs/internal/protocol"
	"gmcs/internal/world"
)

// TestDragonCrystalsSpawnAndHeal 验证 10 颗水晶与治疗周期。
func TestDragonCrystalsSpawnAndHeal(t *testing.T) {
	instance := &Server{endCrystalTypeID: 42}
	crystals := instance.spawnDragonCrystalsLocked()
	if len(crystals) != dragonCrystalCount {
		t.Fatalf("水晶数量 = %d, want %d", len(crystals), dragonCrystalCount)
	}
	for i, crystal := range crystals {
		if crystal.Dead || crystal.Dim != world.DimensionEnd {
			t.Fatalf("水晶 %d 状态异常: %+v", i, crystal)
		}
		if d := math.Hypot(crystal.X, crystal.Z); d < dragonCrystalRadius-0.01 || d > dragonCrystalRadius+0.01 {
			t.Fatalf("水晶 %d 半径 = %v, want %v", i, d, dragonCrystalRadius)
		}
	}
	dragon := &dragonEntity{Dim: world.DimensionEnd, X: dragonCrystalRadius, Y: dragonCrystalHeight, Z: 0, Health: 100}
	instance.dragon = dragon
	instance.entityIDs.Store(100) // 保证新 ID 不与水晶冲突（测试不依赖具体值）
	for i := 0; i < dragonCrystalHealInterval; i++ {
		instance.tickDragonHealLocked(dragon)
	}
	if dragon.Health <= 100 {
		t.Fatalf("水晶未治疗龙：生命 = %v", dragon.Health)
	}
	// 超过最大值时封顶。
	dragon.Health = dragonMaxHealth - 1
	for i := 0; i < dragonCrystalHealInterval*20; i++ {
		instance.tickDragonHealLocked(dragon)
	}
	if dragon.Health != dragonMaxHealth {
		t.Fatalf("治疗封顶 = %v, want %v", dragon.Health, dragonMaxHealth)
	}
}

// TestDragonCrystalDestroyedByAttack 验证攻击水晶会移除并返回 handled。
func TestDragonCrystalDestroyedByAttack(t *testing.T) {
	instance := &Server{endCrystalTypeID: 42}
	crystals := instance.spawnDragonCrystalsLocked()
	crystal := crystals[0]
	var buf bytes.Buffer
	player := &session{writer: &buf, server: instance}
	player.joined.Store(true)
	player.pose.Store(&playerPose{dim: world.DimensionEnd, x: crystal.X, y: crystal.Y, z: crystal.Z})
	if !instance.tryAttackDragonCrystal(player, crystal.ID) {
		t.Fatal("水晶攻击未被处理")
	}
	if !crystal.Dead {
		t.Fatal("水晶未销毁")
	}
	if len(instance.dragonCrystals) != dragonCrystalCount-1 {
		t.Fatalf("剩余水晶 = %d, want %d", len(instance.dragonCrystals), dragonCrystalCount-1)
	}
}

// TestDragonBossBarIncludesDragon 验证龙血条进入统一快照。
func TestDragonBossBarIncludesDragon(t *testing.T) {
	instance := &Server{dragon: &dragonEntity{
		ID: 9, UUID: [16]byte{9}, Dim: world.DimensionEnd, Health: 100,
	}}
	var buf bytes.Buffer
	player := &session{writer: &buf, server: instance}
	player.joined.Store(true)
	player.pose.Store(&playerPose{dim: world.DimensionEnd})
	instance.syncBossBars([]*session{player})
	action, _ := decodeBossBarPacket(t, &buf)
	if action != protocol.BossBarActionAdd {
		t.Fatalf("龙血条 action = %d, want add", action)
	}
}

// TestDragonPerchAndBreath 验证 600 tick 后进入栖息并喷吐龙息。
func TestDragonPerchAndBreath(t *testing.T) {
	instance := &Server{dragonTypeID: 1, endCrystalTypeID: 42}
	player := &session{writer: &bytes.Buffer{}, server: instance, health: maxPlayerHealth, food: maxPlayerFood}
	player.joined.Store(true)
	player.pose.Store(&playerPose{dim: world.DimensionEnd, y: 70})
	instance.tickDragon([]*session{player}) // 首次生成
	instance.entityMu.Lock()
	dragon := instance.dragon
	instance.entityMu.Unlock()
	if dragon == nil {
		t.Fatal("龙未生成")
	}
	instance.entityMu.Lock()
	dragon.OrbitTicks = dragonPerchInterval - 1
	instance.entityMu.Unlock()
	instance.tickDragon([]*session{player})
	instance.entityMu.Lock()
	perch := dragon.PerchTicks
	instance.entityMu.Unlock()
	if perch != dragonPerchTicks {
		t.Fatalf("栖息 tick = %d, want %d", perch, dragonPerchTicks)
	}
	instance.entityMu.Lock()
	dragon.PerchTicks = 1
	dragon.BreathTicks = dragonBreathInterval - 1
	instance.entityMu.Unlock()
	instance.tickDragon([]*session{player})
	instance.entityMu.Lock()
	breath := dragon.BreathTicks
	instance.entityMu.Unlock()
	if breath != 0 {
		t.Fatalf("龙息计时 = %d, want 0（已喷发）", breath)
	}
}
