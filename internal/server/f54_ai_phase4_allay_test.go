//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/world"
)

func TestPhase4AllayBrainRegistered(t *testing.T) {
	spec := mobAISpecs[mobAllay]
	if spec.brain == nil || spec.tick == nil {
		t.Fatal("Allay 未注册 Brain/Activity")
	}
	if len(spec.brain.activities) != 3 ||
		spec.brain.activities[0].activity != brainActivityWork ||
		spec.brain.activities[1].activity != brainActivityPlay ||
		spec.brain.activities[2].activity != brainActivityIdle {
		t.Fatalf("Allay activities 顺序异常: %+v", spec.brain.activities)
	}
}

func TestPhase4AllayBrainWorkAndIdle(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "Phase4Allay")
	defer conn.Close()
	px, py, pz := instance.spawnPositionFor(world.DimensionOverworld)
	groundY := int(py) - 1
	for dx := -4; dx <= 4; dx++ {
		for dz := -4; dz <= 4; dz++ {
			instance.testWorld().SetBlock(int(px)+dx, groundY, int(pz)+dz, world.StoneBlock)
		}
	}
	allay := instance.addMob(world.DimensionOverworld, mobAllay, px+0.5, float64(groundY+1), pz+0.5)
	if allay == nil {
		t.Fatal("生成 Allay 失败")
	}
	stick, err := item.FromName("minecraft:stick", 1)
	if err != nil {
		t.Fatal(err)
	}
	it := instance.spawnItem(world.DimensionOverworld, stick, px+2.5, float64(groundY+1), pz+0.5, 0, 0, 0, 0)
	if it == nil {
		t.Fatal("生成掉落物失败")
	}
	instance.entityMu.Lock()
	allay.AllayTargetID = it.ID
	instance.entityMu.Unlock()
	instance.tickMobs(instance.playerSnapshot())
	instance.entityMu.Lock()
	act := allay.AI.brainActivity
	instance.entityMu.Unlock()
	if act != brainActivityWork {
		t.Fatalf("Allay 有目标时 Activity = %v, want work", act)
	}
	instance.entityMu.Lock()
	allay.AllayTargetID = 0
	allay.AllayPickupCooldown = 100
	allay.AllayDancing = false
	instance.entityMu.Unlock()
	instance.tickMobs(instance.playerSnapshot())
	instance.entityMu.Lock()
	act = allay.AI.brainActivity
	instance.entityMu.Unlock()
	if act != brainActivityIdle {
		t.Fatalf("Allay 无目标时 Activity = %v, want idle", act)
	}
}
