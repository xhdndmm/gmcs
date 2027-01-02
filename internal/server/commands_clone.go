//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"strconv"

	"gmcs/internal/protocol"
	"gmcs/internal/world"
)

var r1810CloneMaxVolMsg = "区域方块数超出上限 " + strconv.Itoa(fillMaxVolume)

// handleCloneCommand 实现 /clone <x1> <y1> <z1> <x2> <y2> <z2> <destX> <destY> <destZ>
// [replace|masked|filtered <filter>] [force|normal]。
//
// 复制方块状态与方块实体数据；normal（默认）拒绝源/目标重叠，force 允许
// 重叠，此时源区域先完整读入以保证复制结果稳定。filtered 按源方块状态或
// 方块标签过滤；replace/masked 与命令语义一致。
func (s *Server) handleCloneCommand(player *session, source commandSource, argument string) {
	var fieldBuf [16]string
	fields := r1810FieldsASCII(argument, fieldBuf[:0])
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
	forceOverlap := false
	var filter commandBlockFilter
	if index < len(fields) {
		switch token := r1810ToLowerASCII(fields[index]); token {
		case "replace", "masked":
			mode = token
			index++
		case "filtered":
			mode = "filtered"
			index++
			if index >= len(fields) {
				player.tryWrite(protocol.EncodeSystemChat("filtered 模式需要过滤方块状态"))
				return
			}
			filter, err = parseCommandBlockFilter(fields[index])
			if err != nil {
				player.tryWrite(protocol.EncodeSystemChat("过滤方块状态无效：" + err.Error()))
				return
			}
			index++
		case "force":
			// 允许省略模式直接写 force/normal。
			forceOverlap = true
		case "normal":
			forceOverlap = false
		default:
			player.tryWrite(protocol.EncodeSystemChat("未知模式：" + fields[index] + "（replace/masked/filtered）"))
			return
		}
	}
	if index < len(fields) {
		switch r1810ToLowerASCII(fields[index]) {
		case "force":
			forceOverlap = true
			index++
		case "normal":
			forceOverlap = false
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
	// 原版要求源区域位于世界高度内；越界坐标不能被当成空气静默复制。
	if _, ok := world.SectionIndex(y1); !ok {
		player.tryWrite(protocol.EncodeSystemChat("源区域 Y 超出世界范围"))
		return
	}
	if _, ok := world.SectionIndex(y2); !ok {
		player.tryWrite(protocol.EncodeSystemChat("源区域 Y 超出世界范围"))
		return
	}
	// 无符号差值避免 x2-x1+1 在极值坐标下发生 int64 溢出回绕。
	spanX := uint64(x2) - uint64(x1)
	spanY := uint64(y2) - uint64(y1)
	spanZ := uint64(z2) - uint64(z1)
	if spanX >= uint64(fillMaxVolume) || spanY >= uint64(fillMaxVolume) || spanZ >= uint64(fillMaxVolume) {
		player.tryWrite(protocol.EncodeSystemChat(r1810CloneMaxVolMsg))
		return
	}
	sizeX, sizeY, sizeZ := int(spanX)+1, int(spanY)+1, int(spanZ)+1
	volume := int64(sizeX) * int64(sizeY) * int64(sizeZ)
	if volume <= 0 || volume > fillMaxVolume {
		var buf [96]byte
		b := append(buf[:0], "区域方块数 "...)
		b = strconv.AppendInt(b, volume, 10)
		b = append(b, " 超出上限 "...)
		b = strconv.AppendInt(b, int64(fillMaxVolume), 10)
		player.tryWrite(protocol.EncodeSystemChat(string(b)))
		return
	}
	if dx > math.MaxInt-(sizeX-1) || dz > math.MaxInt-(sizeZ-1) {
		player.tryWrite(protocol.EncodeSystemChat("目标坐标超出整数范围"))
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
	// 原版 normal（默认）拒绝源区域与目标区域重叠；force 才允许重叠复制。
	if !forceOverlap && commandRegionsOverlap(
		x1, y1, z1, x2, y2, z2,
		dx, dy, dz, dx+sizeX-1, dy+sizeY-1, dz+sizeZ-1) {
		player.tryWrite(protocol.EncodeSystemChat("源区域与目标区域重叠；请使用 force 允许重叠复制。"))
		return
	}
	dim := source.dim
	w := s.worldFor(dim)
	if w == nil {
		player.tryWrite(protocol.EncodeSystemChat("目标维度不可用。"))
		return
	}

	// 先完整读取源区域，使 force 允许的重叠复制也不会边写边读。
	states := make([]uint16, volume)
	var entities map[int]world.BlockEntity
	idx := 0
	for y := y1; y <= y2; y++ {
		for x := x1; x <= x2; x++ {
			for z := z1; z <= z2; z++ {
				state := w.BlockAt(x, y, z)
				states[idx] = state
				if state != world.AirBlock {
					if entity, err := w.BlockEntityAt(x, y, z); err == nil && !entity.Empty() {
						if entities == nil {
							entities = make(map[int]world.BlockEntity)
						}
						entities[idx] = entity
					}
				}
				idx++
			}
		}
	}

	players := s.playerSnapshot()
	chunkSpan := ((dx+sizeX-1)>>4 - (dx >> 4) + 1) * ((dz+sizeZ-1)>>4 - (dz >> 4) + 1)
	if chunkSpan < 1 {
		chunkSpan = 1
	} else if chunkSpan > 1024 {
		chunkSpan = 1024
	}
	lightChunks := make(map[[2]int]struct{}, chunkSpan)
	var stairsCandidates map[[3]int]struct{}
	changedPositions := make([][3]int, 0, min(int(volume), 4096))
	changed := 0
	isFiltered := mode == "filtered"
	isMasked := mode == "masked"
	lastStairState := uint16(world.AirBlock)
	lastStairVal := false
	isStairCached := func(st uint16) bool {
		if st == world.AirBlock {
			return false
		}
		if st == lastStairState {
			return lastStairVal
		}
		lastStairState = st
		lastStairVal = s.isStairState(st)
		return lastStairVal
	}
	idx = 0
	for oy := 0; oy < sizeY; oy++ {
		wy := dy + oy
		for ox := 0; ox < sizeX; ox++ {
			wx := dx + ox
			cx := wx >> 4
			for oz := 0; oz < sizeZ; oz++ {
				sourceState := states[idx]
				var entity world.BlockEntity
				hasEntity := false
				if entities != nil {
					entity, hasEntity = entities[idx]
				}
				idx++
				if isFiltered && !filter.matches(sourceState) {
					continue
				}
				wz := dz + oz
				old := w.BlockAt(wx, wy, wz)
				if isMasked && old != world.AirBlock {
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
				lightChunks[[2]int{cx, wz >> 4}] = struct{}{}
				changedPositions = append(changedPositions, [3]int{wx, wy, wz})
				changed++
				if isStairCached(old) || isStairCached(sourceState) {
					if stairsCandidates == nil {
						stairsCandidates = make(map[[3]int]struct{})
					}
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
	var buf [64]byte
	b := append(buf[:0], "已复制 "...)
	b = strconv.AppendInt(b, int64(changed), 10)
	b = append(b, " 个方块。"...)
	player.tryWrite(protocol.EncodeSystemChat(string(b)))
}

// commandRegionsOverlap 报告两个闭区间长方体是否相交。
func commandRegionsOverlap(ax1, ay1, az1, ax2, ay2, az2, bx1, by1, bz1, bx2, by2, bz2 int) bool {
	return ax1 <= bx2 && bx1 <= ax2 &&
		ay1 <= by2 && by1 <= ay2 &&
		az1 <= bz2 && bz1 <= az2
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
