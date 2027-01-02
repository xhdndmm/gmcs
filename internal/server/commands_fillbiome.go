//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"strconv"

	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

var r1005FillBiomeYRangeMsg = "Y 坐标超出世界范围（" + strconv.Itoa(world.WorldMinY) + ".." + strconv.Itoa(world.WorldMinY+world.WorldHeight-1) + "）"

// handleFillBiomeCommand 实现 /fillbiome <from> <to> <biome>。
//
// gmcs 的区块只保存地表 4×4 群系网格（没有 3D biome 分区），因此命令按
// x/z 矩形批量设置群系单元；from/to 的 Y 坐标只做世界范围校验，不参与
// 群系选择。修改会标记区块待保存，并立即反映在 World.BiomeAt 上。
func (s *Server) handleFillBiomeCommand(player *session, source commandSource, argument string) {
	var fieldBuf [8]string
	fields := r1910Fields(argument, fieldBuf[:])
	if len(fields) != 7 {
		player.tryWrite(protocol.EncodeSystemChat(
			"用法：/fillbiome <x1> <y1> <z1> <x2> <y2> <z2> <群系>"))
		return
	}
	x1, y1, z1, err := commandBlockPositionFrom(source, fields[0], fields[1], fields[2])
	if err != nil {
		player.tryWrite(protocol.EncodeSystemChat("坐标无效或超出上限：" + err.Error()))
		return
	}
	x2, y2, z2, err := commandBlockPositionFrom(source, fields[3], fields[4], fields[5])
	if err != nil {
		player.tryWrite(protocol.EncodeSystemChat("坐标无效或超出上限：" + err.Error()))
		return
	}
	if _, ok := world.SectionIndex(y1); !ok {
		player.tryWrite(protocol.EncodeSystemChat(r1005FillBiomeYRangeMsg))
		return
	}
	if _, ok := world.SectionIndex(y2); !ok {
		player.tryWrite(protocol.EncodeSystemChat(r1005FillBiomeYRangeMsg))
		return
	}
	biomeName := qualifyEntityName(fields[6])
	biomeID, ok := registry.SyncEntryID("minecraft:worldgen/biome", biomeName)
	if !ok {
		player.tryWrite(protocol.EncodeSystemChat("未知群系：" + fields[6]))
		return
	}
	if x1 > x2 {
		x1, x2 = x2, x1
	}
	if z1 > z2 {
		z1, z2 = z2, z1
	}
	sizeX := int64(x2) - int64(x1) + 1
	sizeZ := int64(z2) - int64(z1) + 1
	if sizeX <= 0 || sizeZ <= 0 || sizeX > fillMaxVolume || sizeZ > fillMaxVolume {
		var buf [64]byte
		b := append(buf[:0], "区域方块数超出上限 "...)
		b = strconv.AppendInt(b, int64(fillMaxVolume), 10)
		player.tryWrite(protocol.EncodeSystemChat(string(b)))
		return
	}
	area := sizeX * sizeZ
	if area <= 0 || area > fillMaxVolume {
		var buf [96]byte
		b := append(buf[:0], "区域方块数 "...)
		b = strconv.AppendInt(b, area, 10)
		b = append(b, " 超出上限 "...)
		b = strconv.AppendInt(b, int64(fillMaxVolume), 10)
		player.tryWrite(protocol.EncodeSystemChat(string(b)))
		return
	}
	const maxFillBiomeChunks = 256
	chunksX := int64(x2>>4) - int64(x1>>4) + 1
	chunksZ := int64(z2>>4) - int64(z1>>4) + 1
	if chunksX <= 0 || chunksZ <= 0 || chunksX > maxFillBiomeChunks || chunksZ > maxFillBiomeChunks || chunksX*chunksZ > maxFillBiomeChunks {
		var buf [64]byte
		b := append(buf[:0], "区域涉及区块数超出上限 "...)
		b = strconv.AppendInt(b, maxFillBiomeChunks, 10)
		player.tryWrite(protocol.EncodeSystemChat(string(b)))
		return
	}
	w := s.worldFor(source.dim)
	if w == nil {
		player.tryWrite(protocol.EncodeSystemChat("目标维度不可用。"))
		return
	}
	changed, err := w.SetBiomeArea(x1, z1, x2, z2, uint16(biomeID))
	if err != nil {
		player.tryWrite(protocol.EncodeSystemChat("设置群系失败：" + err.Error()))
		return
	}
	var buf [128]byte
	b := append(buf[:0], "已将 "...)
	b = strconv.AppendInt(b, int64(changed), 10)
	b = append(b, " 个群系单元设置为 "...)
	b = append(b, biomeName...)
	b = append(b, "。"...)
	player.tryWrite(protocol.EncodeSystemChat(string(b)))
}
