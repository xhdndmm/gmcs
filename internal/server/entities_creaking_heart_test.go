//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"testing"

	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 鸣骇者心脏测试：生成时绑定最近的心脏，伤害转为心脏裂纹计时，心脏方块破坏后
// 鸣骇者死亡；无心脏绑定时走普通伤害。

// creakingHeartArena 铺设平地、放置 awake 心脏、生成绑定心脏的鸣骇者并放置
// 测试玩家。心脏状态直接设为 awake，避免依赖夜晚/原木环境。
func creakingHeartArena(t *testing.T) (instance *Server, player *session, creaking *mob, w *world.World, groundY int, heartState uint16) {
	t.Helper()
	instance = newHopperTestServer(t)
	groundY = hopperTestPad(t, instance, 8, 8, 6)
	// 夜晚时心脏保持 awake（原版 CREAKING_ACTIVE），避免 bind 后的 20 tick
	// 状态更新把方块改成 dormant。
	instance.worldAge.Store(worldNightStart)
	w = instance.testWorld()
	var ok bool
	heartState, ok = registry.BlockStateIDs[creakingHeartBlockName]
	if !ok {
		t.Fatal("缺少 creaking_heart 状态")
	}
	heartState, ok = creakingHeartStateWith(heartState, 2)
	if !ok {
		t.Fatal("无法构造 awake 心脏状态")
	}
	if !w.SetBlock(8, groundY+1, 8, heartState) {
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
// 生命，而是启动/刷新心脏裂纹计时。
func TestCreakingHeartAbsorbsMeleeWhileAlive(t *testing.T) {
	instance, player, creaking, _, _, _ := creakingHeartArena(t)
	instance.entityMu.Lock()
	beforeHealth := creaking.Health
	beforeCrack := creaking.CreakingHeartCrackTicks
	instance.entityMu.Unlock()
	if beforeCrack != 0 {
		t.Fatalf("心脏初始裂纹计时 = %v, want 0", beforeCrack)
	}
	instance.handleAttack(player, creaking.ID)
	instance.entityMu.Lock()
	afterHealth := creaking.Health
	afterCrack := creaking.CreakingHeartCrackTicks
	dead := creaking.Dead
	instance.entityMu.Unlock()
	if afterHealth != beforeHealth || dead {
		t.Fatalf("心脏存活时鸣骇者生命 = %v → %v dead=%v, want 不变且存活", beforeHealth, afterHealth, dead)
	}
	if afterCrack != creakingHeartCrackTicks {
		t.Fatalf("心脏裂纹计时 = %d, want %d", afterCrack, creakingHeartCrackTicks)
	}
}

// TestF24CreakingHeartCrackDoesNotBreakBlock 验证 1.21.11 中心脏没有生命值：
// 持续攻击只维持/刷新裂纹计时，不会自动破坏心脏方块。
func TestF24CreakingHeartCrackDoesNotBreakBlock(t *testing.T) {
	instance, player, creaking, w, groundY, _ := creakingHeartArena(t)
	instance.entityMu.Lock()
	creaking.NoAI = true
	instance.entityMu.Unlock()
	for i := 0; i < 128; i++ {
		instance.handleAttack(player, creaking.ID)
	}
	for i := 0; i < creakingHeartCrackTicks+20; i++ {
		instance.tick()
	}
	instance.entityMu.Lock()
	dead := creaking.Dead
	instance.entityMu.Unlock()
	if dead {
		t.Fatal("心脏方块仍在时鸣骇者不应因受击死亡")
	}
	if state := w.BlockAt(8, groundY+1, 8); state == world.AirBlock {
		t.Fatal("鸣骇者受击不应自动破坏心脏方块")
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

// TestCreakingHeartAbsorbsEnvironmentDamage 验证非近战伤害同样只启动心脏裂纹
// 计时：entityMu 内的伤害不扣鸣骇者生命，也不会移除心脏方块。
func TestCreakingHeartAbsorbsEnvironmentDamage(t *testing.T) {
	instance, _, creaking, w, groundY, _ := creakingHeartArena(t)
	instance.entityMu.Lock()
	env := mobEnvironment{dim: creaking.Dim, kind: creaking.Kind, x: creaking.X, z: creaking.Z}
	applied := instance.damageMob(creaking, 20, instance.mobAttackDamageTypeID, &env)
	aliveAfterHit := !creaking.Dead
	crack := creaking.CreakingHeartCrackTicks
	instance.entityMu.Unlock()
	if applied {
		t.Fatal("环境伤害应被心脏吸收而不是直接作用于鸣骇者")
	}
	if !aliveAfterHit || crack != creakingHeartCrackTicks {
		t.Fatalf("心脏吸收后 dead=%v crack=%d, want alive 且裂纹=%d",
			!aliveAfterHit, crack, creakingHeartCrackTicks)
	}
	if state := w.BlockAt(8, groundY+1, 8); state == world.AirBlock {
		t.Fatal("心脏方块不应因一次伤害被移除")
	}
}

func TestCreakingMeleeHeartTransferInvulnAndSwayEvent(t *testing.T) {
	instance, _, m, _, groundY, _ := creakingHeartArena(t)

	var buf bytes.Buffer
	watcher := &session{server: instance, writer: &buf, name: "Watcher"}
	watcher.joined.Store(true)
	watcher.setPlayerPosition(9.5, float64(groundY+1), 9.5, 0, 0)
	instance.mu.Lock()
	instance.players[[16]byte{7}] = watcher
	instance.mu.Unlock()

	// 首次受击：进入 8 tick 无敌帧与 100 tick 裂纹，并广播 Entity Event 66（sway）。
	if !instance.damageCreakingViaHeart(m.ID, 6) {
		t.Fatal("first melee hit should be absorbed by creaking heart")
	}
	if m.CreakingHurtTicks != creakingHeartHurtTicks || m.CreakingHeartCrackTicks != creakingHeartCrackTicks {
		t.Fatalf("hurt=%d crack=%d, want %d/%d", m.CreakingHurtTicks, m.CreakingHeartCrackTicks, creakingHeartHurtTicks, creakingHeartCrackTicks)
	}
	wantPkt := protocol.EncodeEntityEvent(m.ID, protocol.EntityEventCreakingSway)
	if !bytes.Contains(buf.Bytes(), wantPkt) {
		t.Fatalf("expected EntityEventCreakingSway (%d) broadcast on first hit", protocol.EntityEventCreakingSway)
	}

	// 无敌帧内重复受击：仍被吸收但不重复广播 sway，且不刷新无敌帧。
	buf.Reset()
	m.CreakingHurtTicks = 5
	if !instance.damageCreakingViaHeart(m.ID, 6) {
		t.Fatal("hit during invuln window should still be absorbed")
	}
	if m.CreakingHurtTicks != 5 {
		t.Fatalf("invuln hit should not reset CreakingHurtTicks: got %d, want 5", m.CreakingHurtTicks)
	}
	if bytes.Contains(buf.Bytes(), wantPkt) {
		t.Fatal("invuln hit should not broadcast duplicate EntityEventCreakingSway")
	}
}
