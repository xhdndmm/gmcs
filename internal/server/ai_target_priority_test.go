//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import "testing"

// TestAITargetPriorityTable 验证逐物种目标来源优先级表：默认生物
// attacker > retained > nearest；驯服狼 ownerAttacker > ownerTarget >
// attacker > retained > nearest。并用构造的 senses 验证选择结果。
func TestAITargetPriorityTable(t *testing.T) {
	def := aiTargetPriority(mobZombie)
	wantDef := []aiTargetSource{targetSourceAttacker, targetSourceRetained, targetSourceNearest}
	if len(def) != len(wantDef) {
		t.Fatalf("default target priority len = %d, want %d", len(def), len(wantDef))
	}
	for i := range wantDef {
		if def[i] != wantDef[i] {
			t.Fatalf("default target priority[%d] = %d, want %d", i, def[i], wantDef[i])
		}
	}
	wolf := aiTargetPriority(mobWolf)
	if len(wolf) < 2 || wolf[0] != targetSourceOwnerAttacker || wolf[1] != targetSourceOwnerTarget {
		t.Fatalf("wolf target priority = %v, want owner attacker/target first", wolf)
	}
	for _, kind := range []mobKind{mobZombie, mobSkeleton, mobSpider, mobCreeper, mobPiglin, mobEnderman, mobPanda} {
		if got := aiTargetPriority(kind); len(got) == 0 || got[0] != targetSourceAttacker {
			t.Fatalf("%v target priority = %v, want default", kind, got)
		}
	}

	nearest := &session{name: "nearest"}
	retained := &session{name: "retained"}
	attacker := &session{name: "attacker"}
	ownerAttacker := &session{name: "ownerAttacker"}
	ownerTarget := &session{name: "ownerTarget"}
	ctx := &aiContext{
		m:     &mob{Kind: mobZombie},
		stats: mobStats{followRange: 16},
		senses: aiSenses{
			nearest: nearest, nearestDistance: 5,
			retained: retained, retainedDistance: 6,
			attackerPlayer: attacker, attackerDistance: 7,
		},
	}
	if got, _ := selectAITargetPlayer(ctx, nil); got != attacker {
		t.Fatalf("zombie selected %v, want attacker", got)
	}
	// 没有 attacker 时选择 retained；没有 retained 时选择 nearest。
	ctx.senses.attackerPlayer = nil
	if got, _ := selectAITargetPlayer(ctx, nil); got != retained {
		t.Fatalf("zombie selected %v without attacker, want retained", got)
	}
	ctx.senses.retained = nil
	if got, _ := selectAITargetPlayer(ctx, nil); got != nearest {
		t.Fatalf("zombie selected %v without retained, want nearest", got)
	}

	wolfCtx := &aiContext{
		m:     &mob{Kind: mobWolf, Tamed: true},
		stats: mobStats{followRange: 16},
		senses: aiSenses{
			nearest: nearest, nearestDistance: 2,
			attackerPlayer: attacker, attackerDistance: 3,
			ownerAttacker: ownerAttacker, ownerAttackerDistance: 8,
			ownerTarget: ownerTarget, ownerTargetDistance: 9,
		},
	}
	if got, _ := selectAITargetPlayer(wolfCtx, nil); got != ownerAttacker {
		t.Fatalf("wolf selected %v, want owner attacker", got)
	}
	wolfCtx.senses.ownerAttacker = nil
	if got, _ := selectAITargetPlayer(wolfCtx, nil); got != ownerTarget {
		t.Fatalf("wolf selected %v without owner attacker, want owner target", got)
	}
	// 超出 followRange 的来源被跳过。
	wolfCtx.senses.ownerTargetDistance = 100
	if got, _ := selectAITargetPlayer(wolfCtx, nil); got != attacker {
		t.Fatalf("wolf selected %v with out-of-range owner target, want attacker", got)
	}
}
