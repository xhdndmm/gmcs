//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"fmt"
	"sync"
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
		cache: make(map[string]*NormalNoise),
	}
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

// Noise 返回指定噪声参数对应的 NormalNoise。
// name 可以带或不带 minecraft: 前缀；未定义的噪声参数会 panic（数据包与实现
// 不匹配是编程错误，不应静默产出 0 噪声）。
func (r *NoiseRegistry) Noise(name string) *NormalNoise {
	key := qualify(name)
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
	r.cache[key] = noise
	return noise
}

// FromHashOf 按资源名派生一条独立的随机流（原版 PositionalRandomFactory.fromHashOf）。
// 世界生成里 old_blended_noise 用的就是 fromHashOf("minecraft:terrain")。
func (r *NoiseRegistry) FromHashOf(name string) *Xoroshiro {
	return r.factory.FromHashOf(qualify(name))
}
