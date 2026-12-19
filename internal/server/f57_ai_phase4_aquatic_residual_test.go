//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

func TestPhase4AxolotlBrainHuntsAquaticPrey(t *testing.T) {
	spec := mobAISpecs[mobAxolotl]
	if spec.brain == nil || len(spec.brain.activities) != 3 ||
		spec.brain.activities[0].activity != brainActivityPlayDead ||
		spec.brain.activities[1].activity != brainActivityHunt ||
		spec.brain.activities[2].activity != brainActivityIdle {
		t.Fatalf("Axolotl activities 异常: %+v", spec.brain)
	}
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "P4AxolotlHunt")
	defer conn.Close()
	px, py, pz := instance.spawnPositionFor(world.DimensionOverworld)
	w := instance.testWorld()
	for dx := -4; dx <= 4; dx++ {
		for dz := -4; dz <= 4; dz++ {
			for dy := -1; dy <= 2; dy++ {
				w.SetBlock(int(px)+dx, int(py)+dy, int(pz)+dz, world.WaterBlock)
			}
		}
	}
	ax := instance.addMob(world.DimensionOverworld, mobAxolotl, px, py, pz)
	if ax == nil {
		t.Fatal("生成美西螈失败")
	}
	squid := instance.addMob(world.DimensionOverworld, mobSquid, px+2, py, pz)
	if squid == nil {
		t.Fatal("生成鱿鱼失败")
	}
	instance.entityMu.Lock()
	ax.AttackCooldown = 0
	squid.NoAI = true
	squid.PersistenceRequired = true
	instance.entityMu.Unlock()
	hit := false
	for i := 0; i < 80; i++ {
		instance.tickMobs(instance.playerSnapshot())
		instance.entityMu.Lock()
		act := ax.AI.brainActivity
		health := squid.Health
		instance.entityMu.Unlock()
		if act == brainActivityHunt && health < mobKinds[mobSquid].health {
			hit = true
			break
		}
	}
	if !hit {
		t.Fatal("美西螈未在 HUNT 活动攻击水生猎物")
	}
}

func TestPhase4GlowSquidInkUsesGlowParticle(t *testing.T) {
	if _, ok := registry.StaticEntryID("minecraft:particle_type", "minecraft:glow_squid_ink"); !ok {
		t.Skip("缺少 glow_squid_ink 粒子")
	}
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "Phase4GlowInk")
	px, py, pz := instance.spawnPositionFor(world.DimensionOverworld)
	squid := instance.addMob(world.DimensionOverworld, mobGlowSquid, px, py, pz)
	if squid == nil {
		t.Fatal("生成发光鱿鱼失败")
	}
	instance.entityMu.Lock()
	env := mobEnvironment{dim: squid.Dim, kind: squid.Kind, x: squid.X, z: squid.Z}
	applied := instance.damageMob(squid, 2, instance.playerAttackDamageTypeID, &env)
	instance.entityMu.Unlock()
	if !applied {
		t.Fatal("发光鱿鱼伤害未生效")
	}
	particleID, _ := registry.StaticEntryID("minecraft:particle_type", "minecraft:glow_squid_ink")
	want := protocol.EncodeLevelParticles(squid.X, squid.Y+0.5, squid.Z, 0.3, 0.3, 0.3, 0.0, 30, particleID, false)
	found := false
	for _, packet := range env.packets {
		if bytes.Equal(packet, want) {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("发光鱿鱼受击没有发送 glow_squid_ink 粒子")
	}
}
