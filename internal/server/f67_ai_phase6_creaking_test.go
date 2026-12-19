//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/world"
)

func TestPhase6CreakingBrainRegistered(t *testing.T) {
	spec := mobAISpecs[mobCreaking]
	if spec.brain == nil || spec.tick == nil || len(spec.brain.activities) != 1 ||
		spec.brain.activities[0].activity != brainActivityCore {
		t.Fatalf("Creaking Brain 注册异常: %+v", spec.brain)
	}
}

func TestPhase6CreakingBrainGazeAndAttack(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "Phase6Creaking")
	defer conn.Close()
	player := findSession(t, instance, "Phase6Creaking")
	px, py, pz, _, _ := player.playerPosition()
	flattenTraceGround(instance, player, 8)
	player.setPlayerPosition(px, py, pz, 0, 0)
	creaking := instance.addMob(world.DimensionOverworld, mobCreaking, px, py, pz+3)
	if creaking == nil {
		t.Fatal("生成鸣骇者失败")
	}
	// 玩家面向 +Z 看向鸣骇者：CORE 运行但应被冻结，不移动/不攻击。
	beforeZ := creaking.Z
	instance.tickMobs(instance.playerSnapshot())
	instance.entityMu.Lock()
	act := creaking.AI.brainActivity
	afterZ := creaking.Z
	canMove := creaking.CreakingCanMove
	instance.entityMu.Unlock()
	if act != brainActivityCore {
		t.Fatalf("Creaking Activity = %v, want core", act)
	}
	if canMove || afterZ != beforeZ {
		t.Fatalf("被注视 Creaking 状态异常: canMove=%v z=%v start=%v", canMove, afterZ, beforeZ)
	}
	// 让玩家背对：鸣骇者应可行动并接近/攻击。
	player.setPlayerPosition(px, py, pz, 180, 0)
	instance.tickMobs(instance.playerSnapshot())
	instance.entityMu.Lock()
	canMove = creaking.CreakingCanMove
	afterZ = creaking.Z
	instance.entityMu.Unlock()
	if !canMove || math.Abs(afterZ-beforeZ) < 0.01 {
		t.Fatalf("未被注视 Creaking 未行动: canMove=%v z=%v start=%v", canMove, afterZ, beforeZ)
	}
}

func TestPhase6ArmorStandNoAIBranch(t *testing.T) {
	spec := mobAISpecs[mobArmorStand]
	if spec.tick != nil || spec.brain != nil || len(spec.goals) != 0 || len(spec.targetGoals) != 0 {
		t.Fatalf("ArmorStand 不应注册 Goal/Brain: tick=%v brain=%v goals=%d targets=%d",
			spec.tick != nil, spec.brain != nil, len(spec.goals), len(spec.targetGoals))
	}
}
