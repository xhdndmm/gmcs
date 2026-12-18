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

func TestPhase4IllusionerSpells(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "Phase4Illu")
	defer conn.Close()
	player := findSession(t, instance, "Phase4Illu")
	px, py, pz, _, _ := player.playerPosition()
	flattenTraceGround(instance, player, 12)
	player.setPlayerPosition(px, py, pz, 0, 0)
	illu := instance.addMob(world.DimensionOverworld, mobIllusioner, px+6, py, pz)
	if illu == nil {
		t.Fatal("生成幻术师失败")
	}
	instance.entityMu.Lock()
	illu.IllusionerSpellCooldown = 0
	illu.IllusionerSpellStep = 0
	instance.entityMu.Unlock()
	instance.tickMobs(instance.playerSnapshot())
	if !player.hasEffect(registry.MobEffectBlindness) {
		t.Fatal("幻术师第一次施法未施加失明")
	}
	instance.entityMu.Lock()
	illu.IllusionerSpellCooldown = 0
	instance.entityMu.Unlock()
	instance.tickMobs(instance.playerSnapshot())
	instance.entityMu.Lock()
	invis := illu.Effects[registry.MobEffectInvisibility].active
	instance.entityMu.Unlock()
	if !invis {
		t.Fatal("幻术师第二次施法未进入隐身")
	}
}
