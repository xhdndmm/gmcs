//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"fmt"
	"sync"
	"sync/atomic"
)

// NoiseRegistry 按种子构造与原版一致的 NormalNoise 实例。
//
// 原版 RandomState 的构造顺序（按 1.21.11 字节码）：
//
//	positional = settings.randomAlgorithm().create(seed).forkPositional()
//
// 之后每个噪声在首次使用时用 `positional.fromHashOf(<资源名>)` 派生独立随机流，
// 再 `NormalNoise.createLegacy` 构造。由于每个噪声的随机源只取决于资源名与
// 工厂种子，**构造顺序不影响结果**，所以这里可以安全地惰性构造并缓存。
type NoiseRegistry struct {
	data          *Data
	seed          int64
	factory       positionalRandomFactory
	legacy        bool
	legacyFactory legacyPositionalRandomFactory
	mu            sync.Mutex
	cache         map[string]*NormalNoise
	cachePtr      atomic.Pointer[map[string]*NormalNoise]
	// blended 缓存 old_blended_noise 的 BlendedNoise 实例。它只依赖种子、
	// 节点参数与维度随机源，构造一次后完全只读；每个 Router 会话原本都会
	// 重建一棵 16+16+8 八度的 Perlin 树（约 70 KB），3×3 邻域并发生成时
	// 会放大到数十 MB。
	blendedMu  sync.Mutex
	blended    map[*Node]*BlendedNoise
	blendedPtr atomic.Pointer[map[*Node]*BlendedNoise]
}

// NewNoiseRegistry 为给定数据包与种子创建噪声注册表。
func NewNoiseRegistry(data *Data, seed int64) *NoiseRegistry {
	return NewNoiseRegistryWithSetting(data, seed, false)
}

// NewNoiseRegistryWithSetting 按 noise_settings.legacy_random_source 选择
// 世界生成随机源。下界使用 LegacyRandomSource；主世界使用 Xoroshiro。
func NewNoiseRegistryWithSetting(data *Data, seed int64, legacy bool) *NoiseRegistry {
	registry := &NoiseRegistry{
		data: data, seed: seed, legacy: legacy,
		cache:   make(map[string]*NormalNoise),
		blended: make(map[*Node]*BlendedNoise),
	}
	registry.cachePtr.Store(&registry.cache)
	registry.blendedPtr.Store(&registry.blended)
	if legacy {
		registry.legacyFactory = newLegacyRandom(seed).ForkPositional()
	} else {
		registry.factory = NewXoroshiro(seed).ForkPositional()
	}
	return registry
}

// Legacy 报告该注册表是否使用 LegacyRandomSource。
func (r *NoiseRegistry) Legacy() bool { return r.legacy }

// FromHashOfLegacy 返回 LegacyRandomSource 的命名派生随机流。
func (r *NoiseRegistry) FromHashOfLegacy(name string) *legacyRandom {
	return r.legacyFactory.FromHashOf(name)
}

// Seed 返回注册表对应的世界种子（用于诊断）。
func (r *NoiseRegistry) Seed() int64 {
	return r.seed
}

// zeroNormalNoise 是 legacy 维度中 SHIFT 噪声的特例：原版
// RandomState$NoiseWiringHelper 把 minecraft:offset 替换成
// firstOctave=0、amplitudes=[0] 的零噪声（下界/末地位移为 0）。
var zeroNormalNoise = &NormalNoise{zero: true}

// Noise 返回指定噪声参数对应的 NormalNoise。
// name 可以带或不带 minecraft: 前缀；未定义的噪声参数会 panic（数据包与实现
// 不匹配是编程错误，不应静默产出 0 噪声）。
func (r *NoiseRegistry) Noise(name string) *NormalNoise {
	if snap := r.cachePtr.Load(); snap != nil {
		if noise, ok := (*snap)[name]; ok {
			return noise
		}
	}
	key := qualify(name)
	if r.legacy && key == "minecraft:offset" {
		return zeroNormalNoise
	}
	if key != name {
		if snap := r.cachePtr.Load(); snap != nil {
			if noise, ok := (*snap)[key]; ok {
				return noise
			}
		}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if noise, ok := r.cache[key]; ok {
		return noise
	}
	params, ok := r.data.Noises[key]
	if !ok {
		panic(fmt.Sprintf("vanilla: 缺少噪声参数 %s", key))
	}
	var noise *NormalNoise
	if r.legacy {
		noise = NewNormalNoiseLegacySource(r.legacyFactory.FromHashOf(key), params.FirstOctave, params.Amplitudes)
	} else {
		noise = NewNormalNoiseLegacy(r.factory.FromHashOf(key), params.FirstOctave, params.Amplitudes)
	}
	next := make(map[string]*NormalNoise, len(r.cache)+1)
	for k, v := range r.cache {
		next[k] = v
	}
	next[key] = noise
	r.cache = next
	r.cachePtr.Store(&next)
	return noise
}

// FromHashOf 按资源名派生一条独立的随机流（原版 PositionalRandomFactory.fromHashOf）。
// 世界生成里 old_blended_noise 用的就是 fromHashOf("minecraft:terrain")。
func (r *NoiseRegistry) FromHashOf(name string) *Xoroshiro {
	return r.factory.FromHashOf(qualify(name))
}

// BlendedNoiseFor 返回节点对应的共享 BlendedNoise 实例。
// 实例不可变且并发只读；按 Node 指针缓存（节点在 Router 生命周期内稳定）。
func (r *NoiseRegistry) BlendedNoiseFor(node *Node) *BlendedNoise {
	if node == nil {
		panic("vanilla: nil old_blended_noise 节点")
	}
	if snap := r.blendedPtr.Load(); snap != nil {
		if noise, ok := (*snap)[node]; ok {
			return noise
		}
	}
	r.blendedMu.Lock()
	defer r.blendedMu.Unlock()
	if noise, ok := r.blended[node]; ok {
		return noise
	}
	var noise *BlendedNoise
	if r.legacy {
		// RandomState$NoiseWiringHelper：legacy_random_source=true 时
		// old_blended_noise 使用 new LegacyRandomSource(世界种子 + 0)，
		// 而不是 fromHashOf("minecraft:terrain")。下界与末地都走这条路径。
		noise = NewBlendedNoiseLegacy(
			newLegacyRandom(r.seed),
			node.XZScale, node.YScale, node.Legacy[2], node.Legacy[3], node.Legacy[4],
		)
	} else {
		noise = NewBlendedNoise(
			r.factory.FromHashOf("minecraft:terrain"),
			node.XZScale, node.YScale, node.Legacy[2], node.Legacy[3], node.Legacy[4],
		)
	}
	next := make(map[*Node]*BlendedNoise, len(r.blended)+1)
	for k, v := range r.blended {
		next[k] = v
	}
	next[node] = noise
	r.blended = next
	r.blendedPtr.Store(&next)
	return noise
}
