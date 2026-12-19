//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/world"
)

func TestPhase4AquaticBrainRegistered(t *testing.T) {
	for _, kind := range []mobKind{mobAxolotl, mobSquid, mobGlowSquid, mobDolphin} {
		if mobAISpecs[kind].brain == nil || mobAISpecs[kind].tick == nil {
			t.Fatalf("%s 未注册 Brain/Activity", mobKinds[kind].name)
		}
	}
	ax := mobAISpecs[mobAxolotl].brain
	if len(ax.activities) != 3 || ax.activities[0].activity != brainActivityPlayDead ||
		ax.activities[1].activity != brainActivityHunt || ax.activities[2].activity != brainActivityIdle {
		t.Fatalf("Axolotl activities 顺序异常: %+v", ax.activities)
	}
}

func TestPhase4AxolotlBrainPlayDead(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "Phase4Axolotl")
	defer conn.Close()
	px, py, pz := instance.spawnPositionFor(world.DimensionOverworld)
	w := instance.testWorld()
	for dx := -1; dx <= 1; dx++ {
		for dz := -1; dz <= 1; dz++ {
			for dy := 0; dy <= 2; dy++ {
				w.SetBlock(int(px)+dx, int(py)-1+dy, int(pz)+dz, world.WaterBlock)
			}
		}
	}
	ax := instance.addMob(world.DimensionOverworld, mobAxolotl, px, py, pz)
	if ax == nil {
		t.Fatal("生成美西螈失败")
	}
	instance.entityMu.Lock()
	ax.AxolotlPlayingDead = true
	ax.AxolotlPlayDeadTicks = 10
	ax.PanicTicks = 5
	startX, startY, startZ := ax.X, ax.Y, ax.Z
	instance.entityMu.Unlock()
	instance.tickMobs(instance.playerSnapshot())
	instance.entityMu.Lock()
	act := ax.AI.brainActivity
	panicTicks := ax.PanicTicks
	samePos := ax.X == startX && ax.Y == startY && ax.Z == startZ
	instance.entityMu.Unlock()
	if act != brainActivityPlayDead {
		t.Fatalf("装死 Axolotl Activity = %v, want play_dead", act)
	}
	if panicTicks != 0 || !samePos {
		t.Fatalf("装死期间状态异常: panic=%d samePos=%v", panicTicks, samePos)
	}
}

func TestPhase4AquaticIdleTick(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "Phase4Aquatic")
	defer conn.Close()
	px, py, pz := instance.spawnPositionFor(world.DimensionOverworld)
	w := instance.testWorld()
	for dx := -2; dx <= 2; dx++ {
		for dz := -2; dz <= 2; dz++ {
			for dy := 0; dy <= 3; dy++ {
				w.SetBlock(int(px)+dx, int(py)-1+dy, int(pz)+dz, world.WaterBlock)
			}
		}
	}
	for _, kind := range []mobKind{mobSquid, mobGlowSquid, mobDolphin} {
		m := instance.addMob(world.DimensionOverworld, kind, px, py, pz)
		if m == nil {
			t.Fatalf("生成 %s 失败", mobKinds[kind].name)
		}
		instance.entityMu.Lock()
		m.PanicTicks = 3
		instance.entityMu.Unlock()
		instance.tickMobs(instance.playerSnapshot())
		instance.entityMu.Lock()
		act := m.AI.brainActivity
		panicLeft := m.PanicTicks
		instance.entityMu.Unlock()
		if act != brainActivityIdle || panicLeft != 2 {
			t.Fatalf("%s Activity=%v panic=%d, want idle/2", mobKinds[kind].name, act, panicLeft)
		}
	}
}
