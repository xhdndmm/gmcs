//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

// BeardifierForChunk 收集会影响该区块的结构片段，并构造密度阶段的
// Beardifier。它只展开 structure start（带缓存），不放置任何方块；
// 调用方随后可用 generateBaseChunkWithBeard 重新生成基础地形。
func (r *Router) BeardifierForChunk(chunk *GeneratedChunk, biomes *BiomeSource) *Beardifier {
	if !r.structuresEnabled || chunk == nil {
		return nil
	}
	runtime, err := loadStructureRuntime()
	if err != nil {
		return nil
	}
	if r.structureCacheDir != "" {
		runtime.SetStructureCacheDir(r.structureCacheDir)
	}
	rigids := make([]beardRigid, 0, 8)
	pieces := make([]beardBox, 0, 8)
	addStart := func(start *structureStart) {
		if start == nil {
			return
		}
		for _, piece := range start.pieces {
			box, ok := beardBoxForPiece(piece)
			if !ok {
				continue
			}
			// 原版把全部片段子盒传给 Beardifier；非地形调整片段也参与
			// bury 的 *0.4 项，而不是只参与 rigid 偏移。
			pieces = append(pieces, box)
			if !beardTerrainAdaptation(piece.terrainAdaptation) {
				continue
			}
			rigids = append(rigids, beardRigid{
				box:               box,
				terrainAdjustment: piece.terrainAdaptation,
				groundLevelDelta:  piece.groundLevelDelta,
			})
		}
	}

	for setIndex, set := range runtime.sets {
		if len(set.Structures) == 0 {
			continue
		}
		if set.PlacementType == "minecraft:concentric_rings" {
			const radius = 24
			for _, origin := range runtime.ringOriginsWithBiomes(r.seed, setIndex, set, biomes) {
				if origin[0] < chunk.ChunkX-radius || origin[0] > chunk.ChunkX+radius ||
					origin[1] < chunk.ChunkZ-radius || origin[1] > chunk.ChunkZ+radius {
					continue
				}
				addStart(runtime.cachedStart(r.seed, setIndex, origin[0], origin[1], biomes, r))
			}
			continue
		}
		if set.Spacing <= 0 {
			continue
		}
		const radius = 8
		startCellX := floorDiv(chunk.ChunkX-radius, set.Spacing)
		endCellX := floorDiv(chunk.ChunkX+radius, set.Spacing)
		startCellZ := floorDiv(chunk.ChunkZ-radius, set.Spacing)
		endCellZ := floorDiv(chunk.ChunkZ+radius, set.Spacing)
		for cellX := startCellX; cellX <= endCellX; cellX++ {
			for cellZ := startCellZ; cellZ <= endCellZ; cellZ++ {
				originX, originZ := randomSpreadOrigin(r.seed, set, cellX, cellZ)
				if !structureFrequencyAllows(r.seed, set, originX, originZ) {
					continue
				}
				if originX < chunk.ChunkX-radius || originX > chunk.ChunkX+radius ||
					originZ < chunk.ChunkZ-radius || originZ > chunk.ChunkZ+radius {
					continue
				}
				addStart(runtime.cachedStart(r.seed, setIndex, originX, originZ, biomes, r))
			}
		}
	}
	return NewBeardifier(rigids, pieces)
}

func beardTerrainAdaptation(adaptation string) bool {
	switch adaptation {
	case "minecraft:bury", "minecraft:beard_thin", "minecraft:beard_box", "minecraft:encapsulate":
		return true
	default:
		return false
	}
}

func beardBoxForPiece(piece structurePiece) (beardBox, bool) {
	size := piece.size
	if size[0] <= 0 || size[1] <= 0 || size[2] <= 0 {
		if piece.template == nil {
			return beardBox{}, false
		}
		size = transformedSize(piece.template.Size, piece.rotation)
	}
	if size[0] <= 0 || size[1] <= 0 || size[2] <= 0 {
		return beardBox{}, false
	}
	return beardBox{
		MinX: piece.origin[0],
		MinY: piece.origin[1],
		MinZ: piece.origin[2],
		MaxX: piece.origin[0] + size[0] - 1,
		MaxY: piece.origin[1] + size[1] - 1,
		MaxZ: piece.origin[2] + size[2] - 1,
	}, true
}
