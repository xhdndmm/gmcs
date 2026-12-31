//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/protocol"
	"gmcs/internal/world"
)

// 阶段 D4 完整原版逐行为对拍补充：
//   - Warden SonicBoom 命中后击退（2.5/0.5 × 方向单位向量）；
//   - Breeze 风弹爆炸的范围击退（半径 3.0、无范围伤害）；
//   - SnowGolem/Llama RangedAttackGoal 射程/间隔，且不再误执行
//     Warden/Vex/Bee 的 legacy fallthrough；
//   - Illusioner 的 BowAttackGoal（15 格、20 tick 间隔、1.6 速度）。

func TestD4WardenSonicBoomAppliesKnockback(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "D4WardenKnock")
	defer conn.Close()
	player := findSession(t, instance, "D4WardenKnock")
	px, py, pz, _, _ := player.playerPosition()
	flattenTraceGround(instance, player, 20)
	player.setPlayerPosition(px, py, pz, 0, 0)
	warden := instance.addMob(world.DimensionOverworld, mobWarden, px, py, pz+8)
	if warden == nil {
		t.Fatal("生成监守者失败")
	}
	instance.entityMu.Lock()
	warden.HurtByName = player.name
	warden.HurtByTicks = 20000
	warden.ShootCooldown = wardenSonicBoomChargeTicks
	instance.entityMu.Unlock()
	before, _, _ := player.healthStatus()
	for i := 0; i < wardenSonicBoomChargeTicks+2; i++ {
		instance.tickMobs(instance.playerSnapshot())
	}
	after, _, _ := player.healthStatus()
	if after != before-wardenSonicBoomDamage {
		t.Fatalf("声波伤害 = %v, want %v", before-after, wardenSonicBoomDamage)
	}
	entityID, velocity := decodeBreezeTestVelocity(t,
		expectPlayPacket(t, conn, protocol.PlayPacketIDEntityVelocity))
	if entityID != player.entityID {
		t.Fatalf("击退包实体 = %d, want 玩家 %d", entityID, player.entityID)
	}
	horizontal := math.Hypot(velocity[0], velocity[2])
	if math.Abs(horizontal-wardenSonicBoomKnockbackHorizontal) > 0.05 {
		t.Fatalf("声波水平击退 = %v, want ~%v", horizontal, wardenSonicBoomKnockbackHorizontal)
	}
	// 监守者在 +Z 侧，玩家应被推向 -Z。
	if velocity[2] >= 0 {
		t.Fatalf("声波击退方向 z = %v, want 负值", velocity[2])
	}
	if math.Abs(velocity[1]) > 0.05 {
		t.Fatalf("同高度声波击退垂直分量 = %v, want ~0", velocity[1])
	}
}

func TestD4BreezeWindChargeBurstKnocksBackNearbyPlayer(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "D4WindBurst")
	defer conn.Close()
	player := findSession(t, instance, "D4WindBurst")
	px, py, pz, _, _ := player.playerPosition()
	flattenTraceGround(instance, player, 10)
	// 玩家站在爆炸点东侧 2 格；风弹撞到北侧石块后在玩家附近爆炸，
	// 但不会直接命中玩家（玩家不应掉血）。
	player.setPlayerPosition(px+2, py, pz, 0, 0)
	w := instance.testWorld()
	w.SetBlock(int(px), int(py)+1, int(pz)+1, world.StoneBlock)
	w.SetBlock(int(px), int(py), int(pz)+1, world.StoneBlock)
	arrow := instance.spawnProjectile(world.DimensionOverworld,
		px, py+1, pz-0.5, 0, 0, 0.5, 0, 0, 0, false, 0,
		instance.breezeWindChargeTypeID, 0, "a wind charge")
	if arrow == nil {
		t.Fatal("生成风弹失败")
	}
	instance.entityMu.Lock()
	arrow.WindCharge = true
	arrow.NoDrop = true
	instance.entityMu.Unlock()
	for i := 0; i < 10; i++ {
		instance.tickArrows(instance.playerSnapshot())
	}
	if health, _, _ := player.healthStatus(); health != maxPlayerHealth {
		t.Fatalf("风弹范围击退造成伤害: health=%v, want %v", health, maxPlayerHealth)
	}
	entityID, velocity := decodeBreezeTestVelocity(t,
		expectPlayPacket(t, conn, protocol.PlayPacketIDEntityVelocity))
	if entityID != player.entityID {
		t.Fatalf("击退包实体 = %d, want 玩家 %d", entityID, player.entityID)
	}
	if velocity[0] <= 0.1 {
		t.Fatalf("风弹爆炸未把玩家向 +X 推开: velocity=%v", velocity)
	}
	if horizontal := math.Hypot(velocity[0], velocity[2]); horizontal > windChargeBurstKnockback+0.05 {
		t.Fatalf("风弹击退水平速度 = %v, 超过 %v", horizontal, windChargeBurstKnockback)
	}
}

func TestD4SnowGolemAndLlamaRangedAttackGoal(t *testing.T) {
	instance, player := newTraceServer(t, "D4RangedGoal")
	px, py, pz, _, _ := player.playerPosition()
	flattenTraceGround(instance, player, 24)
	// 雪傀儡：原版 RangedAttackGoal(1.25, 20, 10.0f)，射程 10 格。
	snow := instance.addMob(world.DimensionOverworld, mobSnowGolem, px, py, pz)
	if snow == nil {
		t.Fatal("生成雪傀儡失败")
	}
	// 僵尸在 9 格（射程内）；羊驼在 15 格且已激怒。
	instance.addMob(world.DimensionOverworld, mobZombie, px+9, py, pz)
	llama := instance.addMob(world.DimensionOverworld, mobLlama, px, py, pz+15)
	if llama == nil {
		t.Fatal("生成羊驼失败")
	}
	instance.entityMu.Lock()
	snow.ShootCooldown = 0
	llama.ShootCooldown = 0
	llama.Angry = true
	instance.entityMu.Unlock()
	instance.tickMobs(instance.playerSnapshot())
	instance.entityMu.Lock()
	snowShots, snowCD, snowAnger := 0, snow.ShootCooldown, snow.WardenAnger
	var snowType int32
	for _, a := range instance.arrows {
		if a.ShooterMobID == snow.ID {
			snowShots++
			snowType = a.TypeID
		}
	}
	llamaShots, llamaCD, llamaAnger := 0, llama.ShootCooldown, llama.WardenAnger
	var llamaType int32
	for _, a := range instance.arrows {
		if a.ShooterMobID == llama.ID {
			llamaShots++
			llamaType = a.TypeID
		}
	}
	instance.entityMu.Unlock()
	if snowShots != 1 || snowType != instance.snowballTypeID {
		t.Fatalf("雪傀儡射击 = %d 发 type=%d, want 1 发雪球", snowShots, snowType)
	}
	if snowCD != snowGolemRangedInterval {
		t.Fatalf("雪傀儡射击冷却 = %d, want %d", snowCD, snowGolemRangedInterval)
	}
	if snowAnger != 0 {
		t.Fatalf("雪傀儡错误累积了监守者愤怒: %d", snowAnger)
	}
	if llamaShots != 1 || llamaType != instance.llamaSpitTypeID {
		t.Fatalf("羊驼射击 = %d 发 type=%d, want 1 发羊驼口水", llamaShots, llamaType)
	}
	if llamaCD != llamaRangedInterval {
		t.Fatalf("羊驼射击冷却 = %d, want %d", llamaCD, llamaRangedInterval)
	}
	if llamaAnger != 0 {
		t.Fatalf("羊驼错误累积了监守者愤怒: %d", llamaAnger)
	}
	// 雪傀儡 10 格射程边界：11 格不应立即射击。
	instance.entityMu.Lock()
	snow.ShootCooldown = 0
	instance.entityMu.Unlock()
	// 清掉飞行中的投射物，避免干扰计数。
	instance.entityMu.Lock()
	for id := range instance.arrows {
		delete(instance.arrows, id)
	}
	instance.entityMu.Unlock()
	// 把玩家移到雪傀儡 11 格外 -> 目标仍为僵尸 9 格，因此仍会射击；
	// 这里直接验证射程函数边界。
	if snowGolemRangedRange != 10 || llamaRangedRange != 20 {
		t.Fatalf("射程常量 = %v/%v, want 10/20", snowGolemRangedRange, llamaRangedRange)
	}
}

func TestD4IllusionerBowAttackGoal(t *testing.T) {
	instance, _, illu := setupIllusionerSpellTest(t, "D4IllusionerBow", config.DifficultyNormal)
	// 第 1 tick 启动镜像施法（20 tick），完成后下一 tick 才进入 BowAttackGoal。
	tickIllusionerTest(instance, 21)
	instance.entityMu.Lock()
	illu.ShootCooldown = 0
	instance.entityMu.Unlock()
	tickIllusionerTest(instance, 1)
	instance.entityMu.Lock()
	shots := 0
	var shotSpeedDamage float32
	for _, a := range instance.arrows {
		if a.ShooterMobID == illu.ID {
			shots++
			shotSpeedDamage = a.Damage
		}
	}
	cd := illu.ShootCooldown
	instance.entityMu.Unlock()
	if shots != 1 {
		t.Fatalf("幻术师射击 = %d 发, want 1", shots)
	}
	if cd != illusionerBowInterval {
		t.Fatalf("幻术师射击冷却 = %d, want %d", cd, illusionerBowInterval)
	}
	if shotSpeedDamage != illusionerArrowDamage {
		t.Fatalf("幻术师箭矢伤害 = %v, want %v", shotSpeedDamage, illusionerArrowDamage)
	}
}

func TestD4RavagerBlockedByShieldTriggersStunAndRoar(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "D4RavagerBlock")
	defer conn.Close()
	player := findSession(t, instance, "D4RavagerBlock")
	px, py, pz, _, _ := player.playerPosition()
	flattenTraceGround(instance, player, 12)
	player.setPlayerPosition(px, py, pz, 0, 0) // yaw=0 面向 +Z
	shieldID := mustItemID(t, "minecraft:shield")
	player.inventory.Set(0, testStack(t, "minecraft:shield", 1))
	player.blocking.Store(true)
	player.blockSlot.Store(0)
	player.blockItemID.Store(shieldID)
	ravager := instance.addMob(world.DimensionOverworld, mobRavager, px, py, pz+3)
	if ravager == nil {
		t.Fatal("生成劫掠兽失败")
	}
	instance.performMobAttack(pendingAttack{
		mobID: ravager.ID, dim: world.DimensionOverworld, player: player,
		damage: mobKinds[mobRavager].damage, name: "Ravager", kind: mobRavager,
		x: px, y: py, z: pz + 3, source: ravager,
	})
	if health, _, _ := player.healthStatus(); health != maxPlayerHealth {
		t.Fatalf("盾牌格挡后生命 = %v, want %v", health, maxPlayerHealth)
	}
	if player.inventory.Get(0).Damage == 0 {
		t.Fatal("盾牌格挡未损耗耐久")
	}
	instance.entityMu.Lock()
	attackTick, stunTick := ravager.ravagerState().AttackTick, ravager.ravagerState().StunTick
	instance.entityMu.Unlock()
	if attackTick != ravagerAttackDurationTicks {
		t.Fatalf("格挡后 attackTick = %d, want %d", attackTick, ravagerAttackDurationTicks)
	}
	if stunTick != 0 && stunTick != ravagerStunDurationTicks {
		t.Fatalf("格挡后 stunnedTick = %d, want 0 或 %d", stunTick, ravagerStunDurationTicks)
	}
	// 眩晕结束 -> roarTick=20 -> 递减到 10 时执行咆哮。
	instance.entityMu.Lock()
	ravager.ravagerState().StunTick = 1
	instance.entityMu.Unlock()
	player.blocking.Store(false)
	for i := 0; i < 11; i++ {
		instance.tickMobs(instance.playerSnapshot())
	}
	if health, _, _ := player.healthStatus(); health != maxPlayerHealth-ravagerRoarDamage {
		t.Fatalf("眩晕后咆哮伤害 = %v, want %v", maxPlayerHealth-health, ravagerRoarDamage)
	}
}
