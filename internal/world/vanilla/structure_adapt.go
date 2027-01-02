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
		if block.State < 0 || block.State >= paletteLen {
			continue
		}
		if palette[block.State].IsAir() {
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
	for lz := 0; lz < 16; lz++ {
		z := cMinZ + lz
		row := lz * 16
		for lx := 0; lx < 16; lx++ {
			idx := row + lx
			if !seen[idx] {
				continue
			}
			x := cMinX + lx
			ground := chunk.HeightAt(x, z)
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
				for y := startY; y <= endY; y++ {
					current := chunk.BlockAt(x, y, z)
					if current.IsAir() || current.Name == "minecraft:water" {
						chunk.SetBlock(x, y, z, adaptStoneState)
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
				for y := startY; y <= endY; y++ {
					if chunk.BlockAt(x, y, z).IsAir() {
						chunk.SetBlock(x, y, z, adaptStoneState)
					}
				}
			}
		}
	}
}
