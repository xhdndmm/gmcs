//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import "gmcs/internal/world"

// 玩法判定使用的光照查询。
//
// 原版对应：
//   - Level.getRawBrightness(pos, skyDarken)：
//     max(blockLight, max(0, skyLight-skyDarken))；
//   - BlockAndTintGetter.canSeeSky(pos)：天空光列达到 15；
//   - Level.getMaxLocalRawBrightness(pos)：getRawBrightness(pos, getSkyDarken())。
//
// gmcs 的光照数组在区块首次读取时通过 World.LightAt -> EnsureLight 初始化。
// 未加载区块返回 (0, false)，让农业/刷怪/阳光燃烧选择保守回退（不生长、不生成、
// 不点燃），而不是把未就绪光照当成露天。

// rawBrightness 返回原版 getRawBrightness(pos, skyDarken) 的值。
// ok=false 表示区块未加载或光照不可用；此时 value=0。
func rawBrightness(w *world.World, x, y, z, skyDarken int) (value int, ok bool) {
	if w == nil {
		return 0, false
	}
	if _, validY := world.SectionIndex(y); !validY {
		return 0, false
	}
	if skyDarken < 0 {
		skyDarken = 0
	} else if skyDarken > 15 {
		skyDarken = 15
	}
	return w.RawBrightnessAt(x, y, z, skyDarken)
}

// localRawBrightness 返回原版 getMaxLocalRawBrightness(pos)。
func localRawBrightness(w *world.World, x, y, z, skyDarken int) int {
	value, _ := rawBrightness(w, x, y, z, skyDarken)
	return value
}

// canSeeSky 对应原版 BlockAndTintGetter.canSeeSky：天空光为 15。
// 区块未加载时返回 false（保守回退）。
func canSeeSky(w *world.World, x, y, z int) bool {
	if w == nil || !w.ChunkLoaded(x, z) {
		return false
	}
	if _, validY := world.SectionIndex(y); !validY {
		return false
	}
	return w.LightAt(x, y, z, true) >= 15
}
