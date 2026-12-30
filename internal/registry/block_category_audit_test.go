//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package registry

import (
	"sort"
	"strings"
	"testing"
)

type blockAuditCategory string

const (
	catFluid         blockAuditCategory = "fluid"
	catPiston        blockAuditCategory = "piston"
	catPortal        blockAuditCategory = "portal"
	catTNTFire       blockAuditCategory = "tnt_fire"
	catDispenser     blockAuditCategory = "dispenser"
	catWorkbench     blockAuditCategory = "workbench"
	catContainer     blockAuditCategory = "container"
	catRedstone      blockAuditCategory = "redstone"
	catCrop          blockAuditCategory = "crop"
	catSlabStairDoor blockAuditCategory = "slab_stair_door"
	catDecorative    blockAuditCategory = "decorative"
	catStandard      blockAuditCategory = "standard"
)

func classifyRegisteredBlock(name string) blockAuditCategory {
	short := strings.TrimPrefix(name, "minecraft:")
	switch short {
	case "water", "lava", "bubble_column":
		return catFluid
	case "piston", "sticky_piston", "piston_head", "moving_piston":
		return catPiston
	case "nether_portal", "end_portal", "end_gateway", "end_portal_frame":
		return catPortal
	case "tnt", "fire", "soul_fire":
		return catTNTFire
	case "dispenser", "dropper":
		return catDispenser
	case "crafting_table", "furnace", "blast_furnace", "smoker",
		"anvil", "chipped_anvil", "damaged_anvil", "enchanting_table",
		"brewing_stand", "loom", "cartography_table", "fletching_table",
		"grindstone", "smithing_table", "stonecutter", "lectern",
		"composter", "cauldron", "water_cauldron", "lava_cauldron",
		"powder_snow_cauldron", "crafter", "beacon":
		return catWorkbench
	case "chest", "trapped_chest", "ender_chest", "barrel", "hopper",
		"decorated_pot", "chiseled_bookshelf", "jukebox":
		return catContainer
	}
	if strings.HasSuffix(short, "shulker_box") || strings.HasSuffix(short, "copper_chest") || strings.HasSuffix(short, "_shelf") {
		return catContainer
	}
	if strings.HasPrefix(short, "redstone_") ||
		strings.HasSuffix(short, "_button") ||
		strings.HasSuffix(short, "_pressure_plate") ||
		strings.HasSuffix(short, "copper_bulb") ||
		strings.HasSuffix(short, "lightning_rod") ||
		short == "repeater" || short == "comparator" || short == "lever" ||
		short == "observer" || short == "daylight_detector" || short == "target" ||
		short == "tripwire" || short == "tripwire_hook" ||
		short == "sculk_sensor" || short == "calibrated_sculk_sensor" || short == "sculk_shrieker" ||
		short == "note_block" || short == "bell" {
		return catRedstone
	}
	if short == "wheat" || short == "carrots" || short == "potatoes" || short == "beetroots" ||
		short == "nether_wart" || short == "cocoa" || short == "sweet_berry_bush" ||
		short == "torchflower_crop" || short == "pitcher_crop" || short == "pitcher_plant" ||
		short == "melon_stem" || short == "pumpkin_stem" ||
		short == "attached_melon_stem" || short == "attached_pumpkin_stem" ||
		short == "sugar_cane" || short == "cactus" || short == "farmland" ||
		short == "bamboo" || short == "bamboo_sapling" || short == "kelp" || short == "kelp_plant" ||
		short == "chorus_plant" || short == "chorus_flower" || short == "sea_pickle" ||
		strings.HasSuffix(short, "_sapling") || short == "mangrove_propagule" {
		return catCrop
	}
	if strings.HasSuffix(short, "_slab") || strings.HasSuffix(short, "_stairs") ||
		strings.HasSuffix(short, "_door") || strings.HasSuffix(short, "_trapdoor") ||
		strings.HasSuffix(short, "_fence_gate") || strings.HasSuffix(short, "_fence") ||
		strings.HasSuffix(short, "_wall") {
		return catSlabStairDoor
	}
	if strings.HasSuffix(short, "_sign") || strings.HasSuffix(short, "_banner") ||
		strings.HasSuffix(short, "_bed") || strings.HasSuffix(short, "_carpet") ||
		strings.HasSuffix(short, "_candle") || strings.HasSuffix(short, "_candle_cake") ||
		strings.HasSuffix(short, "_pane") || strings.HasSuffix(short, "_bars") ||
		strings.HasSuffix(short, "_lantern") || strings.HasSuffix(short, "_torch") ||
		strings.HasSuffix(short, "_rail") || short == "rail" ||
		strings.HasSuffix(short, "_head") || strings.HasSuffix(short, "_skull") ||
		strings.HasPrefix(short, "potted_") || strings.HasSuffix(short, "_chain") || short == "chain" ||
		strings.HasSuffix(short, "_coral") || strings.HasSuffix(short, "_coral_fan") ||
		strings.HasSuffix(short, "_coral_wall_fan") || strings.HasSuffix(short, "_amethyst_bud") ||
		short == "amethyst_cluster" || short == "pointed_dripstone" || short == "end_rod" ||
		short == "flower_pot" || short == "ladder" || short == "scaffolding" || short == "cobweb" {
		return catDecorative
	}
	return catStandard
}

// TestAll1166BlocksPerCategoryAudit 按 12 个功能类别对全部 1,166 个注册方块进行逐类差异核对，
// 验证每类方块的分类完整覆盖（12 类均非空、总数精确等于 1,166）及类别级核心不变量。
func TestAll1166BlocksPerCategoryAudit(t *testing.T) {
	const expectedTotal = 1166
	if len(BlockStateIDs) != expectedTotal {
		t.Fatalf("BlockStateIDs len = %d, want %d", len(BlockStateIDs), expectedTotal)
	}

	names := make([]string, 0, len(BlockStateIDs))
	for name := range BlockStateIDs {
		names = append(names, name)
	}
	sort.Strings(names)

	counts := make(map[blockAuditCategory]int, 12)
	for _, name := range names {
		cat := classifyRegisteredBlock(name)
		counts[cat]++
		state := BlockStateIDs[name]
		emission, _ := BlockLightAttributes(state)
		collides := BlockStateCollides(state)
		hardness, _ := BlockHardness(state)
		pr := PushReactionOf(strings.TrimPrefix(name, "minecraft:"))

		switch cat {
		case catFluid:
			if collides {
				t.Errorf("fluid %q should not have solid collision", name)
			}
			if name == "minecraft:lava" && emission != 15 {
				t.Errorf("lava light emission = %d, want 15", emission)
			}
		case catPiston:
			if (name == "minecraft:piston_head" || name == "minecraft:moving_piston") && pr != PushReactionBlock {
				t.Errorf("piston component %q push reaction = %d, want PushReactionBlock", name, pr)
			}
		case catPortal:
			if hardness != -1 {
				t.Errorf("portal %q hardness = %v, want -1 (unbreakable)", name, hardness)
			}
			if (name == "minecraft:nether_portal" || name == "minecraft:end_portal") && pr != PushReactionBlock {
				t.Errorf("portal %q push reaction = %d, want PushReactionBlock", name, pr)
			}
			if name == "minecraft:end_portal_frame" && !collides {
				t.Errorf("end_portal_frame must collide")
			}
			if name != "minecraft:end_portal_frame" && collides {
				t.Errorf("portal %q should not collide", name)
			}
		case catTNTFire:
			if (name == "minecraft:fire" || name == "minecraft:soul_fire") && (collides || emission < 10) {
				t.Errorf("fire %q collides=%v emission=%d", name, collides, emission)
			}
			if name == "minecraft:tnt" && (!collides || hardness != 0) {
				t.Errorf("tnt collides=%v hardness=%v", collides, hardness)
			}
		case catDispenser:
			if !collides || hardness <= 0 {
				t.Errorf("dispenser %q collides=%v hardness=%v", name, collides, hardness)
			}
		case catWorkbench, catContainer:
			if !collides {
				t.Errorf("%s %q must have non-empty collision box", cat, name)
			}
			if strings.HasSuffix(name, "shulker_box") && pr != PushReactionDestroy {
				t.Errorf("shulker box %q push reaction = %d, want PushReactionDestroy", name, pr)
			}
		case catSlabStairDoor:
			if !strings.HasSuffix(name, "_door") && !strings.HasSuffix(name, "_fence_gate") {
				if _, hasPair := BlockStateWaterloggedPair(state); !hasPair {
					t.Errorf("slab/stair/trapdoor/fence/wall %q missing waterlogged state pair", name)
				}
			}
		}
	}

	allCats := []blockAuditCategory{
		catFluid, catPiston, catPortal, catTNTFire, catDispenser, catWorkbench,
		catContainer, catRedstone, catCrop, catSlabStairDoor, catDecorative, catStandard,
	}
	total := 0
	for _, cat := range allCats {
		if counts[cat] == 0 {
			t.Errorf("category %q matched 0 blocks", cat)
		}
		total += counts[cat]
	}
	if total != expectedTotal {
		t.Fatalf("categorized total = %d, want %d", total, expectedTotal)
	}
	t.Logf("12-category audit passed: %v (total=%d)", counts, total)
}
