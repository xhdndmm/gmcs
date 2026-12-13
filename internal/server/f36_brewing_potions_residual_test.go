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

// f36BrewTestServer 启动一台关闭自然刷怪的测试服务器并返回玩家会话。
func f36BrewTestServer(t *testing.T, name string) (*Server, *session) {
	t.Helper()
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, name)
	return instance, findSession(t, instance, name)
}

// TestF36BrewSplashDurationScaling 验证喷溅药水的距离缩放按原版
// ThrownSplashPotion 语义：factor = 1 − sqrt(distanceSq)/4，
// 持续时间四舍五入，非瞬间效果缩放后 <=20 tick 不施加；瞬间效果不缩放。
func TestF36BrewSplashDurationScaling(t *testing.T) {
	effects := []registry.PotionEffect{{ID: registry.MobEffectPoison, Duration: 900, Amplifier: 1}}

	center := potionEffectsAt(effects, 0, splashPotionRadius)
	if len(center) != 1 || center[0].Duration != 900 || center[0].Amplifier != 1 {
		t.Fatalf("中心效果 = %+v, want 中毒 900 tick、等级 1", center)
	}
	// 距离 2 格：factor = 0.5，900 × 0.5 = 450。
	half := potionEffectsAt(effects, 4, splashPotionRadius)
	if len(half) != 1 || half[0].Duration != 450 {
		t.Fatalf("距离 2 格效果 = %+v, want 450 tick", half)
	}
	// 距离 3.8 格：factor = 0.05，900 × 0.05 = 45 > 20，仍施加。
	nearEdge := potionEffectsAt(effects, 3.8*3.8, splashPotionRadius)
	if len(nearEdge) != 1 || nearEdge[0].Duration != 45 {
		t.Fatalf("距离 3.8 格效果 = %+v, want 45 tick", nearEdge)
	}
	// 距离 3.99 格：factor = 0.0025，900 × 0.0025 = 2.25，缩放后 <=20 不施加。
	if edge := potionEffectsAt(effects, 3.99*3.99, splashPotionRadius); len(edge) != 0 {
		t.Fatalf("边缘效果 = %+v, want 不施加", edge)
	}
	// 瞬间治疗不缩放，即使超出最短持续时间判定也应保留。
	instant := potionEffectsAt([]registry.PotionEffect{{
		ID: registry.MobEffectInstantHealth, Duration: 1, Amplifier: 1,
	}}, 3.99*3.99, splashPotionRadius)
	if len(instant) != 1 || instant[0].Duration != 1 || instant[0].Amplifier != 1 {
		t.Fatalf("瞬间效果 = %+v, want 原样保留", instant)
	}
}

// TestF36BrewSplashBoxDistance 验证点到碰撞盒距离平方的边界：
// 盒内为 0，盒外按最近轴距离计算（用于近似原版投掷物 AABB 距离）。
func TestF36BrewSplashBoxDistance(t *testing.T) {
	box := world.Box{MinX: 1, MinY: 2, MinZ: 3, MaxX: 2, MaxY: 3, MaxZ: 4}
	if got := potionDistanceSqToBox(1.5, 2.5, 3.5, box); got != 0 {
		t.Fatalf("盒内距离平方 = %v, want 0", got)
	}
	if got := potionDistanceSqToBox(4, 2.5, 3.5, box); got != 4 {
		t.Fatalf("盒外 X 距离平方 = %v, want 4", got)
	}
	if got := potionDistanceSqToBox(1.5, 5, 3.5, box); got != 4 {
		t.Fatalf("盒外 Y 距离平方 = %v, want 4", got)
	}
}

// TestF36BrewWaterSplashSensitiveAndFire 验证水瓶喷溅按原版
// AbstractThrownPotion 的水瓶分支：水敏感生物受到 1 点间接魔法伤害，
// 范围内着火实体的火被熄灭，范围外生物不受影响。
func TestF36BrewWaterSplashSensitiveAndFire(t *testing.T) {
	instance, _ := f36BrewTestServer(t, "F36BrewWater")
	x, y, z := instance.spawnPositionFor(world.DimensionOverworld)
	blaze := instance.addMob(world.DimensionOverworld, mobBlaze, x+1, y, z)
	farBlaze := instance.addMob(world.DimensionOverworld, mobBlaze, x+8, y, z)
	zombie := instance.addMob(world.DimensionOverworld, mobZombie, x-1, y, z)
	if blaze == nil || farBlaze == nil || zombie == nil {
		t.Fatal("生成测试生物失败")
	}
	instance.entityMu.Lock()
	before := blaze.Health
	farBefore := farBlaze.Health
	zombieBefore := zombie.Health
	zombie.FireTicks = 100
	instance.entityMu.Unlock()

	instance.applySplashPotion(world.DimensionOverworld, x, y, z, registry.PotionWater+1, instance.playerSnapshot())

	instance.entityMu.Lock()
	after := blaze.Health
	farAfter := farBlaze.Health
	zombieAfter := zombie.Health
	zombieFire := zombie.FireTicks
	instance.entityMu.Unlock()
	if after != before-1 {
		t.Fatalf("水敏感生物生命 = %v, want %v（受到 1 点伤害）", after, before-1)
	}
	if farAfter != farBefore {
		t.Fatalf("范围外水敏感生物生命 = %v, want %v（不应受伤）", farAfter, farBefore)
	}
	if zombieAfter != zombieBefore {
		t.Fatalf("非水敏感生物生命 = %v, want %v（不应受伤）", zombieAfter, zombieBefore)
	}
	if zombieFire != 0 {
		t.Fatalf("范围内着火生物剩余火 tick = %d, want 0", zombieFire)
	}
}

// TestF36BrewLingeringImpactDoesNotApplyImmediately 验证滞留药水命中时不会
// 立即结算效果：效果只在效果云 waitTime 结束后由效果云施加。
func TestF36BrewLingeringImpactDoesNotApplyImmediately(t *testing.T) {
	instance, player := f36BrewTestServer(t, "F36BrewLingerHit")
	x, y, z, _, _ := player.playerPosition()
	instance.addPotionCloud(potionShatter{
		dim: world.DimensionOverworld, x: x, y: y, z: z,
		potionID: registry.PotionPoison + 1, lingering: true,
	})
	// arrows.go 的滞留分支会紧接着调用 applyPotionAoe；该调用不应立即生效。
	instance.applyPotionAoe(world.DimensionOverworld, x, y, z,
		registry.PotionPoison+1, lingeringPotionRadius, instance.playerSnapshot())
	if player.hasEffect(registry.MobEffectPoison) {
		t.Fatal("滞留药水命中时不应立即施加中毒效果")
	}
	for i := 0; i < lingeringPotionWaitTicks; i++ {
		instance.tickPotionClouds(instance.playerSnapshot())
	}
	if !player.hasEffect(registry.MobEffectPoison) {
		t.Fatal("waitTime 结束后效果云应施加中毒效果")
	}
}

// TestF36BrewLingeringCloudLifecycle 验证效果云的 waitTime、半径衰减、
// 完整持续时间与到期消散（对照 1.21.11 AreaEffectCloud）。
func TestF36BrewLingeringCloudLifecycle(t *testing.T) {
	instance, player := f36BrewTestServer(t, "F36BrewCloudLife")
	x, y, z, _, _ := player.playerPosition()
	instance.addPotionCloud(potionShatter{
		dim: world.DimensionOverworld, x: x, y: y, z: z,
		potionID: registry.PotionPoison + 1, lingering: true,
	})

	for i := 0; i < lingeringPotionWaitTicks-1; i++ {
		instance.tickPotionClouds(instance.playerSnapshot())
	}
	if player.hasEffect(registry.MobEffectPoison) {
		t.Fatal("waitTime 结束前不应施加效果")
	}
	instance.tickPotionClouds(instance.playerSnapshot())
	if !player.hasEffect(registry.MobEffectPoison) {
		t.Fatal("waitTime 结束后应施加效果")
	}
	// 效果云不按距离缩放：中心实体获得完整 900 tick 中毒。
	found := false
	for _, effect := range player.activeEffects() {
		if effect.ID == registry.MobEffectPoison {
			found = true
			if effect.Duration != 900 {
				t.Fatalf("效果云施加的中毒持续时间 = %d, want 900", effect.Duration)
			}
		}
	}
	if !found {
		t.Fatal("玩家效果列表缺少中毒")
	}

	// 再推进 100 tick（age=110）：等待结束后第 10–110 tick 共衰减 101 次，
	// 半径 = 3 − 0.005 × 101 = 2.495。
	for i := 0; i < 100; i++ {
		instance.tickPotionClouds(nil)
	}
	instance.entityMu.Lock()
	if len(instance.potionClouds) != 1 {
		instance.entityMu.Unlock()
		t.Fatalf("效果云数量 = %d, want 1", len(instance.potionClouds))
	}
	radius := instance.potionClouds[0].radius
	instance.entityMu.Unlock()
	if math.Abs(radius-2.495) > 1e-9 {
		t.Fatalf("效果云半径 = %v, want 2.495", radius)
	}

	// 半径低于 0.5 后消散；留足余量确保到期。
	for i := 0; i < 600; i++ {
		instance.tickPotionClouds(nil)
	}
	instance.entityMu.Lock()
	clouds := len(instance.potionClouds)
	instance.entityMu.Unlock()
	if clouds != 0 {
		t.Fatalf("效果云应已消散，剩余 %d 片", clouds)
	}
}

// TestF36BrewComparatorRefreshesOnSlotChange 验证酿造台槽位变化后相邻比较器
// 按容器填充度重算（原版 setChanged → updateNeighbourForOutputSignal）。
func TestF36BrewComparatorRefreshesOnSlotChange(t *testing.T) {
	instance, _ := f36BrewTestServer(t, "F36BrewComparator")
	x, y, z, state := placeBrewingStand(t, instance)
	comparatorPos := [3]int{x - 1, y, z}
	placeState(t, instance, comparatorPos[0], comparatorPos[1], comparatorPos[2], comparatorName,
		map[string]string{"facing": "east", "mode": "compare", "powered": "false"})
	w := instance.testWorld()

	comparator := w.BlockAt(comparatorPos[0], comparatorPos[1], comparatorPos[2])
	if got := instance.comparatorOutputSignal(w, comparatorPos, comparator); got != 0 {
		t.Fatalf("空酿造台比较器输出 = %d, want 0", got)
	}

	potion := mustItemID(t, "minecraft:potion")
	state.mu.Lock()
	state.slots[0] = item.Stack{ItemID: potion, Count: 1, PotionID: registry.PotionNightVision + 1}
	state.mu.Unlock()
	instance.flushBrewing(state)

	comparator = w.BlockAt(comparatorPos[0], comparatorPos[1], comparatorPos[2])
	if got := instance.comparatorOutputSignal(w, comparatorPos, comparator); got != 3 {
		t.Fatalf("1 瓶药水的比较器输出 = %d, want 3（1/5 填充度）", got)
	}
	for i := 0; i < 5; i++ {
		instance.tick()
	}
	_, props, ok := registry.StateProps(w.BlockAt(comparatorPos[0], comparatorPos[1], comparatorPos[2]))
	if !ok || props["powered"] != "true" {
		t.Fatalf("比较器 powered = %q, want true", props["powered"])
	}

	state.mu.Lock()
	state.slots[0] = item.Empty()
	state.mu.Unlock()
	instance.flushBrewing(state)
	for i := 0; i < 5; i++ {
		instance.tick()
	}
	_, props, ok = registry.StateProps(w.BlockAt(comparatorPos[0], comparatorPos[1], comparatorPos[2]))
	if !ok || props["powered"] != "false" {
		t.Fatalf("清空后比较器 powered = %q, want false", props["powered"])
	}
}
