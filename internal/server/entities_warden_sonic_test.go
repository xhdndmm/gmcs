//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// wardenShootCooldown 在 entityMu 下读取监守者的声波倒计时：tick 会写该字段。
func wardenShootCooldown(instance *Server, warden *mob) int {
	instance.entityMu.Lock()
	defer instance.entityMu.Unlock()
	return warden.ShootCooldown
}

// spawnWardenForSonicBoom 生成一台测试服务器，在玩家正南 distance 格处放置
// 监守者，并清空两者之间的走廊（attackPathClear 需要净空）。
func spawnWardenForSonicBoom(t *testing.T, name string, distance int) (*Server, *session, *mob) {
	t.Helper()
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, name)
	// 自然恢复会持续回血，让生命值断言不确定。
	instance.rules.naturalRegeneration.Store(false)
	player := findSession(t, instance, name)
	px, py, pz := instance.spawnPositionFor(world.DimensionOverworld)
	baseX, baseZ := int(math.Floor(px)), int(math.Floor(pz))
	clearCorridor(instance, baseX, int(math.Floor(py))-1, baseZ, 1, distance+2)
	warden := instance.addMob(world.DimensionOverworld, mobWarden, px, py, pz+float64(distance))
	if warden == nil {
		t.Fatal("spawn warden failed")
	}
	return instance, player, warden
}

// TestWardenSonicBoomRange 验证声波射程：水平 15 格内（且超出近战距离）、
// 垂直 20 格内才可攻击。
func TestWardenSonicBoomRange(t *testing.T) {
	cases := []struct {
		horizontal, vertical float64
		want                 bool
	}{
		{3.1, 0, true},     // 近战距离外、水平射程内
		{15, 0, true},      // 水平射程边界（含）
		{15.1, 0, false},   // 超出水平射程
		{10, 20, true},     // 垂直射程边界（含）
		{10, 20.5, false},  // 超出垂直射程
		{10, -20.5, false}, // 垂直射程按绝对值判定
		{3, 0, false},      // 近战距离内交给近战
		{10, 0, true},      // 普通远距离目标
	}
	for _, tc := range cases {
		if got := wardenSonicBoomInRange(tc.horizontal, tc.vertical); got != tc.want {
			t.Fatalf("wardenSonicBoomInRange(%v, %v) = %v, 期望 %v",
				tc.horizontal, tc.vertical, got, tc.want)
		}
	}
}

// TestWardenSonicBoomCharge 验证声波需要 34 tick 蓄力：蓄力期间不结算伤害，
// 蓄力完成的 tick 命中造成固定 10 点伤害并施加黑暗。
func TestWardenSonicBoomCharge(t *testing.T) {
	instance, player, warden := spawnWardenForSonicBoom(t, "WardenCharge", 10)
	if cooldown := wardenShootCooldown(instance, warden); cooldown != wardenSonicBoomChargeTicks {
		t.Fatalf("生成的监守者蓄力倒计时 = %d, 期望 %d", cooldown, wardenSonicBoomChargeTicks)
	}
	for i := 0; i < wardenSonicBoomChargeTicks-1; i++ {
		instance.tick()
	}
	if health, _, _ := player.healthStatus(); health != maxPlayerHealth {
		t.Fatalf("蓄力未完成就造成了伤害: health=%v", health)
	}
	if cooldown := wardenShootCooldown(instance, warden); cooldown != 1 {
		t.Fatalf("蓄力最后一 tick 的倒计时 = %d, 期望 1", cooldown)
	}
	instance.tick()
	if health, _, _ := player.healthStatus(); health != maxPlayerHealth-wardenSonicBoomDamage {
		t.Fatalf("声波命中后生命 = %v, 期望 %v", health, maxPlayerHealth-wardenSonicBoomDamage)
	}
	if !player.hasEffect(registry.MobEffectDarkness) {
		t.Fatal("声波命中没有施加黑暗")
	}
}

// TestWardenSonicBoomCooldown 验证发射后 100 tick 周期（60 tick 行为时长 +
// 40 tick 冷却）内不再发射，周期结束后重新发射。
func TestWardenSonicBoomCooldown(t *testing.T) {
	instance, player, warden := spawnWardenForSonicBoom(t, "WardenCooldown", 10)
	warden.ShootCooldown = 0 // 视为已蓄力完成，下一 tick 发射。
	instance.tick()
	if health, _, _ := player.healthStatus(); health != maxPlayerHealth-wardenSonicBoomDamage {
		t.Fatalf("声波命中后生命 = %v, 期望 %v", health, maxPlayerHealth-wardenSonicBoomDamage)
	}
	if cooldown := wardenShootCooldown(instance, warden); cooldown != wardenSonicBoomCycleTicks {
		t.Fatalf("发射后倒计时 = %d, 期望 %d", cooldown, wardenSonicBoomCycleTicks)
	}
	// 周期内倒计时每 tick 只减 1；一旦重置说明又发射了一枚声波。
	for remaining := wardenSonicBoomCycleTicks - 1; remaining >= 1; remaining-- {
		instance.tick()
		if cooldown := wardenShootCooldown(instance, warden); cooldown != remaining {
			t.Fatalf("周期内倒计时 = %d, 期望 %d", cooldown, remaining)
		}
	}
	if health, _, _ := player.healthStatus(); health != maxPlayerHealth-wardenSonicBoomDamage {
		t.Fatalf("冷却期间受到额外伤害: health=%v", health)
	}
	// 回满生命并清除墙钟受击无敌帧：测试用手动 tick 快速推进 100 tick，
	// 实际耗时可能仍小于 playerHurtCooldown（0.5 秒），不清除会让第二枚
	// 声波被误判为无敌帧内而静默丢失。
	player.stateMu.Lock()
	player.health = maxPlayerHealth
	player.stateMu.Unlock()
	clearHurtCooldown(player)
	instance.tick()
	if cooldown := wardenShootCooldown(instance, warden); cooldown != wardenSonicBoomCycleTicks {
		t.Fatalf("周期结束后倒计时 = %d, 期望重新开始 %d", cooldown, wardenSonicBoomCycleTicks)
	}
	if health, _, _ := player.healthStatus(); health != maxPlayerHealth-wardenSonicBoomDamage {
		t.Fatalf("第二枚声波命中后生命 = %v, 期望 %v", health, maxPlayerHealth-wardenSonicBoomDamage)
	}
}

// TestWardenSonicBoomOutOfRange 验证目标超出射程时不发射、不伤害，且蓄力
// 倒计时不推进。
func TestWardenSonicBoomOutOfRange(t *testing.T) {
	instance, player, warden := spawnWardenForSonicBoom(t, "WardenOutOfRange", 17)
	warden.ShootCooldown = 0 // 即使已蓄力完成，射程外也不发射。
	instance.tick()
	if health, _, _ := player.healthStatus(); health != maxPlayerHealth {
		t.Fatalf("射程外的声波造成了伤害: health=%v", health)
	}
	if player.hasEffect(registry.MobEffectDarkness) {
		t.Fatal("射程外的声波施加了黑暗")
	}
	if cooldown := wardenShootCooldown(instance, warden); cooldown != 0 {
		t.Fatalf("射程外的蓄力倒计时被推进: %d", cooldown)
	}
}

// TestWardenSonicBoomIgnoresArmor 验证声波伤害类型是 minecraft:sonic_boom：
// 它属于 bypasses_armor/bypasses_enchantments 标签，护甲与保护附魔都不减伤。
func TestWardenSonicBoomIgnoresArmor(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	instance, _ := joinServer(t, cfg, "WardenArmor")
	player := findSession(t, instance, "WardenArmor")
	chestplate, err := item.FromName("minecraft:diamond_chestplate", 1)
	if err != nil {
		t.Fatalf("diamond chestplate: %v", err)
	}
	player.inventory.Set(item.SlotChest, chestplate)
	sonicBoomID := wardenSonicBoomDamageTypeID(instance.magicDamageTypeID)
	if sonicBoomID == instance.magicDamageTypeID {
		t.Fatal("damage_type 注册表缺少 minecraft:sonic_boom")
	}
	if damage, armorDamage := instance.computePlayerDamage(player, wardenSonicBoomDamage, sonicBoomID); damage != wardenSonicBoomDamage || armorDamage != 0 {
		t.Fatalf("护甲减免了声波伤害: damage=%v armorDamage=%v", damage, armorDamage)
	}
	mobAttackDamage, _ := instance.computePlayerDamage(player, wardenSonicBoomDamage, instance.mobAttackDamageTypeID)
	if mobAttackDamage >= wardenSonicBoomDamage {
		t.Fatalf("对照组普通攻击未被护甲减免: damage=%v", mobAttackDamage)
	}
}
