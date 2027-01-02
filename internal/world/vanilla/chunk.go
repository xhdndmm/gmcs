//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"fmt"
	"math/bits"
)

// denseGrid 是某个 interpolated 节点在一个区块范围内的密集 lattice。
// 相邻格点间距为 (cellWidth, cellHeight, cellWidth)，与点采样使用同一套坐标，
// 因此插值结果与逐点求值逐位一致（见 TestChunkSamplerMatchesPointwise）。
type denseGrid struct {
	originX, originY, originZ int
	countX, countY, countZ    int
	cellWidth, cellHeight     int
	cellWidthShift            int // 2 的幂时 >=0；否则 -1
	cellHeightShift           int
	cellWidthMask             int
	cellHeightMask            int
	deltaX                    []float64
	deltaY                    []float64
	data                      []float64
	// lazy=true 时按需计算单个 lattice 角点（known[idx]==gen 表示已计算），
	// 用于面条洞穴/矿脉等仅在少数单元格才触发的条件性 interpolated 节点。
	lazy     bool
	node     *Node
	eval     *Evaluator
	known    []uint32
	gen      uint32
	lastBase int
	lastC000 float64
	lastC100 float64
	lastC010 float64
	lastC110 float64
	lastC001 float64
	lastC101 float64
	lastC011 float64
	lastC111 float64
}

func (g *denseGrid) index(ix, iy, iz int) int {
	return (iy*g.countX+ix)*g.countZ + iz
}

func (g *denseGrid) at(idx, ix, iy, iz int) float64 {
	if g.known[idx] != g.gen {
		g.data[idx] = g.eval.Evaluate(g.node.Children[0], Context{
			X: g.originX + ix*g.cellWidth,
			Y: g.originY + iy*g.cellHeight,
			Z: g.originZ + iz*g.cellWidth,
		})
		g.known[idx] = g.gen
	}
	return g.data[idx]
}

// cellCorners 返回单元格 (cx, cy, cz) 的 8 个角点值；lazy 网格仅在此时按需计算。
func (g *denseGrid) cellCorners(cx, cy, cz int) (c000, c100, c010, c110, c001, c101, c011, c111 float64) {
	row := g.countZ
	plane := g.countX * row
	base := cy*plane + cx*row + cz
	if !g.lazy {
		d := g.data
		_ = d[base+plane+row+1]
		return d[base], d[base+row], d[base+plane], d[base+plane+row],
			d[base+1], d[base+row+1], d[base+plane+1], d[base+plane+row+1]
	}
	return g.at(base, cx, cy, cz),
		g.at(base+row, cx+1, cy, cz),
		g.at(base+plane, cx, cy+1, cz),
		g.at(base+plane+row, cx+1, cy+1, cz),
		g.at(base+1, cx, cy, cz+1),
		g.at(base+row+1, cx+1, cy, cz+1),
		g.at(base+plane+1, cx, cy+1, cz+1),
		g.at(base+plane+row+1, cx+1, cy+1, cz+1)
}

// sample 在格点范围内做三线性插值；坐标落在范围外时返回 ok=false，
// 由调用方回退到逐点求值。
func (g *denseGrid) sample(ctx Context) (float64, bool) {
	localX := ctx.X - g.originX
	localY := ctx.Y - g.originY
	localZ := ctx.Z - g.originZ
	if (localX | localY | localZ) < 0 {
		return 0, false
	}
	var ix, iy, iz int
	var deltaX, deltaY, deltaZ float64
	if g.cellWidthShift >= 0 && g.cellHeightShift >= 0 {
		wMask := g.cellWidthMask
		dxTable := g.deltaX
		ix = localX >> g.cellWidthShift
		iz = localZ >> g.cellWidthShift
		iy = localY >> g.cellHeightShift
		deltaX = dxTable[localX&wMask]
		deltaZ = dxTable[localZ&wMask]
		deltaY = g.deltaY[localY&g.cellHeightMask]
	} else {
		if g.cellWidthShift >= 0 {
			dxTable := g.deltaX
			wMask := g.cellWidthMask
			ix = localX >> g.cellWidthShift
			iz = localZ >> g.cellWidthShift
			deltaX = dxTable[localX&wMask]
			deltaZ = dxTable[localZ&wMask]
		} else {
			cw := g.cellWidth
			ix = localX / cw
			iz = localZ / cw
			deltaX = g.deltaX[localX-ix*cw]
			deltaZ = g.deltaX[localZ-iz*cw]
		}
		if g.cellHeightShift >= 0 {
			iy = localY >> g.cellHeightShift
			deltaY = g.deltaY[localY&g.cellHeightMask]
		} else {
			ch := g.cellHeight
			iy = localY / ch
			deltaY = g.deltaY[localY-iy*ch]
		}
	}
	if ix >= g.countX-1 || iy >= g.countY-1 || iz >= g.countZ-1 {
		return 0, false
	}

	row := g.countZ
	plane := g.countX * row
	base := iy*plane + ix*row + iz
	if base != g.lastBase {
		if !g.lazy {
			d := g.data
			_ = d[base+plane+row+1]
			g.lastC000 = d[base]
			g.lastC100 = d[base+row]
			g.lastC010 = d[base+plane]
			g.lastC110 = d[base+plane+row]
			g.lastC001 = d[base+1]
			g.lastC101 = d[base+row+1]
			g.lastC011 = d[base+plane+1]
			g.lastC111 = d[base+plane+row+1]
		} else {
			g.lastC000 = g.at(base, ix, iy, iz)
			g.lastC100 = g.at(base+row, ix+1, iy, iz)
			g.lastC010 = g.at(base+plane, ix, iy+1, iz)
			g.lastC110 = g.at(base+plane+row, ix+1, iy+1, iz)
			g.lastC001 = g.at(base+1, ix, iy, iz+1)
			g.lastC101 = g.at(base+row+1, ix+1, iy, iz+1)
			g.lastC011 = g.at(base+plane+1, ix, iy+1, iz+1)
			g.lastC111 = g.at(base+plane+row+1, ix+1, iy+1, iz+1)
		}
		g.lastBase = base
	}

	plane0 := lerp(deltaY, lerp(deltaX, g.lastC000, g.lastC100), lerp(deltaX, g.lastC010, g.lastC110))
	plane1 := lerp(deltaY, lerp(deltaX, g.lastC001, g.lastC101), lerp(deltaX, g.lastC011, g.lastC111))
	return lerp(deltaZ, plane0, plane1), true
}

// ChunkSampler 在一个区块范围内预计算所有 interpolated 节点的 lattice，
// 之后逐方块求值只需按索引取值（原版 NoiseChunk 的做法）。
//
// 同一 Router 上的 ChunkSampler 不可并发使用（共享底层求值器）。
type ChunkSampler struct {
	router      *Router
	evaluator   *Evaluator
	setting     NoiseSetting
	originX     int
	originZ     int
	interp      []*Node
	densityGrid *denseGrid
	aquifer     *Aquifer
	beard       *Beardifier
}

// NewChunkSampler 为指定区块预计算 lattice。返回后该 sampler 即为可用的
// 逐方块密度/实心判定入口。
func (r *Router) NewChunkSampler(chunkX, chunkZ int) *ChunkSampler {
	setting := r.setting
	sampler := &ChunkSampler{
		router:    r,
		evaluator: r.evaluator,
		setting:   setting,
		originX:   chunkX * 16,
		originZ:   chunkZ * 16,
	}
	r.evaluator.ResetInterpolationCache()
	if r.evaluator.grids == nil {
		r.evaluator.grids = make(map[*Node]*denseGrid)
	}

	if len(r.interpNodes) > 0 {
		sampler.interp = r.interpNodes
	} else {
		// 兼容手工构造未走 assignEvaluatorSlots 的 Router（测试用）。
		seen := make(map[*Node]bool)
		var walk func(*Node)
		walk = func(node *Node) {
			if node == nil || seen[node] {
				return
			}
			seen[node] = true
			for _, child := range node.Children {
				walk(child)
			}
			if node.Spline != nil {
				walk(node.Spline.Coordinate)
				var walkSpline func(*Spline)
				walkSpline = func(spline *Spline) {
					for _, point := range spline.Points {
						if point.Sub != nil {
							walkSpline(point.Sub)
						}
					}
				}
				walkSpline(node.Spline)
			}
			if node.Type == "interpolated" {
				sampler.interp = append(sampler.interp, node)
			}
		}
		for _, key := range r.keys {
			walk(r.nodes[key])
		}
	}
	mainSlot := r.fastDensity.mainSlot
	for _, node := range sampler.interp {
		// 仅对主地形网格急切预计算；其余条件性网格（面条洞穴、矿脉等）按需延迟求值，
		// 避免在无洞穴/无矿脉/高空区域白算约 5,000 次 3D NormalNoise。
		lazy := mainSlot > 0 && node.GridSlot != mainSlot
		grid := sampler.buildGrid(node, lazy)
		if slot := node.GridSlot; slot > 0 && int(slot) <= len(r.evaluator.gridSlots) {
			r.evaluator.gridSlots[slot-1] = grid
		} else {
			r.evaluator.grids[node] = grid
		}
	}
	if final := r.evaluator.finalDensity; final != nil && (final.Kind == nodeInterpolated || final.Type == "interpolated") {
		if slot := final.GridSlot; slot > 0 && int(slot) <= len(r.evaluator.gridSlots) {
			sampler.densityGrid = r.evaluator.gridSlots[slot-1]
		}
		if sampler.densityGrid == nil {
			sampler.densityGrid = r.evaluator.grids[final]
		}
	}
	return sampler
}

// powerOfTwoShift 返回 2 的幂的移位量；非 2 的幂返回 -1。
func powerOfTwoShift(value int) int {
	if value <= 0 || value&(value-1) != 0 {
		return -1
	}
	return bits.TrailingZeros(uint(value))
}

// gridVolume 计算 lattice 的格点总数，并在乘法前用 bits.Mul64 检查溢出。
// 直接用 countX*countY*countZ 作为 make 的长度时，静态分析无法确认三个
// 运行时维度不会溢出；这里显式检查，既保留 panic 语义，也避免不安全的
// 大小计算。
func gridVolume(countX, countY, countZ int) int {
	if countX <= 0 || countY <= 0 || countZ <= 0 {
		panic(fmt.Sprintf("invalid grid size: countX=%d countY=%d countZ=%d", countX, countY, countZ))
	}
	high, low := bits.Mul64(uint64(countX), uint64(countY))
	if high != 0 {
		panic(fmt.Sprintf("grid allocation size overflows int: countX=%d countY=%d countZ=%d", countX, countY, countZ))
	}
	high, low = bits.Mul64(low, uint64(countZ))
	if high != 0 || low > uint64(^uint(0)>>1) {
		panic(fmt.Sprintf("grid allocation size overflows int: countX=%d countY=%d countZ=%d", countX, countY, countZ))
	}
	return int(low)
}

// buildGrid 计算（或延迟初始化）单个 interpolated 节点的 lattice。
func (s *ChunkSampler) buildGrid(node *Node, lazy bool) *denseGrid {
	cellWidth := s.setting.CellWidth
	cellHeight := s.setting.CellHeight
	if cellWidth <= 0 || cellHeight <= 0 {
		panic(fmt.Sprintf("invalid cell size: width=%d height=%d", cellWidth, cellHeight))
	}
	countX := 16/cellWidth + 1
	countZ := 16/cellWidth + 1
	countY := s.setting.Height/cellHeight + 1
	size := gridVolume(countX, countY, countZ)
	var grid *denseGrid
	if slot := node.GridSlot; slot > 0 && int(slot) <= len(s.evaluator.gridSlots) {
		grid = s.evaluator.gridSlots[slot-1]
	} else {
		grid = s.evaluator.grids[node]
	}
	reused := grid != nil && len(grid.data) == size
	if !reused {
		grid = &denseGrid{data: make([]float64, size)}
	}
	prevCellWidth := grid.cellWidth
	prevCellHeight := grid.cellHeight
	grid.lastBase = -1
	grid.originX = s.originX
	grid.originY = s.setting.MinY
	grid.originZ = s.originZ
	grid.countX = countX
	grid.countY = countY
	grid.countZ = countZ
	grid.cellWidth = cellWidth
	grid.cellHeight = cellHeight
	if !reused || prevCellWidth != cellWidth {
		grid.cellWidthShift = powerOfTwoShift(cellWidth)
		if grid.cellWidthShift >= 0 {
			grid.cellWidthMask = cellWidth - 1
		} else {
			grid.cellWidthMask = 0
		}
		if cap(grid.deltaX) < cellWidth {
			grid.deltaX = make([]float64, cellWidth)
		} else {
			grid.deltaX = grid.deltaX[:cellWidth]
		}
		for i := range grid.deltaX {
			grid.deltaX[i] = float64(i) / float64(cellWidth)
		}
	}
	if !reused || prevCellHeight != cellHeight {
		grid.cellHeightShift = powerOfTwoShift(cellHeight)
		if grid.cellHeightShift >= 0 {
			grid.cellHeightMask = cellHeight - 1
		} else {
			grid.cellHeightMask = 0
		}
		if cap(grid.deltaY) < cellHeight {
			grid.deltaY = make([]float64, cellHeight)
		} else {
			grid.deltaY = grid.deltaY[:cellHeight]
		}
		for i := range grid.deltaY {
			grid.deltaY[i] = float64(i) / float64(cellHeight)
		}
	}
	grid.lazy = lazy
	if lazy {
		grid.node = node
		grid.eval = s.evaluator
		if len(grid.known) != size {
			grid.known = make([]uint32, size)
			grid.gen = 1
		} else {
			grid.gen++
			if grid.gen == 0 {
				clear(grid.known)
				grid.gen = 1
			}
		}
		return grid
	}
	child := node.Children[0]
	eval := s.evaluator
	data := grid.data
	originX, originZ := s.originX, s.originZ
	minY := s.setting.MinY
	row := 0
	y := minY
	for iy := 0; iy < countY; iy++ {
		x := originX
		for ix := 0; ix < countX; ix++ {
			rowSlice := data[row : row+countZ]
			z := originZ
			for iz := 0; iz < countZ; iz++ {
				rowSlice[iz] = eval.Evaluate(child, Context{
					X: x,
					Y: y,
					Z: z,
				})
				z += cellWidth
			}
			x += cellWidth
			row += countZ
		}
		y += cellHeight
	}
	return grid
}

// InterpolatedNodes 返回该区块预计算了 lattice 的 interpolated 节点数量（诊断用）。
func (s *ChunkSampler) InterpolatedNodes() int {
	return len(s.interp)
}

// SetBeard 为本次区块生成绑定结构 Beardifier；nil 表示不做结构地形偏移。
// 与结构开始高度不同，Beardifier 只改变逐方块最终密度，不影响密度函数图本身。
func (s *ChunkSampler) SetBeard(beard *Beardifier) {
	s.beard = beard
}

// Density 返回 final_density 在给定坐标的取值（必须位于该区块的 x/z 范围内）。
func (s *ChunkSampler) Density(x, y, z int) float64 {
	var density float64
	if s.densityGrid != nil {
		if value, ok := s.densityGrid.sample(Context{X: x, Y: y, Z: z}); ok {
			density = value
		} else {
			density = s.evaluator.Evaluate(s.evaluator.finalDensity, Context{X: x, Y: y, Z: z})
		}
	} else {
		density = s.evaluator.Evaluate(s.evaluator.finalDensity, Context{X: x, Y: y, Z: z})
	}
	if s.beard != nil {
		density += s.beard.Offset(x, y, z)
	}
	return density
}

// Solid 返回该坐标是否实心（final_density > 0）。
func (s *ChunkSampler) Solid(x, y, z int) bool {
	return s.Density(x, y, z) > 0
}

// Aquifer 返回该区块的含水层判定器（首次调用时构造并缓存）。
// 含水层与密度采样共享同一个求值器，因此必须先通过该 sampler 求密度，
// 二者才会看到一致的内插值网格。
// Field 求值 Router 中的命名密度函数。区块 sampler 已为 interpolated 节点
// 建立 lattice，因此 vein_toggle/vein_ridged 等可以复用同一套插值结果。
func (s *ChunkSampler) Field(name string, x, y, z int) float64 {
	node, ok := s.router.nodes[name]
	if !ok {
		return 0
	}
	return s.evaluator.Evaluate(node, Context{X: x, Y: y, Z: z})
}

func (s *ChunkSampler) Aquifer() *Aquifer {
	if s.aquifer == nil {
		s.aquifer = newAquifer(s)
	}
	return s.aquifer
}

// Substance 返回该方块在"密度 + 含水层"阶段的判定结果：
//
//   - defaultBlock 为 true 时表示密度为正，调用方应放置 noise_settings.default_block；
//   - 否则 kind 为该处原本的流体类别（空气 / 水 / 岩浆）。
//
// 这仍不是最终方块：表面规则（草方块、深板岩、基岩等）属于后续阶段。
func (s *ChunkSampler) Substance(x, y, z int) (kind fluidKind, defaultBlock bool) {
	return s.Aquifer().ComputeSubstance(x, y, z, s.Density(x, y, z))
}
