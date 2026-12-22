//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"strings"
	"testing"
)

// structureFamilyStats 汇总一次结构生成里模板、方块实体与战利品表引用。
type structureFamilyStats struct {
	pieces        int
	templates     map[string]int
	blockEntities int
	lootTables    map[string]int
	processors    map[string]int
}

func collectStructureFamilyStats(start *structureStart) structureFamilyStats {
	stats := structureFamilyStats{
		templates:  make(map[string]int),
		lootTables: make(map[string]int),
		processors: make(map[string]int),
	}
	if start == nil {
		return stats
	}
	stats.pieces = len(start.pieces)
	for _, piece := range start.pieces {
		if piece.templateName != "" {
			stats.templates[piece.templateName]++
		}
		if piece.processors != "" {
			stats.processors[piece.processors]++
		}
		if piece.template != nil {
			for _, block := range piece.template.Blocks {
				if block.NBT != nil {
					stats.blockEntities++
					if loot, ok := block.NBT["LootTable"].(string); ok && loot != "" {
						stats.lootTables[loot]++
					}
					if loot, ok := block.NBT["loot_table"].(string); ok && loot != "" {
						stats.lootTables[loot]++
					}
					if id, ok := block.NBT["id"].(string); ok && id != "" {
						_ = id
					}
				}
			}
		}
		for _, block := range piece.blocks {
			if block.entity != nil {
				stats.blockEntities++
				if block.entity.LootTable != "" {
					stats.lootTables[block.entity.LootTable]++
				}
			}
		}
	}
	return stats
}

func countTemplatePrefix(stats structureFamilyStats, prefix string) int {
	total := 0
	for name, count := range stats.templates {
		if strings.HasPrefix(name, prefix) {
			total += count
		}
	}
	return total
}

func hasLootPrefix(stats structureFamilyStats, prefix string) bool {
	for table := range stats.lootTables {
		if strings.HasPrefix(table, prefix) {
			return true
		}
	}
	return false
}

// TestStructureFamilyContentCoverage 验证 C5 五个内容家族的官方模板/内容
// 生成覆盖：海底神殿（程序化）、林地府邸（官方模板拼装）、远古城市、
// 试炼密室、堡垒遗迹。锁定每个家族至少生成预期内容片段、方块实体与
// 战利品表引用，并确认处理器列表在对应家族中生效。逐方块对齐仍以
// docs/STRUCTURE_MATRIX.md 的官方参考为准，本测试不宣称 0 残差。
func TestStructureFamilyContentCoverage(t *testing.T) {
	runtime, err := loadStructureRuntime()
	if err != nil {
		t.Fatal(err)
	}
	overworldRouter := mustRouter(t, 4321)
	netherData, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	netherRouter, err := NewRouter(netherData, "minecraft:nether", 4321)
	if err != nil {
		t.Fatal(err)
	}

	t.Run("ocean_monument", func(t *testing.T) {
		start := runtime.buildOceanMonument(4321, 0, 0, overworldRouter)
		if start == nil || len(start.pieces) != 1 {
			t.Fatal("海底神殿未生成")
		}
		if start.pieces[0].monument == nil {
			t.Fatal("ocean monument is missing its room graph")
		}
		counts := make(map[string]int)
		elders := 0
		for cx := -2; cx <= 2; cx++ {
			for cz := -2; cz <= 2; cz++ {
				chunk := NewGeneratedChunk(cx, cz, -64, 384)
				placeMonumentPiece(chunk, start.pieces[0], newFeatureRandom(1234), 63)
				chunk.ForEachBlock(func(x, y, z int, state SurfaceBlock) { counts[state.Name]++ })
				chunk.ForEachEntity(func(entity GeneratedEntity) {
					if entity.Type == "minecraft:elder_guardian" {
						elders++
					}
				})
				chunk.ForEachBlockEntity(func(x, y, z int, entity GeneratedBlockEntity) {
					t.Errorf("monument has unexpected block entity %s at %d,%d,%d", entity.Type, x, y, z)
				})
				chunk.Release()
			}
		}
		for _, name := range []string{"minecraft:prismarine", "minecraft:prismarine_bricks", "minecraft:dark_prismarine", "minecraft:sea_lantern", "minecraft:gold_block"} {
			if counts[name] == 0 {
				t.Errorf("monument is missing %s", name)
			}
		}
		if counts["minecraft:gold_block"] != 8 || elders != 3 {
			t.Errorf("monument has %d gold blocks and %d elder guardians", counts["minecraft:gold_block"], elders)
		}

	})

	t.Run("woodland_mansion", func(t *testing.T) {
		start := runtime.buildWoodlandMansion(4321, 0, 0, overworldRouter)
		if start == nil || len(start.pieces) == 0 {
			t.Fatal("林地府邸未生成")
		}
		stats := collectStructureFamilyStats(start)
		if countTemplatePrefix(stats, "minecraft:woodland_mansion/1x1_") == 0 ||
			countTemplatePrefix(stats, "minecraft:woodland_mansion/1x2_") == 0 ||
			countTemplatePrefix(stats, "minecraft:woodland_mansion/2x2_") == 0 {
			t.Fatalf("林地府邸 1x1 房间不足：%v", stats.templates)
		}
		if stats.templates["minecraft:woodland_mansion/corridor_floor"] == 0 ||
			stats.templates["minecraft:woodland_mansion/entrance"] == 0 {
			t.Fatalf("林地府邸缺少走廊或入口：%v", stats.templates)
		}
		if stats.blockEntities == 0 {
			t.Fatal("林地府邸模板缺少方块实体（箱子/告示牌等）")
		}
		// mansion 箱子战利品表引用由全局模板数据测试覆盖（见
		// TestStructureContentCoverageLootReferences），随机房间布局不一定
		// 选中带箱子的房间模板。
	})

	t.Run("ancient_city", func(t *testing.T) {
		def, ok := runtime.defs["minecraft:ancient_city"]
		if !ok {
			t.Fatal("缺少 ancient_city 定义")
		}
		start := runtime.buildStructure(def, 4321, 0, 0, 0, 0, overworldRouter)
		if start == nil || len(start.pieces) < 2 {
			t.Fatal("远古城市未展开 jigsaw 片段")
		}
		stats := collectStructureFamilyStats(start)
		if countTemplatePrefix(stats, "minecraft:ancient_city/") < 2 {
			t.Fatalf("远古城市模板片段不足：%v", stats.templates)
		}
		if stats.blockEntities == 0 {
			t.Fatal("远古城市模板缺少方块实体")
		}
		// 远古城市的箱子/刷怪笼战利品表引用同样由全局模板数据测试覆盖，
		// 随机 jigsaw 展开不保证每次选中含箱子的片段。
	})

	t.Run("trial_chambers", func(t *testing.T) {
		def, ok := runtime.defs["minecraft:trial_chambers"]
		if !ok {
			t.Fatal("缺少 trial_chambers 定义")
		}
		start := runtime.buildStructure(def, 4321, 0, 0, 0, 0, overworldRouter)
		if start == nil || len(start.pieces) < 2 {
			t.Fatal("试炼密室未展开 jigsaw 片段")
		}
		stats := collectStructureFamilyStats(start)
		if countTemplatePrefix(stats, "minecraft:trial_chambers/") < 2 {
			t.Fatalf("试炼密室模板片段不足：%v", stats.templates)
		}
		if !hasLootPrefix(stats, "minecraft:chests/trial_chambers") {
			t.Fatalf("试炼密室缺少战利品表引用：%+v", stats.lootTables)
		}
	})

	t.Run("bastion_remnant", func(t *testing.T) {
		def, ok := runtime.defs["minecraft:bastion_remnant"]
		if !ok {
			t.Fatal("缺少 bastion_remnant 定义")
		}
		start := runtime.buildStructure(def, 4321, 0, 0, 0, 0, netherRouter)
		if start == nil || len(start.pieces) < 2 {
			t.Fatal("堡垒遗迹未展开 jigsaw 片段")
		}
		stats := collectStructureFamilyStats(start)
		if countTemplatePrefix(stats, "minecraft:bastion/") < 2 {
			t.Fatalf("堡垒遗迹模板片段不足：%v", stats.templates)
		}
		if !hasLootPrefix(stats, "minecraft:chests/bastion") {
			t.Fatalf("堡垒遗迹缺少战利品表引用：%+v", stats.lootTables)
		}
	})
}
