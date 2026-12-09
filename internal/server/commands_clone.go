//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"fmt"
	"strings"

	"gmcs/internal/protocol"
	"gmcs/internal/world"
)

// handleCloneCommand 实现 /clone <x1> <y1> <z1> <x2> <y2> <z2> <destX> <destY> <destZ>
// [replace|masked|filtered <filter>] [force|normal]。
//
// 复制方块状态与方块实体数据；源区域先完整读入，因此源/目标重叠也安全。
// filtered 按源方块状态过滤；replace/masked 与命令语义一致。
func (s *Server) handleCloneCommand(player *session, source commandSource, argument string) {
	fields := strings.Fields(argument)
	if len(fields) < 9 {
		player.tryWrite(protocol.EncodeSystemChat("用法：/clone <x1> <y1> <z1> <x2> <y2> <z2> <destX> <destY> <destZ> [replace|masked|filtered <方块>] [force|normal]"))
		return
	}
	x1, y1, z1, err := commandBlockPositionFrom(source, fields[0], fields[1], fields[2])
	if err != nil {
		player.tryWrite(protocol.EncodeSystemChat("坐标无效：" + err.Error()))
		return
	}
	x2, y2, z2, err := commandBlockPositionFrom(source, fields[3], fields[4], fields[5])
	if err != nil {
		player.tryWrite(protocol.EncodeSystemChat("坐标无效：" + err.Error()))
		return
	}
	dx, dy, dz, err := commandBlockPositionFrom(source, fields[6], fields[7], fields[8])
	if err != nil {
		player.tryWrite(protocol.EncodeSystemChat("坐标无效：" + err.Error()))
		return
	}
	mode := "replace"
	index := 9
	var filter uint16
	if index < len(fields) {
		switch strings.ToLower(fields[index]) {
		case "replace", "masked":
			mode = strings.ToLower(fields[index])
			index++
		case "filtered":
			mode = "filtered"
			index++
			if index >= len(fields) {
				player.tryWrite(protocol.EncodeSystemChat("filtered 模式需要过滤方块状态"))
				return
			}
			filter, err = parseBlockStateSpec(fields[index])
			if err != nil {
				player.tryWrite(protocol.EncodeSystemChat("过滤方块状态无效：" + err.Error()))
				return
			}
			index++
		case "force", "normal":
			// 允许省略模式直接写 force/normal。
		default:
			player.tryWrite(protocol.EncodeSystemChat("未知模式：" + fields[index] + "（replace/masked/filtered）"))
			return
		}
	}
	if index < len(fields) {
		switch strings.ToLower(fields[index]) {
		case "force", "normal":
			index++
		}
	}
	if index != len(fields) {
		player.tryWrite(protocol.EncodeSystemChat("多余的参数"))
		return
	}
	if x1 > x2 {
		x1, x2 = x2, x1
	}
	if y1 > y2 {
		y1, y2 = y2, y1
	}
	if z1 > z2 {
		z1, z2 = z2, z1
	}
	sizeX, sizeY, sizeZ := x2-x1+1, y2-y1+1, z2-z1+1
	volume := int64(sizeX) * int64(sizeY) * int64(sizeZ)
	if volume <= 0 || volume > fillMaxVolume {
		player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf("区域方块数 %d 超出上限 %d", volume, fillMaxVolume)))
		return
	}
	if _, ok := world.SectionIndex(dy); !ok {
		player.tryWrite(protocol.EncodeSystemChat("目标 Y 超出世界范围"))
		return
	}
	if _, ok := world.SectionIndex(dy + sizeY - 1); !ok {
		player.tryWrite(protocol.EncodeSystemChat("目标 Y 超出世界范围"))
		return
	}
	dim := source.dim
	w := s.worldFor(dim)
	if w == nil {
		player.tryWrite(protocol.EncodeSystemChat("目标维度不可用。"))
		return
	}

	// 先完整读取源区域，避免源/目标重叠时边写边读。
	states := make([]uint16, volume)
	entities := make(map[int]world.BlockEntity)
	idx := 0
	for y := y1; y <= y2; y++ {
		for x := x1; x <= x2; x++ {
			for z := z1; z <= z2; z++ {
				states[idx] = w.BlockAt(x, y, z)
				if entity, err := w.BlockEntityAt(x, y, z); err == nil && !entity.Empty() {
					entities[idx] = entity
				}
				idx++
			}
		}
	}

	players := s.playerSnapshot()
	lightChunks := make(map[[2]int]struct{})
	stairsCandidates := make(map[[3]int]struct{})
	changedPositions := make([][3]int, 0, min(int(volume), 4096))
	changed := 0
	idx = 0
	for oy := 0; oy < sizeY; oy++ {
		for ox := 0; ox < sizeX; ox++ {
			for oz := 0; oz < sizeZ; oz++ {
				sourceState := states[idx]
				entity, hasEntity := entities[idx]
				idx++
				if mode == "filtered" && sourceState != filter {
					continue
				}
				wx, wy, wz := dx+ox, dy+oy, dz+oz
				old := w.BlockAt(wx, wy, wz)
				if mode == "masked" && old != world.AirBlock {
					continue
				}
				if old == sourceState && !hasEntity {
					continue
				}
				if !w.SetBlock(wx, wy, wz, sourceState) {
					continue
				}
				if old != world.AirBlock {
					_ = w.RemoveBlockEntity(wx, wy, wz)
				}
				if hasEntity {
					_ = w.SetBlockEntity(wx, wy, wz, cloneBlockEntity(entity))
				}
				s.broadcastBlockUpdateNoLightTo(players, dim, wx, wy, wz, int32(sourceState))
				lightChunks[[2]int{wx >> 4, wz >> 4}] = struct{}{}
				changedPositions = append(changedPositions, [3]int{wx, wy, wz})
				changed++
				if s.isStairState(old) || s.isStairState(sourceState) {
					for zz := -1; zz <= 1; zz++ {
						for xx := -1; xx <= 1; xx++ {
							stairsCandidates[[3]int{wx + xx, wy, wz + zz}] = struct{}{}
						}
					}
				}
			}
		}
	}
	for _, pos := range changedPositions {
		s.updateRedstoneAround(dim, pos[0], pos[1], pos[2])
		s.updateFluidsAround(dim, pos[0], pos[1], pos[2])
	}
	for pos := range stairsCandidates {
		s.refreshStairsShape(dim, w, pos[0], pos[1], pos[2])
	}
	for chunk := range lightChunks {
		s.broadcastLightUpdatesAroundTo(players, dim, chunk[0]<<4, chunk[1]<<4)
	}
	player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf("已复制 %d 个方块。", changed)))
}

// cloneBlockEntity 深拷贝方块实体中的 slice，避免源/目标共享 Items/Bees
// 后，打开目标容器修改物品时同时改动源方块。
func cloneBlockEntity(entity world.BlockEntity) world.BlockEntity {
	if len(entity.Items) > 0 {
		entity.Items = append([]world.ContainerItem(nil), entity.Items...)
	}
	if len(entity.Bees) > 0 {
		entity.Bees = append([]world.BeeEntry(nil), entity.Bees...)
	}
	return entity
}
