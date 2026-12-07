//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/world"
)

// TestThrowSnowballConsumesAndSpawnsProjectile 验证雪球使用路径：沿视线生成
// 投射物、类型/标记正确、消耗 1 个物品且命中后不掉落可拾取实体。
func TestThrowSnowballConsumesAndSpawnsProjectile(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "Snowballer")
	player := findSession(t, instance, "Snowballer")
	stack, err := item.FromName("minecraft:snowball", 16)
	if err != nil {
		t.Fatal(err)
	}
	slot := player.selectedHotbarSlot()
	player.inventory.Set(slot, stack)

	instance.handleUseItem(player, 0)

	if got := player.inventory.Get(slot); got.Count != 15 {
		t.Fatalf("雪球数量 = %d, want 15", got.Count)
	}
	instance.entityMu.Lock()
	arrows := make([]*arrowEntity, 0, len(instance.arrows))
	for _, arrow := range instance.arrows {
		arrows = append(arrows, arrow)
	}
	instance.entityMu.Unlock()
	if len(arrows) != 1 {
		t.Fatalf("投射物数量 = %d, want 1", len(arrows))
	}
	projectile := arrows[0]
	if !projectile.Snowball || projectile.Egg || !projectile.NoDrop {
		t.Fatalf("雪球标记 = snowball:%v egg:%v noDrop:%v", projectile.Snowball, projectile.Egg, projectile.NoDrop)
	}
	if projectile.TypeID != instance.snowballTypeID || projectile.OwnerID != player.entityID {
		t.Fatalf("投射物 type=%d owner=%d", projectile.TypeID, projectile.OwnerID)
	}
}

// TestHatchEggSpawnsBabyChickens 验证鸡蛋孵化概率路径会生成幼年鸡。
// 单次概率 1/8，循环 300 次几乎必然至少生成一只。
func TestHatchEggSpawnsBabyChickens(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "Hatcher")
	before := 0
	instance.entityMu.Lock()
	before = len(instance.mobs)
	instance.entityMu.Unlock()
	for i := 0; i < 300; i++ {
		instance.hatchEgg(world.DimensionOverworld, 0.5, float64(world.FlatGroundLevel+1), 0.5)
	}
	instance.entityMu.Lock()
	chickens := 0
	nonBaby := 0
	for _, m := range instance.mobs {
		if m.Kind != mobChicken {
			continue
		}
		chickens++
		if !m.Baby {
			nonBaby++
		}
	}
	total := len(instance.mobs)
	instance.entityMu.Unlock()
	if chickens == 0 {
		t.Fatal("300 次孵化未生成任何鸡")
	}
	if nonBaby != 0 {
		t.Fatalf("孵化出 %d 只成年鸡，期望全部幼年", nonBaby)
	}
	if total <= before {
		t.Fatalf("生物表未增长: before=%d after=%d", before, total)
	}
}

// TestSnowballOnlyDamagesBlaze 验证雪球伤害规则：烈焰人受 3 点，普通生物 0 点
// 但仍进入受伤流程（受伤动画/仇恨）。
func TestSnowballOnlyDamagesBlaze(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "SnowballFight")
	y := float64(world.FlatGroundLevel + 1)
	blaze := instance.addMob(world.DimensionOverworld, mobBlaze, 0.5, y, 0.5)
	zombie := instance.addMob(world.DimensionOverworld, mobZombie, 3.5, y, 0.5)
	if blaze == nil || zombie == nil {
		t.Fatal("生成测试生物失败")
	}
	blazeHealth := blaze.Health
	zombieHealth := zombie.Health
	for _, target := range []*mob{blaze, zombie} {
		projectile := instance.spawnProjectile(world.DimensionOverworld,
			target.X, target.Y+0.9, target.Z, 0, 0, 0, 0, 0, 0, false, 0,
			instance.snowballTypeID, 0, "a snowball")
		if projectile == nil {
			t.Fatal("生成雪球投射物失败")
		}
		instance.entityMu.Lock()
		projectile.Snowball = true
		projectile.NoDrop = true
		instance.entityMu.Unlock()
	}
	instance.tickArrows(nil)
	instance.entityMu.Lock()
	blazeAfter := blaze.Health
	zombieAfter := zombie.Health
	zombieHurt := zombie.HurtCooldown
	instance.entityMu.Unlock()
	if got := blazeHealth - blazeAfter; got != 3 {
		t.Fatalf("烈焰人受伤 = %v, want 3", got)
	}
	if zombieAfter != zombieHealth {
		t.Fatalf("僵尸受伤 = %v, want 0（生命 %v → %v）", zombieHealth-zombieAfter, zombieHealth, zombieAfter)
	}
	if zombieHurt <= 0 {
		t.Fatal("僵尸未进入受伤流程（HurtCooldown 未设置）")
	}
}

// TestZeroDamageDoesNotAddExhaustion 验证 0 伤害命中（雪球/鸡蛋）不会积累
// 饥饿疲劳度；仍会进入受伤动画/无敌帧流程。
func TestZeroDamageDoesNotAddExhaustion(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "SnowHit")
	player := findSession(t, instance, "SnowHit")
	player.stateMu.Lock()
	before := player.exhaustion
	player.stateMu.Unlock()
	position := [3]float64{1, 64, 1}
	if !instance.damagePlayer(player, 0, "a snowball", 9999, instance.arrowDamageTypeID, &position) {
		t.Fatal("0 伤害命中应进入受伤流程")
	}
	player.stateMu.Lock()
	after := player.exhaustion
	player.stateMu.Unlock()
	if after != before {
		t.Fatalf("0 伤害后疲劳度 %v → %v，期望不变", before, after)
	}
}
