//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/world"
)

func TestPhase4JohnnyVindicatorAttacksNonRaiders(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "ResJohnny")
	defer conn.Close()
	px, py, pz := instance.spawnPositionFor(world.DimensionOverworld)
	flattenTraceGround(instance, findSession(t, instance, "ResJohnny"), 8)
	pig := instance.addMob(world.DimensionOverworld, mobPig, px+2, py, pz)
	if pig == nil {
		t.Fatal("生成猪失败")
	}
	v := instance.addMob(world.DimensionOverworld, mobVindicator, px+2, py, pz+2)
	if v == nil {
		t.Fatal("生成卫道士失败")
	}
	instance.entityMu.Lock()
	v.CustomName = "Johnny"
	v.AttackCooldown = 0
	pig.NoAI = true
	pig.PersistenceRequired = true
	instance.entityMu.Unlock()
	before := pig.Health
	for i := 0; i < 20 && pig.Health == before; i++ {
		instance.tickMobs(instance.playerSnapshot())
	}
	if pig.Health >= before {
		t.Fatalf("Johnny 卫道士未攻击非灾厄生物: health=%v", pig.Health)
	}
}
