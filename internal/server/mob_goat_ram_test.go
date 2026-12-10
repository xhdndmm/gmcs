//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"net"
	"testing"
	"time"

	"gmcs/internal/config"
	"gmcs/internal/protocol"
	"gmcs/internal/world"
)

// 本文件覆盖山羊冲撞（Ram）：冲刺条件（3–8 格、视线畅通、可站立地面、
// 非水中、不在冷却内）、命中伤害与强击退、命中后的冷却，以及近距离走
// 普通近战、水中不冲撞。
//
// 数值依据：山羊近战伤害取自 mobKinds（damage = 2），冲撞按
// goatRamDamageMultiplier 放大到 4；击退由 goatRamKnockback 给出
// （水平 1.2–1.7、垂直 0.4–0.6，约为普通近战击退的两倍以上）。
// 这些常量都是近似值，未与原版 RamAttackGoal 逐 tick 对拍。

// newGoatRamTestServer 启动测试服务器，把出生点前方整平，并在玩家正前方
// distance 格处生成一只被激怒的山羊。
func newGoatRamTestServer(t *testing.T, name string, distance float64) (*Server, net.Conn, *session, *mob) {
	t.Helper()
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, name)
	player := findSession(t, instance, name)
	px, py, pz := instance.spawnPositionFor(world.DimensionOverworld)
	clearCorridor(instance, int(math.Floor(px)), int(math.Floor(py))-1, int(math.Floor(pz)), 1, 12)
	goat := instance.addMob(world.DimensionOverworld, mobGoat, px, py, pz+distance)
	if goat == nil {
		t.Fatal("spawn goat failed")
	}
	instance.entityMu.Lock()
	goat.Angry = true // 中立生物受击后才会主动冲撞
	instance.entityMu.Unlock()
	return instance, conn, player, goat
}

// waitForGoatHit 逐 tick 推进直到玩家掉血，返回一次命中的掉血量。
func waitForGoatHit(t *testing.T, instance *Server, player *session, maxTicks int) float32 {
	t.Helper()
	for i := 0; i < maxTicks; i++ {
		before, _, _ := player.healthStatus()
		instance.tick()
		after, _, _ := player.healthStatus()
		if after < before {
			return before - after
		}
	}
	t.Fatalf("goat did not hit the player within %d ticks", maxTicks)
	return 0
}

// TestGoatRamStepConditions 验证冲刺状态机：3–8 格内开始冲刺并累加蓄力，
// 冲刺开始后贴身保持到命中；距离过远/过近、视线受阻、垂直差过大、冷却中、
// 水中或脚下无地面时不冲刺。
func TestGoatRamStepConditions(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "GoatRamCond")
	w := instance.testWorld()
	px, py, pz := instance.spawnPositionFor(world.DimensionOverworld)
	clearCorridor(instance, int(math.Floor(px)), int(math.Floor(py))-1, int(math.Floor(pz)), 1, 10)
	goat := &mob{Kind: mobGoat, Dim: world.DimensionOverworld, X: px, Y: py, Z: pz}

	if !mobOnStandableGround(w, goat) {
		t.Fatal("整平后的出生点应判定为可站立地面")
	}
	// 3–8 格：进入冲刺并累计蓄力。
	goatRamStep(w, goat, 5, py, true)
	if !goat.Ramming || goat.RamChargeTicks != 1 {
		t.Fatalf("5 格处 ramp = (%v, %d), want (true, 1)", goat.Ramming, goat.RamChargeTicks)
	}
	// 冲刺已开始：贴近到攻击距离内仍保持冲刺，直到命中由调用方结算。
	goatRamStep(w, goat, goatRamMinRange/2, py, true)
	if !goat.Ramming || goat.RamChargeTicks != 2 {
		t.Fatalf("冲刺中贴身 ramp = (%v, %d), want (true, 2)", goat.Ramming, goat.RamChargeTicks)
	}

	reset := func() {
		goat.Ramming = false
		goat.RamChargeTicks = 0
		goat.RamCooldown = 0
	}
	reset()
	// 已经贴身（<3 格）且未冲刺：不启动新的冲撞，交给普通近战。
	goatRamStep(w, goat, goatRamMinRange-0.5, py, true)
	if goat.Ramming || goat.RamChargeTicks != 0 {
		t.Fatalf("近距离 ramp = (%v, %d), want (false, 0)", goat.Ramming, goat.RamChargeTicks)
	}
	// 超出 8 格：不冲刺。
	goatRamStep(w, goat, goatRamMaxRange+0.5, py, true)
	if goat.Ramming {
		t.Fatal("超出最大冲撞距离仍在冲刺")
	}
	// 视线受阻：不冲刺。
	goatRamStep(w, goat, 5, py, false)
	if goat.Ramming {
		t.Fatal("视线受阻仍在冲刺")
	}
	// 垂直差超过攻击垂直范围：不冲刺。
	goatRamStep(w, goat, 5, py+mobAttackVerticalRange, true)
	if goat.Ramming {
		t.Fatal("目标高低差过大仍在冲刺")
	}
	// 冷却中：不冲刺。
	goat.RamCooldown = goatRamCooldownTicks
	goatRamStep(w, goat, 5, py, true)
	if goat.Ramming {
		t.Fatal("冷却中仍在冲刺")
	}
	// 冷却结束：恢复冲刺。
	goat.RamCooldown = 0
	goatRamStep(w, goat, 5, py, true)
	if !goat.Ramming {
		t.Fatal("冷却结束后应恢复冲刺")
	}
	reset()

	// 水中：脚部与头部是水时不冲刺，也不算可站立地面。
	x, y, z := int(math.Floor(px)), int(math.Floor(py)), int(math.Floor(pz))
	for _, dy := range [...]int{0, 1} {
		if !w.SetBlock(x, y+dy, z, world.WaterBlock) {
			t.Fatalf("放置水失败：(%d, %d, %d)", x, y+dy, z)
		}
	}
	if mobOnStandableGround(w, goat) {
		t.Fatal("水中的山羊不应判定为可站立地面")
	}
	goatRamStep(w, goat, 5, py, true)
	if goat.Ramming || goat.RamChargeTicks != 0 {
		t.Fatalf("水中 ramp = (%v, %d), want (false, 0)", goat.Ramming, goat.RamChargeTicks)
	}
	// 脚下无支撑（脚下格改为空气）同样不冲刺。
	if !w.SetBlock(x, y, z, world.AirBlock) || !w.SetBlock(x, y+1, z, world.AirBlock) ||
		!w.SetBlock(x, y-1, z, world.AirBlock) {
		t.Fatal("清空脚下方块失败")
	}
	if mobOnStandableGround(w, goat) {
		t.Fatal("脚下无支撑不应判定为可站立地面")
	}
	goatRamStep(w, goat, 5, py, true)
	if goat.Ramming {
		t.Fatal("脚下无支撑仍在冲刺")
	}
}

// TestGoatRamHitsHarderAndKnocksBack 验证冲刺中的山羊命中玩家：伤害为普通
// 攻击的 goatRamDamageMultiplier 倍（2 → 4）、下发强击退速度包，并写入
// 冲撞冷却（下一 tick 起递减）。
func TestGoatRamHitsHarderAndKnocksBack(t *testing.T) {
	instance, conn, player, goat := newGoatRamTestServer(t, "GoatRam", 6)

	damage := waitForGoatHit(t, instance, player, 200)
	wantDamage := mobKinds[mobGoat].damage * goatRamDamageMultiplier
	if math.Abs(float64(damage-wantDamage)) > 0.01 {
		t.Fatalf("冲撞伤害 = %v, want %v（普通近战 %v）", damage, wantDamage, mobKinds[mobGoat].damage)
	}

	instance.entityMu.Lock()
	cooldown, ramming := goat.RamCooldown, goat.Ramming
	instance.entityMu.Unlock()
	if cooldown <= 0 || cooldown > goatRamCooldownTicks {
		t.Fatalf("冲撞后冷却 = %d, want (0, %d]", cooldown, goatRamCooldownTicks)
	}
	if ramming {
		t.Fatal("冲撞命中后仍在冲刺")
	}

	// 强击退以 Set Entity Motion 包下发：水平 1.2–1.7、垂直 0.4–0.6，
	// 方向沿“远离山羊”（山羊在 +Z 侧，击退为 -Z）。
	entityID, velocity := decodeBreezeTestVelocity(t,
		expectPlayPacket(t, conn, protocol.PlayPacketIDEntityVelocity))
	if entityID != player.entityID {
		t.Fatalf("velocity packet entity = %d, want player %d", entityID, player.entityID)
	}
	horizontal := math.Hypot(velocity[0], velocity[2])
	if horizontal < 1.15 || horizontal > 1.75 {
		t.Fatalf("冲撞击退水平 = %v, want 1.2–1.7", horizontal)
	}
	if velocity[1] < 0.35 || velocity[1] > 0.65 {
		t.Fatalf("冲撞击退垂直 = %v, want 0.4–0.6", velocity[1])
	}
	if velocity[2] > -1.0 {
		t.Fatalf("冲撞击退 z = %v, want ~-1.2（远离 +Z 侧的山羊）", velocity[2])
	}
}

// TestGoatRamCooldownBlocksSecondRam 验证冲撞后的冷却：冷却内山羊不再冲刺，
// 后续每次命中都是普通伤害，且冷却随 tick 递减。
func TestGoatRamCooldownBlocksSecondRam(t *testing.T) {
	instance, _, player, goat := newGoatRamTestServer(t, "GoatRamCooldown", 6)

	damage := waitForGoatHit(t, instance, player, 200)
	if want := mobKinds[mobGoat].damage * goatRamDamageMultiplier; math.Abs(float64(damage-want)) > 0.01 {
		t.Fatalf("first hit = %v, want ram damage %v", damage, want)
	}

	instance.entityMu.Lock()
	cooldownAfterHit := goat.RamCooldown
	instance.entityMu.Unlock()
	if cooldownAfterHit <= 0 {
		t.Fatalf("冲撞后未写入冷却：%d", cooldownAfterHit)
	}

	// 冷却内（60 tick < goatRamCooldownTicks）只允许普通近战伤害。
	// 玩家受伤有 0.5 秒（真实时间）无敌帧，逐次观测伤害前需要清空；饥饿值
	// 压到恢复阈值以下，避免自然恢复把生命值抵消掉。
	player.stateMu.Lock()
	player.food = 5
	player.saturation = 0
	player.stateMu.Unlock()
	hits := 0
	for i := 0; i < 60; i++ {
		instance.entityMu.Lock()
		ramming, cooldown := goat.Ramming, goat.RamCooldown
		instance.entityMu.Unlock()
		if cooldown <= 0 {
			t.Fatalf("冷却提前结束：tick %d, 剩余 %d", i, cooldown)
		}
		if ramming {
			t.Fatalf("冷却内山羊仍在冲刺：tick %d, 剩余 %d", i, cooldown)
		}
		player.stateMu.Lock()
		player.lastHurt = time.Time{}
		player.stateMu.Unlock()
		before, _, _ := player.healthStatus()
		instance.tick()
		after, _, _ := player.healthStatus()
		if after >= before {
			continue
		}
		hits++
		if drop := before - after; math.Abs(float64(drop-mobKinds[mobGoat].damage)) > 0.01 {
			t.Fatalf("冷却内命中伤害 = %v, want %v（普通近战）", drop, mobKinds[mobGoat].damage)
		}
	}
	if hits == 0 {
		t.Fatal("冷却内山羊没有继续普通近战")
	}
	instance.entityMu.Lock()
	finalCooldown := goat.RamCooldown
	instance.entityMu.Unlock()
	if finalCooldown >= cooldownAfterHit {
		t.Fatalf("冷却未随 tick 递减：%d → %d", cooldownAfterHit, finalCooldown)
	}
}

// TestGoatMeleeWhenClose 验证贴身山羊走普通近战：不进入冲刺、伤害为
// stats.damage、不写冲撞冷却。
func TestGoatMeleeWhenClose(t *testing.T) {
	instance, _, player, goat := newGoatRamTestServer(t, "GoatMelee", 1.5)

	damage := waitForGoatHit(t, instance, player, 60)
	if want := mobKinds[mobGoat].damage; math.Abs(float64(damage-want)) > 0.01 {
		t.Fatalf("近距离近战伤害 = %v, want %v", damage, want)
	}
	instance.entityMu.Lock()
	ramming, charge, cooldown := goat.Ramming, goat.RamChargeTicks, goat.RamCooldown
	instance.entityMu.Unlock()
	if ramming || charge != 0 {
		t.Fatalf("近距离不应冲刺：ramp = (%v, %d)", ramming, charge)
	}
	if cooldown != 0 {
		t.Fatalf("近距离近战不应写入冲撞冷却：%d", cooldown)
	}
}

// TestGoatDoesNotRamInWater 验证水中的山羊不冲撞：即使距离、视线都满足，
// 冲刺状态也不会启动，玩家只会在贴身后受到普通近战伤害。
func TestGoatDoesNotRamInWater(t *testing.T) {
	instance, _, player, goat := newGoatRamTestServer(t, "GoatWater", 6)
	w := instance.testWorld()
	x, y, z := int(math.Floor(goat.X)), int(math.Floor(goat.Y)), int(math.Floor(goat.Z))
	// 山羊周围铺一小片水（脚部与身体两格），保证它在观察窗口内都在水中。
	for dx := -1; dx <= 1; dx++ {
		for dz := -2; dz <= 2; dz++ {
			for dy := 0; dy <= 1; dy++ {
				if !w.SetBlock(x+dx, y+dy, z+dz, world.WaterBlock) {
					t.Fatalf("放置水失败：(%d, %d, %d)", x+dx, y+dy, z+dz)
				}
			}
		}
	}
	for i := 0; i < 5; i++ {
		instance.tick()
		instance.entityMu.Lock()
		ramming, charge := goat.Ramming, goat.RamChargeTicks
		instance.entityMu.Unlock()
		if ramming || charge != 0 {
			t.Fatalf("水中的山羊开始冲刺：tick %d, ramp = (%v, %d)", i, ramming, charge)
		}
	}
	if health, _, _ := player.healthStatus(); health < maxPlayerHealth {
		t.Fatalf("水中的山羊在观察窗口内不应命中玩家：health = %v", health)
	}
}
