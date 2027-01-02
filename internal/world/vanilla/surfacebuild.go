//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"math"
	"sync"
)

var (
	r1503SurfaceContextPool = sync.Pool{
		New: func() any { return &surfaceContext{} },
	}
	r1503IcebergBlockOnce sync.Once
	r1503SnowBlockID      uint16
	r1503PackedIceID      uint16
)

func r1503IcebergBlockIDs() (snow, packedIce uint16) {
	r1503IcebergBlockOnce.Do(func() {
		r1503SnowBlockID = internBlock(SurfaceBlock{Name: "minecraft:snow_block"})
		r1503PackedIceID = internBlock(SurfaceBlock{Name: "minecraft:packed_ice"})
	})
	return r1503SnowBlockID, r1503PackedIceID
}

// biomeSampleY 等价原版 SurfaceSystem.buildSurface 选择列群系采样高度的分支：
//
//	useLegacyRandomSource() ? 0 : 列顶（WORLD_SURFACE_WG + 1）
//
// 下界/末地是 legacy 维度，群系只在 y=0 采样；主世界用表层高度。此前固定用
// 表层高度，下界的地表规则 biome 条件（灵魂沙峡谷/玄武岩三角洲等）会取错群系。
func (s *SurfaceSystem) biomeSampleY(topY int) int {
	if s.legacy {
		return 0
	}
	return topY
}

// BuildSurface 等价原版 SurfaceSystem.buildSurface：逐列从地表往下扫描，
// 对 default_block 应用规则树，并在侵蚀恶地/冰冻海洋上做整列扩展。
func (s *SurfaceSystem) BuildSurface(chunk *GeneratedChunk, biomes *BiomeSource) {
	s.buildSurfaceWithPreliminary(chunk, biomes, s.preliminary)
}

func (s *SurfaceSystem) buildSurfaceWithPreliminary(chunk *GeneratedChunk, biomes *BiomeSource, preliminaryFn func(x, z int) int) {
	if s == nil || s.rule == nil || chunk == nil || biomes == nil {
		return
	}
	ctx := r1503SurfaceContextPool.Get().(*surfaceContext)
	*ctx = surfaceContext{system: s, chunk: chunk, biomes: biomes, preliminaryFn: preliminaryFn}
	defer func() {
		*ctx = surfaceContext{}
		r1503SurfaceContextPool.Put(ctx)
	}()
	ctx.preloadChunkPreliminary(chunk.ChunkX, chunk.ChunkZ)
	defaultBlockID := s.defaultBlockID
	if defaultBlockID == 0 {
		defaultBlockID = internBlock(SurfaceBlock{Name: qualify(s.defaultBlock)})
	}
	compiled := s.compiledRule
	fallbackRule := s.rule
	snap := blockInternSnap.Load()
	entries := snap.entries
	blocks := chunk.blocks
	minY := chunk.MinY
	maxY := minY + chunk.Height - 1
	for localX := 0; localX < 16; localX++ {
		for localZ := 0; localZ < 16; localZ++ {
			x := chunk.MinX + localX
			z := chunk.MinZ + localZ
			colSlot := localZ*16 + localX
			topY := chunk.heights[colSlot] + 1
			biomeName := biomes.FuzzyBiomeAt(x, s.biomeSampleY(topY), z)
			if biomeName == "minecraft:eroded_badlands" {
				s.erodedBadlandsExtension(chunk, x, z, topY)
				topY = chunk.heights[colSlot] + 1
				snap = blockInternSnap.Load()
				entries = snap.entries
			}

			ctx.updateXZ(x, z)
			stoneDepthAbove := 0
			stoneDepthBelow := noStoneDepth
			columnTop := math.MaxInt32
			rowIdx := (topY-minY)*256 + colSlot
			for y := topY; y >= minY; y, rowIdx = y-1, rowIdx-256 {
				var id uint16
				if y <= maxY {
					id = blocks[rowIdx]
				}
				if id == blockIDAir {
					stoneDepthAbove = 0
					stoneDepthBelow = noStoneDepth
					continue
				}
				entry := entries[id]
				if entry.isAir {
					stoneDepthAbove = 0
					stoneDepthBelow = noStoneDepth
					continue
				}
				if entry.hasFluid {
					if stoneDepthBelow == noStoneDepth {
						stoneDepthBelow = y + 1
					}
					continue
				}
				if columnTop >= y {
					columnTop = aquiferWayBelowMinY
					probeIdx := rowIdx - 256
					for probe := y - 1; probe >= minY-1; probe, probeIdx = probe-1, probeIdx-256 {
						if probe < minY {
							columnTop = probe + 1
							break
						}
						pid := blocks[probeIdx]
						if pid == blockIDAir {
							columnTop = probe + 1
							break
						}
						pe := entries[pid]
						if pe.isAir || pe.hasFluid {
							columnTop = probe + 1
							break
						}
					}
				}
				stoneDepthAbove++
				ctx.stoneDepthAbove = stoneDepthAbove
				ctx.surfaceDepth = y - columnTop + 1
				ctx.stoneDepthBelow = stoneDepthBelow
				ctx.blockY = y
				ctx.hasBiome = false
				if id != defaultBlockID {
					continue
				}
				var newID uint16
				var ok bool
				if compiled != nil {
					newID, ok = compiled.applyID(ctx, x, y, z)
				} else {
					newID, ok = fallbackRule.applyID(ctx, x, y, z)
				}
				if ok && newID != id {
					chunk.setBlockIDInRange(x, y, z, newID)
					if int(newID) >= len(entries) {
						snap = blockInternSnap.Load()
						entries = snap.entries
					}
				}
			}

			if biomeName == "minecraft:frozen_ocean" || biomeName == "minecraft:deep_frozen_ocean" {
				s.icebergExtension(ctx.preliminarySurfaceLevel, chunk, biomeName, x, z, topY)
				snap = blockInternSnap.Load()
				entries = snap.entries
			}
		}
	}
}

// erodedBadlandsExtension 等价原版 SurfaceSystem 的侵蚀恶地柱状扩展：
// 用 badlands_* 噪声把空腔填成默认方块（形成孤立的红色砂岩柱）。
func (s *SurfaceSystem) erodedBadlandsExtension(chunk *GeneratedChunk, x, z, topY int) {
	strength := math.Min(
		math.Abs(s.noiseBadlandsSurface.Value(float64(x), 0, float64(z))*8.25),
		s.noiseBadlandsPillar.Value(float64(x)*0.2, 0, float64(z)*0.2)*15,
	)
	if strength <= 0 {
		return
	}
	roof := math.Abs(s.noiseBadlandsPillarRoof.Value(float64(x)*0.75, 0, float64(z)*0.75) * 1.5)
	height := 64 + math.Min(strength*strength*2.5, math.Ceil(roof*50)+24)
	top := floorDouble(height)
	if topY > top {
		return
	}
	defaultBlockID := s.defaultBlockID
	if defaultBlockID == 0 {
		defaultBlockID = internBlock(SurfaceBlock{Name: s.defaultBlock})
	}
	snap := blockInternSnap.Load()
	entries := snap.entries
	blocks := chunk.blocks
	maxY := chunk.MinY + chunk.Height - 1
	colSlot := (z-chunk.MinZ)*16 + (x - chunk.MinX)
	for y := top; y >= chunk.MinY; y-- {
		if y > maxY {
			continue
		}
		id := blocks[(y-chunk.MinY)*256+colSlot]
		if id == defaultBlockID {
			break
		}
		if id != blockIDAir && entries[id].block.IsWater() {
			return
		}
	}
	for y := top; y >= chunk.MinY; y-- {
		if y > maxY {
			continue
		}
		id := blocks[(y-chunk.MinY)*256+colSlot]
		if id != blockIDAir && !entries[id].isAir {
			break
		}
		chunk.setBlockIDInRange(x, y, z, defaultBlockID)
	}
}

// icebergExtension 等价原版 SurfaceSystem 的冰冻海洋冰山扩展：
// 按 iceberg_* 噪声把水面附近的空气/水换成浮冰与雪块。
func (s *SurfaceSystem) icebergExtension(minSurfaceLevel int, chunk *GeneratedChunk, biomeName string, x, z, topY int) {
	strength := math.Min(
		math.Abs(s.noiseIcebergSurface.Value(float64(x), 0, float64(z))*8.25),
		s.noiseIcebergPillar.Value(float64(x)*1.28, 0, float64(z)*1.28)*15,
	)
	if strength <= 1.8 {
		return
	}
	roof := math.Abs(s.noiseIcebergPillarRoof.Value(float64(x)*1.17, 0, float64(z)*1.17) * 1.5)
	height := math.Min(strength*strength*1.2, math.Ceil(roof*40)+14)

	// 原版 Biome.shouldMeltFrozenOceanIcebergSlightly：冰冻海洋会让冰山略低。
	if s.biomeMeltsIcebergSlightly(biomeName) {
		height -= 2
	}
	var surfaceLevel, waterTop float64
	if height > 2 {
		waterTop = float64(s.seaLevel) - height - 7
		height += float64(s.seaLevel)
		surfaceLevel = height
	} else {
		height = 0
		waterTop = 0
		surfaceLevel = 0
	}

	random := s.positional.At(x, 0, z)
	snowLayers := 2 + random.NextInt(4)
	snowLimit := s.seaLevel + 18 + random.NextInt(10)
	placed := 0
	start := topY
	if int(surfaceLevel)+1 > start {
		start = int(surfaceLevel) + 1
	}
	snowBlockID, packedIceID := r1503IcebergBlockIDs()
	snap := blockInternSnap.Load()
	entries := snap.entries
	blocks := chunk.blocks
	maxY := chunk.MinY + chunk.Height - 1
	colSlot := (z-chunk.MinZ)*16 + (x - chunk.MinX)
	for y := start; y >= minSurfaceLevel; y-- {
		var isAir, isWater bool
		if y < chunk.MinY || y > maxY {
			isAir = true
		} else {
			id := blocks[(y-chunk.MinY)*256+colSlot]
			if id == blockIDAir {
				isAir = true
			} else {
				entry := entries[id]
				isAir = entry.isAir
				if !isAir {
					isWater = entry.block.IsWater()
				}
			}
		}
		fill := false
		if isAir && y < int(surfaceLevel) && random.NextDouble() > 0.01 {
			fill = true
		} else if isWater && y > int(waterTop) && y < s.seaLevel && waterTop != 0 && random.NextDouble() > 0.15 {
			fill = true
		}
		if !fill {
			continue
		}
		if y < chunk.MinY || y > maxY {
			continue
		}
		if placed <= snowLayers && y > snowLimit {
			chunk.setBlockIDInRange(x, y, z, snowBlockID)
			placed++
		} else {
			chunk.setBlockIDInRange(x, y, z, packedIceID)
		}
	}
}

// biomeMeltsIcebergSlightly 等价原版 Biome.shouldMeltFrozenOceanIcebergSlightly。
// 只有 FROZEN_OCEAN / DEEP_FROZEN_OCEAN 返回 true（其余群系的温度修正不影响冰山）。
func (s *SurfaceSystem) biomeMeltsIcebergSlightly(name string) bool {
	return name == "minecraft:frozen_ocean" || name == "minecraft:deep_frozen_ocean"
}
