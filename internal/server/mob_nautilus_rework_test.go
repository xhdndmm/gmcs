//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"slices"
	"testing"

	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

func TestZombieNautilusCoralVariantDrownedRiderAndNautilusSpawns(t *testing.T) {
	s := newHopperTestServer(t)

	// 暖水海洋生成珊瑚变种（variant=1），其余海洋生成普通变种（variant=0）。
	if got := zombieNautilusVariantForBiome("minecraft:warm_ocean"); got != 1 {
		t.Fatalf("warm_ocean variant = %d, want 1 (warm/coral)", got)
	}
	if got := zombieNautilusVariantForBiome("minecraft:ocean"); got != 0 {
		t.Fatalf("ocean variant = %d, want 0 (temperate)", got)
	}

	// 海洋敌对刷怪池包含僵尸鹦鹉螺。
	for _, biome := range []string{"minecraft:ocean", "minecraft:warm_ocean", "minecraft:deep_ocean"} {
		if !slices.Contains(biomeHostileMobs[biome], mobZombieNautilus) {
			t.Errorf("biomeHostileMobs[%s] missing mobZombieNautilus", biome)
		}
	}

	// 溺尸骑乘僵尸鹦鹉螺自然生成（暖水海洋珊瑚变种 + 手持三叉戟）。
	zn, rider := s.spawnZombieNautilusWithDrownedRider(world.DimensionOverworld, 4.5, 64, 4.5, "minecraft:warm_ocean")
	if zn == nil || rider == nil {
		t.Fatal("spawnZombieNautilusWithDrownedRider returned nil")
	}
	s.entityMu.Lock()
	variant := zn.ZombieNautilusVariant
	passengers := len(zn.MobPassengers)
	parentID := rider.PassengerParentID
	tridentID, _ := registry.ItemID("minecraft:trident")
	hasTrident := rider.Equipment[protocol.EquipmentMainHand].ItemID == tridentID
	s.entityMu.Unlock()
	if variant != 1 {
		t.Fatalf("warm_ocean zombie_nautilus variant = %d, want 1", variant)
	}
	if passengers != 1 || parentID != zn.ID {
		t.Fatalf("drowned rider binding broken: passengers=%d parent=%d", passengers, parentID)
	}
	if !hasTrident {
		t.Fatal("drowned rider should hold a trident")
	}

	// 鹦鹉螺吸引附近 16 格内的溺尸。
	n := s.addMob(world.DimensionOverworld, mobNautilus, 10.5, 64, 10.5)
	nearDrowned := s.addMob(world.DimensionOverworld, mobDrowned, 16.5, 64, 10.5)
	farDrowned := s.addMob(world.DimensionOverworld, mobDrowned, 40.5, 64, 10.5)
	if !nautilusAttractsDrowned(nearDrowned, n) {
		t.Fatal("nautilus should attract drowned within 16 blocks")
	}
	if nautilusAttractsDrowned(farDrowned, n) {
		t.Fatal("nautilus should NOT attract drowned beyond 16 blocks")
	}

	// 鹦鹉螺自然生成存在 5% 幼年概率。
	sawBaby := false
	for i := 0; i < 80; i++ {
		m := s.spawnNaturalNautilus(world.DimensionOverworld, float64(i)+0.5, 64, 20.5)
		if m != nil && m.Baby {
			sawBaby = true
			break
		}
	}
	if !sawBaby {
		t.Fatal("spawnNaturalNautilus did not produce any baby in 80 spawns")
	}
}

func TestNautilusSaddleWanderLimitShearsAndBucketFoodTag(t *testing.T) {
	s := newHopperTestServer(t)
	s.itemsEnabled = true
	floor := hopperTestPad(t, s, 6, 6, 8)
	top := float64(floor + 1)

	// 验证 #nautilus_bucket_food 标签存在并包含河豚桶。
	pufferBucket, err := registry.ItemID("minecraft:pufferfish_bucket")
	if err != nil {
		t.Fatalf("pufferfish_bucket item id: %v", err)
	}
	if !registry.ItemInTag("minecraft:nautilus_bucket_food", pufferBucket) {
		t.Fatal("pufferfish_bucket should be in #minecraft:nautilus_bucket_food")
	}

	n := s.addMob(world.DimensionOverworld, mobNautilus, 6.5, top, 6.5)
	s.entityMu.Lock()
	n.Tamed = true
	s.entityMu.Unlock()

	player := newOfflineTestSession(t, s, "NautilusTamer", 83, nil)
	player.setPlayerPosition(6.5, top, 7.5, 0, 0)
	slot := player.selectedHotbarSlot()
	player.inventory.Set(slot, testStack(t, "minecraft:saddle", 1))

	// 上鞍并记录 16 格游荡中心。
	s.handleInteract(player, protocol.InteractDetails{TargetID: n.ID, Action: protocol.InteractActionInteract, Hand: 0})
	s.entityMu.Lock()
	saddled := n.Saddle
	homeSet := n.SaddleHomeSet
	// 移动到距家 25 格之外，触发 16 格回游限制。
	n.X = n.SaddleHomeX + 25
	beforeX := n.X
	ctx := &aiContext{s: s, w: s.worldFor(world.DimensionOverworld), m: n, stats: mobKinds[mobNautilus]}
	pulled := nautilusEnforceSaddleHome(ctx)
	afterX := n.X
	// 移回玩家旁边以测试剪刀卸鞍。
	n.X, n.Y, n.Z = 6.5, top, 6.5
	s.entityMu.Unlock()

	if !saddled || !homeSet {
		t.Fatalf("nautilus saddle=%v homeSet=%v, want true/true", saddled, homeSet)
	}
	if !pulled || afterX >= beforeX {
		t.Fatalf("saddled nautilus beyond 16 blocks should steer home: pulled=%v before=%.2f after=%.2f", pulled, beforeX, afterX)
	}

	// 手持剪刀右键卸鞍，掉落鞍并清除游荡中心。
	player.inventory.Set(slot, testStack(t, "minecraft:shears", 1))
	s.handleInteract(player, protocol.InteractDetails{TargetID: n.ID, Action: protocol.InteractActionInteract, Hand: 0})

	s.entityMu.Lock()
	saddledAfter := n.Saddle
	homeAfter := n.SaddleHomeSet
	saddleID, _ := registry.ItemID("minecraft:saddle")
	droppedSaddle := false
	for _, it := range s.items {
		if it.Stack.ItemID == saddleID {
			droppedSaddle = true
			break
		}
	}
	s.entityMu.Unlock()

	if saddledAfter || homeAfter {
		t.Fatalf("after shearing: saddle=%v homeSet=%v, want false/false", saddledAfter, homeAfter)
	}
	if !droppedSaddle {
		t.Fatal("shearing nautilus saddle should drop a saddle item")
	}
}

func TestNautilusArmorsBuriedTreasureAndUndeadImmunity(t *testing.T) {
	s := newHopperTestServer(t)

	// 5 种鹦鹉螺铠均可穿戴于鹦鹉螺与僵尸鹦鹉螺。
	armors := []string{
		"minecraft:copper_nautilus_armor",
		"minecraft:iron_nautilus_armor",
		"minecraft:golden_nautilus_armor",
		"minecraft:diamond_nautilus_armor",
		"minecraft:netherite_nautilus_armor",
	}
	for _, name := range armors {
		st := testStack(t, name, 1)
		if !mobBodyEquipmentAllowed(mobNautilus, st) {
			t.Errorf("mobNautilus should accept %s", name)
		}
		if !mobBodyEquipmentAllowed(mobZombieNautilus, st) {
			t.Errorf("mobZombieNautilus should accept %s", name)
		}
	}

	// 埋藏宝藏默认战利品表包含 4 种箱子产出的鹦鹉螺铠。
	s.ensureLootTablesLoaded()
	bt, ok := s.lootTableByID("minecraft:chests/buried_treasure")
	if !ok {
		t.Fatal("default minecraft:chests/buried_treasure loot table not loaded")
	}
	seen := make(map[string]bool)
	for i := 0; i < 600; i++ {
		for _, st := range rollLootTable(s, bt, lootRollContext{}) {
			if name, ok := registry.ItemName(st.ItemID); ok {
				seen[name] = true
			}
		}
	}
	for _, want := range []string{"minecraft:heart_of_the_sea", "minecraft:copper_nautilus_armor", "minecraft:iron_nautilus_armor", "minecraft:golden_nautilus_armor"} {
		if !seen[want] {
			t.Errorf("buried_treasure did not roll %s in 600 trials", want)
		}
	}

	// 僵尸鹦鹉螺：陆地阳光燃烧 + 亡灵药水反转（瞬间治疗扣血、瞬间伤害回血）+ 免疫中毒与生命恢复。
	s.worldAge.Store(6000)
	floor := hopperTestPad(t, s, 8, 8, 8)
	top := float64(floor + 1)
	zn := s.addMob(world.DimensionOverworld, mobZombieNautilus, 8.5, top, 8.5)
	s.entityMu.Lock()
	s.tickMobEnvironment(s.worldFor(world.DimensionOverworld), zn)
	burnedOnLand := zn.FireTicks > 0

	// 亡灵药水反转与免疫。
	zn.Health = 10
	env := &mobEnvironment{dim: zn.Dim, kind: zn.Kind, x: zn.X, z: zn.Z}
	s.applyPotionEffectsToMobLocked(zn, []registry.PotionEffect{
		{ID: registry.MobEffectInstantHealth, Amplifier: 0, Duration: 1},
	}, env)
	hpAfterHeal := zn.Health

	s.applyPotionEffectsToMobLocked(zn, []registry.PotionEffect{
		{ID: registry.MobEffectInstantDamage, Amplifier: 0, Duration: 1},
	}, env)
	hpAfterHarm := zn.Health

	s.applyPotionEffectsToMobLocked(zn, []registry.PotionEffect{
		{ID: registry.MobEffectPoison, Amplifier: 0, Duration: 100},
		{ID: registry.MobEffectRegeneration, Amplifier: 0, Duration: 100},
	}, env)
	poisonActive := zn.Effects[registry.MobEffectPoison].active
	regenActive := zn.Effects[registry.MobEffectRegeneration].active
	s.entityMu.Unlock()

	if !burnedOnLand {
		t.Fatal("zombie_nautilus on land in sunlight should burn")
	}
	if hpAfterHeal >= 10 {
		t.Fatalf("undead instant_health should damage zombie_nautilus: hp=%.1f", hpAfterHeal)
	}
	if hpAfterHarm <= hpAfterHeal {
		t.Fatalf("undead instant_damage should heal zombie_nautilus: before=%.1f after=%.1f", hpAfterHeal, hpAfterHarm)
	}
	if poisonActive || regenActive {
		t.Fatalf("undead zombie_nautilus should be immune to poison (%v) and regeneration (%v)", poisonActive, regenActive)
	}
}
