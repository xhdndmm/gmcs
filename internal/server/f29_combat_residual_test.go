//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"
	"time"

	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// F29 战斗/投射物残差回归测试：
//
//   - 投掷三叉戟至少需要 10 tick 蓄力（原版 TridentItem.releaseUsing）；
//   - 带激流的三叉戟不在水中/雨中时不投掷，也不损耗耐久；
//   - 弓的暴击箭只在满蓄力时产生，与射手是否腾空无关；
//   - 穿透箭可以连续命中多个玩家（不只生物）；
//   - 不死图腾触发时先清除全部状态效果，再施加再生/抗火。
//
// 原版依据见 combat_items.go / arrows.go / session.go 对应函数注释。

// f29CombatArrowCount 返回服务端当前在飞的投射物数量。
func f29CombatArrowCount(instance *Server) int {
	instance.entityMu.Lock()
	defer instance.entityMu.Unlock()
	return len(instance.arrows)
}

// f29CombatPadPlayer 在测试场地 (x,z) 清出一块 5×5 平台，返回站在平台顶面
// 的离线玩家与地面方块 y。
func f29CombatPadPlayer(t *testing.T, instance *Server, name string, uuidByte byte, x, z int) (*session, int) {
	t.Helper()
	floor := hopperTestPad(t, instance, x, z, 8)
	player := newOfflineTestSession(t, instance, name, uuidByte, nil)
	player.setPlayerPosition(float64(x)+0.5, float64(floor+1), float64(z)+0.5, 0, 0)
	return player, floor
}

// f29CombatEquipTrident 把一把三叉戟放进玩家当前快捷栏槽位，并设为满蓄力
// 状态；riptideLevel > 0 时附加激流附魔。
func f29CombatEquipTrident(t *testing.T, player *session, riptideLevel int32) {
	t.Helper()
	trident := testStack(t, "minecraft:trident", 1)
	if riptideLevel > 0 {
		trident = trident.WithEnchantment(enchants().riptide, riptideLevel)
	}
	slot := player.selectedHotbarSlot()
	player.inventory.Set(slot, trident)
	player.tridentSlot = slot
	player.tridentItemID = trident.ItemID
	player.tridentStart = time.Now().Add(-2 * time.Second)
}

// f29CombatFireBowShot 按给定蓄力时长发射一箭并返回生成的箭矢，同时把该
// 箭从服务端箭头表中移除，避免同一次测试的多次射击互相干扰。
func f29CombatFireBowShot(t *testing.T, instance *Server, player *session, charge time.Duration) *arrowEntity {
	t.Helper()
	slot := player.selectedHotbarSlot()
	bow := player.inventory.Get(slot)
	player.bowCharging = true
	player.bowSlot = slot
	player.bowItemID = bow.ItemID
	player.bowStart = time.Now().Add(-charge)
	instance.firePlayerBow(player)
	instance.entityMu.Lock()
	defer instance.entityMu.Unlock()
	for id, arrow := range instance.arrows {
		if arrow.OwnerID == player.entityID {
			delete(instance.arrows, id)
			return arrow
		}
	}
	return nil
}

// TestF29CombatTridentRequiresTenTickCharge 验证三叉戟在 9 tick 蓄力时
// 不投掷、不消耗，满 10 tick 才生成投射物并消耗物品。
// 原版依据：TridentItem.releaseUsing 在 useDuration - remainingUseDuration
// 小于 10 时直接返回。
func TestF29CombatTridentRequiresTenTickCharge(t *testing.T) {
	instance := newHopperTestServer(t)
	if !instance.arrowsEnabled || instance.tridentTypeID == 0 {
		t.Skip("三叉戟投射物注册表数据缺失")
	}
	player, _ := f29CombatPadPlayer(t, instance, "F29TridentCharge", 81, 20, 20)
	f29CombatEquipTrident(t, player, 0)
	slot := player.tridentSlot

	// 9.5 tick：仍不足原版 10 tick 门槛。
	player.tridentStart = time.Now().Add(-tridentChargeTime + 25*time.Millisecond)
	instance.firePlayerTrident(player)
	if got := f29CombatArrowCount(instance); got != 0 {
		t.Fatalf("9.5 tick 蓄力生成了 %d 个投射物，want 0", got)
	}
	if stack := player.inventory.Get(slot); stack.IsEmpty() || stack.ItemID != player.tridentItemID {
		t.Fatalf("9.5 tick 蓄力消耗了三叉戟：%+v", stack)
	}
	if got := player.inventory.Get(slot).Damage; got != 0 {
		t.Fatalf("9.5 tick 蓄力损耗了三叉戟耐久：%d", got)
	}

	// 满 10 tick（留 10ms 余量避免计时抖动）：投掷并消耗物品。
	player.tridentStart = time.Now().Add(-tridentChargeTime - 10*time.Millisecond)
	instance.firePlayerTrident(player)
	if got := f29CombatArrowCount(instance); got != 1 {
		t.Fatalf("满 10 tick 蓄力生成 %d 个投射物，want 1", got)
	}
	if stack := player.inventory.Get(slot); !stack.IsEmpty() {
		t.Fatalf("投掷后三叉戟未消耗：%+v", stack)
	}
}

// TestF29CombatRiptideWithoutWaterDoesNotThrow 验证带激流的三叉戟在干燥
// 地面释放时不投掷、不损耗耐久；在水中释放时按激流弹射处理（不生成实体）。
// 原版依据：TridentItem.releaseUsing 对 riptide > 0 且
// !player.isInWaterOrRain() 的情况直接返回。
func TestF29CombatRiptideWithoutWaterDoesNotThrow(t *testing.T) {
	instance := newHopperTestServer(t)
	if !instance.arrowsEnabled || instance.tridentTypeID == 0 {
		t.Skip("三叉戟投射物注册表数据缺失")
	}
	player, floor := f29CombatPadPlayer(t, instance, "F29RiptideDry", 82, 30, 30)
	// 确保干燥判定不受默认天气快照影响。
	instance.rainingFlag.Store(false)
	f29CombatEquipTrident(t, player, 1)
	slot := player.tridentSlot

	instance.firePlayerTrident(player)
	if got := f29CombatArrowCount(instance); got != 0 {
		t.Fatalf("干燥地面激流生成了 %d 个投射物，want 0", got)
	}
	if stack := player.inventory.Get(slot); stack.IsEmpty() || stack.ItemID != player.tridentItemID {
		t.Fatalf("干燥地面激流消耗了三叉戟：%+v", stack)
	}
	if got := player.inventory.Get(slot).Damage; got != 0 {
		t.Fatalf("干燥地面激流损耗了三叉戟耐久：%d", got)
	}

	// 水中释放仍然是激流弹射：不生成三叉戟实体，也不消耗物品。
	instance.testWorld().SetBlock(30, floor+1, 30, world.WaterBlock)
	instance.firePlayerTrident(player)
	if got := f29CombatArrowCount(instance); got != 0 {
		t.Fatalf("水中激流生成了 %d 个投射物，want 0", got)
	}
	if stack := player.inventory.Get(slot); stack.IsEmpty() || stack.ItemID != player.tridentItemID {
		t.Fatalf("水中激流消耗了三叉戟：%+v", stack)
	}
}

// TestF29CombatBowCriticalRequiresFullCharge 验证半蓄力箭即使射手腾空也不
// 是暴击箭，满蓄力箭才是暴击箭。
// 原版依据：BowItem.releaseUsing 只在 getPowerForTime == 1.0F 时调用
// arrow.setCritArrow(true)，不检查射手是否下落。
func TestF29CombatBowCriticalRequiresFullCharge(t *testing.T) {
	instance := newHopperTestServer(t)
	if !instance.arrowsEnabled {
		t.Skip("箭矢注册表数据缺失")
	}
	player, _ := f29CombatPadPlayer(t, instance, "F29BowCrit", 83, 40, 40)
	slot := player.selectedHotbarSlot()
	player.inventory.Set(slot, testStack(t, "minecraft:bow", 1))
	player.inventory.Set(slot+1, testStack(t, "minecraft:arrow", 16))
	// 射手腾空不再影响箭矢暴击：两个用例都保持 airborne。
	player.airborne.Store(true)

	half := f29CombatFireBowShot(t, instance, player, 200*time.Millisecond)
	if half == nil {
		t.Fatal("半蓄力没有生成箭矢")
	}
	// 0.2 蓄力 → 0.6 格/tick → ceil(0.6×2) = 2 点，不应乘 1.5。
	if half.Damage != 2 {
		t.Fatalf("半蓄力腾空箭伤害 = %v, want 2（不暴击）", half.Damage)
	}

	full := f29CombatFireBowShot(t, instance, player, 1100*time.Millisecond)
	if full == nil {
		t.Fatal("满蓄力没有生成箭矢")
	}
	// 满蓄力 → 3 格/tick → ceil(3×2) = 6 点，暴击 ×1.5 = 9 点。
	if full.Damage != 9 {
		t.Fatalf("满蓄力箭伤害 = %v, want 9（暴击）", full.Damage)
	}
}

// TestF29CombatPiercingArrowHitsMultiplePlayers 验证穿透箭可以连续命中
// 路径上的两个玩家，并在达到穿透上限后移除。
// 原版依据：AbstractArrow 的 piercingIgnoreEntityIds 对所有 LivingEntity
// （含玩家）生效，穿透等级 N 的箭可命中 N+1 个实体。
func TestF29CombatPiercingArrowHitsMultiplePlayers(t *testing.T) {
	instance := newHopperTestServer(t)
	if !instance.arrowsEnabled {
		t.Skip("箭矢注册表数据缺失")
	}
	floor := hopperTestPad(t, instance, 60, 60, 8)
	feet := float64(floor + 1)
	first := newOfflineTestSession(t, instance, "F29PierceFirst", 84, nil)
	first.setPlayerPosition(60.5, feet, 61.0, 0, 0)
	second := newOfflineTestSession(t, instance, "F29PierceSecond", 85, nil)
	second.setPlayerPosition(60.5, feet, 62.0, 0, 0)

	arrow := instance.spawnArrow(world.DimensionOverworld,
		60.5, feet+playerEyeHeight-0.1, 60.5, 0, 0, 3, 4, 0, 0, false, 0)
	if arrow == nil {
		t.Fatal("无法生成穿透测试箭矢")
	}
	instance.entityMu.Lock()
	arrow.Piercing = 2
	instance.entityMu.Unlock()

	instance.tickArrows([]*session{first, second})

	for name, player := range map[string]*session{"第一个": first, "第二个": second} {
		if health, _, _ := player.healthStatus(); health != maxPlayerHealth-4 {
			t.Fatalf("%s玩家生命 = %v, want %v", name, health, float32(maxPlayerHealth-4))
		}
		if got := player.arrowCount.Load(); got != 1 {
			t.Fatalf("%s玩家插箭数 = %d, want 1", name, got)
		}
	}
	if got := f29CombatArrowCount(instance); got != 0 {
		t.Fatalf("穿透箭命中 2 个玩家后仍有 %d 支箭", got)
	}
}

// TestF29CombatTotemClearsStatusEffects 验证不死图腾触发时清除已有的速度与
// 中毒效果，并保留调用方随后施加的再生/抗火。
// 原版依据：totem_of_undying 的 death_protection 组件含 clear_all_effects，
// 之后才施加 Regeneration II 与 Fire Resistance。
func TestF29CombatTotemClearsStatusEffects(t *testing.T) {
	instance := newHopperTestServer(t)
	player, _ := f29CombatPadPlayer(t, instance, "F29TotemClear", 86, 70, 70)
	slot := player.selectedHotbarSlot()
	player.inventory.Set(slot, testStack(t, "minecraft:totem_of_undying", 1))
	player.applyEffect(registry.MobEffectSpeed, 200, 1, false)
	player.applyEffect(registry.MobEffectPoison, 200, 0, false)

	if !instance.damagePlayer(player, 100, "F29Totem", 0, instance.magicDamageTypeID, nil) {
		t.Fatal("致命伤害没有生效")
	}
	if player.isDead() {
		t.Fatal("图腾生效后玩家不应死亡")
	}
	if health, _, _ := player.healthStatus(); health != 1 {
		t.Fatalf("图腾后生命 = %v, want 1", health)
	}
	if player.hasEffect(registry.MobEffectSpeed) {
		t.Fatal("图腾未清除速度效果")
	}
	if player.hasEffect(registry.MobEffectPoison) {
		t.Fatal("图腾未清除中毒效果")
	}
	if player.effectLevel(registry.MobEffectRegeneration) <= 0 {
		t.Fatal("图腾未施加再生效果")
	}
	if player.effectLevel(registry.MobEffectFireResistance) <= 0 {
		t.Fatal("图腾未施加抗火效果")
	}
	if got := player.absorptionStatus(); got != 5 {
		t.Fatalf("图腾后吸收值 = %v, want 5", got)
	}
	if stack := player.inventory.Get(slot); !stack.IsEmpty() {
		t.Fatalf("图腾未被消耗：%+v", stack)
	}
}
