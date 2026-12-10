//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 鸣骇者心脏测试：生成时绑定最近的心脏，破坏心脏后鸣骇者死亡。

// TestCreakingBindsHeartAndDiesWhenBroken 验证 heart 绑定与破坏结算。
func TestCreakingBindsHeartAndDiesWhenBroken(t *testing.T) {
	instance := newHopperTestServer(t)
	groundY := hopperTestPad(t, instance, 8, 8, 6)
	w := instance.testWorld()
	heartState, ok := registry.BlockStateIDs[creakingHeartBlockName]
	if !ok || !w.SetBlock(8, groundY+1, 8, heartState) {
		t.Fatal("缺少 creaking_heart 状态")
	}
	creaking := instance.addMob(world.DimensionOverworld, mobCreaking, 9.5, float64(groundY+1), 8.5)
	if creaking == nil {
		t.Fatal("生成鸣骇者失败")
	}
	instance.entityMu.Lock()
	bound := creaking.HasHeart && creaking.HeartX == 8 && creaking.HeartY == groundY+1 && creaking.HeartZ == 8
	instance.entityMu.Unlock()
	if !bound {
		t.Fatalf("鸣骇者未绑定心脏：%+v", creaking)
	}
	if state, ok := creakingHeartStateOf(w.BlockAt(8, groundY+1, 8)); !ok || state != 2 {
		t.Fatalf("心脏方块状态 = %d ok=%v, want awake(2)", state, ok)
	}
	instance.removeBlockAndBroadcast(world.DimensionOverworld, w, 8, groundY+1, 8, heartState)
	instance.entityMu.Lock()
	dead := creaking.Dead
	instance.entityMu.Unlock()
	if !dead {
		t.Fatal("破坏心脏后鸣骇者未死亡")
	}
}

// TestCreakingInvulnerableWhileHeartAlive 验证心脏存活时近战伤害不扣血。
func TestCreakingInvulnerableWhileHeartAlive(t *testing.T) {
	instance := newHopperTestServer(t)
	groundY := hopperTestPad(t, instance, 8, 8, 6)
	w := instance.testWorld()
	heartState, ok := registry.BlockStateIDs[creakingHeartBlockName]
	if !ok || !w.SetBlock(8, groundY+1, 8, heartState) {
		t.Fatal("缺少 creaking_heart 状态")
	}
	creaking := instance.addMob(world.DimensionOverworld, mobCreaking, 9.5, float64(groundY+1), 8.5)
	if creaking == nil {
		t.Fatal("生成鸣骇者失败")
	}
	player := trialChamberTestPlayer(t, instance, 9.5, float64(groundY+1), 9.5)
	instance.entityMu.Lock()
	before := creaking.Health
	instance.entityMu.Unlock()
	instance.handleAttack(player, creaking.ID)
	instance.entityMu.Lock()
	after := creaking.Health
	instance.entityMu.Unlock()
	if after != before {
		t.Fatalf("心脏存活时鸣骇者生命 = %v → %v, want 不变", before, after)
	}
}
