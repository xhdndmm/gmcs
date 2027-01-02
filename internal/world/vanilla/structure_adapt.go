//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

// adaptStructureTerrain 是 Beardifier 的生成后近似：在结构模板放置前，
// 按模板每列的最低方块，把低于该高度的空气/水补成石头支撑。原版 Beardifier
// 在密度阶段计算更平滑的 beard 偏移；这里保留确定性和不破坏模板语义。
var adaptStoneState = SurfaceBlock{Name: "minecraft:stone"}

func adaptStructureTerrain(chunk *GeneratedChunk, piece structurePiece) {
	if chunk == nil || piece.template == nil {
		return
	}
	adaptation := piece.terrainAdaptation
	isBeard := adaptation == "minecraft:beard_thin" || adaptation == "minecraft:beard_box"
	isBury := adaptation == "minecraft:bury"
	if !isBeard && !isBury {
		return
	}
	palette := piece.template.Palette
	paletteLen := len(palette)
	var paletteAirBuf [64]bool
	var paletteAir []bool
	if paletteLen <= len(paletteAirBuf) {
		paletteAir = paletteAirBuf[:paletteLen]
	} else {
		paletteAir = make([]bool, paletteLen)
	}
	for i := 0; i < paletteLen; i++ {
		paletteAir[i] = palette[i].IsAir()
	}
	size := piece.template.Size
	ox, oy, oz := piece.origin[0], piece.origin[1], piece.origin[2]
	cMinX, cMinZ := chunk.MinX, chunk.MinZ
	cMaxX, cMaxZ := cMinX+15, cMinZ+15
	cMinY, cMaxY := chunk.MinY, chunk.MinY+chunk.Height-1

	var seen [256]bool
	var floors [256]int
	var tops [256]int
	anySeen := false
	for _, block := range piece.template.Blocks {
		if block.State < 0 || block.State >= paletteLen || paletteAir[block.State] {
			continue
		}
		pos := transformTemplatePos(block.Pos, size, piece.rotation, piece.mirror)
		x, z := ox+pos[0], oz+pos[2]
		if x < cMinX || x > cMaxX || z < cMinZ || z > cMaxZ {
			continue
		}
		y := oy + pos[1]
		idx := (z-cMinZ)*16 + (x - cMinX)
		if !seen[idx] {
			seen[idx] = true
			floors[idx] = y
			tops[idx] = y
			anySeen = true
			continue
		}
		if y < floors[idx] {
			floors[idx] = y
		}
		if y > tops[idx] {
			tops[idx] = y
		}
	}
	if !anySeen {
		return
	}
	snap := blockInternSnap.Load()
	stoneID := blockIDStone
	noCapture := chunk.capture == nil && chunk.captureCompact == nil
	for lz := 0; lz < 16; lz++ {
		z := cMinZ + lz
		row := lz * 16
		for lx := 0; lx < 16; lx++ {
			idx := row + lx
			if !seen[idx] {
				continue
			}
			x := cMinX + lx
			ground := chunk.heights[idx]
			if isBeard {
				floor := floors[idx]
				if ground >= floor-1 {
					continue
				}
				startY := ground + 1
				if startY < cMinY {
					startY = cMinY
				}
				endY := floor - 1
				if endY > cMaxY {
					endY = cMaxY
				}
				if startY > endY {
					continue
				}
				if noCapture {
					pos := (startY-cMinY)*256 + idx
					wrote := -1
					for y := startY; y <= endY; y++ {
						entry := snap.entries[chunk.blocks[pos]]
						if entry.isAir || entry.isWater {
							chunk.blocks[pos] = stoneID
							wrote = y
						}
						pos += 256
					}
					if wrote > chunk.heights[idx] {
						chunk.heights[idx] = wrote
					}
				} else {
					for y := startY; y <= endY; y++ {
						entry := snap.entries[chunk.BlockIDAt(x, y, z)]
						if entry.isAir || entry.isWater {
							chunk.SetBlockID(x, y, z, stoneID)
						}
					}
				}
			} else {
				top := tops[idx]
				if ground <= top {
					continue
				}
				startY := top + 1
				if startY < cMinY {
					startY = cMinY
				}
				endY := ground
				if endY > cMaxY {
					endY = cMaxY
				}
				if startY > endY {
					continue
				}
				if noCapture {
					pos := (startY-cMinY)*256 + idx
					for y := startY; y <= endY; y++ {
						if snap.entries[chunk.blocks[pos]].isAir {
							chunk.blocks[pos] = stoneID
						}
						pos += 256
					}
				} else {
					for y := startY; y <= endY; y++ {
						if snap.entries[chunk.BlockIDAt(x, y, z)].isAir {
							chunk.SetBlockID(x, y, z, stoneID)
						}
					}
				}
			}
		}
	}
}
