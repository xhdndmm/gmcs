//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// TestPotionEffectsApplyToMob 验证药箭/药水可以给生物施加持续效果，
// 并且中毒会按周期扣血。
func TestPotionEffectsApplyToMob(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "MobEffect")
	x, y, z := instance.spawnPositionFor(world.DimensionOverworld)
	m := instance.addMob(world.DimensionOverworld, mobZombie, x+2, y, z)
	if m == nil {
		t.Fatal("生物生成失败")
	}
	env := mobEnvironment{dim: m.Dim, kind: m.Kind, x: m.X, z: m.Z}
	instance.entityMu.Lock()
	instance.applyPotionToMobLocked(m, registry.PotionPoison+1, &env)
	effect := m.Effects[registry.MobEffectPoison]
	instance.entityMu.Unlock()
	if !effect.active || effect.duration <= 0 {
		t.Fatalf("中毒效果未施加：%+v", effect)
	}

	instance.entityMu.Lock()
	startHealth := m.Health
	for i := 0; i < effectPoisonInterval+1; i++ {
		_, _ = instance.tickMobEffects(m)
	}
	gotHealth := m.Health
	instance.entityMu.Unlock()
	if gotHealth >= startHealth {
		t.Fatalf("中毒未扣血：start=%v now=%v", startHealth, gotHealth)
	}
}

func TestPotionEffectsSendMobEffectPackets(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "MobEffectPacket")
	x, y, z := instance.spawnPositionFor(world.DimensionOverworld)
	m := instance.addMob(world.DimensionOverworld, mobZombie, x+2, y, z)
	if m == nil {
		t.Fatal("生物生成失败")
	}
	env := mobEnvironment{dim: m.Dim, kind: m.Kind, x: m.X, z: m.Z}
	instance.entityMu.Lock()
	instance.applyPotionToMobLocked(m, registry.PotionPoison+1, &env)
	instance.entityMu.Unlock()
	if len(env.packets) == 0 {
		t.Fatal("施加生物效果后没有生成 Update Mob Effect 包")
	}
}

func TestMobMovementMultiplier(t *testing.T) {
	m := &mob{}
	if got := mobMovementMultiplier(m); got != 1 {
		t.Fatalf("无效果速度倍率 = %v, want 1", got)
	}
	m.Effects[registry.MobEffectSpeed] = mobEffectInstance{active: true, amplifier: 1}
	if got := mobMovementMultiplier(m); got != 1.4 {
		t.Fatalf("速度 II 倍率 = %v, want 1.4", got)
	}
	m.Effects[registry.MobEffectSlowness] = mobEffectInstance{active: true, amplifier: 0}
	if got := mobMovementMultiplier(m); got < 1.24 || got > 1.26 {
		t.Fatalf("速度 II + 缓慢 I 倍率 = %v, want ~1.25", got)
	}
}

func TestMobResistanceDamageMultiplier(t *testing.T) {
	m := &mob{}
	if got := mobDamageMultiplier(m); got != 1 {
		t.Fatalf("无抗性倍率 = %v, want 1", got)
	}
	m.Effects[registry.MobEffectResistance] = mobEffectInstance{active: true, amplifier: 0}
	if got := mobDamageMultiplier(m); got != 0.8 {
		t.Fatalf("抗性 I 倍率 = %v, want 0.8", got)
	}
	m.Effects[registry.MobEffectResistance].amplifier = 1
	if got := mobDamageMultiplier(m); got != 0.6 {
		t.Fatalf("抗性 II 倍率 = %v, want 0.6", got)
	}
}
