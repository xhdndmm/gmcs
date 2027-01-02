//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"sync"

	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 树苗长树（橡木/白桦/云杉/丛林/深色橡木的小树与 2×2 巨型树）。
//
// 原版对照（1.21.11 服务端）：
//   - SaplingBlock.randomTick：每次随机刻以 nextInt(7) == 0 的概率尝试长树；
//   - SaplingBlock.performBonemeal 直接调用 TreeGrower.growTree；
//   - SaplingBlock.canSurvive：下方方块属于 #minecraft:dirt 标签
//     （泥土/草方块/砂土/灰化土/菌丝体等，见 registry.BlockTagContains）；
//   - 四个同种树苗摆成 2×2 时优先长成巨型树（橡木/云杉/丛林/深色橡木），
//     单棵树苗长小树；深色橡木没有单树苗的小树变种，单棵树苗不生长；
//   - 生长的树由 TreeGrower/TrunkPlacer/FoliagePlacer 生成，占用体积内的
//     非空气/非树叶方块会导致生成失败并保留树苗。
//
// 已知近似（树形是固定模板，不是原版 worldgen 的 TrunkPlacer/FoliagePlacer
// 组合）：
//   - 小树：橡木/白桦/丛林 4..7 根原木 + 团块树冠，云杉 5..7 根原木 +
//     锥形树冠；丛林小树复用团块树冠，没有原版丛林树的藤蔓；
//   - 2×2 巨型树：{橡木 10..13、云杉 13..16、丛林 14..18、深色橡木 7..9}
//     格高的 2×2 树干 + 圆形分层树冠（最宽 6×6/8×8，裁掉四角）；本环境
//     无法核对原版 2×2 橡木的具体树形，这里按需求实现为 2×2 树干的近似变种；
//   - 巨型丛林树只在树冠下沿挂少量单格藤蔓（up 面吸附），不做原版藤蔓的
//     垂挂、分叉与随机扩散；
//   - 骨粉 100% 长树，原版橡木/白桦/云杉的骨粉成功率为 45%（未按原版实现
//     随机失败），因此骨粉长树立即生效；长树失败时不消耗骨粉（原版会消耗）；
//   - 树叶使用默认状态（distance=7、persistent=false），不执行原版树叶的
//     距离衰减与随机消失逻辑；生成的方块不执行原版的 canSurvive 级联检查。

const (
	saplingOakBlockName     = "minecraft:oak_sapling"
	saplingBirchBlockName   = "minecraft:birch_sapling"
	saplingSpruceBlockName  = "minecraft:spruce_sapling"
	saplingJungleBlockName  = "minecraft:jungle_sapling"
	saplingDarkOakBlockName = "minecraft:dark_oak_sapling"

	// saplingGrowthChanceDenominator 是原版 SaplingBlock.randomTick 的
	// nextInt(7) 判定：每个随机刻 1/7 概率长树。
	saplingGrowthChanceDenominator = 7
	// saplingCanopyRadius 是小树树冠相对树苗的最大水平偏移（5×5 体积）。
	saplingCanopyRadius = 2
	// saplingBoneMealParticles 是骨粉成功时的世界事件数据值（冒出的粒子数）。
	saplingBoneMealParticles = 15
	// sapling2x2Side 是 2×2 巨型树树苗区域的边长。
	sapling2x2Side = 2
)

// saplingTreeKind 是树苗对应的树种（决定树形）。
type saplingTreeKind uint8

const (
	saplingOak saplingTreeKind = iota
	saplingBirch
	saplingSpruce
	saplingJungle
	saplingDarkOak
)

// saplingTreeSpec 是树苗对应的树干与树叶方块状态，以及该树种支持的树形：
// small 单树苗小树、mega 2×2 巨型树（深色橡木只有巨型树，白桦只有小树）。
type saplingTreeSpec struct {
	kind   saplingTreeKind
	log    uint16
	leaves uint16
	small  bool
	mega   bool
}

type r1705TreeTableData struct {
	specs       [5]saplingTreeSpec
	specOK      [5]bool
	saplingRng  [5]registry.BlockStateRange
	saplingOK   [5]bool
	replaceable [1024]uint64
	dirtSoil    [1024]uint64
}

var r1705TreeTables = sync.OnceValue(func() r1705TreeTableData {
	var d r1705TreeTableData
	entries := [5]struct {
		kind     saplingTreeKind
		name     string
		logName  string
		leafName string
		small    bool
		mega     bool
	}{
		{saplingOak, saplingOakBlockName, "minecraft:oak_log", "minecraft:oak_leaves", true, true},
		{saplingBirch, saplingBirchBlockName, "minecraft:birch_log", "minecraft:birch_leaves", true, false},
		{saplingSpruce, saplingSpruceBlockName, "minecraft:spruce_log", "minecraft:spruce_leaves", true, true},
		{saplingJungle, saplingJungleBlockName, "minecraft:jungle_log", "minecraft:jungle_leaves", true, true},
		{saplingDarkOak, saplingDarkOakBlockName, "minecraft:dark_oak_log", "minecraft:dark_oak_leaves", false, true},
	}
	for _, e := range entries {
		logState, logOK := registry.BlockStateIDs[e.logName]
		leafState, leafOK := registry.BlockStateIDs[e.leafName]
		if logOK && leafOK {
			d.specs[e.kind] = saplingTreeSpec{kind: e.kind, log: logState, leaves: leafState, small: e.small, mega: e.mega}
			d.specOK[e.kind] = true
		}
		if def, ok := registry.BlockStateIDs[e.name]; ok {
			if r, ok := registry.BlockStateRangeOf(def); ok {
				d.saplingRng[e.kind] = r
				d.saplingOK[e.kind] = true
			}
		}
	}
	d.replaceable[world.AirBlock>>6] |= 1 << (world.AirBlock & 63)
	for _, def := range registry.BlockStateIDs {
		r, ok := registry.BlockStateRangeOf(def)
		if !ok {
			continue
		}
		for s := int(r.Start); s <= int(r.End); s++ {
			st := uint16(s)
			if registry.BlockTagContains("minecraft:leaves", st) {
				d.replaceable[st>>6] |= 1 << (st & 63)
			}
			if registry.BlockTagContains("minecraft:dirt", st) {
				d.dirtSoil[st>>6] |= 1 << (st & 63)
			}
		}
	}
	return d
})

// saplingTreeSpecFor 返回树苗方块名对应的树种；未实现的树苗返回 false。
func saplingTreeSpecFor(name string) (saplingTreeSpec, bool) {
	var kind saplingTreeKind
	switch name {
	case saplingOakBlockName:
		kind = saplingOak
	case saplingBirchBlockName:
		kind = saplingBirch
	case saplingSpruceBlockName:
		kind = saplingSpruce
	case saplingJungleBlockName:
		kind = saplingJungle
	case saplingDarkOakBlockName:
		kind = saplingDarkOak
	default:
		return saplingTreeSpec{}, false
	}
	t := r1705TreeTables()
	if !t.specOK[kind] {
		return saplingTreeSpec{}, false
	}
	return t.specs[kind], true
}

// isSaplingBlockName 报告方块名是否为已实现长树的树苗。
func isSaplingBlockName(name string) bool {
	_, ok := saplingTreeSpecFor(name)
	return ok
}

// tickSaplingAt 执行一次树苗随机刻（原版 SaplingBlock.randomTick）：
// 每次随机刻 1/7 概率尝试长树，长树失败时保留树苗。
func (s *Server) tickSaplingAt(w *world.World, key containerKey, name string) {
	if s.nextInt(saplingGrowthChanceDenominator) != 0 {
		return
	}
	s.growSaplingTree(w, key.dim, key.x, key.y, key.z, name)
}

// saplingTrunkHeight 返回小树树干原木数量：橡木/白桦 4..6，云杉/丛林 5..7。
func (s *Server) saplingTrunkHeight(kind saplingTreeKind) int {
	base, span := 4, 3
	if kind == saplingSpruce || kind == saplingJungle {
		base = 5
	}
	return base + s.nextInt(span)
}

// growthBlock 是一次树木/巨型蘑菇生长写入的一个方块（相对生长起点的偏移）。
type growthBlock struct {
	dx, dy, dz int
	state      uint16
}

// saplingTreeBlocks 按树种生成小树的方块列表：树干从树苗位置向上
// trunkHeight 格原木，树叶是团块（橡木/白桦/丛林）或锥形（云杉）树冠。
func saplingTreeBlocks(kind saplingTreeKind, trunkHeight int, log, leaves uint16) []growthBlock {
	blocks := make([]growthBlock, 0, trunkHeight+64)
	for dy := 0; dy < trunkHeight; dy++ {
		blocks = append(blocks, growthBlock{dy: dy, state: log})
	}
	top := trunkHeight - 1
	if kind == saplingSpruce {
		// 锥形树冠：自树顶向下逐层加宽，最宽处 5×5（去掉四角），
		// 树干顶端一层为 3×3，树顶再补一格树叶。
		for dy := 1; dy <= top; dy++ {
			radius := 1
			if top-dy >= 3 {
				radius = 2
			}
			for dx := -radius; dx <= radius; dx++ {
				for dz := -radius; dz <= radius; dz++ {
					if dx == 0 && dz == 0 {
						continue // 树干占位
					}
					if radius == 2 && (dx == 2 || dx == -2) && (dz == 2 || dz == -2) {
						continue // 去掉 5×5 层四角
					}
					blocks = append(blocks, growthBlock{dx: dx, dy: dy, dz: dz, state: leaves})
				}
			}
		}
		// 云杉树顶再补一格树叶，保持锥形收尖。
		blocks = append(blocks, growthBlock{dy: top + 1, state: leaves})
	} else {
		// 团块树冠：树顶下两层 5×5（去掉四角），树干顶端一层十字，
		// 树顶上方再补一层十字树叶。
		for dy := top - 2; dy <= top; dy++ {
			radius := 2
			if dy >= top {
				radius = 1
			}
			for dx := -radius; dx <= radius; dx++ {
				for dz := -radius; dz <= radius; dz++ {
					if dx == 0 && dz == 0 {
						continue // 树干占位
					}
					if radius == 2 && (dx == 2 || dx == -2) && (dz == 2 || dz == -2) {
						continue // 去掉 5×5 层四角
					}
					if radius == 1 && dx != 0 && dz != 0 {
						continue // 窄层只保留十字
					}
					blocks = append(blocks, growthBlock{dx: dx, dy: dy, dz: dz, state: leaves})
				}
			}
		}
		for _, offset := range [5][2]int{{0, 0}, {1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
			blocks = append(blocks, growthBlock{dx: offset[0], dy: top + 1, dz: offset[1], state: leaves})
		}
	}
	return blocks
}

func r1705AppendSmallTreeBlocks(dst []growthBlock, kind saplingTreeKind, trunkHeight int, log, leaves uint16) []growthBlock {
	blocks := dst
	for dy := 0; dy < trunkHeight; dy++ {
		blocks = append(blocks, growthBlock{dy: dy, state: log})
	}
	top := trunkHeight - 1
	if kind == saplingSpruce {
		// 锥形树冠：自树顶向下逐层加宽，最宽处 5×5（去掉四角），
		// 树干顶端一层为 3×3，树顶再补一格树叶。
		for dy := 1; dy <= top; dy++ {
			radius := 1
			if top-dy >= 3 {
				radius = 2
			}
			for dx := -radius; dx <= radius; dx++ {
				for dz := -radius; dz <= radius; dz++ {
					if dx == 0 && dz == 0 {
						continue // 树干占位
					}
					if radius == 2 && (dx == 2 || dx == -2) && (dz == 2 || dz == -2) {
						continue // 去掉 5×5 层四角
					}
					blocks = append(blocks, growthBlock{dx: dx, dy: dy, dz: dz, state: leaves})
				}
			}
		}
		// 云杉树顶再补一格树叶，保持锥形收尖。
		blocks = append(blocks, growthBlock{dy: top + 1, state: leaves})
	} else {
		// 团块树冠：树顶下两层 5×5（去掉四角），树干顶端一层十字，
		// 树顶上方再补一层十字树叶。
		for dy := top - 2; dy <= top; dy++ {
			radius := 2
			if dy >= top {
				radius = 1
			}
			for dx := -radius; dx <= radius; dx++ {
				for dz := -radius; dz <= radius; dz++ {
					if dx == 0 && dz == 0 {
						continue // 树干占位
					}
					if radius == 2 && (dx == 2 || dx == -2) && (dz == 2 || dz == -2) {
						continue // 去掉 5×5 层四角
					}
					if radius == 1 && dx != 0 && dz != 0 {
						continue // 窄层只保留十字
					}
					blocks = append(blocks, growthBlock{dx: dx, dy: dy, dz: dz, state: leaves})
				}
			}
		}
		for _, offset := range [5][2]int{{0, 0}, {1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
			blocks = append(blocks, growthBlock{dx: offset[0], dy: top + 1, dz: offset[1], state: leaves})
		}
	}
	return blocks
}

func r1306AppendSaplingTreeBlocks(dst []growthBlock, kind saplingTreeKind, trunkHeight int, log, leaves uint16) []growthBlock {
	return r1705AppendSmallTreeBlocks(dst, kind, trunkHeight, log, leaves)
}

func r1306AppendSaplingMegaTreeBlocks(dst []growthBlock, kind saplingTreeKind, trunkHeight int, log, leaves uint16) []growthBlock {
	return append(dst, saplingMegaTreeBlocks(kind, trunkHeight, log, leaves)...)
}

// growthReplaceable 报告生长体积内的方块是否可被覆盖：空气或
// #minecraft:leaves 标签内的树叶（原版 TreeGrower/HugeMushroomFeature 会
// 替换树叶）。
func growthReplaceable(state uint16) bool {
	if state == world.AirBlock {
		return true
	}
	t := r1705TreeTables()
	return t.replaceable[state>>6]&(1<<(state&63)) != 0
}

// saplingSoil 报告方块是否为树苗可生长的土壤（原版 SaplingBlock.canSurvive
// 要求下方方块属于 #minecraft:dirt 标签：泥土/草方块/砂土/灰化土等）。
func saplingSoil(state uint16) bool {
	if state == world.AirBlock {
		return false
	}
	t := r1705TreeTables()
	return t.dirtSoil[state>>6]&(1<<(state&63)) != 0
}

// saplingMegaTrunkHeight 返回 2×2 巨型树的树干层数（含树苗所在层）：
// 橡木 10..13、云杉 13..16、丛林 14..18、深色橡木 7..9。
func (s *Server) saplingMegaTrunkHeight(kind saplingTreeKind) int {
	base, span := 10, 4
	switch kind {
	case saplingSpruce:
		base, span = 13, 4
	case saplingJungle:
		base, span = 14, 5
	case saplingDarkOak:
		base, span = 7, 3
	}
	return base + s.nextInt(span)
}

// isMegaTrunkOffset 报告相对 2×2 区域西北角的 (dx,dz) 是否落在树干截面上。
func isMegaTrunkOffset(dx, dz int) bool {
	return dx >= 0 && dx < sapling2x2Side && dz >= 0 && dz < sapling2x2Side
}

// appendMegaTrunk 追加 2×2 树干：四根原木柱，自 dy=0（树苗所在层）向上
// trunkHeight 层。
func appendMegaTrunk(blocks []growthBlock, trunkHeight int, log uint16) []growthBlock {
	for dy := 0; dy < trunkHeight; dy++ {
		for dx := 0; dx < sapling2x2Side; dx++ {
			for dz := 0; dz < sapling2x2Side; dz++ {
				blocks = append(blocks, growthBlock{dx: dx, dy: dy, dz: dz, state: log})
			}
		}
	}
	return blocks
}

// appendMegaCanopyLayer 追加一层树叶：以 2×2 树干中心为圆心的圆盘，半径
// radius 格，圆盘外的方块（四角）被裁掉。dy 落在树干范围内时跳过树干截面，
// 避免树叶覆盖原木。radius < 2 的圆盘完全落在树干内，不追加树叶。
func appendMegaCanopyLayer(blocks []growthBlock, dy, radius, trunkHeight int, leaves uint16) []growthBlock {
	if radius < 2 {
		return blocks
	}
	limit := (2*radius + 1) * (2*radius + 1)
	for dx := 1 - radius; dx <= radius; dx++ {
		for dz := 1 - radius; dz <= radius; dz++ {
			dxc, dzc := 2*dx-1, 2*dz-1
			if dxc*dxc+dzc*dzc > limit {
				continue // 圆盘外的四角
			}
			if dy < trunkHeight && isMegaTrunkOffset(dx, dz) {
				continue // 树干截面
			}
			blocks = append(blocks, growthBlock{dx: dx, dy: dy, dz: dz, state: leaves})
		}
	}
	return blocks
}

// appendMegaCanopyCap 在 dy 层追加 2×2 树叶封顶（巨型树的树尖）。
func appendMegaCanopyCap(blocks []growthBlock, dy int, leaves uint16) []growthBlock {
	for dx := 0; dx < sapling2x2Side; dx++ {
		for dz := 0; dz < sapling2x2Side; dz++ {
			blocks = append(blocks, growthBlock{dx: dx, dy: dy, dz: dz, state: leaves})
		}
	}
	return blocks
}

// megaOakBlocks 是 2×2 巨型橡木的固定模板：2×2 树干 + 5 层圆形树冠
// （最宽 6×6）+ 2×2 树尖。
func megaOakBlocks(trunkHeight int, log, leaves uint16) []growthBlock {
	blocks := appendMegaTrunk(nil, trunkHeight, log)
	top := trunkHeight - 1
	for i, radius := range [...]int{2, 3, 3, 3, 2} {
		blocks = appendMegaCanopyLayer(blocks, top-4+i, radius, trunkHeight, leaves)
	}
	return appendMegaCanopyCap(blocks, top+1, leaves)
}

// megaSpruceBlocks 是 2×2 巨型云杉的固定模板：2×2 树干 + 自树顶向下
// 逐层加宽、隔层收窄的分层锥形树冠（最宽 8×8）+ 2×2 树尖。
func megaSpruceBlocks(trunkHeight int, log, leaves uint16) []growthBlock {
	blocks := appendMegaTrunk(nil, trunkHeight, log)
	top := trunkHeight - 1
	for d := 0; d <= 8; d++ {
		radius := 2 + d/3
		if d%2 == 1 && radius > 2 {
			radius-- // 隔层收窄，形成原版巨型云杉的分层锥形轮廓
		}
		blocks = appendMegaCanopyLayer(blocks, top-d, radius, trunkHeight, leaves)
	}
	return appendMegaCanopyCap(blocks, top+1, leaves)
}

// megaJungleBlocks 是 2×2 巨型丛林树的固定模板：更高的 2×2 树干 + 4 层宽
// 树冠 + 2×2 树尖，树冠下沿挂少量单格藤蔓（近似）。vine 为 0 时不挂藤蔓。
func megaJungleBlocks(trunkHeight int, log, leaves, vine uint16) []growthBlock {
	blocks := appendMegaTrunk(nil, trunkHeight, log)
	top := trunkHeight - 1
	for i, radius := range [...]int{3, 3, 2, 2} {
		blocks = appendMegaCanopyLayer(blocks, top-3+i, radius, trunkHeight, leaves)
	}
	blocks = appendMegaCanopyCap(blocks, top+1, leaves)
	if vine == 0 {
		return blocks
	}
	// 藤蔓挂在树冠最下层（top-3）的正下方，up 面吸附上方树叶。
	for _, off := range [4][2]int{{-2, 0}, {2, 1}, {0, -2}, {1, 2}} {
		blocks = append(blocks, growthBlock{dx: off[0], dy: top - 4, dz: off[1], state: vine})
	}
	return blocks
}

// megaDarkOakBlocks 是 2×2 深色橡木的固定模板：较矮的 2×2 树干 + 4 层
// 宽树冠（最宽 8×8）+ 2×2 树尖。
func megaDarkOakBlocks(trunkHeight int, log, leaves uint16) []growthBlock {
	blocks := appendMegaTrunk(nil, trunkHeight, log)
	top := trunkHeight - 1
	for i, radius := range [...]int{4, 4, 3, 2} {
		blocks = appendMegaCanopyLayer(blocks, top-2+i, radius, trunkHeight, leaves)
	}
	return appendMegaCanopyCap(blocks, top+2, leaves)
}

// saplingMegaTreeBlocks 按树种生成 2×2 巨型树的方块列表；偏移相对 2×2
// 树苗区域的西北角（dx/dz 为 0..1 的偏移是树干截面）。白桦没有巨型树变种，
// 返回空列表。
func saplingMegaTreeBlocks(kind saplingTreeKind, trunkHeight int, log, leaves uint16) []growthBlock {
	switch kind {
	case saplingOak:
		return megaOakBlocks(trunkHeight, log, leaves)
	case saplingSpruce:
		return megaSpruceBlocks(trunkHeight, log, leaves)
	case saplingJungle:
		vine, _ := vineStateWithMask(vineFaceUp)
		return megaJungleBlocks(trunkHeight, log, leaves, vine)
	case saplingDarkOak:
		return megaDarkOakBlocks(trunkHeight, log, leaves)
	}
	return nil
}

// sapling2x2Origin 返回包含 (x,y,z) 处树苗的 2×2 同种树苗区域的西北角
// （最小 x/z 角）；找不到时返回 false。
func sapling2x2Origin(w *world.World, x, y, z int, name string) (ox, oz int, ok bool) {
	for dx := -1; dx <= 0; dx++ {
		for dz := -1; dz <= 0; dz++ {
			if sapling2x2Patch(w, x+dx, y, z+dz, name) {
				return x + dx, z + dz, true
			}
		}
	}
	return 0, 0, false
}

// sapling2x2Patch 报告以 (x,z) 为西北角的 2×2 区域是否都是同种树苗：四格
// 必须同种、同一 y、所在区块已加载且下方都是可生长土壤（原版
// SaplingGenerator 的 2×2 大树判定只检查树苗排布，空间另行检查）。
func sapling2x2Patch(w *world.World, x, y, z int, name string) bool {
	if w == nil {
		return false
	}
	if _, ok := world.SectionIndex(y); !ok {
		return false
	}
	if _, ok := world.SectionIndex(y - 1); !ok {
		return false
	}
	spec, ok := saplingTreeSpecFor(name)
	if !ok {
		return false
	}
	t := r1705TreeTables()
	if !t.saplingOK[spec.kind] {
		return false
	}
	rng := t.saplingRng[spec.kind]
	for dx := 0; dx < sapling2x2Side; dx++ {
		for dz := 0; dz < sapling2x2Side; dz++ {
			px, pz := x+dx, z+dz
			if !w.ChunkLoaded(px, pz) {
				return false
			}
			st := w.BlockAtNoLoad(px, y, pz)
			if st < rng.Start || st > rng.End {
				return false
			}
			if !saplingSoil(w.BlockAtNoLoad(px, y-1, pz)) {
				return false
			}
		}
	}
	return true
}

// growthRectLoaded 报告 x ∈ [x1,x2]、z ∈ [z1,z2] 矩形内所有区块是否都已加载。
// 生长体积跨未加载区块时拒绝生长，避免只写入半棵树/半个菌盖。
func growthRectLoaded(w *world.World, x1, x2, z1, z2 int) bool {
	if w == nil {
		return false
	}
	for x := x1; x <= x2; x++ {
		for z := z1; z <= z2; z++ {
			if !w.ChunkLoaded(x, z) {
				return false
			}
		}
	}
	return true
}

// growthBlocksExtent 返回模板方块列表的相对水平范围（调用者保证非空）。
func growthBlocksExtent(blocks []growthBlock) (minDX, maxDX, minDZ, maxDZ int) {
	minDX, maxDX = blocks[0].dx, blocks[0].dx
	minDZ, maxDZ = blocks[0].dz, blocks[0].dz
	for _, block := range blocks[1:] {
		switch {
		case block.dx < minDX:
			minDX = block.dx
		case block.dx > maxDX:
			maxDX = block.dx
		}
		switch {
		case block.dz < minDZ:
			minDZ = block.dz
		case block.dz > maxDZ:
			maxDZ = block.dz
		}
	}
	return minDX, maxDX, minDZ, maxDZ
}

// growthBlocksReplaceable 报告模板内（skip 返回 true 的位置除外）是否都可
// 被覆盖：空气或树叶，并且都在世界高度范围内。skip 为 nil 时不跳过任何位置。
func growthBlocksReplaceable(w *world.World, x, y, z int, blocks []growthBlock, skip func(growthBlock) bool) bool {
	for _, block := range blocks {
		if skip != nil && skip(block) {
			continue
		}
		by := y + block.dy
		if _, ok := world.SectionIndex(by); !ok {
			return false
		}
		if !growthReplaceable(w.BlockAtNoLoad(x+block.dx, by, z+block.dz)) {
			return false
		}
	}
	return true
}

// growthBlocksWrite 写入模板方块，并为每个改动的方块广播方块更新。
func (s *Server) growthBlocksWrite(w *world.World, dim world.Dimension, x, y, z int, blocks []growthBlock) {
	for _, block := range blocks {
		bx, by, bz := x+block.dx, y+block.dy, z+block.dz
		if w.SetBlockLoaded(bx, by, bz, block.state) {
			s.broadcastBlockUpdate(dim, bx, by, bz, int32(block.state))
		}
	}
}

// growSaplingTree 把指定位置的树苗长成一棵树；返回是否成功。四个同种树苗
// 摆成 2×2 时优先长成巨型树（见 growMegaSaplingTree），否则单棵树苗长小树
// （深色橡木没有小树变种，单棵树苗不生长）。生长体积内只允许空气或树叶，
// 否则不生长并保留树苗（原版生成失败时的行为）；成功后树苗被树干底部原木
// 替换，并广播所有改动的方块更新。
func (s *Server) growSaplingTree(w *world.World, dim world.Dimension, x, y, z int, name string) bool {
	if w == nil {
		return false
	}
	spec, ok := saplingTreeSpecFor(name)
	if !ok {
		return false
	}
	if !w.ChunkLoaded(x, z) {
		return false
	}
	t := r1705TreeTables()
	if !t.saplingOK[spec.kind] {
		return false
	}
	rng := t.saplingRng[spec.kind]
	st := w.BlockAtNoLoad(x, y, z)
	if st < rng.Start || st > rng.End {
		return false
	}
	if !saplingSoil(w.BlockAtNoLoad(x, y-1, z)) {
		return false
	}
	// 2×2 树苗排布优先长成巨型树：空间不足时整组树苗保留，不退化成小树
	// （与骨粉/随机刻失败时保留树苗的行为一致）。
	if spec.mega {
		if ox, oz, ok := sapling2x2Origin(w, x, y, z, name); ok {
			return s.growMegaSaplingTree(w, dim, ox, y, oz, spec)
		}
	}
	if !spec.small {
		return false
	}
	trunkHeight := s.saplingTrunkHeight(spec.kind)
	var stackBuf [128]growthBlock
	blocks := r1705AppendSmallTreeBlocks(stackBuf[:0], spec.kind, trunkHeight, spec.log, spec.leaves)
	if !growthRectLoaded(w, x-saplingCanopyRadius, x+saplingCanopyRadius, z-saplingCanopyRadius, z+saplingCanopyRadius) {
		return false
	}
	if !growthBlocksReplaceable(w, x, y, z, blocks, func(block growthBlock) bool {
		return block.dx == 0 && block.dy == 0 && block.dz == 0 // 树干底部即树苗本身
	}) {
		return false
	}
	s.growthBlocksWrite(w, dim, x, y, z, blocks)
	return true
}

// growMegaSaplingTree 把 (x,y,z) 处 2×2 的同种树苗长成一棵巨型树；返回是否
// 成功。体积内只允许空气或树叶、跨区块范围必须已全部加载，否则四格树苗
// 全部保留。
func (s *Server) growMegaSaplingTree(w *world.World, dim world.Dimension, x, y, z int, spec saplingTreeSpec) bool {
	trunkHeight := s.saplingMegaTrunkHeight(spec.kind)
	blocks := saplingMegaTreeBlocks(spec.kind, trunkHeight, spec.log, spec.leaves)
	if len(blocks) == 0 {
		return false
	}
	minDX, maxDX, minDZ, maxDZ := growthBlocksExtent(blocks)
	if !growthRectLoaded(w, x+minDX, x+maxDX, z+minDZ, z+maxDZ) {
		return false
	}
	if !growthBlocksReplaceable(w, x, y, z, blocks, func(block growthBlock) bool {
		return block.dy == 0 && isMegaTrunkOffset(block.dx, block.dz) // 树苗本身
	}) {
		return false
	}
	s.growthBlocksWrite(w, dim, x, y, z, blocks)
	return true
}

// applySaplingBoneMeal 对树苗使用骨粉：立即长树（原版骨粉成功率为 45%，
// 见文件头的已知近似）；成功时广播世界事件 1505 与骨粉音效。
// saplingBoneMealSuccessPercent 是原版 SaplingBlock.isBonemealSuccess 的
// 45% 成功率（无论本次是否长成树，骨粉都会被消耗并播放粒子与音效）。
const saplingBoneMealSuccessPercent = 45

func (s *Server) applySaplingBoneMeal(w *world.World, dim world.Dimension, pos [3]int, name string) bool {
	if w == nil {
		return false
	}
	if _, ok := saplingTreeSpecFor(name); !ok {
		return false
	}
	if s.nextInt(100) < saplingBoneMealSuccessPercent {
		s.growSaplingTree(w, dim, pos[0], pos[1], pos[2], name)
	}
	s.broadcastWorldEvent(dim, pos, boneMealGrowthEvent, saplingBoneMealParticles)
	s.playFarmSound(dim, pos[0], pos[1], pos[2], s.soundBoneMealUse, 1, 1)
	return true
}
