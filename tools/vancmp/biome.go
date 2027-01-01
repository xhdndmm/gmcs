//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// decodeChunkBiomeAt 从官方区块负载中读取某个方块坐标的群系名。
// 群系调色板容器每个 section 是 4×4×4 单元，索引顺序与 PalettedContainer
// 一致：((cellY*4)+cellZ)*4+cellX。
func decodeChunkBiomeAt(payload []byte, x, y, z int) (string, error) {
	reader := nbtReader{data: payload}
	kind, err := reader.u8()
	if err != nil {
		return "", err
	}
	if kind != tagCompound {
		return "", fmt.Errorf("根标签不是 compound")
	}
	if err := reader.skipStr(); err != nil {
		return "", err
	}
	sectionY := floorDiv16(y)
	for {
		childKind, err := reader.u8()
		if err != nil {
			return "", err
		}
		if childKind == tagEnd {
			return "", fmt.Errorf("缺少 sections")
		}
		name, err := reader.rawStr()
		if err != nil {
			return "", err
		}
		if string(name) != "sections" {
			if err := reader.skipPayload(childKind); err != nil {
				return "", err
			}
			continue
		}
		if childKind != tagList {
			return "", fmt.Errorf("缺少 sections")
		}
		elemKind, err := reader.u8()
		if err != nil {
			return "", err
		}
		count, err := reader.i32()
		if err != nil {
			return "", err
		}
		for i := int32(0); i < count; i++ {
			if elemKind != tagCompound {
				if err := reader.skipPayload(elemKind); err != nil {
					return "", err
				}
				continue
			}
			hasY := false
			curY := 0
			hasBiomes := false
			var palette []string
			var data []int64
			for {
				sk, err := reader.u8()
				if err != nil {
					return "", err
				}
				if sk == tagEnd {
					break
				}
				sname, err := reader.rawStr()
				if err != nil {
					return "", err
				}
				switch string(sname) {
				case "Y":
					if sk == tagByte {
						b, err := reader.u8()
						if err != nil {
							return "", err
						}
						curY = int(int8(b))
						hasY = true
					} else {
						t, err := reader.payload(sk)
						if err != nil {
							return "", err
						}
						curY = int(t.num)
						hasY = true
					}
				case "biomes":
					if hasY && curY != sectionY {
						if err := reader.skipPayload(sk); err != nil {
							return "", err
						}
						continue
					}
					if sk != tagCompound {
						if err := reader.skipPayload(sk); err != nil {
							return "", err
						}
						continue
					}
					hasBiomes = true
					var perr error
					palette, data, perr = reader.readBiomesCompound()
					if perr != nil {
						return "", perr
					}
				default:
					if err := reader.skipPayload(sk); err != nil {
						return "", err
					}
				}
			}
			if !hasY || curY != sectionY {
				continue
			}
			if !hasBiomes {
				return "", fmt.Errorf("section Y=%d 缺少 biomes", sectionY)
			}
			if len(palette) == 0 {
				return "", fmt.Errorf("section Y=%d 群系调色板为空", sectionY)
			}
			if len(palette) == 1 {
				return palette[0], nil
			}
			if len(data) == 0 {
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
			value := (uint64(data[index/perLong]) >> uint((index%perLong)*bits)) & mask
			if int(value) >= len(palette) {
				return "", fmt.Errorf("section Y=%d 群系索引越界 %d/%d", sectionY, value, len(palette))
			}
			return palette[value], nil
		}
		return "", fmt.Errorf("找不到 section Y=%d", sectionY)
	}
}

func (r *nbtReader) readBiomesCompound() ([]string, []int64, error) {
	var palette []string
	var data []int64
	for {
		bk, err := r.u8()
		if err != nil {
			return nil, nil, err
		}
		if bk == tagEnd {
			return palette, data, nil
		}
		bname, err := r.rawStr()
		if err != nil {
			return nil, nil, err
		}
		switch string(bname) {
		case "palette":
			if bk != tagList {
				if err := r.skipPayload(bk); err != nil {
					return nil, nil, err
				}
				continue
			}
			ek, err := r.u8()
			if err != nil {
				return nil, nil, err
			}
			n, err := r.i32()
			if err != nil {
				return nil, nil, err
			}
			if n > 0 {
				palette = make([]string, n)
			}
			for i := int32(0); i < n; i++ {
				if ek == tagString {
					s, err := r.str()
					if err != nil {
						return nil, nil, err
					}
					palette[i] = s
				} else {
					if err := r.skipPayload(ek); err != nil {
						return nil, nil, err
					}
				}
			}
		case "data":
			if bk != tagLongArr {
				if err := r.skipPayload(bk); err != nil {
					return nil, nil, err
				}
				continue
			}
			n, err := r.i32()
			if err != nil {
				return nil, nil, err
			}
			cnt := int(n)
			if err := r.need(cnt * 8); err != nil {
				return nil, nil, err
			}
			if cnt > 0 {
				data = make([]int64, cnt)
				src := r.data[r.pos : r.pos+cnt*8]
				for i := range data {
					data[i] = int64(binary.BigEndian.Uint64(src))
					src = src[8:]
				}
			}
			r.pos += cnt * 8
		default:
			if err := r.skipPayload(bk); err != nil {
				return nil, nil, err
			}
		}
	}
}

// readRegionBiomeAt 读取区域文件并返回指定方块坐标的群系名。
func readRegionBiomeAt(path string, x, y, z int) (string, error) {
	chunkX, chunkZ := floorDiv16(x), floorDiv16(z)
	regionX, regionZ, err := regionCoords(filepath.Base(path))
	if err != nil {
		return "", err
	}
	localX, localZ := chunkX-regionX*32, chunkZ-regionZ*32
	if localX < 0 || localX >= 32 || localZ < 0 || localZ >= 32 {
		return "", fmt.Errorf("坐标不在区域文件内")
	}
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()

	index := localZ*32 + localX
	var locBuf [4]byte
	if _, err := f.ReadAt(locBuf[:], int64(index)*4); err != nil {
		return "", err
	}
	location := binary.BigEndian.Uint32(locBuf[:])
	offset := int64(location >> 8)
	count := int(location & 0xFF)
	if offset == 0 || count == 0 {
		return "", fmt.Errorf("区块未保存")
	}
	start := offset * 4096
	var hdr [5]byte
	if _, err := f.ReadAt(hdr[:], start); err != nil {
		return "", err
	}
	length := int(binary.BigEndian.Uint32(hdr[0:4]))
	if length <= 1 {
		return "", io.ErrUnexpectedEOF
	}
	rawBuf := decompBufPool.Get().(*bytes.Buffer)
	defer decompBufPool.Put(rawBuf)
	rawBuf.Reset()
	rawBuf.Grow(length - 1)
	rawPayload := rawBuf.AvailableBuffer()[:length-1]
	if _, err := f.ReadAt(rawPayload, start+5); err != nil {
		return "", err
	}
	buf := decompBufPool.Get().(*bytes.Buffer)
	defer decompBufPool.Put(buf)
	payload, err := decompressInto(hdr[4], rawPayload, buf)
	if err != nil {
		return "", err
	}
	return decodeChunkBiomeAt(payload, x, y, z)
}
