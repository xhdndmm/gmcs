//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"log/slog"
	"strings"
	"sync"

	"gmcs/internal/item"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 方块破坏掉落表。
//
// 掉落语义对照 1.21.11 服务端的方块战利品表（data/minecraft/loot_table/blocks）：
//   - 默认掉落与方块同名的物品（若物品注册表中存在）；
//   - 精准采集：玻璃/冰/树叶/草方块/石头/矿石/西瓜/黏土/雪块等掉落方块本身；
//     刷怪笼/试炼刷怪笼/宝库/霜冰/紫水晶母岩/强化深板岩无论附魔如何都不掉落；
//   - 时运：矿石按 ore_drops（随机倍数）、红石/西瓜按 uniform_bonus_count、
//     砂砾的燧石概率按 table_bonus、树叶的树苗/木棍概率按 table_bonus；
//   - 雪层（minecraft:snow，layers 1–8）无精准采集时每层掉 1 个雪球（时运不影响）；
//     雪块固定 4 个雪球；
//   - 剪刀采集树叶掉落树叶本身；
//   - 作物按方块状态 age 判定成熟度（小麦/甜菜根/胡萝卜/马铃薯/下界疣），
//     时运按原版 apply_bonus（binomial_with_bonus_count / uniform_bonus_count）；
//   - 少数与原版一致的“不同名”特例见 blockDropOverrides；
//   - 无工具要求：挖掘系统已按“正确工具”门控掉落（miningHasCorrectToolForDrops）；
//   - 紫水晶簇无精准采集时掉 2–4 个紫水晶碎片（时运按 ore_drops），
//     紫水晶芽无精准采集时无掉落。
//
// 已覆盖常见特殊表（作物/树叶/矿石/海泡菜等）；甘蔗与竹子按官方默认表
// 掉落自身。生物头颅已覆盖凋灵骷髅常规头与充能苦力怕头颅；末影龙/玩家
// 等非普通生物战利品仍未覆盖。

// blockDropSpec 是一条掉落规则（Item 为空表示无掉落）。
type blockDropSpec struct {
	Item  string
	Count int32
}

// blockDropOverrides 是“掉落物与方块不同名”的特例表（按原版无工具默认掉落）。
var blockDropOverrides = map[string]blockDropSpec{
	"minecraft:stone":              {Item: "minecraft:cobblestone", Count: 1},
	"minecraft:grass_block":        {Item: "minecraft:dirt", Count: 1},
	"minecraft:dirt_path":          {Item: "minecraft:dirt", Count: 1},
	"minecraft:farmland":           {Item: "minecraft:dirt", Count: 1},
	"minecraft:clay":               {Item: "minecraft:clay_ball", Count: 4},
	"minecraft:coal_ore":           {Item: "minecraft:coal", Count: 1},
	"minecraft:deepslate_coal_ore": {Item: "minecraft:coal", Count: 1},
	"minecraft:iron_ore":           {Item: "minecraft:raw_iron", Count: 1},
	"minecraft:deepslate_iron_ore": {Item: "minecraft:raw_iron", Count: 1},
	"minecraft:copper_ore":         {Item: "minecraft:raw_copper", Count: 1},
	"minecraft:deepslate_copper_ore": {
		Item:  "minecraft:raw_copper",
		Count: 1,
	},
	"minecraft:gold_ore":           {Item: "minecraft:raw_gold", Count: 1},
	"minecraft:deepslate_gold_ore": {Item: "minecraft:raw_gold", Count: 1},
	"minecraft:diamond_ore":        {Item: "minecraft:diamond", Count: 1},
	"minecraft:deepslate_diamond_ore": {
		Item:  "minecraft:diamond",
		Count: 1,
	},
	"minecraft:emerald_ore":           {Item: "minecraft:emerald", Count: 1},
	"minecraft:deepslate_emerald_ore": {Item: "minecraft:emerald", Count: 1},
	"minecraft:lapis_ore":             {Item: "minecraft:lapis_lazuli", Count: 1},
	"minecraft:deepslate_lapis_ore":   {Item: "minecraft:lapis_lazuli", Count: 1},
	"minecraft:redstone_ore":          {Item: "minecraft:redstone", Count: 1},
	"minecraft:deepslate_redstone_ore": {
		Item:  "minecraft:redstone",
		Count: 1,
	},
	"minecraft:nether_quartz_ore": {Item: "minecraft:quartz", Count: 1},
}

// oreDropKind 标识使用 ore_drops 公式的矿石掉落物种类。
const (
	oreDropCoal = iota
	oreDropRawIron
	oreDropRawCopper
	oreDropRawGold
	oreDropDiamond
	oreDropEmerald
	oreDropQuartz
	oreDropKinds
)

const oreDropMaxPrecomputed = 8

// oreDropSpecs 为常见 ore_drops 数量（1..8）预计算只读切片，消除热路径堆分配。
var oreDropSpecs = func() [oreDropKinds][oreDropMaxPrecomputed][1]blockDropSpec {
	items := [oreDropKinds]string{
		oreDropCoal:      "minecraft:coal",
		oreDropRawIron:   "minecraft:raw_iron",
		oreDropRawCopper: "minecraft:raw_copper",
		oreDropRawGold:   "minecraft:raw_gold",
		oreDropDiamond:   "minecraft:diamond",
		oreDropEmerald:   "minecraft:emerald",
		oreDropQuartz:    "minecraft:quartz",
	}
	var table [oreDropKinds][oreDropMaxPrecomputed][1]blockDropSpec
	for kind, itemName := range items {
		for i := 0; i < oreDropMaxPrecomputed; i++ {
			table[kind][i][0] = blockDropSpec{Item: itemName, Count: int32(i + 1)}
		}
	}
	return table
}()

// oreDropKindOf 返回使用 ore_drops 公式（随机 1..等级+1 倍）的原版矿石掉落种类。
func oreDropKindOf(name string) (int, bool) {
	switch name {
	case "minecraft:coal_ore", "minecraft:deepslate_coal_ore":
		return oreDropCoal, true
	case "minecraft:iron_ore", "minecraft:deepslate_iron_ore":
		return oreDropRawIron, true
	case "minecraft:copper_ore", "minecraft:deepslate_copper_ore":
		return oreDropRawCopper, true
	case "minecraft:gold_ore", "minecraft:deepslate_gold_ore":
		return oreDropRawGold, true
	case "minecraft:diamond_ore", "minecraft:deepslate_diamond_ore":
		return oreDropDiamond, true
	case "minecraft:emerald_ore", "minecraft:deepslate_emerald_ore":
		return oreDropEmerald, true
	case "minecraft:nether_quartz_ore":
		return oreDropQuartz, true
	}
	return 0, false
}

// 预计算的只读单物品掉落切片（避免热路径重复分配）。
var (
	sugarCaneDropSpec    = [1]blockDropSpec{{Item: sugarCaneBlockName, Count: 1}}
	turtleEggDropSpec    = [1]blockDropSpec{{Item: turtleEggBlockName, Count: 1}}
	glowBerriesDropSpec  = [1]blockDropSpec{{Item: glowBerriesItemName, Count: 1}}
	chorusFruitDropSpec  = [1]blockDropSpec{{Item: "minecraft:chorus_fruit", Count: 1}}
	chorusFlowerDropSpec = [1]blockDropSpec{{Item: "minecraft:chorus_flower", Count: 1}}
	snowBlockDropSpec    = [1]blockDropSpec{{Item: "minecraft:snowball", Count: 4}}
	gravelFlintDropSpec  = [1]blockDropSpec{{Item: "minecraft:flint", Count: 1}}
	gravelSelfDropSpec   = [1]blockDropSpec{{Item: "minecraft:gravel", Count: 1}}
	snowLayerDropSpecs   = [9][1]blockDropSpec{
		{},
		{{Item: "minecraft:snowball", Count: 1}},
		{{Item: "minecraft:snowball", Count: 2}},
		{{Item: "minecraft:snowball", Count: 3}},
		{{Item: "minecraft:snowball", Count: 4}},
		{{Item: "minecraft:snowball", Count: 5}},
		{{Item: "minecraft:snowball", Count: 6}},
		{{Item: "minecraft:snowball", Count: 7}},
		{{Item: "minecraft:snowball", Count: 8}},
	}
	leafSaplingChances = [...]uint32{500, 625, 833, 1000}
	leafStickChances   = [...]uint32{200, 222, 250, 333, 1000}
	gravelFlintChances = [...]uint32{1000, 1429, 2500, 10000}
)

var r2106OverrideDropSlices = sync.OnceValue(func() map[string][]blockDropSpec {
	backing := make([]blockDropSpec, 0, len(blockDropOverrides))
	keys := make([]string, 0, len(blockDropOverrides))
	for k, spec := range blockDropOverrides {
		keys = append(keys, k)
		backing = append(backing, spec)
	}
	m := make(map[string][]blockDropSpec, len(keys))
	for i, k := range keys {
		m[k] = backing[i : i+1 : i+1]
	}
	return m
})

var r2106SelfDropSlices = sync.OnceValue(func() map[string][]blockDropSpec {
	type entry struct {
		blockName string
		itemName  string
	}
	entries := make([]entry, 0, len(registry.BlockStateIDs))
	for name := range registry.BlockStateIDs {
		itemName := name
		if wallItem := wallVariantItem(name); wallItem != "" {
			itemName = wallItem
		}
		if _, err := registry.ItemID(itemName); err == nil {
			entries = append(entries, entry{blockName: name, itemName: itemName})
		}
	}
	backing := make([]blockDropSpec, len(entries))
	m := make(map[string][]blockDropSpec, len(entries))
	for i, e := range entries {
		backing[i] = blockDropSpec{Item: e.itemName, Count: 1}
		m[e.blockName] = backing[i : i+1 : i+1]
	}
	return m
})

// blocksNeverDropping 是无论是否精准采集都不掉落的方块。
func blocksNeverDropping(name string) bool {
	switch name {
	case "minecraft:water", "minecraft:lava", "minecraft:bedrock",
		"minecraft:barrier", "minecraft:light",
		"minecraft:command_block", "minecraft:repeating_command_block", "minecraft:chain_command_block",
		"minecraft:structure_block", "minecraft:structure_void", "minecraft:jigsaw",
		"minecraft:end_portal_frame", "minecraft:end_portal", "minecraft:nether_portal", "minecraft:end_gateway",
		"minecraft:spawner", "minecraft:trial_spawner", "minecraft:vault",
		"minecraft:frosted_ice", "minecraft:budding_amethyst",
		"minecraft:reinforced_deepslate":
		return true
	case cakeBlockName:
		// 蛋糕没有战利品表（原版 1.21.11 的 data/minecraft/loot_table/blocks
		// 无 cake.json）：放置后无论 bites 多少、是否精准采集都不掉落。
		return true
	}
	return false
}

// blockNameOf 返回方块状态所属方块的命名空间名（全部状态，不只默认状态）。
func (s *Server) blockNameOf(state uint16) (string, bool) {
	return registry.BlockNameByState(state)
}

var shearsItemID = sync.OnceValue(func() int32 {
	id, err := registry.ItemID("minecraft:shears")
	if err != nil {
		return -1
	}
	return id
})

// isShearsItem 报告物品是否为剪刀。
func isShearsItem(itemID int32) bool {
	id := shearsItemID()
	return id >= 0 && itemID == id
}

const maxFortuneLevel int32 = 255

func clampFortuneLevel(fortune int32) int32 {
	if fortune <= 0 {
		return 0
	}
	if fortune > maxFortuneLevel {
		return maxFortuneLevel
	}
	return fortune
}

// randIntBetween 返回 [min, max] 的均匀随机整数（调用方保证 max >= min）。
func (s *Server) randIntBetween(minValue, maxValue int32) int32 {
	if maxValue <= minValue {
		return minValue
	}
	span := uint64(int64(maxValue) - int64(minValue) + 1)
	if span == 0 {
		return minValue
	}
	return minValue + int32(s.nextRandom()%span)
}

// oreDropsMultiplier 复刻原版 OreDrops：nextInt(等级+2)-1 后取 max(0)，再 +1。
func (s *Server) oreDropsMultiplier(fortune int32) int32 {
	fortune = clampFortuneLevel(fortune)
	if fortune <= 0 {
		return 1
	}
	value := int32(s.nextRandom()%uint64(int64(fortune)+2)) - 1
	if value < 0 {
		value = 0
	}
	return value + 1
}

// uniformBonus 复刻原版 UniformBonusCount：额外 0..等级 个。
func (s *Server) uniformBonus(fortune int32) int32 {
	return s.uniformBonusMultiplier(fortune, 1)
}

// uniformBonusMultiplier 复刻原版 UniformBonusCount 的 bonusMultiplier 参数。
func (s *Server) uniformBonusMultiplier(fortune, multiplier int32) int32 {
	fortune = clampFortuneLevel(fortune)
	if fortune <= 0 || multiplier <= 0 {
		return 0
	}
	return int32(s.nextRandom()%uint64(int64(fortune)+1)) * multiplier
}

// binomialBonus 复刻原版 BinomialWithBonusCount：在 base 上追加
// Binomial(extra+时运等级, probability) 次成功（每次成功 +1）。
func (s *Server) binomialBonus(base, extra, fortune int32, probability float64) int32 {
	fortune = clampFortuneLevel(fortune)
	if extra < 0 {
		extra = 0
	}
	count := base
	threshold := uint64(probability * 1_000_000)
	trials := int64(extra) + int64(fortune)
	if trials > int64(extra)+int64(maxFortuneLevel) {
		trials = int64(extra) + int64(maxFortuneLevel)
	}
	for i := int64(0); i < trials; i++ {
		if s.nextRandom()%1_000_000 < threshold {
			count++
		}
	}
	return count
}

// cropDrops 返回作物的掉落（对照 1.21.11 官方 loot_table/blocks 逐条移植）。
// handled=false 表示该方块不是本函数处理的作物。
// 注意：原版作物表没有精准采集条件，因此精准采集不影响作物掉落。
func (s *Server) cropDrops(name string, state uint16, fortune int32) ([]blockDropSpec, bool) {
	switch name {
	case "minecraft:wheat", "minecraft:beetroots", "minecraft:carrots",
		"minecraft:potatoes", "minecraft:nether_wart", "minecraft:sweet_berry_bush",
		"minecraft:torchflower_crop", "minecraft:cocoa", "minecraft:pitcher_crop",
		"minecraft:melon_stem", "minecraft:pumpkin_stem":
	default:
		return nil, false
	}
	age, ok := registry.BlockStateAge(state)
	if !ok {
		return nil, false
	}
	switch name {
	case "minecraft:wheat":
		if age >= 7 {
			return []blockDropSpec{
				{Item: "minecraft:wheat", Count: 1},
				{Item: "minecraft:wheat_seeds", Count: s.binomialBonus(1, 3, fortune, 0.5714286)},
			}, true
		}
		return []blockDropSpec{{Item: "minecraft:wheat_seeds", Count: 1}}, true
	case "minecraft:beetroots":
		if age >= 3 {
			return []blockDropSpec{
				{Item: "minecraft:beetroot", Count: 1},
				{Item: "minecraft:beetroot_seeds", Count: s.binomialBonus(1, 3, fortune, 0.5714286)},
			}, true
		}
		return []blockDropSpec{{Item: "minecraft:beetroot_seeds", Count: 1}}, true
	case "minecraft:carrots":
		count := int32(1)
		if age >= 7 {
			count = s.binomialBonus(1, 3, fortune, 0.5714286)
		}
		return []blockDropSpec{{Item: "minecraft:carrot", Count: count}}, true
	case "minecraft:potatoes":
		count := int32(1)
		drops := []blockDropSpec{{Item: "minecraft:potato", Count: count}}
		if age >= 7 {
			drops[0].Count = s.binomialBonus(1, 3, fortune, 0.5714286)
			// 成熟马铃薯额外 2% 概率掉一个毒马铃薯。
			if s.nextRandom()%1000 < 20 {
				drops = append(drops, blockDropSpec{Item: "minecraft:poisonous_potato", Count: 1})
			}
		}
		return drops, true
	case "minecraft:sweet_berry_bush":
		// age 3：2–3 + uniform(0..时运)；age 2：1–2 + uniform；更低无掉落。
		switch age {
		case 3:
			return []blockDropSpec{{Item: "minecraft:sweet_berries",
				Count: s.randIntBetween(2, 3) + s.uniformBonus(fortune)}}, true
		case 2:
			return []blockDropSpec{{Item: "minecraft:sweet_berries",
				Count: s.randIntBetween(1, 2) + s.uniformBonus(fortune)}}, true
		default:
			return nil, true
		}
	case "minecraft:torchflower_crop":
		// 成熟与否都只掉 1 个火把花种子（官方表无 age 条件）。
		return []blockDropSpec{{Item: "minecraft:torchflower_seeds", Count: 1}}, true
	case "minecraft:cocoa":
		// age 2 掉 3 个可可豆，其余掉 1 个。
		count := int32(1)
		if age >= 2 {
			count = 3
		}
		return []blockDropSpec{{Item: "minecraft:cocoa_beans", Count: count}}, true
	case "minecraft:pitcher_crop":
		// 破坏任一半都按该年龄的下半格掉落（瓶子上半格由移除逻辑清理）。
		itemName := "minecraft:pitcher_pod"
		if age >= 4 {
			itemName = "minecraft:pitcher_plant"
		}
		return []blockDropSpec{{Item: itemName, Count: 1}}, true
	case "minecraft:melon_stem", "minecraft:pumpkin_stem":
		// 官方表：Bin(3, (age+1)/15) 个种子（无时运加成）。
		seedItem := "minecraft:melon_seeds"
		if name == "minecraft:pumpkin_stem" {
			seedItem = "minecraft:pumpkin_seeds"
		}
		count := s.binomialBonus(0, 3, 0, float64(age+1)/15)
		if count <= 0 {
			return nil, true
		}
		return []blockDropSpec{{Item: seedItem, Count: count}}, true
	default: // minecraft:nether_wart
		if age >= 3 {
			count := s.randIntBetween(2, 4) + s.uniformBonus(fortune)
			return []blockDropSpec{{Item: "minecraft:nether_wart", Count: count}}, true
		}
		return []blockDropSpec{{Item: "minecraft:nether_wart", Count: 1}}, true
	}
}

// wallVariantItem 返回墙式方块对应的物品名（原版战利品表的自映射）。
func wallVariantItem(name string) string {
	if base, ok := strings.CutSuffix(name, "_wall_hanging_sign"); ok {
		return base + "_hanging_sign"
	}
	if base, ok := strings.CutSuffix(name, "_wall_sign"); ok {
		return base + "_sign"
	}
	if base, ok := strings.CutSuffix(name, "_wall_banner"); ok {
		return base + "_banner"
	}
	switch name {
	case copperWallTorchName:
		return copperTorchName
	case "minecraft:wall_torch":
		return "minecraft:torch"
	case "minecraft:soul_wall_torch":
		return "minecraft:soul_torch"
	case "minecraft:redstone_wall_torch":
		return "minecraft:redstone_torch"
	}
	if base, ok := strings.CutSuffix(name, "_wall_head"); ok {
		return base + "_head"
	}
	if base, ok := strings.CutSuffix(name, "_wall_skull"); ok {
		return base + "_skull"
	}
	return ""
}

// tableBonus 复刻原版 TableBonus：按附魔等级在 chance 表中取值后掷骰
// （chance 单位为万分之一）。
func (s *Server) tableBonus(fortune int32, chances []uint32) bool {
	if len(chances) == 0 {
		return false
	}
	index := int(fortune)
	if index < 0 {
		index = 0
	}
	if index >= len(chances) {
		index = len(chances) - 1
	}
	return s.nextRandom()%10000 < uint64(chances[index])
}

// leavesSapling 返回树叶对应的树苗（无法映射时返回空）。
func leavesSapling(name string) string {
	switch name {
	case "minecraft:azalea_leaves", "minecraft:flowering_azalea_leaves":
		return "minecraft:azalea"
	case "minecraft:mangrove_leaves":
		return "minecraft:mangrove_propagule"
	}
	base, ok := strings.CutSuffix(name, "_leaves")
	if !ok {
		return ""
	}
	return base + "_sapling"
}

// doublePlants 是掉落只由下半格结算的双格植物（保留供 support_drop.go 等调用方使用）。
var doublePlants = map[string]bool{
	"minecraft:tall_grass":    true,
	"minecraft:large_fern":    true,
	"minecraft:tall_seagrass": true,
	"minecraft:sunflower":     true,
	"minecraft:lilac":         true,
	"minecraft:rose_bush":     true,
	"minecraft:peony":         true,
	"minecraft:pitcher_plant": true,
}

// isDoublePlant 报告是否为掉落只由下半格结算的双格植物。
func isDoublePlant(name string) bool {
	switch name {
	case "minecraft:tall_grass", "minecraft:large_fern",
		"minecraft:tall_seagrass", "minecraft:sunflower",
		"minecraft:lilac", "minecraft:rose_bush",
		"minecraft:peony", "minecraft:pitcher_plant":
		return true
	}
	return false
}

const (
	r2308DropFlagValid uint8 = 1 << iota
	r2308DropFlagDoublePlant
	r2308DropFlagPitcherCrop
	r2308DropFlagNever
	r2308DropFlagGlassOrIce
	r2308DropFlagLeaves
	r2308DropFlagOakLeaves
	r2308DropFlagPlayerHead
)

const (
	r2308DropKindDefault uint8 = iota
	r2308DropKindSugarCane
	r2308DropKindTurtleEgg
	r2308DropKindChorusPlant
	r2308DropKindChorusFlower
	r2308DropKindGravel
	r2308DropKindSnowBlock
	r2308DropKindSnowLayer
	r2308DropKindAmethystBud
	r2308DropKindCaveVinesNoBerries
	r2308DropKindCaveVinesBerries
	r2308DropKindSelfOnly
	r2308DropKindOverride
	r2308DropKindSlow // crops, candles, potted, sea pickle, grass/fern/vine, ores, etc.
)

type r2308DropEntry struct {
	selfIdx     uint16 // 1-based index into specs slice (0 = none)
	overrideIdx uint16 // 1-based index into specs slice (0 = none)
	lowerState  uint16 // for double plants: canonical lower-half state
	flags       uint8
	kind        uint8
	extra       uint8 // snow layers (1-8)
}

type r2308BlockDropLUT struct {
	entries []r2308DropEntry
	specs   [][]blockDropSpec
}

var r2308BlockDropTable = sync.OnceValue(func() r2308BlockDropLUT {
	selfMap := r2106SelfDropSlices()
	overrideMap := r2106OverrideDropSlices()

	var maxState uint16
	for _, def := range registry.BlockStateIDs {
		if r, ok := registry.BlockStateRangeOf(def); ok && r.End > maxState {
			maxState = r.End
		}
	}

	specs := make([][]blockDropSpec, 1, len(selfMap)+len(overrideMap)+1)
	selfIdxByName := make(map[string]uint16, len(selfMap))
	overrideIdxByName := make(map[string]uint16, len(overrideMap))

	for name, sp := range selfMap {
		if len(specs) >= int(^uint16(0)) {
			break
		}
		selfIdxByName[name] = uint16(len(specs))
		specs = append(specs, sp)
	}
	for name, sp := range overrideMap {
		if len(specs) >= int(^uint16(0)) {
			break
		}
		overrideIdxByName[name] = uint16(len(specs))
		specs = append(specs, sp)
	}

	entries := make([]r2308DropEntry, int(maxState)+1)
	for name, def := range registry.BlockStateIDs {
		r, ok := registry.BlockStateRangeOf(def)
		if !ok || r.End < r.Start {
			continue
		}

		var baseFlags uint8 = r2308DropFlagValid
		if isDoublePlant(name) {
			baseFlags |= r2308DropFlagDoublePlant
		} else if name == "minecraft:pitcher_crop" {
			baseFlags |= r2308DropFlagPitcherCrop
		}
		if blocksNeverDropping(name) {
			baseFlags |= r2308DropFlagNever
		}
		if isPlayerHeadBlockName(name) {
			baseFlags |= r2308DropFlagPlayerHead
		}

		isLeaves := strings.HasSuffix(name, "_leaves")
		if isLeaves {
			baseFlags |= r2308DropFlagLeaves
			if name == "minecraft:oak_leaves" || name == "minecraft:dark_oak_leaves" {
				baseFlags |= r2308DropFlagOakLeaves
			}
		}
		isGlassOrIce := name == "minecraft:glass" || strings.HasSuffix(name, "_glass") ||
			name == "minecraft:glass_pane" || strings.HasSuffix(name, "_glass_pane") ||
			name == "minecraft:ice" || name == "minecraft:packed_ice" || name == "minecraft:blue_ice"
		if isGlassOrIce {
			baseFlags |= r2308DropFlagGlassOrIce
		}

		_, isCandle := candleBlockNames[name]
		isPotted := strings.HasPrefix(name, "minecraft:potted_")
		_, isOre := oreDropKindOf(name)

		var baseKind uint8 = r2308DropKindDefault
		switch {
		case baseFlags&r2308DropFlagNever != 0:
			baseKind = r2308DropKindDefault
		case name == sugarCaneBlockName:
			baseKind = r2308DropKindSugarCane
		case isCandle || isPotted || isLeaves ||
			name == "minecraft:wheat" || name == "minecraft:beetroots" ||
			name == "minecraft:carrots" || name == "minecraft:potatoes" ||
			name == "minecraft:nether_wart" || name == "minecraft:sweet_berry_bush" ||
			name == "minecraft:torchflower_crop" || name == "minecraft:cocoa" ||
			name == "minecraft:pitcher_crop" || name == "minecraft:melon_stem" ||
			name == "minecraft:pumpkin_stem" ||
			name == "minecraft:sea_pickle" ||
			name == "minecraft:short_grass" || name == "minecraft:fern" ||
			name == "minecraft:tall_grass" || name == "minecraft:large_fern" ||
			name == "minecraft:dead_bush" ||
			name == "minecraft:vine" || name == "minecraft:glow_lichen" ||
			name == "minecraft:hanging_roots" || name == "minecraft:seagrass" ||
			name == "minecraft:tall_seagrass" ||
			name == amethystClusterName ||
			name == "minecraft:redstone_ore" || name == "minecraft:deepslate_redstone_ore" ||
			name == "minecraft:copper_ore" || name == "minecraft:deepslate_copper_ore" ||
			name == "minecraft:nether_gold_ore" ||
			name == "minecraft:lapis_ore" || name == "minecraft:deepslate_lapis_ore" ||
			name == "minecraft:melon" ||
			isOre:
			baseKind = r2308DropKindSlow
		case name == turtleEggBlockName:
			baseKind = r2308DropKindTurtleEgg
		case name == "minecraft:chorus_plant":
			baseKind = r2308DropKindChorusPlant
		case name == "minecraft:chorus_flower":
			baseKind = r2308DropKindChorusFlower
		case name == "minecraft:gravel":
			baseKind = r2308DropKindGravel
		case name == "minecraft:snow_block":
			baseKind = r2308DropKindSnowBlock
		case name == "minecraft:snow":
			baseKind = r2308DropKindSnowLayer
		case name == smallAmethystBudName || name == mediumAmethystBudName || name == largeAmethystBudName:
			baseKind = r2308DropKindAmethystBud
		case name == caveVinesBlockName || name == caveVinesPlantBlockName:
			baseKind = r2308DropKindCaveVinesNoBerries
		case overrideIdxByName[name] != 0:
			baseKind = r2308DropKindOverride
		case selfIdxByName[name] != 0:
			baseKind = r2308DropKindSelfOnly
		}

		selfIdx := selfIdxByName[name]
		overrideIdx := overrideIdxByName[name]

		for st := int(r.Start); st <= int(r.End); st++ {
			state := uint16(st)
			e := r2308DropEntry{
				selfIdx:     selfIdx,
				overrideIdx: overrideIdx,
				lowerState:  state,
				flags:       baseFlags,
				kind:        baseKind,
			}
			if baseFlags&r2308DropFlagDoublePlant != 0 && r.End-r.Start == 1 {
				if upper, ok := registry.BlockStateHalfUpper(state); ok && upper {
					e.lowerState = r.Start + 1
				}
			}
			if baseKind == r2308DropKindCaveVinesNoBerries {
				if berries, ok := caveVinesBerries(state); ok && berries {
					e.kind = r2308DropKindCaveVinesBerries
				}
			}
			if baseKind == r2308DropKindSnowLayer {
				if layers, ok := snowLayerCount(state); ok && layers >= 1 && layers <= 8 {
					e.extra = uint8(layers)
				}
			}
			entries[st] = e
		}
	}

	return r2308BlockDropLUT{
		entries: entries,
		specs:   specs,
	}
})

// removeDoublePlantPair 在破坏双格植物的一格后移除另一半（不掉落）。
// 原版由 DoublePlantBlock 的邻居更新完成；gmcs 的方块更新模型不处理
// “另一半缺失导致本格消失”，因此显式移除，避免留下悬空的半格。
func (s *Server) removeDoublePlantPair(w *world.World, dim world.Dimension, x, y, z int, state uint16) {
	if w == nil || state == world.AirBlock {
		return
	}
	lut := r2308BlockDropTable()
	if int(state) < len(lut.entries) {
		e := lut.entries[state]
		if e.flags&r2308DropFlagValid != 0 && e.flags&(r2308DropFlagDoublePlant|r2308DropFlagPitcherCrop) == 0 {
			return
		}
	}
	name, ok := s.blockNameOf(state)
	if !ok {
		return
	}
	var upper, known bool
	switch {
	case isDoublePlant(name):
		upper, known = registry.BlockStateHalfUpper(state)
	case name == "minecraft:pitcher_crop":
		upper, known = registry.BlockStateCropUpperHalf(state)
	}
	if !known {
		return
	}
	dy := 1
	if upper {
		dy = -1
	}
	ny := y + dy
	if _, ok := world.SectionIndex(ny); !ok {
		return
	}
	other := w.BlockAtNoLoad(x, ny, z)
	if otherName, ok := s.blockNameOf(other); !ok || otherName != name {
		return
	}
	var otherUpper bool
	switch {
	case isDoublePlant(name):
		otherUpper, known = registry.BlockStateHalfUpper(other)
	case name == "minecraft:pitcher_crop":
		otherUpper, known = registry.BlockStateCropUpperHalf(other)
	}
	if !known || otherUpper == upper {
		return
	}
	if w.SetBlockLoaded(x, ny, z, world.AirBlock) {
		s.broadcastBlockUpdate(dim, x, ny, z, int32(world.AirBlock))
	}
}

// blockDrops 返回破坏方块后的全部掉落物。held 用于精准采集/时运/剪刀判定。
func (s *Server) blockDrops(state uint16, held item.Stack) []blockDropSpec {
	if state == world.AirBlock {
		return nil
	}
	lut := r2308BlockDropTable()
	if int(state) < len(lut.entries) {
		e := lut.entries[state]
		if e.flags&r2308DropFlagValid != 0 {
			if e.flags&r2308DropFlagDoublePlant != 0 && e.lowerState != state {
				state = e.lowerState
				e = lut.entries[state]
			}
			if e.flags&r2308DropFlagNever != 0 {
				return nil
			}
			switch e.kind {
			case r2308DropKindSugarCane:
				return sugarCaneDropSpec[:]
			case r2308DropKindTurtleEgg:
				return turtleEggDropSpec[:]
			case r2308DropKindCaveVinesBerries:
				return glowBerriesDropSpec[:]
			case r2308DropKindCaveVinesNoBerries:
				return nil
			case r2308DropKindChorusPlant:
				if s.nextRandom()%2 == 0 {
					return chorusFruitDropSpec[:]
				}
				return nil
			case r2308DropKindChorusFlower:
				return chorusFlowerDropSpec[:]
			case r2308DropKindSelfOnly:
				if e.flags&r2308DropFlagGlassOrIce != 0 && hasSilkTouch(held) <= 0 {
					return nil
				}
				return lut.specs[e.selfIdx]
			case r2308DropKindOverride:
				if hasSilkTouch(held) > 0 && e.selfIdx != 0 {
					return lut.specs[e.selfIdx]
				}
				return lut.specs[e.overrideIdx]
			case r2308DropKindAmethystBud:
				if hasSilkTouch(held) > 0 && e.selfIdx != 0 {
					return lut.specs[e.selfIdx]
				}
				return nil
			case r2308DropKindGravel:
				if hasSilkTouch(held) > 0 && e.selfIdx != 0 {
					return lut.specs[e.selfIdx]
				}
				fortune := clampFortuneLevel(fortuneLevel(held))
				if s.tableBonus(fortune, gravelFlintChances[:]) {
					return gravelFlintDropSpec[:]
				}
				return gravelSelfDropSpec[:]
			case r2308DropKindSnowBlock:
				if hasSilkTouch(held) > 0 && e.selfIdx != 0 {
					return lut.specs[e.selfIdx]
				}
				return snowBlockDropSpec[:]
			case r2308DropKindSnowLayer:
				if hasSilkTouch(held) > 0 && e.selfIdx != 0 {
					return lut.specs[e.selfIdx]
				}
				if e.extra >= 1 && e.extra <= 8 {
					return snowLayerDropSpecs[e.extra][:]
				}
			}
		}
	}

	name, ok := s.blockNameOf(state)
	if !ok {
		return nil
	}
	// 原版双格植物：破坏任一半都会移除另一半，掉落由“下半格”的战利品表
	// 结算一次（例如破坏向日葵上半格时，下半格因邻居更新被移除并掉花）。
	// 因此上半格改用下半格状态继续结算，避免双倍/零掉落。
	if isDoublePlant(name) {
		r, ok := registry.BlockStateRangeOf(state)
		if !ok || r.End-r.Start != 1 {
			return nil
		}
		if upper, ok := registry.BlockStateHalfUpper(state); ok && upper {
			state = r.Start + 1 // lower
		}
	}
	if blocksNeverDropping(name) {
		return nil
	}
	// 原版 1.21.11 data/minecraft/loot_table/blocks/sugar_cane.json：
	// 单池 rolls=1（survives_explosion），固定掉落 1 个 minecraft:sugar_cane，
	// 不受 age、工具类型、时运或精准采集影响。
	if name == sugarCaneBlockName {
		return sugarCaneDropSpec[:]
	}
	silk := hasSilkTouch(held) > 0
	fortune := clampFortuneLevel(fortuneLevel(held))
	shears := isShearsItem(held.ItemID)

	// 蜡烛：掉落数量等于 candles 属性（1–4）。状态属性是可信的离散值，
	// 直接映射到 int32，避免 Atoi 的 int 到 int32 窄化。
	if _, isCandle := candleBlockNames[name]; isCandle {
		if _, props, ok := registry.StateProps(state); ok {
			count := int32(1)
			switch props["candles"] {
			case "2":
				count = 2
			case "3":
				count = 3
			case "4":
				count = 4
			}
			return []blockDropSpec{{Item: name, Count: count}}
		}
	}
	// 花盆：掉落花盆本身与盆内植物；potted_azalea_bush 的物品名与状态后缀
	// 不同，需要单独映射。
	if suffix, ok := strings.CutPrefix(name, "minecraft:potted_"); ok {
		plant := "minecraft:" + suffix
		switch plant {
		case "minecraft:azalea_bush":
			plant = "minecraft:azalea"
		case "minecraft:flowering_azalea_bush":
			plant = "minecraft:flowering_azalea"
		}
		return []blockDropSpec{
			{Item: "minecraft:flower_pot", Count: 1},
			{Item: plant, Count: 1},
		}
	}
	// 作物：按方块状态 age 判定成熟度（必须在精准采集分支之前：
	// 原版作物战利品表没有精准采集条件）。
	if drops, handled := s.cropDrops(name, state, fortune); handled {
		return drops
	}
	// 海龟蛋：掉落池固定 1 个海龟蛋，与 eggs 属性（1–4）无关；精准采集与
	// 时运同样只改变“是否掉落”，不改变数量。踩踏破坏（tryTrampleTurtleEgg）
	// 与挖掘共用该规则。
	if name == turtleEggBlockName {
		return turtleEggDropSpec[:]
	}
	// 洞穴藤蔓：只有带浆果的藤蔓掉落 1 个发光浆果（近似：1.21.11 战利品表
	// 的 berries 条件未核对；不带浆果的藤蔓不掉落，也没有对应物品）。
	if name == caveVinesBlockName || name == caveVinesPlantBlockName {
		if berries, ok := caveVinesBerries(state); ok && berries {
			return glowBerriesDropSpec[:]
		}
		return nil
	}
	// 海泡菜：掉落数量等于 pickles 属性（1–4），不受精准采集/时运影响。
	if name == "minecraft:sea_pickle" {
		if count, ok := registry.BlockStatePickleCount(state); ok {
			switch count {
			case 2:
				return []blockDropSpec{{Item: name, Count: 2}}
			case 3:
				return []blockDropSpec{{Item: name, Count: 3}}
			case 4:
				return []blockDropSpec{{Item: name, Count: 4}}
			default:
				return []blockDropSpec{{Item: name, Count: 1}}
			}
		}
	}

	// 紫颂：植物 0–1 个紫颂果（官方 loot table 的 set_count uniform 0..1）；
	// 花掉落自身。
	if name == "minecraft:chorus_plant" {
		if s.nextRandom()%2 == 0 {
			return chorusFruitDropSpec[:]
		}
		return nil
	}
	if name == "minecraft:chorus_flower" {
		return chorusFlowerDropSpec[:]
	}

	// 树叶：剪刀或精准采集掉树叶本身；否则按原版概率表掉树苗/木棍/苹果。
	if strings.HasSuffix(name, "_leaves") {
		if silk || shears {
			return []blockDropSpec{{Item: name, Count: 1}}
		}
		var drops []blockDropSpec
		if sapling := leavesSapling(name); sapling != "" {
			// 原版 table_bonus：[0.05, 0.0625, 1/12, 0.1]
			if s.tableBonus(fortune, leafSaplingChances[:]) {
				drops = append(drops, blockDropSpec{Item: sapling, Count: 1})
			}
		}
		// 木棍：[0.02, 0.0222, 0.025, 0.0333, 0.1]
		if s.tableBonus(fortune, leafStickChances[:]) {
			drops = append(drops, blockDropSpec{Item: "minecraft:stick", Count: s.randIntBetween(1, 2)})
		}
		// 苹果：仅橡木/深色橡木，固定 0.5%。
		if name == "minecraft:oak_leaves" || name == "minecraft:dark_oak_leaves" {
			if s.nextRandom()%1000 < 5 {
				drops = append(drops, blockDropSpec{Item: "minecraft:apple", Count: 1})
			}
		}
		return drops
	}

	// 草/蕨类/藤蔓等：只有剪刀能采集（精准采集对这些方块无效）；
	// 否则按原版概率表掉落种子/木棍。
	switch name {
	case "minecraft:short_grass", "minecraft:fern":
		if shears {
			return []blockDropSpec{{Item: name, Count: 1}}
		}
		if s.nextRandom()%1000 < 125 {
			return []blockDropSpec{{Item: "minecraft:wheat_seeds", Count: 1 + s.uniformBonusMultiplier(fortune, 2)}}
		}
		return nil
	case "minecraft:tall_grass", "minecraft:large_fern":
		if shears {
			return []blockDropSpec{{Item: "minecraft:short_grass", Count: 2}}
		}
		if s.nextRandom()%1000 < 125 {
			return []blockDropSpec{{Item: "minecraft:wheat_seeds", Count: 1 + s.uniformBonusMultiplier(fortune, 2)}}
		}
		return nil
	case "minecraft:dead_bush":
		if shears {
			return []blockDropSpec{{Item: name, Count: 1}}
		}
		if count := s.randIntBetween(0, 2); count > 0 {
			return []blockDropSpec{{Item: "minecraft:stick", Count: count}}
		}
		return nil
	case "minecraft:vine", "minecraft:glow_lichen", "minecraft:hanging_roots",
		"minecraft:seagrass", "minecraft:tall_seagrass":
		if shears {
			return []blockDropSpec{{Item: name, Count: 1}}
		}
		return nil
	}

	if silk {
		// 原版可被精准采集保留的方块：掉落方块本身（存在对应物品时）。
		if drops, ok := r2106SelfDropSlices()[name]; ok {
			return drops
		}
		itemName := name
		if wallItem := wallVariantItem(name); wallItem != "" {
			itemName = wallItem
		}
		if _, err := registry.ItemID(itemName); err == nil {
			return []blockDropSpec{{Item: itemName, Count: 1}}
		}
		return nil
	}

	// 紫水晶：成熟簇无精准采集时掉 2–4 个紫水晶碎片（近似：官方战利品表的
	// set_count uniform 2..4），时运按 ore_drops 公式放大；未成熟的芽没有
	// 战利品表，无精准采集时掉落为空（上方分支已处理精准采集掉方块本身）。
	switch name {
	case amethystClusterName:
		count := s.randIntBetween(2, 4) * s.oreDropsMultiplier(fortune)
		return []blockDropSpec{{Item: "minecraft:amethyst_shard", Count: count}}
	case smallAmethystBudName, mediumAmethystBudName, largeAmethystBudName:
		return nil
	}

	// 玻璃/冰类：只有精准采集才掉落。
	if name == "minecraft:glass" || strings.HasSuffix(name, "_glass") ||
		name == "minecraft:glass_pane" || strings.HasSuffix(name, "_glass_pane") ||
		name == "minecraft:ice" || name == "minecraft:packed_ice" || name == "minecraft:blue_ice" {
		return nil
	}

	// 砂砾：原版 10% 燧石，时运概率 [0.1, 0.1429, 0.25, 1.0]。
	if name == "minecraft:gravel" {
		if s.tableBonus(fortune, gravelFlintChances[:]) {
			return gravelFlintDropSpec[:]
		}
		return gravelSelfDropSpec[:]
	}

	// 红石：4–5 + uniform(0..等级)。
	if name == "minecraft:redstone_ore" || name == "minecraft:deepslate_redstone_ore" {
		return []blockDropSpec{{Item: "minecraft:redstone", Count: s.randIntBetween(4, 5) + s.uniformBonus(fortune)}}
	}

	// 铜矿：2–5 个粗铜，再乘 ore_drops 倍数。
	if name == "minecraft:copper_ore" || name == "minecraft:deepslate_copper_ore" {
		count := s.randIntBetween(2, 5) * s.oreDropsMultiplier(fortune)
		return []blockDropSpec{{Item: "minecraft:raw_copper", Count: count}}
	}

	// 下界金矿：2–6 个金粒，再乘 ore_drops 倍数。
	if name == "minecraft:nether_gold_ore" {
		count := s.randIntBetween(2, 6) * s.oreDropsMultiplier(fortune)
		return []blockDropSpec{{Item: "minecraft:gold_nugget", Count: count}}
	}

	// 青金石：4–8 个，再乘 ore_drops 倍数。
	if name == "minecraft:lapis_ore" || name == "minecraft:deepslate_lapis_ore" {
		count := s.randIntBetween(4, 8) * s.oreDropsMultiplier(fortune)
		return []blockDropSpec{{Item: "minecraft:lapis_lazuli", Count: count}}
	}

	// 西瓜：3–7 + uniform(0..等级)，上限 9。
	if name == "minecraft:melon" {
		count := s.randIntBetween(3, 7) + s.uniformBonus(fortune)
		return []blockDropSpec{{Item: "minecraft:melon_slice", Count: min(count, 9)}}
	}

	// 雪块：4 个雪球（时运不影响）。
	if name == "minecraft:snow_block" {
		return snowBlockDropSpec[:]
	}

	// 雪层：无精准采集时按层数掉 1 个/层的雪球（时运不影响）；精准采集
	// 在上方分支已经掉落雪层方块本身。破坏与融化（SnowLayerBlock.randomTick
	// 的 dropResources）都走本表，因此两条路径的掉落一致。使用定长查找表
	// 避免 int -> int32 转换，同时把异常状态限制在 1–8 层。
	if name == "minecraft:snow" && !silk {
		if layers, ok := snowLayerCount(state); ok && layers >= 1 && layers <= 8 {
			return snowLayerDropSpecs[layers][:]
		}
	}

	// 矿石：ore_drops（base 1）。
	if kind, ok := oreDropKindOf(name); ok {
		count := s.oreDropsMultiplier(fortune)
		if count >= 1 && count <= oreDropMaxPrecomputed {
			return oreDropSpecs[kind][count-1][:]
		}
		return []blockDropSpec{{Item: oreDropSpecs[kind][0][0].Item, Count: count}}
	}

	// 黏土/雪块：固定数量。
	if drops, ok := r2106OverrideDropSlices()[name]; ok {
		return drops
	}
	// 墙式告示牌/旗帜/火把掉落对应的站立变体。
	if drops, ok := r2106SelfDropSlices()[name]; ok {
		return drops
	}
	itemName := name
	if wallItem := wallVariantItem(name); wallItem != "" {
		itemName = wallItem
	}
	if _, err := registry.ItemID(itemName); err != nil {
		return nil // 没有对应物品的方块（如墙上的告示牌）不掉落
	}
	return []blockDropSpec{{Item: itemName, Count: 1}}
}

// blockDrop 返回主掉落（兼容旧测试与调用方）：无掉落时返回空字符串与 0。
func (s *Server) blockDrop(state uint16) (string, int32) {
	drops := s.blockDrops(state, item.Empty())
	if len(drops) == 0 {
		return "", 0
	}
	return drops[0].Item, drops[0].Count
}

// blockLootTableID 返回方块对应的战利品表 id：minecraft:stone ->
// minecraft:blocks/stone；无命名空间的方块名按 minecraft 处理。
func blockLootTableID(blockName string) string {
	if namespace, path, ok := strings.Cut(blockName, ":"); ok {
		return namespace + ":blocks/" + path
	}
	return "minecraft:blocks/" + blockName
}

// blockLootStacks 返回破坏方块应生成的全部掉落堆栈。
//
// 数据包为 <namespace>:blocks/<path> 注册了战利品表时，用它抽取的结果完全
// 替代硬编码掉落；没有表时保持 blockDrops 的原有行为。
func (s *Server) blockLootStacks(state uint16, held item.Stack) []item.Stack {
	if name, ok := s.blockNameOf(state); ok {
		if table, found := s.lootTableByID(blockLootTableID(name)); found {
			return rollLootTable(s, table, lootRollContext{})
		}
	}
	specs := s.blockDrops(state, held)
	stacks := make([]item.Stack, 0, len(specs))
	for _, spec := range specs {
		if spec.Item == "" || spec.Count <= 0 {
			continue
		}
		stack, err := item.FromName(spec.Item, spec.Count)
		if err != nil {
			slog.Warn("无法生成方块掉落物", "item", spec.Item, "error", err)
			continue
		}
		stacks = append(stacks, stack)
	}
	return stacks
}

// dropBlockItem 在方块中心生成挖掘掉落物（仅生存模式调用）。
// 掉落物带原版风格的小幅随机水平速度与 0.2 的向上速度。
//
// 潜影盒例外：内容不散落，而是写进掉落物品的 minecraft:container 组件
// （原版 loot_table/blocks/shulker_box 的 copy_components）；空盒不写组件。
// 方块实体在掉落物生成前取走并清空，因此无掉落的破坏路径也不会留下内容。
func (s *Server) dropBlockItem(dim world.Dimension, state uint16, x, y, z int, held item.Stack) {
	contents, shulkerBox := s.takeShulkerBoxContents(dim, state, x, y, z)
	if !s.rules.doTileDrops.Load() {
		return
	}
	var headEntity world.BlockEntity
	hasHeadEntity := false
	isHead := false
	if state != world.AirBlock {
		lut := r2308BlockDropTable()
		if int(state) < len(lut.entries) && lut.entries[state].flags&r2308DropFlagValid != 0 {
			isHead = lut.entries[state].flags&r2308DropFlagPlayerHead != 0
		} else if name, ok := s.blockNameOf(state); ok && isPlayerHeadBlockName(name) {
			isHead = true
		}
	}
	if isHead {
		if w := s.worldFor(dim); w != nil {
			if entity, err := w.BlockEntityAt(x, y, z); err == nil {
				headEntity = entity
				hasHeadEntity = true
			}
		}
	}
	for _, stack := range s.blockLootStacks(state, held) {
		if stack.IsEmpty() {
			continue
		}
		if shulkerBox {
			stack = stack.WithContainerContents(contents)
		}
		if hasHeadEntity {
			stack = attachBlockEntityPlayerProfile(stack, headEntity)
		}
		vx := (float64(s.nextRandom()%1000)/1000 - 0.5) * 0.2
		vz := (float64(s.nextRandom()%1000)/1000 - 0.5) * 0.2
		s.spawnItem(dim, stack, float64(x)+0.5, float64(y)+0.5, float64(z)+0.5, vx, 0.2, vz, itemPickupDelayMining)
	}
}
