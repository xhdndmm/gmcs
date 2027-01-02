//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"sync"

	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 巨型蘑菇生长（骨粉催熟红/棕色小蘑菇）。
//
// 原版对照（1.21.11 服务端）：
//   - MushroomPlantBlock.grow（performBonemeal）先移除小蘑菇，再调用
//     HugeMushroomFeature 生成巨型蘑菇；生成失败时恢复小蘑菇；
//   - HugeMushroomFeature 只在空体积内生成：占用体积内的非空气/非树叶方块
//     会让生成失败并保留小蘑菇；
//   - MushroomPlantBlock.canSurvive：下方方块属于 #minecraft:mushroom_grow_block
//     标签（灰化土/菌丝体/菌岩）时不受光照限制；否则属于 #minecraft:dirt
//     标签（泥土/草方块/砂土/灰化土/菌丝体等）时要求光照 < 13。
//
// 已知近似（树/蘑菇模板与空间判定可复用 trees.go 的 growthBlock 系列辅助函数）：
//   - 菌盖是固定模板的阶梯圆盘：棕色蘑菇 4 格菌柄 + 半径 3/2/1 三层菌盖，
//     红色蘑菇 6 格菌柄 + 半径 3/2/2/1 四层菌盖；不是原版
//     HugeMushroomFeature 的逐格随机菌盖；
//   - 不检查光照等级（本仓库没有蘑菇的 canSurvive 实现），只检查下方方块是否
//     属于 #minecraft:dirt 或 #minecraft:mushroom_grow_block 标签；
//   - 体积不足时不生成巨型蘑菇、不消耗骨粉（原版会消耗骨粉）。

const (
	// mushroomBrownBlockName/mushroomRedBlockName 是小蘑菇方块名。
	mushroomBrownBlockName = "minecraft:brown_mushroom"
	mushroomRedBlockName   = "minecraft:red_mushroom"
	// megaMushroomCapLayers 是菌盖的最大层数（模板数组长度）。
	megaMushroomCapLayers = 4
)

// megaMushroomSpec 是小蘑菇对应的巨型蘑菇模板参数。
type megaMushroomSpec struct {
	plant string
	// stem/cap 是菌柄（minecraft:mushroom_stem）与菌盖方块的默认状态。
	stem, cap uint16
	// stemHeight 是菌柄层数（小蘑菇所在层为 dy=0）。
	stemHeight int
	// capRadii 是自下而上的菌盖层半径（格）；0 表示没有该层，整层跳过。
	capRadii      [megaMushroomCapLayers]int
	plantRange    registry.BlockStateRange
	hasPlantRange bool
}

var megaMushroomSpecsCached = sync.OnceValue(func() [2]struct {
	spec megaMushroomSpec
	ok   bool
} {
	var out [2]struct {
		spec megaMushroomSpec
		ok   bool
	}
	out[0].spec, out[0].ok = megaMushroomSpecWithState(
		megaMushroomSpec{plant: mushroomBrownBlockName, stemHeight: 4, capRadii: [megaMushroomCapLayers]int{3, 2, 1}},
		"minecraft:mushroom_stem", "minecraft:brown_mushroom_block")
	out[1].spec, out[1].ok = megaMushroomSpecWithState(
		megaMushroomSpec{plant: mushroomRedBlockName, stemHeight: 6, capRadii: [megaMushroomCapLayers]int{3, 2, 2, 1}},
		"minecraft:mushroom_stem", "minecraft:red_mushroom_block")
	return out
})

// megaMushroomSpecFor 返回小蘑菇方块名对应的巨型蘑菇模板；未支持的小蘑菇
// 返回 false。
func megaMushroomSpecFor(name string) (megaMushroomSpec, bool) {
	specs := megaMushroomSpecsCached()
	switch name {
	case mushroomBrownBlockName:
		return specs[0].spec, specs[0].ok
	case mushroomRedBlockName:
		return specs[1].spec, specs[1].ok
	}
	return megaMushroomSpec{}, false
}

// megaMushroomSpecWithState 填充菌柄/菌盖方块状态；注册表缺失时返回 false。
func megaMushroomSpecWithState(spec megaMushroomSpec, stemName, capName string) (megaMushroomSpec, bool) {
	stem, ok := registry.BlockStateIDs[stemName]
	if !ok {
		return megaMushroomSpec{}, false
	}
	capState, ok := registry.BlockStateIDs[capName]
	if !ok {
		return megaMushroomSpec{}, false
	}
	spec.stem, spec.cap = stem, capState
	if plantState, ok := registry.BlockStateIDs[spec.plant]; ok {
		if r, ok := registry.BlockStateRangeOf(plantState); ok && r.Name == spec.plant {
			spec.plantRange = r
			spec.hasPlantRange = true
		}
	}
	return spec, true
}

// megaMushroomSoil 报告小蘑菇下方是否为可长成巨型蘑菇的方块：原版
// #minecraft:dirt 标签（泥土/草方块/砂土/灰化土/菌丝体等）与
// #minecraft:mushroom_grow_block 标签（灰化土/菌丝体/菌岩）都允许生长。
func megaMushroomSoil(state uint16) bool {
	return leafStateFlags(state)&(r1306LeafFlagIsDirt|r1306LeafFlagIsMushroomGrow) != 0
}

// appendMegaMushroomBlocks appends the fixed mega mushroom template blocks to dst.
func appendMegaMushroomBlocks(dst []growthBlock, spec megaMushroomSpec) []growthBlock {
	for dy := 0; dy < spec.stemHeight; dy++ {
		dst = append(dst, growthBlock{dy: dy, state: spec.stem})
	}
	for i, radius := range spec.capRadii {
		if radius <= 0 {
			continue
		}
		limit := radius*radius + radius
		for dx := -radius; dx <= radius; dx++ {
			for dz := -radius; dz <= radius; dz++ {
				if dx*dx+dz*dz > limit {
					continue // 圆形菌盖外的四角
				}
				dst = append(dst, growthBlock{dx: dx, dy: spec.stemHeight + i, dz: dz, state: spec.cap})
			}
		}
	}
	return dst
}

// megaMushroomBlocks 生成巨型蘑菇的固定模板：1×1 菌柄（stemHeight 层）加
// 逐层收窄的圆形菌盖（去掉四角）。
func megaMushroomBlocks(spec megaMushroomSpec) []growthBlock {
	return appendMegaMushroomBlocks(make([]growthBlock, 0, spec.stemHeight+80), spec)
}

type r1907MegaMushroomTemplate struct {
	blocks []growthBlock
	minDX  int
	maxDX  int
	minDZ  int
	maxDZ  int
	ok     bool
}

var r1907MegaMushroomTemplates = sync.OnceValue(func() [2]r1907MegaMushroomTemplate {
	specs := megaMushroomSpecsCached()
	var out [2]r1907MegaMushroomTemplate
	for i := range specs {
		if !specs[i].ok {
			continue
		}
		blocks := megaMushroomBlocks(specs[i].spec)
		minDX, maxDX, minDZ, maxDZ := growthBlocksExtent(blocks)
		out[i] = r1907MegaMushroomTemplate{
			blocks: blocks,
			minDX:  minDX,
			maxDX:  maxDX,
			minDZ:  minDZ,
			maxDZ:  maxDZ,
			ok:     true,
		}
	}
	return out
})

func r1907MegaMushroomTemplateFor(spec megaMushroomSpec) (r1907MegaMushroomTemplate, bool) {
	tmpls := r1907MegaMushroomTemplates()
	switch spec.plant {
	case mushroomBrownBlockName:
		return tmpls[0], tmpls[0].ok
	case mushroomRedBlockName:
		return tmpls[1], tmpls[1].ok
	default:
		return r1907MegaMushroomTemplate{}, false
	}
}

// growMegaMushroom 把 pos 处的小蘑菇长成巨型蘑菇；返回是否成功。体积内只
// 允许空气或树叶、跨区块范围必须已全部加载，否则保留小蘑菇且不写入任何方块。
func (s *Server) growMegaMushroom(w *world.World, dim world.Dimension, pos [3]int, spec megaMushroomSpec) bool {
	if s == nil || w == nil {
		return false
	}
	if _, ok := world.SectionIndex(pos[1]); !ok {
		return false
	}
	if _, ok := world.SectionIndex(pos[1] - 1); !ok {
		return false
	}
	x, y, z := pos[0], pos[1], pos[2]
	if !w.ChunkLoaded(x, z) {
		return false
	}
	current := w.BlockAtNoLoad(x, y, z)
	if spec.hasPlantRange {
		if current < spec.plantRange.Start || current > spec.plantRange.End {
			return false
		}
	} else if blockNameOfState(current) != spec.plant {
		return false
	}
	var blocks []growthBlock
	var minDX, maxDX, minDZ, maxDZ int
	if tmpl, ok := r1907MegaMushroomTemplateFor(spec); ok && tmpl.blocks[0].state == spec.stem {
		blocks = tmpl.blocks
		minDX, maxDX, minDZ, maxDZ = tmpl.minDX, tmpl.maxDX, tmpl.minDZ, tmpl.maxDZ
	} else {
		var buf [128]growthBlock
		blocks = appendMegaMushroomBlocks(buf[:0], spec)
		minDX, maxDX, minDZ, maxDZ = growthBlocksExtent(blocks)
	}
	if !growthRectLoaded(w, x+minDX, x+maxDX, z+minDZ, z+maxDZ) {
		return false
	}
	if !r1306GrowthBlocksReplaceable(w, x, y, z, blocks, r1306SkipOrigin) {
		return false
	}
	s.growthBlocksWrite(w, dim, x, y, z, blocks)
	return true
}

// applyMushroomBoneMeal 对红/棕色小蘑菇使用骨粉：下方是可生长土壤且巨型蘑菇
// 体积内只有空气/树叶时生成巨型蘑菇；成功时广播世界事件 1505 与骨粉音效。
// 失败时不生成任何方块（返回 false 表示不消耗骨粉）。
func (s *Server) applyMushroomBoneMeal(w *world.World, dim world.Dimension, pos [3]int, name string) bool {
	if s == nil || w == nil {
		return false
	}
	if _, ok := world.SectionIndex(pos[1] - 1); !ok {
		return false
	}
	if w == nil {
		return false
	}
	spec, ok := megaMushroomSpecFor(name)
	if !ok {
		return false
	}
	if !megaMushroomSoil(w.BlockAtNoLoad(pos[0], pos[1]-1, pos[2])) {
		return false
	}
	if !s.growMegaMushroom(w, dim, pos, spec) {
		return false
	}
	// 与其它骨粉作物一致：世界事件 1505 携带 15（冒出的粒子数）。
	s.broadcastWorldEvent(dim, pos, boneMealGrowthEvent, 15)
	s.playFarmSound(dim, pos[0], pos[1], pos[2], s.soundBoneMealUse, 1, 1)
	return true
}
