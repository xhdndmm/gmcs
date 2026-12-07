//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package main

import (
	"fmt"
	"os"
	"path/filepath"
)

// decodeChunkBiomeAt 从官方区块负载中读取某个方块坐标的群系名。
// 群系调色板容器每个 section 是 4×4×4 单元，索引顺序与 PalettedContainer
// 一致：((cellY*4)+cellZ)*4+cellX。
func decodeChunkBiomeAt(payload []byte, x, y, z int) (string, error) {
	reader := &nbtReader{data: payload}
	kind, err := reader.u8()
	if err != nil {
		return "", err
	}
	if kind != tagCompound {
		return "", fmt.Errorf("根标签不是 compound")
	}
	if _, err := reader.str(); err != nil {
		return "", err
	}
	root, err := reader.payload(tagCompound)
	if err != nil {
		return "", err
	}
	sections := root.comp["sections"]
	if sections.kind != tagList {
		return "", fmt.Errorf("缺少 sections")
	}
	sectionY := floorDiv16(y)
	for _, section := range sections.list {
		if section.kind != tagCompound {
			continue
		}
		if section.comp["Y"].num != int64(sectionY) {
			continue
		}
		biomes, ok := section.comp["biomes"]
		if !ok || biomes.kind != tagCompound {
			return "", fmt.Errorf("section Y=%d 缺少 biomes", sectionY)
		}
		paletteTag := biomes.comp["palette"]
		if paletteTag.kind != tagList || len(paletteTag.list) == 0 {
			return "", fmt.Errorf("section Y=%d 群系调色板为空", sectionY)
		}
		palette := make([]string, len(paletteTag.list))
		for i, entry := range paletteTag.list {
			if entry.kind == tagString {
				palette[i] = entry.str
			}
		}
		if len(palette) == 1 {
			return palette[0], nil
		}
		data := biomes.comp["data"]
		if data.kind != tagLongArr || len(data.lngs) == 0 {
			return "", fmt.Errorf("section Y=%d 群系缺少数据", sectionY)
		}
		bits := 1
		for 1<<bits < len(palette) {
			bits++
		}
		perLong := 64 / bits
		mask := uint64(1<<bits) - 1
		localX := (x & 15) >> 2
		localZ := (z & 15) >> 2
		localY := (y - sectionY*16) >> 2
		index := (localY*4+localZ)*4 + localX
		value := (uint64(data.lngs[index/perLong]) >> uint((index%perLong)*bits)) & mask
		if int(value) >= len(palette) {
			return "", fmt.Errorf("section Y=%d 群系索引越界 %d/%d", sectionY, value, len(palette))
		}
		return palette[value], nil
	}
	return "", fmt.Errorf("找不到 section Y=%d", sectionY)
}

// readRegionBiomeAt 读取区域文件并返回指定方块坐标的群系名。
func readRegionBiomeAt(path string, x, y, z int) (string, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	chunkX, chunkZ := floorDiv16(x), floorDiv16(z)
	regionX, regionZ, err := regionCoords(filepath.Base(path))
	if err != nil {
		return "", err
	}
	localX, localZ := chunkX-regionX*32, chunkZ-regionZ*32
	if localX < 0 || localX >= 32 || localZ < 0 || localZ >= 32 {
		return "", fmt.Errorf("坐标不在区域文件内")
	}
	index := localZ*32 + localX
	location := uint32(raw[index*4])<<24 | uint32(raw[index*4+1])<<16 | uint32(raw[index*4+2])<<8 | uint32(raw[index*4+3])
	offset := int(location >> 8)
	count := int(location & 0xFF)
	if offset == 0 || count == 0 {
		return "", fmt.Errorf("区块未保存")
	}
	start := offset * 4096
	length := int(uint32(raw[start])<<24 | uint32(raw[start+1])<<16 | uint32(raw[start+2])<<8 | uint32(raw[start+3]))
	payload, err := decompress(raw[start+4], raw[start+5:start+4+length])
	if err != nil {
		return "", err
	}
	return decodeChunkBiomeAt(payload, x, y, z)
}
