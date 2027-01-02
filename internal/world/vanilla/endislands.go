//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"math"
	"sync"
	"sync/atomic"
)

type r1902EndIslandEntry struct {
	seed  int64
	noise *SimplexNoise
}

var r1902LastEndIsland atomic.Pointer[r1902EndIslandEntry]

// 末地岛屿密度函数（DensityFunctions.EndIslandDensityFunction）的移植。
//
// 原版 RandomState 会为世界种子构造 new EndIslandDensityFunction(seed)：
// 先用 LegacyRandomSource(seed) 跳过 17292 个 nextInt，再用剩余随机流
// 构造 SimplexNoise。因此不同世界种子的外岛位置不同，必须按种子缓存。
var endIslandNoise struct {
	mu     sync.RWMutex
	bySeed map[int64]*SimplexNoise
}

func endIslandNoiseFor(seed int64) *SimplexNoise {
	if last := r1902LastEndIsland.Load(); last != nil && last.seed == seed {
		return last.noise
	}
	endIslandNoise.mu.RLock()
	noise, ok := endIslandNoise.bySeed[seed]
	endIslandNoise.mu.RUnlock()
	if ok {
		r1902LastEndIsland.Store(&r1902EndIslandEntry{seed: seed, noise: noise})
		return noise
	}
	endIslandNoise.mu.Lock()
	defer endIslandNoise.mu.Unlock()
	if endIslandNoise.bySeed == nil {
		endIslandNoise.bySeed = make(map[int64]*SimplexNoise)
	}
	if noise, ok = endIslandNoise.bySeed[seed]; ok {
		r1902LastEndIsland.Store(&r1902EndIslandEntry{seed: seed, noise: noise})
		return noise
	}
	random := newLegacyRandom(seed)
	random.consumeCount(17292)
	noise = newBiomeSimplexNoise(random)
	endIslandNoise.bySeed[seed] = noise
	r1902LastEndIsland.Store(&r1902EndIslandEntry{seed: seed, noise: noise})
	return noise
}

func endIslandsValue(seed int64, x, z int) float64 {
	// 原版 getHeightValue 返回 float，compute() 先转 double 再做 (f-8)/128。
	return (float64(endIslandHeight(endIslandNoiseFor(seed), x/8, z/8)) - 8) / 128
}

const endIslandThreshold = float64(float32(-0.9))

func endIslandHeight(noise *SimplexNoise, x, z int) float32 {
	x2, z2 := x/2, z/2
	oddX, oddZ := x%2, z%2
	// 原版 Mth.sqrt 接收 float；这里保持 float32 运算以对齐 Java 单精度结果。
	height := float32(100) - float32(math.Sqrt(float64(float32(x*x+z*z))))*8
	height = clampFloat32(height, -100, 80)
	for dx := -12; dx <= 12; dx++ {
		nx := int64(x2 + dx)
		nx2 := nx * nx
		nxF := float64(nx)
		absNx := float32(absInt(int(nx))) * 3439
		ex := float32(oddX - dx*2)
		ex2 := ex * ex
		for dz := -12; dz <= 12; dz++ {
			nz := int64(z2 + dz)
			if nx2+nz*nz <= 4096 {
				continue
			}
			// 原版比较的是 double 噪声值与 float 常量 -0.9F，不能写成 -0.9。
			if !(noise.Value2D(nxF, float64(nz)) < endIslandThreshold) {
				continue
			}
			radius := float32(math.Mod(float64(absNx+float32(absInt(int(nz)))*147), 13)) + 9
			ez := float32(oddZ - dz*2)
			candidate := float32(100) - float32(math.Sqrt(float64(ex2+ez*ez)))*radius
			candidate = clampFloat32(candidate, -100, 80)
			if candidate > height {
				height = candidate
			}
		}
	}
	return height
}

func clampFloat32(value, min, max float32) float32 {
	if value < min {
		return min
	}
	if value > max {
		return max
	}
	return value
}

// clampFloat 是 float64 版本的 Mth.clamp，供地物/结构代码复用。
func clampFloat(value, min, max float64) float64 {
	if value < min {
		return min
	}
	if value > max {
		return max
	}
	return value
}
