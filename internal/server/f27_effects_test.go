//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// f27EffectExhaustion 读取玩家的疲劳度（测试辅助）。
func f27EffectExhaustion(player *session) float32 {
	player.stateMu.Lock()
	defer player.stateMu.Unlock()
	return player.exhaustion
}

// f27EffectTestServer 创建关闭自然生成与天气的测试服务器。
func f27EffectTestServer(t *testing.T, name string) *Server {
	t.Helper()
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, name)
	return instance
}

// f27EffectAddMob 在指定坐标生成一只生物，失败时终止测试。
func f27EffectAddMob(t *testing.T, instance *Server, kind mobKind, x, y, z float64) *mob {
	t.Helper()
	m := instance.addMob(world.DimensionOverworld, kind, x, y, z)
	if m == nil {
		t.Fatalf("生成生物 %d 失败", kind)
	}
	return m
}

// f27EffectPotionEnv 构造生物药水效果结算环境。
func f27EffectPotionEnv(m *mob) mobEnvironment {
	return mobEnvironment{dim: m.Dim, kind: m.Kind, x: m.X, z: m.Z}
}

// TestF27EffectHungerDrainsExhaustion 验证饥饿效果按原版
// HungerMobEffect.applyEffectTick 每 tick 增加 0.005 × (amplifier+1) 疲劳度，
// 效果到期后停止。
func TestF27EffectHungerDrainsExhaustion(t *testing.T) {
	player := newTestSession([16]byte{0xF7, 0x01}, false)
	player.stateMu.Lock()
	player.health = maxPlayerHealth
	player.food = maxPlayerFood
	player.stateMu.Unlock()

	if packet := player.applyEffect(registry.MobEffectHunger, 5, 1, false); packet == nil {
		t.Fatal("饥饿效果未施加")
	}
	player.tickEffects()
	if got := f27EffectExhaustion(player); math.Abs(float64(got-0.01)) > 1e-6 {
		t.Fatalf("饥饿 II 一 tick 疲劳度 = %v, want 0.01", got)
	}
	for i := 0; i < 4; i++ {
		player.tickEffects()
	}
	if player.hasEffect(registry.MobEffectHunger) {
		t.Fatal("饥饿效果到期后仍存在")
	}
	before := f27EffectExhaustion(player)
	player.tickEffects()
	if got := f27EffectExhaustion(player); got != before {
		t.Fatalf("饥饿效果到期后疲劳度继续增加：%v -> %v", before, got)
	}
}

// TestF27EffectUndeadInvertsInstantPotions 验证 #minecraft:undead 生物的
// 瞬间治疗/瞬间伤害反转：治疗药水伤害僵尸，伤害药水治疗僵尸；牛等普通
// 生物保持原方向。
func TestF27EffectUndeadInvertsInstantPotions(t *testing.T) {
	instance := f27EffectTestServer(t, "F27UndeadPotion")
	x, y, z := instance.spawnPositionFor(world.DimensionOverworld)
	zombie := f27EffectAddMob(t, instance, mobZombie, x+2, y, z)
	cow := f27EffectAddMob(t, instance, mobCow, x+4, y, z)
	if !mobInvertedHealAndHarm(zombie) {
		t.Fatal("僵尸应属于 minecraft:undead 标签")
	}
	if mobInvertedHealAndHarm(cow) {
		t.Fatal("牛不应属于 minecraft:undead 标签")
	}

	instance.entityMu.Lock()
	zombie.Health = 10
	env := f27EffectPotionEnv(zombie)
	instance.applyPotionToMobLocked(zombie, registry.PotionHealing+1, &env)
	afterHealing := zombie.Health
	env = f27EffectPotionEnv(zombie)
	instance.applyPotionToMobLocked(zombie, registry.PotionHarming+1, &env)
	afterHarming := zombie.Health

	cow.Health = 4
	env = f27EffectPotionEnv(cow)
	instance.applyPotionToMobLocked(cow, registry.PotionHealing+1, &env)
	cowHealed := cow.Health
	env = f27EffectPotionEnv(cow)
	instance.applyPotionToMobLocked(cow, registry.PotionHarming+1, &env)
	cowHarmed := cow.Health
	instance.entityMu.Unlock()

	if afterHealing != 6 {
		t.Fatalf("治疗药水对僵尸的生命值 = %v, want 10-4=6", afterHealing)
	}
	if afterHarming != 12 {
		t.Fatalf("伤害药水对僵尸的生命值 = %v, want 6+6=12", afterHarming)
	}
	if cowHealed != 8 {
		t.Fatalf("治疗药水对牛的生命值 = %v, want 4+4=8", cowHealed)
	}
	if cowHarmed != 2 {
		t.Fatalf("伤害药水对牛的生命值 = %v, want 8-6=2", cowHarmed)
	}
}

// TestF27EffectLuckUnluckFishing 验证幸运/霉运效果按等级影响钓鱼总幸运值，
// 并参与原版 quality 权重；负幸运会提高 fish/junk、降低 treasure 权重。
func TestF27EffectLuckUnluckFishing(t *testing.T) {
	player := newTestSession([16]byte{0xF7, 0x03}, false)
	if got := player.fishingEffectLuck(); got != 0 {
		t.Fatalf("无幸运效果时的加成 = %d, want 0", got)
	}
	player.applyEffect(registry.MobEffectLuck, 200, 1, false) // 幸运 II
	if got := player.fishingEffectLuck(); got != 2 {
		t.Fatalf("幸运 II 的加成 = %d, want 2", got)
	}
	player.applyEffect(registry.MobEffectUnluck, 200, 0, false) // 霉运 I
	if got := player.fishingEffectLuck(); got != 1 {
		t.Fatalf("幸运 II + 霉运 I 的加成 = %d, want 1", got)
	}

	fish, junk, treasure := fishingCategoryWeights(player.fishingEffectLuck(), true)
	if fish != 84 || junk != 8 || treasure != 7 {
		t.Fatalf("总幸运 1 的权重 = %d/%d/%d, want 84/8/7", fish, junk, treasure)
	}
	// 海之眷顾 2 级 + 效果净值 1 = 3。
	fish, junk, treasure = fishingCategoryWeights(2+player.fishingEffectLuck(), true)
	if fish != 82 || junk != 4 || treasure != 11 {
		t.Fatalf("总幸运 3 的权重 = %d/%d/%d, want 82/4/11", fish, junk, treasure)
	}
	// 霉运 II（净幸运 -2）：weight+quality*luck 后每项下限 0。
	fish, junk, treasure = fishingCategoryWeights(-2, true)
	if fish != 87 || junk != 14 || treasure != 1 {
		t.Fatalf("总幸运 -2 的权重 = %d/%d/%d, want 87/14/1", fish, junk, treasure)
	}
	if fish, junk, treasure = fishingCategoryWeights(-10, true); fish != 95 || junk != 30 || treasure != 0 {
		t.Fatalf("总幸运 -10 的权重 = %d/%d/%d, want 95/30/0", fish, junk, treasure)
	}
	// 浮点 generic.luck（+0.5）：每项权重按原版 floor(weight+quality*luck) 计算。
	if fish, junk, treasure = fishingCategoryWeightsFloat(0.5, true); fish != 84 || junk != 9 || treasure != 6 {
		t.Fatalf("总幸运 0.5 的权重 = %d/%d/%d, want 84/9/6", fish, junk, treasure)
	}
	lucky := newTestSession([16]byte{0xF7, 0x09}, false)
	lucky.setAttributeBase(attrLuck, 0.5)
	lucky.applyEffect(registry.MobEffectUnluck, 200, 1, false) // 霉运 II
	if got := lucky.fishingLuckBonus(); got != -1.5 {
		t.Fatalf("luck 0.5 + 霉运 II = %v, want -1.5", got)
	}
}

// TestF27EffectSaturationRestoresFoodAndSaturation 验证饱和效果按原版
// SaturationMobEffect 的 FoodData.eat(level, 1.0F) 结算：饥饿值 +level，
// 饱和度 +2×level，并受饥饿值上限约束。
func TestF27EffectSaturationRestoresFoodAndSaturation(t *testing.T) {
	player := newTestSession([16]byte{0xF7, 0x04}, false)
	player.stateMu.Lock()
	player.health = 10
	player.food = 10
	player.saturation = 0
	player.stateMu.Unlock()

	_ = player.server.applyPotionEffects(player, []registry.PotionEffect{
		{ID: registry.MobEffectSaturation, Duration: 1, Amplifier: 0},
	})
	_, food, saturation := player.healthStatus()
	if food != 11 || saturation != 2 {
		t.Fatalf("饱和 I 后 food/saturation = %d/%v, want 11/2", food, saturation)
	}

	_ = player.server.applyPotionEffects(player, []registry.PotionEffect{
		{ID: registry.MobEffectSaturation, Duration: 1, Amplifier: 1},
	})
	_, food, saturation = player.healthStatus()
	if food != 13 || saturation != 6 {
		t.Fatalf("饱和 II 后 food/saturation = %d/%v, want 13/6", food, saturation)
	}

	player.stateMu.Lock()
	player.food = maxPlayerFood
	player.saturation = 19
	player.stateMu.Unlock()
	_ = player.server.applyPotionEffects(player, []registry.PotionEffect{
		{ID: registry.MobEffectSaturation, Duration: 1, Amplifier: 0},
	})
	_, food, saturation = player.healthStatus()
	if food != maxPlayerFood || saturation != maxPlayerFood {
		t.Fatalf("满饥饿时饱和上限 = %d/%v, want %d/%d", food, saturation, maxPlayerFood, maxPlayerFood)
	}
}

// TestF27EffectSplashPotionAffectsMobs 验证喷溅药水按 4 格半径对生物生效，
// 半径外的生物不受影响（原版 ThrownPotion.applySplash 选择 LivingEntity）。
func TestF27EffectSplashPotionAffectsMobs(t *testing.T) {
	instance := f27EffectTestServer(t, "F27SplashMobs")
	x, y, z := instance.spawnPositionFor(world.DimensionOverworld)
	near := f27EffectAddMob(t, instance, mobZombie, x+1, y, z)
	far := f27EffectAddMob(t, instance, mobCow, x+8, y, z)

	instance.applySplashPotion(world.DimensionOverworld, x, y, z, registry.PotionPoison+1, nil)

	instance.entityMu.Lock()
	nearEffect := near.Effects[registry.MobEffectPoison]
	farEffect := far.Effects[registry.MobEffectPoison]
	instance.entityMu.Unlock()
	if !nearEffect.active || nearEffect.duration <= 0 {
		t.Fatalf("半径内生物未获得中毒效果：%+v", nearEffect)
	}
	if farEffect.active {
		t.Fatalf("半径外生物不应获得中毒效果：%+v", farEffect)
	}
}

// TestF27EffectLingeringCloudAffectsMobs 验证滞留药水云的范围结算同样
// 作用于生物（原版 AreaEffectCloud 选择 LivingEntity；waitTime 结束后生效）。
func TestF27EffectLingeringCloudAffectsMobs(t *testing.T) {
	instance := f27EffectTestServer(t, "F27CloudMobs")
	x, y, z := instance.spawnPositionFor(world.DimensionOverworld)
	m := f27EffectAddMob(t, instance, mobZombie, x+1, y, z)

	instance.addPotionCloud(potionShatter{
		dim: world.DimensionOverworld, x: x, y: y, z: z,
		potionID: registry.PotionPoison + 1, lingering: true,
	})
	for i := 0; i < lingeringPotionWaitTicks; i++ {
		instance.tickPotionClouds(nil)
	}

	instance.entityMu.Lock()
	effect := m.Effects[registry.MobEffectPoison]
	clouds := len(instance.potionClouds)
	instance.entityMu.Unlock()
	if !effect.active || effect.duration <= 0 {
		t.Fatalf("药水云未对生物施加中毒效果：%+v", effect)
	}
	if clouds != 1 {
		t.Fatalf("药水云数量 = %d, want 1", clouds)
	}
}
