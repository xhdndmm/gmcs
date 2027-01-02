//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"sync"

	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 苔藓块骨粉（对照 Minecraft 1.21.11 反编译与数据）。
//
// 原版 1.21.11 的 minecraft:moss_block 由 BonemealableFeaturePlacerBlock 注册
// （旧版本/部分映射中的 MossBlock；Blocks：
// new BonemealableFeaturePlacerBlock(CaveFeatures.MOSS_PATCH_BONEMEAL, ...)）：
//   - isValidBonemealTarget：上方方块是空气；
//   - isBonemealSuccess：恒为 true；
//   - performBonemeal：在 pos.above() 放置 configured_feature
//     minecraft:moss_patch_bonemeal。
//
// minecraft:moss_patch_bonemeal（1.21.11 世界生成数据）：
//
//	type=vegetation_patch, surface=floor, depth=1, vertical_range=5,
//	extra_bottom_block_chance=0, extra_edge_column_chance=0.75,
//	vegetation_chance=0.6, xz_radius=uniform(1,2)（feature 内再 +1，即 2..3），
//	replaceable=#minecraft:moss_replaceable, ground_state=moss_block,
//	vegetation_feature=moss_vegetation。
//
// minecraft:moss_vegetation：
//
//	type=simple_block, to_place=weighted_state_provider：
//	flowering_azalea 4、azalea 7、moss_carpet 25、short_grass 50、
//	tall_grass(half=lower) 10。
//
// 近似（未与原版逐项对齐）：
//   - 原版 isValidBonemealTarget 要求上方是空气；gmcs 保留既有行为，上方被
//     占用时仍执行（既有回归测试依赖此行为）。
//   - 原版 VegetationPatchFeature 会检查地表方块的 canSurvive；这里只按
//     #minecraft:moss_replaceable 标签判断（stone/dirt/grass_block/moss_block
//     等常见地表结果一致）。
//   - 原版用 HashSet 收集植被列，放置顺序不稳定；这里按列扫描顺序放置。
//   - 只处理已加载区块中的列（不触发区块加载/生成）；跨区块边界时未加载
//     的一侧会被跳过。
//   - 植被放置只检查目标格是空气，不逐种复刻 SimpleBlockFeature 的
//     canSurvive（五种候选在苔藓块上均可存活；双格高草仍检查上半格空气）。
//   - 概率用 Server 的 splitmix64 随机源（nextRandomFloat24），不是原版
//     RandomSource.nextFloat 的位模式。
//   - 原版只要 isValidBonemealTarget 成立就消耗骨粉（isBonemealSuccess 恒
//     true）；gmcs 沿用 applyBoneMeal 的返回值语义，仅在世界实际变化时消耗。

const (
	// mossPatchRadiusMin/Max 是 moss_patch_bonemeal 的 xz_radius 取值；
	// VegetationPatchFeature 会在采样结果上再加 1。
	mossPatchRadiusMin = 1
	mossPatchRadiusMax = 2
	// mossPatchVerticalRange 是 vegetation_patch 的 vertical_range。
	mossPatchVerticalRange = 5
	// mossPatchEdgeColumnChance 是 extra_edge_column_chance。
	mossPatchEdgeColumnChance = 0.75
	// mossPatchVegetationChance 是 vegetation_chance。
	mossPatchVegetationChance = 0.6
	// mossVegetationTotalWeight 是 moss_vegetation 权重合计（4+7+25+50+10）。
	mossVegetationTotalWeight = 96
)

// mossVegetationEntry 是 minecraft:moss_vegetation 权重表中的一项。
type mossVegetationEntry struct {
	name   string
	weight int
	// double 表示该植被占上下两格（tall_grass[half=lower]）。
	double bool
}

// mossVegetationTable 按 1.21.11 minecraft:moss_vegetation 的条目与权重排列。
var mossVegetationTable = [...]mossVegetationEntry{
	{name: "minecraft:flowering_azalea", weight: 4},
	{name: "minecraft:azalea", weight: 7},
	{name: "minecraft:moss_carpet", weight: 25},
	{name: "minecraft:short_grass", weight: 50},
	{name: "minecraft:tall_grass", weight: 10, double: true},
}

type resolvedMossVegetation struct {
	state  uint16
	upper  uint16
	weight int
	double bool
	ok     bool
}

var mossCachedStates = sync.OnceValue(func() struct {
	moss   uint16
	mossOK bool
	veg    [len(mossVegetationTable)]resolvedMossVegetation
} {
	var out struct {
		moss   uint16
		mossOK bool
		veg    [len(mossVegetationTable)]resolvedMossVegetation
	}
	out.moss, out.mossOK = registry.BlockStateIDs["minecraft:moss_block"]
	for i, entry := range mossVegetationTable {
		state, ok := registry.BlockStateIDs[entry.name]
		item := resolvedMossVegetation{
			state:  state,
			weight: entry.weight,
			double: entry.double,
			ok:     ok,
		}
		if ok && entry.double {
			if lower, upper, doubleOK := mossTallGrassStates(state); doubleOK {
				item.state = lower
				item.upper = upper
			} else {
				item.ok = false
			}
		}
		out.veg[i] = item
	}
	return out
})

// isMossReplaceable 报告方块状态是否属于 #minecraft:moss_replaceable
// （moss_patch_bonemeal 的 replaceable 标签）。
func isMossReplaceable(state uint16) bool {
	if state == world.AirBlock {
		return false
	}
	return registry.BlockTagContains("minecraft:moss_replaceable", state)
}

// applyMossBoneMeal 执行苔藓块骨粉：等价于在 pos.above() 放置
// minecraft:moss_patch_bonemeal，返回是否改动了世界。
func (s *Server) applyMossBoneMeal(w *world.World, dim world.Dimension, pos [3]int) bool {
	if s == nil || w == nil {
		return false
	}
	cached := mossCachedStates()
	if !cached.mossOK {
		return false
	}
	moss := cached.moss
	originY := pos[1] + 1
	if _, ok := world.SectionIndex(originY); !ok {
		return false
	}
	radiusX := mossPatchRadiusMin + s.nextInt(mossPatchRadiusMax-mossPatchRadiusMin+1) + 1
	radiusZ := mossPatchRadiusMin + s.nextInt(mossPatchRadiusMax-mossPatchRadiusMin+1) + 1
	changed := false
	// 最大半径为 3，(2*3+1)^2 = 49 列，使用栈上缓冲区避免每调用堆分配。
	var vegBuf [49][3]int
	vegetation := vegBuf[:0]
	for dx := -radiusX; dx <= radiusX; dx++ {
		edgeX := dx == -radiusX || dx == radiusX
		for dz := -radiusZ; dz <= radiusZ; dz++ {
			edgeZ := dz == -radiusZ || dz == radiusZ
			if edgeX && edgeZ {
				continue
			}
			// 原版条件：边缘列按 extra_edge_column_chance 保留。
			if (edgeX || edgeZ) && s.nextRandomFloat24() > mossPatchEdgeColumnChance {
				continue
			}
			x, z := pos[0]+dx, pos[2]+dz
			if !w.ChunkLoaded(x, z) {
				continue
			}
			surfaceY, ok := mossPatchSurfaceY(w, x, originY, z)
			if !ok {
				continue
			}
			surface := w.BlockAtNoLoad(x, surfaceY, z)
			if !isMossReplaceable(surface) {
				continue
			}
			if surface != moss {
				if !w.SetBlockLoaded(x, surfaceY, z, moss) {
					continue
				}
				s.broadcastBlockUpdate(dim, x, surfaceY, z, int32(moss))
				changed = true
			}
			vegetation = append(vegetation, [3]int{x, surfaceY + 1, z})
		}
	}
	for _, column := range vegetation {
		if s.nextRandomFloat24() >= mossPatchVegetationChance {
			continue
		}
		state, double, ok := s.mossVegetationState()
		if !ok {
			continue
		}
		if s.placeMossVegetation(w, dim, column, state, double) {
			changed = true
		}
	}
	return changed
}

// mossPatchSurfaceY 复刻 VegetationPatchFeature.placeGroundPatch 的列扫描：
// 从 originY 向下穿过空气最多 vertical_range 格，再向上退回第一个非空气方块
// 之上，返回该列表面的 y。扫描越界时返回 false。
func mossPatchSurfaceY(w *world.World, x, originY, z int) (int, bool) {
	if w == nil {
		return 0, false
	}
	cursorY := originY
	for steps := 0; steps < mossPatchVerticalRange; steps++ {
		if _, ok := world.SectionIndex(cursorY); !ok {
			return 0, false
		}
		if w.BlockAtNoLoad(x, cursorY, z) != world.AirBlock {
			break
		}
		cursorY--
	}
	for steps := 0; steps < mossPatchVerticalRange; steps++ {
		if _, ok := world.SectionIndex(cursorY); !ok {
			return 0, false
		}
		if w.BlockAtNoLoad(x, cursorY, z) == world.AirBlock {
			break
		}
		cursorY++
	}
	surfaceY := cursorY - 1
	if _, ok := world.SectionIndex(surfaceY); !ok {
		return 0, false
	}
	return surfaceY, true
}

// mossVegetationState 按 minecraft:moss_vegetation 的权重抽取一种植被。
func (s *Server) mossVegetationState() (state uint16, double bool, ok bool) {
	roll := s.nextInt(mossVegetationTotalWeight)
	cached := mossCachedStates()
	for _, entry := range cached.veg {
		if roll < entry.weight {
			return entry.state, entry.double, entry.ok
		}
		roll -= entry.weight
	}
	return 0, false, false
}

// mossTallGrassStates 把 tall_grass 的下半格状态换算成上下两格状态。
// blocks.json 中双格植物的两个状态按 upper→lower 排列，默认状态是 lower。
func mossTallGrassStates(lower uint16) (lowerState, upperState uint16, ok bool) {
	if upper, known := registry.BlockStateHalfUpper(lower); !known || upper {
		return 0, 0, false
	}
	r, known := registry.BlockStateRangeOf(lower)
	if !known || r.End-r.Start != 1 {
		return 0, 0, false
	}
	return lower, r.Start, true
}

// placeMossVegetation 在 pos（地表上方的空气格）放置一株 moss_vegetation。
// 返回是否真的放置了方块。
func (s *Server) placeMossVegetation(w *world.World, dim world.Dimension, pos [3]int, state uint16, double bool) bool {
	if s == nil || w == nil {
		return false
	}
	x, y, z := pos[0], pos[1], pos[2]
	if _, ok := world.SectionIndex(y); !ok {
		return false
	}
	if w.BlockAtNoLoad(x, y, z) != world.AirBlock {
		return false
	}
	if !double {
		if !w.SetBlockLoaded(x, y, z, state) {
			return false
		}
		s.broadcastBlockUpdate(dim, x, y, z, int32(state))
		return true
	}
	lower, upper, ok := mossTallGrassStates(state)
	if !ok {
		return false
	}
	if _, ok := world.SectionIndex(y + 1); !ok {
		return false
	}
	if w.BlockAtNoLoad(x, y+1, z) != world.AirBlock {
		return false
	}
	if !w.SetBlockLoaded(x, y, z, lower) {
		return false
	}
	if !w.SetBlockLoaded(x, y+1, z, upper) {
		w.SetBlockLoaded(x, y, z, world.AirBlock)
		return false
	}
	s.broadcastBlockUpdate(dim, x, y, z, int32(lower))
	s.broadcastBlockUpdate(dim, x, y+1, z, int32(upper))
	return true
}
