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

// 蠹虫唤醒同伴（原版 daf$b SilverfishWakeUpFriendsGoal）与女巫自饮药水
// （原版 daj.d_()）的回归测试。两者都按 1.21.11 反编译常量断言：
// 唤醒延迟 20 tick、扫描范围 y ±5 / x/z ±10、每个方块后 50% 结束；
// 药水 use duration 32 tick（第 33 个 aiStep 生效）、效果时长 3600 tick。

// silverfishWakeFixture 在出生点生成一只静止的蠹虫（NoAI），返回服务器、
// 蠹虫、世界与出生方块坐标，供唤醒测试摆放 infested 方块。
func silverfishWakeFixture(t *testing.T, name string) (*Server, *mob, *world.World, int, int, int) {
	t.Helper()
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, name)
	px, py, pz := instance.spawnPositionFor(world.DimensionOverworld)
	x, y, z := int(math.Floor(px)), int(math.Floor(py)), int(math.Floor(pz))
	w := instance.testWorld()
	silverfish := instance.addMob(world.DimensionOverworld, mobSilverfish, float64(x)+0.5, float64(y+1), float64(z)+0.5)
	// NoAI 只停止 Goal/移动（避免 1/100 的 Hide 分支删除蠹虫），唤醒倒计时
	// 仍由 tickMobs 推进。
	silverfish.NoAI = true
	return instance, silverfish, w, x, y, z
}

// setTestBlock 写入一个方块并在失败时直接终止测试（避免把未加载区块误判成
// 唤醒逻辑未生效）。
func setTestBlock(t *testing.T, w *world.World, x, y, z int, state uint16) {
	t.Helper()
	if !w.SetBlock(x, y, z, state) {
		t.Fatalf("SetBlock(%d,%d,%d) failed", x, y, z)
	}
}

// damageSilverfish 模拟一次外部结算的伤害（生命值下降），tickMobs 会按
// PrevHealth 下降触发唤醒倒计时。
func damageSilverfish(instance *Server, silverfish *mob, amount float32) {
	instance.entityMu.Lock()
	silverfish.Health -= amount
	instance.entityMu.Unlock()
}

// countMobs 统计当前存活的指定种类生物数量。
func countMobs(instance *Server, kind mobKind) int {
	instance.entityMu.Lock()
	defer instance.entityMu.Unlock()
	count := 0
	for _, m := range instance.mobs {
		if m.Kind == kind && !m.Dead {
			count++
		}
	}
	return count
}

// TestSilverfishWakeDelayAndSpawn 验证受击后第 20 tick 移除范围内的 infested
// 方块并生成蠹虫（mobGriefing=true 对应原版 destroyBlock(pos, true, silverfish)）。
func TestSilverfishWakeDelayAndSpawn(t *testing.T) {
	instance, silverfish, w, x, y, z := silverfishWakeFixture(t, "SilverfishWake")
	state, err := registry.BlockStateID("minecraft:infested_stone")
	if err != nil {
		t.Fatal(err)
	}
	// 只放一个方块：第一个命中的 infested 方块必定被处理，断言确定。
	setTestBlock(t, w, x+3, y+1, z, state)
	damageSilverfish(instance, silverfish, 2)
	for i := 0; i < silverfishWakeDelayTicks-1; i++ {
		instance.tick()
	}
	if got := w.BlockAt(x+3, y+1, z); got != state {
		t.Fatalf("block converted before %d ticks: state %d", silverfishWakeDelayTicks, got)
	}
	instance.tick()
	if got := w.BlockAt(x+3, y+1, z); got == state {
		t.Fatalf("infested block still present after wake delay: state %d", got)
	}
	if count := countMobs(instance, mobSilverfish); count != 2 {
		t.Fatalf("silverfish count = %d, want 2", count)
	}
}

// TestSilverfishWakeHonoursMobGriefing 验证 mobGriefing=false 时把 infested
// 方块还原成宿主方块且不生成蠹虫（原版 setBlock(hostState, 3)）。
func TestSilverfishWakeHonoursMobGriefing(t *testing.T) {
	instance, silverfish, w, x, y, z := silverfishWakeFixture(t, "SFNoGrief")
	state, err := registry.BlockStateID("minecraft:infested_stone")
	if err != nil {
		t.Fatal(err)
	}
	host, err := registry.BlockStateID("minecraft:stone")
	if err != nil {
		t.Fatal(err)
	}
	instance.rules.mobGriefing.Store(false)
	setTestBlock(t, w, x+2, y+1, z, state)
	damageSilverfish(instance, silverfish, 1)
	for i := 0; i < silverfishWakeDelayTicks; i++ {
		instance.tick()
	}
	if got := w.BlockAt(x+2, y+1, z); got != host {
		t.Fatalf("block state = %d, want host stone %d", got, host)
	}
	if count := countMobs(instance, mobSilverfish); count != 1 {
		t.Fatalf("silverfish count = %d, want 1", count)
	}
}

// TestSilverfishWakeScanRange 验证扫描范围：x/z ±10 内的 infested 方块被
// 唤醒，±11 之外的保持原样（原版 daf$b.a() 的 `<= 10` 边界）。
func TestSilverfishWakeScanRange(t *testing.T) {
	instance, silverfish, w, x, y, z := silverfishWakeFixture(t, "SFWakeRange")
	state, err := registry.BlockStateID("minecraft:infested_stone")
	if err != nil {
		t.Fatal(err)
	}
	// ±10 的相邻两格按扫描顺序都可能在本次唤醒内被处理，因此只断言边界外。
	setTestBlock(t, w, x+silverfishWakeRangeXZ, y+1, z, state)
	setTestBlock(t, w, x+silverfishWakeRangeXZ+1, y+1, z, state)
	damageSilverfish(instance, silverfish, 1)
	for i := 0; i < silverfishWakeDelayTicks; i++ {
		instance.tick()
	}
	if got := w.BlockAt(x+silverfishWakeRangeXZ, y+1, z); got == state {
		t.Fatal("infested block at range edge was not alerted")
	}
	if got := w.BlockAt(x+silverfishWakeRangeXZ+1, y+1, z); got != state {
		t.Fatalf("infested block outside scan range was converted: state %d", got)
	}
}

// TestSilverfishWakeIgnoresMissingDamage 验证没有生命值下降时不唤醒。
func TestSilverfishWakeIgnoresMissingDamage(t *testing.T) {
	instance, _, w, x, y, z := silverfishWakeFixture(t, "SFNoDamage")
	state, err := registry.BlockStateID("minecraft:infested_stone")
	if err != nil {
		t.Fatal(err)
	}
	setTestBlock(t, w, x+3, y+1, z, state)
	for i := 0; i < silverfishWakeDelayTicks*2; i++ {
		instance.tick()
	}
	if got := w.BlockAt(x+3, y+1, z); got != state {
		t.Fatalf("block converted without damage: state %d", got)
	}
}

// witchFixture 生成一个静止、满血、未着火的成年女巫。
func witchFixture(t *testing.T, name string) (*Server, *mob, *world.World) {
	t.Helper()
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, name)
	px, py, pz := instance.spawnPositionFor(world.DimensionOverworld)
	witch := instance.addMob(world.DimensionOverworld, mobWitch, px, py, pz)
	witch.NoAI = true
	return instance, witch, instance.testWorld()
}

// witchState 一次性读取女巫的自饮状态（避免逐字段加锁）。
func witchState(instance *Server, witch *mob) (drinkTicks int, potionID int32, health float32) {
	instance.entityMu.Lock()
	defer instance.entityMu.Unlock()
	return witch.WitchDrinkTicks, witch.WitchPotionID, witch.Health
}

// witchEffect 读取女巫身上某效果的激活状态与剩余时长。
func witchEffect(instance *Server, witch *mob, id int32) (bool, int32) {
	instance.entityMu.Lock()
	defer instance.entityMu.Unlock()
	effect := witch.Effects[id]
	return effect.active, effect.duration
}

// tickUntilWitchDrinks 推进若干 tick 直到女巫开始饮用，返回使用过的 tick 数。
func tickUntilWitchDrinks(t *testing.T, instance *Server, witch *mob, limit int) int {
	t.Helper()
	for i := 1; i <= limit; i++ {
		instance.tick()
		if drinkTicks, _, _ := witchState(instance, witch); drinkTicks > 0 {
			return i
		}
	}
	t.Fatalf("witch did not start drinking within %d ticks", limit)
	return 0
}

// finishWitchDrink 推进到这次饮用结束。
func finishWitchDrink(t *testing.T, instance *Server, witch *mob) {
	t.Helper()
	for i := 0; i < witchDrinkTicks+1; i++ {
		instance.tick()
		if drinkTicks, _, _ := witchState(instance, witch); drinkTicks == 0 {
			return
		}
	}
	t.Fatalf("witch still drinking after %d ticks", witchDrinkTicks+1)
}

// TestWitchDrinksWaterBreathingUnderwater 验证眼位在水中时自饮水肺药水，
// 饮用期间不会重新选择药水，结束后获得 3600 tick 的水下呼吸。
func TestWitchDrinksWaterBreathingUnderwater(t *testing.T) {
	instance, witch, w := witchFixture(t, "WitchWater")
	water, ok := registry.BlockStateIDs["minecraft:water"]
	if !ok {
		t.Skip("water block state missing")
	}
	instance.entityMu.Lock()
	ex := int(math.Floor(witch.X))
	ey := int(math.Floor(witch.Y + mobEyeHeight))
	ez := int(math.Floor(witch.Z))
	instance.entityMu.Unlock()
	// 水柱（眼位及其上下）让眼位方块在流体 tick 后仍保持水源。
	for _, dy := range []int{-1, 0, 1} {
		setTestBlock(t, w, ex, ey+dy, ez, water)
	}

	ticks := tickUntilWitchDrinks(t, instance, witch, 400)
	if ticks > 200 {
		t.Fatalf("water breathing choice took %d ticks", ticks)
	}
	_, potionID, _ := witchState(instance, witch)
	if want := int32(registry.PotionWaterBreathing + 1); potionID != want {
		t.Fatalf("drinking potion = %d, want water breathing %d", potionID, want)
	}
	// 饮用期间不再重新选择药水：倒计时单调下降且药水不变。
	beforeTicks, beforePotion, _ := witchState(instance, witch)
	instance.tick()
	afterTicks, afterPotion, _ := witchState(instance, witch)
	if afterTicks != beforeTicks-1 || afterPotion != beforePotion {
		t.Fatalf("drink state changed while drinking: ticks %d->%d potion %d->%d",
			beforeTicks, afterTicks, beforePotion, afterPotion)
	}
	finishWitchDrink(t, instance, witch)
	active, duration := witchEffect(instance, witch, registry.MobEffectWaterBreathing)
	if !active || duration != 3600 {
		t.Fatalf("water breathing active=%v duration=%d, want active with 3600", active, duration)
	}
}

// TestWitchDrinksFireResistanceWhenBurning 验证着火时自饮抗火药水。
func TestWitchDrinksFireResistanceWhenBurning(t *testing.T) {
	instance, witch, _ := witchFixture(t, "WitchFire")
	instance.entityMu.Lock()
	witch.FireTicks = 400
	instance.entityMu.Unlock()
	// 着火伤害会在等待随机选择期间降低生命，触发 5% 的治疗药水分支，
	// 使“抗火优先”变成随机断言。保持满血直到开始饮用，只验证着火时的
	// 药水选择本身。
	for i := 0; i < 400; i++ {
		instance.tick()
		instance.entityMu.Lock()
		witch.Health = mobKinds[mobWitch].health
		instance.entityMu.Unlock()
		if drinkTicks, _, _ := witchState(instance, witch); drinkTicks > 0 {
			break
		}
	}
	_, potionID, _ := witchState(instance, witch)
	if want := int32(registry.PotionFireResistance + 1); potionID != want {
		t.Fatalf("drinking potion = %d, want fire resistance %d", potionID, want)
	}
	finishWitchDrink(t, instance, witch)
	active, duration := witchEffect(instance, witch, registry.MobEffectFireResistance)
	if !active || duration != 3600 {
		t.Fatalf("fire resistance active=%v duration=%d, want active with 3600", active, duration)
	}
}

// TestWitchDrinksHealingWhenHurt 验证低血量时自饮治疗药水并立即恢复 4 点生命。
func TestWitchDrinksHealingWhenHurt(t *testing.T) {
	instance, witch, _ := witchFixture(t, "WitchHealing")
	maxHealth := mobKinds[mobWitch].health
	instance.entityMu.Lock()
	witch.Health = 4
	witch.PrevHealth = 4
	instance.entityMu.Unlock()
	tickUntilWitchDrinks(t, instance, witch, 600)
	_, potionID, _ := witchState(instance, witch)
	if want := int32(registry.PotionHealing + 1); potionID != want {
		t.Fatalf("drinking potion = %d, want healing %d", potionID, want)
	}
	finishWitchDrink(t, instance, witch)
	_, _, health := witchState(instance, witch)
	if want := float32(8); health != want {
		t.Fatalf("health after healing potion = %v, want %v (max %v)", health, want, maxHealth)
	}
}

// TestWitchDoesNotDrinkAtFullHealth 验证满血、未着火、眼位不在水中时不饮用。
func TestWitchDoesNotDrinkAtFullHealth(t *testing.T) {
	instance, witch, _ := witchFixture(t, "WitchNoDrink")
	for i := 0; i < 200; i++ {
		instance.tick()
		if drinkTicks, _, _ := witchState(instance, witch); drinkTicks > 0 {
			t.Fatalf("witch started drinking (%d ticks left) without a trigger", drinkTicks)
		}
	}
}
