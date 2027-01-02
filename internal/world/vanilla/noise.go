//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"math"
	"strconv"
)

// ImprovedNoise 是原版 perlin 噪声（net.minecraft.world.level.levelgen.synth.ImprovedNoise）。
// 按 1.21.11 服务端字节码对齐：
//   - xo/yo/zo = nextDouble()*256；
//   - p[256] 先填 0..255，再对 i∈[0,256) 取 j=nextInt(256-i) 交换 p[i]/p[i+j]；
//   - noise(x,y,z) 等价 noise(x,y,z,0,0)（y 夹取参数为 0 时无 y 抹平）；
//   - 梯度为 SimplexNoise.GRADIENT 的 16 项整型表，点积无归一化。
type ImprovedNoise struct {
	xo, yo, zo float64
	p          [512]uint8
}

// NewImprovedNoise 用给定随机源构造噪声（等价原版 new ImprovedNoise(RandomSource)）。
func NewImprovedNoise(random *Xoroshiro) *ImprovedNoise {
	noise := &ImprovedNoise{
		xo: random.NextDouble() * 256,
		yo: random.NextDouble() * 256,
		zo: random.NextDouble() * 256,
	}
	for i := 0; i < 256; i++ {
		noise.p[i] = uint8(i)
	}
	for i := 0; i < 256; i++ {
		j := random.NextInt(256 - i)
		noise.p[i], noise.p[i+j] = noise.p[i+j], noise.p[i]
	}
	copy(noise.p[256:], noise.p[:256])
	return noise
}

// NewImprovedNoiseLegacy 用 LegacyRandomSource 构造 ImprovedNoise
// （原版 new ImprovedNoise(RandomSource)，但随机源是 legacy LCG）。
func NewImprovedNoiseLegacy(random *legacyRandom) *ImprovedNoise {
	noise := &ImprovedNoise{
		xo: random.nextDouble() * 256,
		yo: random.nextDouble() * 256,
		zo: random.nextDouble() * 256,
	}
	for i := 0; i < 256; i++ {
		noise.p[i] = uint8(i)
	}
	for i := 0; i < 256; i++ {
		j := random.nextIntBounded(256 - i)
		noise.p[i], noise.p[i+j] = noise.p[i+j], noise.p[i]
	}
	copy(noise.p[256:], noise.p[:256])
	return noise
}

// fastFloor 等价 int(math.Floor(v))，用于有限坐标的热路径。
func fastFloor(v float64) int {
	i := int(v)
	if v < float64(i) {
		return i - 1
	}
	return i
}

// fastFloorFrac 同时返回 floor(v) 与 v - floor(v)，避免重复执行 int→float64 转换。
// 当 |v| < 2^52 时 fi 与 fi-1 均精确可表示，与 v - float64(fastFloor(v)) 逐位一致；
// 当 |v| >= 2^52 且落在 int64 范围内时 v 为精确整数，不会进入 v < fi 分支。
func fastFloorFrac(v float64) (int, float64) {
	i := int(v)
	fi := float64(i)
	if v < fi {
		return i - 1, v - (fi - 1)
	}
	return i, v - fi
}

// Noise 返回 (x, y, z) 处的 perlin 噪声（等价原版 ImprovedNoise.noise(x,y,z)）。
func (n *ImprovedNoise) Noise(x, y, z float64) float64 {
	i, dx := fastFloorFrac(x + n.xo)
	j, dy := fastFloorFrac(y + n.yo)
	k, dz := fastFloorFrac(z + n.zo)
	fx := dx * dx * dx * (dx*(dx*6-15) + 10)
	fy := dy * dy * dy * (dy*(dy*6-15) + 10)
	fz := dz * dz * dz * (dz*(dz*6-15) + 10)

	i0 := i & 255
	j0 := j & 255
	k0 := k & 255
	a := int(n.p[i0]) + j0
	b := int(n.p[i0+1]) + j0
	p0 := int(n.p[a]) + k0
	q0 := int(n.p[a+1]) + k0
	p1 := int(n.p[b]) + k0
	q1 := int(n.p[b+1]) + k0

	d1, e1, f1 := dx-1, dy-1, dz-1
	c000 := gradDot(int(n.p[p0]), dx, dy, dz)
	c100 := gradDot(int(n.p[p1]), d1, dy, dz)
	c010 := gradDot(int(n.p[q0]), dx, e1, dz)
	c110 := gradDot(int(n.p[q1]), d1, e1, dz)
	c001 := gradDot(int(n.p[p0+1]), dx, dy, f1)
	c101 := gradDot(int(n.p[p1+1]), d1, dy, f1)
	c011 := gradDot(int(n.p[q0+1]), dx, e1, f1)
	c111 := gradDot(int(n.p[q1+1]), d1, e1, f1)

	x00 := c000 + fx*(c100-c000)
	x10 := c010 + fx*(c110-c010)
	x01 := c001 + fx*(c101-c001)
	x11 := c011 + fx*(c111-c011)
	y0 := x00 + fy*(x10-x00)
	y1 := x01 + fy*(x11-x01)
	return y0 + fz*(y1-y0)
}

// NoiseSmeared 等价原版 ImprovedNoise.noise(x, y, z, yScale, yMax)：
// 沿 y 轴把采样点按 yScale 量化（OldBlendedNoise 用它抹平层间跳变）。
// 量化后的偏移用于取 8 个角点，而 y 方向的插值系数仍用未量化的 h（原版 local 10）。
func (n *ImprovedNoise) NoiseSmeared(x, y, z, yScale, yMax float64) float64 {
	i, dx := fastFloorFrac(x + n.xo)
	j, hy := fastFloorFrac(y + n.yo)
	k, dz := fastFloorFrac(z + n.zo)
	smear := 0.0
	if yScale != 0 {
		bound := hy
		if yMax >= 0 && yMax < hy {
			bound = yMax
		}
		smear = math.Floor(bound/yScale+1.0000000116860974e-7) * yScale
	}
	// 原版 sampleAndLerp 的第四个 double 参数保留未抹平的本地 y（local 10），
	// y 方向的插值系数用 fade(hy)，而梯度偏移用 hy-smear。两者不能混用。
	fx := dx * dx * dx * (dx*(dx*6-15) + 10)
	fy := hy * hy * hy * (hy*(hy*6-15) + 10)
	fz := dz * dz * dz * (dz*(dz*6-15) + 10)
	e := hy - smear

	i0 := i & 255
	j0 := j & 255
	k0 := k & 255
	a := int(n.p[i0]) + j0
	b := int(n.p[i0+1]) + j0
	p0 := int(n.p[a]) + k0
	q0 := int(n.p[a+1]) + k0
	p1 := int(n.p[b]) + k0
	q1 := int(n.p[b+1]) + k0

	d1, e1, f1 := dx-1, e-1, dz-1
	c000 := gradDot(int(n.p[p0]), dx, e, dz)
	c100 := gradDot(int(n.p[p1]), d1, e, dz)
	c010 := gradDot(int(n.p[q0]), dx, e1, dz)
	c110 := gradDot(int(n.p[q1]), d1, e1, dz)
	c001 := gradDot(int(n.p[p0+1]), dx, e, f1)
	c101 := gradDot(int(n.p[p1+1]), d1, e, f1)
	c011 := gradDot(int(n.p[q0+1]), dx, e1, f1)
	c111 := gradDot(int(n.p[q1+1]), d1, e1, f1)

	x00 := c000 + fx*(c100-c000)
	x10 := c010 + fx*(c110-c010)
	x01 := c001 + fx*(c101-c001)
	x11 := c011 + fx*(c111-c011)
	y0 := x00 + fy*(x10-x00)
	y1 := x01 + fy*(x11-x01)
	return y0 + fz*(y1-y0)
}

// sampleXYZ 展开 blendXYZ 的 8 角点梯度点积与三线性插值。
// 使用加倍置换表 p[512]：每次查表最多一次 &255，且整张表仅占 8 条缓存行。
func (n *ImprovedNoise) sampleXYZ(i, j, k int, d, e, f, fx, fy, fz float64) float64 {
	i0 := i & 255
	j0 := j & 255
	k0 := k & 255
	a := int(n.p[i0]) + j0
	b := int(n.p[i0+1]) + j0
	p0 := int(n.p[a]) + k0
	q0 := int(n.p[a+1]) + k0
	p1 := int(n.p[b]) + k0
	q1 := int(n.p[b+1]) + k0

	d1, e1, f1 := d-1, e-1, f-1
	c000 := gradDot(int(n.p[p0]), d, e, f)
	c100 := gradDot(int(n.p[p1]), d1, e, f)
	c010 := gradDot(int(n.p[q0]), d, e1, f)
	c110 := gradDot(int(n.p[q1]), d1, e1, f)
	c001 := gradDot(int(n.p[p0+1]), d, e, f1)
	c101 := gradDot(int(n.p[p1+1]), d1, e, f1)
	c011 := gradDot(int(n.p[q0+1]), d, e1, f1)
	c111 := gradDot(int(n.p[q1+1]), d1, e1, f1)

	x00 := c000 + fx*(c100-c000)
	x10 := c010 + fx*(c110-c010)
	x01 := c001 + fx*(c101-c001)
	x11 := c011 + fx*(c111-c011)
	y0 := x00 + fy*(x10-x00)
	y1 := x01 + fy*(x11-x01)
	return y0 + fz*(y1-y0)
}

// perm 返回置换表第 index & 255 项（0–255）。
func (n *ImprovedNoise) perm(index int) int {
	return int(n.p[index&255])
}

// blendOrder 决定三轴插值的嵌套顺序；由对拍测试确定原版使用哪一种。
type blendOrder uint8

const (
	blendXYZ blendOrder = iota // 先 x，再 y，最后 z
	blendXZY
	blendYXZ
	blendYZX
	blendZXY
	blendZYX
)

// sampleAndLerp 在立方体 8 个角上取梯度点积并按 order 做三轴插值。
func (n *ImprovedNoise) sampleAndLerp(i, j, k int, d, e, f float64, order blendOrder) float64 {
	return n.sampleAndLerpWithDeltas(i, j, k, d, e, f, [3]float64{fade(d), fade(e), fade(f)}, order)
}

// sampleAndLerpWithDeltas 同 sampleAndLerp，但插值系数由调用方给出（已做 fade）。
func (n *ImprovedNoise) sampleAndLerpWithDeltas(i, j, k int, d, e, f float64, deltas [3]float64, order blendOrder) float64 {
	if order == blendXYZ {
		// 世界生成只使用 blendXYZ；直接展开 8 个角点和三次插值，
		// 避免为每个噪声采样创建闭包/三维数组（profiling 中占比较高）。
		p0 := n.perm(n.perm(i) + j)
		p1 := n.perm(n.perm(i+1) + j)
		q0 := n.perm(n.perm(i) + j + 1)
		q1 := n.perm(n.perm(i+1) + j + 1)
		c000 := gradDot(n.perm(p0+k), d, e, f)
		c001 := gradDot(n.perm(p0+k+1), d, e, f-1)
		c010 := gradDot(n.perm(q0+k), d, e-1, f)
		c011 := gradDot(n.perm(q0+k+1), d, e-1, f-1)
		c100 := gradDot(n.perm(p1+k), d-1, e, f)
		c101 := gradDot(n.perm(p1+k+1), d-1, e, f-1)
		c110 := gradDot(n.perm(q1+k), d-1, e-1, f)
		c111 := gradDot(n.perm(q1+k+1), d-1, e-1, f-1)
		dx, dy, dz := deltas[0], deltas[1], deltas[2]
		return lerp(dz,
			lerp(dy,
				lerp(dx, c000, c100),
				lerp(dx, c010, c110)),
			lerp(dy,
				lerp(dx, c001, c101),
				lerp(dx, c011, c111)))
	}
	var cube [2][2][2]float64
	for ix := 0; ix < 2; ix++ {
		for iy := 0; iy < 2; iy++ {
			for iz := 0; iz < 2; iz++ {
				index := n.perm(n.perm(i+ix) + j + iy)
				index = n.perm(index + k + iz)
				cube[ix][iy][iz] = gradDot(index, d-float64(ix), e-float64(iy), f-float64(iz))
			}
		}
	}
	var order3 [3]int
	switch order {
	case blendXZY:
		order3 = [3]int{0, 2, 1}
	case blendYXZ:
		order3 = [3]int{1, 0, 2}
	case blendYZX:
		order3 = [3]int{1, 2, 0}
	case blendZXY:
		order3 = [3]int{2, 0, 1}
	default:
		order3 = [3]int{2, 1, 0}
	}
	// at 按（内层, 中层, 外层）三轴的位取角点值。
	at := func(inner, middle, outer int) float64 {
		var bits [3]int
		bits[order3[0]] = inner
		bits[order3[1]] = middle
		bits[order3[2]] = outer
		return cube[bits[0]][bits[1]][bits[2]]
	}
	innerDelta := deltas[order3[0]]
	middleDelta := deltas[order3[1]]
	outerDelta := deltas[order3[2]]
	plane := func(outer, middle int) float64 {
		return lerp(innerDelta, at(0, middle, outer), at(1, middle, outer))
	}
	return lerp(outerDelta,
		lerp(middleDelta, plane(0, 0), plane(0, 1)),
		lerp(middleDelta, plane(1, 0), plane(1, 1)))
}

// fade 是 perlin 的五次平滑曲线（原版 Mth.k）。
func fade(value float64) float64 {
	return value * value * value * (value*(value*6-15) + 10)
}

// lerp 是线性插值（原版 Mth.d：from + delta*(to-from)）。
func lerp(delta, first, second float64) float64 {
	return first + delta*(second-first)
}

// gradDot 计算第 index & 15 个梯度与 (x, y, z) 的点积（原版 SimplexNoise.dot，无归一化）。
// 使用无分支查表避免随机置换引起的分支预测失败。
func gradDot(index int, x, y, z float64) float64 {
	g := &perlinGradients[index&15]
	return g[0]*x + g[1]*y + g[2]*z
}

// perlinGradients 是原版 SimplexNoise.GRADIENT 的 16 项表
// （末 4 项非前 4 项的顺序重复，按 1.21.11 静态初始化读出）。
// 填充第 4 维为 0 以 32 字节（2 的幂）对齐，避免 24 字节步长乘法并防止跨缓存行。
var perlinGradients = [16][4]float64{
	{1, 1, 0, 0}, {-1, 1, 0, 0}, {1, -1, 0, 0}, {-1, -1, 0, 0},
	{1, 0, 1, 0}, {-1, 0, 1, 0}, {1, 0, -1, 0}, {-1, 0, -1, 0},
	{0, 1, 1, 0}, {0, -1, 1, 0}, {0, 1, -1, 0}, {0, -1, -1, 0},
	{1, 1, 0, 0}, {0, -1, 1, 0}, {-1, 1, 0, 0}, {0, -1, -1, 0},
}

// noiseOctaveDraws 是构造一个 ImprovedNoise 在随机源上的推进量：
// 3 次 nextDouble 折合 6 次 nextInt()，加 256 次洗牌，共 262。
// 原版 PerlinNoise 对零振幅八度用 RandomSource.consumeCount(262) 跳过。
const noiseOctaveDraws = 262

// wrap 等价原版 PerlinNoise.wrap：把坐标折回 ±33554432 的区间，
// 避免浮点精度在地图边缘之外退化。原版用 (long)Math.floor(...)，Java 的
// double→long 转换会饱和，这里显式复刻饱和行为。
func wrap(value float64) float64 {
	// 世界生成坐标几乎总在 ±33554432 内，此时 wrap 是恒等变换。
	if value > -33554432 && value < 33554432 {
		return value
	}
	scaled := value/33554432 + 0.5
	var floored int64
	switch {
	case scaled >= 9223372036854775807.0:
		floored = math.MaxInt64
	case scaled <= -9223372036854775808.0:
		floored = math.MinInt64
	default:
		floored = int64(math.Floor(scaled))
	}
	return value - float64(floored)*33554432
}

// skipRandomDraws 等价原版 RandomSource.consumeCount：连续取 count 次 nextInt()。
// 对 Xoroshiro 而言每次 nextInt() 恰好消耗一个 nextLong()。
func skipRandomDraws(random *Xoroshiro, count int) {
	for i := 0; i < count; i++ {
		random.NextLong()
	}
}

type perlinOctave struct {
	noise       *ImprovedNoise
	inputFactor float64
	amplitude   float64
	valueFactor float64
}

// PerlinNoise 等价原版 net.minecraft.world.level.levelgen.synth.PerlinNoise 的
// 非 legacy 路径：按八度把多个 ImprovedNoise 用振幅加权叠加。
type PerlinNoise struct {
	amplitudes            []float64
	levels                []*ImprovedNoise
	octaves               []perlinOctave
	maxInputFactor        float64
	lowestFreqInputFactor float64
	lowestFreqValueFactor float64
	maxValue              float64
}

// NewPerlinNoise 等价原版 PerlinNoise.create(RandomSource, int, DoubleList)。
//
// 随机源推进顺序按 1.21.11 字节码逐条复刻：
//  1. 先无条件构造一个 ImprovedNoise（作为最低频八度复用）；
//  2. 仅当最低频八度下标落在振幅表内且振幅非零时使用它，否则这份随机数被丢弃；
//  3. 对更低频（下标递减）的每个八度：振幅非零则新建 ImprovedNoise，
//     振幅为零（或越界）则 consumeCount(262) 跳过；
//  4. 校验实际构造的层数等于非零振幅个数；
//  5. 最低频八度不得高于 -(size-1)（原版“暂时禁用正八度”）。
func NewPerlinNoise(random *Xoroshiro, firstOctave int, amplitudes []float64) *PerlinNoise {
	size := len(amplitudes)
	if size == 0 {
		return &PerlinNoise{}
	}
	perlin := &PerlinNoise{
		amplitudes: append([]float64(nil), amplitudes...),
		levels:     make([]*ImprovedNoise, size),
	}
	minOctave := -firstOctave
	shared := NewImprovedNoise(random)
	if minOctave >= 0 && minOctave < size && perlin.amplitudes[minOctave] != 0 {
		perlin.levels[minOctave] = shared
	}
	for i := minOctave - 1; i >= 0; i-- {
		if i < size && perlin.amplitudes[i] != 0 {
			perlin.levels[i] = NewImprovedNoise(random)
			continue
		}
		skipRandomDraws(random, noiseOctaveDraws)
	}
	posStart := minOctave + 1
	if posStart < 0 {
		posStart = 0
	}
	for i := posStart; i < size; i++ {
		if perlin.amplitudes[i] != 0 {
			perlin.levels[i] = NewImprovedNoise(random)
			continue
		}
		skipRandomDraws(random, noiseOctaveDraws)
	}
	perlin.initFactors(firstOctave)
	return perlin
}

// NewPerlinNoiseLegacySource 是 PerlinNoise.createLegacy 的 LegacyRandomSource
// 版本；geode 等旧式世界生成地物仍使用它。
func NewPerlinNoiseLegacySource(random *legacyRandom, firstOctave int, amplitudes []float64) *PerlinNoise {
	size := len(amplitudes)
	if size == 0 {
		return &PerlinNoise{}
	}
	positional := random.ForkPositional()
	perlin := &PerlinNoise{
		amplitudes: append([]float64(nil), amplitudes...),
		levels:     make([]*ImprovedNoise, size),
	}
	for i := 0; i < size; i++ {
		if perlin.amplitudes[i] == 0 {
			continue
		}
		perlin.levels[i] = NewImprovedNoiseLegacy(positional.FromHashOf("octave_" + strconv.Itoa(firstOctave+i)))
	}
	perlin.initFactors(firstOctave)
	return perlin
}

func NewNormalNoiseLegacySource(random *legacyRandom, firstOctave int, amplitudes []float64) *NormalNoise {
	first := NewPerlinNoiseLegacySource(random, firstOctave, amplitudes)
	second := NewPerlinNoiseLegacySource(random, firstOctave, amplitudes)
	return newNormalNoise(first, second, firstOctave, amplitudes)
}

// NewNormalNoiseLegacyNether 对应 NormalNoise.createLegacyNetherBiome：
// 两个 PerlinNoise 共用一条顺序 LegacyRandomSource，而不是按 octave 名字
// 派生独立随机流。下界的 temperature/vegetation 与噪声地形必须走这里。
func NewNormalNoiseLegacyNether(random *legacyRandom, firstOctave int, amplitudes []float64) *NormalNoise {
	first := newPerlinNoiseLegacySequential(random, firstOctave, amplitudes)
	second := newPerlinNoiseLegacySequential(random, firstOctave, amplitudes)
	return newNormalNoise(first, second, firstOctave, amplitudes)
}

// newPerlinNoiseLegacySequential 是 PerlinNoise.createLegacyForLegacyNetherBiome。
func newPerlinNoiseLegacySequential(random *legacyRandom, firstOctave int, amplitudes []float64) *PerlinNoise {
	size := len(amplitudes)
	if size == 0 {
		return &PerlinNoise{}
	}
	perlin := &PerlinNoise{
		amplitudes: append([]float64(nil), amplitudes...),
		levels:     make([]*ImprovedNoise, size),
	}
	minOctave := -firstOctave
	shared := NewImprovedNoiseLegacy(random)
	if minOctave >= 0 && minOctave < size && amplitudes[minOctave] != 0 {
		perlin.levels[minOctave] = shared
	}
	for i := minOctave - 1; i >= 0; i-- {
		if i < size && amplitudes[i] != 0 {
			perlin.levels[i] = NewImprovedNoiseLegacy(random)
			continue
		}
		random.consumeCount(262)
	}
	posStart := minOctave + 1
	if posStart < 0 {
		posStart = 0
	}
	for i := posStart; i < size; i++ {
		if amplitudes[i] != 0 {
			perlin.levels[i] = NewImprovedNoiseLegacy(random)
			continue
		}
		random.consumeCount(262)
	}
	perlin.initFactors(firstOctave)
	return perlin
}

// NewPerlinNoiseLegacy 等价原版 PerlinNoise.createLegacy(RandomSource, int, DoubleList)
// （混淆名 b）。这是世界生成实际使用的路径：每个非零振幅八度的 ImprovedNoise
// 都从 forkPositional() 派生的独立随机流取数，按 "octave_<n>" 的 MD5 命名，
// 因此不依赖创建顺序，也不存在“跳过一个 ImprovedNoise”的随机数消耗。
func NewPerlinNoiseLegacy(random *Xoroshiro, firstOctave int, amplitudes []float64) *PerlinNoise {
	size := len(amplitudes)
	if size == 0 {
		return &PerlinNoise{}
	}
	perlin := &PerlinNoise{
		amplitudes: append([]float64(nil), amplitudes...),
		levels:     make([]*ImprovedNoise, size),
	}
	positional := random.ForkPositional()
	for i := 0; i < size; i++ {
		if perlin.amplitudes[i] == 0 {
			continue
		}
		octave := firstOctave + i
		perlin.levels[i] = NewImprovedNoise(positional.FromHashOf("octave_" + strconv.Itoa(octave)))
	}
	perlin.initFactors(firstOctave)
	return perlin
}

// initFactors 计算原版构造函数尾部的两个八度因子与理论上界：
//
//	lowestFreqInputFactor = 2^firstOctave
//	lowestFreqValueFactor = 2^(n-1) / (2^n - 1)
//	maxValue              = valueFactor(2)
func (p *PerlinNoise) initFactors(firstOctave int) {
	size := len(p.amplitudes)
	p.lowestFreqInputFactor = math.Pow(2, float64(firstOctave))
	p.lowestFreqValueFactor = math.Pow(2, float64(size-1)) / (math.Pow(2, float64(size)) - 1)
	p.maxValue = p.valueFactor(2)
	p.octaves = p.octaves[:0]
	inputFactor := p.lowestFreqInputFactor
	valueFactor := p.lowestFreqValueFactor
	p.maxInputFactor = 0
	for i, level := range p.levels {
		if level != nil {
			p.octaves = append(p.octaves, perlinOctave{
				noise:       level,
				inputFactor: inputFactor,
				amplitude:   p.amplitudes[i],
				valueFactor: valueFactor,
			})
			if inputFactor > p.maxInputFactor {
				p.maxInputFactor = inputFactor
			}
		}
		inputFactor *= 2
		valueFactor /= 2
	}
}

// MaxValue 返回该噪声在 |input|≤2 时可能达到的最大绝对值（原版 maxValue()），
// 用于 NormalNoise 归一化。
func (p *PerlinNoise) MaxValue() float64 {
	return p.maxValue
}

// OctaveNoise 返回第 i 个八度的 ImprovedNoise（原版 getOctaveNoise：
// 下标从最高频开始，即 levels[len-1-i]；缺席的八度返回 nil）。
func (p *PerlinNoise) OctaveNoise(i int) *ImprovedNoise {
	if p == nil || i < 0 || i >= len(p.levels) {
		return nil
	}
	return p.levels[len(p.levels)-1-i]
}

// Value 返回 (x, y, z) 处的叠加噪声（原版 PerlinNoise.getValue(x,y,z)）。
func (p *PerlinNoise) Value(x, y, z float64) float64 {
	if p == nil {
		return 0
	}
	result := 0.0
	// 当最大缩放后的坐标全部落在 ±33554432 内时，wrap 是恒等变换，跳过每八度 3 次判断。
	limit := 33554432.0
	if p.maxInputFactor > 0 {
		maxAbs := math.Abs(x)
		if ay := math.Abs(y); ay > maxAbs {
			maxAbs = ay
		}
		if az := math.Abs(z); az > maxAbs {
			maxAbs = az
		}
		if maxAbs*p.maxInputFactor < limit {
			for i := range p.octaves {
				o := &p.octaves[i]
				f := o.inputFactor
				result += o.amplitude * o.noise.Noise(x*f, y*f, z*f) * o.valueFactor
			}
			return result
		}
	}
	for i := range p.octaves {
		o := &p.octaves[i]
		f := o.inputFactor
		result += o.amplitude * o.noise.Noise(wrap(x*f), wrap(y*f), wrap(z*f)) * o.valueFactor
	}
	return result
}

// valueFactor 等价原版私有方法 valueFactor(double)：按八度衰减后的振幅加权和。
func (p *PerlinNoise) valueFactor(value float64) float64 {
	result := 0.0
	factor := p.lowestFreqValueFactor
	for i, level := range p.levels {
		if level != nil {
			result += p.amplitudes[i] * value * factor
		}
		factor /= 2
	}
	return result
}

// normalNoiseInputFactor 是原版 NormalNoise.INPUT_FACTOR：第二份 PerlinNoise
// 采样时对坐标做的固定缩放，用于去相关。
const normalNoiseInputFactor = 1.0181268882175227

// NormalNoise 等价原版 net.minecraft.world.level.levelgen.synth.NormalNoise：
// 两份同参数、但随机相位不同的 PerlinNoise 相加后按 valueFactor 归一化，
// 使输出落在约 [-1, 1]。
type NormalNoise struct {
	// zero 用于 RandomState$NoiseWiringHelper 在 legacy 维度替换
	// minecraft:offset 的全零噪声。
	zero        bool
	first       *PerlinNoise
	second      *PerlinNoise
	firstOctave int
	amplitudes  []float64
	valueFactor float64
	maxValue    float64
}

// NewNormalNoise 等价原版 NormalNoise.create(RandomSource, NoiseParameters)。
//
// 注意：原版世界生成实际用的是 NewNormalNoiseLegacy（Noises.createNormalNoise
// 调的是 createLegacy）；这个非 legacy 版本仅用于对照测试。
func NewNormalNoise(random *Xoroshiro, firstOctave int, amplitudes []float64) *NormalNoise {
	first := NewPerlinNoise(random, firstOctave, amplitudes)
	second := NewPerlinNoise(random, firstOctave, amplitudes)
	return newNormalNoise(first, second, firstOctave, amplitudes)
}

// NewNormalNoiseLegacy 等价原版 NormalNoise.createLegacy(RandomSource, NoiseParameters)
// （混淆名 b），即原版世界生成（Noises.createNormalNoise）真正使用的路径。
func NewNormalNoiseLegacy(random *Xoroshiro, firstOctave int, amplitudes []float64) *NormalNoise {
	first := NewPerlinNoiseLegacy(random, firstOctave, amplitudes)
	second := NewPerlinNoiseLegacy(random, firstOctave, amplitudes)
	return newNormalNoise(first, second, firstOctave, amplitudes)
}

// newNormalNoise 完成两份 PerlinNoise 的归一化（原版构造函数的尾部）。
func newNormalNoise(first, second *PerlinNoise, firstOctave int, amplitudes []float64) *NormalNoise {
	minIndex, maxIndex := math.MaxInt32, math.MinInt32
	found := false
	for i, amplitude := range amplitudes {
		if amplitude != 0 {
			minIndex = min(minIndex, i)
			maxIndex = max(maxIndex, i)
			found = true
		}
	}
	if !found {
		return &NormalNoise{
			zero:        true,
			first:       first,
			second:      second,
			firstOctave: firstOctave,
			amplitudes:  append([]float64(nil), amplitudes...),
		}
	}
	valueFactor := 0.16666666666666666 / expectedDeviation(maxIndex-minIndex)
	return &NormalNoise{
		first:       first,
		second:      second,
		firstOctave: firstOctave,
		amplitudes:  append([]float64(nil), amplitudes...),
		valueFactor: valueFactor,
		maxValue:    (first.MaxValue() + second.MaxValue()) * valueFactor,
	}
}

// MaxValue 返回归一化后的理论上界（原版 maxValue()）。
func (n *NormalNoise) MaxValue() float64 {
	if n == nil || n.zero {
		return 0
	}
	return n.maxValue
}

// Value 返回 (x, y, z) 处的噪声值（原版 NormalNoise.getValue(x,y,z)）。
func (n *NormalNoise) Value(x, y, z float64) float64 {
	if n == nil || n.zero || n.first == nil || n.second == nil {
		return 0
	}
	scaledX := x * normalNoiseInputFactor
	scaledY := y * normalNoiseInputFactor
	scaledZ := z * normalNoiseInputFactor
	return (n.first.Value(x, y, z) + n.second.Value(scaledX, scaledY, scaledZ)) * n.valueFactor
}

// expectedDeviation 等价原版 NormalNoise.expectedDeviation(int)：
// 振幅跨度越小，叠加后的方差越接近单八度，需要更小的归一化分母。
func expectedDeviation(octaveSpan int) float64 {
	if octaveSpan <= -1 {
		return 0.1
	}
	return 0.1 * (1 + 1/float64(octaveSpan+1))
}
