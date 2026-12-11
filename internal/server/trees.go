//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 树苗长树（橡木/白桦/云杉的确定性小树）。
//
// 原版对照（1.21.11 服务端）：
//   - SaplingBlock.randomTick：每次随机刻以 nextInt(7) == 0 的概率尝试长树；
//   - SaplingBlock.performBonemeal 直接调用 TreeGrower.growTree；
//   - SaplingBlock.canSurvive：下方方块属于 #minecraft:dirt 标签
//     （泥土/草方块/砂土/灰化土/菌丝体等，见 registry.BlockTagContains）；
//   - 生长的树由 TreeGrower/TrunkPlacer/FoliagePlacer 生成，占用体积内的
//     非空气/非树叶方块会导致生成失败并保留树苗。
//
// 已知近似：
//   - 树形是固定的小型模板，不是原版 worldgen 的 TrunkPlacer/FoliagePlacer
//     组合：橡木/白桦 4..6 根原木 + 团块树冠，云杉 5..7 根原木 + 锥形树冠；
//   - 骨粉 100% 长树，原版橡木/白桦/云杉的骨粉成功率为 45%（未按原版实现
//     随机失败），因此骨粉长树立即生效；
//   - 树叶使用默认状态（distance=7、persistent=false），不执行原版树叶的
//     距离衰减与随机消失逻辑；
//   - 橡木/白桦/云杉的大树变种（2×2 树苗、巨型云杉）未实现。

const (
	saplingOakBlockName    = "minecraft:oak_sapling"
	saplingBirchBlockName  = "minecraft:birch_sapling"
	saplingSpruceBlockName = "minecraft:spruce_sapling"

	// saplingGrowthChanceDenominator 是原版 SaplingBlock.randomTick 的
	// nextInt(7) 判定：每个随机刻 1/7 概率长树。
	saplingGrowthChanceDenominator = 7
	// saplingCanopyRadius 是树冠相对树苗的最大水平偏移（5×5 体积）。
	saplingCanopyRadius = 2
	// saplingBoneMealParticles 是骨粉成功时的世界事件数据值（冒出的粒子数）。
	saplingBoneMealParticles = 15
)

// saplingTreeKind 是树苗对应的树种（决定树形）。
type saplingTreeKind uint8

const (
	saplingOak saplingTreeKind = iota
	saplingBirch
	saplingSpruce
)

// saplingTreeSpec 是树苗对应的树干与树叶方块状态。
type saplingTreeSpec struct {
	kind   saplingTreeKind
	log    uint16
	leaves uint16
}

// saplingTreeSpecFor 返回树苗方块名对应的树种；未实现的树苗返回 false。
func saplingTreeSpecFor(name string) (saplingTreeSpec, bool) {
	var (
		kind              saplingTreeKind
		logName, leafName string
	)
	switch name {
	case saplingOakBlockName:
		kind, logName, leafName = saplingOak, "minecraft:oak_log", "minecraft:oak_leaves"
	case saplingBirchBlockName:
		kind, logName, leafName = saplingBirch, "minecraft:birch_log", "minecraft:birch_leaves"
	case saplingSpruceBlockName:
		kind, logName, leafName = saplingSpruce, "minecraft:spruce_log", "minecraft:spruce_leaves"
	default:
		return saplingTreeSpec{}, false
	}
	logState, ok := registry.BlockStateIDs[logName]
	if !ok {
		return saplingTreeSpec{}, false
	}
	leafState, ok := registry.BlockStateIDs[leafName]
	if !ok {
		return saplingTreeSpec{}, false
	}
	return saplingTreeSpec{kind: kind, log: logState, leaves: leafState}, true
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

// saplingTrunkHeight 返回树干原木数量：橡木/白桦 4..6，云杉 5..7。
func (s *Server) saplingTrunkHeight(kind saplingTreeKind) int {
	base, span := 4, 3
	if kind == saplingSpruce {
		base = 5
	}
	return base + s.nextInt(span)
}

// saplingTreeBlock 是长树时写入的一个方块（相对树苗位置的偏移）。
type saplingTreeBlock struct {
	dx, dy, dz int
	state      uint16
}

// saplingTreeBlocks 按树种生成小树的方块列表：树干从树苗位置向上
// trunkHeight 格原木，树叶是团块（橡木/白桦）或锥形（云杉）树冠。
func saplingTreeBlocks(kind saplingTreeKind, trunkHeight int, log, leaves uint16) []saplingTreeBlock {
	blocks := make([]saplingTreeBlock, 0, trunkHeight+64)
	for dy := 0; dy < trunkHeight; dy++ {
		blocks = append(blocks, saplingTreeBlock{dy: dy, state: log})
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
					blocks = append(blocks, saplingTreeBlock{dx: dx, dy: dy, dz: dz, state: leaves})
				}
			}
		}
		// 云杉树顶再补一格树叶，保持锥形收尖。
		blocks = append(blocks, saplingTreeBlock{dy: top + 1, state: leaves})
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
					blocks = append(blocks, saplingTreeBlock{dx: dx, dy: dy, dz: dz, state: leaves})
				}
			}
		}
		for _, offset := range [5][2]int{{0, 0}, {1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
			blocks = append(blocks, saplingTreeBlock{dx: offset[0], dy: top + 1, dz: offset[1], state: leaves})
		}
	}
	return blocks
}

// saplingTreeReplaceable 报告长树体积内的方块是否可被覆盖：空气或
// #minecraft:leaves 标签内的树叶（原版 TreeGrower 会替换树叶）。
func saplingTreeReplaceable(state uint16) bool {
	if state == world.AirBlock {
		return true
	}
	return registry.BlockTagContains("minecraft:leaves", state)
}

// saplingSoil 报告方块是否为树苗可生长的土壤（原版 SaplingBlock.canSurvive
// 要求下方方块属于 #minecraft:dirt 标签：泥土/草方块/砂土/灰化土等）。
func saplingSoil(state uint16) bool {
	return registry.BlockTagContains("minecraft:dirt", state)
}

// growSaplingTree 把指定位置的树苗长成一棵小树；返回是否成功。
// 长树体积内只允许空气或树叶，否则不生长并保留树苗（原版生成失败时的
// 行为）；成功后树苗被树干底部原木替换，并广播所有改动的方块更新。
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
	current, ok := s.blockNameOf(w.BlockAtNoLoad(x, y, z))
	if !ok || current != name {
		return false
	}
	if !saplingSoil(w.BlockAtNoLoad(x, y-1, z)) {
		return false
	}
	trunkHeight := s.saplingTrunkHeight(spec.kind)
	blocks := saplingTreeBlocks(spec.kind, trunkHeight, spec.log, spec.leaves)
	// 树冠跨 5×5 水平范围：所有涉及区块都必须已加载，避免跨未加载区块
	// 只写入半棵树。
	for dx := -saplingCanopyRadius; dx <= saplingCanopyRadius; dx++ {
		for dz := -saplingCanopyRadius; dz <= saplingCanopyRadius; dz++ {
			if !w.ChunkLoaded(x+dx, z+dz) {
				return false
			}
		}
	}
	for _, block := range blocks {
		by := y + block.dy
		if _, ok := world.SectionIndex(by); !ok {
			return false
		}
		if block.dx == 0 && block.dy == 0 && block.dz == 0 {
			continue // 树干底部即树苗本身
		}
		if !saplingTreeReplaceable(w.BlockAtNoLoad(x+block.dx, by, z+block.dz)) {
			return false
		}
	}
	for _, block := range blocks {
		bx, by, bz := x+block.dx, y+block.dy, z+block.dz
		if w.SetBlockLoaded(bx, by, bz, block.state) {
			s.broadcastBlockUpdate(dim, bx, by, bz, int32(block.state))
		}
	}
	return true
}

// applySaplingBoneMeal 对树苗使用骨粉：立即长树（原版骨粉成功率为 45%，
// 见文件头的已知近似）；成功时广播世界事件 1505 与骨粉音效。
func (s *Server) applySaplingBoneMeal(w *world.World, dim world.Dimension, pos [3]int, name string) bool {
	if !s.growSaplingTree(w, dim, pos[0], pos[1], pos[2], name) {
		return false
	}
	s.broadcastWorldEvent(dim, pos, boneMealGrowthEvent, saplingBoneMealParticles)
	s.playFarmSound(dim, pos[0], pos[1], pos[2], s.soundBoneMealUse, 1, 1)
	return true
}
