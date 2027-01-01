//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

// vancmp 读取官方服务端生成的区域文件（Anvil），与 gmcs 的原版生成器
// 逐方块对比。配合"纯地形"数据包（清空群系地物与雕刻器、关闭矿脉）使用，
// 这样官方区块只包含 密度 + 含水层 + 表面规则 的结果。
//
// 用法：
//
//	go run ./tools/vancmp -mca /tmp/mcserver/Mojang-1.21.11/terrain/region/r.0.0.mca -seed 4321
package main

import (
	"encoding/binary"
	"fmt"
	"slices"
	"strings"
)

func (r *nbtReader) i32() (int32, error) {
	if err := r.need(4); err != nil {
		return 0, err
	}
	value := int32(binary.BigEndian.Uint32(r.data[r.pos:]))
	r.pos += 4
	return value, nil
}

func (r *nbtReader) i64() (int64, error) {
	if err := r.need(8); err != nil {
		return 0, err
	}
	value := int64(binary.BigEndian.Uint64(r.data[r.pos:]))
	r.pos += 8
	return value, nil
}

func (r *nbtReader) str() (string, error) {
	length, err := r.i16()
	if err != nil {
		return "", err
	}
	n := int(length)
	if n < 0 {
		return "", fmt.Errorf("negative NBT string length %d", n)
	}
	if err := r.need(n); err != nil {
		return "", err
	}
	raw := r.data[r.pos : r.pos+n]
	r.pos += n
	if n == 0 {
		return "", nil
	}
	if r.intern != nil {
		if cached, ok := r.intern[string(raw)]; ok {
			return cached, nil
		}
		value := string(raw)
		r.intern[value] = value
		return value, nil
	}
	return string(raw), nil
}

func (r *nbtReader) rawStr() ([]byte, error) {
	length, err := r.i16()
	if err != nil {
		return nil, err
	}
	n := int(length)
	if n < 0 {
		return nil, fmt.Errorf("negative NBT string length %d", n)
	}
	if err := r.need(n); err != nil {
		return nil, err
	}
	raw := r.data[r.pos : r.pos+n]
	r.pos += n
	return raw, nil
}

func (r *nbtReader) skipStr() error {
	length, err := r.i16()
	if err != nil {
		return err
	}
	n := int(length)
	if n < 0 {
		return fmt.Errorf("negative NBT string length %d", n)
	}
	if err := r.need(n); err != nil {
		return err
	}
	r.pos += n
	return nil
}

// skipPayload 跳过任意 NBT 负载，不分配标签树或字符串。
func (r *nbtReader) skipPayload(kind byte) error {
	switch kind {
	case tagByte:
		if err := r.need(1); err != nil {
			return err
		}
		r.pos++
		return nil
	case tagShort:
		if err := r.need(2); err != nil {
			return err
		}
		r.pos += 2
		return nil
	case tagInt, tagFloat:
		if err := r.need(4); err != nil {
			return err
		}
		r.pos += 4
		return nil
	case tagLong, tagDouble:
		if err := r.need(8); err != nil {
			return err
		}
		r.pos += 8
		return nil
	case tagString:
		return r.skipStr()
	case tagByteArr:
		length, err := r.i32()
		if err != nil {
			return err
		}
		if err := r.need(int(length)); err != nil {
			return err
		}
		r.pos += int(length)
		return nil
	case tagIntArr:
		length, err := r.i32()
		if err != nil {
			return err
		}
		n := int(length) * 4
		if err := r.need(n); err != nil {
			return err
		}
		r.pos += n
		return nil
	case tagLongArr:
		length, err := r.i32()
		if err != nil {
			return err
		}
		n := int(length) * 8
		if err := r.need(n); err != nil {
			return err
		}
		r.pos += n
		return nil
	case tagList:
		elementKind, err := r.u8()
		if err != nil {
			return err
		}
		length, err := r.i32()
		if err != nil {
			return err
		}
		for i := int32(0); i < length; i++ {
			if err := r.skipPayload(elementKind); err != nil {
				return err
			}
		}
		return nil
	case tagCompound:
		for {
			childKind, err := r.u8()
			if err != nil {
				return err
			}
			if childKind == tagEnd {
				return nil
			}
			if err := r.skipStr(); err != nil {
				return err
			}
			if err := r.skipPayload(childKind); err != nil {
				return err
			}
		}
	default:
		return fmt.Errorf("未知 NBT 类型 %d", kind)
	}
}

func (r *nbtReader) payload(kind byte) (tag, error) {
	switch kind {
	case tagByte:
		value, err := r.u8()
		return tag{kind: kind, num: int64(int8(value))}, err
	case tagShort:
		value, err := r.i16()
		return tag{kind: kind, num: int64(value)}, err
	case tagInt:
		value, err := r.i32()
		return tag{kind: kind, num: int64(value)}, err
	case tagLong:
		value, err := r.i64()
		return tag{kind: kind, num: value}, err
	case tagFloat:
		value, err := r.i32()
		return tag{kind: kind, num: int64(value)}, err
	case tagDouble:
		value, err := r.i64()
		return tag{kind: kind, num: value}, err
	case tagString:
		value, err := r.str()
		return tag{kind: kind, str: value}, err
	case tagByteArr:
		length, err := r.i32()
		if err != nil {
			return tag{}, err
		}
		if err := r.need(int(length)); err != nil {
			return tag{}, err
		}
		r.pos += int(length)
		return tag{kind: kind}, nil
	case tagIntArr:
		length, err := r.i32()
		if err != nil {
			return tag{}, err
		}
		n := int(length)
		if err := r.need(n * 4); err != nil {
			return tag{}, err
		}
		values := make([]int64, n)
		src := r.data[r.pos : r.pos+n*4]
		for i := range values {
			values[i] = int64(int32(binary.BigEndian.Uint32(src)))
			src = src[4:]
		}
		r.pos += n * 4
		return tag{kind: kind, lngs: values}, nil
	case tagLongArr:
		length, err := r.i32()
		if err != nil {
			return tag{}, err
		}
		n := int(length)
		if err := r.need(n * 8); err != nil {
			return tag{}, err
		}
		values := make([]int64, n)
		src := r.data[r.pos : r.pos+n*8]
		for i := range values {
			values[i] = int64(binary.BigEndian.Uint64(src))
			src = src[8:]
		}
		r.pos += n * 8
		return tag{kind: kind, lngs: values}, nil
	case tagList:
		elementKind, err := r.u8()
		if err != nil {
			return tag{}, err
		}
		length, err := r.i32()
		if err != nil {
			return tag{}, err
		}
		if length <= 0 {
			return tag{kind: kind}, nil
		}
		items := make([]tag, length)
		for i := int32(0); i < length; i++ {
			item, err := r.payload(elementKind)
			if err != nil {
				return tag{}, err
			}
			items[i] = item
		}
		return tag{kind: kind, list: items}, nil
	case tagCompound:
		compound := make(map[string]tag, 8)
		for {
			childKind, err := r.u8()
			if err != nil {
				return tag{}, err
			}
			if childKind == tagEnd {
				break
			}
			name, err := r.str()
			if err != nil {
				return tag{}, err
			}
			value, err := r.payload(childKind)
			if err != nil {
				return tag{}, err
			}
			compound[name] = value
		}
		return tag{kind: kind, comp: compound}, nil
	default:
		return tag{}, fmt.Errorf("未知 NBT 类型 %d", kind)
	}
}

// decodeChunk 从区块 NBT 解出全部方块名（y 从 minY 到 minY+height，z、x 依次）。
func decodeChunk(payload []byte, minY, height int, leafDistances []byte) ([]string, string, error) {
	return decodeChunkWithIntern(payload, minY, height, leafDistances, make(map[string]string, 128))
}

func fillAir(names []string) {
	if len(names) == 0 {
		return
	}
	names[0] = "minecraft:air"
	for filled := 1; filled < len(names); filled *= 2 {
		copy(names[filled:], names[:filled])
	}
}

func decodeChunkWithIntern(payload []byte, minY, height int, leafDistances []byte, intern map[string]string) ([]string, string, error) {
	reader := nbtReader{data: payload, intern: intern}
	kind, err := reader.u8()
	if err != nil {
		return nil, "", err
	}
	if kind != tagCompound {
		return nil, "", fmt.Errorf("根标签不是 compound")
	}
	if err := reader.skipStr(); err != nil { // 根名
		return nil, "", err
	}
	root, err := reader.payload(tagCompound)
	if err != nil {
		return nil, "", err
	}
	sections := root.comp["sections"]
	if sections.kind != tagList {
		return nil, "", fmt.Errorf("缺少 sections")
	}
	if debugChunk {
		keys := make([]string, 0, len(root.comp))
		for key := range root.comp {
			keys = append(keys, key)
		}
		slices.Sort(keys)
		fmt.Printf("[debug] root keys=%v sections=%d status=%q xPos=%d zPos=%d\n",
			keys, len(sections.list), root.comp["Status"].str, root.comp["xPos"].num, root.comp["zPos"].num)
		if hm, ok := root.comp["Heightmaps"]; ok {
			if mb, ok := hm.comp["MOTION_BLOCKING"]; ok {
				fmt.Printf("[debug] MOTION_BLOCKING longs=%d first=%d\n", len(mb.lngs), mb.lngs[0])
			}
		}
		if biomes, ok := sections.list[0].comp["biomes"]; ok {
			fmt.Printf("[debug] biomes kind=%d palette=%d\n", biomes.kind, len(biomes.comp["palette"].list))
		}
		if len(sections.list) > 0 {
			for _, section := range sections.list {
				y := int64(-999)
				if value, ok := section.comp["Y"]; ok {
					y = value.num
				}
				paletteSize := 0
				hasData := false
				if states, ok := section.comp["block_states"]; ok {
					paletteSize = len(states.comp["palette"].list)
					_, hasData = states.comp["data"]
				}
				fmt.Printf("[debug] section Y=%d palette=%d data=%v\n", y, paletteSize, hasData)
				if states, ok := section.comp["block_states"]; ok && hasData {
					for i, entry := range states.comp["palette"].list {
						if i >= 4 {
							break
						}
						fmt.Printf("[debug]    palette[%d] = %q kind=%d\n", i, entry.comp["Name"].str, entry.kind)
					}
				}
			}
		}
	}
	// minY/height 由维度决定：主世界 -64/384，下界 0/256，末地 0/256。
	names := make([]string, height*256)
	fillAir(names)
	var palette []string
	var paletteDistances []byte
	for _, section := range sections.list {
		if section.kind != tagCompound {
			continue
		}
		yTag, ok := section.comp["Y"]
		if !ok {
			continue
		}
		sectionY := int(yTag.num)
		states, ok := section.comp["block_states"]
		if !ok || states.kind != tagCompound {
			continue
		}
		paletteTag, ok := states.comp["palette"]
		if !ok || paletteTag.kind != tagList {
			continue
		}
		palLen := len(paletteTag.list)
		if palLen == 0 {
			continue
		}
		if cap(palette) < palLen {
			palette = make([]string, palLen)
		} else {
			palette = palette[:palLen]
		}
		if leafDistances != nil {
			if cap(paletteDistances) < palLen {
				paletteDistances = make([]byte, palLen)
			} else {
				paletteDistances = paletteDistances[:palLen]
				clear(paletteDistances)
			}
		}
		for i, entry := range paletteTag.list {
			name := "minecraft:air"
			if value, ok := entry.comp["Name"]; ok {
				name = value.str
			}
			palette[i] = name
			if leafDistances != nil && strings.HasSuffix(name, "_leaves") {
				paletteDistances[i] = leafDistanceValue(entry.comp["Properties"].comp["distance"].str)
			}
		}
		base := (sectionY*16 - minY) * 256
		if base < 0 || base+4096 > len(names) {
			continue
		}
		dst := names[base : base+4096]
		if palLen == 1 {
			p0 := palette[0]
			if leafDistances != nil {
				d0 := paletteDistances[0]
				dstDist := leafDistances[base : base+4096]
				for i := range dst {
					dst[i] = p0
					dstDist[i] = d0
				}
			} else {
				if p0 != "minecraft:air" {
					for i := range dst {
						dst[i] = p0
					}
				}
			}
			continue
		}
		bits := 4
		for (1 << bits) < palLen {
			bits++
		}
		dataTag, ok := states.comp["data"]
		if !ok || dataTag.kind != tagLongArr {
			continue
		}
		perLong := 64 / bits
		mask := uint64(1)<<bits - 1
		shiftBits := uint(bits)
		lngs := dataTag.lngs
		idx := 0
		if leafDistances != nil {
			dstDist := leafDistances[base : base+4096]
			for _, w := range lngs {
				v := uint64(w)
				for j := 0; j < perLong && idx < 4096; j++ {
					pi := int(v & mask)
					v >>= shiftBits
					if pi < palLen {
						dst[idx] = palette[pi]
						dstDist[idx] = paletteDistances[pi]
					}
					idx++
				}
				if idx >= 4096 {
					break
				}
			}
		} else {
			for _, w := range lngs {
				v := uint64(w)
				for j := 0; j < perLong && idx < 4096; j++ {
					pi := int(v & mask)
					v >>= shiftBits
					if pi < palLen {
						dst[idx] = palette[pi]
					}
					idx++
				}
				if idx >= 4096 {
					break
				}
			}
		}
	}
	status := root.comp["Status"].str
	return names, status, nil
}

// A leaf block with no explicit state properties uses the default distance of 7.
func leafDistanceValue(value string) byte {
	if len(value) == 1 && value[0] >= '1' && value[0] <= '7' {
		return value[0] - '0'
	}
	return 7
}
