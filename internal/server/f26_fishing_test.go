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

// f26FishTestArena 创建测试服务器、玩家与一个 3×3、两格深的水池；
// 池上方清空到 y+5，避免靠近阶段的天空遮挡判定把 weather step 降为 0。
func f26FishTestArena(t *testing.T, name string) (*Server, *session, int, int, int) {
	t.Helper()
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, name)
	player := findSession(t, instance, name)
	x, y, z := fishingTestPool(t, instance)
	w := instance.testWorld()
	water, ok := fluidSourceState(waterBlockName)
	if !ok {
		t.Fatal("缺少水源状态")
	}
	for dx := -1; dx <= 1; dx++ {
		for dz := -1; dz <= 1; dz++ {
			w.SetBlock(x+dx, y-1, z+dz, water)
			w.SetBlock(x+dx, y-2, z+dz, world.StoneBlock)
		}
	}
	for dy := 3; dy <= 5; dy++ {
		for dx := -1; dx <= 1; dx++ {
			for dz := -1; dz <= 1; dz++ {
				w.SetBlock(x+dx, y+dy, z+dz, world.AirBlock)
			}
		}
	}
	return instance, player, x, y, z
}

// f26FishSpawnBobber 在池中心生成一支属于玩家的钓鱼浮标。
func f26FishSpawnBobber(t *testing.T, instance *Server, player *session, x, y, z int) *arrowEntity {
	t.Helper()
	typeID, ok := registry.StaticEntryID("minecraft:entity_type", "minecraft:fishing_bobber")
	if !ok {
		t.Skip("fishing_bobber entity type missing")
	}
	bobber := instance.spawnProjectile(world.DimensionOverworld,
		float64(x)+0.5, float64(y)+0.8, float64(z)+0.5,
		0, 0, 0, 0, player.entityID, 0, false, 0, typeID, 0, "")
	if bobber == nil {
		t.Fatal("创建钓鱼浮标失败")
	}
	instance.entityMu.Lock()
	bobber.Fishing = true
	bobber.NoDrop = true
	bobber.FishingInWater = true
	instance.entityMu.Unlock()
	player.fishingBobberID.Store(bobber.ID)
	return bobber
}

// f26FishInt32Contains 报告列表中是否包含指定值。
func f26FishInt32Contains(list []int32, want int32) bool {
	for _, value := range list {
		if value == want {
			return true
		}
	}
	return false
}

// TestF26FishApproachParticles 验证靠近阶段按原版 FishingHook.catchingFish
// 每 tick 广播一条带速度的 minecraft:fishing 粒子，鱼群位置随
// timeUntilHooked 收拢；靠近归零后进入 20–40 tick 咬钩窗口并播放溅水音效。
func TestF26FishApproachParticles(t *testing.T) {
	instance, player, x, y, z := f26FishTestArena(t, "F26Particles")
	instance.setWeatherParameters(0, 6000, false, false)
	fishingTestRod(t, player)
	player.setPlayerPosition(float64(x)+0.5, float64(y)+2, float64(z)+0.5, 0, 90)
	bobber := f26FishSpawnBobber(t, instance, player, x, y, z)
	instance.entityMu.Lock()
	bobber.FishingApproach = 5
	bobber.FishingWait = 0
	bobber.FishingBite = 0
	bobber.FishingFishAngle = 0
	instance.entityMu.Unlock()

	fishingID, ok := registry.StaticEntryID("minecraft:particle_type", "minecraft:fishing")
	if !ok {
		t.Skip("fishing particle missing")
	}
	var moves []arrowMove
	var removals []arrowRemoval
	var sounds []fishingSound
	var particles []fishingParticle
	for i := 0; i < 20; i++ {
		instance.entityMu.Lock()
		active := bobber.FishingApproach > 0
		if active {
			instance.tickFishingBobberLocked(bobber, []*session{player}, &moves, &removals, &sounds, &particles)
		}
		instance.entityMu.Unlock()
		if !active {
			break
		}
	}
	instance.entityMu.Lock()
	approach, bite := bobber.FishingApproach, bobber.FishingBite
	instance.entityMu.Unlock()
	if approach != 0 {
		t.Fatalf("靠近计时 = %d, want 0", approach)
	}
	if bite < fishingBiteMin || bite >= fishingBiteMin+fishingBiteRange {
		t.Fatalf("咬钩窗口 = %d, want %d..%d", bite, fishingBiteMin, fishingBiteMin+fishingBiteRange-1)
	}
	if len(sounds) == 0 {
		t.Fatal("咬钩时应广播溅水音效")
	}
	count := 0
	moved := false
	for _, particle := range particles {
		if particle.id != fishingID {
			continue
		}
		count++
		if particle.count != 0 || particle.speed != 1 || particle.distY != 0.01 {
			t.Fatalf("fishing 粒子参数 = %+v", particle)
		}
		if particle.y != float64(y)+0.1 {
			t.Fatalf("fishing 粒子高度 = %v, want %v", particle.y, float64(y)+0.1)
		}
		if math.Hypot(particle.x-(float64(x)+0.5), particle.z-(float64(z)+0.5)) > 1e-9 {
			moved = true
		}
	}
	if count == 0 {
		t.Fatal("靠近阶段没有生成 fishing 粒子")
	}
	if !moved {
		t.Fatal("鱼群粒子应偏离浮标中心")
	}
}

// TestF26FishTreasureEnchantPool 验证宝藏随机附魔池：附魔书使用
// #minecraft:on_random_loot 标签（含诅咒，与原版带 options 的
// enchant_randomly 一致）；弓/鱼竿只使用 supported_items 命中且非诅咒的
// 附魔。等级在 1..max 之间。
func TestF26FishTreasureEnchantPool(t *testing.T) {
	instance, _, _ := newBossBarCommandTest(t)
	items := []string{"minecraft:bow", "minecraft:fishing_rod"}
	for _, name := range items {
		stack, err := item.FromName(name, 1)
		if err != nil {
			t.Fatal(err)
		}
		candidates := fishingTreasureEnchantCandidates(stack.ItemID)
		if len(candidates) == 0 {
			t.Fatalf("%s 没有宝藏附魔候选", name)
		}
		for _, id := range candidates {
			if registry.EnchantmentIsCurse(id) {
				t.Fatalf("%s 候选包含诅咒附魔 %d", name, id)
			}
			if !registry.EnchantmentSupported(id, stack.ItemID) {
				t.Fatalf("%s 候选附魔 %d 不被 supported_items 支持", name, id)
			}
		}
		for i := 0; i < 200; i++ {
			enchanted := stack
			instance.enchantFishingTreasure(&enchanted)
			if len(enchanted.Enchantments) != 1 {
				t.Fatalf("%s 附魔数量 = %d, want 1", name, len(enchanted.Enchantments))
			}
			entry := enchanted.Enchantments[0]
			if entry.Level < 1 {
				t.Fatalf("%s 附魔等级 = %d", name, entry.Level)
			}
			if maxLevel, ok := registry.EnchantmentMaxLevel(entry.ID); ok && entry.Level > maxLevel {
				t.Fatalf("%s 附魔等级 %d 超过上限 %d", name, entry.Level, maxLevel)
			}
			if !f26FishInt32Contains(candidates, entry.ID) {
				t.Fatalf("%s 抽到候选池外附魔 %d", name, entry.ID)
			}
		}
	}

	book, err := item.FromName("minecraft:enchanted_book", 1)
	if err != nil {
		t.Fatal(err)
	}
	tag := registry.SyncTagEntries("minecraft:enchantment", "minecraft:on_random_loot")
	if len(tag) == 0 {
		t.Fatal("缺少 #minecraft:on_random_loot 标签")
	}
	candidates := fishingTreasureEnchantCandidates(book.ItemID)
	if len(candidates) != len(tag) {
		t.Fatalf("附魔书候选数 = %d, want %d", len(candidates), len(tag))
	}
	for _, id := range tag {
		if !f26FishInt32Contains(candidates, id) {
			t.Fatalf("附魔书候选缺少 on_random_loot 附魔 %d", id)
		}
	}
	for _, name := range []string{"minecraft:binding_curse", "minecraft:vanishing_curse"} {
		id, ok := registry.EnchantmentID(name)
		if ok && !f26FishInt32Contains(candidates, id) {
			t.Fatalf("附魔书候选应包含 on_random_loot 中的 %s", name)
		}
	}
	for i := 0; i < 200; i++ {
		enchanted := book
		instance.enchantFishingTreasure(&enchanted)
		if len(enchanted.Enchantments) != 1 {
			t.Fatalf("附魔书附魔数量 = %d, want 1", len(enchanted.Enchantments))
		}
		entry := enchanted.Enchantments[0]
		if !f26FishInt32Contains(candidates, entry.ID) {
			t.Fatalf("附魔书抽到候选池外附魔 %d", entry.ID)
		}
		if maxLevel, ok := registry.EnchantmentMaxLevel(entry.ID); ok && entry.Level > maxLevel {
			t.Fatalf("附魔书附魔等级 %d 超过上限 %d", entry.Level, maxLevel)
		}
	}
}

// f26FishCastRod 给玩家装备指定鱼竿、在池上方抛竿并返回浮标。
func f26FishCastRod(t *testing.T, instance *Server, player *session, rod item.Stack, x, y, z int) *arrowEntity {
	t.Helper()
	player.inventory.Set(player.selectedHotbarSlot(), rod)
	player.setPlayerPosition(float64(x)+0.5, float64(y)+2, float64(z)+0.5, 0, 90)
	instance.handleUseItem(player, 0)
	instance.entityMu.Lock()
	defer instance.entityMu.Unlock()
	for _, arrow := range instance.arrows {
		if arrow.Fishing && arrow.OwnerID == player.entityID {
			return arrow
		}
	}
	t.Fatal("抛竿没有生成浮标")
	return nil
}

// TestF26FishCastCapturesLuck 验证海之眷顾等级在抛竿时从鱼竿捕获并保存在
// 浮标上（原版 FishingHook 构造时读取 luck），换鱼竿后仍使用捕获值。
func TestF26FishCastCapturesLuck(t *testing.T) {
	instance, player, x, y, z := f26FishTestArena(t, "F26Luck")
	ids := enchants()
	if ids.luckOfTheSea < 0 {
		t.Skip("luck_of_the_sea enchantment missing")
	}
	rod, err := item.FromName("minecraft:fishing_rod", 1)
	if err != nil {
		t.Fatal(err)
	}
	rod = rod.WithEnchantment(ids.luckOfTheSea, 2)
	bobber := f26FishCastRod(t, instance, player, rod, x, y, z)
	instance.entityMu.Lock()
	luck, lure := bobber.FishingLuck, bobber.FishingLure
	instance.entityMu.Unlock()
	if luck != 2 || lure != 0 {
		t.Fatalf("抛竿捕获 luck/lure = %d/%d, want 2/0", luck, lure)
	}

	plain, err := item.FromName("minecraft:fishing_rod", 1)
	if err != nil {
		t.Fatal(err)
	}
	player.inventory.Set(player.selectedHotbarSlot(), plain)
	instance.entityMu.Lock()
	luck = bobber.FishingLuck
	instance.entityMu.Unlock()
	if luck != 2 {
		t.Fatalf("换鱼竿后浮标 luck = %d, want 2", luck)
	}
}

// TestF26FishLureWaitPerLevel 验证鱼饵在抛竿时捕获、换鱼竿后保留，
// 并逐级检查等待时间范围（每级 −100 tick，下限 20）。
func TestF26FishLureWaitPerLevel(t *testing.T) {
	instance, player, x, y, z := f26FishTestArena(t, "F26Lure")
	ids := enchants()
	if ids.lure < 0 {
		t.Skip("lure enchantment missing")
	}
	rod, err := item.FromName("minecraft:fishing_rod", 1)
	if err != nil {
		t.Fatal(err)
	}
	rod = rod.WithEnchantment(ids.lure, 3)
	bobber := f26FishCastRod(t, instance, player, rod, x, y, z)
	instance.entityMu.Lock()
	lure := bobber.FishingLure
	instance.entityMu.Unlock()
	if lure != 3 {
		t.Fatalf("抛竿捕获 lure = %d, want 3", lure)
	}

	plain, err := item.FromName("minecraft:fishing_rod", 1)
	if err != nil {
		t.Fatal(err)
	}
	player.inventory.Set(player.selectedHotbarSlot(), plain)
	instance.entityMu.Lock()
	lure = bobber.FishingLure
	instance.entityMu.Unlock()
	if lure != 3 {
		t.Fatalf("换鱼竿后浮标 lure = %d, want 3", lure)
	}

	for i := 0; i < 200; i++ {
		if wait := instance.fishingWaitTicks(0); wait < 100 || wait > 599 {
			t.Fatalf("鱼饵 0 等待 = %d, want 100..599", wait)
		}
		if wait := instance.fishingWaitTicks(1); wait < 20 || wait > 499 {
			t.Fatalf("鱼饵 I 等待 = %d, want 20..499", wait)
		}
		if wait := instance.fishingWaitTicks(2); wait < 20 || wait > 399 {
			t.Fatalf("鱼饵 II 等待 = %d, want 20..399", wait)
		}
		if wait := instance.fishingWaitTicks(3); wait < 20 || wait > 299 {
			t.Fatalf("鱼饵 III 等待 = %d, want 20..299", wait)
		}
	}
}

// TestF26FishRodRetrieveDamage 验证原版收杆耐久分档：空竿空中 0、落在
// 方块上 2、钓获 1、钩住掉落物 3、钩住生物 5；并验证浮标落地时
// FishingOnGround 会被 Tick 置位。
func TestF26FishRodRetrieveDamage(t *testing.T) {
	helperCases := []struct {
		name                                string
		hookedItem, hookedMob, hookedPlayer int32
		caught, onGround                    bool
		want                                int32
	}{
		{"air", 0, 0, 0, false, false, 0},
		{"ground", 0, 0, 0, false, true, 2},
		{"catch", 0, 0, 0, true, false, 1},
		{"item", 7, 0, 0, false, false, 3},
		{"mob", 0, 9, 0, false, false, 5},
		{"player", 0, 0, 11, false, true, 5},
	}
	for _, tc := range helperCases {
		if got := fishingRetrieveDamage(tc.hookedItem, tc.hookedMob, tc.hookedPlayer, tc.caught, tc.onGround); got != tc.want {
			t.Fatalf("%s: fishingRetrieveDamage = %d, want %d", tc.name, got, tc.want)
		}
	}

	integration := []struct {
		name     string
		prepare  func(t *testing.T, instance *Server, bobber *arrowEntity, x, y, z int)
		want     int32
		creative bool
	}{
		{"air", func(t *testing.T, instance *Server, bobber *arrowEntity, x, y, z int) {
			instance.entityMu.Lock()
			bobber.FishingInWater = false
			instance.entityMu.Unlock()
		}, 0, false},
		{"ground", func(t *testing.T, instance *Server, bobber *arrowEntity, x, y, z int) {
			w := instance.testWorld()
			w.SetBlock(x+1, y-1, z, world.StoneBlock)
			w.SetBlock(x+1, y, z, world.AirBlock)
			instance.entityMu.Lock()
			bobber.X, bobber.Y, bobber.Z = float64(x+1)+0.5, float64(y)+0.15, float64(z)+0.5
			bobber.FishingInWater = false
			bobber.FishingApproach = 0
			bobber.FishingWait = 0
			instance.entityMu.Unlock()
			instance.tick()
			instance.entityMu.Lock()
			onGround := bobber.FishingOnGround
			instance.entityMu.Unlock()
			if !onGround {
				t.Fatal("浮标落在方块上后 FishingOnGround 应为 true")
			}
		}, 2, false},
		{"catch", func(t *testing.T, instance *Server, bobber *arrowEntity, x, y, z int) {
			instance.entityMu.Lock()
			bobber.FishingBite = 1
			instance.entityMu.Unlock()
		}, 1, false},
		{"item", func(t *testing.T, instance *Server, bobber *arrowEntity, x, y, z int) {
			stack, err := item.FromName("minecraft:stone", 1)
			if err != nil {
				t.Fatal(err)
			}
			dropped := instance.spawnItem(world.DimensionOverworld, stack,
				float64(x)+0.5, float64(y)+0.8, float64(z)+0.5, 0, 0, 0, 1000)
			if dropped == nil {
				t.Fatal("创建掉落物失败")
			}
			instance.entityMu.Lock()
			bobber.FishingHookedItem = dropped.ID
			instance.entityMu.Unlock()
		}, 3, false},
		{"mob", func(t *testing.T, instance *Server, bobber *arrowEntity, x, y, z int) {
			mob := instance.addMob(world.DimensionOverworld, mobShulker,
				float64(x)+0.5, float64(y), float64(z)+0.5)
			if mob == nil {
				t.Fatal("生成潜影贝失败")
			}
			instance.entityMu.Lock()
			bobber.FishingHookedMob = mob.ID
			instance.entityMu.Unlock()
		}, 5, false},
		{"creative", func(t *testing.T, instance *Server, bobber *arrowEntity, x, y, z int) {
			instance.entityMu.Lock()
			bobber.FishingBite = 1
			instance.entityMu.Unlock()
		}, 0, true},
	}
	for _, tc := range integration {
		t.Run(tc.name, func(t *testing.T) {
			instance, player, x, y, z := f26FishTestArena(t, "F26Dmg"+tc.name)
			slot := fishingTestRod(t, player)
			player.setPlayerPosition(float64(x)+0.5, float64(y)+2, float64(z)+0.5, 0, 90)
			bobber := f26FishSpawnBobber(t, instance, player, x, y, z)
			tc.prepare(t, instance, bobber, x, y, z)
			if tc.creative {
				player.setGameMode(uint8(config.GameModeCreative))
			}
			if !instance.retrieveFishingBobber(player, bobber.ID, slot, player.inventory.Get(slot)) {
				t.Fatal("收杆失败")
			}
			if got := player.inventory.Get(slot).Damage; got != tc.want {
				t.Fatalf("收杆耐久损耗 = %d, want %d", got, tc.want)
			}
		})
	}
}

// f26FishCheckOpen 是 open_water 断言的测试辅助。
func f26FishCheckOpen(t *testing.T, w *world.World, x, y, z int, want bool, message string) {
	t.Helper()
	if got := fishingOpenWater(w, float64(x)+0.5, float64(y)+0.5, float64(z)+0.5); got != want {
		t.Fatalf("%s: fishingOpenWater = %v, want %v", message, got, want)
	}
}

// TestF26FishOpenWaterBoundary 验证 open_water 的 5×5×4 体积与边界：
// 任意一层出现流动水/下落水或带碰撞的 waterlogged 方块即失败；
// 空碰撞含水方块（发光地衣）与水下方块按原版计入；体积外方块不影响结果。
func TestF26FishOpenWaterBoundary(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "F26Water")
	w := instance.testWorld()
	spawnX, spawnY, spawnZ := instance.spawnPositionFor(world.DimensionOverworld)
	x, y, z := int(spawnX)+8, int(spawnY)+10, int(spawnZ)+8
	source, ok := fluidSourceState(waterBlockName)
	if !ok {
		t.Fatal("缺少水源状态")
	}
	for dy := -1; dy <= 2; dy++ {
		for dx := -2; dx <= 2; dx++ {
			for dz := -2; dz <= 2; dz++ {
				if !w.SetBlock(x+dx, y+dy, z+dz, source) {
					t.Fatal("设置水源方块失败")
				}
			}
		}
	}
	f26FishCheckOpen(t, w, x, y, z, true, "完整 5×5×4 水源")

	flowing, ok := fluidFlowingState(waterBlockName, 7)
	if !ok {
		t.Fatal("缺少流动水状态")
	}
	falling, ok := fluidFallingState(waterBlockName)
	if !ok {
		t.Fatal("缺少下落水状态")
	}
	for dy := -1; dy <= 2; dy++ {
		if !w.SetBlock(x+2, y+dy, z-2, flowing) {
			t.Fatal("设置流动水失败")
		}
		f26FishCheckOpen(t, w, x, y, z, false, "5×5×4 边界内出现流动水")
		if !w.SetBlock(x+2, y+dy, z-2, falling) {
			t.Fatal("设置下落水失败")
		}
		f26FishCheckOpen(t, w, x, y, z, false, "5×5×4 边界内出现下落水")
		if !w.SetBlock(x+2, y+dy, z-2, source) {
			t.Fatal("恢复水源失败")
		}
		f26FishCheckOpen(t, w, x, y, z, true, "恢复水源")
	}

	slab := registry.PlacementSlabsWaterlogged["minecraft:oak_slab"][0]
	if !w.SetBlock(x-2, y+2, z+2, slab) {
		t.Fatal("设置含水台阶失败")
	}
	f26FishCheckOpen(t, w, x, y, z, false, "带碰撞形状的 waterlogged 台阶")
	if fishingWaterAt(w, float64(x-2)+0.5, float64(y+2)+0.5, float64(z+2)+0.5) {
		t.Fatal("带碰撞形状的 waterlogged 台阶不应被浮标视为水")
	}
	if !w.SetBlock(x-2, y+2, z+2, source) {
		t.Fatal("恢复水源失败")
	}

	lichenBase, ok := registry.BlockStateIDs["minecraft:glow_lichen"]
	if !ok {
		t.Fatal("缺少发光地衣")
	}
	lichenWet, ok := registry.WaterloggedState(lichenBase, true)
	if !ok {
		t.Fatal("缺少含水发光地衣状态")
	}
	if !w.SetBlock(x+2, y-1, z+2, lichenWet) {
		t.Fatal("设置含水发光地衣失败")
	}
	f26FishCheckOpen(t, w, x, y, z, true, "空碰撞形状的含水发光地衣")
	if !fishingWaterAt(w, float64(x+2)+0.5, float64(y-1)+0.5, float64(z+2)+0.5) {
		t.Fatal("空碰撞形状的含水发光地衣应被浮标视为水")
	}
	if !w.SetBlock(x+2, y-1, z+2, source) {
		t.Fatal("恢复水源失败")
	}

	seagrass, ok := registry.BlockStateIDs["minecraft:seagrass"]
	if !ok {
		t.Fatal("缺少海草")
	}
	if !w.SetBlock(x, y+2, z-2, seagrass) {
		t.Fatal("设置海草失败")
	}
	f26FishCheckOpen(t, w, x, y, z, true, "海草的水源流体状态")
	if !fishingWaterAt(w, float64(x)+0.5, float64(y+2)+0.5, float64(z-2)+0.5) {
		t.Fatal("海草应被浮标视为水")
	}
	if !w.SetBlock(x, y+2, z-2, source) {
		t.Fatal("恢复水源失败")
	}

	bubble, ok := registry.BlockStateIDs["minecraft:bubble_column"]
	if !ok {
		t.Fatal("缺少气泡柱")
	}
	if !w.SetBlock(x-2, y+1, z, bubble) {
		t.Fatal("设置气泡柱失败")
	}
	f26FishCheckOpen(t, w, x, y, z, true, "气泡柱的水源流体状态")
	if !w.SetBlock(x-2, y+1, z, source) {
		t.Fatal("恢复水源失败")
	}

	if !w.SetBlock(x+3, y, z, world.AirBlock) {
		t.Fatal("清除体积外方块失败")
	}
	f26FishCheckOpen(t, w, x, y, z, true, "5×5×4 体积外方块不影响判定")
	if !w.SetBlock(x, y+3, z, world.AirBlock) {
		t.Fatal("清除体积上方方块失败")
	}
	f26FishCheckOpen(t, w, x, y, z, true, "y+3 在 5×5×4 体积外")

	if !w.SetBlock(x, y, z, world.AirBlock) {
		t.Fatal("移除中心水源失败")
	}
	f26FishCheckOpen(t, w, x, y, z, false, "体积内缺少水源")
}
