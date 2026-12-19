//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/world"
)

// f50 / Phase 2.5：苦力怕 Goal/Selector 迁移测试。

func TestPhase25CreeperGoalRegistered(t *testing.T) {
	spec := mobAISpecs[mobCreeper]
	if spec.tick == nil {
		t.Fatal("苦力怕未注册 Goal/Selector")
	}
	if len(spec.targetGoals) != 1 || spec.targetGoals[0].goal.Flags() != goalTarget {
		t.Fatalf("苦力怕 target selector 异常: %+v", spec.targetGoals)
	}
	if len(spec.goals) != 1 {
		t.Fatalf("苦力怕 behavior selector 数量 = %d, want 1", len(spec.goals))
	}
}

func TestPhase25CreeperGoalSwellSemantics(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "Phase25Creeper")
	defer conn.Close()
	instance.worldAge.Store(worldNightStart)
	player := findSession(t, instance, "Phase25Creeper")
	px, py, pz, _, _ := player.playerPosition()
	clearCorridor(instance, int(px), int(py)-1, int(pz), 3, 12)
	creeper := instance.addMob(world.DimensionOverworld, mobCreeper, px, py, pz+4)
	if creeper == nil {
		t.Fatal("生成苦力怕失败")
	}
	// 4 格已有引信：3–7 格保持并递增。
	instance.entityMu.Lock()
	creeper.Fuse = 5
	instance.entityMu.Unlock()
	instance.tickMobs(instance.playerSnapshot())
	instance.entityMu.Lock()
	kept := creeper.Fuse
	instance.entityMu.Unlock()
	if kept != 6 {
		t.Fatalf("4 格已有引信 Fuse = %d, want 6", kept)
	}
	// 离开 7 格：逐 tick 衰减 1，而不是清零。
	instance.entityMu.Lock()
	creeper.X, creeper.Y, creeper.Z = px, py, pz+8
	creeper.Fuse = 5
	instance.entityMu.Unlock()
	instance.tickMobs(instance.playerSnapshot())
	instance.entityMu.Lock()
	decayed := creeper.Fuse
	instance.entityMu.Unlock()
	if decayed != 4 {
		t.Fatalf("8 格已有引信 Fuse = %d, want 4", decayed)
	}
}

func TestPhase25CreeperGoalFelineAvoid(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "Phase25Cat")
	defer conn.Close()
	instance.worldAge.Store(worldNightStart)
	player := findSession(t, instance, "Phase25Cat")
	px, py, pz, _, _ := player.playerPosition()
	clearCorridor(instance, int(px), int(py)-1, int(pz), 40, 12)
	creeper := instance.addMob(world.DimensionOverworld, mobCreeper, px, py, pz+4)
	if creeper == nil {
		t.Fatal("生成苦力怕失败")
	}
	cat := instance.addMob(world.DimensionOverworld, mobCat, px+5, py, pz+4)
	if cat == nil {
		t.Fatal("生成猫失败")
	}
	instance.entityMu.Lock()
	cat.NoAI = true
	startX := creeper.X
	instance.entityMu.Unlock()
	for i := 0; i < 10; i++ {
		instance.tickMobs(instance.playerSnapshot())
	}
	instance.entityMu.Lock()
	endX := creeper.X
	instance.entityMu.Unlock()
	if endX >= startX {
		t.Fatalf("苦力怕没有远离猫: X %.3f -> %.3f", startX, endX)
	}
}

var _ = world.DimensionOverworld
