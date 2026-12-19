//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// fishingTestPool 在玩家旁边挖一个 3×3 水池，返回水池中心与玩家站位。
func fishingTestPool(t *testing.T, instance *Server) (x, y, z int) {
	t.Helper()
	spawnX, spawnY, spawnZ := instance.spawnPositionFor(world.DimensionOverworld)
	x, z = int(spawnX)+3, int(spawnZ)+3
	y = int(spawnY)
	w := instance.testWorld()
	for dx := -1; dx <= 1; dx++ {
		for dz := -1; dz <= 1; dz++ {
			w.SetBlock(x+dx, y, z+dz, world.AirBlock)
			w.SetBlock(x+dx, y+1, z+dz, world.AirBlock)
			w.SetBlock(x+dx, y+2, z+dz, world.AirBlock)
			w.SetBlock(x+dx, y-1, z+dz, world.StoneBlock)
		}
	}
	water, ok := fluidSourceState(waterBlockName)
	if !ok {
		t.Fatal("water source state missing")
	}
	w.SetBlock(x, y, z, water)
	return x, y, z
}

// fishingTestRod 给玩家装备一根鱼竿并返回槽位。
func fishingTestRod(t *testing.T, player *session) int {
	t.Helper()
	stack, err := item.FromName("minecraft:fishing_rod", 1)
	if err != nil {
		t.Fatal(err)
	}
	slot := player.selectedHotbarSlot()
	player.inventory.Set(slot, stack)
	return slot
}

// TestFishingCastAndReel 验证抛竿生成 fishing_bobber 投射物、收杆移除；
// 没有咬钩且浮标未落地时不产出战利品，也不损耗鱼竿耐久（原版 retrieve
// 在空竿/空中收杆时返回 0）。
func TestFishingCastAndReel(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "FisherCast")
	player := findSession(t, instance, "FisherCast")
	x, y, z := fishingTestPool(t, instance)
	slot := fishingTestRod(t, player)
	player.setPlayerPosition(float64(x)+0.5, float64(y)+2, float64(z)+0.5, 0, 90)

	instance.handleUseItem(player, 0)
	instance.entityMu.Lock()
	var bobber *arrowEntity
	for _, a := range instance.arrows {
		if a.Fishing {
			bobber = a
		}
	}
	instance.entityMu.Unlock()
	if bobber == nil {
		t.Fatal("抛竿没有生成钓鱼浮标")
	}
	if bobber.TypeID == 0 || bobber.OwnerID != player.entityID || !bobber.NoDrop {
		t.Fatalf("浮标字段: type=%d owner=%d noDrop=%v", bobber.TypeID, bobber.OwnerID, bobber.NoDrop)
	}
	if got := player.fishingBobberID.Load(); got != bobber.ID {
		t.Fatalf("活动浮标 = %d, want %d", got, bobber.ID)
	}

	instance.handleUseItem(player, 0)
	instance.entityMu.Lock()
	_, exists := instance.arrows[bobber.ID]
	instance.entityMu.Unlock()
	if exists {
		t.Fatal("收杆后浮标仍存在")
	}
	if got := player.fishingBobberID.Load(); got != 0 {
		t.Fatalf("收杆后活动浮标 = %d, want 0", got)
	}
	if rod := player.inventory.Get(slot); rod.Damage != 0 {
		t.Fatalf("空竿收杆耐久损耗 = %d, want 0", rod.Damage)
	}
}

// TestFishingBobberBiteCatchesLoot 验证浮标落水后进入咬钩窗口，窗口内收杆
// 产出战利品与经验并损耗耐久。
func TestFishingBobberBiteCatchesLoot(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "FisherCatch")
	player := findSession(t, instance, "FisherCatch")
	x, y, z := fishingTestPool(t, instance)
	slot := fishingTestRod(t, player)
	player.setPlayerPosition(float64(x)+0.5, float64(y)+2, float64(z)+0.5, 0, 90)

	instance.handleUseItem(player, 0)
	for i := 0; i < 80; i++ {
		instance.tick()
		instance.entityMu.Lock()
		inWater := false
		for _, a := range instance.arrows {
			if a.Fishing && a.FishingInWater {
				inWater = true
				break
			}
		}
		instance.entityMu.Unlock()
		if inWater {
			break
		}
	}
	instance.entityMu.Lock()
	var bobber *arrowEntity
	for _, a := range instance.arrows {
		if a.Fishing {
			bobber = a
			break
		}
	}
	if bobber == nil || !bobber.FishingInWater {
		instance.entityMu.Unlock()
		t.Fatal("浮标没有落入水中")
	}
	bobber.FishingWait = 1
	instance.entityMu.Unlock()

	instance.tick() // 等待归零，进入靠近阶段
	instance.entityMu.Lock()
	approach := bobber.FishingApproach
	instance.entityMu.Unlock()
	if approach < fishingApproachMin || approach >= fishingApproachMin+fishingApproachRange {
		t.Fatalf("靠近阶段 = %d, want %d..%d", approach, fishingApproachMin, fishingApproachMin+fishingApproachRange-1)
	}
	for i := 0; i < approach; i++ {
		instance.tick()
	}
	instance.entityMu.Lock()
	bite := bobber.FishingBite
	instance.entityMu.Unlock()
	if bite < fishingBiteMin || bite >= fishingBiteMin+fishingBiteRange {
		t.Fatalf("咬钩窗口 = %d, want %d..%d", bite, fishingBiteMin, fishingBiteMin+fishingBiteRange-1)
	}

	instance.handleUseItem(player, 0)
	instance.entityMu.Lock()
	_, exists := instance.arrows[bobber.ID]
	items := len(instance.items)
	orbs := len(instance.xpOrbs)
	instance.entityMu.Unlock()
	if exists {
		t.Fatal("咬钩收杆后浮标仍存在")
	}
	if items == 0 {
		t.Fatal("咬钩收杆没有生成战利品")
	}
	if orbs == 0 {
		t.Fatal("咬钩收杆没有生成经验球")
	}
	if rod := player.inventory.Get(slot); rod.Damage != 1 {
		t.Fatalf("鱼竿耐久损耗 = %d, want 1", rod.Damage)
	}
	if got := player.statValue(protocol.StatTypeCustom, protocol.CustomStatFishCaught); got != 1 {
		t.Fatalf("fish_caught = %d, want 1", got)
	}
}

// TestFishingBiteWindowExpires 验证咬钩窗口结束仍未收杆时不会永久保持
// 咬钩状态，而是重新进入等待。
func TestFishingBiteWindowExpires(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "FisherExpire")
	player := findSession(t, instance, "FisherExpire")
	x, y, z := fishingTestPool(t, instance)
	fishingTestRod(t, player)
	player.setPlayerPosition(float64(x)+0.5, float64(y)+2, float64(z)+0.5, 0, 90)
	instance.handleUseItem(player, 0)

	instance.entityMu.Lock()
	var bobber *arrowEntity
	for _, a := range instance.arrows {
		if a.Fishing {
			bobber = a
			break
		}
	}
	if bobber == nil {
		instance.entityMu.Unlock()
		t.Fatal("抛竿没有生成浮标")
	}
	bobber.X, bobber.Y, bobber.Z = float64(x)+0.5, float64(y)+0.5, float64(z)+0.5
	bobber.FishingInWater = true
	bobber.FishingBite = 1
	bobber.FishingWait = 0
	instance.entityMu.Unlock()

	instance.tick()
	instance.entityMu.Lock()
	bite, wait := bobber.FishingBite, bobber.FishingWait
	instance.entityMu.Unlock()
	if bite != 0 {
		t.Fatalf("过期后咬钩窗口 = %d, want 0", bite)
	}
	if wait <= 0 {
		t.Fatalf("过期后等待时间 = %d, want > 0", wait)
	}
}

// TestFishingLootTableValid 验证三类战利品表中的物品名都能解析为真实物品。
func TestFishingLootTableValid(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "FisherLoot")
	for _, table := range [][]fishingLootEntry{fishingFishLoot, fishingJunkLoot, fishingTreasureLoot} {
		for _, entry := range table {
			if _, err := item.FromName(entry.name, 1); err != nil {
				t.Fatalf("战利品 %q 不是有效物品: %v", entry.name, err)
			}
		}
	}
	for i := 0; i < 200; i++ {
		if stack := instance.rollFishingLoot(int32(i%4), true); stack.IsEmpty() {
			t.Fatal("钓鱼战利品抽取返回空堆栈")
		}
	}
}

// TestFishingRodBreaksAfterReel 验证钓到鱼时消耗 1 点耐久，最后 1 点耐久
// 被消耗后鱼竿从槽位移除。
func TestFishingRodBreaksAfterReel(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "FisherBreak")
	player := findSession(t, instance, "FisherBreak")
	x, y, z := fishingTestPool(t, instance)
	slot := fishingTestRod(t, player)
	maxDamage, ok := registry.MaxDamage(player.inventory.Get(slot).ItemID)
	if !ok {
		t.Fatal("鱼竿没有最大耐久")
	}
	rod := player.inventory.Get(slot)
	rod.Damage = maxDamage - 1
	player.inventory.Set(slot, rod)
	player.setPlayerPosition(float64(x)+0.5, float64(y)+2, float64(z)+0.5, 0, 90)

	instance.handleUseItem(player, 0)
	// 把浮标置为咬钩窗口内，确保收杆走“钓获”耐久分档（1 点）。
	instance.entityMu.Lock()
	for _, a := range instance.arrows {
		if a.Fishing {
			a.FishingBite = 1
			break
		}
	}
	instance.entityMu.Unlock()
	instance.handleUseItem(player, 0)
	if got := player.inventory.Get(slot); !got.IsEmpty() {
		t.Fatalf("最后一点耐久消耗后鱼竿仍存在: %+v", got)
	}
}

// TestFishingLureWaitTicks 验证鱼饵每级减少 100 tick 且等待时间有下限。
func TestFishingLureWaitTicks(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "FisherLure")
	for i := 0; i < 100; i++ {
		wait := instance.fishingWaitTicks(3)
		if wait < 20 || wait > 299 {
			t.Fatalf("鱼饵 III 等待 = %d, want 20..299", wait)
		}
	}
}

// TestFishingBobberHooksItem 验证浮标碰到掉落物会钩住它，收杆把掉落物
// 拉向玩家且不产出钓鱼战利品。
func TestFishingBobberHooksItem(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "FisherHook")
	player := findSession(t, instance, "FisherHook")
	typeID, ok := registry.StaticEntryID("minecraft:entity_type", "minecraft:fishing_bobber")
	if !ok {
		t.Skip("fishing_bobber entity type missing")
	}
	spawnX, spawnY, spawnZ := instance.spawnPositionFor(world.DimensionOverworld)
	player.setPlayerPosition(spawnX+5, spawnY, spawnZ, 0, 0)
	slot := fishingTestRod(t, player)
	bobber := instance.spawnProjectile(world.DimensionOverworld,
		spawnX+2, spawnY+1, spawnZ, 0, 0, 0, 0, player.entityID, 0, false, 0,
		typeID, 0, "")
	if bobber == nil {
		t.Fatal("创建钓鱼浮标失败")
	}
	instance.entityMu.Lock()
	bobber.Fishing = true
	bobber.NoDrop = true
	instance.entityMu.Unlock()
	player.fishingBobberID.Store(bobber.ID)
	stack, err := item.FromName("minecraft:stone", 1)
	if err != nil {
		t.Fatal(err)
	}
	dropped := instance.spawnItem(world.DimensionOverworld, stack,
		spawnX+2, spawnY+1, spawnZ, 0, 0, 0, 1000)
	if dropped == nil {
		t.Fatal("创建掉落物失败")
	}

	instance.tick()
	instance.entityMu.Lock()
	hooked := bobber.FishingHookedItem
	instance.entityMu.Unlock()
	if hooked != dropped.ID {
		t.Fatalf("钩住掉落物 = %d, want %d", hooked, dropped.ID)
	}

	instance.handleUseItem(player, 0)
	instance.entityMu.Lock()
	_, bobberExists := instance.arrows[bobber.ID]
	items := len(instance.items)
	velX := dropped.VelX
	instance.entityMu.Unlock()
	if bobberExists {
		t.Fatal("收杆后浮标仍存在")
	}
	if items == 0 {
		t.Fatal("钩住的掉落物不应被删除")
	}
	if velX <= 0 {
		t.Fatalf("收杆拉动掉落物速度 X = %v, want 朝玩家（正）", velX)
	}
	if rod := player.inventory.Get(slot); rod.Damage != 3 {
		t.Fatalf("钩住掉落物耐久损耗 = %d, want 3", rod.Damage)
	}
}

// TestFishingCategoryWeights 验证原版 quality 权重：基础 85/10/5，
// 海之眷顾每级 fish −1、junk −2、treasure +2，且权重不为负。
func TestFishingCategoryWeights(t *testing.T) {
	cases := []struct {
		luck                 int32
		open                 bool
		fish, junk, treasure int
	}{
		{0, true, 85, 10, 5},
		{1, true, 84, 8, 7},
		{3, true, 82, 4, 11},
		{10, true, 75, 0, 25},
		{3, false, 82, 4, 0},
	}
	for _, tc := range cases {
		fish, junk, treasure := fishingCategoryWeights(tc.luck, tc.open)
		if fish != tc.fish || junk != tc.junk || treasure != tc.treasure {
			t.Fatalf("luck=%d open=%v weights = %d/%d/%d, want %d/%d/%d",
				tc.luck, tc.open, fish, junk, treasure, tc.fish, tc.junk, tc.treasure)
		}
	}
}

// TestFishingOpenWaterVolume 验证 open_water 的 5×5×4 水体判定：完整水源
// 返回 true；缺少任意一层、流动水或带碰撞形状的含水方块返回 false。
func TestFishingOpenWaterVolume(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "FisherWater")
	w := instance.testWorld()
	x, y, z := 20, 90, 20
	source, ok := fluidSourceState(waterBlockName)
	if !ok {
		t.Fatal("缺少水源状态")
	}
	for dy := -1; dy <= 2; dy++ {
		for dx := -2; dx <= 2; dx++ {
			for dz := -2; dz <= 2; dz++ {
				w.SetBlock(x+dx, y+dy, z+dz, source)
			}
		}
	}
	if !fishingOpenWater(w, float64(x)+0.5, float64(y)+0.5, float64(z)+0.5) {
		t.Fatal("完整 5×5×4 水体应判定为 open water")
	}
	flowing, ok := fluidFlowingState(waterBlockName, 7)
	if !ok {
		t.Fatal("缺少流动水状态")
	}
	w.SetBlock(x+2, y+2, z+2, flowing)
	if fishingOpenWater(w, float64(x)+0.5, float64(y)+0.5, float64(z)+0.5) {
		t.Fatal("流动水不应判定为 open water")
	}
	w.SetBlock(x+2, y+2, z+2, source)
	waterlogged := registry.PlacementSlabsWaterlogged["minecraft:oak_slab"][0]
	w.SetBlock(x+2, y+2, z+2, waterlogged)
	if fishingOpenWater(w, float64(x)+0.5, float64(y)+0.5, float64(z)+0.5) {
		t.Fatal("带碰撞形状的含水方块不应判定为 open water")
	}
	w.SetBlock(x+2, y+2, z+2, source)
	if !fishingOpenWater(w, float64(x)+0.5, float64(y)+0.5, float64(z)+0.5) {
		t.Fatal("恢复完整水源后应重新判定为 open water")
	}
	w.SetBlock(x+2, y+2, z+2, world.AirBlock)
	if fishingOpenWater(w, float64(x)+0.5, float64(y)+0.5, float64(z)+0.5) {
		t.Fatal("缺少一个水方块仍判定为 open water")
	}
}

// TestFishingBobberHooksMob 验证浮标可钩住生物并跟随；收杆后移除浮标。
func TestFishingBobberHooksMob(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "FisherMob")
	player := findSession(t, instance, "FisherMob")
	typeID, ok := registry.StaticEntryID("minecraft:entity_type", "minecraft:fishing_bobber")
	if !ok {
		t.Skip("fishing_bobber entity type missing")
	}
	spawnX, spawnY, spawnZ := instance.spawnPositionFor(world.DimensionOverworld)
	player.setPlayerPosition(spawnX+5, spawnY, spawnZ, 0, 0)
	slot := fishingTestRod(t, player)
	m := instance.addMob(world.DimensionOverworld, mobShulker, spawnX+2, spawnY, spawnZ)
	if m == nil {
		t.Fatal("生成潜影贝失败")
	}
	bobber := instance.spawnProjectile(world.DimensionOverworld,
		m.X, m.Y+0.8, m.Z, 0, 0, 0, 0, player.entityID, 0, false, 0,
		typeID, 0, "")
	if bobber == nil {
		t.Fatal("创建钓鱼浮标失败")
	}
	instance.entityMu.Lock()
	bobber.Fishing = true
	bobber.NoDrop = true
	instance.entityMu.Unlock()
	player.fishingBobberID.Store(bobber.ID)

	instance.tick()
	instance.entityMu.Lock()
	hooked := bobber.FishingHookedMob
	instance.entityMu.Unlock()
	if hooked != m.ID {
		t.Fatalf("钩住生物 = %d, want %d", hooked, m.ID)
	}
	instance.handleUseItem(player, 0)
	instance.entityMu.Lock()
	_, exists := instance.arrows[bobber.ID]
	instance.entityMu.Unlock()
	if exists {
		t.Fatal("收杆后浮标仍存在")
	}
	if rod := player.inventory.Get(slot); rod.Damage != 5 {
		t.Fatalf("钩住生物耐久损耗 = %d, want 5", rod.Damage)
	}
}

// TestFishingJunkDamage 验证垃圾表中的皮革靴带合法耐久损耗。
func TestFishingJunkDamage(t *testing.T) {
	instance, _, _ := newBossBarCommandTest(t)
	for i := 0; i < 20000; i++ {
		stack := instance.rollFishingLoot(0, false)
		name, _ := registry.ItemName(stack.ItemID)
		if name != "minecraft:leather_boots" {
			continue
		}
		maxDamage, ok := registry.MaxDamage(stack.ItemID)
		if !ok || maxDamage <= 1 {
			t.Fatal("leather_boots 不可损坏")
		}
		if stack.Damage <= 0 || stack.Damage >= maxDamage {
			t.Fatalf("junk 皮革靴 Damage = %d, max = %d", stack.Damage, maxDamage)
		}
		return
	}
	t.Fatal("未抽到 junk 皮革靴")
}

// TestFishingTreasureEnchanted 验证宝藏弓/附魔书生成一条合法附魔。
func TestFishingTreasureEnchanted(t *testing.T) {
	instance, _, _ := newBossBarCommandTest(t)
	for _, name := range []string{"minecraft:bow", "minecraft:enchanted_book", "minecraft:fishing_rod"} {
		stack, err := item.FromName(name, 1)
		if err != nil {
			t.Fatal(err)
		}
		instance.enchantFishingTreasure(&stack)
		if len(stack.Enchantments) != 1 {
			t.Fatalf("%s 附魔数量 = %d", name, len(stack.Enchantments))
		}
		entry := stack.Enchantments[0]
		if entry.Level < 1 {
			t.Fatalf("%s 附魔等级 = %d", name, entry.Level)
		}
		if maxLevel, ok := registry.EnchantmentMaxLevel(entry.ID); ok && entry.Level > maxLevel {
			t.Fatalf("%s 附魔等级 %d 超过上限 %d", name, entry.Level, maxLevel)
		}
		if !registry.HasStoredEnchantments(stack.ItemID) && !registry.EnchantmentSupported(entry.ID, stack.ItemID) {
			t.Fatalf("%s 附魔 %d 不被支持", name, entry.ID)
		}
	}
}
