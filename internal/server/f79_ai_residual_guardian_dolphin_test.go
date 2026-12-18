//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/world"
)

func TestGuardianSpikeReflectsMelee(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "ResGuardianSpike")
	defer conn.Close()
	instance.rules.naturalRegeneration.Store(false)
	player := findSession(t, instance, "ResGuardianSpike")
	px, py, pz, _, _ := player.playerPosition()
	flattenTraceGround(instance, player, 8)
	player.setPlayerPosition(px, py, pz, 270, 0)
	g := instance.addMob(world.DimensionOverworld, mobGuardian, px+2, py, pz)
	if g == nil {
		t.Fatal("生成守卫者失败")
	}
	instance.entityMu.Lock()
	g.NoAI = true
	g.Health = 30
	g.HurtCooldown = 0
	instance.entityMu.Unlock()
	before, _, _ := player.healthStatus()
	instance.handleAttack(player, g.ID)
	after, _, _ := player.healthStatus()
	if after >= before {
		t.Fatalf("守卫者尖刺未反弹伤害: health %v -> %v", before, after)
	}
}

func TestDolphinBreathAndSurfaceReset(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "ResDolphinBreath")
	defer conn.Close()
	px, py, pz, _, _ := playerPositionForDolphinTest(t, instance)
	_ = px
	_ = py
	_ = pz
	// 深水：tick 后 AirTicks 递减；到水面空气格后重置。
	w := instance.testWorld()
	baseX, baseY, baseZ := int(px), int(py), int(pz)
	for dx := 0; dx <= 1; dx++ {
		for dz := 0; dz <= 1; dz++ {
			for dy := 0; dy <= 3; dy++ {
				w.SetBlock(baseX+dx, baseY+dy, baseZ+dz, world.WaterBlock)
			}
		}
	}
	d := instance.addMob(world.DimensionOverworld, mobDolphin, float64(baseX)+0.5, float64(baseY), float64(baseZ)+0.5)
	if d == nil {
		t.Fatal("生成海豚失败")
	}
	instance.entityMu.Lock()
	d.PersistenceRequired = true
	d.AirTicks = 10
	instance.entityMu.Unlock()
	instance.tickMobs(instance.playerSnapshot())
	instance.entityMu.Lock()
	airAfter := d.AirTicks
	instance.entityMu.Unlock()
	if airAfter >= 10 {
		t.Fatalf("水下海豚 AirTicks 未递减: %d", airAfter)
	}
	// 头部所在 y+1.5 处清空为空气，视为浮出水面换气。
	w.SetBlock(baseX, baseY+1, baseZ, world.AirBlock)
	w.SetBlock(baseX, baseY+2, baseZ, world.AirBlock)
	instance.tickMobs(instance.playerSnapshot())
	instance.entityMu.Lock()
	airAtSurface := d.AirTicks
	instance.entityMu.Unlock()
	if airAtSurface != 4800 {
		t.Fatalf("海豚水面换气后 AirTicks = %d, want 4800", airAtSurface)
	}
}

func playerPositionForDolphinTest(t *testing.T, instance *Server) (float64, float64, float64, float64, float64) {
	t.Helper()
	x, y, z := instance.spawnPositionFor(world.DimensionOverworld)
	return x, y, z, 0, 0
}
