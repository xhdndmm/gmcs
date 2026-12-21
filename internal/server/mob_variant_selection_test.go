//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// TestMobVariantBiomeSelection 验证农场动物/狼按群系标签或群系名选择变体。
func TestMobVariantBiomeSelection(t *testing.T) {
	instance := newHopperTestServer(t)
	w := instance.testWorld()
	biomeID := func(name string) uint16 {
		id, ok := registry.SyncEntryID("minecraft:worldgen/biome", name)
		if !ok {
			t.Fatalf("缺少群系注册表项 %s", name)
		}
		return uint16(id)
	}
	setBiome := func(x, z int, name string) {
		if _, err := w.SetBiomeArea(x, z, x, z, biomeID(name)); err != nil {
			t.Fatalf("SetBiomeArea(%d,%d,%s) failed: %v", x, z, name, err)
		}
	}
	// 雪原/热带分别是农场动物的 cold/warm 标签群系；平原回退 temperate。
	setBiome(0, 0, "minecraft:snowy_plains")
	if got := instance.farmAnimalVariantAt(world.DimensionOverworld, 0.5, 0.5); got != cowVariantCold {
		t.Fatalf("snowy_plains farm variant = %d, want cold", got)
	}
	setBiome(8, 0, "minecraft:desert")
	if got := instance.farmAnimalVariantAt(world.DimensionOverworld, 8.5, 0.5); got != cowVariantWarm {
		t.Fatalf("desert farm variant = %d, want warm", got)
	}
	setBiome(16, 0, "minecraft:plains")
	if got := instance.farmAnimalVariantAt(world.DimensionOverworld, 16.5, 0.5); got != cowVariantTemperate {
		t.Fatalf("plains farm variant = %d, want temperate", got)
	}

	// Wolf：群系名与 biome tag（is_jungle/is_savanna/is_badlands）分支。
	wolfCases := []struct {
		biome string
		want  uint8
	}{
		{"minecraft:snowy_taiga", wolfVariantAshen},
		{"minecraft:old_growth_pine_taiga", wolfVariantBlack},
		{"minecraft:old_growth_spruce_taiga", wolfVariantChestnut},
		{"minecraft:grove", wolfVariantSnowy},
		{"minecraft:forest", wolfVariantWoods},
		{"minecraft:plains", wolfVariantPale},
	}
	for i, tc := range wolfCases {
		x := 32 + i*8
		setBiome(x, 0, tc.biome)
		if got := instance.wolfVariantAt(world.DimensionOverworld, float64(x)+0.5, 0.5); got != tc.want {
			t.Fatalf("wolf variant at %s = %d, want %d", tc.biome, got, tc.want)
		}
	}
}

// TestMobVariantMetadataAndPersistence 验证新变体字段的元数据编码（注册表
// Holder 索引为注册表 ID + 1）与 entities.json 往返。
func TestMobVariantMetadataAndPersistence(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	first, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	x, y, z := first.spawnPositionFor(world.DimensionOverworld)
	cow := first.addMob(world.DimensionOverworld, mobCow, x, y, z)
	pig := first.addMob(world.DimensionOverworld, mobPig, x+1, y, z)
	chicken := first.addMob(world.DimensionOverworld, mobChicken, x+2, y, z)
	cat := first.addMob(world.DimensionOverworld, mobCat, x+3, y, z)
	wolf := first.addMob(world.DimensionOverworld, mobWolf, x+4, y, z)
	rabbit := first.addMob(world.DimensionOverworld, mobRabbit, x+5, y, z)
	parrot := first.addMob(world.DimensionOverworld, mobParrot, x+6, y, z)
	if cow == nil || pig == nil || chicken == nil || cat == nil || wolf == nil || rabbit == nil || parrot == nil {
		t.Fatal("生成测试生物失败")
	}
	cow.CowVariant = cowVariantWarm
	pig.PigVariant = pigVariantCold
	chicken.ChickenVariant = chickenVariantWarm
	cat.CatVariant = catVariantJellie
	wolf.WolfVariant = wolfVariantSnowy
	wolf.WolfSoundVariant = wolfSoundVariantCute
	rabbit.RabbitVariant = rabbitVariantGold
	parrot.ParrotVariant = parrotVariantGray
	for _, m := range []*mob{cow, pig, chicken, cat, wolf, rabbit, parrot} {
		m.PersistenceRequired = true
	}
	if err := first.saveEntities(); err != nil {
		t.Fatal(err)
	}
	if err := first.testWorld().Close(); err != nil {
		t.Fatal(err)
	}

	second, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = second.testWorld().Close() }()
	restored := map[mobKind]*mob{}
	second.entityMu.Lock()
	for _, m := range second.mobs {
		restored[m.Kind] = m
	}
	second.entityMu.Unlock()
	check := func(kind mobKind, get func(*mob) uint8, want uint8) *mob {
		m := restored[kind]
		if m == nil {
			t.Fatalf("重启后未恢复 %v", kind)
		}
		if got := get(m); got != want {
			t.Fatalf("%v 恢复的变体 = %d, want %d", kind, got, want)
		}
		return m
	}
	cow2 := check(mobCow, func(m *mob) uint8 { return m.CowVariant }, cowVariantWarm)
	pig2 := check(mobPig, func(m *mob) uint8 { return m.PigVariant }, pigVariantCold)
	chicken2 := check(mobChicken, func(m *mob) uint8 { return m.ChickenVariant }, chickenVariantWarm)
	cat2 := check(mobCat, func(m *mob) uint8 { return m.CatVariant }, catVariantJellie)
	wolf2 := check(mobWolf, func(m *mob) uint8 { return m.WolfVariant }, wolfVariantSnowy)
	if wolf2.WolfSoundVariant != wolfSoundVariantCute {
		t.Fatalf("wolf sound variant = %d, want cute", wolf2.WolfSoundVariant)
	}
	rabbit2 := check(mobRabbit, func(m *mob) uint8 { return m.RabbitVariant }, rabbitVariantGold)
	parrot2 := check(mobParrot, func(m *mob) uint8 { return m.ParrotVariant }, parrotVariantGray)

	metadataChecks := []struct {
		m    *mob
		want []byte
	}{
		{cow2, protocol.EncodeEntityMetadataRegistryHolder(cow2.ID,
			protocol.EntityMetadataCowVariantIndex, protocol.EntityMetadataCowVariantType, int32(cowVariantWarm))},
		{pig2, protocol.EncodeEntityMetadataRegistryHolder(pig2.ID,
			protocol.EntityMetadataPigVariantIndex, protocol.EntityMetadataPigVariantType, int32(pigVariantCold))},
		{chicken2, protocol.EncodeEntityMetadataRegistryHolder(chicken2.ID,
			protocol.EntityMetadataChickenVariantIndex, protocol.EntityMetadataChickenVariantType, int32(chickenVariantWarm))},
		{cat2, protocol.EncodeEntityMetadataRegistryHolder(cat2.ID,
			protocol.EntityMetadataCatVariantIndex, protocol.EntityMetadataCatVariantType, int32(catVariantJellie))},
		{wolf2, protocol.EncodeEntityMetadataRegistryHolder(wolf2.ID,
			protocol.EntityMetadataWolfVariantIndex, protocol.EntityMetadataWolfVariantType, int32(wolfVariantSnowy))},
		{wolf2, protocol.EncodeEntityMetadataRegistryHolder(wolf2.ID,
			protocol.EntityMetadataWolfSoundVariantIndex, protocol.EntityMetadataWolfSoundVariantType, int32(wolfSoundVariantCute))},
		{rabbit2, protocol.EncodeEntityMetadataVarInt(rabbit2.ID,
			protocol.EntityMetadataRabbitVariantIndex, int32(rabbitVariantGold))},
		{parrot2, protocol.EncodeEntityMetadataVarInt(parrot2.ID,
			protocol.EntityMetadataParrotVariantIndex, int32(parrotVariantGray))},
	}
	for i, tc := range metadataChecks {
		if !metadataPacketsContain(tc.m, tc.want) {
			t.Fatalf("metadata check %d (%v) 缺少预期变体元数据包", i, tc.m.Kind)
		}
	}
}

// TestMobVariantInheritanceRules 验证 50% 继承父母之一与兔子 1/20 继承规则。
func TestMobVariantInheritanceRules(t *testing.T) {
	instance := newHopperTestServer(t)
	seen := map[uint8]bool{}
	for seed := uint64(0); seed < 200; seed++ {
		instance.randState.Store(seed)
		got := randomParentVariant(instance, 1, 2)
		if got != 1 && got != 2 {
			t.Fatalf("seed %d: parent variant = %d, want 1 or 2", seed, got)
		}
		seen[got] = true
	}
	if !seen[1] || !seen[2] {
		t.Fatalf("50%% 继承未覆盖双亲: %v", seen)
	}

	mother := &mob{Kind: mobRabbit, RabbitVariant: rabbitVariantBrown}
	father := &mob{Kind: mobRabbit, RabbitVariant: rabbitVariantWhite}
	inherited := false
	for seed := uint64(0); seed < 500; seed++ {
		instance.randState.Store(seed)
		got := instance.rabbitOffspringVariant(mother, father, world.DimensionOverworld, 0.5, 0.5)
		if got != rabbitVariantBrown && got != rabbitVariantWhite && got != rabbitVariantSalt && got != rabbitVariantBlack {
			t.Fatalf("seed %d: rabbit variant = %d", seed, got)
		}
		if got == rabbitVariantWhite {
			inherited = true
		}
	}
	if !inherited {
		t.Fatal("500 个种子中未出现父方兔子变体继承（1/20 * 1/2）")
	}
}

// TestSheepColorSpawnBreedingAndWool 验证羊颜色：群系权重合法、染料混合
// 配方（红+黄→橙、蓝+红→紫等）、无配方异色双亲 50% 继承、同色稳定继承，
// 以及羊毛掉落物品名映射。
func TestSheepColorSpawnBreedingAndWool(t *testing.T) {
	instance := newHopperTestServer(t)
	seenPink := false
	for seed := uint64(0); seed < 2000; seed++ {
		instance.randState.Store(seed)
		color := instance.sheepSpawnColorAt(world.DimensionOverworld, 0.5, 0.5)
		if color >= sheepColorCount {
			t.Fatalf("seed %d: sheep color = %d 越界", seed, color)
		}
		if color == sheepColorPink {
			seenPink = true
		}
	}
	if !seenPink {
		t.Fatal("2000 个种子中未出现 1/500 粉色羊")
	}

	// 染料混合配方：无序、命中时不消耗随机数。
	recipePairs := []struct{ a, b, want uint8 }{
		{sheepColorRed, sheepColorYellow, sheepColorOrange},
		{sheepColorYellow, sheepColorRed, sheepColorOrange},
		{sheepColorBlue, sheepColorRed, sheepColorPurple},
		{sheepColorGray, sheepColorWhite, sheepColorLightGray},
		{sheepColorBlue, sheepColorWhite, sheepColorLightBlue},
		{sheepColorBlack, sheepColorWhite, sheepColorGray},
		{sheepColorGreen, sheepColorWhite, sheepColorLime},
		{sheepColorPurple, sheepColorPink, sheepColorMagenta},
		{sheepColorBlue, sheepColorGreen, sheepColorCyan},
		{sheepColorRed, sheepColorWhite, sheepColorPink},
	}
	for _, tc := range recipePairs {
		instance.randState.Store(123)
		before := instance.randState.Load()
		mother := &mob{SheepColor: tc.a}
		father := &mob{SheepColor: tc.b}
		if got := instance.sheepOffspringColor(mother, father); got != tc.want {
			t.Fatalf("dye mix %d+%d = %d, want %d", tc.a, tc.b, got, tc.want)
		}
		if instance.randState.Load() != before {
			t.Fatalf("dye mix %d+%d consumed random", tc.a, tc.b)
		}
	}

	mother := &mob{SheepColor: sheepColorBrown}
	father := &mob{SheepColor: sheepColorBlue}
	seen := map[uint8]bool{}
	for seed := uint64(0); seed < 200; seed++ {
		instance.randState.Store(seed)
		got := instance.sheepOffspringColor(mother, father)
		if got != sheepColorBrown && got != sheepColorBlue {
			t.Fatalf("seed %d: sheep offspring color = %d", seed, got)
		}
		seen[got] = true
	}
	if !seen[sheepColorBrown] || !seen[sheepColorBlue] {
		t.Fatalf("无配方异色双亲未覆盖 50/50 继承: %v", seen)
	}
	for seed := uint64(0); seed < 50; seed++ {
		instance.randState.Store(seed)
		if got := instance.sheepOffspringColor(mother, mother); got != sheepColorBrown {
			t.Fatalf("同色双亲子代颜色 = %d, want brown", got)
		}
	}
	if got := woolItemNameForColor(sheepColorRed); got != "minecraft:red_wool" {
		t.Fatalf("red wool item = %q", got)
	}
	if got := woolItemNameForColor(sheepColorLightGray); got != "minecraft:light_gray_wool" {
		t.Fatalf("light gray wool item = %q", got)
	}
	if got := woolItemNameForColor(200); got != "minecraft:white_wool" {
		t.Fatalf("invalid color wool item = %q", got)
	}
}
