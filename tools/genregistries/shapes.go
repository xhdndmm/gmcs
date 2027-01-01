//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"go/format"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// 方块碰撞形状生成：把 reports/blocks.json 的每个方块状态映射为碰撞盒列表，
// 生成 internal/registry/block_shapes_generated.go。
//
// 形状常量来源（Minecraft 1.21.11）：
//   - SlabBlock/SnowLayerBlock/CactusBlock/CakeBlock/FarmBlock/DirtPathBlock/
//     BedBlock/BasePressurePlateBlock/ChestBlock/CampfireBlock/StonecutterBlock/
//     BrewingStandBlock/LecternBlock/LanternBlock/BellBlock/FenceBlock/WallBlock/
//     FenceGateBlock/DoorBlock/TrapDoorBlock/StairBlock 的字节码常量；
//   - 栅栏/墙“碰撞 1.5 格高、轮廓 1 格高”与 wiki 行为一致。
//
// 装饰性方块（花盆、蜡烛、漏斗、堆肥桶、铁砧、砂轮、海龟蛋、滴水石锥、
// 末地烛、灯笼、锁链、钟、重核心、重生锚、末地传送门框架、潮涌核心、
// 嗅探兽蛋、避雷针、紫水晶簇、灵魂沙等）均已按 1.21.11 原版常量精确化。
//
// 盒子单位为 1/16 格（坐标 0–16，栅栏/墙的 y 可达 24）。

// shapeBox 是 1/16 单位的碰撞盒。
type shapeBox struct{ x1, y1, z1, x2, y2, z2 uint8 }

// stateShapeData 是一个方块状态及其属性。
type stateShapeData struct {
	id    uint16
	props map[string]string
}

// blockShapeData 是一个方块的定义类型与全部状态。
type blockShapeData struct {
	defType string
	states  []stateShapeData
}

// loadBlockShapeData 解析 blocks.json 的定义类型与状态属性。
func loadBlockShapeData(path string) (map[string]blockShapeData, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var file map[string]struct {
		Definition struct {
			Type string `json:"type"`
		} `json:"definition"`
		States []struct {
			ID         uint16            `json:"id"`
			Properties map[string]string `json:"properties"`
		} `json:"states"`
	}
	if err := json.Unmarshal(content, &file); err != nil {
		return nil, err
	}
	result := make(map[string]blockShapeData, len(file))
	for name, block := range file {
		states := make([]stateShapeData, len(block.States))
		for i, state := range block.States {
			states[i] = stateShapeData{id: state.ID, props: state.Properties}
		}
		result[name] = blockShapeData{defType: block.Definition.Type, states: states}
	}
	return result, nil
}

// 方块定义类型 → 碰撞行为的分类（blocks.json 的 definition.type）。
// 未分类的类型会让生成失败，防止版本更新后形状表悄悄失准。
var (
	emptyTypes = map[string]bool{
		"minecraft:air": true, "minecraft:liquid": true,
		"minecraft:fire": true, "minecraft:soul_fire": true,
		"minecraft:light": true, "minecraft:structure_void": true,
		"minecraft:nether_portal": true, "minecraft:end_portal": true,
		"minecraft:end_gateway": true, "minecraft:bubble_column": true,
		// 火把与红石火把
		"minecraft:torch": true, "minecraft:wall_torch": true,
		"minecraft:redstone_torch": true, "minecraft:redstone_wall_torch": true,
		// 花草植物
		"minecraft:flower": true, "minecraft:tall_flower": true,
		"minecraft:double_plant": true, "minecraft:tall_grass": true,
		"minecraft:short_dry_grass": true, "minecraft:tall_dry_grass": true,
		"minecraft:dry_vegetation": true, "minecraft:flower_bed": true,
		"minecraft:leaf_litter": true, "minecraft:hanging_moss": true,
		"minecraft:hanging_roots": true, "minecraft:eyeblossom": true,
		"minecraft:mangrove_propagule": true, "minecraft:spore_blossom": true,
		"minecraft:firefly_bush": true, "minecraft:bush": true,
		"minecraft:cactus_flower": true, "minecraft:sapling": true,
		"minecraft:fungus": true, "minecraft:roots": true,
		"minecraft:nether_sprouts": true, "minecraft:bamboo_sapling": true,
		"minecraft:mushroom": true,
		"minecraft:azalea":   true,
		// 作物
		"minecraft:crop": true, "minecraft:beetroot": true,
		"minecraft:carrot": true, "minecraft:potato": true,
		"minecraft:nether_wart": true, "minecraft:torchflower_crop": true,
		"minecraft:pitcher_crop": true, "minecraft:stem": true,
		"minecraft:attached_stem": true, "minecraft:cocoa": true,
		"minecraft:bamboo_stalk": true, "minecraft:sugar_cane": true,
		// 藤蔓/水草
		"minecraft:cave_vines": true, "minecraft:cave_vines_plant": true,
		"minecraft:twisting_vines": true, "minecraft:twisting_vines_plant": true,
		"minecraft:weeping_vines": true, "minecraft:weeping_vines_plant": true,
		"minecraft:kelp": true, "minecraft:kelp_plant": true,
		"minecraft:seagrass": true, "minecraft:tall_seagrass": true,
		"minecraft:vine": true, "minecraft:glow_lichen": true,
		"minecraft:sculk_vein": true, "minecraft:multiface": true,
		// 告示牌/旗帜/头颅
		"minecraft:banner": true, "minecraft:wall_banner": true,
		"minecraft:standing_sign": true, "minecraft:wall_sign": true,
		"minecraft:ceiling_hanging_sign": true, "minecraft:wall_hanging_sign": true,
		"minecraft:skull": true, "minecraft:wall_skull": true,
		"minecraft:player_head": true, "minecraft:player_wall_head": true,
		"minecraft:piglinwallskull": true, "minecraft:wither_skull": true,
		"minecraft:wither_wall_skull": true,
		// 红石元件（非完整方块部分）
		"minecraft:rail": true, "minecraft:powered_rail": true,
		"minecraft:detector_rail": true, "minecraft:redstone_wire": true,
		"minecraft:tripwire": true, "minecraft:trip_wire_hook": true,
		"minecraft:lever": true, "minecraft:comparator": true,
		"minecraft:repeater": true,
		// 原版 noCollission()：压力板/按钮/甜浆果丛不参与碰撞。
		"minecraft:pressure_plate": true, "minecraft:weighted_pressure_plate": true,
		"minecraft:button": true, "minecraft:sweet_berry_bush": true,
		// 其它无碰撞
		"minecraft:web": true, "minecraft:powder_snow": true,
		"minecraft:scaffolding": true, "minecraft:ladder": true,
		"minecraft:moving_piston": true, "minecraft:piston_head": true,
		"minecraft:sea_pickle":        true,
		"minecraft:frogspawn":         true,
		"minecraft:dried_ghast":       true,
		"minecraft:big_dripleaf_stem": true,
		"minecraft:small_dripleaf":    true, "minecraft:chorus_plant": true,
		"minecraft:chorus_flower": true, "minecraft:shelf": true,
		"minecraft:copper_golem_statue":            true,
		"minecraft:weathering_copper_golem_statue": true,
		"minecraft:weathering_copper_grate":        true,
		"minecraft:waterlogged_transparent":        true,
		"minecraft:sculk_sensor":                   true, "minecraft:sculk_shrieker": true,
		"minecraft:sculk_catalyst": true, "minecraft:calibrated_sculk_sensor": true,
		"minecraft:wither_rose":    true,
		"minecraft:base_coral_fan": true, "minecraft:base_coral_plant": true,
		"minecraft:base_coral_wall_fan": true, "minecraft:coral_fan": true,
		"minecraft:coral_plant": true, "minecraft:coral_wall_fan": true,
	}

	fullTypes = map[string]bool{
		"minecraft:block": true, "minecraft:rotated_pillar": true,
		"minecraft:drop_experience": true, "minecraft:weathering_copper_full": true,
		"minecraft:infested": true, "minecraft:infested_rotated_pillar": true,
		"minecraft:huge_mushroom": true, "minecraft:nylium": true,
		"minecraft:sand": true, "minecraft:colored_falling": true,
		"minecraft:concrete_powder": true, "minecraft:glazed_terracotta": true,
		"minecraft:stained_glass": true, "minecraft:transparent": true,
		"minecraft:tinted_glass": true, "minecraft:half_transparent": true,
		"minecraft:ice": true, "minecraft:frosted_ice": true,
		"minecraft:sculk": true, "minecraft:magma": true, "minecraft:mud": true,
		"minecraft:mycelium": true, "minecraft:grass": true,
		"minecraft:snowy_dirt": true, "minecraft:rooted_dirt": true,
		"minecraft:netherrack": true, "minecraft:powered": true,
		"minecraft:hay": true, "minecraft:sponge": true, "minecraft:wet_sponge": true,
		"minecraft:slime": true, "minecraft:brushable": true,
		"minecraft:budding_amethyst": true, "minecraft:amethyst": true,
		"minecraft:crying_obsidian": true, "minecraft:barrier": true,
		"minecraft:barrel": true, "minecraft:beehive": true,
		"minecraft:blast_furnace": true, "minecraft:command": true,
		"minecraft:crafter": true, "minecraft:crafting_table": true,
		"minecraft:cartography_table": true, "minecraft:loom": true,
		"minecraft:smithing_table": true, "minecraft:dispenser": true,
		"minecraft:dropper": true, "minecraft:furnace": true,
		"minecraft:smoker": true, "minecraft:jukebox": true,
		"minecraft:note": true, "minecraft:target": true, "minecraft:tnt": true,
		"minecraft:pumpkin": true, "minecraft:jack_o_lantern": true,
		"minecraft:shulker_box": true, "minecraft:observer": true,
		"minecraft:spawner": true, "minecraft:vault": true,
		"minecraft:trial_spawner": true, "minecraft:structure": true,
		"minecraft:test": true, "minecraft:test_instance": true,
		"minecraft:jigsaw": true, "minecraft:redstone_lamp": true,
		"minecraft:chiseled_book_shelf": true, "minecraft:creaking_heart": true,
		"minecraft:bonemealable_feature_placer": true,
		"minecraft:weathering_copper_bulb":      true, "minecraft:copper_bulb_block": true,
		"minecraft:piston_base": true, "minecraft:mangrove_leaves": true,
		"minecraft:untinted_particle_leaves": true,
		"minecraft:tinted_particle_leaves":   true, "minecraft:coral": true,
		"minecraft:redstone_ore": true, "minecraft:beacon": true,
	}
)

// stateShape 计算单个方块状态的碰撞盒（1/16 单位）。
func stateShape(defType, name string, props map[string]string) ([]shapeBox, error) {
	// 特殊形状优先按定义类型分派。
	switch defType {
	case "minecraft:slab", "minecraft:weathering_copper_slab":
		return slabBoxes(props), nil
	case "minecraft:stair", "minecraft:weathering_copper_stair":
		return stairBoxes(props), nil
	case "minecraft:fence":
		return fenceBoxes(props), nil
	case "minecraft:wall":
		return wallBoxes(props), nil
	case "minecraft:fence_gate":
		return gateBoxes(props), nil
	case "minecraft:door", "minecraft:weathering_copper_door":
		return doorBoxes(props), nil
	case "minecraft:trapdoor", "minecraft:weathering_copper_trap_door":
		return trapdoorBoxes(props), nil
	case "minecraft:snow_layer":
		// 原版 SnowLayerBlock.getCollisionShape：SHAPE_BY_LAYER[layers-1]，
		// layers=1 无碰撞，layers=2..8 高度为 2*(layers-1)/16。
		layers := atoi(props["layers"])
		if layers < 1 || layers > 8 {
			return nil, fmt.Errorf("雪层 %s 的 layers=%d 超出 1..8", name, layers)
		}
		if layers == 1 {
			return nil, nil
		}
		return []shapeBox{{0, 0, 0, 16, uint8(2 * (layers - 1)), 16}}, nil
	case "minecraft:cake":
		return cakeBoxes(atoi(props["bites"])), nil
	case "minecraft:candle_cake":
		return cakeBoxes(0), nil
	case "minecraft:cactus":
		return []shapeBox{{1, 0, 1, 15, 15, 15}}, nil
	case "minecraft:farm", "minecraft:dirt_path":
		return []shapeBox{{0, 0, 0, 16, 15, 16}}, nil
	case "minecraft:carpet", "minecraft:wool_carpet", "minecraft:mossy_carpet":
		return []shapeBox{{0, 0, 0, 16, 1, 16}}, nil
	case "minecraft:bed":
		return bedBoxes(props), nil
	case "minecraft:chest", "minecraft:trapped_chest", "minecraft:ender_chest",
		"minecraft:copper_chest", "minecraft:weathering_copper_chest":
		return []shapeBox{{1, 0, 1, 15, 14, 15}}, nil
	case "minecraft:iron_bars", "minecraft:stained_glass_pane", "minecraft:weathering_copper_bar":
		return paneBoxes(props), nil
	case "minecraft:campfire":
		return []shapeBox{{0, 0, 0, 16, 7, 16}}, nil
	case "minecraft:stonecutter":
		return []shapeBox{{0, 0, 0, 16, 9, 16}}, nil
	case "minecraft:brewing_stand":
		return []shapeBox{{1, 0, 1, 15, 2, 15}, {7, 2, 7, 9, 14, 9}}, nil
	case "minecraft:lectern":
		return []shapeBox{{0, 0, 0, 16, 2, 16}, {4, 2, 4, 12, 14, 12}}, nil
	case "minecraft:lantern", "minecraft:weathering_lantern":
		if props["hanging"] == "true" {
			return []shapeBox{{5, 1, 5, 11, 8, 11}, {6, 8, 6, 10, 10, 10}}, nil
		}
		return []shapeBox{{5, 0, 5, 11, 7, 11}, {6, 7, 6, 10, 9, 10}}, nil
	case "minecraft:bell":
		return bellBoxes(props), nil
	case "minecraft:cauldron", "minecraft:lava_cauldron", "minecraft:layered_cauldron":
		// 原版 AbstractCauldronBlock/BaseCauldronBlock 的碰撞外框：底 4 + 四壁 2 厚。
		return []shapeBox{
			{0, 0, 0, 16, 4, 16},
			{0, 4, 0, 16, 16, 2}, {0, 4, 14, 16, 16, 16},
			{0, 4, 2, 2, 16, 14}, {14, 4, 2, 16, 16, 14},
		}, nil
	case "minecraft:composter":
		// 原版 ComposterBlock.getCollisionShape 固定返回 SHAPES[0]：
		// 整块减去内腔 box(2,2,2,14,16,14)。
		return []shapeBox{
			{0, 0, 0, 16, 2, 16},
			{0, 2, 0, 2, 16, 16}, {14, 2, 0, 16, 16, 16},
			{2, 2, 0, 14, 16, 2}, {2, 2, 14, 14, 16, 16},
		}, nil
	case "minecraft:hopper":
		return hopperBoxes(props), nil
	case "minecraft:enchantment_table":
		return []shapeBox{{0, 0, 0, 16, 12, 16}}, nil
	case "minecraft:grindstone":
		return grindstoneBoxes(props), nil
	case "minecraft:daylight_detector":
		return []shapeBox{{0, 0, 0, 16, 6, 16}}, nil
	case "minecraft:soul_sand":
		return []shapeBox{{0, 0, 0, 16, 14, 16}}, nil
	case "minecraft:honey", "minecraft:mangrove_roots":
		return []shapeBox{{0, 0, 0, 16, 15, 16}}, nil
	case "minecraft:chain", "minecraft:weathering_copper_chain":
		return chainBoxes(props), nil
	case "minecraft:decorated_pot":
		return []shapeBox{{1, 0, 1, 15, 16, 15}}, nil
	case "minecraft:heavy_core":
		return []shapeBox{{4, 0, 4, 12, 8, 12}}, nil
	case "minecraft:conduit":
		return []shapeBox{{5, 5, 5, 11, 11, 11}}, nil
	case "minecraft:sniffer_egg":
		return []shapeBox{{1, 0, 2, 15, 16, 14}}, nil
	case "minecraft:dragon_egg":
		return []shapeBox{{1, 0, 1, 15, 16, 15}}, nil
	case "minecraft:respawn_anchor":
		return []shapeBox{{0, 0, 0, 16, 16, 16}}, nil
	case "minecraft:end_portal_frame":
		if props["eye"] == "true" {
			return []shapeBox{{0, 0, 0, 16, 13, 16}, {4, 13, 4, 12, 16, 12}}, nil
		}
		return []shapeBox{{0, 0, 0, 16, 13, 16}}, nil
	case "minecraft:amethyst_cluster":
		return amethystClusterBoxes(name, props), nil
	case "minecraft:candle":
		return candleBoxes(atoi(props["candles"])), nil
	case "minecraft:anvil":
		return anvilBoxes(props), nil
	case "minecraft:flower_pot":
		// 原版 FlowerPotBlock.SHAPE = box(5,0,5,11,6,11)；盆栽植物方块
		// 使用同一 defType/碰撞盒。
		return []shapeBox{{5, 0, 5, 11, 6, 11}}, nil
	case "minecraft:turtle_egg":
		if atoi(props["eggs"]) > 1 {
			return []shapeBox{{1, 0, 1, 15, 7, 15}}, nil
		}
		return []shapeBox{{3, 0, 3, 12, 7, 12}}, nil
	case "minecraft:pointed_dripstone":
		return pointedDripstoneBoxes(props), nil
	case "minecraft:big_dripleaf":
		// 原版 BigDripleafBlock.getCollisionShape：none/unstable 高 15/16，
		// partial 高 13/16，full 无碰撞（SHAPE_LEAF）。
		switch props["tilt"] {
		case "full":
			return nil, nil
		case "partial":
			return []shapeBox{{0, 11, 0, 16, 13, 16}}, nil
		default:
			return []shapeBox{{0, 11, 0, 16, 15, 16}}, nil
		}
	case "minecraft:end_rod", "minecraft:lightning_rod", "minecraft:weathering_lightning_rod":
		// 原版 RodBlock：竖直 4×16×4，水平截面对应轴 16×4×4。
		switch props["facing"] {
		case "north", "south":
			return []shapeBox{{6, 6, 0, 10, 10, 16}}, nil
		case "east", "west":
			return []shapeBox{{0, 6, 6, 16, 10, 10}}, nil
		default:
			return []shapeBox{{6, 0, 6, 10, 16, 10}}, nil
		}
	case "minecraft:waterlily":
		return []shapeBox{{1, 0, 1, 15, 1, 15}}, nil
	}
	if emptyTypes[defType] {
		return nil, nil
	}
	if fullTypes[defType] {
		return []shapeBox{{0, 0, 0, 16, 16, 16}}, nil
	}
	return nil, fmt.Errorf("方块 %s 的定义类型 %s 未分类", name, defType)
}

func atoi(s string) int {
	n, _ := strconv.Atoi(s)
	return n
}

// rotateY 把盒子绕方块中心顺时针（俯视）旋转 90°×times。
func rotateY(b shapeBox, times int) shapeBox {
	for i := 0; i < times%4; i++ {
		b = shapeBox{16 - b.z2, b.y1, b.x1, 16 - b.z1, b.y2, b.x2}
	}
	return b
}

// mirrorY 把盒子沿 y=8 平面翻转（楼梯顶半）。
func mirrorY(b shapeBox) shapeBox {
	return shapeBox{b.x1, 16 - b.y2, b.z1, b.x2, 16 - b.y1, b.z2}
}

// dirRot 返回水平朝向相对 north 的顺时针旋转次数（north=0、east=1、south=2、west=3）。
func dirRot(facing string) int {
	switch facing {
	case "east":
		return 1
	case "south":
		return 2
	case "west":
		return 3
	}
	return 0
}

func slabBoxes(props map[string]string) []shapeBox {
	switch props["type"] {
	case "top":
		return []shapeBox{{0, 8, 0, 16, 16, 16}}
	case "double":
		return []shapeBox{{0, 0, 0, 16, 16, 16}}
	default: // bottom
		return []shapeBox{{0, 0, 0, 16, 8, 16}}
	}
}

var r1009Cardinals = [4]string{"north", "east", "south", "west"}

// stairBoxes 计算楼梯碰撞盒（朝向 = 上行方向；角落朝向为约定，见 docs/TODO.md）。
func stairBoxes(props map[string]string) []shapeBox {
	rot := dirRot(props["facing"])
	isTop := props["half"] == "top"
	boxes := make([]shapeBox, 1, 3)
	if isTop {
		boxes[0] = mirrorY(shapeBox{0, 0, 0, 16, 8, 16})
	} else {
		boxes[0] = shapeBox{0, 0, 0, 16, 8, 16}
	}
	// 顶部台阶（以 facing=north 为基准，沿 -z 上行）。
	appendTop := func(t shapeBox) {
		t = rotateY(t, rot)
		if isTop {
			t = mirrorY(t)
		}
		boxes = append(boxes, t)
	}
	switch props["shape"] {
	case "outer_left":
		appendTop(shapeBox{0, 8, 0, 8, 16, 8})
	case "outer_right":
		appendTop(shapeBox{8, 8, 0, 16, 16, 8})
	case "inner_left":
		appendTop(shapeBox{0, 8, 0, 16, 16, 8})
		appendTop(shapeBox{0, 8, 0, 8, 16, 16})
	case "inner_right":
		appendTop(shapeBox{0, 8, 0, 16, 16, 8})
		appendTop(shapeBox{8, 8, 0, 16, 16, 16})
	default: // straight
		appendTop(shapeBox{0, 8, 0, 16, 16, 8})
	}
	return boxes
}

// fenceBoxes 计算栅栏碰撞盒（柱 4×24×4 + 连接臂 4 厚 24 高）。
func fenceBoxes(props map[string]string) []shapeBox {
	boxes := make([]shapeBox, 1, 5)
	boxes[0] = shapeBox{6, 0, 6, 10, 24, 10}
	arm := shapeBox{6, 0, 0, 10, 24, 8} // north
	for i, side := range r1009Cardinals {
		if props[side] == "true" {
			boxes = append(boxes, rotateY(arm, i))
		}
	}
	return boxes
}

// wallBoxes 计算墙碰撞盒（柱 8×24×8 + 连接臂 6 厚 24 高；low/tall 高度相同）。
func wallBoxes(props map[string]string) []shapeBox {
	boxes := make([]shapeBox, 0, 5)
	if props["up"] != "false" {
		boxes = append(boxes, shapeBox{4, 0, 4, 12, 24, 12})
	}
	arm := shapeBox{5, 0, 0, 11, 24, 11} // north
	for i, side := range r1009Cardinals {
		if props[side] != "none" {
			boxes = append(boxes, rotateY(arm, i))
		}
	}
	return boxes
}

// gateBoxes 计算栅栏门碰撞盒（关闭时 4 厚 24 高，打开时无碰撞）。
func gateBoxes(props map[string]string) []shapeBox {
	if props["open"] == "true" {
		return nil
	}
	if props["facing"] == "east" || props["facing"] == "west" {
		return []shapeBox{{6, 0, 0, 10, 24, 16}}
	}
	return []shapeBox{{0, 0, 6, 16, 24, 10}}
}

// panelAt 返回贴在 facing 边的 3/16 厚门板/活板门竖面板板。
func panelAt(facing string) shapeBox {
	switch facing {
	case "south":
		return shapeBox{0, 0, 13, 16, 16, 16}
	case "west":
		return shapeBox{0, 0, 0, 3, 16, 16}
	case "east":
		return shapeBox{13, 0, 0, 16, 16, 16}
	default: // north
		return shapeBox{0, 0, 0, 16, 16, 3}
	}
}

// rotateFacing 把朝向旋转一次（dir=1 顺时针、-1 逆时针，俯视）。
func rotateFacing(facing string, dir int) string {
	var i int
	switch facing {
	case "north":
		i = 0
	case "east":
		i = 1
	case "south":
		i = 2
	case "west":
		i = 3
	default:
		return facing
	}
	return r1009Cardinals[(i+dir+4)%4]
}

// oppositeFacing 返回水平朝向的反方向。
func oppositeFacing(facing string) string {
	return rotateFacing(facing, 2)
}

// doorBoxes 计算门碰撞盒（对照 1.21.11 DoorBlock.getShape：
// SHAPES = Shapes.rotateHorizontal(boxZ(16,13,16))，即每个朝向的门板都贴在
// 该朝向的反方向边缘）。
//   - 关闭：SHAPES[facing] = 贴在 opposite(facing) 边的 3/16 厚门板；
//   - 打开：hinge=left 取 SHAPES[clockwise(facing)]、hinge=right 取
//     SHAPES[counterClockwise(facing)]，等价于门板贴在与旋转后朝向相反的边。
//
// 四个朝向的坐标（关闭）：facing=east → [0,0,0,3,16,16]、west →
// [13,0,0,16,16,16]、south → [0,0,0,16,16,3]、north → [0,0,13,16,16,16]。
func doorBoxes(props map[string]string) []shapeBox {
	facing := props["facing"]
	if props["open"] == "true" {
		if props["hinge"] == "left" {
			facing = rotateFacing(facing, -1)
		} else {
			facing = rotateFacing(facing, 1)
		}
		return []shapeBox{panelAt(facing)}
	}
	return []shapeBox{panelAt(oppositeFacing(facing))}
}

// trapdoorBoxes 计算活板门碰撞盒：关闭时为水平板（贴上/下边），
// 打开时为贴在 opposite(facing) 边的竖面板（1.21.11 TrapDoorBlock.getShape：
// open 时取 SHAPES[facing]，SHAPES 由 rotateAll(boxZ(16,13,16)) 生成，
// 因此门板同样贴在 facing 的反方向边缘）。
func trapdoorBoxes(props map[string]string) []shapeBox {
	if props["open"] == "true" {
		return []shapeBox{panelAt(oppositeFacing(props["facing"]))}
	}
	if props["half"] == "top" {
		return []shapeBox{{0, 13, 0, 16, 16, 16}}
	}
	return []shapeBox{{0, 0, 0, 16, 3, 16}}
}

func cakeBoxes(bites int) []shapeBox {
	x1 := uint8(1 + 2*bites)
	return []shapeBox{{x1, 0, 1, 15, 8, 15}}
}

// bedBoxes 计算床碰撞盒：床垫 3–9 高 + 两条对角腿（朝向旋转）。
func bedBoxes(props map[string]string) []shapeBox {
	rot := dirRot(props["facing"])
	return []shapeBox{
		{0, 3, 0, 16, 9, 16},
		rotateY(shapeBox{0, 0, 0, 3, 3, 3}, rot),
		rotateY(shapeBox{13, 0, 0, 16, 3, 3}, rot),
	}
}

// paneBoxes 计算玻璃板/铁栏杆碰撞盒（柱 2×16×2 + 连接臂 2 厚）。
func paneBoxes(props map[string]string) []shapeBox {
	boxes := make([]shapeBox, 1, 5)
	boxes[0] = shapeBox{7, 0, 7, 9, 16, 9}
	arm := shapeBox{7, 0, 0, 9, 16, 8} // north
	for i, side := range r1009Cardinals {
		if props[side] == "true" {
			boxes = append(boxes, rotateY(arm, i))
		}
	}
	return boxes
}

// hopperBoxes 计算漏斗碰撞盒，对照 1.21.4 HopperBlock：
// BASE = (FUNNEL ∪ TOP) \ INSIDE，再按 facing 接上漏斗嘴。
func hopperBoxes(props map[string]string) []shapeBox {
	boxes := []shapeBox{
		{0, 10, 0, 16, 11, 16}, // TOP 在 INSIDE(y=11) 下方的薄层
		{0, 11, 0, 2, 16, 16}, {14, 11, 0, 16, 16, 16},
		{2, 11, 0, 14, 16, 2}, {2, 11, 14, 14, 16, 16},
		{4, 4, 4, 12, 10, 12}, // FUNNEL
	}
	switch props["facing"] {
	case "north":
		boxes = append(boxes, shapeBox{6, 4, 0, 10, 8, 4})
	case "south":
		boxes = append(boxes, shapeBox{6, 4, 12, 10, 8, 16})
	case "west":
		boxes = append(boxes, shapeBox{0, 4, 6, 4, 8, 10})
	case "east":
		boxes = append(boxes, shapeBox{12, 4, 6, 16, 8, 10})
	default: // down
		boxes = append(boxes, shapeBox{6, 0, 6, 10, 4, 10})
	}
	return boxes
}

// candleBoxes 计算蜡烛碰撞盒，对照 1.21.4 CandleBlock 的 CANDLES 四档常量。
func candleBoxes(candles int) []shapeBox {
	switch candles {
	case 2:
		return []shapeBox{{5, 0, 6, 11, 6, 9}}
	case 3:
		return []shapeBox{{5, 0, 6, 10, 6, 11}}
	case 4:
		return []shapeBox{{5, 0, 5, 11, 6, 10}}
	default:
		return []shapeBox{{7, 0, 7, 9, 6, 9}}
	}
}

// anvilBoxes 计算铁砧碰撞盒，对照 1.21.4 AnvilBlock：
// 只有 X/Z 两轴形状，facing=east/west 用 X 轴，其余用 Z 轴。
func anvilBoxes(props map[string]string) []shapeBox {
	base := shapeBox{2, 0, 2, 14, 4, 14}
	if props["facing"] == "east" || props["facing"] == "west" {
		return []shapeBox{
			base,
			{3, 4, 4, 13, 5, 12}, {4, 5, 6, 12, 10, 10},
			{0, 10, 3, 16, 16, 13},
		}
	}
	return []shapeBox{
		base,
		{4, 4, 3, 12, 5, 13}, {6, 5, 4, 10, 10, 12},
		{3, 10, 0, 13, 16, 16},
	}
}

// grindstoneBoxes 计算砂轮碰撞盒，对照 1.21.4 GrindstoneBlock 的
// FLOOR/WALL/CEILING 及 FACING 组合常量。
func grindstoneBoxes(props map[string]string) []shapeBox {
	face, facing := props["face"], props["facing"]
	ns := facing == "north" || facing == "south"
	if face == "floor" || face == "" {
		if ns {
			return []shapeBox{
				{2, 0, 6, 4, 7, 10}, {2, 7, 5, 4, 13, 11},
				{12, 0, 6, 14, 7, 10}, {12, 7, 5, 14, 13, 11},
				{4, 4, 2, 12, 16, 14},
			}
		}
		return []shapeBox{
			{6, 0, 2, 10, 7, 4}, {5, 7, 2, 11, 13, 4},
			{6, 0, 12, 10, 7, 14}, {5, 7, 12, 11, 13, 14},
			{2, 4, 4, 14, 16, 12},
		}
	}
	if face == "ceiling" {
		if ns {
			return []shapeBox{
				{2, 9, 6, 4, 16, 10}, {2, 3, 5, 4, 9, 11},
				{12, 9, 6, 14, 16, 10}, {12, 3, 5, 14, 9, 11},
				{4, 0, 2, 12, 12, 14},
			}
		}
		return []shapeBox{
			{6, 9, 2, 10, 16, 4}, {5, 3, 2, 11, 9, 4},
			{6, 9, 12, 10, 16, 14}, {5, 3, 12, 11, 9, 14},
			{2, 0, 4, 14, 12, 12},
		}
	}
	switch facing {
	case "north":
		return []shapeBox{
			{2, 6, 7, 4, 10, 16}, {2, 5, 3, 4, 11, 9},
			{12, 6, 7, 14, 10, 16}, {12, 5, 3, 14, 11, 9},
			{4, 2, 0, 12, 14, 12},
		}
	case "south":
		return []shapeBox{
			{2, 6, 0, 4, 10, 7}, {2, 5, 7, 4, 11, 13},
			{12, 6, 0, 14, 10, 7}, {12, 5, 7, 14, 11, 13},
			{4, 2, 4, 12, 14, 16},
		}
	case "east":
		return []shapeBox{
			{0, 6, 2, 9, 10, 4}, {7, 5, 2, 13, 11, 4},
			{0, 6, 12, 9, 10, 14}, {7, 5, 12, 13, 11, 14},
			{4, 2, 4, 16, 14, 12},
		}
	default: // west
		return []shapeBox{
			{7, 6, 2, 16, 10, 4}, {3, 5, 2, 9, 11, 4},
			{7, 6, 12, 16, 10, 14}, {3, 5, 12, 9, 11, 14},
			{0, 2, 4, 12, 14, 12},
		}
	}
}

// pointedDripstoneBoxes 计算滴水石簇碰撞盒，对照 1.21.4
// PointedDripstoneBlock 的 thickness/vertical_direction 常量。
func pointedDripstoneBoxes(props map[string]string) []shapeBox {
	switch props["thickness"] {
	case "tip_merge":
		return []shapeBox{{5, 0, 5, 11, 16, 11}}
	case "frustum":
		return []shapeBox{{4, 0, 4, 12, 16, 12}}
	case "middle":
		return []shapeBox{{3, 0, 3, 13, 16, 13}}
	case "base":
		return []shapeBox{{2, 0, 2, 14, 16, 14}}
	default: // tip
		if props["vertical_direction"] == "down" {
			return []shapeBox{{5, 5, 5, 11, 16, 11}}
		}
		return []shapeBox{{5, 0, 5, 11, 11, 11}}
	}
}

// writeBlockShapes 生成 block_shapes_generated.go。
func writeBlockShapes(outDir, version string, blocks map[string]blockShapeData) error {
	names := make([]string, 0, len(blocks))
	for name := range blocks {
		names = append(names, name)
	}
	slices.Sort(names)

	maxState := 0
	for _, block := range blocks {
		for _, state := range block.states {
			if int(state.id) > maxState {
				maxState = int(state.id)
			}
		}
	}

	// 形状去重：key 为盒列表的序列化。
	type span struct{ start, count int }
	shapeIDs := make(map[string]uint16, 256)
	shapeIDs[""] = 0
	spans := make([]span, 1, 256)
	boxes := make([]shapeBox, 0, 512)
	stateShapes := make([]uint16, maxState+1)
	unknown := map[string]string{}
	var keyStack [192]byte

	for _, name := range names {
		block := blocks[name]
		for _, state := range block.states {
			shape, err := stateShape(block.defType, name, state.props)
			if err != nil {
				if strings.Contains(err.Error(), "未分类") {
					unknown[block.defType] = name
					continue
				}
				return err
			}
			key := appendShapeKey(keyStack[:0], shape)
			id, ok := shapeIDs[string(key)]
			if !ok {
				id = uint16(len(spans))
				shapeIDs[string(key)] = id
				spans = append(spans, span{len(boxes), len(shape)})
				boxes = append(boxes, shape...)
			}
			stateShapes[state.id] = id
		}
	}
	if len(unknown) > 0 {
		types := make([]string, 0, len(unknown))
		for defType := range unknown {
			types = append(types, defType+"（例："+unknown[defType]+"）")
		}
		slices.Sort(types)
		return fmt.Errorf("以下定义类型未分类：%s", strings.Join(types, "、"))
	}

	var buf bytes.Buffer
	buf.Grow(len(boxes)*24 + len(spans)*12 + len(stateShapes)*5 + 1024)
	buf.WriteString(licenseHeader)
	buf.WriteString("// Code generated by tools/genregistries from Minecraft ")
	buf.WriteString(version)
	buf.WriteString(" reports/blocks.json; DO NOT EDIT.\n")
	buf.WriteString("//\n")
	buf.WriteString("// 方块状态 → 碰撞盒表（1/16 单位；坐标 0–16，栅栏/墙 y 可达 24）。\n")
	buf.WriteString("// 形状常量取自原版方块类字节码（见 tools/genregistries/shapes.go 注释）；\n")
	buf.WriteString("// 常见装饰性方块已按原版常量精确化（见 block_shapes_exact.go）。\n\n")
	buf.WriteString("package registry\n\n")

	buf.WriteString("// ShapeBox 是 1/16 单位的碰撞盒。\ntype ShapeBox struct {\n\tX1, Y1, Z1, X2, Y2, Z2 uint8\n}\n\n")
	buf.WriteString("// blockShapeBoxes 扁平保存全部形状的碰撞盒。\nvar blockShapeBoxes = []ShapeBox{\n")
	for _, box := range boxes {
		buf.WriteString("\t{")
		r1009BufWriteUint16(&buf, uint16(box.x1))
		buf.WriteString(", ")
		r1009BufWriteUint16(&buf, uint16(box.y1))
		buf.WriteString(", ")
		r1009BufWriteUint16(&buf, uint16(box.z1))
		buf.WriteString(", ")
		r1009BufWriteUint16(&buf, uint16(box.x2))
		buf.WriteString(", ")
		r1009BufWriteUint16(&buf, uint16(box.y2))
		buf.WriteString(", ")
		r1009BufWriteUint16(&buf, uint16(box.z2))
		buf.WriteString("},\n")
	}
	buf.WriteString("}\n\n")

	buf.WriteString("// blockShapeSpans[i] 是形状 i 在 blockShapeBoxes 中的 [start, end)。\nvar blockShapeSpans = [][2]uint16{\n")
	for _, s := range spans {
		buf.WriteString("\t{")
		r1009BufWriteInt64(&buf, int64(s.start))
		buf.WriteString(", ")
		r1009BufWriteInt64(&buf, int64(s.start+s.count))
		buf.WriteString("},\n")
	}
	buf.WriteString("}\n\n")

	buf.WriteString("// blockStateShapes 是方块状态 ID → 形状 ID（0 = 无碰撞）。\nvar blockStateShapes = [...]uint16{\n")
	for i := 0; i < len(stateShapes); i += 16 {
		end := i + 16
		if end > len(stateShapes) {
			end = len(stateShapes)
		}
		buf.WriteByte('\t')
		for j := i; j < end; j++ {
			if j > i {
				buf.WriteString(", ")
			}
			r1009BufWriteUint16(&buf, stateShapes[j])
		}
		buf.WriteString(",\n")
	}
	buf.WriteString("}\n\n")

	buf.WriteString(`// BlockStateShape 返回方块状态的碰撞盒（1/16 单位）；无碰撞时返回空切片。
// 返回的切片引用全局表，调用方不得修改。
func BlockStateShape(state uint16) []ShapeBox {
	if int(state) >= len(blockStateShapes) {
		return nil
	}
	id := blockStateShapes[state]
	span := blockShapeSpans[id]
	return blockShapeBoxes[span[0]:span[1]]
}

// BlockStateCollides 报告方块状态是否有碰撞形状。
func BlockStateCollides(state uint16) bool {
	return int(state) < len(blockStateShapes) && blockStateShapes[state] != 0
}
`)

	formatted, err := format.Source(buf.Bytes())
	if err != nil {
		return fmt.Errorf("格式化生成代码: %w", err)
	}
	return os.WriteFile(filepath.Join(outDir, "block_shapes_generated.go"), formatted, 0o644)
}

// shapeKey 把盒列表序列化为去重键。
func shapeKey(shape []shapeBox) string {
	if len(shape) == 0 {
		return ""
	}
	var stack [192]byte
	return string(appendShapeKey(stack[:0], shape))
}

func appendUint8Dec(dst []byte, v uint8) []byte {
	if v >= 100 {
		q := v / 100
		r := v - q*100
		return append(dst, '0'+q, '0'+r/10, '0'+r%10)
	}
	if v >= 10 {
		return append(dst, '0'+v/10, '0'+v%10)
	}
	return append(dst, '0'+v)
}

func appendShapeKey(key []byte, shape []shapeBox) []byte {
	for _, box := range shape {
		key = appendUint8Dec(key, box.x1)
		key = append(key, ',')
		key = appendUint8Dec(key, box.y1)
		key = append(key, ',')
		key = appendUint8Dec(key, box.z1)
		key = append(key, ',')
		key = appendUint8Dec(key, box.x2)
		key = append(key, ',')
		key = appendUint8Dec(key, box.y2)
		key = append(key, ',')
		key = appendUint8Dec(key, box.z2)
		key = append(key, ';')
	}
	return key
}

// chainBoxes 计算锁链三轴碰撞盒（原版 ChainBlock 按 axis 取 3×16×3，1/16 整数网格取 6..10）。
func chainBoxes(props map[string]string) []shapeBox {
	switch props["axis"] {
	case "x":
		return []shapeBox{{0, 6, 6, 16, 10, 10}}
	case "z":
		return []shapeBox{{6, 6, 0, 10, 10, 16}}
	default:
		return []shapeBox{{6, 0, 6, 10, 16, 10}}
	}
}

// bellBoxes 计算钟按 attachment × facing 的碰撞盒（原版 BellBlock）。
func bellBoxes(props map[string]string) []shapeBox {
	facing := props["facing"]
	switch props["attachment"] {
	case "floor":
		if facing == "north" || facing == "south" {
			return []shapeBox{{0, 0, 4, 16, 16, 12}}
		}
		return []shapeBox{{4, 0, 0, 12, 16, 16}}
	case "ceiling":
		return []shapeBox{{4, 4, 4, 12, 6, 12}, {5, 6, 5, 11, 13, 11}, {7, 13, 7, 9, 16, 9}}
	case "single_wall":
		body := []shapeBox{{4, 4, 4, 12, 6, 12}, {5, 6, 5, 11, 13, 11}}
		switch facing {
		case "north":
			return append(body, shapeBox{7, 13, 0, 9, 15, 13})
		case "south":
			return append(body, shapeBox{7, 13, 3, 9, 15, 16})
		case "east":
			return append(body, shapeBox{3, 13, 7, 16, 15, 9})
		default: // west
			return append(body, shapeBox{0, 13, 7, 13, 15, 9})
		}
	case "double_wall":
		body := []shapeBox{{4, 4, 4, 12, 6, 12}, {5, 6, 5, 11, 13, 11}}
		if facing == "north" || facing == "south" {
			return append(body, shapeBox{7, 13, 0, 9, 15, 16})
		}
		return append(body, shapeBox{0, 13, 7, 16, 15, 9})
	default:
		return []shapeBox{{4, 4, 4, 12, 6, 12}, {5, 6, 5, 11, 13, 11}}
	}
}

// amethystClusterBoxes 计算紫水晶簇与三档芽按 facing 的碰撞盒（原版 AmethystClusterBlock）。
func amethystClusterBoxes(name string, props map[string]string) []shapeBox {
	var h, off uint8 = 7, 3
	switch name {
	case "minecraft:large_amethyst_bud":
		h, off = 5, 3
	case "minecraft:medium_amethyst_bud":
		h, off = 4, 3
	case "minecraft:small_amethyst_bud":
		h, off = 3, 4
	}
	hi := 16 - off
	switch props["facing"] {
	case "down":
		return []shapeBox{{off, 16 - h, off, hi, 16, hi}}
	case "north":
		return []shapeBox{{off, off, 16 - h, hi, hi, 16}}
	case "south":
		return []shapeBox{{off, off, 0, hi, hi, h}}
	case "east":
		return []shapeBox{{0, off, off, h, hi, hi}}
	case "west":
		return []shapeBox{{16 - h, off, off, 16, hi, hi}}
	default: // up
		return []shapeBox{{off, 0, off, hi, h, hi}}
	}
}
