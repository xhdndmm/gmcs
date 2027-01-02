//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"fmt"
	"math"
)

// Context 是密度函数求值上下文（原版 DensityFunction.FunctionContext 只需要方块坐标）。
type Context struct {
	X, Y, Z int
}

// Evaluator 在给定种子下对密度函数图求值。
//
// 已实现的节点语义全部按 1.21.11 服务端字节码核对：
//   - euk$d BlendAlpha  → 1.0
//   - euk$f BlendOffset → 0.0
//   - euk$p Noise       → noise(x*xz_scale, y*y_scale, z*xz_scale)
//   - euk$w ShiftedNoise→ noise(x*xz+shiftX, y*y+shiftY, z*xz+shiftZ)
//   - euk$v ShiftNoise  → noise(x*0.25, y*0.25, z*0.25) * 4.0
//     （Shift/ShiftA/ShiftB 只是坐标取法不同）
//   - euk$aa WeirdScaledSampler → scale * |noise(x/scale, y/scale, z/scale)|，
//     scale 由 type_1/type_2 的稀有度函数从 input 取值映射得到
//   - euk$ab YClampedGradient → Mth.clampedMap(y, from_y, to_y, from_value, to_value)
//   - euk$l Mapped      → abs/square/cube/half_negative/quarter_negative/invert/squeeze
//   - euk$g Clamp       → Mth.clamp(v, min, max)
//   - euk$r RangeChoice → min_inclusive <= v < max_exclusive 时取 when_in_range
//   - euk$a Ap2         → add/mul/min/max
//
// spline（CubicSpline，单精度）、interpolated（区块级 lattice 三线性插值）、
// find_top_surface、old_blended_noise（BlendedNoise）均已实现；
// 未实现的节点类型记录 Evaluator 错误并返回 NaN，不再 panic 或静默返回 0。
type Evaluator struct {
	noises *NoiseRegistry
	// noiseCache 是当前会话的本地噪声指针缓存。NoiseRegistry 是跨 worker
	// 共享的，使用全局 mutex 会使每个噪声采样都竞争；每个 Evaluator 只由
	// 一个 worker 使用，这里做无锁 map 查询即可。
	noiseCache map[string]*NormalNoise
	blended    map[*Node]*BlendedNoise
	corners    map[cornerKey]float64
	cells      map[cellKey][2][2][2]float64
	grids      map[*Node]*denseGrid
	// gridSlots 是按下标直取的 interpolated 网格槽位表（Node.GridSlot-1），
	// 由 Router 构造时统一分配。动态构造节点（测试）没有槽位时回退 grids map。
	gridSlots []*denseGrid
	// 定长无指针直接映射槽位缓存，消除热路径 Go map 哈希与分配；
	// ResetInterpolationCache 只需递增 cacheGen（O(1)）。
	cacheGen      uint32
	flatBuf       []flatCacheEntry
	flatSlotCount int
	cache2DBuf    []cache2DEntry
	cache2DCount  int
	onceSlots     []onceSlotEntry
	cellFast      [256]cellFastEntry
	cornerFast    [1024]cornerFastEntry
	finalDensity  *Node
	columns       map[columnKey]float64
	flatColumns   map[columnKey]float64
	once          map[*Node]onceValue
	allCells      map[cellKey][]float64
	allCellFree   [][]float64
	cellWidth     int
	cellHeight    int
	allCellVolume int
	// err 记录求值或构造过程中遇到的首个错误（未知/非法节点不再 panic，
	// 同时返回 NaN 避免静默伪造 0 地形值）。
	err error
}

const (
	// flatCacheEntries = 64 (8×8 quarts = 32×32 blocks)，完整覆盖区块及邻域边界无冲突。
	flatCacheEntries = 64
	// cache2DEntries = 1024 (32×32 blocks)，完整覆盖区块 17×17 角点与方块无冲突。
	cache2DEntries = 1024
)

type flatCacheEntry struct {
	qx, qz int32
	gen    uint32
	value  float64
}

type cache2DEntry struct {
	x, z  int32
	gen   uint32
	value float64
}

type onceSlotEntry struct {
	ctx   Context
	gen   uint32
	value float64
}

type cellFastEntry struct {
	node    *Node
	x, y, z int
	gen     uint32
	corners [2][2][2]float64
}

type cornerFastEntry struct {
	node    *Node
	x, y, z int
	gen     uint32
	value   float64
}

// flatCacheCell 是原版 FlatCache（euu$g）的采样网格：QuartPos 固定的 4 格。
// FlatCache 在构造函数里只按 (x, z) 的 4 格对齐点求值一次，与 cellWidth 无关。
const flatCacheCell = 4

// columnKey 是 cache_2d 的完整按列缓存键。
type columnKey struct {
	node *Node
	x    int
	z    int
}

// onceValue 是 cache_once 的单点缓存。原版 euu$f 在同一个 NoiseChunk 格点
// （euu.F）内只保留一个值；本求值器逐点计算，因此用完整坐标校验缓存。
type onceValue struct {
	ctx   Context
	value float64
	valid bool
}

// cornerKey 是 interpolated 角点缓存的键：节点 + 格点坐标。
// 相邻单元格共享角点，所以每个区块实际只算一次 lattice。
type cornerKey struct {
	node *Node
	x    int
	y    int
	z    int
}

// cellKey 是整格 8 角点缓存的键：节点 + 单元格原点。
type cellKey struct {
	node *Node
	x    int
	y    int
	z    int
}

// NewEvaluator 为给定噪声注册表创建求值器，内插值网格默认按 overworld 的
// 4×8 单元格（noise.size_horizontal=1、size_vertical=2）。
func NewEvaluator(noises *NoiseRegistry) *Evaluator {
	return NewEvaluatorWithCells(noises, 4, 8)
}

// NewEvaluatorWithCells 指定 interpolated 的单元格尺寸
// （原版 NoiseChunk：4*size_horizontal 与 4*size_vertical）。
// NewEvaluatorWithCellsChecked 与 NewEvaluatorWithCells 相同，但对非法单元格尺寸返回错误。
func NewEvaluatorWithCellsChecked(noises *NoiseRegistry, cellWidth, cellHeight int) (*Evaluator, error) {
	if cellWidth <= 0 || cellHeight <= 0 {
		return nil, fmt.Errorf("vanilla: 内插值单元格尺寸必须为正: width=%d height=%d", cellWidth, cellHeight)
	}
	volume, ok := cellVolume(cellWidth, cellHeight)
	if !ok {
		return nil, fmt.Errorf("vanilla: 内插值单元格尺寸过大，体积溢出 int: width=%d height=%d", cellWidth, cellHeight)
	}
	return newEvaluatorWithValidCells(noises, cellWidth, cellHeight, volume), nil
}

func NewEvaluatorWithCells(noises *NoiseRegistry, cellWidth, cellHeight int) *Evaluator {
	e, err := NewEvaluatorWithCellsChecked(noises, cellWidth, cellHeight)
	if err != nil {
		fallback := newEvaluatorWithValidCells(noises, 4, 8, 4*4*8)
		fallback.err = err
		return fallback
	}
	return e
}

func newEvaluatorWithValidCells(noises *NoiseRegistry, cellWidth, cellHeight, volume int) *Evaluator {
	return &Evaluator{
		noises:        noises,
		noiseCache:    make(map[string]*NormalNoise),
		blended:       make(map[*Node]*BlendedNoise),
		corners:       make(map[cornerKey]float64),
		cells:         make(map[cellKey][2][2][2]float64),
		grids:         make(map[*Node]*denseGrid),
		cacheGen:      1,
		columns:       make(map[columnKey]float64),
		flatColumns:   make(map[columnKey]float64),
		once:          make(map[*Node]onceValue),
		allCells:      make(map[cellKey][]float64),
		cellWidth:     cellWidth,
		cellHeight:    cellHeight,
		allCellVolume: volume,
	}
}

// initSlots 一次性分配各缓存节点类型的定长槽位数组。
func (e *Evaluator) initSlots(gridCount, flatCount, cache2DCount, onceCount int) {
	if gridCount > 0 {
		e.gridSlots = make([]*denseGrid, gridCount)
	}
	if flatCount > 0 {
		e.flatSlotCount = flatCount
		e.flatBuf = make([]flatCacheEntry, flatCount*flatCacheEntries)
	}
	if cache2DCount > 0 {
		e.cache2DCount = cache2DCount
		e.cache2DBuf = make([]cache2DEntry, cache2DCount*cache2DEntries)
	}
	if onceCount > 0 {
		e.onceSlots = make([]onceSlotEntry, onceCount)
	}
	if e.cacheGen == 0 {
		e.cacheGen = 1
	}
}

// cellVolume 计算 cellWidth*cellHeight*cellWidth，并在乘法溢出前返回 false。
func cellVolume(width, height int) (int, bool) {
	maxInt := int(^uint(0) >> 1)
	if width <= 0 || height <= 0 || height > maxInt/width {
		return 0, false
	}
	area := width * height
	if width > maxInt/area {
		return 0, false
	}
	return area * width, true
}

// ResetInterpolationCache 清空 interpolated 的角点、单元格与密度函数缓存。
// 区块生成时应当每区块调用一次，否则缓存会随生成范围无限增长
// （值本身可重算，清空不影响结果）。
func (e *Evaluator) ResetInterpolationCache() {
	e.cacheGen++
	if e.cacheGen == 0 {
		e.cacheGen = 1
		clear(e.flatBuf)
		clear(e.cache2DBuf)
		clear(e.onceSlots)
		clear(e.cellFast[:])
		clear(e.cornerFast[:])
	}
	// 回退 map 仅在非空时清空（正常路由全部走槽位数组，map 为空，零开销）。
	if len(e.corners) > 0 {
		clear(e.corners)
	}
	if len(e.cells) > 0 {
		clear(e.cells)
	}
	if len(e.columns) > 0 {
		clear(e.columns)
	}
	if len(e.flatColumns) > 0 {
		clear(e.flatColumns)
	}
	if len(e.once) > 0 {
		clear(e.once)
	}
	if len(e.allCells) > 0 {
		for _, buf := range e.allCells {
			if len(e.allCellFree) < 64 {
				e.allCellFree = append(e.allCellFree, buf)
			}
		}
		clear(e.allCells)
	}
}

// NoiseRegistry 返回求值器使用的噪声注册表。
func (e *Evaluator) NoiseRegistry() *NoiseRegistry {
	return e.noises
}

// noiseNode 返回节点引用的噪声实例。Router 构造时已经绑定 NoiseRef；
// 动态构造的节点仍回退到本地/注册表缓存。
func (e *Evaluator) noiseNode(node *Node) *NormalNoise {
	if node.NoiseRef != nil {
		return node.NoiseRef
	}
	return e.noise(node.Noise)
}

// noise 返回节点引用的噪声实例，并在当前 Evaluator 内无锁缓存。
func (e *Evaluator) noise(name string) *NormalNoise {
	if noise, ok := e.noiseCache[name]; ok {
		return noise
	}
	noise := e.noises.Noise(name)
	e.noiseCache[name] = noise
	return noise
}

// Err 返回求值或构造过程中记录的首个错误。
func (e *Evaluator) Err() error {
	if e == nil {
		return nil
	}
	return e.err
}

// ResetErr 清除已记录的求值错误。
func (e *Evaluator) ResetErr() {
	if e != nil {
		e.err = nil
	}
}

func (e *Evaluator) recordError(err error) float64 {
	if e != nil && e.err == nil {
		e.err = err
	}
	return math.NaN()
}

// EvaluateChecked 求值一个密度函数节点并显式返回错误。
func (e *Evaluator) EvaluateChecked(node *Node, ctx Context) (float64, error) {
	if e == nil {
		return math.NaN(), fmt.Errorf("vanilla: 对 nil Evaluator 求值")
	}
	if e.err != nil {
		return math.NaN(), e.err
	}
	v := e.Evaluate(node, ctx)
	if e.err != nil {
		return math.NaN(), e.err
	}
	return v, nil
}

// Evaluate 求值一个密度函数节点。遇到未实现/非法节点不再 panic，
// 而是记录错误并返回 NaN（避免静默返回 0 伪造地形）。
func (e *Evaluator) Evaluate(node *Node, ctx Context) float64 {
	if node == nil {
		return e.recordError(fmt.Errorf("vanilla: 对 nil 密度函数节点求值"))
	}
	kind := node.Kind
	if kind == nodeUnknown {
		kind = nodeKindOf(node.Type)
	}
	switch kind {
	case nodeConstant:
		return node.Value
	case nodeCoordinate:
		switch node.r1602CoordAxis {
		case r1602CoordX:
			return float64(ctx.X)
		case r1602CoordY:
			return float64(ctx.Y)
		case r1602CoordZ:
			return float64(ctx.Z)
		}
		switch node.RefName {
		case "minecraft:x":
			return float64(ctx.X)
		case "minecraft:y":
			return float64(ctx.Y)
		case "minecraft:z":
			return float64(ctx.Z)
		}
		return e.recordError(fmt.Errorf("vanilla: 未知的内置坐标密度函数 %q", node.RefName))
	case nodeAdd:
		if c := node.Children; len(c) >= 2 {
			return e.Evaluate(c[0], ctx) + e.Evaluate(c[1], ctx)
		}
		return e.child(node, 0, ctx) + e.child(node, 1, ctx)
	case nodeMul:
		if c := node.Children; len(c) >= 2 {
			a := e.Evaluate(c[0], ctx)
			if a == 0 {
				return 0
			}
			return a * e.Evaluate(c[1], ctx)
		}
		a := e.child(node, 0, ctx)
		if a == 0 {
			return 0
		}
		return a * e.child(node, 1, ctx)
	case nodeMin:
		if c := node.Children; len(c) >= 2 {
			return math.Min(e.Evaluate(c[0], ctx), e.Evaluate(c[1], ctx))
		}
		return math.Min(e.child(node, 0, ctx), e.child(node, 1, ctx))
	case nodeMax:
		if c := node.Children; len(c) >= 2 {
			return math.Max(e.Evaluate(c[0], ctx), e.Evaluate(c[1], ctx))
		}
		return math.Max(e.child(node, 0, ctx), e.child(node, 1, ctx))
	case nodeAbs:
		if c := node.Children; len(c) >= 1 {
			return math.Abs(e.Evaluate(c[0], ctx))
		}
		return math.Abs(e.child(node, 0, ctx))
	case nodeSquare:
		var v float64
		if c := node.Children; len(c) >= 1 {
			v = e.Evaluate(c[0], ctx)
		} else {
			v = e.child(node, 0, ctx)
		}
		return v * v
	case nodeCube:
		var v float64
		if c := node.Children; len(c) >= 1 {
			v = e.Evaluate(c[0], ctx)
		} else {
			v = e.child(node, 0, ctx)
		}
		return v * v * v
	case nodeHalfNegative:
		var v float64
		if c := node.Children; len(c) >= 1 {
			v = e.Evaluate(c[0], ctx)
		} else {
			v = e.child(node, 0, ctx)
		}
		if v > 0 {
			return v
		}
		return v * 0.5
	case nodeQuarterNegative:
		var v float64
		if c := node.Children; len(c) >= 1 {
			v = e.Evaluate(c[0], ctx)
		} else {
			v = e.child(node, 0, ctx)
		}
		if v > 0 {
			return v
		}
		return v * 0.25
	case nodeInvert:
		if c := node.Children; len(c) >= 1 {
			return 1 / e.Evaluate(c[0], ctx)
		}
		return 1 / e.child(node, 0, ctx)
	case nodeSqueeze:
		var v float64
		if c := node.Children; len(c) >= 1 {
			v = e.Evaluate(c[0], ctx)
		} else {
			v = e.child(node, 0, ctx)
		}
		clamped := clampValue(v, -1, 1)
		return clamped/2 - clamped*clamped*clamped/24
	case nodeClamp:
		if c := node.Children; len(c) >= 1 {
			return clampValue(e.Evaluate(c[0], ctx), node.Min, node.Max)
		}
		return clampValue(e.child(node, 0, ctx), node.Min, node.Max)
	case nodeYClampedGradient:
		return clampedMap(float64(ctx.Y), node.FromY, node.ToY, node.FromValue, node.ToValue)
	case nodeNoise:
		noise := node.NoiseRef
		if noise == nil {
			noise = e.noise(node.Noise)
		}
		x, y, z := float64(ctx.X), float64(ctx.Y), float64(ctx.Z)
		return noise.Value(x*node.XZScale, y*node.YScale, z*node.XZScale)
	case nodeShiftedNoise:
		noise := node.NoiseRef
		if noise == nil {
			noise = e.noise(node.Noise)
		}
		if c := node.Children; len(c) >= 3 {
			x := float64(ctx.X)*node.XZScale + e.Evaluate(c[0], ctx)
			y := float64(ctx.Y)*node.YScale + e.Evaluate(c[1], ctx)
			z := float64(ctx.Z)*node.XZScale + e.Evaluate(c[2], ctx)
			return noise.Value(x, y, z)
		}
		x := float64(ctx.X)*node.XZScale + e.child(node, 0, ctx)
		y := float64(ctx.Y)*node.YScale + e.child(node, 1, ctx)
		z := float64(ctx.Z)*node.XZScale + e.child(node, 2, ctx)
		return noise.Value(x, y, z)
	case nodeShift, nodeShiftA, nodeShiftB:
		noise := node.NoiseRef
		if noise == nil {
			noise = e.noise(node.Noise)
		}
		x, y, z := float64(ctx.X), float64(ctx.Y), float64(ctx.Z)
		switch kind {
		case nodeShiftA:
			y = 0
		case nodeShiftB:
			x, y, z = z, x, 0
		}
		return noise.Value(x*0.25, y*0.25, z*0.25) * 4
	case nodeWeirdScaledSampler:
		var input float64
		if c := node.Children; len(c) >= 1 {
			input = e.Evaluate(c[0], ctx)
		} else {
			input = e.child(node, 0, ctx)
		}
		scale, err := r1602RarityScale(node, input)
		if err != nil {
			return e.recordError(err)
		}
		noise := node.NoiseRef
		if noise == nil {
			noise = e.noise(node.Noise)
		}
		return scale * math.Abs(noise.Value(
			float64(ctx.X)/scale,
			float64(ctx.Y)/scale,
			float64(ctx.Z)/scale,
		))
	case nodeRangeChoice:
		if c := node.Children; len(c) >= 3 {
			value := e.Evaluate(c[0], ctx)
			if value >= node.Min && value < node.Max {
				return e.Evaluate(c[1], ctx)
			}
			return e.Evaluate(c[2], ctx)
		}
		value := e.child(node, 0, ctx)
		if value >= node.Min && value < node.Max {
			return e.child(node, 1, ctx)
		}
		return e.child(node, 2, ctx)
	case nodeBlendDensity:
		// 没有邻区块混合时原版 Blender.blendDensity 是恒等变换。
		if c := node.Children; len(c) >= 1 {
			return e.Evaluate(c[0], ctx)
		}
		return e.child(node, 0, ctx)
	case nodeEndIslands:
		return endIslandsValue(e.noises.seed, ctx.X, ctx.Z)
	case nodeBlendAlpha:
		return 1
	case nodeBlendOffset:
		return 0
	case nodeFlatCache:
		// 原版 euu$g(FlatCache)：在区块内按 4 格对齐的 (x, z) 网格预计算，
		// 子节点固定以 y=0 求值；同一石英列复用到整列方块（与 y 无关）。
		return e.flatColumnValue(node, ctx)
	case nodeCache2D:
		// 原版 euu$d(Cache2D)：以精确 (x, z) 为键缓存最近一次结果。
		// 这里保留整块地图以适配区块采样时 z 为内层的遍历顺序（语义相同）。
		return e.columnValue(node, ctx)
	case nodeCacheOnce:
		// 原版 euu$f：在同一个 NoiseChunk 求值格点内只算一次（单值缓存）。
		return e.onceValue(node, ctx)
	case nodeCacheAllInCell:
		// 原版 euu$e：一次算完整格 cellWidth×cellHeight×cellWidth 的方块值。
		return e.allInCellValue(node, ctx)
	case nodeSpline:
		if node.Spline == nil {
			return e.recordError(fmt.Errorf("vanilla: spline 节点缺少控制点表"))
		}
		// 原版 Spline.compute 先把坐标密度函数求值成 double、再窄化成 float 参与
		// CubicSpline 求值，最后 f2d 转回 double。
		return float64(e.evaluateSpline(node.Spline, ctx))
	case nodeOldBlendedNoise:
		if node.BlendedRef != nil {
			return node.BlendedRef.Value(ctx.X, ctx.Y, ctx.Z)
		}
		return e.blendedNoise(node).Value(ctx.X, ctx.Y, ctx.Z)
	case nodeInterpolated:
		return e.evaluateInterpolated(node, ctx)
	case nodeFindTopSurface:
		return e.evaluateFindTopSurface(node, ctx)
	}
	return e.recordError(fmt.Errorf("vanilla: 密度函数节点类型 %q 尚未实现求值", node.Type))
}

// evaluateSpline 求值原版 CubicSpline.Multipoint（float 精度）。
//
// 公式（按 bfe$e 字节码逐条复刻）：
//
//	if f < locations[0]  → linearExtend(f, ..., 0)
//	if f >= locations[n-1] → linearExtend(f, ..., n-1)
//	否则取区间 i，t = (f-loc[i])/(loc[i+1]-loc[i])，
//	  a = d[i]*(loc[i+1]-loc[i]) - (y[i+1]-y[i])
//	  b = -d[i+1]*(loc[i+1]-loc[i]) + (y[i+1]-y[i])
//	  result = lerp(t, y[i], y[i+1]) + t*(1-t)*lerp(t, a, b)
func (e *Evaluator) evaluateSpline(spline *Spline, ctx Context) float32 {
	points := spline.Points
	if len(points) == 0 {
		e.recordError(fmt.Errorf("vanilla: spline 没有控制点"))
		return float32(math.NaN())
	}
	coordinate := float32(e.Evaluate(spline.Coordinate, ctx))
	if len(points) == 1 {
		return linearExtendSpline(coordinate, points[0], e.splinePointValue(points[0], ctx))
	}
	last := len(points) - 1
	// 内联二分查找，避免 sort.Search 闭包开销。
	lo, hi := 0, len(points)
	for lo < hi {
		mid := int(uint(lo+hi) >> 1)
		if coordinate < float32(points[mid].Location) {
			hi = mid
		} else {
			lo = mid + 1
		}
	}
	index := lo - 1
	switch {
	case index < 0:
		return linearExtendSpline(coordinate, points[0], e.splinePointValue(points[0], ctx))
	case index == last:
		return linearExtendSpline(coordinate, points[last], e.splinePointValue(points[last], ctx))
	}
	first, second := points[index], points[index+1]
	start := float32(first.Location)
	end := float32(second.Location)
	t := (coordinate - start) / (end - start)
	y0 := e.splinePointValue(first, ctx)
	y1 := e.splinePointValue(second, ctx)
	slope0 := float32(first.Derivative)
	slope1 := float32(second.Derivative)
	a := slope0*(end-start) - (y1 - y0)
	b := -slope1*(end-start) + (y1 - y0)
	return lerpFloat(t, y0, y1) + t*(1-t)*lerpFloat(t, a, b)
}

// splinePointValue 取控制点的值：嵌套子样条按同一上下文递归求值。
func (e *Evaluator) splinePointValue(point SplinePoint, ctx Context) float32 {
	if point.Sub != nil {
		return e.evaluateSpline(point.Sub, ctx)
	}
	return float32(point.Value)
}

// linearExtendSpline 是 CubicSpline 在区间外的线性外推：导数为 0 时取端点值。
func linearExtendSpline(coordinate float32, point SplinePoint, value float32) float32 {
	derivative := float32(point.Derivative)
	if derivative == 0 {
		return value
	}
	return value + derivative*(coordinate-float32(point.Location))
}

// lerpFloat 是 Mth.lerp 的单精度版本：start + delta*(end-start)。
func lerpFloat(delta, start, end float32) float32 {
	return start + delta*(end-start)
}

// evaluateInterpolated 求值原版 NoiseChunk.NoiseInterpolator：
// 把子节点在 cellWidth×cellHeight×cellWidth 的单元格角点上采样，
// 再用方块在单元格内的相对偏移做三线性插值（线性，不是 smoothstep）。
//
// 性能：角点与整格 8 角点都做了缓存，所以同一格内的 128 个方块只会查一次表，
// 相邻格共享的 lattice 角点也只算一次。区块生成时每区块调用
// ResetInterpolationCache 释放缓存。
func (e *Evaluator) evaluateInterpolated(node *Node, ctx Context) float64 {
	if slot := node.GridSlot; slot > 0 {
		if slots := e.gridSlots; int(slot) <= len(slots) {
			if grid := slots[slot-1]; grid != nil {
				if value, ok := grid.sample(ctx); ok {
					return value
				}
			}
		}
	} else if len(e.grids) > 0 {
		if grid, ok := e.grids[node]; ok {
			if value, ok := grid.sample(ctx); ok {
				return value
			}
		}
	}
	var cellX, cellY, cellZ int
	var deltaX, deltaY, deltaZ float64
	if e.cellWidth == 4 && e.cellHeight == 8 {
		cellX = ctx.X &^ 3
		cellY = ctx.Y &^ 7
		cellZ = ctx.Z &^ 3
		deltaX = float64(ctx.X-cellX) * 0.25
		deltaY = float64(ctx.Y-cellY) * 0.125
		deltaZ = float64(ctx.Z-cellZ) * 0.25
	} else {
		cellX = floorDiv(ctx.X, e.cellWidth) * e.cellWidth
		cellY = floorDiv(ctx.Y, e.cellHeight) * e.cellHeight
		cellZ = floorDiv(ctx.Z, e.cellWidth) * e.cellWidth
		deltaX = float64(ctx.X-cellX) / float64(e.cellWidth)
		deltaY = float64(ctx.Y-cellY) / float64(e.cellHeight)
		deltaZ = float64(ctx.Z-cellZ) / float64(e.cellWidth)
	}

	corners := e.cellCornersPtr(node, cellX, cellY, cellZ)
	// 与原版 11 参数 Mth.lerp2 相同的嵌套顺序：x 最内，其次 y，最后 z。
	plane0 := lerp(deltaY,
		lerp(deltaX, corners[0][0][0], corners[1][0][0]),
		lerp(deltaX, corners[0][1][0], corners[1][1][0]))
	plane1 := lerp(deltaY,
		lerp(deltaX, corners[0][0][1], corners[1][0][1]),
		lerp(deltaX, corners[0][1][1], corners[1][1][1]))
	return lerp(deltaZ, plane0, plane1)
}

// columnValue 取 cache_2d 子节点在某个 (x, z) 的值并缓存
// （同一列的 384 个方块只算一次）。
func (e *Evaluator) columnValue(node *Node, ctx Context) float64 {
	if slot := int(node.Cache2DSlot); slot > 0 && slot <= e.cache2DCount {
		base := (slot - 1) * cache2DEntries
		idx := base + ((ctx.X & 31) << 5) + (ctx.Z & 31)
		buf := e.cache2DBuf
		entry := &buf[idx]
		if entry.gen == e.cacheGen && int(entry.x) == ctx.X && int(entry.z) == ctx.Z {
			return entry.value
		}
		var value float64
		if c := node.Children; len(c) >= 1 {
			value = e.Evaluate(c[0], ctx)
		} else {
			value = e.child(node, 0, ctx)
		}
		*entry = cache2DEntry{x: int32(ctx.X), z: int32(ctx.Z), gen: e.cacheGen, value: value}
		return value
	}
	key := columnKey{node: node, x: ctx.X, z: ctx.Z}
	if value, ok := e.columns[key]; ok {
		return value
	}
	value := e.child(node, 0, ctx)
	e.columns[key] = value
	return value
}

// flatColumnValue 按原版 FlatCache（euu$g）语义求值：
//   - x/z 向下对齐到 4 的倍数（QuartPos.toBlock(QuartPos.fromBlock(v))）；
//   - 子节点固定以 y=0 求值，因为原版在构造时用 euj.e(x, 0, z) 预计算；
//   - 同一 4×4 石英列的所有方块共享该值。
func (e *Evaluator) flatColumnValue(node *Node, ctx Context) float64 {
	qx := ctx.X >> 2
	qz := ctx.Z >> 2
	if slot := int(node.FlatSlot); slot > 0 && slot <= e.flatSlotCount {
		base := (slot - 1) * flatCacheEntries
		idx := base + ((qx & 7) << 3) + (qz & 7)
		buf := e.flatBuf
		entry := &buf[idx]
		if entry.gen == e.cacheGen && int(entry.qx) == qx && int(entry.qz) == qz {
			return entry.value
		}
		var value float64
		if c := node.Children; len(c) >= 1 {
			value = e.Evaluate(c[0], Context{X: qx << 2, Y: 0, Z: qz << 2})
		} else {
			value = e.child(node, 0, Context{X: qx << 2, Y: 0, Z: qz << 2})
		}
		*entry = flatCacheEntry{qx: int32(qx), qz: int32(qz), gen: e.cacheGen, value: value}
		return value
	}
	x := qx << 2
	z := qz << 2
	key := columnKey{node: node, x: x, z: z}
	if value, ok := e.flatColumns[key]; ok {
		return value
	}
	value := e.child(node, 0, Context{X: x, Y: 0, Z: z})
	e.flatColumns[key] = value
	return value
}

// onceValue 按原版 CacheOnce（euu$f）语义求值：同一个格点内重复引用只算一次。
// 原版只保留一个值（以 NoiseChunk 的 euu.F 为代次），这里用完整坐标作为
// 缓存有效性的判据；坐标变化即重算，结果与逐点求值完全一致。
func (e *Evaluator) onceValue(node *Node, ctx Context) float64 {
	if slot := int(node.OnceSlot); slot > 0 && slot <= len(e.onceSlots) {
		entry := &e.onceSlots[slot-1]
		if entry.gen == e.cacheGen && entry.ctx == ctx {
			return entry.value
		}
		var value float64
		if c := node.Children; len(c) >= 1 {
			value = e.Evaluate(c[0], ctx)
		} else {
			value = e.child(node, 0, ctx)
		}
		*entry = onceSlotEntry{ctx: ctx, gen: e.cacheGen, value: value}
		return value
	}
	if entry, ok := e.once[node]; ok && entry.valid && entry.ctx == ctx {
		return entry.value
	}
	value := e.child(node, 0, ctx)
	e.once[node] = onceValue{ctx: ctx, value: value, valid: true}
	return value
}

// allInCellValue 按原版 CacheAllInCell（euu$e）语义求值：首次访问某个单元格时
// 一次算完整格全部方块，之后按格内局部坐标查表。索引公式与字节码一致：
// ((cellHeight-1-localY)*cellWidth+localX)*cellWidth+localZ。
func (e *Evaluator) allInCellValue(node *Node, ctx Context) float64 {
	cellX := floorDiv(ctx.X, e.cellWidth) * e.cellWidth
	cellY := floorDiv(ctx.Y, e.cellHeight) * e.cellHeight
	cellZ := floorDiv(ctx.Z, e.cellWidth) * e.cellWidth
	key := cellKey{node: node, x: cellX, y: cellY, z: cellZ}
	values, ok := e.allCells[key]
	if !ok {
		if n := len(e.allCellFree); n > 0 {
			buf := e.allCellFree[n-1]
			e.allCellFree = e.allCellFree[:n-1]
			if cap(buf) >= e.allCellVolume {
				values = buf[:e.allCellVolume]
			} else {
				values = make([]float64, e.allCellVolume)
			}
		} else {
			values = make([]float64, e.allCellVolume)
		}
		cw, ch := e.cellWidth, e.cellHeight
		var child0 *Node
		if len(node.Children) > 0 {
			child0 = node.Children[0]
		}
		for localY := 0; localY < ch; localY++ {
			yBase := (ch - 1 - localY) * cw
			cy := cellY + localY
			for localX := 0; localX < cw; localX++ {
				xBase := (yBase + localX) * cw
				cx := cellX + localX
				for localZ := 0; localZ < cw; localZ++ {
					if child0 != nil {
						values[xBase+localZ] = e.Evaluate(child0, Context{X: cx, Y: cy, Z: cellZ + localZ})
					} else {
						values[xBase+localZ] = e.child(node, 0, Context{X: cx, Y: cy, Z: cellZ + localZ})
					}
				}
			}
		}
		e.allCells[key] = values
	}
	localX := ctx.X - cellX
	localY := ctx.Y - cellY
	localZ := ctx.Z - cellZ
	index := ((e.cellHeight-1-localY)*e.cellWidth+localX)*e.cellWidth + localZ
	return values[index]
}

// cellCornersPtr 返回某个单元格 8 个角点的值指针（先查 32 槽直接映射缓存，未命中再查 map）。
func (e *Evaluator) cellCornersPtr(node *Node, cellX, cellY, cellZ int) *[2][2][2]float64 {
	slot := (int(node.GridSlot)*31 ^ (cellX >> 2) ^ ((cellY >> 3) * 17) ^ ((cellZ >> 2) * 5)) & 255
	entry := &e.cellFast[slot]
	if entry.gen == e.cacheGen && entry.node == node && entry.x == cellX && entry.y == cellY && entry.z == cellZ {
		return &entry.corners
	}
	key := cellKey{node: node, x: cellX, y: cellY, z: cellZ}
	corners, ok := e.cells[key]
	if !ok {
		cw := e.cellWidth
		ch := e.cellHeight
		corners[0][0][0] = e.cornerValue(node, cellX, cellY, cellZ)
		corners[0][0][1] = e.cornerValue(node, cellX, cellY, cellZ+cw)
		corners[0][1][0] = e.cornerValue(node, cellX, cellY+ch, cellZ)
		corners[0][1][1] = e.cornerValue(node, cellX, cellY+ch, cellZ+cw)
		corners[1][0][0] = e.cornerValue(node, cellX+cw, cellY, cellZ)
		corners[1][0][1] = e.cornerValue(node, cellX+cw, cellY, cellZ+cw)
		corners[1][1][0] = e.cornerValue(node, cellX+cw, cellY+ch, cellZ)
		corners[1][1][1] = e.cornerValue(node, cellX+cw, cellY+ch, cellZ+cw)
		e.cells[key] = corners
	}
	entry.node = node
	entry.x = cellX
	entry.y = cellY
	entry.z = cellZ
	entry.gen = e.cacheGen
	entry.corners = corners
	return &entry.corners
}

// cornerValue 取 interpolated 子节点在某个格点上的值，并按（节点, 坐标）缓存。
// 相邻单元格共享角点，缓存后每区块每个节点的 lattice 只算一次。
func (e *Evaluator) cornerValue(node *Node, x, y, z int) float64 {
	slot := (int(node.GridSlot)*31 ^ (x >> 2) ^ ((y >> 3) * 17) ^ ((z >> 2) * 5)) & 1023
	fast := &e.cornerFast[slot]
	if fast.gen == e.cacheGen && fast.node == node && fast.x == x && fast.y == y && fast.z == z {
		return fast.value
	}
	key := cornerKey{node: node, x: x, y: y, z: z}
	if value, ok := e.corners[key]; ok {
		*fast = cornerFastEntry{node: node, x: x, y: y, z: z, gen: e.cacheGen, value: value}
		return value
	}
	value := e.child(node, 0, Context{X: x, Y: y, Z: z})
	e.corners[key] = value
	*fast = cornerFastEntry{node: node, x: x, y: y, z: z, gen: e.cacheGen, value: value}
	return value
}

// evaluateFindTopSurface 求值原版 DensityFunctions.FindTopSurface：
// 从 upperBound 按 cell_height 对齐后的高度开始，按 cell_height 步长向下找
// 第一个密度 > 0 的高度；找到不到则返回 lower_bound。
func (e *Evaluator) evaluateFindTopSurface(node *Node, ctx Context) float64 {
	cellHeight := node.CellHeight
	if cellHeight <= 0 {
		return e.recordError(fmt.Errorf("vanilla: find_top_surface 的 cell_height 必须为正: %d", cellHeight))
	}
	upper := e.child(node, 1, ctx)
	top := int(math.Floor(upper/float64(cellHeight))) * cellHeight
	if top <= node.LowerBound {
		return float64(node.LowerBound)
	}
	var child0 *Node
	if len(node.Children) > 0 {
		child0 = node.Children[0]
	}
	for y := top; y >= node.LowerBound; y -= cellHeight {
		var val float64
		if child0 != nil {
			val = e.Evaluate(child0, Context{X: ctx.X, Y: y, Z: ctx.Z})
		} else {
			val = e.child(node, 0, Context{X: ctx.X, Y: y, Z: ctx.Z})
		}
		if val > 0 {
			return float64(y)
		}
	}
	return float64(node.LowerBound)
}

// floorDiv 是向下取整的整数除法（原版 Mth.floorDiv）。
func floorDiv(value, divisor int) int {
	quotient := value / divisor
	if value%divisor != 0 && (value < 0) != (divisor < 0) {
		quotient--
	}
	return quotient
}

// blendedNoise 返回节点对应的 BlendedNoise。实例由 NoiseRegistry 跨求值
// 会话共享（完全只读），这里保留每会话的指针缓存以避免重复加锁。
func (e *Evaluator) blendedNoise(node *Node) *BlendedNoise {
	if noise, ok := e.blended[node]; ok {
		return noise
	}
	noise := e.noises.BlendedNoiseFor(node)
	e.blended[node] = noise
	return noise
}

// child 返回第 index 个子节点并求值。
func (e *Evaluator) child(node *Node, index int, ctx Context) float64 {
	if index < 0 || index >= len(node.Children) {
		return e.recordError(fmt.Errorf("vanilla: 节点 %q 缺少第 %d 个子节点", node.Type, index))
	}
	return e.Evaluate(node.Children[index], ctx)
}

// mappedValue 实现原版 DensityFunctions.Mapped（Mapped.Type 的 ordinal 顺序为
// ABS/SQUARE/CUBE/HALF_NEGATIVE/QUARTER_NEGATIVE/INVERT/SQUEEZE）。
func mappedValue(kind nodeKind, value float64) (float64, error) {
	switch kind {
	case nodeAbs:
		return math.Abs(value), nil
	case nodeSquare:
		return value * value, nil
	case nodeCube:
		return value * value * value, nil
	case nodeHalfNegative:
		if value > 0 {
			return value, nil
		}
		return value * 0.5, nil
	case nodeQuarterNegative:
		if value > 0 {
			return value, nil
		}
		return value * 0.25, nil
	case nodeInvert:
		return 1 / value, nil
	case nodeSqueeze:
		clamped := clampValue(value, -1, 1)
		return clamped/2 - clamped*clamped*clamped/24, nil
	}
	return math.NaN(), fmt.Errorf("vanilla: 未知的 Mapped 类型 %d", kind)
}

// r1602RarityScale avoids string comparison on the hot path by dispatching on
// the pre-encoded r1602RarityKind field.
func r1602RarityScale(node *Node, value float64) (float64, error) {
	switch node.r1602RarityKind {
	case r1602RarityType1:
		switch {
		case value < -0.5:
			return 0.75, nil
		case value < 0:
			return 1, nil
		case value < 0.5:
			return 1.5, nil
		default:
			return 2, nil
		}
	case r1602RarityType2:
		switch {
		case value < -0.75:
			return 0.5, nil
		case value < -0.5:
			return 0.75, nil
		case value < 0.5:
			return 1, nil
		case value < 0.75:
			return 2, nil
		default:
			return 3, nil
		}
	}
	return rarityScale(node.RarityMapper, value)
}

// rarityScale 实现原版 WeirdScaledSampler.RarityValueMapper 的缩放函数
// （按 eux$a 的 a/b 两个静态方法字节码复刻）。
func rarityScale(mapper string, value float64) (float64, error) {
	switch mapper {
	case "type_1":
		switch {
		case value < -0.5:
			return 0.75, nil
		case value < 0:
			return 1, nil
		case value < 0.5:
			return 1.5, nil
		default:
			return 2, nil
		}
	case "type_2":
		switch {
		case value < -0.75:
			return 0.5, nil
		case value < -0.5:
			return 0.75, nil
		case value < 0.5:
			return 1, nil
		case value < 0.75:
			return 2, nil
		default:
			return 3, nil
		}
	}
	return math.NaN(), fmt.Errorf("vanilla: 未知的 rarity_value_mapper %q", mapper)
}

// clampValue 是 Mth.clamp。
func clampValue(value, minValue, maxValue float64) float64 {
	if value < minValue {
		return minValue
	}
	if value > maxValue {
		return maxValue
	}
	return value
}

// clampedMap 是 Mth.clampedMap = clampedLerp(inverseLerp(...), ...)。
func clampedMap(value, fromMin, fromMax, toMin, toMax float64) float64 {
	return clampedLerp(inverseLerp(value, fromMin, fromMax), toMin, toMax)
}

// inverseLerp 是 Mth.inverseLerp：(value - from) / (to - from)。
func inverseLerp(value, from, to float64) float64 {
	return (value - from) / (to - from)
}

// clampedLerp 是 Mth.clampedLerp：delta 夹到 [0,1] 后做线性插值。
func clampedLerp(delta, from, to float64) float64 {
	if delta < 0 {
		return from
	}
	if delta > 1 {
		return to
	}
	return from + delta*(to-from)
}

// lerpUnclamped 是 Mth.lerp：不做夹取的线性插值。
// 原版 NoiseBasedAquifer 用的是 Mth.b(DDDDD)，即
// lerp(inverseLerp(value, from, to), newFrom, newTo)，delta 可能超出 [0,1]。
func lerpUnclamped(delta, from, to float64) float64 {
	return from + delta*(to-from)
}

// roundToward 是 Mth.roundToward(double, int)：向下取整到 interval 的倍数。
func roundToward(value float64, interval int) int {
	return int(math.Floor(value/float64(interval))) * interval
}
