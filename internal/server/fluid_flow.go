//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"sync"

	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 流体流向与实体推动。
//
// 对照来源：官方 1.21.11 服务端反汇编——
//   - FlowingFluid.getFlow（obf fkz.a(BlockGetter, BlockPos, FluidState)）：
//     水平方向按四邻域水位差求和，下落流体在水平方向被实心面挡住时附加 -6 的
//     垂直分量，最后归一化；
//   - Entity.updateInWaterStateAndDoWaterCurrentPushing / updateFluidHeightAndDoFluidPushing
//     （obf cgk.bH/bG/a(TagKey, double)）：实体碰撞盒覆盖的方块中取水中流向平均，
//     非玩家实体归一化，乘运动比例 0.014；当水平速度与流向都很小时把流向
//     放大到 0.0045（避免“贴着水面不动”）。
//
// gmcs 把同一套流向/高度计算用于掉落物、生物漂流与玩家速度包；水面高度
// 用 fluidSurfaceHeight 对齐 getHeight（amount/9，上方同种流体 1.0），
// 含水方块按水源（amount 8）参与。实体是否“在水中”同样按流体顶面判定
// （fluidHeightForBox，对应同一方法里的 fluidHeight），不是“盒所在方块是水”。
const (
	// fluidFlowMotionScale 是水中每 tick 的流向推动比例（原版 0.014）。
	fluidFlowMotionScale = 0.014
	// fluidMinMotion 是“水平速度足够小”的阈值（原版 0.003）。
	fluidMinMotion = 0.003
	// fluidMinFlow 是低速时流向被抬升到的最小长度（原版 0.0045）。
	fluidMinFlow = 0.0045
	// fluidFlowLowHeight 是流向按流体高度缩放的阈值（原版 0.4）。
	fluidFlowLowHeight = 0.4
)

// fluidHorizontalDirs 是原版 Direction.Plane.HORIZONTAL 的顺序与方向名。
var fluidHorizontalDirs = [4]struct {
	dx, dy, dz int
	dir        string
}{
	{0, 0, -1, "north"},
	{1, 0, 0, "east"},
	{0, 0, 1, "south"},
	{-1, 0, 0, "west"},
}

// fluidFlowVector 返回 (x, y, z) 处流体的流向（原版 FlowingFluid.getFlow）。
// 非流体位置返回零向量；静态平地水面的流向为零。
func (s *Server) fluidFlowVector(w *world.World, pos [3]int) (float64, float64, float64) {
	if w == nil {
		return 0, 0, 0
	}
	// 一次加锁预读 3x2x3 邻域（y-1..y），避免每个水平方向与下方格子重复加锁查区块。
	var box [3 * 2 * 3]uint16
	w.BlockBoxNoLoad(pos[0]-1, pos[1]-1, pos[2]-1, 3, 2, 3, box[:])
	// box 索引：((dx+1)*3 + (dz+1))*2 + (dy+1)
	own, ok := fluidInfoForFlow(box[(1*3+1)*2+1])
	if !ok {
		return 0, 0, 0
	}
	ownHeight := float64(own.amount) / 9.0
	var sumX, sumZ float64
	_, nyValid := world.SectionIndex(pos[1])
	by := pos[1] - 1
	_, byValid := world.SectionIndex(by)
	if nyValid {
		for _, dir := range fluidHorizontalDirs {
			colIdx := ((dir.dx+1)*3 + (dir.dz + 1)) * 2
			neighborState := box[colIdx+1]
			neighbor, neighborIsFluid := fluidInfoForFlow(neighborState)
			// 原版 affectsFlow：空流体或同种流体才参与水位差计算。
			if neighborIsFluid && neighbor.name != own.name {
				continue
			}
			neighborHeight := 0.0
			if neighborIsFluid {
				neighborHeight = float64(neighbor.amount) / 9.0
			}
			var offset float64
			if neighborHeight == 0 {
				if !fluidBlocksMotion(neighborState) && byValid {
					if below, belowOK := fluidInfoForFlow(box[colIdx]); belowOK && below.name == own.name {
						neighborHeight = float64(below.amount) / 9.0
						if neighborHeight > 0 {
							offset = ownHeight - (neighborHeight - 0.8888889)
						}
					}
				}
			} else {
				offset = ownHeight - neighborHeight
			}
			if offset != 0 {
				sumX += float64(dir.dx) * offset
				sumZ += float64(dir.dz) * offset
			}
		}
	}
	var vy float64
	if own.falling {
		// 下落水流被水平方向的实心面挡住时整体向下。
		for _, dir := range fluidHorizontalDirs {
			colIdx := ((dir.dx+1)*3 + (dir.dz + 1)) * 2
			if (nyValid && s.fluidSolidFaceState(box[colIdx+1], dir.dir)) || (byValid && s.fluidSolidFaceState(box[colIdx], dir.dir)) {
				// 原版先归一化水平分量，再叠加 -6 的垂直分量。
				if length := math.Sqrt(sumX*sumX + sumZ*sumZ); length > 0 && !math.IsNaN(length) && !math.IsInf(length, 0) {
					sumX /= length
					sumZ /= length
				}
				vy = -6
				break
			}
		}
	}
	length := math.Sqrt(sumX*sumX + sumZ*sumZ + vy*vy)
	if length == 0 || math.IsNaN(length) || math.IsInf(length, 0) {
		return 0, 0, 0
	}
	return sumX / length, vy / length, sumZ / length
}

// fluidBlocksMotion 报告方块是否阻挡流体横向流动（原版 BlockState.blocksMotion：
// 碰撞形状为空时不阻挡；这里用生成的全部方块碰撞形状近似）。
func fluidBlocksMotion(state uint16) bool {
	return registry.BlockStateBlocksMotion(state)
}

// fluidSolidFaceState 报告已读取方块状态在 dir 方向的表面是否完整。
func (s *Server) fluidSolidFaceState(state uint16, dir string) bool {
	if state == world.AirBlock {
		return false
	}
	if _, ok := fluidInfoForFlow(state); ok {
		return false
	}
	return s.faceSturdy(state, dir)
}

// fluidSolidFace 报告 (x, y, z) 方块在 dir 方向的表面是否完整（原版
// FlowingFluid.isSolidFace 的近似）。流体（含含水方块持有的水源）本身
// 不构成实心面；其余用碰撞形状的完整面近似 isFaceSturdy。
func (s *Server) fluidSolidFace(w *world.World, x, y, z int, dir string) bool {
	if w == nil {
		return false
	}
	if _, ok := world.SectionIndex(y); !ok {
		return false
	}
	return s.fluidSolidFaceState(w.BlockAtNoLoad(x, y, z), dir)
}

// fluidCanPassThroughWall 对应原版 FlowingFluid.canPassThroughWall：报告
// 流体能否从 from 沿 dir 穿过与 to 的共享面。来源总是无碰撞形状的流体
// 方块（LiquidBlock 无碰撞，含水方块也不会作为 tick 来源），因此
// Shapes.mergedFaceOccludes 的结果只取决于目标方块朝向来源一侧的面：
// 楼梯/半砖等含水实体按其实体方块碰撞形状遮挡共享面。
func (s *Server) fluidCanPassThroughWall(w *world.World, from, to [3]int, dir string) bool {
	if w == nil {
		return false
	}
	if _, ok := world.SectionIndex(to[1]); !ok {
		return false
	}
	return !s.faceSturdy(w.BlockAtNoLoad(to[0], to[1], to[2]), oppositeDir(dir))
}

// fluidSurfaceHeight 对应原版 FlowingFluid.getHeight(FluidState, BlockGetter,
// BlockPos)：上方仍是同种流体时返回 1.0，否则返回 FluidState.getOwnHeight()
// （amount/9）。含水方块按水-源（amount 8）参与，因此其水面高度与水源一致
// （8/9，上方同种流体时为 1.0）。用于实体碰撞盒与流体顶面的相交判定。
func fluidSurfaceHeight(w *world.World, x, y, z int) float64 {
	if w == nil {
		return 0
	}
	if _, ok := world.SectionIndex(y); !ok {
		return 0
	}
	info, ok := fluidInfoForFlow(w.BlockAtNoLoad(x, y, z))
	if !ok {
		return 0
	}
	return fluidSurfaceHeightWithInfo(w, x, y, z, info)
}

// fluidSurfaceHeightWithInfo 使用调用方已解析的当前方块流体信息，避免重复
// 读取当前方块。
func fluidSurfaceHeightWithInfo(w *world.World, x, y, z int, info fluidInfo) float64 {
	if w != nil {
		if _, ok := world.SectionIndex(y + 1); ok {
			if above, aboveOK := fluidInfoForFlow(w.BlockAtNoLoad(x, y+1, z)); aboveOK && above.name == info.name {
				return 1.0
			}
		}
	}
	return float64(info.amount) / 9.0
}

// fluidTopAboveBox 返回方块 (bx, by, bz) 处指定流体的顶面高出 minY 的高度
// （原版 FlowingFluid.getHeight 的 y + height）。方块不是该流体、或流体顶面
// 不高于 minY（与碰撞盒不相交）时 ok=false。顶面恰好齐平 minY 也算不相交：
// 原版 updateFluidHeightAndDoFluidPushing 用 deflate(0.001) 后的碰撞盒比较
// （f >= aABB.minY），齐平时顶面低于该盒底，不会计入 fluidHeight 也不会
// 计入流向平均。含水方块按水-源（amount 8）参与，与原版
// getFluidState/getHeight 一致（与方块形状无关：半砖/楼梯的水面同样取
// amount/9，不按碰撞形状裁剪）。
func fluidTopAboveBox(w *world.World, bx, by, bz int, minY float64, name string) (float64, bool) {
	if w == nil {
		return 0, false
	}
	if _, ok := world.SectionIndex(by); !ok {
		return 0, false
	}
	info, ok := fluidInfoForFlow(w.BlockAtNoLoad(bx, by, bz))
	if !ok || info.name != name {
		return 0, false
	}
	height := float64(by) + fluidSurfaceHeightWithInfo(w, bx, by, bz, info) - minY
	if height <= 0 {
		return 0, false
	}
	return height, true
}

// fluidHeightForBox 返回碰撞盒与指定流体的相交高度（原版
// Entity.updateFluidHeightAndDoFluidPushing 的 fluidHeight：遍历碰撞盒覆盖的
// 方块，取流体顶面高出盒底的最大值）。返回 0 表示盒底没有接触该流体——
// 盒底高于水面（例如只有 1/9 高的流动水）、或恰好齐平水面时不算“在水中”。
// 这是与“盒所在的方块是流体”单点近似的关键差别：后者会让悬在浅水面上方的
// 实体保持浮力，也会把 level 1–7 的流动水当成整格顶面。
const (
	maxFluidBoxSpan  = 64
	maxFluidBoxCells = 4096
)

func fluidBoxBounds(box world.Box) (x0, y0, z0, x1, y1, z1 int, ok bool) {
	if math.IsNaN(box.MinX) || math.IsInf(box.MinX, 0) ||
		math.IsNaN(box.MaxX) || math.IsInf(box.MaxX, 0) ||
		math.IsNaN(box.MinY) || math.IsInf(box.MinY, 0) ||
		math.IsNaN(box.MaxY) || math.IsInf(box.MaxY, 0) ||
		math.IsNaN(box.MinZ) || math.IsInf(box.MinZ, 0) ||
		math.IsNaN(box.MaxZ) || math.IsInf(box.MaxZ, 0) {
		return 0, 0, 0, 0, 0, 0, false
	}
	if box.MinX > box.MaxX || box.MinY > box.MaxY || box.MinZ > box.MaxZ {
		return 0, 0, 0, 0, 0, 0, false
	}
	if box.MaxX-box.MinX > maxFluidBoxSpan || box.MaxY-box.MinY > maxFluidBoxSpan || box.MaxZ-box.MinZ > maxFluidBoxSpan {
		return 0, 0, 0, 0, 0, 0, false
	}
	x0, x1 = int(math.Floor(box.MinX)), int(math.Floor(box.MaxX))
	y0, y1 = int(math.Floor(box.MinY)), int(math.Floor(box.MaxY))
	z0, z1 = int(math.Floor(box.MinZ)), int(math.Floor(box.MaxZ))
	dx := int64(x1) - int64(x0) + 1
	dy := int64(y1) - int64(y0) + 1
	dz := int64(z1) - int64(z0) + 1
	if dx <= 0 || dy <= 0 || dz <= 0 || dx > maxFluidBoxSpan || dy > maxFluidBoxSpan || dz > maxFluidBoxSpan {
		return 0, 0, 0, 0, 0, 0, false
	}
	if dx*dy > maxFluidBoxCells || dx*dy*dz > maxFluidBoxCells {
		return 0, 0, 0, 0, 0, 0, false
	}
	return x0, y0, z0, x1, y1, z1, true
}

func fluidHeightForBox(w *world.World, box world.Box, name string) float64 {
	if w == nil {
		return 0
	}
	x0, y0, z0, x1, y1, z1, ok := fluidBoxBounds(box)
	if !ok {
		return 0
	}
	var wantMask registry.StateKind
	switch name {
	case waterBlockName:
		wantMask = registry.StateKindWater | registry.StateKindWaterlogged
	case lavaBlockName:
		wantMask = registry.StateKindLava
	default:
		wantMask = registry.StateKindWater | registry.StateKindLava | registry.StateKindWaterlogged
	}
	var stackBuf [32]world.FluidSample
	n, extra := w.CollectLoadedFluids(x0, y0, z0, x1, y1, z1, wantMask, stackBuf[:])
	if n == 0 {
		return 0
	}
	maxHeight := 0.0
	for i := 0; i < n; i++ {
		sample := stackBuf[i]
		info, ok := fluidInfoForFlowWithKind(sample.State, sample.Kind)
		if !ok || info.name != name {
			continue
		}
		surface := float64(info.amount) / 9.0
		if above, ok := fluidInfoForFlow(sample.Above); ok && above.name == info.name {
			surface = 1.0
		}
		if height := float64(sample.By) + surface - box.MinY; height > maxHeight {
			maxHeight = height
		}
	}
	for i := range extra {
		sample := extra[i]
		info, ok := fluidInfoForFlowWithKind(sample.State, sample.Kind)
		if !ok || info.name != name {
			continue
		}
		surface := float64(info.amount) / 9.0
		if above, ok := fluidInfoForFlow(sample.Above); ok && above.name == info.name {
			surface = 1.0
		}
		if height := float64(sample.By) + surface - box.MinY; height > maxHeight {
			maxHeight = height
		}
	}
	return maxHeight
}

// boxInWater 报告碰撞盒是否与水体相交（原版 Entity.isInWater 的 fluidHeight
// 判定：盒内任一水方块的顶面高于盒底）。盒底高于水面时返回 false——例如悬在
// 1/9 高流动水上方、或站在水面顶面（相交高度恰为 0）的实体不算在水中。
func boxInWater(w *world.World, box world.Box) bool {
	return fluidHeightForBox(w, box, waterBlockName) > 0
}

// 气泡柱推动。
//
// 气泡柱方块本身不携带可读的物理信息：原版 BubbleColumnBlock 在放置/更新柱体
// 时按柱底方块写入 drag 属性（灵魂沙 → 向上拖拽、岩浆块 → 向下拖拽）。gmcs
// 不建模该属性，改为沿柱体向下找到柱底方块来判定方向，方块读取只在实体确实
// 位于气泡柱内时发生。
const (
	// bubbleColumnBlockName 是气泡柱方块名。
	bubbleColumnBlockName = "minecraft:bubble_column"
	// bubbleColumnFeetOffset 是脚部判定抬高量：站在柱顶方块上方时
	// floor(y+0.1) 落在上一格，不会被误判为仍在柱内（与 feetInBubbleColumn
	// 的判定一致）。
	bubbleColumnFeetOffset = 0.1
	// bubbleColumnMaxDepth 是向下寻找柱底源方块的最大深度，避免异常世界里
	// 的超长循环。
	bubbleColumnMaxDepth = 64
	// bubbleColumnUpSourceName 是让柱体向上推的柱底方块（灵魂沙）。
	bubbleColumnUpSourceName = "minecraft:soul_sand"
)

type r1704BubbleRangeData struct {
	bubbleStart, bubbleEnd uint16
	bubbleOK               bool
	magmaStart, magmaEnd   uint16
	magmaOK                bool
}

var r1704BubbleRanges = sync.OnceValue(func() r1704BubbleRangeData {
	var d r1704BubbleRangeData
	if base, ok := registry.BlockStateIDs[bubbleColumnBlockName]; ok {
		if r, ok := registry.BlockStateRangeOf(base); ok && r.End >= r.Start && r.End != 0 {
			d.bubbleStart, d.bubbleEnd, d.bubbleOK = r.Start, r.End, true
		}
	}
	if base, ok := registry.BlockStateIDs["minecraft:magma_block"]; ok {
		if r, ok := registry.BlockStateRangeOf(base); ok && r.End >= r.Start && r.End != 0 {
			d.magmaStart, d.magmaEnd, d.magmaOK = r.Start, r.End, true
		}
	}
	return d
})

func r1704IsBubbleColumnState(d r1704BubbleRangeData, state uint16) bool {
	if d.bubbleOK {
		return state >= d.bubbleStart && state <= d.bubbleEnd
	}
	name, ok := registry.BlockNameByState(state)
	return ok && name == bubbleColumnBlockName
}

func r1704IsMagmaBlockState(d r1704BubbleRangeData, state uint16) bool {
	if d.magmaOK {
		return state >= d.magmaStart && state <= d.magmaEnd
	}
	name, ok := registry.BlockNameByState(state)
	return ok && name == "minecraft:magma_block"
}

// bubbleColumnAt 报告脚部位置 (x, y+0.1, z) 是否位于气泡柱内，并返回推动
// 方向：upward=true 表示灵魂沙柱上推，false 表示岩浆柱下拽。不在柱内时
// upward 无意义。柱底无法识别（空气/未知方块）时按下拽处理，与原版
// drag=false 的默认语义一致。
func bubbleColumnAt(w *world.World, x, y, z float64) (inColumn, upward bool) {
	if w == nil || math.IsNaN(x) || math.IsInf(x, 0) || math.IsNaN(y) || math.IsInf(y, 0) || math.IsNaN(z) || math.IsInf(z, 0) {
		return false, false
	}
	bx := int(math.Floor(x))
	by := int(math.Floor(y + bubbleColumnFeetOffset))
	bz := int(math.Floor(z))
	if _, ok := world.SectionIndex(by); !ok {
		return false, false
	}
	state := w.BlockAtNoLoad(bx, by, bz)
	if state == world.AirBlock {
		return false, false
	}
	ranges := r1704BubbleRanges()
	if !r1704IsBubbleColumnState(ranges, state) {
		return false, false
	}
	for depth := 1; depth <= bubbleColumnMaxDepth; depth++ {
		base := by - depth
		if _, ok := world.SectionIndex(base); !ok {
			break
		}
		baseState := w.BlockAtNoLoad(bx, base, bz)
		if r1704IsBubbleColumnState(ranges, baseState) {
			continue
		}
		if baseState == world.AirBlock {
			return true, true
		}
		if ranges.bubbleOK && ranges.magmaOK {
			// 只有岩浆块是向下柱源；其余柱底（灵魂沙或测试中直接放置的柱体）
			// 按向上处理，保持气泡柱默认上推的语义。
			return true, !r1704IsMagmaBlockState(ranges, baseState)
		}
		baseName, ok := registry.BlockNameByState(baseState)
		if !ok {
			break
		}
		return true, baseName != "minecraft:magma_block"
	}
	return true, false
}

// itemWaterFlowPush 返回掉落物一帧内受到的水流推动速度增量
// （原版 Entity.updateFluidHeightAndDoFluidPushing 的水分支）：
// 遍历碰撞盒覆盖的方块，取水中流向的平均值（流体高度低于 0.4 时按高度缩放），
// 非玩家实体按原版归一化并乘 0.014；水平速度与流向都很小时把流向抬到 0.0045。
func (s *Server) itemWaterFlowPush(w *world.World, box world.Box, velX, velZ float64) (float64, float64, float64) {
	if w == nil {
		return 0, 0, 0
	}
	x0, y0, z0, x1, y1, z1, ok := fluidBoxBounds(box)
	if !ok {
		return 0, 0, 0
	}
	sx, sy, sz := x1-x0+1, y1-y0+2, z1-z0+1
	var sumX, sumY, sumZ float64
	count := 0
	if sx*sy*sz <= 64 {
		var blockBuf [64]uint16
		w.BlockBoxNoLoad(x0, y0, z0, sx, sy, sz, blockBuf[:sx*sy*sz])
		for dx := 0; dx < sx; dx++ {
			bx := x0 + dx
			for dz := 0; dz < sz; dz++ {
				bz := z0 + dz
				colBase := (dx*sz + dz) * sy
				for dy := 0; dy < sy-1; dy++ {
					by := y0 + dy
					if _, ok := world.SectionIndex(by); !ok {
						continue
					}
					info, ok := fluidInfoForFlow(blockBuf[colBase+dy])
					if !ok || info.name != waterBlockName {
						continue
					}
					surface := float64(info.amount) / 9.0
					if _, ok := world.SectionIndex(by + 1); ok {
						if above, aboveOK := fluidInfoForFlow(blockBuf[colBase+dy+1]); aboveOK && above.name == info.name {
							surface = 1.0
						}
					}
					height := float64(by) + surface - box.MinY
					if height <= 0 {
						continue
					}
					vx, vy, vz := s.fluidFlowVector(w, [3]int{bx, by, bz})
					if height < fluidFlowLowHeight {
						vx, vy, vz = vx*height, vy*height, vz*height
					}
					sumX += vx
					sumY += vy
					sumZ += vz
					count++
				}
			}
		}
	} else {
		for bx := x0; bx <= x1; bx++ {
			for by := y0; by <= y1; by++ {
				if _, ok := world.SectionIndex(by); !ok {
					continue
				}
				for bz := z0; bz <= z1; bz++ {
					// 原版：流体顶面（y + getHeight）低于实体盒底部时不参与推动。
					// getHeight 在上方仍是同种流体时返回 1.0，否则返回 amount/9。
					height, ok := fluidTopAboveBox(w, bx, by, bz, box.MinY, waterBlockName)
					if !ok {
						continue
					}
					vx, vy, vz := s.fluidFlowVector(w, [3]int{bx, by, bz})
					if height < fluidFlowLowHeight {
						vx, vy, vz = vx*height, vy*height, vz*height
					}
					sumX += vx
					sumY += vy
					sumZ += vz
					count++
				}
			}
		}
	}
	if count == 0 {
		return 0, 0, 0
	}
	sumX /= float64(count)
	sumY /= float64(count)
	sumZ /= float64(count)
	// 非玩家实体：归一化（玩家保留平均流向，由客户端移动逻辑处理）。
	length := math.Sqrt(sumX*sumX + sumY*sumY + sumZ*sumZ)
	if math.IsNaN(length) || math.IsInf(length, 0) {
		return 0, 0, 0
	}
	if length > 0 {
		sumX /= length
		sumY /= length
		sumZ /= length
	}
	sumX *= fluidFlowMotionScale
	sumY *= fluidFlowMotionScale
	sumZ *= fluidFlowMotionScale
	flowLength := math.Sqrt(sumX*sumX + sumY*sumY + sumZ*sumZ)
	if math.IsNaN(flowLength) || math.IsInf(flowLength, 0) {
		return 0, 0, 0
	}
	if math.Abs(velX) < fluidMinMotion && math.Abs(velZ) < fluidMinMotion && flowLength < fluidMinFlow && flowLength > 0 {
		scale := fluidMinFlow / flowLength
		sumX *= scale
		sumY *= scale
		sumZ *= scale
	}
	return sumX, sumY, sumZ
}
