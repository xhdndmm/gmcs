//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"crypto/md5"
	"encoding/binary"
	"math"
	"math/bits"
)

// 随机源：NextLong 与原版 XoroshiroRandomSource 逐位一致（用 tools/vgoracle 从官方
// jar 取到的 nextLong 序列校验，见 testdata/noise_oracle.json 与 random_test.go）。
// NextDouble / NextInt 由 ImprovedNoise 的 xo/yo/zo 与 256 项置换表、以及
// NormalNoise 的逐值对拍间接校验（same file，见 noise_test.go）。
//
// 原版 RandomSource.create(long) 构造 XoroshiroRandomSource，内部状态由
// RandomSupport.mixStafford13 生成（SplitMix64 的 mix13 变体）。
// nextLong 使用 xoroshiro128++（rotate-left 17 后相加）。

// mixStafford13 是原版 RandomSupport.mixStafford13（SplitMix64 的 finalizer）。
func mixStafford13(value uint64) uint64 {
	value = (value ^ (value >> 30)) * 0xBF58476D1CE4E5B9
	value = (value ^ (value >> 27)) * 0x94D049BB133111EB
	return value ^ (value >> 31)
}

// seed128 把 64 位种子扩展为 Xoroshiro 的 128 位初始状态。
//
// 与原版 RandomSupport.upgradeSeedTo128bit 一致（按 1.21.11 服务端字节码核对）：
//
//	low0  = seed ^ 0x6A09E667F3BCC909
//	high0 = low0 + 0x9E3779B97F4A7C15
//	lo    = mixStafford13(low0)
//	hi    = mixStafford13(high0)
func seed128(seed int64) (uint64, uint64) {
	low := uint64(seed) ^ 0x6A09E667F3BCC909
	high := low + 0x9E3779B97F4A7C15
	return mixStafford13(low), mixStafford13(high)
}

// Xoroshiro 是原版 Xoroshiro128++ 随机源（XoroshiroRandomSource 的核心）。
// 零值不可用，必须通过 NewXoroshiro 构造。
type Xoroshiro struct {
	lo, hi uint64
}

const (
	legacyRandomMask       = (uint64(1) << 48) - 1
	legacyRandomMultiplier = uint64(0x5DEECE66D)
	legacyRandomIncrement  = uint64(0xB)
)

// legacyRandom 既承载原版 LegacyRandomSource 的 48 位 LCG，也可以通过
// xoroshiro 字段切换成 BitRandomSource(XoroshiroRandomSource) 的语义。
//
// 1.21.11 中雕刻器使用 WorldgenRandom(new LegacyRandomSource(...))，而
// 地物装饰使用 WorldgenRandom(new XoroshiroRandomSource(...))。两者共享
// BitRandomSource 的 nextInt/nextLong/nextFloat/nextDouble 组合方式，区别
// 只在底层 next(bits) 的来源，因此用一个类型加后端指针即可精确复刻。
type legacyRandom struct {
	seed           uint64
	xoroshiro      *Xoroshiro
	gaussianCached bool
	gaussianValue  float64
}

func newLegacyRandom(seed int64) *legacyRandom {
	random := &legacyRandom{}
	random.setSeed(seed)
	return random
}

// newFeatureRandom 对应地物装饰使用的 new WorldgenRandom(new XoroshiroRandomSource(seed))。
func newFeatureRandom(seed int64) *legacyRandom {
	random := &legacyRandom{xoroshiro: NewXoroshiro(seed), gaussianCached: false}
	return random
}

func (r *legacyRandom) setSeed(seed int64) {
	if r.xoroshiro != nil {
		r.xoroshiro.lo, r.xoroshiro.hi = seed128(seed)
	} else {
		r.seed = (uint64(seed) ^ legacyRandomMultiplier) & legacyRandomMask
	}
	r.gaussianCached = false
}

func (r *legacyRandom) next(bits uint) uint32 {
	if r.xoroshiro != nil {
		return uint32(uint64(r.xoroshiro.NextLong()) >> (64 - bits))
	}
	r.seed = (r.seed*legacyRandomMultiplier + legacyRandomIncrement) & legacyRandomMask
	return uint32(r.seed >> (48 - bits))
}

func (r *legacyRandom) nextInt() int32 {
	return int32(r.next(32))
}

func (r *legacyRandom) nextIntBounded(bound int) int {
	if bound <= 0 {
		panic("vanilla: nextIntBounded 的 bound 必须为正")
	}
	if bound&(bound-1) == 0 {
		return int((int64(bound) * int64(r.next(31))) >> 31)
	}
	for {
		bits := int64(r.next(31))
		value := bits % int64(bound)
		if bits-value+int64(bound-1) <= int64(1<<31-1) {
			return int(value)
		}
	}
}

func (r *legacyRandom) nextLong() int64 {
	return int64(r.nextInt())<<32 + int64(r.nextInt())
}

// setLargeFeatureSeed 对应 WorldgenRandom.setLargeFeatureSeed 的 Legacy
// 随机数实现，供结构 GenerationContext 派生起点随机流。
func (r *legacyRandom) setLargeFeatureSeed(seed int64, chunkX, chunkZ int) {
	r.setSeed(seed)
	xMultiplier := r.nextLong()
	zMultiplier := r.nextLong()
	r.setSeed(int64(chunkX)*xMultiplier ^ int64(chunkZ)*zMultiplier ^ seed)
}

// consumeCount 对应 RandomSource.consumeCount：跳过 count 个无界 nextInt。
func (r *legacyRandom) consumeCount(count int) {
	for i := 0; i < count; i++ {
		r.nextInt()
	}
}

func (r *legacyRandom) nextBoolean() bool {
	return r.next(1) != 0
}

func (r *legacyRandom) nextFloat() float32 {
	return float32(r.next(24)) / (1 << 24)
}

func (r *legacyRandom) nextDouble() float64 {
	value := uint64(r.next(26))<<27 | uint64(r.next(27))
	return float64(value) / (1 << 53)
}

// nextGaussian 对应 java.util.Random.nextGaussian 的 Box-Muller 实现。
func (r *legacyRandom) nextGaussian() float64 {
	if r.gaussianCached {
		r.gaussianCached = false
		return r.gaussianValue
	}
	var v1, v2, s float64
	for {
		v1 = 2*r.nextDouble() - 1
		v2 = 2*r.nextDouble() - 1
		s = v1*v1 + v2*v2
		if s < 1 && s != 0 {
			break
		}
	}
	multiplier := math.Sqrt(-2 * math.Log(s) / s)
	r.gaussianValue = v2 * multiplier
	r.gaussianCached = true
	return v1 * multiplier
}

// worldgenRandom wraps LegacyRandomSource and implements the feature/carver seed
// derivation used by WorldgenRandom.setLargeFeatureSeed.
type worldgenRandom struct {
	*legacyRandom
}

func newWorldgenRandom() *worldgenRandom {
	return &worldgenRandom{legacyRandom: newLegacyRandom(0)}
}

// newFeatureWorldgenRandom 对应 applyBiomeDecoration 里的
// new WorldgenRandom(new XoroshiroRandomSource(...))。
func newFeatureWorldgenRandom() *worldgenRandom {
	return &worldgenRandom{legacyRandom: newFeatureRandom(0)}
}

// setDecorationSeed 对应 WorldgenRandom.setDecorationSeed：
//
//	setSeed(seed)
//	l = nextLong() | 1
//	m = nextLong() | 1
//	seed = chunkX*l + chunkZ*m ^ seed
//
// 返回新的种子，供同一区块内各个 generation step / feature 继续派生。
func (r *worldgenRandom) setDecorationSeed(seed int64, chunkX, chunkZ int) int64 {
	r.setSeed(seed)
	xMultiplier := r.nextLong() | 1
	zMultiplier := r.nextLong() | 1
	decorationSeed := int64(chunkX)*xMultiplier + int64(chunkZ)*zMultiplier ^ seed
	r.setSeed(decorationSeed)
	return decorationSeed
}

// setFeatureSeed 对应 WorldgenRandom.setFeatureSeed：
// seed + featureIndex + 10000*generationStep。
func (r *worldgenRandom) setFeatureSeed(seed int64, featureIndex, generationStep int) {
	r.setSeed(seed + int64(featureIndex) + int64(10000*generationStep))
}

func (r *worldgenRandom) setLargeFeatureSeed(seed int64, chunkX, chunkZ int) int64 {
	r.setSeed(seed)
	xMultiplier := r.nextLong()
	zMultiplier := r.nextLong()
	largeFeatureSeed := int64(chunkX)*xMultiplier ^ int64(chunkZ)*zMultiplier ^ seed
	r.setSeed(largeFeatureSeed)
	return largeFeatureSeed
}

// NewXoroshiro 用与 RandomSource.create(long) 相同的方式构造随机源。
func NewXoroshiro(seed int64) *Xoroshiro {
	lo, hi := seed128(seed)
	return &Xoroshiro{lo: lo, hi: hi}
}

// newXoroshiroState 直接指定 128 位状态（原版 XoroshiroRandomSource(long,long) /
// XoroshiroRandomSource(Seed128bit) 构造器不做额外混合）。
func newXoroshiroState(lo, hi uint64) *Xoroshiro {
	return &Xoroshiro{lo: lo, hi: hi}
}

// NextLong 返回下一个 64 位随机数（xoroshiro128++）。
func (r *Xoroshiro) NextLong() int64 {
	lo, hi := r.lo, r.hi
	result := rotateLeft64(lo+hi, 17) + lo
	hi ^= lo
	r.lo = rotateLeft64(lo, 49) ^ hi ^ (hi << 21)
	r.hi = rotateLeft64(hi, 28)
	return int64(result)
}

// NextDouble 返回 [0, 1) 的双精度随机数：取 nextLong 高 53 位再乘 2^-53
// （与原版 XoroshiroRandomSource.nextDouble 一致，已由 ImprovedNoise 的
// xo/yo/zo 逐值对拍验证）。
func (r *Xoroshiro) NextDouble() float64 {
	return float64(uint64(r.NextLong())>>11) * 0x1p-53
}

// NextInt 返回 [0, bound) 的随机整数，与原版 XoroshiroRandomSource.nextInt(int)
// 一致：取 nextLong 的**低 32 位**做 32×32→64 乘法，用乘积的高 32 位作为结果，
// 低位不足时按无符号余数阈值重试（Lemire 有界随机，等价原版的
// Integer.remainderUnsigned）。
func (r *Xoroshiro) NextInt(bound int) int {
	if bound <= 0 {
		panic("vanilla: NextInt 的 bound 必须为正")
	}
	limit := uint64(bound)
	if limit <= 0x80000000 && limit&(limit-1) == 0 {
		return int((uint64(r.NextLong()) & 0xFFFFFFFF) >> (32 - uint(bits.TrailingZeros64(limit))))
	}
	for {
		value := uint64(r.NextLong()) & 0xFFFFFFFF
		product := value * limit
		low := product & 0xFFFFFFFF
		if low < limit {
			threshold := (0xFFFFFFFF - limit + 1) % limit
			if low < threshold {
				continue
			}
		}
		return int(product >> 32)
	}
}

// rotateLeft64 是 Long.rotateLeft。
func rotateLeft64(value uint64, bits int) uint64 {
	return value<<bits | value>>(64-bits)
}

// NextFloat 返回 [0, 1) 的单精度随机数。
func (r *Xoroshiro) NextFloat() float32 {
	// XoroshiroRandomSource.nextFloat()：nextLong 的高 24 位乘 2^-24。
	return float32(uint64(r.NextLong())>>40) * (1.0 / (1 << 24))
}

// NextBoolean 等价原版 RandomSource.nextBoolean()：取 nextLong 的最低位。
func (r *Xoroshiro) NextBoolean() bool {
	return r.NextLong()&1 != 0
}

// NextIntBetween 等价原版 RandomSource.nextInt(int origin, int bound)：
// 1.21.11 bgr.a(origin, bound) 的默认实现是 nextInt(bound-origin+1)+origin，
// 即闭区间 [origin, bound]（参数名沿用原版，bound 是闭区间上界）。旧的
// 半开区间实现会让恶地粘土带的 spread/厚度少一次取值（例如 [9,15] 变成
// [9,14]），并错位后续随机流。
func (r *Xoroshiro) NextIntBetween(origin, bound int) int {
	if r == nil {
		return origin
	}
	span := int64(bound) - int64(origin) + 1
	if span <= 0 || span > math.MaxInt32 {
		return origin
	}
	return origin + r.NextInt(int(span))
}

// positionalRandomFactory 等价原版
// XoroshiroRandomSource.XoroshiroPositionalRandomFactory。
//
// 世界生成里的每个噪声都不直接从主随机源取数，而是用
//
//	random.forkPositional()                      // 连取两个 nextLong
//	.fromHashOf("minecraft:continentalness")     // 名字的 MD5 前 16 字节再与之异或
//
// 派生出一条独立的随机流，因此噪声实例的创建顺序不影响结果。
type positionalRandomFactory struct {
	lo, hi uint64
}

// ForkPositional 等价原版 RandomSource.forkPositional()：
// 连续取两个 nextLong 作为工厂的 128 位种子。
func (r *Xoroshiro) ForkPositional() positionalRandomFactory {
	return positionalRandomFactory{lo: uint64(r.NextLong()), hi: uint64(r.NextLong())}
}

// legacyPositionalRandomFactory 是原版 LegacyRandomSource 的
// LegacyPositionalRandomFactory：at/fromHashOf 都派生新的 LegacyRandomSource。
type legacyPositionalRandomFactory struct {
	seed int64
}

func (r *legacyRandom) ForkPositional() legacyPositionalRandomFactory {
	return legacyPositionalRandomFactory{seed: r.nextLong()}
}

func (f legacyPositionalRandomFactory) At(x, y, z int) *legacyRandom {
	return newLegacyRandom(mthGetSeed(x, y, z) ^ f.seed)
}

// AtFloat 等价 f.At(x, y, z).nextFloat()，零堆分配。
func (f legacyPositionalRandomFactory) AtFloat(x, y, z int) float32 {
	seed := (uint64(mthGetSeed(x, y, z)^f.seed) ^ legacyRandomMultiplier) & legacyRandomMask
	seed = (seed*legacyRandomMultiplier + legacyRandomIncrement) & legacyRandomMask
	return float32(uint32(seed>>(48-24))) / (1 << 24)
}

// AtDouble 等价 f.At(x, y, z).nextDouble()，零堆分配。
func (f legacyPositionalRandomFactory) AtDouble(x, y, z int) float64 {
	seed := (uint64(mthGetSeed(x, y, z)^f.seed) ^ legacyRandomMultiplier) & legacyRandomMask
	seed = (seed*legacyRandomMultiplier + legacyRandomIncrement) & legacyRandomMask
	hi := uint64(uint32(seed >> (48 - 26)))
	seed = (seed*legacyRandomMultiplier + legacyRandomIncrement) & legacyRandomMask
	lo := uint64(uint32(seed >> (48 - 27)))
	return float64(hi<<27|lo) / (1 << 53)
}

func (f legacyPositionalRandomFactory) FromHashOf(name string) *legacyRandom {
	return newLegacyRandom(int64(javaStringHash(name)) ^ f.seed)
}

func javaStringHash(value string) int32 {
	var hash int32
	for _, c := range value {
		hash = 31*hash + int32(c)
	}
	return hash
}

// FromHashOf 等价原版 PositionalRandomFactory.fromHashOf(String)：
// seed = MD5(name)[0..8) 与 MD5(name)[8..16) （大端）分别与工厂种子异或。
func (f positionalRandomFactory) FromHashOf(name string) *Xoroshiro {
	lo, hi := seedFromHashOf(name)
	return newXoroshiroState(lo^f.lo, hi^f.hi)
}

// seedFromHashOf 等价原版 RandomSupport.seedFromHashOf(String)：
// Hashing.md5() 的摘要前 16 字节按大端拆成两个 int64（Guava Longs.fromBytes）。
func seedFromHashOf(name string) (uint64, uint64) {
	sum := md5.Sum([]byte(name))
	return binary.BigEndian.Uint64(sum[0:8]), binary.BigEndian.Uint64(sum[8:16])
}

// At 等价原版 PositionalRandomFactory.at(int, int, int)：
// 用 Mth.getSeed(x, y, z) 与工厂低位种子异或，高位种子保持不变。
func (f positionalRandomFactory) At(x, y, z int) *Xoroshiro {
	return newXoroshiroState(uint64(mthGetSeed(x, y, z))^f.lo, f.hi)
}

// AtFloat 等价 f.At(x, y, z).NextFloat()，零堆分配。
func (f positionalRandomFactory) AtFloat(x, y, z int) float32 {
	lo := uint64(mthGetSeed(x, y, z)) ^ f.lo
	result := rotateLeft64(lo+f.hi, 17) + lo
	return float32(result>>40) * (1.0 / (1 << 24))
}

// AtDouble 等价 f.At(x, y, z).NextDouble()，零堆分配。
func (f positionalRandomFactory) AtDouble(x, y, z int) float64 {
	lo := uint64(mthGetSeed(x, y, z)) ^ f.lo
	result := rotateLeft64(lo+f.hi, 17) + lo
	return float64(result>>11) * 0x1p-53
}

// mthGetSeed 等价原版 Mth.getSeed(int, int, int)：
//
//	l = (x * 3129871) ^ (z * 116129781) ^ y
//	l = l * l * 42317861 + l * 11
//	return l >> 16
//
// 注意乘法在 int 上完成后才扩展为 long（与原版字节码一致）。
func mthGetSeed(x, y, z int) int64 {
	value := int64(int32(x)*3129871) ^ (int64(z) * 116129781) ^ int64(y)
	value = value*value*42317861 + value*11
	return value >> 16
}
