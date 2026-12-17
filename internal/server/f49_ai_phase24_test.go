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

// f49 / Phase 2.4：骷髅家族（mobSkeleton / mobStray / mobBogged /
// mobWitherSkeleton）的 Goal/Selector 迁移测试。

func TestPhase24SkeletonFamilyGoalRegistered(t *testing.T) {
	for _, kind := range []mobKind{mobSkeleton, mobStray, mobBogged, mobWitherSkeleton} {
		spec := mobAISpecs[kind]
		if spec.tick == nil {
			t.Fatalf("%s 未注册 Goal/Selector", mobKinds[kind].name)
		}
		if len(spec.targetGoals) != 1 || spec.targetGoals[0].goal.Flags() != goalTarget {
			t.Fatalf("%s target selector 异常", mobKinds[kind].name)
		}
		if len(spec.goals) != 1 || spec.goals[0].goal.Flags()&goalTarget != 0 {
			t.Fatalf("%s behavior selector 异常", mobKinds[kind].name)
		}
	}
}

func TestPhase24SkeletonGoalTargetResolution(t *testing.T) {
	player := &session{name: "PlayerA"}
	retained := &session{name: "RetainedB"}
	attacker := &session{name: "AttackerC"}
	m := &mob{Kind: mobSkeleton, Dim: world.DimensionOverworld, X: 0, Y: 64, Z: 0}
	ctx := &aiContext{
		m: m, stats: mobKinds[mobSkeleton],
		senses: aiSenses{
			nearest: player, nearestDistance: 10,
			retained: retained, retainedDistance: 12,
			attackerPlayer: attacker, attackerDistance: 8,
		},
	}
	got, dist := resolveSkeletonTarget(ctx)
	if got != attacker || dist != 8 {
		t.Fatalf("骷髅目标 = (%v, %v), want 攻击者 AttackerC@8", got, dist)
	}
	// 保留目标在 followRange 内覆盖最近玩家，但没有攻击者时生效。
	ctx.senses.attackerPlayer = nil
	got, dist = resolveSkeletonTarget(ctx)
	if got != retained || dist != 12 {
		t.Fatalf("骷髅保留目标 = (%v, %v), want RetainedB@12", got, dist)
	}
	// 超出 followRange 的保留目标不覆盖最近玩家。
	ctx.senses.retainedDistance = 100
	got, _ = resolveSkeletonTarget(ctx)
	if got != player {
		t.Fatalf("超距保留目标覆盖了最近玩家: %v", got)
	}
}

func TestPhase24SkeletonGoalShotAndStrafe(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "Phase24Skel")
	defer conn.Close()
	instance.worldAge.Store(worldNightStart)
	player := findSession(t, instance, "Phase24Skel")
	px, py, pz := instance.spawnPositionFor(world.DimensionOverworld)
	baseX, baseZ := int(math.Floor(px)), int(math.Floor(pz))
	floorY := int(math.Floor(py)) - 1
	clearCorridor(instance, baseX, floorY, baseZ, 4, 10)
	skeleton := instance.addMob(world.DimensionOverworld, mobSkeleton, px, py, pz+8)
	if skeleton == nil {
		t.Fatal("生成骷髅失败")
	}
	instance.entityMu.Lock()
	skeleton.ShootCooldown = 0
	startX := skeleton.X
	instance.entityMu.Unlock()
	instance.tickMobs(instance.playerSnapshot())
	instance.entityMu.Lock()
	shoot := skeleton.ShootCooldown
	movedX := math.Abs(skeleton.X - startX)
	arrowCount := len(instance.arrows)
	instance.entityMu.Unlock()
	if shoot == 0 {
		t.Fatal("骷髅命中后没有进入射击冷却")
	}
	if arrowCount != 1 {
		t.Fatalf("骷髅射击后箭矢数量 = %d, want 1", arrowCount)
	}
	if movedX < 0.005 {
		t.Fatalf("骷髅射击后没有侧向走位: |ΔX|=%v", movedX)
	}
	_ = player
}

func TestPhase24WitherSkeletonGoalMelee(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "Phase24Wither")
	defer conn.Close()
	instance.worldAge.Store(worldNightStart)
	player := findSession(t, instance, "Phase24Wither")
	px, py, pz := instance.spawnPositionFor(world.DimensionOverworld)
	baseX, baseZ := int(math.Floor(px)), int(math.Floor(pz))
	floorY := int(math.Floor(py)) - 1
	clearCorridor(instance, baseX, floorY, baseZ, 2, 6)
	wither := instance.addMob(world.DimensionOverworld, mobWitherSkeleton, px, py, pz+2)
	if wither == nil {
		t.Fatal("生成凋灵骷髅失败")
	}
	instance.entityMu.Lock()
	wither.AttackCooldown = 0
	instance.entityMu.Unlock()
	for i := 0; i < 30; i++ {
		instance.tickMobs(instance.playerSnapshot())
		if h, _, _ := player.healthStatus(); h < maxPlayerHealth {
			return
		}
	}
	t.Fatal("凋灵骷髅没有通过 Goal 近战攻击玩家")
}
