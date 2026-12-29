//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/world"
)

// structureStubGenerator 在测试平坦生成器上叠加 StructureQuerier，用于验证
// 原版 spawn_overrides 结构站点识别（真实 VanillaGenerator 走同样接口）。
type structureStubGenerator struct {
	testGenerator
	contains map[string][][4]int
}

func (g *structureStubGenerator) StructureContainsAt(name string, x, z int) bool {
	for _, b := range g.contains[name] {
		if x >= b[0] && x <= b[2] && z >= b[1] && z <= b[3] {
			return true
		}
	}
	return false
}

func TestSpawnStructureOverridesExact(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	gen := &structureStubGenerator{contains: map[string][][4]int{
		"minecraft:swamp_hut":        {{2, 2, 10, 10}},
		"minecraft:pillager_outpost": {{2, 34, 10, 42}},
		"minecraft:ancient_city":     {{2, 66, 10, 74}},
		"minecraft:trial_chambers":   {{2, 98, 10, 106}},
		"minecraft:monument":         {{2, 130, 10, 138}},
	}}
	instance, err := newServer(cfg, gen)
	if err != nil {
		t.Fatal(err)
	}
	defer instance.closeWorlds()
	if _, err := instance.testWorld().Chunk(0, 0); err != nil {
		t.Fatalf("加载测试区块失败: %v", err)
	}

	cases := []struct {
		chunkX, chunkZ int
		want           structureSpawnSite
		ok             bool
	}{
		{0, 0, swampHutSpawnSite, true},
		{0, 2, pillagerOutpostSpawnSite, true},
		{0, 4, ancientCitySpawnSite, true},
		{0, 6, trialChambersSpawnSite, true},
		{0, 8, oceanMonumentSpawnSite, true},
		{2, 2, structureSpawnSite{}, false},
	}
	for _, tc := range cases {
		site, ok := instance.structureSpawnSiteAt(world.DimensionOverworld, tc.chunkX, tc.chunkZ)
		if ok != tc.ok || site.name != tc.want.name {
			t.Fatalf("chunk(%d,%d) site = (%q,%v), want (%q,%v)",
				tc.chunkX, tc.chunkZ, site.name, ok, tc.want.name, tc.ok)
		}
	}

	// 沼泽小屋：monster=女巫，creature=猫；原版权重均为 1、数量 1。
	hut, _ := instance.structureSpawnSiteAt(world.DimensionOverworld, 0, 0)
	if !hut.allowsCategory(mobCategoryMonster) || !hut.allowsCategory(mobCategoryCreature) ||
		hut.allowsCategory(mobCategoryWater) {
		t.Fatalf("swamp_hut allowsCategory 分类错误: monster=%v creature=%v water=%v",
			hut.allowsCategory(mobCategoryMonster), hut.allowsCategory(mobCategoryCreature),
			hut.allowsCategory(mobCategoryWater))
	}
	if kind, ok := instance.pickStructureSpawnKind(hut); !ok || kind != mobWitch {
		t.Fatalf("swamp_hut monster 生成 = %q (ok=%v), want witch", mobKinds[kind].name, ok)
	}
	catEntry, ok := instance.pickStructureSpawnEntry(swampHutSpawnSite.overrides[mobCategoryCreature])
	if !ok || catEntry.kind != mobCat || catEntry.minCount != 1 || catEntry.maxCount != 1 {
		t.Fatalf("swamp_hut creature 条目 = %+v (ok=%v), want cat 1..1", catEntry, ok)
	}

	// 前哨站：monster 只有掠夺者 1..1。
	outpost, _ := instance.structureSpawnSiteAt(world.DimensionOverworld, 0, 2)
	if !outpost.allowsCategory(mobCategoryMonster) || outpost.allowsCategory(mobCategoryCreature) {
		t.Fatal("pillager_outpost 应只替换 monster 类别")
	}
	if kind, ok := instance.pickStructureSpawnKind(outpost); !ok || kind != mobPillager {
		t.Fatalf("pillager_outpost 生成 = %q (ok=%v), want pillager", mobKinds[kind].name, ok)
	}

	// 远古城市/试炼密室：空 spawn_overrides 禁止所有类别自然刷怪。
	for _, site := range []structureSpawnSite{ancientCitySpawnSite, trialChambersSpawnSite} {
		for cat := mobCategoryMonster; cat < mobCategoryCount; cat++ {
			if !site.allowsCategory(cat) {
				t.Fatalf("%s 应禁止类别 %d 刷怪", site.name, cat)
			}
		}
		if instance.spawnStructureMobForCategory(world.DimensionOverworld, instance.testWorld(), site,
			mobCategoryMonster, 8, 65, 8, naturalSpawnCounts{}, nil) {
			t.Fatalf("%s 不应生成任何生物", site.name)
		}
	}

	// 原版权重与数量范围：要塞烈焰人 10 (2..3)，海底神殿守卫者 1 (2..4)。
	fortressOverride := netherFortressSpawnSite.overrides[mobCategoryMonster]
	blazeCount := 0
	for _, entry := range fortressOverride.entries {
		if entry.kind == mobBlaze {
			if entry.weight != 10 || entry.minCount != 2 || entry.maxCount != 3 {
				t.Fatalf("fortress blaze 条目 = %+v, want weight10 2..3", entry)
			}
			blazeCount++
		}
	}
	if blazeCount != 1 {
		t.Fatalf("fortress blaze 条目数 = %d, want 1", blazeCount)
	}
	monumentOverride := oceanMonumentSpawnSite.overrides[mobCategoryMonster]
	if len(monumentOverride.entries) != 1 || monumentOverride.entries[0].kind != mobGuardian ||
		monumentOverride.entries[0].weight != 1 || monumentOverride.entries[0].minCount != 2 ||
		monumentOverride.entries[0].maxCount != 4 {
		t.Fatalf("monument override = %+v", monumentOverride)
	}
	for i := 0; i < 32; i++ {
		if count := instance.rollStructureSpawnCount(monumentOverride.entries[0]); count < 2 || count > 4 {
			t.Fatalf("monument 生成数量 = %d, want 2..4", count)
		}
	}
}

// TestDolphinGuardianVillagerSpawnWeightsAndStructureSources 验证：
// 1. 海豚仅在非寒冷海洋群系按原版权重（ocean/deep_ocean=1, lukewarm/warm=2, river/frozen_ocean=0）自然生成；
// 2. 守卫者与村民通用自然生成权重为 0，分别仅来源于海底神殿结构与村庄/雪屋结构。
func TestDolphinGuardianVillagerSpawnWeightsAndStructureSources(t *testing.T) {
	if got := dolphinBiomeSpawnWeight("minecraft:ocean"); got != 1 {
		t.Fatalf("ocean dolphin weight = %d, want 1", got)
	}
	if got := dolphinBiomeSpawnWeight("minecraft:deep_ocean"); got != 1 {
		t.Fatalf("deep_ocean dolphin weight = %d, want 1", got)
	}
	if got := dolphinBiomeSpawnWeight("minecraft:warm_ocean"); got != 2 {
		t.Fatalf("warm_ocean dolphin weight = %d, want 2", got)
	}
	if got := dolphinBiomeSpawnWeight("minecraft:lukewarm_ocean"); got != 2 {
		t.Fatalf("lukewarm_ocean dolphin weight = %d, want 2", got)
	}
	for _, excluded := range []string{"minecraft:river", "minecraft:frozen_ocean", "minecraft:cold_ocean", "minecraft:plains"} {
		if got := dolphinBiomeSpawnWeight(excluded); got != 0 {
			t.Fatalf("%s dolphin weight = %d, want 0", excluded, got)
		}
	}
	if mobKinds[mobGuardian].spawnWeight != 0 {
		t.Fatalf("mobGuardian generic spawnWeight = %d, want 0 (monument structure only)", mobKinds[mobGuardian].spawnWeight)
	}
	if mobKinds[mobVillager].spawnWeight != 0 {
		t.Fatalf("mobVillager generic spawnWeight = %d, want 0 (village/igloo structure only)", mobKinds[mobVillager].spawnWeight)
	}
	monumentEntries := oceanMonumentSpawnSite.overrides[mobCategoryMonster].entries
	if len(monumentEntries) != 1 || monumentEntries[0].kind != mobGuardian || monumentEntries[0].weight != 1 ||
		monumentEntries[0].minCount != 2 || monumentEntries[0].maxCount != 4 {
		t.Fatalf("unexpected ocean monument spawn override: %+v", monumentEntries)
	}
}
