//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/world"
)

// TestBreedPartnerPriorityFilters 验证求偶目标选择只接受同类、同维度、
// 成年且同样处于求偶状态的生物，并在多个候选中选择最近者。对应原版
// Animal.findNearestMate 的 canMate 过滤与最近距离选择。
func TestBreedPartnerPriorityFilters(t *testing.T) {
	instance := newVillagerProfessionTestServer(t)
	dim := world.DimensionOverworld
	x, y, z := instance.spawnPositionFor(dim)

	target := instance.addMob(dim, mobCow, x, y, z)
	nearLove := instance.addMob(dim, mobCow, x+2, y, z)
	farLove := instance.addMob(dim, mobCow, x+5, y, z)
	babyLove := instance.addMob(dim, mobCow, x+1, y, z)
	wrongKind := instance.addMob(dim, mobPig, x+0.5, y, z)

	instance.entityMu.Lock()
	defer instance.entityMu.Unlock()
	target.Baby = false
	target.AgeTicks = 0
	target.LoveTicks = mobLoveTicks
	nearLove.Baby = false
	nearLove.AgeTicks = 0
	nearLove.LoveTicks = mobLoveTicks
	farLove.Baby = false
	farLove.AgeTicks = 0
	farLove.LoveTicks = mobLoveTicks
	babyLove.Baby = true
	babyLove.LoveTicks = mobLoveTicks
	wrongKind.Baby = false
	wrongKind.AgeTicks = 0
	wrongKind.LoveTicks = mobLoveTicks

	if partner := instance.findBreedPartnerLocked(target); partner != nearLove {
		gotKind := mobKind(0)
		if partner != nil {
			gotKind = partner.Kind
		}
		t.Fatalf("求偶目标 = kind %q (ID %v), want nearest same-kind adult cow ID %d",
			mobKinds[gotKind].name, partner, nearLove.ID)
	}
	// 最近候选不再求偶时必须跳过它选择次近的同类。
	nearLove.LoveTicks = 0
	if partner := instance.findBreedPartnerLocked(target); partner != farLove {
		t.Fatalf("跳过不处于求偶状态的候选失败：partner=%v want ID %d", partner, farLove.ID)
	}
	// 8 格以外的候选不可选。
	farLove.X = target.X + 9
	if partner := instance.findBreedPartnerLocked(target); partner != nil {
		t.Fatalf("8 格外的候选被选中：%v", partner)
	}
}
