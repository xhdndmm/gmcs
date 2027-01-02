//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"sync"

	"gmcs/internal/item"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 特殊依附方块的支撑传播（原版 1.21.11 反编译依据）：
//
//   - 洞穴藤蔓（CaveVinesBlock / CaveVinesPlantBlock，反编译 eap/eaq 继承
//     GrowingPlantHeadBlock edl / GrowingPlantBodyBlock edk / GrowingPlantBlock
//     edj）：canSurvive 要求上方一格是 cave_vines/cave_vines_plant，或上方
//     方块朝下的面足够坚固（isFaceSturdy(level, above, DOWN)）。上方失去
//     支撑后整条藤蔓链逐格破坏并掉落（带浆果的只掉发光浆果）。
//   - 大滴水叶（BigDripleafBlock dzn）：canSurvive 要求下方是 big_dripleaf、
//     big_dripleaf_stem 或方块标签 minecraft:big_dripleaf_placeable。
//   - 大滴水叶茎（BigDripleafStemBlock dzo）：canSurvive 要求下方是茎或
//     big_dripleaf_placeable，且上方是茎或大滴水叶叶片。失去任一端支撑时
//     整列茎/叶按相邻关系逐格破坏并掉落（茎无对应物品，不产生掉落）。
//
// gmcs 的方块更新没有逐方块 updateShape 的延迟计划刻，沿用本仓库其他依附
// 方块（火把/梯子/甘蔗等）的即时移除语义，在方块更新后检查相邻链。

const (
	bigDripleafStemBlockName  = "minecraft:big_dripleaf_stem"
	bigDripleafPlaceableTag   = "minecraft:big_dripleaf_placeable"
	maxSpecialSupportChainLen = 256
)

var specialSupportRanges = sync.OnceValue(func() struct {
	caveVines [2]registry.BlockStateRange
	dripleaf  registry.BlockStateRange
	stem      registry.BlockStateRange
} {
	var out struct {
		caveVines [2]registry.BlockStateRange
		dripleaf  registry.BlockStateRange
		stem      registry.BlockStateRange
	}
	if def, ok := registry.BlockStateIDs[caveVinesBlockName]; ok {
		if r, ok := registry.BlockStateRangeOf(def); ok {
			out.caveVines[0] = r
		}
	}
	if def, ok := registry.BlockStateIDs[caveVinesPlantBlockName]; ok {
		if r, ok := registry.BlockStateRangeOf(def); ok {
			out.caveVines[1] = r
		}
	}
	if def, ok := registry.BlockStateIDs[bigDripleafBlockName]; ok {
		if r, ok := registry.BlockStateRangeOf(def); ok {
			out.dripleaf = r
		}
	}
	if def, ok := registry.BlockStateIDs[bigDripleafStemBlockName]; ok {
		if r, ok := registry.BlockStateRangeOf(def); ok {
			out.stem = r
		}
	}
	return out
})

func isCaveVinesState(state uint16) bool {
	if state == world.AirBlock {
		return false
	}
	ranges := specialSupportRanges().caveVines
	for _, r := range ranges {
		if r.Name != "" && state >= r.Start && state <= r.End {
			return true
		}
	}
	return false
}

func bigDripleafNameOfState(state uint16) (string, bool) {
	if state == world.AirBlock {
		return "", false
	}
	ranges := specialSupportRanges()
	if ranges.dripleaf.Name != "" && state >= ranges.dripleaf.Start && state <= ranges.dripleaf.End {
		return bigDripleafBlockName, true
	}
	if ranges.stem.Name != "" && state >= ranges.stem.Start && state <= ranges.stem.End {
		return bigDripleafStemBlockName, true
	}
	return "", false
}

// updateSpecialSupportAround 在任意方块变更后检查洞穴藤蔓与大滴水叶的支撑。
func (s *Server) updateSpecialSupportAround(dim world.Dimension, x, y, z int) {
	if s == nil {
		return
	}
	if _, ok := world.SectionIndex(y); !ok {
		return
	}
	w := s.worldFor(dim)
	if w == nil {
		return
	}
	// 洞穴藤蔓挂在变更格下方；变更格本身若是藤蔓，下方一格同样受影响。
	if _, ok := world.SectionIndex(y - 1); ok {
		s.updateCaveVinesBelow(w, dim, x, y-1, z)
	}
	// 大滴水叶/茎的支撑来自上下相邻格：变更格可能托住上方茎/叶，也可能
	// 作为上方叶片托住下方茎，因此上下各检查一次。
	if _, ok := world.SectionIndex(y - 1); ok {
		s.updateBigDripleafChain(w, dim, x, y-1, z)
	}
	if _, ok := world.SectionIndex(y + 1); ok {
		s.updateBigDripleafChain(w, dim, x, y+1, z)
	}
	// 大滴水叶红石信号：邻居变化后若获得信号则立即复位倾斜（neighborChanged）。
	for _, off := range neighborOffsets6 {
		nx, ny, nz := x+off[0], y+off[1], z+off[2]
		if _, ok := world.SectionIndex(ny); !ok {
			continue
		}
		state := w.BlockAtNoLoad(nx, ny, nz)
		if state == world.AirBlock {
			continue
		}
		if _, ok := bigDripleafTiltOf(state); !ok {
			continue
		}
		if s.bestNeighborSignal(w, [3]int{nx, ny, nz}) > 0 {
			s.resetBigDripleafTilt(w, dim, [3]int{nx, ny, nz}, state)
		}
	}
	// 滴水石锥：上方一格可能是朝上石笋（下方支撑被改），下方一格可能是
	// 朝下石钟乳（上方支撑被改）。
	s.updatePointedDripstoneSupportAround(dim, x, y, z)
}

// sturdyBottomFace 近似原版 BlockState.isFaceSturdy(level, pos, DOWN)：
// 方块碰撞形状的底面完整覆盖 16×16。常见完整方块、底半砖等返回 true。
func sturdyBottomFace(state uint16) bool {
	if state == world.AirBlock {
		return false
	}
	for _, box := range registry.BlockStateShape(state) {
		if box.X1 == 0 && box.X2 == 16 && box.Z1 == 0 && box.Z2 == 16 && box.Y1 == 0 {
			return true
		}
	}
	return false
}

// caveVinesCanSurvive 对应 GrowingPlantBlock.canSurvive（edj）：上方方块必须
// 是同族洞穴藤蔓或具有完整底面支撑。
func caveVinesCanSurvive(w *world.World, x, y, z int) bool {
	if w == nil {
		return false
	}
	if _, ok := world.SectionIndex(y + 1); !ok {
		return false
	}
	above := w.BlockAtNoLoad(x, y+1, z)
	if above == world.AirBlock {
		return false
	}
	if isCaveVinesState(above) {
		return true
	}
	return sturdyBottomFace(above)
}

// removeUnsupportedBlock 移除失去支撑的方块、结算掉落并广播更新。
// 沿用 dropUnsupportedAttachedBlocks 的约定：含水方块失去支撑时保留水源。
func (s *Server) removeUnsupportedBlock(w *world.World, dim world.Dimension, x, y, z int, state uint16) bool {
	if s == nil || w == nil {
		return false
	}
	if _, ok := world.SectionIndex(y); !ok {
		return false
	}
	next := uint16(world.AirBlock)
	if registry.IsWaterloggedState(state) {
		if water, ok := registry.BlockStateIDs[waterBlockName]; ok {
			next = water
		}
	}
	if !w.SetBlockLoaded(x, y, z, next) {
		return false
	}
	s.dropBlockItem(dim, state, x, y, z, item.Empty())
	s.broadcastBlockUpdate(dim, x, y, z, int32(next))
	return true
}

// updateCaveVinesBelow 从 (x, startY, z) 向下检查洞穴藤蔓链：一段失去支撑
// 即移除并继续检查下一段；一旦某段仍受支撑，更下方（以上方藤蔓为支撑）都
// 不会受影响。
func (s *Server) updateCaveVinesBelow(w *world.World, dim world.Dimension, x, startY, z int) {
	if s == nil || w == nil {
		return
	}
	if _, ok := world.SectionIndex(startY); !ok {
		return
	}
	for steps, y := 0, startY; y >= world.WorldMinY && steps < maxSpecialSupportChainLen; steps, y = steps+1, y-1 {
		if _, ok := world.SectionIndex(y); !ok {
			return
		}
		state := w.BlockAtNoLoad(x, y, z)
		if !isCaveVinesState(state) {
			return
		}
		if caveVinesCanSurvive(w, x, y, z) {
			return
		}
		if !s.removeUnsupportedBlock(w, dim, x, y, z, state) {
			return
		}
	}
}

// bigDripleafCanSurvive 对应 BigDripleafBlock/BigDripleafStemBlock 的
// canSurvive（dzn/dzo）。
func bigDripleafCanSurvive(w *world.World, x, y, z int, name string) bool {
	if w == nil {
		return false
	}
	if _, ok := world.SectionIndex(y - 1); !ok {
		return false
	}
	below := w.BlockAtNoLoad(x, y-1, z)
	if below == world.AirBlock {
		return false
	}
	belowName, _ := bigDripleafNameOfState(below)
	if name == bigDripleafBlockName {
		return belowName == bigDripleafBlockName ||
			belowName == bigDripleafStemBlockName ||
			registry.BlockTagContains(bigDripleafPlaceableTag, below)
	}
	// big_dripleaf_stem：下方必须是茎或可种植方块，且上方必须是茎或叶片。
	if belowName != bigDripleafStemBlockName &&
		!registry.BlockTagContains(bigDripleafPlaceableTag, below) {
		return false
	}
	if _, ok := world.SectionIndex(y + 1); !ok {
		return false
	}
	above := w.BlockAtNoLoad(x, y+1, z)
	aboveName, ok := bigDripleafNameOfState(above)
	return ok && (aboveName == bigDripleafStemBlockName || aboveName == bigDripleafBlockName)
}

// updateBigDripleafChain 从 (x, seedY, z) 找出同列连续的大滴水叶/茎链，
// 反复移除不满足 canSurvive 的方块直到稳定（上下任一端移除都可能使整列失效）。
func (s *Server) updateBigDripleafChain(w *world.World, dim world.Dimension, x, seedY, z int) {
	if s == nil || w == nil {
		return
	}
	nameOf := func(y int) (string, uint16, bool) {
		if _, ok := world.SectionIndex(y); !ok {
			return "", 0, false
		}
		state := w.BlockAtNoLoad(x, y, z)
		name, ok := bigDripleafNameOfState(state)
		if !ok {
			return "", state, false
		}
		return name, state, true
	}
	if _, _, ok := nameOf(seedY); !ok {
		return
	}
	lo, hi := seedY, seedY
	for y := seedY - 1; y >= world.WorldMinY && hi-lo < maxSpecialSupportChainLen; y-- {
		if _, _, ok := nameOf(y); !ok {
			break
		}
		lo = y
	}
	for y := seedY + 1; y < world.WorldMinY+world.WorldHeight && hi-lo < maxSpecialSupportChainLen; y++ {
		if _, _, ok := nameOf(y); !ok {
			break
		}
		hi = y
	}
	for pass := 0; pass <= hi-lo; pass++ {
		changed := false
		for y := lo; y <= hi; y++ {
			name, state, ok := nameOf(y)
			if !ok {
				continue
			}
			if bigDripleafCanSurvive(w, x, y, z, name) {
				continue
			}
			if s.removeUnsupportedBlock(w, dim, x, y, z, state) {
				changed = true
			}
		}
		if !changed {
			return
		}
	}
}
