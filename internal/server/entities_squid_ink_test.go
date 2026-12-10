//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 鱿鱼受击喷墨测试：受伤时生成 squid_ink 粒子与喷墨音效包。

// TestSquidSquirtsInkWhenHurt 验证伤害结算向环境包中加入墨云粒子。
func TestSquidSquirtsInkWhenHurt(t *testing.T) {
	if _, ok := registry.StaticEntryID("minecraft:particle_type", "minecraft:squid_ink"); !ok {
		t.Skip("缺少 squid_ink 粒子")
	}
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "SquidInk")
	x, y, z := instance.spawnPositionFor(world.DimensionOverworld)
	squid := instance.addMob(world.DimensionOverworld, mobSquid, x, y, z)
	if squid == nil {
		t.Fatal("生成鱿鱼失败")
	}
	instance.entityMu.Lock()
	env := mobEnvironment{dim: squid.Dim, kind: squid.Kind, x: squid.X, z: squid.Z}
	applied := instance.damageMob(squid, 2, instance.playerAttackDamageTypeID, &env)
	instance.entityMu.Unlock()
	if !applied {
		t.Fatal("鱿鱼伤害未生效")
	}
	foundParticle := false
	for _, packet := range env.packets {
		if len(packet) > 0 && packet[0] == protocol.PlayPacketIDLevelParticles {
			foundParticle = true
			break
		}
	}
	if !foundParticle {
		t.Fatalf("鱿鱼受伤包中没有 Level Particles：%d 个包", len(env.packets))
	}
}
