//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 鸣骇者心脏测试：生成时绑定最近的心脏，伤害转嫁给心脏，心脏破坏后鸣骇者
// 死亡；无心脏绑定时走普通伤害。

// creakingHeartArena 铺设平地、放置心脏、生成绑定心脏的鸣骇者并放置测试玩家。
func creakingHeartArena(t *testing.T) (instance *Server, player *session, creaking *mob, w *world.World, groundY int, heartState uint16) {
	t.Helper()
	instance = newHopperTestServer(t)
	groundY = hopperTestPad(t, instance, 8, 8, 6)
	w = instance.testWorld()
	var ok bool
	heartState, ok = registry.BlockStateIDs[creakingHeartBlockName]
	if !ok || !w.SetBlock(8, groundY+1, 8, heartState) {
		t.Fatal("缺少 creaking_heart 状态")
	}
	creaking = instance.addMob(world.DimensionOverworld, mobCreaking, 9.5, float64(groundY+1), 8.5)
	if creaking == nil {
		t.Fatal("生成鸣骇者失败")
	}
	instance.entityMu.Lock()
	bound := creaking.HasHeart && creaking.HeartX == 8 && creaking.HeartY == groundY+1 && creaking.HeartZ == 8
	instance.entityMu.Unlock()
	if !bound {
		t.Fatalf("鸣骇者未绑定心脏：%+v", creaking)
	}
	player = trialChamberTestPlayer(t, instance, 9.5, float64(groundY+1), 9.5)
	return instance, player, creaking, w, groundY, heartState
}

// TestCreakingBindsHeartAndDiesWhenBroken 验证 heart 绑定与破坏结算。
func TestCreakingBindsHeartAndDiesWhenBroken(t *testing.T) {
	instance, _, creaking, w, groundY, heartState := creakingHeartArena(t)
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

// TestCreakingHeartAbsorbsMeleeWhileAlive 验证心脏存活时近战伤害不扣鸣骇者
// 生命，而是扣心脏生命。
func TestCreakingHeartAbsorbsMeleeWhileAlive(t *testing.T) {
	instance, player, creaking, _, _, _ := creakingHeartArena(t)
	instance.entityMu.Lock()
	beforeHealth := creaking.Health
	beforeHeart := creaking.HeartHealth
	instance.entityMu.Unlock()
	if beforeHeart != creakingHeartMaxHealth {
		t.Fatalf("心脏初始生命 = %v, want %d", beforeHeart, creakingHeartMaxHealth)
	}
	instance.handleAttack(player, creaking.ID)
	instance.entityMu.Lock()
	afterHealth := creaking.Health
	afterHeart := creaking.HeartHealth
	dead := creaking.Dead
	instance.entityMu.Unlock()
	if afterHealth != beforeHealth || dead {
		t.Fatalf("心脏存活时鸣骇者生命 = %v → %v dead=%v, want 不变且存活", beforeHealth, afterHealth, dead)
	}
	if afterHeart >= beforeHeart {
		t.Fatalf("心脏生命未下降：%v → %v", beforeHeart, afterHeart)
	}
}

// TestCreakingDiesWhenHeartBreaksFromDamage 验证持续受击耗尽心脏生命后心脏
// 方块被破坏、鸣骇者死亡。
func TestCreakingDiesWhenHeartBreaksFromDamage(t *testing.T) {
	instance, player, creaking, w, groundY, _ := creakingHeartArena(t)
	for i := 0; i < 128; i++ {
		instance.entityMu.Lock()
		dead := creaking.Dead
		instance.entityMu.Unlock()
		if dead {
			break
		}
		instance.handleAttack(player, creaking.ID)
	}
	instance.entityMu.Lock()
	dead := creaking.Dead
	instance.entityMu.Unlock()
	if !dead {
		t.Fatal("心脏生命耗尽后鸣骇者未死亡")
	}
	if state := w.BlockAt(8, groundY+1, 8); state != world.AirBlock {
		t.Fatalf("心脏方块未被移除：state=%d", state)
	}
}

// TestCreakingTakesNormalDamageAfterHeartCleared 验证绑定清理后（模拟心脏已
// 破坏而鸣骇者仍在）再次受击走普通伤害，而不是继续免伤。
func TestCreakingTakesNormalDamageAfterHeartCleared(t *testing.T) {
	instance, player, creaking, _, _, _ := creakingHeartArena(t)
	instance.entityMu.Lock()
	creaking.HasHeart = false
	instance.entityMu.Unlock()
	instance.handleAttack(player, creaking.ID)
	instance.entityMu.Lock()
	dead := creaking.Dead
	instance.entityMu.Unlock()
	if !dead {
		t.Fatal("心脏绑定清理后近战伤害未生效")
	}
}

// TestCreakingTakesNormalDamageWhenNoHeartNearby 验证没有心脏绑定的鸣骇者受到
// 普通伤害。
func TestCreakingTakesNormalDamageWhenNoHeartNearby(t *testing.T) {
	instance := newHopperTestServer(t)
	groundY := hopperTestPad(t, instance, 8, 8, 6)
	creaking := instance.addMob(world.DimensionOverworld, mobCreaking, 9.5, float64(groundY+1), 8.5)
	if creaking == nil {
		t.Fatal("生成鸣骇者失败")
	}
	instance.entityMu.Lock()
	hasHeart := creaking.HasHeart
	instance.entityMu.Unlock()
	if hasHeart {
		t.Fatal("附近没有心脏时不应建立绑定")
	}
	player := trialChamberTestPlayer(t, instance, 9.5, float64(groundY+1), 9.5)
	instance.handleAttack(player, creaking.ID)
	instance.entityMu.Lock()
	dead := creaking.Dead
	instance.entityMu.Unlock()
	if !dead {
		t.Fatal("无心脏绑定时近战伤害未生效")
	}
}

// TestCreakingHeartAbsorbsEnvironmentDamage 验证非近战伤害同样转嫁给心脏：
// entityMu 内的伤害只登记、不立即掉血；锁外 drain 移除心脏方块并杀死鸣骇者。
func TestCreakingHeartAbsorbsEnvironmentDamage(t *testing.T) {
	instance, _, creaking, w, groundY, _ := creakingHeartArena(t)
	instance.entityMu.Lock()
	env := mobEnvironment{dim: creaking.Dim, kind: creaking.Kind, x: creaking.X, z: creaking.Z}
	applied := instance.damageMob(creaking, creakingHeartMaxHealth, instance.mobAttackDamageTypeID, &env)
	aliveAfterHit := !creaking.Dead
	instance.entityMu.Unlock()
	if applied {
		t.Fatal("环境伤害应被心脏吸收而不是直接作用于鸣骇者")
	}
	if !aliveAfterHit {
		t.Fatal("心脏破坏结算前（drain 前）鸣骇者不应立即死亡")
	}
	instance.drainCreakingHeartBreaks()
	instance.entityMu.Lock()
	dead := creaking.Dead
	instance.entityMu.Unlock()
	if !dead {
		t.Fatal("drain 后鸣骇者未因心脏破坏死亡")
	}
	if state := w.BlockAt(8, groundY+1, 8); state != world.AirBlock {
		t.Fatalf("心脏方块未被移除：state=%d", state)
	}
}
