//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/world"
)

// f48 / Phase 2.3：僵尸家族（僵尸、尸壳、溺尸、僵尸村民）的
// Goal/Selector 迁移测试。

func TestPhase23ZombieFamilyGoalRegistered(t *testing.T) {
	for _, kind := range []mobKind{mobZombie, mobHusk, mobDrowned, mobZombieVillager} {
		spec := mobAISpecs[kind]
		if spec.tick == nil {
			t.Fatalf("%s 未注册 Goal/Selector", mobKinds[kind].name)
		}
		if len(spec.targetGoals) != 1 || spec.targetGoals[0].goal.Flags() != goalTarget {
			t.Fatalf("%s target selector = %+v, want 1 个 goalTarget", mobKinds[kind].name, spec.targetGoals)
		}
		if len(spec.goals) != 1 {
			t.Fatalf("%s behavior selector 数量 = %d, want 1", mobKinds[kind].name, len(spec.goals))
		}
		flags := spec.goals[0].goal.Flags()
		if flags&(goalMove|goalLook|goalJump) != goalMove|goalLook|goalJump || flags&goalTarget != 0 {
			t.Fatalf("%s behavior flags = %#x, want move|look|jump", mobKinds[kind].name, flags)
		}
	}
}

func TestPhase23ZombieGoalTargetResolution(t *testing.T) {
	target := &session{name: "PlayerA"}
	other := &session{name: "PlayerB"}

	// 普通僵尸：最近的可见玩家；HurtByName 攻击者在 followRange 内优先覆盖。
	m := &mob{Kind: mobZombie, Dim: world.DimensionOverworld, X: 0, Y: 64, Z: 0}
	ctx := &aiContext{
		m: m, stats: mobKinds[mobZombie],
		senses: aiSenses{
			nearest: target, nearestDistance: 10,
			retained: other, retainedDistance: 12,
			attackerPlayer: other, attackerDistance: 8,
		},
	}
	got, dist, prey := resolveZombieTargets(ctx)
	if got != other || dist != 8 || prey != nil {
		t.Fatalf("僵尸目标 = (%v, %v, %v), want 攻击者 PlayerB@8", got, dist, prey)
	}

	// 僵尸家族成年个体优先攻击更近的村民猎物。
	villager := &mob{ID: 2, Kind: mobVillager, Dim: world.DimensionOverworld, X: 4, Y: 64, Z: 0}
	server := &Server{mobs: map[int32]*mob{2: villager}}
	zombie := &mob{Kind: mobZombie, Dim: world.DimensionOverworld, X: 0, Y: 64, Z: 0}
	ctx = &aiContext{
		s: server, m: zombie, stats: mobKinds[mobZombie],
		senses: aiSenses{},
		targets: []mobTargetPlayer{{
			player: target, dim: world.DimensionOverworld, x: 8, y: 64, z: 0, attackable: true,
		}},
	}
	if _, _, prey := resolveZombieTargets(ctx); prey != villager {
		t.Fatalf("僵尸猎物 = %v, want 村民", prey)
	}
	// 玩家比村民更近时保留玩家目标。
	ctx.targets[0].x = 2
	if _, _, prey := resolveZombieTargets(ctx); prey != nil {
		t.Fatalf("玩家更近时仍选择猎物 %v", prey)
	}
}
