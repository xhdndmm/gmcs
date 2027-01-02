//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

// BeardifierForChunk 收集会影响该区块的结构片段，并构造密度阶段的
// Beardifier。它只展开 structure start（带缓存），不放置任何方块；
// 调用方随后可用 generateBaseChunkWithBeard 重新生成基础地形。
func (r *Router) BeardifierForChunk(chunk *GeneratedChunk, biomes *BiomeSource) *Beardifier {
	if chunk == nil {
		return nil
	}
	return r.beardifierForCoords(chunk.ChunkX, chunk.ChunkZ, biomes)
}

func (r *Router) beardifierForCoords(chunkX, chunkZ int, biomes *BiomeSource) *Beardifier {
	if r == nil || !r.structuresEnabled {
		return nil
	}
	runtime, err := loadStructureRuntime()
	if err != nil {
		return nil
	}
	if r.structureCacheDir != "" {
		runtime.SetStructureCacheDir(r.structureCacheDir)
	}
	var rigidBuf [16]beardRigid
	var pieceBuf [16]beardBox
	rigids := rigidBuf[:0]
	pieces := pieceBuf[:0]
	minChunkX := chunkX*16 - beardKernelRadius
	maxChunkX := chunkX*16 + 15 + beardKernelRadius
	minChunkZ := chunkZ*16 - beardKernelRadius
	maxChunkZ := chunkZ*16 + 15 + beardKernelRadius
	addStart := func(start *structureStart) {
		if start == nil || len(start.pieces) == 0 {
			return
		}
		// 原版 eud.a 以 structure 的 terrain_adaptation 作为该 start 所有
		// rigid 的调整类型；jigsaw 池片段仅在 projection=rigid 时加入，
		// 专用生成器片段（无 pool element）ground_level_delta 固定为 0。
		startAdaptation := start.pieces[0].terrainAdaptation
		if !beardTerrainAdaptation(startAdaptation) {
			return
		}
		for _, junction := range start.junctions {
			if junction.owner.MaxX < minChunkX || junction.owner.MinX > maxChunkX ||
				junction.owner.MaxZ < minChunkZ || junction.owner.MinZ > maxChunkZ {
				continue
			}
			// 原版这里使用严格边界：junction.x <= chunkMin-12 或
			// x >= chunkMin+15+12 时跳过，恰好落在 12 格外沿的连接点不算。
			if junction.point.MinX > minChunkX && junction.point.MinX < maxChunkX &&
				junction.point.MinZ > minChunkZ && junction.point.MinZ < maxChunkZ {
				pieces = append(pieces, junction.point)
			}
		}
		for _, piece := range start.pieces {
			poolPiece := piece.element.Type != "" || len(piece.children) > 0
			groundLevelDelta := 0
			if poolPiece {
				if piece.projection != "rigid" {
					continue
				}
				groundLevelDelta = piece.groundLevelDelta
			}
			boxes := piece.beardBoxes
			if len(boxes) == 0 {
				if box, ok := beardBoxForPiece(piece); ok {
					if box.MaxX >= minChunkX && box.MinX <= maxChunkX &&
						box.MaxZ >= minChunkZ && box.MinZ <= maxChunkZ {
						rigids = append(rigids, beardRigid{
							box:               box,
							terrainAdjustment: startAdaptation,
							groundLevelDelta:  groundLevelDelta,
						})
					}
				}
				continue
			}
			for _, box := range boxes {
				if box.MaxX < minChunkX || box.MinX > maxChunkX ||
					box.MaxZ < minChunkZ || box.MinZ > maxChunkZ {
					continue
				}
				rigids = append(rigids, beardRigid{
					box:               box,
					terrainAdjustment: startAdaptation,
					groundLevelDelta:  groundLevelDelta,
				})
			}
		}
	}

	const spreadRadius = 8
	minOriginX, maxOriginX := chunkX-spreadRadius, chunkX+spreadRadius
	minOriginZ, maxOriginZ := chunkZ-spreadRadius, chunkZ+spreadRadius
	seed := r.seed
	for setIndex, set := range runtime.sets {
		if len(set.Structures) == 0 {
			continue
		}
		if set.PlacementType == "minecraft:concentric_rings" {
			const radius = 24
			for _, origin := range runtime.ringOriginsNear(seed, setIndex, set, biomes, chunkX, chunkZ, radius) {
				addStart(runtime.cachedStart(seed, setIndex, origin[0], origin[1], biomes, r))
			}
			continue
		}
		if set.Spacing <= 0 {
			continue
		}
		startCellX := floorDiv(minOriginX, set.Spacing)
		endCellX := floorDiv(maxOriginX, set.Spacing)
		startCellZ := floorDiv(minOriginZ, set.Spacing)
		endCellZ := floorDiv(maxOriginZ, set.Spacing)
		for cellX := startCellX; cellX <= endCellX; cellX++ {
			for cellZ := startCellZ; cellZ <= endCellZ; cellZ++ {
				originX, originZ := randomSpreadOrigin(seed, set, cellX, cellZ)
				if !structureFrequencyAllows(seed, set, originX, originZ) {
					continue
				}
				if originX < minOriginX || originX > maxOriginX ||
					originZ < minOriginZ || originZ > maxOriginZ {
					continue
				}
				addStart(runtime.cachedStart(seed, setIndex, originX, originZ, biomes, r))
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

func jigsawRectToBeardBox(rect jigsawRect) beardBox {
	return beardBox{
		MinX: rect.minX, MinY: rect.minY, MinZ: rect.minZ,
		MaxX: rect.maxX, MaxY: rect.maxY, MaxZ: rect.maxZ,
	}
}
