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

func TestPhase6FishBrainRegistered(t *testing.T) {
	for _, kind := range []mobKind{mobCod, mobSalmon, mobTropicalFish} {
		spec := mobAISpecs[kind]
		if spec.brain == nil || spec.tick == nil || len(spec.brain.activities) != 1 ||
			spec.brain.activities[0].activity != brainActivityIdle {
			t.Fatalf("%s Brain 注册异常: %+v", mobKinds[kind].name, spec.brain)
		}
	}
	puffer := mobAISpecs[mobPufferfish]
	if puffer.brain == nil || len(puffer.brain.activities) != 2 ||
		puffer.brain.activities[0].activity != brainActivityPanic ||
		puffer.brain.activities[1].activity != brainActivityIdle {
		t.Fatalf("Pufferfish Brain 注册异常: %+v", puffer.brain)
	}
}

func TestPhase6FishPanicAndWaterBounds(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "Phase6Fish")
	defer conn.Close()
	player := findSession(t, instance, "Phase6Fish")
	px, py, pz, _, _ := player.playerPosition()
	w := instance.testWorld()
	baseX, floorY, baseZ := int(px), int(py)-1, int(pz)
	for dx := -2; dx <= 2; dx++ {
		for dz := -2; dz <= 2; dz++ {
			for dy := 1; dy <= 3; dy++ {
				w.SetBlock(baseX+dx, floorY+dy, baseZ+dz, world.WaterBlock)
			}
		}
	}
	fish := instance.addMob(world.DimensionOverworld, mobCod, px, float64(floorY+2), pz)
	if fish == nil {
		t.Fatal("生成鳕鱼失败")
	}
	instance.entityMu.Lock()
	fish.PanicTicks = 100
	fish.HurtByName = player.name
	instance.entityMu.Unlock()
	instance.tickMobs(instance.playerSnapshot())
	instance.entityMu.Lock()
	act := fish.AI.brainActivity
	panicLeft := fish.PanicTicks
	fx, fy, fz := fish.X, fish.Y, fish.Z
	instance.entityMu.Unlock()
	if act != brainActivityIdle || panicLeft != 99 {
		t.Fatalf("鱼 Panic 状态异常: activity=%v panic=%d", act, panicLeft)
	}
	if !instance.waterBodyAt(w, fx, fy, fz) {
		t.Fatalf("鱼游出水面/水体边界: (%v,%v,%v)", fx, fy, fz)
	}
	for i := 0; i < 60; i++ {
		instance.tickMobs(instance.playerSnapshot())
		instance.entityMu.Lock()
		fx, fy, fz = fish.X, fish.Y, fish.Z
		instance.entityMu.Unlock()
		if !instance.waterBodyAt(w, fx, fy, fz) {
			t.Fatalf("第 %d tick 鱼离开水体: (%v,%v,%v)", i, fx, fy, fz)
		}
	}
}

func TestPhase6PufferfishPuffStateAndMetadata(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "Phase6Puffer")
	defer conn.Close()
	player := findSession(t, instance, "Phase6Puffer")
	px, py, pz, _, _ := player.playerPosition()
	w := instance.testWorld()
	baseX, floorY, baseZ := int(px), int(py)-1, int(pz)
	for dx := -2; dx <= 2; dx++ {
		for dz := -2; dz <= 2; dz++ {
			for dy := 1; dy <= 3; dy++ {
				w.SetBlock(baseX+dx, floorY+dy, baseZ+dz, world.WaterBlock)
			}
		}
	}
	puffer := instance.addMob(world.DimensionOverworld, mobPufferfish, px+1.5, float64(floorY+2), pz)
	if puffer == nil {
		t.Fatal("生成河豚失败")
	}
	instance.tickMobs(instance.playerSnapshot())
	instance.entityMu.Lock()
	act := puffer.AI.brainActivity
	state1 := puffer.PufferPuffState
	instance.entityMu.Unlock()
	if act != brainActivityPanic || state1 != 1 {
		t.Fatalf("河豚第一帧状态异常: activity=%v puff=%d, want panic/1", act, state1)
	}
	instance.tickMobs(instance.playerSnapshot())
	instance.entityMu.Lock()
	state2 := puffer.PufferPuffState
	packets := mobMetadataPackets(puffer)
	instance.entityMu.Unlock()
	if state2 != 2 {
		t.Fatalf("河豚第二帧膨胀状态 = %d, want 2", state2)
	}
	want := pufferfishPuffMetadata(puffer.ID, 2)
	found := false
	for _, packet := range packets {
		if string(packet) == string(want) {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("河豚元数据缺少 DATA_PUFF_STATE=2（索引 %d）", protocol.EntityMetadataPufferfishPuffStateIndex)
	}
	if !player.hasEffect(registry.MobEffectPoison) {
		t.Fatal("河豚膨胀时未使附近玩家中毒")
	}
	// 玩家切到末地后，河豚应回落并回到 IDLE。
	player.pose.Store(&playerPose{dim: world.DimensionEnd, x: px, y: py, z: pz})
	for i := 0; i < 4; i++ {
		instance.tickMobs(instance.playerSnapshot())
	}
	instance.entityMu.Lock()
	act = puffer.AI.brainActivity
	state := puffer.PufferPuffState
	instance.entityMu.Unlock()
	if act != brainActivityIdle || state != 0 {
		t.Fatalf("河豚远离玩家后状态异常: activity=%v puff=%d, want idle/0", act, state)
	}
}

func TestPhase6FishSuffocatesOutOfWater(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "Phase6Suffoc")
	defer conn.Close()
	px, py, pz := instance.spawnPositionFor(world.DimensionOverworld)
	fish := instance.addMob(world.DimensionOverworld, mobTropicalFish, px, py, pz)
	if fish == nil {
		t.Fatal("生成热带鱼失败")
	}
	instance.entityMu.Lock()
	fish.NoAI = false
	fish.AirTicks = 1
	fish.DrownCooldown = 0
	fish.Health = mobKinds[mobTropicalFish].health
	instance.entityMu.Unlock()
	instance.tickMobs(instance.playerSnapshot())
	instance.tickMobs(instance.playerSnapshot())
	instance.entityMu.Lock()
	health := fish.Health
	instance.entityMu.Unlock()
	if health >= mobKinds[mobTropicalFish].health {
		t.Fatalf("离水鱼未受窒息伤害: health=%v", health)
	}
}
