//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"fmt"
	"math"
	"strings"

	"gmcs/internal/protocol"
	"gmcs/internal/registry"
)

// locateBiomeRadiusChunks 是 /locate biome 的最大搜索半径（区块）。
// 搜索会按需加载/生成区块；限制半径避免管理命令意外生成大片地形。
const locateBiomeRadiusChunks = 32

// handleLocateCommand 实现 /locate biome <群系>。结构定位需要专门的
// StructureSet 查询接口，当前返回明确错误。
func (s *Server) handleLocateCommand(player *session, source commandSource, argument string) {
	fields := strings.Fields(argument)
	if len(fields) != 2 {
		player.tryWrite(protocol.EncodeSystemChat("用法：/locate biome <群系>"))
		return
	}
	if !strings.EqualFold(fields[0], "biome") {
		if strings.EqualFold(fields[0], "structure") {
			player.tryWrite(protocol.EncodeSystemChat("暂不支持 /locate structure。"))
			return
		}
		player.tryWrite(protocol.EncodeSystemChat("用法：/locate biome <群系>"))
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
	bestX, bestZ := 0, 0
	bestDistance := math.Inf(1)
	found := false
	check := func(x, z int, id uint16) {
		if int32(id) != targetID {
			return
		}
		dx, dz := float64(x-px), float64(z-pz)
		if distance := math.Hypot(dx, dz); distance < bestDistance {
			bestDistance = distance
			bestX, bestZ = x, z
			found = true
		}
	}
	// 先检查脚下区块，再按区块环向外搜索；同一环内找最近列。
	for radius := 0; radius <= locateBiomeRadiusChunks && !found; radius++ {
		for cx := -radius; cx <= radius; cx++ {
			for cz := -radius; cz <= radius; cz++ {
				if max(absInt(cx), absInt(cz)) != radius {
					continue
				}
				chunkX := int(math.Floor(float64(px)/16)) + cx
				chunkZ := int(math.Floor(float64(pz)/16)) + cz
				chunk, err := w.Chunk(chunkX, chunkZ)
				if err != nil || chunk == nil {
					continue
				}
				grid := chunk.BiomeGrid()
				for cellX := 0; cellX < 4; cellX++ {
					for cellZ := 0; cellZ < 4; cellZ++ {
						id := grid[cellZ*4+cellX]
						x := chunkX*16 + cellX*4 + 2
						z := chunkZ*16 + cellZ*4 + 2
						check(x, z, id)
					}
				}
			}
		}
	}
	if !found {
		player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf("在 %d 格范围内没有找到群系 %s。", locateBiomeRadiusChunks*16, name)))
		return
	}
	y := w.SurfaceY(bestX, bestZ)
	player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf(
		"最近的 %s 位于 (%d, %d, %d)，距离玩家 %.1f 格。", name, bestX, y, bestZ, bestDistance)))
}
