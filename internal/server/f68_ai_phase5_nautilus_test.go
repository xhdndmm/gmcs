//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/world"
)

func TestPhase5NautilusBrainRegistered(t *testing.T) {
	for _, kind := range []mobKind{mobNautilus, mobZombieNautilus} {
		spec := mobAISpecs[kind]
		if spec.brain == nil || spec.tick == nil || len(spec.brain.activities) != 1 ||
			spec.brain.activities[0].activity != brainActivityCore {
			t.Fatalf("%s Brain 注册异常: %+v", mobKinds[kind].name, spec.brain)
		}
	}
}

func TestPhase5ZombieNautilusBrainCharge(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "Phase5ZNaut")
	defer conn.Close()
	px, py, pz := instance.spawnPositionFor(world.DimensionOverworld)
	w := instance.testWorld()
	y := int(py)
	for dx := -1; dx <= 8; dx++ {
		for dz := -1; dz <= 1; dz++ {
			for dy := 0; dy <= 2; dy++ {
				w.SetBlock(int(px)+dx, y-1+dy, int(pz)+dz, world.WaterBlock)
			}
		}
		w.SetBlock(int(px)-1, y-1, int(pz), world.StoneBlock)
		w.SetBlock(int(px)+8, y-1, int(pz), world.StoneBlock)
	}
	zn := instance.addMob(world.DimensionOverworld, mobZombieNautilus, px, py, pz)
	puffer := instance.addMob(world.DimensionOverworld, mobPufferfish, px+3, py, pz)
	if zn == nil || puffer == nil {
		t.Fatal("生成僵尸鹦鹉螺/河豚失败")
	}
	instance.entityMu.Lock()
	puffer.NoAI = true
	puffer.PersistenceRequired = true
	zn.AttackCooldown = 0
	instance.entityMu.Unlock()
	instance.tickMobs(instance.playerSnapshot())
	instance.entityMu.Lock()
	act := zn.AI.brainActivity
	x := zn.X
	instance.entityMu.Unlock()
	if act != brainActivityCore || x <= px {
		t.Fatalf("僵尸鹦鹉螺未执行冲刺: act=%v x=%v start=%v", act, x, px)
	}
}
