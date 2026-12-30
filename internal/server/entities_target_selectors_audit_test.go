//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import "testing"

// TestAllMobTargetSelectorsAndAggroPriorityMatrix 逐项核对全部 90 种生物的目标来源优先级
// 表与核心生物间仇恨规则（驯服狼优先护主、敌对/中立优先反击攻击者、所有种类的
// aiTargetPriority 均非空且无重复来源）。
func TestAllMobTargetSelectorsAndAggroPriorityMatrix(t *testing.T) {
	if int(mobKindCount) != 90 {
		t.Fatalf("mobKindCount = %d, want 90", mobKindCount)
	}

	for kind := mobKind(0); kind < mobKindCount; kind++ {
		order := aiTargetPriority(kind)
		if len(order) == 0 {
			t.Errorf("mobKind %d has empty target priority order", kind)
			continue
		}
		seen := make(map[aiTargetSource]bool, len(order))
		for _, src := range order {
			if seen[src] {
				t.Errorf("mobKind %d has duplicate target source %d in priority order", kind, src)
			}
			seen[src] = true
		}
		if kind == mobWolf {
			if len(order) < 5 || order[0] != targetSourceOwnerAttacker || order[1] != targetSourceOwnerTarget {
				t.Errorf("mobWolf priority = %v, want ownerAttacker > ownerTarget first", order)
			}
		} else if order[0] != targetSourceAttacker {
			t.Errorf("mobKind %d first target source = %d, want targetSourceAttacker", kind, order[0])
		}
	}

	// 验证目标选择器优先级裁决：攻击者优先于保留目标与最近玩家，狼护主优先于自身攻击者。
	attacker := &session{entityID: 1, name: "Attacker"}
	retained := &session{entityID: 2, name: "Retained"}
	nearest := &session{entityID: 3, name: "Nearest"}
	ownerAttacker := &session{entityID: 4, name: "OwnerAttacker"}

	zombieCtx := &aiContext{
		m:     &mob{Kind: mobZombie},
		stats: mobStats{followRange: 35},
		senses: aiSenses{
			attackerPlayer:   attacker,
			attackerDistance: 12,
			retained:         retained,
			retainedDistance: 8,
			nearest:          nearest,
			nearestDistance:  4,
		},
	}
	got, _ := selectAITargetPlayer(zombieCtx, nil)
	if got != attacker {
		t.Fatalf("zombie target = %v, want attacker", got)
	}

	wolfCtx := &aiContext{
		m:     &mob{Kind: mobWolf},
		stats: mobStats{followRange: 16},
		senses: aiSenses{
			ownerAttacker:         ownerAttacker,
			ownerAttackerDistance: 10,
			attackerPlayer:        attacker,
			attackerDistance:      5,
			nearest:               nearest,
			nearestDistance:       3,
		},
	}
	gotWolf, _ := selectAITargetPlayer(wolfCtx, nil)
	if gotWolf != ownerAttacker {
		t.Fatalf("wolf target = %v, want ownerAttacker", gotWolf)
	}
}
