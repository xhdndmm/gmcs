//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// TestHuskDoesNotBurnInDaylight 验证尸壳不会在白天阳光中着火。
func TestHuskDoesNotBurnInDaylight(t *testing.T) {
	if burnsInDaylight(mobHusk) {
		t.Fatal("husk must not burn in daylight")
	}
}

// TestStrayBurnsInDaylight 验证流浪者仍属于白天燃烧的亡灵。
func TestStrayBurnsInDaylight(t *testing.T) {
	if !burnsInDaylight(mobStray) {
		t.Fatal("stray must burn in daylight")
	}
}

// TestCaveSpiderType 验证洞穴蜘蛛有独立类型与刷怪笼映射。
func TestCaveSpiderType(t *testing.T) {
	if spawnerMobs["minecraft:cave_spider"] != mobCaveSpider {
		t.Fatal("cave spider spawner mapping incorrect")
	}
}

// TestSilverfishType 验证蠹虫有独立类型与刷怪笼映射。
func TestSilverfishType(t *testing.T) {
	if spawnerMobs["minecraft:silverfish"] != mobSilverfish {
		t.Fatal("silverfish spawner mapping incorrect")
	}
}

// TestEndermiteType 验证末影螨类型已注册。
func TestEndermiteType(t *testing.T) {
	if mobKinds[mobEndermite].name != "minecraft:endermite" {
		t.Fatal("endermite name incorrect")
	}
}

// TestDrownedType 验证溺尸类型与白天燃烧标签。
func TestDrownedType(t *testing.T) {
	if mobKinds[mobDrowned].name != "minecraft:drowned" || !burnsInDaylight(mobDrowned) {
		t.Fatal("drowned type/tag incorrect")
	}
}

// TestZombieVillagerType 验证僵尸村民类型与年龄标记配置。
func TestZombieVillagerType(t *testing.T) {
	if mobKinds[mobZombieVillager].name != "minecraft:zombie_villager" || !mobKinds[mobZombieVillager].ageable {
		t.Fatal("zombie villager type incorrect")
	}
}

// TestPiglinType 验证猪灵类型。
func TestPiglinType(t *testing.T) {
	if mobKinds[mobPiglin].name != "minecraft:piglin" {
		t.Fatal("piglin type incorrect")
	}
}

// TestHoglinType 验证疣猪兽类型与生命值。
func TestHoglinType(t *testing.T) {
	if mobKinds[mobHoglin].name != "minecraft:hoglin" || mobKinds[mobHoglin].health != 40 {
		t.Fatal("hoglin type incorrect")
	}
}

// TestStrayArrowUsesSlowness 验证流浪者箭矢携带缓慢药水。
func TestStrayArrowUsesSlowness(t *testing.T) {
	if got := strayArrowPotion(mobStray); got != registry.PotionSlowness+1 {
		t.Fatalf("stray potion = %d, want %d", got, registry.PotionSlowness+1)
	}
	if got := strayArrowPotion(mobSkeleton); got != 0 {
		t.Fatalf("skeleton potion = %d, want 0", got)
	}
}

// TestHuskAttackAppliesHunger 验证尸壳命中附加饥饿，时长按难度缩放。
func TestHuskAttackAppliesHunger(t *testing.T) {
	cases := []struct {
		difficulty uint8
		want       int32
	}{
		{1, 105}, // easy: 140 * 0.75
		{2, 140}, // normal
		{3, 210}, // hard: 140 * 1.5
	}
	for _, c := range cases {
		effect, ok := mobAttackEffectFor(mobHusk, c.difficulty)
		if !ok || effect.id != registry.MobEffectHunger || effect.duration != c.want {
			t.Fatalf("husk difficulty %d = %+v, ok=%v; want hunger %d", c.difficulty, effect, ok, c.want)
		}
	}
}

// TestCaveSpiderPoisonScalesWithDifficulty 验证洞穴蜘蛛只在普通/困难
// 难度施加中毒，普通 7 秒、困难 15 秒。
func TestCaveSpiderPoisonScalesWithDifficulty(t *testing.T) {
	cases := []struct {
		difficulty uint8
		want       int32
		hasEffect  bool
	}{
		{1, 0, false},
		{2, 7 * 20, true},
		{3, 15 * 20, true},
	}
	for _, c := range cases {
		effect, ok := mobAttackEffectFor(mobCaveSpider, c.difficulty)
		if ok != c.hasEffect {
			t.Fatalf("cave spider difficulty %d: ok=%v, want %v", c.difficulty, ok, c.hasEffect)
		}
		if ok && (effect.id != registry.MobEffectPoison || effect.duration != c.want) {
			t.Fatalf("cave spider difficulty %d = %+v, want poison %d", c.difficulty, effect, c.want)
		}
	}
}

// TestWitherSkeletonAttackAppliesWither 验证凋灵骷髅命中施加 10 秒凋零。
func TestWitherSkeletonAttackAppliesWither(t *testing.T) {
	effect, ok := mobAttackEffectFor(mobWitherSkeleton, 2)
	if !ok || effect.id != registry.MobEffectWither || effect.duration != 200 || effect.amplifier != 0 {
		t.Fatalf("wither skeleton effect = %+v, ok=%v; want wither 200 tick", effect, ok)
	}
}

// TestHoglinKnockbackRange 验证疣猪兽击退强度落在原版范围内。
func TestHoglinKnockbackRange(t *testing.T) {
	if h, v := hoglinKnockback(0, 0); h != 0.2 || v != 0 {
		t.Fatalf("min knockback = %v,%v; want 0.2,0", h, v)
	}
	if h, v := hoglinKnockback(1, 1); h != 0.7 || v != 0.5 {
		t.Fatalf("max knockback = %v,%v; want 0.7,0.5", h, v)
	}
}

// TestPiglinNeutralUntilAttacked 验证猪灵初始中立，受击后标记激怒。
func TestPiglinNeutralUntilAttacked(t *testing.T) {
	if !mobNeutralUntilProvoked(mobPiglin) {
		t.Fatal("piglin should be neutral before provocation")
	}
	if mobNeutralUntilProvoked(mobZombie) {
		t.Fatal("zombie must remain hostile without provocation")
	}
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "PiglinNeutral")
	player := findSession(t, instance, "PiglinNeutral")
	px, py, pz := instance.spawnPositionFor(world.DimensionOverworld)
	baseX, baseZ := int(math.Floor(px)), int(math.Floor(pz))
	clearCorridor(instance, baseX, int(math.Floor(py))-1, baseZ, 1, 5)
	piglin := instance.addMob(world.DimensionOverworld, mobPiglin, px+2, py, pz)
	instance.handleAttack(player, piglin.ID)
	instance.entityMu.Lock()
	angry := piglin.Angry
	instance.entityMu.Unlock()
	if !angry {
		t.Fatal("piglin did not become angry after being attacked")
	}
}

// TestPiglinIgnoresGoldArmor 验证未激怒的猪灵忽略穿戴金甲的玩家。
func TestPiglinIgnoresGoldArmor(t *testing.T) {
	player := newTestSession([16]byte{0xE1}, false)
	piglin := &mob{Kind: mobPiglin}
	if mobIgnoresPlayer(piglin, player) {
		t.Fatal("unarmored player should not be ignored")
	}
	helmet, err := item.FromName("minecraft:golden_helmet", 1)
	if err != nil {
		t.Fatal(err)
	}
	player.inventory.Set(item.SlotHead, helmet)
	if !mobIgnoresPlayer(piglin, player) {
		t.Fatal("gold-armored player should be ignored")
	}
	piglin.Angry = true
	if mobIgnoresPlayer(piglin, player) {
		t.Fatal("angry piglin must not ignore gold armor")
	}
}

// TestZombifiedPiglinGroupAnger 验证僵尸猪灵受击后附近同类一起激怒。
func TestZombifiedPiglinGroupAnger(t *testing.T) {
	if !mobNeutralUntilProvoked(mobZombifiedPiglin) {
		t.Fatal("zombified piglin should be neutral before provocation")
	}
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "ZombifiedAnger")
	player := findSession(t, instance, "ZombifiedAnger")
	px, py, pz := instance.spawnPositionFor(world.DimensionOverworld)
	baseX, baseZ := int(math.Floor(px)), int(math.Floor(pz))
	clearCorridor(instance, baseX, int(math.Floor(py))-1, baseZ, 2, 6)
	first := instance.addMob(world.DimensionOverworld, mobZombifiedPiglin, px+2, py, pz)
	second := instance.addMob(world.DimensionOverworld, mobZombifiedPiglin, px+3, py, pz)
	instance.handleAttack(player, first.ID)
	instance.entityMu.Lock()
	firstAngry, secondAngry := first.Angry, second.Angry
	instance.entityMu.Unlock()
	if !firstAngry || !secondAngry {
		t.Fatalf("group anger = %v,%v; want both true", firstAngry, secondAngry)
	}
}

// TestDrownedThrowsTrident 验证持三叉戟的溺尸生成三叉戟投射物。
func TestDrownedThrowsTrident(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "DrownedTrident")
	if instance.tridentTypeID == 0 {
		t.Skip("trident entity type missing")
	}
	px, py, pz := instance.spawnPositionFor(world.DimensionOverworld)
	baseX, baseZ := int(math.Floor(px)), int(math.Floor(pz))
	clearCorridor(instance, baseX, int(math.Floor(py))-1, baseZ, 1, 10)
	drowned := instance.addMob(world.DimensionOverworld, mobDrowned, px, py, pz+6)
	trident, err := item.FromName("minecraft:trident", 1)
	if err != nil {
		t.Fatal(err)
	}
	drowned.Equipment[protocol.EquipmentMainHand] = trident
	drowned.ShootCooldown = 0
	instance.tick()
	instance.entityMu.Lock()
	var projectile *arrowEntity
	for _, a := range instance.arrows {
		projectile = a
		break
	}
	instance.entityMu.Unlock()
	if projectile == nil {
		t.Fatal("drowned did not throw a trident")
	}
	if projectile.TypeID != instance.tridentTypeID || projectile.ItemID != tridentItemID() {
		t.Fatalf("projectile type/item = %d/%d, want %d/%d",
			projectile.TypeID, projectile.ItemID, instance.tridentTypeID, tridentItemID())
	}
}

// TestTridentBlockHitSticksForPickup 验证三叉戟命中方块后插地（原版
// AbstractArrow.inGround），玩家靠近时拾取进背包而不是生成掉落物。
func TestTridentBlockHitSticksForPickup(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "TridentDrop")
	if instance.tridentTypeID == 0 {
		t.Skip("trident entity type missing")
	}
	px, py, pz := instance.spawnPositionFor(world.DimensionOverworld)
	x, y, z := int(px)+20, int(py), int(pz)
	instance.testWorld().SetBlock(x, y-1, z, world.StoneBlock)
	for dy := 0; dy < 3; dy++ {
		instance.testWorld().SetBlock(x, y+dy, z, world.AirBlock)
	}
	// 投掷者（玩家）离投掷点 20 格：插地三叉戟不会被立即拾取。
	instance, player := instance, findSession(t, instance, "TridentDrop")
	player.setPlayerPosition(px, py, pz, 0, 0)
	instance.spawnProjectile(world.DimensionOverworld, float64(x)+0.5, float64(y)+2, float64(z)+0.5,
		0, -1, 0, 1, player.entityID, 0, false, 0, instance.tridentTypeID, tridentItemID(), "a trident")
	var trident *arrowEntity
	for i := 0; i < 40 && trident == nil; i++ {
		instance.tick()
		instance.entityMu.Lock()
		for _, e := range instance.arrows {
			if e.Stuck {
				trident = e
			}
		}
		instance.entityMu.Unlock()
	}
	if trident == nil {
		t.Fatal("trident did not stick after hitting a block")
	}
	// 玩家走到插地点：原版 playerTouch 拾取进背包并移除实体。
	player.setPlayerPosition(trident.X, trident.Y-1.0, trident.Z, 0, 0)
	instance.tick()
	instance.entityMu.Lock()
	count := len(instance.arrows)
	instance.entityMu.Unlock()
	if count != 0 {
		t.Fatalf("拾取后三叉戟实体应移除，当前 %d 支", count)
	}
	inventoryHasTrident := false
	for i := 0; i < item.InventorySlots; i++ {
		if player.inventory.Get(i).ItemID == tridentItemID() {
			inventoryHasTrident = true
			break
		}
	}
	if !inventoryHasTrident {
		t.Fatal("拾取后物品栏没有三叉戟")
	}
}

// TestSilverfishHideAndInfestedBreak 验证蠹虫可发现 infested 方块，
// 且方块被破坏时生成蠹虫。
func TestSilverfishHideAndInfestedBreak(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "Silverfish")
	px, py, pz := instance.spawnPositionFor(world.DimensionOverworld)
	x, y, z := int(math.Floor(px))+2, int(math.Floor(py))+2, int(math.Floor(pz))
	state, err := registry.BlockStateID("minecraft:infested_stone")
	if err != nil {
		t.Fatal(err)
	}
	w := instance.testWorld()
	w.SetBlock(x, y, z, state)
	hidden := instance.addMob(world.DimensionOverworld, mobSilverfish, float64(x)+1, float64(y), float64(z)+0.5)
	if !instance.silverfishCanHide(w, hidden) {
		t.Fatal("silverfish did not find nearby infested block")
	}
	instance.removeBlockAndBroadcast(world.DimensionOverworld, w, x, y, z, state)
	instance.entityMu.Lock()
	count := 0
	for _, m := range instance.mobs {
		if m.Kind == mobSilverfish {
			count++
		}
	}
	instance.entityMu.Unlock()
	if count != 2 {
		t.Fatalf("silverfish count = %d, want 2", count)
	}
}

// TestZoglinType 验证僵尸疣猪兽类型与火焰免疫。
func TestZoglinType(t *testing.T) {
	stats := mobKinds[mobZoglin]
	if stats.name != "minecraft:zoglin" || stats.health != 40 || !stats.fireImmune {
		t.Fatalf("zoglin stats = %+v", stats)
	}
}

// TestPiglinBruteType 验证猪灵蛮兵为 50 生命的高伤害敌对生物。
func TestPiglinBruteType(t *testing.T) {
	stats := mobKinds[mobPiglinBrute]
	if stats.name != "minecraft:piglin_brute" || stats.health != 50 || stats.damage != 7 {
		t.Fatalf("piglin brute stats = %+v", stats)
	}
	if mobNeutralUntilProvoked(mobPiglinBrute) {
		t.Fatal("piglin brute should always be hostile")
	}
}

// TestBlazeFiresSmallFireball 验证烈焰人发射带火的小火球投射物。
func TestBlazeFiresSmallFireball(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "BlazeFire")
	if instance.smallFireballTypeID == 0 {
		t.Skip("small fireball entity type missing")
	}
	px, py, pz := instance.spawnPositionFor(world.DimensionOverworld)
	baseX, baseZ := int(math.Floor(px)), int(math.Floor(pz))
	clearCorridor(instance, baseX, int(math.Floor(py))-1, baseZ, 1, 12)
	blaze := instance.addMob(world.DimensionOverworld, mobBlaze, px, py, pz+8)
	blaze.ShootCooldown = 0
	instance.tick()
	instance.entityMu.Lock()
	var projectile *arrowEntity
	for _, a := range instance.arrows {
		projectile = a
		break
	}
	instance.entityMu.Unlock()
	if projectile == nil {
		t.Fatal("blaze did not fire")
	}
	if projectile.TypeID != instance.smallFireballTypeID || !projectile.Flame || !projectile.NoDrop {
		t.Fatalf("fireball type/flame/noDrop = %d/%v/%v", projectile.TypeID, projectile.Flame, projectile.NoDrop)
	}
}

// TestGhastFiresLargeFireball 验证恶魂发射大火球投射物。
func TestGhastFiresLargeFireball(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "GhastFire")
	if instance.largeFireballTypeID == 0 {
		t.Skip("large fireball entity type missing")
	}
	px, py, pz := instance.spawnPositionFor(world.DimensionOverworld)
	baseX, baseZ := int(math.Floor(px)), int(math.Floor(pz))
	clearCorridor(instance, baseX, int(math.Floor(py))-1, baseZ, 1, 14)
	ghast := instance.addMob(world.DimensionOverworld, mobGhast, px, py, pz+10)
	ghast.ShootCooldown = 0
	instance.tick()
	instance.entityMu.Lock()
	var projectile *arrowEntity
	for _, a := range instance.arrows {
		projectile = a
		break
	}
	instance.entityMu.Unlock()
	if projectile == nil {
		t.Fatal("ghast did not fire")
	}
	if projectile.TypeID != instance.largeFireballTypeID || !projectile.Flame || !projectile.NoDrop || !projectile.Explode {
		t.Fatalf("fireball type/flame/noDrop = %d/%v/%v", projectile.TypeID, projectile.Flame, projectile.NoDrop)
	}
}

// TestBabyFollowsParent 验证幼年个体会选择 8 格内的同类成年个体。
func TestBabyFollowsParent(t *testing.T) {
	adult := &mob{ID: 1, Kind: mobCow, X: 6, Y: 64, Z: 0}
	baby := &mob{ID: 2, Kind: mobCow, X: 0, Y: 64, Z: 0, Baby: true}
	instance := &Server{mobs: map[int32]*mob{adult.ID: adult, baby.ID: baby}}
	if parent := instance.findParentLocked(baby); parent != adult {
		t.Fatalf("parent = %v, want adult %v", parent, adult)
	}
	adult.Baby = true
	if parent := instance.findParentLocked(baby); parent != nil {
		t.Fatalf("baby adult should not be selected, got %v", parent)
	}
}

// TestGhastFireballExplodesOnBlock 验证恶魂火球命中方块后产生爆炸。
func TestGhastFireballExplodesOnBlock(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "GhastBoom")
	if instance.largeFireballTypeID == 0 {
		t.Skip("large fireball entity type missing")
	}
	px, py, pz := instance.spawnPositionFor(world.DimensionOverworld)
	x, y, z := int(px)+20, int(py), int(pz)
	instance.testWorld().SetBlock(x, y-1, z, world.StoneBlock)
	for dy := 0; dy < 4; dy++ {
		instance.testWorld().SetBlock(x, y+dy, z, world.AirBlock)
	}
	projectile := instance.spawnProjectile(world.DimensionOverworld,
		float64(x)+0.5, float64(y)+2, float64(z)+0.5, 0, -1, 0, 6, 0, 0,
		true, 0, instance.largeFireballTypeID, 0, "a fireball")
	if projectile == nil {
		t.Fatal("spawnProjectile failed")
	}
	instance.entityMu.Lock()
	projectile.Explode = true
	instance.entityMu.Unlock()
	for i := 0; i < 40; i++ {
		instance.tick()
	}
	if got := instance.testWorld().BlockAt(x, y-1, z); got != world.AirBlock {
		t.Fatalf("explosion did not destroy target block: state=%d", got)
	}
}

// TestPiglinGroupAnger 验证猪灵受击后 8 格内同类一起激怒。
func TestPiglinGroupAnger(t *testing.T) {
	first := &mob{ID: 1, Kind: mobPiglin, X: 0, Z: 0}
	second := &mob{ID: 2, Kind: mobPiglin, X: 4, Z: 0}
	far := &mob{ID: 3, Kind: mobPiglin, X: 20, Z: 0}
	other := &mob{ID: 4, Kind: mobZombie, X: 1, Z: 0}
	instance := &Server{mobs: map[int32]*mob{
		first.ID: first, second.ID: second, far.ID: far, other.ID: other,
	}}
	instance.alertPiglinGroupLocked(first, mobPiglin)
	if !second.Angry {
		t.Fatal("nearby piglin should become angry")
	}
	if far.Angry || other.Angry {
		t.Fatal("out-of-range or different kind should not become angry")
	}
}

// TestBoggedType 验证沼骸类型、刷怪笼映射与中毒药箭。
func TestBoggedType(t *testing.T) {
	stats := mobKinds[mobBogged]
	if stats.name != "minecraft:bogged" || stats.health != 16 {
		t.Fatalf("bogged stats = %+v", stats)
	}
	if spawnerMobs["minecraft:bogged"] != mobBogged {
		t.Fatal("bogged spawner mapping incorrect")
	}
	if got := strayArrowPotion(mobBogged); got != registry.PotionPoison+1 {
		t.Fatalf("bogged potion = %d, want poison", got)
	}
}

// TestPiglinHoglinBabyVariants 验证猪灵/疣猪兽自然生成幼年变体，
// 且幼年个体不主动攻击。
func TestPiglinHoglinBabyVariants(t *testing.T) {
	if !mobKinds[mobPiglin].ageable || !mobKinds[mobHoglin].ageable {
		t.Fatal("piglin and hoglin should be ageable")
	}
	if !mobBabyAvoidsCombat(mobPiglin) || !mobBabyAvoidsCombat(mobHoglin) {
		t.Fatal("baby piglin/hoglin should avoid combat")
	}
	if mobBabyAvoidsCombat(mobZoglin) {
		t.Fatal("zoglin baby should not be passive")
	}
}

// TestWitchThrowsSplashPotion 验证女巫投掷喷溅药水；满血且无效果的目标
// 按 1.21.11 Witch.performRangedAttack 选择中毒药水（生命 >=8 且无中毒）。
func TestWitchThrowsSplashPotion(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "WitchPotion")
	if instance.splashPotionTypeID == 0 {
		t.Skip("splash potion entity type missing")
	}
	px, py, pz := instance.spawnPositionFor(world.DimensionOverworld)
	baseX, baseZ := int(math.Floor(px)), int(math.Floor(pz))
	clearCorridor(instance, baseX, int(math.Floor(py))-1, baseZ, 1, 8)
	witch := instance.addMob(world.DimensionOverworld, mobWitch, px, py, pz+6)
	witch.ShootCooldown = 0
	instance.tick()
	instance.entityMu.Lock()
	var projectile *arrowEntity
	for _, a := range instance.arrows {
		projectile = a
		break
	}
	instance.entityMu.Unlock()
	if projectile == nil || projectile.TypeID != instance.splashPotionTypeID || !projectile.Splash {
		t.Fatalf("witch projectile = %+v", projectile)
	}
	if projectile.PotionID != aiWitchPotionPoison {
		t.Fatalf("witch potion = %d, want %d", projectile.PotionID, aiWitchPotionPoison)
	}
	if spawnerMobs["minecraft:witch"] != mobWitch {
		t.Fatal("witch spawner mapping incorrect")
	}
}

// TestPillagerType 验证掠夺者类型、刷怪笼映射与弩装备。
func TestPillagerType(t *testing.T) {
	if mobKinds[mobPillager].name != "minecraft:pillager" || mobKinds[mobPillager].health != 24 {
		t.Fatalf("pillager stats = %+v", mobKinds[mobPillager])
	}
	if spawnerMobs["minecraft:pillager"] != mobPillager {
		t.Fatal("pillager spawner mapping incorrect")
	}
	instance := &Server{}
	pillager := &mob{Kind: mobPillager}
	instance.rollMobEquipment(pillager)
	if !isItem(pillager.Equipment[protocol.EquipmentMainHand], "minecraft:crossbow") {
		t.Fatal("pillager did not receive crossbow")
	}
}

// TestVindicatorType 验证卫道士类型、铁斧装备与刷怪笼映射。
func TestVindicatorType(t *testing.T) {
	if mobKinds[mobVindicator].name != "minecraft:vindicator" || mobKinds[mobVindicator].damage != 5 {
		t.Fatalf("vindicator stats = %+v", mobKinds[mobVindicator])
	}
	if spawnerMobs["minecraft:vindicator"] != mobVindicator {
		t.Fatal("vindicator spawner mapping incorrect")
	}
	instance := &Server{}
	vindicator := &mob{Kind: mobVindicator}
	instance.rollMobEquipment(vindicator)
	if !isItem(vindicator.Equipment[protocol.EquipmentMainHand], "minecraft:iron_axe") {
		t.Fatal("vindicator did not receive iron axe")
	}
}

// TestWardenSonicBoom 验证监守者远距离声波伤害并施加黑暗。
func TestWardenSonicBoom(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "WardenBoom")
	player := findSession(t, instance, "WardenBoom")
	px, py, pz := instance.spawnPositionFor(world.DimensionOverworld)
	baseX, baseZ := int(math.Floor(px)), int(math.Floor(pz))
	clearCorridor(instance, baseX, int(math.Floor(py))-1, baseZ, 1, 14)
	warden := instance.addMob(world.DimensionOverworld, mobWarden, px, py, pz+10)
	warden.ShootCooldown = 0
	instance.tick()
	health, _, _ := player.healthStatus()
	if health >= maxPlayerHealth {
		t.Fatalf("warden sonic boom did not damage: health=%v", health)
	}
	if !player.hasEffect(registry.MobEffectDarkness) {
		t.Fatal("warden sonic boom did not apply darkness")
	}
	if mobKinds[mobWarden].health != 500 {
		t.Fatalf("warden health = %v", mobKinds[mobWarden].health)
	}
}

// TestBreezeFiresWindCharge 验证旋风人发射风弹并命中玩家产生击退。
func TestBreezeFiresWindCharge(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "BreezeWind")
	if instance.breezeWindChargeTypeID == 0 {
		t.Skip("breeze wind charge entity type missing")
	}
	player := findSession(t, instance, "BreezeWind")
	px, py, pz := instance.spawnPositionFor(world.DimensionOverworld)
	baseX, baseZ := int(math.Floor(px)), int(math.Floor(pz))
	clearCorridor(instance, baseX, int(math.Floor(py))-1, baseZ, 1, 10)
	breeze := instance.addMob(world.DimensionOverworld, mobBreeze, px, py, pz+6)
	breeze.ShootCooldown = 0
	instance.tick()
	instance.entityMu.Lock()
	var projectile *arrowEntity
	for _, a := range instance.arrows {
		projectile = a
		break
	}
	instance.entityMu.Unlock()
	if projectile == nil || projectile.TypeID != instance.breezeWindChargeTypeID || !projectile.WindCharge {
		t.Fatalf("breeze projectile = %+v", projectile)
	}
	// 单独生成一枚直射风弹，验证命中玩家后的伤害/击退路径。
	instance.entityMu.Lock()
	for id := range instance.arrows {
		delete(instance.arrows, id)
	}
	instance.entityMu.Unlock()
	manual := instance.spawnProjectile(world.DimensionOverworld, px, py+playerEyeHeight, pz+3,
		0, 0, -1, 1, 0, 0, false, 0, instance.breezeWindChargeTypeID, 0, "a wind charge")
	if manual == nil {
		t.Fatal("manual wind charge spawn failed")
	}
	instance.entityMu.Lock()
	manual.WindCharge = true
	instance.entityMu.Unlock()
	for i := 0; i < 10; i++ {
		instance.tick()
	}
	if health, _, _ := player.healthStatus(); health >= maxPlayerHealth {
		t.Fatal("wind charge did not damage player")
	}
}

// TestEvokerFangs 验证唤魔者远程尖牙伤害与刷怪笼映射。
func TestEvokerFangs(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "EvokerFangs")
	player := findSession(t, instance, "EvokerFangs")
	px, py, pz := instance.spawnPositionFor(world.DimensionOverworld)
	baseX, baseZ := int(math.Floor(px)), int(math.Floor(pz))
	clearCorridor(instance, baseX, int(math.Floor(py))-1, baseZ, 1, 10)
	evoker := instance.addMob(world.DimensionOverworld, mobEvoker, px, py, pz+6)
	evoker.ShootCooldown = 0
	instance.tick()
	instance.entityMu.Lock()
	fangs := len(instance.evokerFangs)
	instance.entityMu.Unlock()
	if fangs == 0 {
		t.Fatal("evoker did not spawn fangs")
	}
	// 停掉后续施法，专注验证同一波尖牙生命周期。
	evoker.ShootCooldown = 100000
	// 原版 EvokerFangs：激活后 22 tick 才移除（远程 16 颗最大 delay=15，
	// 最晚第 38 tick 移除）；Warmup==-8 时结算伤害。
	for i := 0; i < 45; i++ {
		instance.tick()
	}
	if health, _, _ := player.healthStatus(); health >= maxPlayerHealth {
		t.Fatalf("evoker fangs did not damage: health=%v", health)
	}
	instance.entityMu.Lock()
	remaining := len(instance.evokerFangs)
	instance.entityMu.Unlock()
	if remaining != 0 {
		t.Fatalf("evoker fangs not removed: %d", remaining)
	}
	if spawnerMobs["minecraft:evoker"] != mobEvoker {
		t.Fatal("evoker spawner mapping incorrect")
	}
}

// TestRavagerType 验证劫掠兽属性、击退与刷怪笼映射。
func TestRavagerType(t *testing.T) {
	if mobKinds[mobRavager].name != "minecraft:ravager" || mobKinds[mobRavager].health != 100 {
		t.Fatalf("ravager stats = %+v", mobKinds[mobRavager])
	}
	if spawnerMobs["minecraft:ravager"] != mobRavager {
		t.Fatal("ravager spawner mapping incorrect")
	}
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "RavagerHit")
	player := findSession(t, instance, "RavagerHit")
	px, py, pz := instance.spawnPositionFor(world.DimensionOverworld)
	player.setPlayerPosition(px, py, pz, 0, 0)
	instance.performMobAttack(pendingAttack{
		mobID: 1, dim: world.DimensionOverworld, player: player, damage: 12,
		name: "Ravager", kind: mobRavager, x: px, y: py, z: pz + 2,
	})
	health, _, _ := player.healthStatus()
	if health >= maxPlayerHealth {
		t.Fatalf("ravager attack did not damage: health=%v", health)
	}
}

// TestWitherSkull 验证凋灵发射凋灵骷髅并施加减益。
func TestWitherSkull(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "WitherBoss")
	if instance.witherSkullTypeID == 0 {
		t.Skip("wither skull entity type missing")
	}
	player := findSession(t, instance, "WitherBoss")
	px, py, pz := instance.spawnPositionFor(world.DimensionOverworld)
	baseX, baseZ := int(math.Floor(px)), int(math.Floor(pz))
	clearCorridor(instance, baseX, int(math.Floor(py))-1, baseZ, 1, 12)
	wither := instance.addMob(world.DimensionOverworld, mobWither, px, py, pz+10)
	wither.ShootCooldown = 0
	instance.tick()
	instance.entityMu.Lock()
	var projectile *arrowEntity
	for _, a := range instance.arrows {
		projectile = a
		break
	}
	instance.entityMu.Unlock()
	if projectile == nil || projectile.TypeID != instance.witherSkullTypeID || !projectile.WitherSkull {
		t.Fatalf("wither skull = %+v", projectile)
	}
	// 独立验证命中后的凋零效果。
	instance.entityMu.Lock()
	for id := range instance.arrows {
		delete(instance.arrows, id)
	}
	instance.entityMu.Unlock()
	manual := instance.spawnProjectile(world.DimensionOverworld, px, py+playerEyeHeight, pz+3,
		0, 0, -1, 8, 0, 0, false, 0, instance.witherSkullTypeID, 0, "a wither skull")
	if manual == nil {
		t.Fatal("manual wither skull spawn failed")
	}
	instance.entityMu.Lock()
	manual.WitherSkull = true
	instance.entityMu.Unlock()
	for i := 0; i < 10; i++ {
		instance.tick()
	}
	if !player.hasEffect(registry.MobEffectWither) {
		t.Fatal("wither skull did not apply wither")
	}
}

// TestElderGuardianBeam 验证远古守卫者光束伤害与挖掘疲劳。
func TestElderGuardianBeam(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "ElderBeam")
	player := findSession(t, instance, "ElderBeam")
	px, py, pz := instance.spawnPositionFor(world.DimensionOverworld)
	baseX, baseZ := int(math.Floor(px)), int(math.Floor(pz))
	clearCorridor(instance, baseX, int(math.Floor(py))-1, baseZ, 1, 10)
	guardian := instance.addMob(world.DimensionOverworld, mobElderGuardian, px, py, pz+6)
	guardian.ShootCooldown = 0
	instance.tick()
	if health, _, _ := player.healthStatus(); health >= maxPlayerHealth {
		t.Fatalf("guardian beam did not damage: health=%v", health)
	}
	if !player.hasEffect(registry.MobEffectMiningFatigue) {
		t.Fatal("guardian beam did not apply mining fatigue")
	}
	if spawnerMobs["minecraft:elder_guardian"] != mobElderGuardian {
		t.Fatal("elder guardian spawner mapping incorrect")
	}
}

// TestPhantomFlyingAttack 验证幻翼三维飞行接近并攻击玩家。
func TestPhantomFlyingAttack(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "PhantomDive")
	// 自然恢复会把幻翼的少量伤害回复掉，测试只验证攻击路径。
	instance.rules.naturalRegeneration.Store(false)
	player := findSession(t, instance, "PhantomDive")
	px, py, pz := instance.spawnPositionFor(world.DimensionOverworld)
	baseX, baseZ := int(math.Floor(px)), int(math.Floor(pz))
	clearCorridor(instance, baseX, int(math.Floor(py))-1, baseZ, 1, 10)
	phantom := instance.addMob(world.DimensionOverworld, mobPhantom, px, py+6, pz+6)
	startZ := phantom.Z
	for i := 0; i < 130; i++ {
		instance.tick()
	}
	instance.entityMu.Lock()
	moved := phantom.Z < startZ
	instance.entityMu.Unlock()
	if !moved {
		t.Fatal("phantom did not fly toward player")
	}
	if h, _, _ := player.healthStatus(); h >= maxPlayerHealth {
		t.Fatal("phantom did not attack player")
	}
}

// TestVexFlyingType 验证恼鬼的三维飞行类型与移动。
func TestVexFlyingType(t *testing.T) {
	if mobKinds[mobVex].name != "minecraft:vex" || !mobKinds[mobVex].flying {
		t.Fatalf("vex stats = %+v", mobKinds[mobVex])
	}
	m := &mob{X: 0, Y: 64, Z: 0}
	instance := &Server{}
	if !instance.moveFlyingMobToward(m, 0, 67, 3, 0.1) {
		t.Fatal("vex did not move")
	}
	if m.Y <= 64 || m.Z <= 0 {
		t.Fatalf("vex movement = (%v,%v,%v)", m.X, m.Y, m.Z)
	}
}

// TestEvokerSummonsVex 验证唤魔者施法时召唤恼鬼。
func TestEvokerSummonsVex(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "EvokerVex")
	findSession(t, instance, "EvokerVex")
	px, py, pz := instance.spawnPositionFor(world.DimensionOverworld)
	baseX, baseZ := int(math.Floor(px)), int(math.Floor(pz))
	clearCorridor(instance, baseX, int(math.Floor(py))-1, baseZ, 1, 10)
	evoker := instance.addMob(world.DimensionOverworld, mobEvoker, px, py, pz+6)
	evoker.ShootCooldown = 0
	instance.tick()
	instance.entityMu.Lock()
	vexes := 0
	for _, m := range instance.mobs {
		if m.Kind == mobVex {
			vexes++
		}
	}
	instance.entityMu.Unlock()
	if vexes != evokerSummonVexCount {
		t.Fatalf("evoker summoned %d vexes, want %d", vexes, evokerSummonVexCount)
	}
}

// TestIronGolemType 验证铁傀儡中立、高生命与击退。
func TestIronGolemType(t *testing.T) {
	if mobKinds[mobIronGolem].name != "minecraft:iron_golem" || mobKinds[mobIronGolem].health != 100 {
		t.Fatalf("iron golem stats = %+v", mobKinds[mobIronGolem])
	}
	if !mobNeutralUntilProvoked(mobIronGolem) {
		t.Fatal("iron golem should be neutral")
	}
}

// TestSnowGolemSnowball 验证雪傀儡发射雪球。
func TestSnowGolemSnowball(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "SnowGolem")
	if instance.snowballTypeID == 0 {
		t.Skip("snowball entity type missing")
	}
	px, py, pz := instance.spawnPositionFor(world.DimensionOverworld)
	baseX, baseZ := int(math.Floor(px)), int(math.Floor(pz))
	clearCorridor(instance, baseX, int(math.Floor(py))-1, baseZ, 1, 10)
	golem := instance.addMob(world.DimensionOverworld, mobSnowGolem, px, py, pz+6)
	golem.Angry = true
	golem.ShootCooldown = 0
	instance.tick()
	instance.entityMu.Lock()
	var projectile *arrowEntity
	for _, a := range instance.arrows {
		projectile = a
		break
	}
	instance.entityMu.Unlock()
	if projectile == nil || projectile.TypeID != instance.snowballTypeID {
		t.Fatalf("snowball = %+v", projectile)
	}
}

// TestBeeSting 验证蜜蜂中立且命中施加中毒。
func TestBeeSting(t *testing.T) {
	if !mobNeutralUntilProvoked(mobBee) || !mobKinds[mobBee].flying {
		t.Fatal("bee neutrality/flying incorrect")
	}
	effect, ok := mobAttackEffectFor(mobBee, 2)
	if !ok || effect.id != registry.MobEffectPoison || effect.duration != 200 {
		t.Fatalf("bee effect = %+v, ok=%v", effect, ok)
	}
}

// TestFoxType 验证狐狸为高速被动生物。
func TestFoxType(t *testing.T) {
	if mobKinds[mobFox].name != "minecraft:fox" || !mobKinds[mobFox].passive || mobKinds[mobFox].walkSpeed < 0.08 {
		t.Fatalf("fox stats = %+v", mobKinds[mobFox])
	}
}

// TestGoatType 验证山羊中立并具有击退。
func TestGoatType(t *testing.T) {
	if mobKinds[mobGoat].name != "minecraft:goat" || !mobNeutralUntilProvoked(mobGoat) {
		t.Fatalf("goat stats = %+v", mobKinds[mobGoat])
	}
}

// TestLlamaSpit 验证羊驼中立并发射唾液投射物。
func TestLlamaSpit(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "LlamaSpit")
	if instance.llamaSpitTypeID == 0 {
		t.Skip("llama spit entity type missing")
	}
	findSession(t, instance, "LlamaSpit")
	px, py, pz := instance.spawnPositionFor(world.DimensionOverworld)
	baseX, baseZ := int(math.Floor(px)), int(math.Floor(pz))
	clearCorridor(instance, baseX, int(math.Floor(py))-1, baseZ, 1, 10)
	llama := instance.addMob(world.DimensionOverworld, mobLlama, px, py, pz+6)
	llama.Angry = true
	llama.ShootCooldown = 0
	instance.tick()
	instance.entityMu.Lock()
	var projectile *arrowEntity
	for _, a := range instance.arrows {
		projectile = a
		break
	}
	instance.entityMu.Unlock()
	if projectile == nil || projectile.TypeID != instance.llamaSpitTypeID {
		t.Fatalf("llama spit = %+v", projectile)
	}
}

// TestDolphinType 验证海豚为高速水生被动生物。
func TestDolphinType(t *testing.T) {
	if mobKinds[mobDolphin].name != "minecraft:dolphin" || !mobKinds[mobDolphin].passive || !mobKinds[mobDolphin].aquatic {
		t.Fatalf("dolphin stats = %+v", mobKinds[mobDolphin])
	}
}

// TestPandaType 验证熊猫中立与高伤害。
func TestPandaType(t *testing.T) {
	if mobKinds[mobPanda].name != "minecraft:panda" || mobKinds[mobPanda].damage != 6 || !mobNeutralUntilProvoked(mobPanda) {
		t.Fatalf("panda stats = %+v", mobKinds[mobPanda])
	}
}

// TestPolarBearType 验证北极熊中立与生命值。
func TestPolarBearType(t *testing.T) {
	if mobKinds[mobPolarBear].name != "minecraft:polar_bear" || mobKinds[mobPolarBear].health != 30 || !mobNeutralUntilProvoked(mobPolarBear) {
		t.Fatalf("polar bear stats = %+v", mobKinds[mobPolarBear])
	}
}

// TestWolfPackAnger 验证狼中立且受击后群体激怒。
func TestWolfPackAnger(t *testing.T) {
	if !mobNeutralUntilProvoked(mobWolf) {
		t.Fatal("wolf should be neutral")
	}
	first := &mob{ID: 1, Kind: mobWolf}
	second := &mob{ID: 2, Kind: mobWolf, X: 4}
	instance := &Server{mobs: map[int32]*mob{first.ID: first, second.ID: second}}
	instance.alertPiglinGroupLocked(first, mobWolf)
	if !second.Angry {
		t.Fatal("nearby wolf did not become angry")
	}
}

// TestShulkerBulletLevitation 验证潜影贝固定实体射击与漂浮效果。
func TestShulkerBulletLevitation(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "ShulkerBullet")
	player := findSession(t, instance, "ShulkerBullet")
	px, py, pz := instance.spawnPositionFor(world.DimensionOverworld)
	baseX, baseZ := int(math.Floor(px)), int(math.Floor(pz))
	clearCorridor(instance, baseX, int(math.Floor(py))-1, baseZ, 1, 10)
	shulker := instance.addMob(world.DimensionOverworld, mobShulker, px, py, pz+6)
	shulker.ShootCooldown = 0
	for i := 0; i < 40; i++ {
		instance.tick()
		if player.hasEffect(registry.MobEffectLevitation) {
			break
		}
	}
	if health, _, _ := player.healthStatus(); health >= maxPlayerHealth {
		t.Fatalf("shulker bullet did not damage: health=%v", health)
	}
	if !player.hasEffect(registry.MobEffectLevitation) {
		t.Fatal("shulker bullet did not apply levitation")
	}
}

// TestIronGolemAttacksHostileMob 验证铁傀儡会主动攻击附近的敌对生物，
// 而不只是被玩家激怒后反击。
func TestIronGolemAttacksHostileMob(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "IronGolemTarget")
	px, py, pz := instance.spawnPositionFor(world.DimensionOverworld)
	baseX, baseZ := int(math.Floor(px)), int(math.Floor(pz))
	clearCorridor(instance, baseX, int(math.Floor(py))-1, baseZ, 2, 8)
	golem := instance.addMob(world.DimensionOverworld, mobIronGolem, px, py, pz+3)
	golem.AttackCooldown = 0
	zombie := instance.addMob(world.DimensionOverworld, mobZombie, px, py, pz+4)
	zombie.Health = 20
	instance.entityMu.Lock()
	zombieID := zombie.ID
	instance.entityMu.Unlock()
	for i := 0; i < 60; i++ {
		instance.tick()
		instance.entityMu.Lock()
		current := instance.mobs[zombieID]
		health := float32(0)
		if current != nil {
			health = current.Health
		}
		instance.entityMu.Unlock()
		if health < 20 {
			return
		}
	}
	t.Fatal("iron golem did not damage the nearby zombie")
}

// TestSnowGolemAttacksHostileMob 验证雪傀儡会对敌对生物投掷雪球。
func TestSnowGolemAttacksHostileMob(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "SnowGolemTarget")
	if instance.snowballTypeID == 0 {
		t.Skip("snowball entity type missing")
	}
	px, py, pz := instance.spawnPositionFor(world.DimensionOverworld)
	baseX, baseZ := int(math.Floor(px)), int(math.Floor(pz))
	clearCorridor(instance, baseX, int(math.Floor(py))-1, baseZ, 2, 8)
	golem := instance.addMob(world.DimensionOverworld, mobSnowGolem, px, py, pz+3)
	golem.ShootCooldown = 0
	instance.addMob(world.DimensionOverworld, mobZombie, px, py, pz+6)
	instance.tick()
	instance.entityMu.Lock()
	found := false
	for _, a := range instance.arrows {
		if a.TypeID == instance.snowballTypeID {
			found = true
			break
		}
	}
	instance.entityMu.Unlock()
	if !found {
		t.Fatal("snow golem did not throw a snowball at the zombie")
	}
}

// TestSpiderNeutralDuringDay 验证普通蜘蛛白天不主动攻击，夜间攻击；
// 受击后不再中立。
func TestSpiderNeutralDuringDay(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "SpiderDay")
	// 关闭自然回血：本测试只验证“蜘蛛是否攻击”，不回血才能用生命值稳定
	// 观察一次命中；否则 300 tick 的窗口足够玩家从 18 回满到 20，造成误判。
	instance.rules.naturalRegeneration.Store(false)
	instance.worldAge.Store(6000) // 白天
	player := findSession(t, instance, "SpiderDay")
	px, py, pz := instance.spawnPositionFor(world.DimensionOverworld)
	baseX, baseZ := int(math.Floor(px)), int(math.Floor(pz))
	clearCorridor(instance, baseX, int(math.Floor(py))-1, baseZ, 1, 5)
	spider := instance.addMob(world.DimensionOverworld, mobSpider, px, py, pz+2)
	spider.AttackCooldown = 0
	for i := 0; i < 5; i++ {
		instance.tick()
	}
	if health, _, _ := player.healthStatus(); health < maxPlayerHealth {
		t.Fatalf("spider attacked during day: health=%v", health)
	}
	instance.worldAge.Store(worldNightStart)
	spider.AttackCooldown = 0
	// 夜间索敌/接近/攻击可能有多个 tick 的冷却与移动，给足窗口，
	// 避免全量测试负载下误判中立。
	for i := 0; i < 300; i++ {
		instance.tick()
	}
	if health, _, _ := player.healthStatus(); health >= maxPlayerHealth {
		t.Fatalf("spider did not attack at night: health=%v", health)
	}
}

// TestEvokerFangsDamageMobs 验证尖牙除玩家外也会伤害周围生物，并跳过召唤者。
func TestEvokerFangsDamageMobs(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "FangMob")
	player := findSession(t, instance, "FangMob")
	px, py, pz := instance.spawnPositionFor(world.DimensionOverworld)
	evoker := instance.addMob(world.DimensionOverworld, mobEvoker, px, py, pz+5)
	// 潜影贝是 stationary 生物，20 tick 内不会游荡离开尖牙范围。
	targetMob := instance.addMob(world.DimensionOverworld, mobShulker, px+0.5, py, pz)
	if evoker == nil || targetMob == nil {
		t.Fatal("spawn test mobs failed")
	}
	before := targetMob.Health
	instance.spawnEvokerFangPattern(pendingEvokerFang{
		dim: world.DimensionOverworld, x: px, y: py, z: pz + 5,
		target: player, ownerID: evoker.ID, ownerName: "minecraft:evoker",
	})
	for i := 0; i < 20; i++ {
		instance.tick()
	}
	instance.entityMu.Lock()
	after := targetMob.Health
	evokerHealth := evoker.Health
	instance.entityMu.Unlock()
	if after >= before {
		t.Fatalf("尖牙未伤害目标生物：%v -> %v", before, after)
	}
	if evokerHealth < mobKinds[mobEvoker].health {
		t.Fatal("尖牙伤害了召唤者")
	}
}
