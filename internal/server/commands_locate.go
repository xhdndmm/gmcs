//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"strconv"

	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
	"gmcs/internal/world/vanilla"
)

func r1102FormatLocateFound(name string, x, y, z int, dist float64) string {
	var buf [160]byte
	b := append(buf[:0], "最近的 "...)
	b = append(b, name...)
	b = append(b, " 位于 ("...)
	b = strconv.AppendInt(b, int64(x), 10)
	b = append(b, ", "...)
	b = strconv.AppendInt(b, int64(y), 10)
	b = append(b, ", "...)
	b = strconv.AppendInt(b, int64(z), 10)
	b = append(b, ")，距离玩家 "...)
	b = strconv.AppendFloat(b, dist, 'f', 1, 64)
	b = append(b, " 格。"...)
	return string(b)
}

func r1102FormatLocateNotFound(radiusBlocks int, kind, name string) string {
	var buf [128]byte
	b := append(buf[:0], "在 "...)
	b = strconv.AppendInt(b, int64(radiusBlocks), 10)
	b = append(b, " 格范围内没有找到"...)
	b = append(b, kind...)
	b = append(b, ' ')
	b = append(b, name...)
	b = append(b, "。"...)
	return string(b)
}

// locateBiomeRadiusChunks 是 /locate biome 的最大搜索半径（区块）。
// 搜索会按需加载/生成区块；限制半径避免管理命令意外生成大片地形。
const locateBiomeRadiusChunks = 32

// handleLocateCommand 实现 /locate biome <群系> 与 /locate structure <结构>。
func (s *Server) handleLocateCommand(player *session, source commandSource, argument string) {
	var fieldBuf [4]string
	fields := r1910Fields(argument, fieldBuf[:])
	if len(fields) != 2 {
		player.tryWrite(protocol.EncodeSystemChat("用法：/locate biome <群系>"))
		return
	}
	if r1102EqualFoldASCII(fields[0], "structure") {
		s.locateStructure(player, source, qualifyEntityName(fields[1]))
		return
	}
	if !r1102EqualFoldASCII(fields[0], "biome") {
		player.tryWrite(protocol.EncodeSystemChat("用法：/locate biome <群系> 或 /locate structure <结构>"))
		return
	}
	name := qualifyEntityName(fields[1])
	targetID, ok := registry.SyncEntryID("minecraft:worldgen/biome", name)
	if !ok {
		player.tryWrite(protocol.EncodeSystemChat("未知群系：" + fields[1]))
		return
	}
	w := s.worldFor(source.dim)
	if w == nil {
		player.tryWrite(protocol.EncodeSystemChat("目标维度不可用。"))
		return
	}
	px, pz := int(math.Floor(source.x)), int(math.Floor(source.z))
	baseChunkX, baseChunkZ := px>>4, pz>>4
	bestX, bestZ := 0, 0
	bestDistSq := int64(math.MaxInt64)
	found := false
	const locateBiomeMaxChunkLoads = 64
	chunkLoads := 0
	targetBiome := uint16(targetID)
	// 先检查脚下区块，再按区块环向外搜索；同一环内找最近列。
	for radius := 0; radius <= locateBiomeRadiusChunks && !found; radius++ {
		for cx := -radius; cx <= radius; cx++ {
			absCX := absInt(cx)
			for cz := -radius; cz <= radius; cz++ {
				if max(absCX, absInt(cz)) != radius {
					continue
				}
				chunkX := baseChunkX + cx
				chunkZ := baseChunkZ + cz
				chunk := w.LoadedChunk(chunkX, chunkZ)
				if chunk == nil {
					if chunkLoads >= locateBiomeMaxChunkLoads {
						continue
					}
					chunkLoads++
					var err error
					chunk, err = w.Chunk(chunkX, chunkZ)
					if err != nil || chunk == nil {
						continue
					}
				}
				grid := chunk.BiomeGrid()
				chunkBaseX := chunkX * 16
				chunkBaseZ := chunkZ * 16
				for cellX := 0; cellX < 4; cellX++ {
					x := chunkBaseX + cellX*4 + 2
					dx := int64(x - px)
					dxSq := dx * dx
					for cellZ := 0; cellZ < 4; cellZ++ {
						if grid[cellZ*4+cellX] != targetBiome {
							continue
						}
						z := chunkBaseZ + cellZ*4 + 2
						dz := int64(z - pz)
						if distSq := dxSq + dz*dz; distSq < bestDistSq {
							bestDistSq = distSq
							bestX, bestZ = x, z
							found = true
						}
					}
				}
			}
		}
	}
	if !found {
		player.tryWrite(protocol.EncodeSystemChat(r1102FormatLocateNotFound(locateBiomeRadiusChunks*16, "群系", name)))
		return
	}
	y := w.SurfaceY(bestX, bestZ)
	player.tryWrite(protocol.EncodeSystemChat(r1102FormatLocateFound(name, bestX, y, bestZ, math.Sqrt(float64(bestDistSq)))))
}

// locateStructure 搜索 random_spread 结构集与 concentric_rings 要塞的最近
// 起点；搜索半径取 64 区块（1024 格），在覆盖常见结构距离的同时避免
// 为 100 区块内每个候选起点构建完整结构片段的开销。
func (s *Server) locateStructure(player *session, source commandSource, name string) {
	setting := "minecraft:overworld"
	switch source.dim {
	case world.DimensionNether:
		setting = "minecraft:nether"
	case world.DimensionEnd:
		setting = "minecraft:end"
	}
	px, pz := int(math.Floor(source.x)), int(math.Floor(source.z))
	cx, cz := px>>4, pz>>4 // 算术右移等价于向负无穷取整除以 16
	const locateStructureRadiusChunks = 64
	x, z, ok := vanilla.LocateStructure(s.config.WorldSeed, setting, name, cx, cz, locateStructureRadiusChunks)
	if !ok {
		player.tryWrite(protocol.EncodeSystemChat(r1102FormatLocateNotFound(locateStructureRadiusChunks*16, "结构", name)))
		return
	}
	w := s.worldFor(source.dim)
	y := 64
	if w != nil {
		y = w.SurfaceY(x*16+8, z*16+8)
	}
	bx, bz := x*16+8, z*16+8
	player.tryWrite(protocol.EncodeSystemChat(r1102FormatLocateFound(name, bx, y, bz, math.Hypot(float64(bx)-source.x, float64(bz)-source.z))))
}
