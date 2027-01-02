//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

// placeStructureBlocks 写入 template=nil 片段（专用生成器、门洞覆盖层或
// 已物化的模板片段）的绝对坐标方块。
func placeStructureBlocks(chunk *GeneratedChunk, piece structurePiece) {
	noCapture := chunk.capture == nil && chunk.captureCompact == nil
	if noCapture {
		minX, maxX := chunk.MinX, chunk.MinX+16
		minZ, maxZ := chunk.MinZ, chunk.MinZ+16
		minY, maxY := chunk.MinY, chunk.MinY+chunk.Height
		if piece.materialized {
			for i := range piece.blocks {
				block := &piece.blocks[i]
				x, y, z := block.pos[0], block.pos[1], block.pos[2]
				if x < minX || x >= maxX || z < minZ || z >= maxZ || y < minY || y >= maxY {
					continue
				}
				idx := ((y - minY) << 8) | ((z - minZ) << 4) | (x - minX)
				id := internBlock(block.state)
				if id == blockIDAir && !blockEntryByID(chunk.blocks[idx]).isAir {
					continue
				}
				chunk.setBlockIDInRange(x, y, z, id)
				if block.entity != nil {
					chunk.SetBlockEntity(x, y, z, *block.entity)
				}
			}
			return
		}
		for i := range piece.blocks {
			block := &piece.blocks[i]
			x, y, z := block.pos[0], block.pos[1], block.pos[2]
			if x < minX || x >= maxX || z < minZ || z >= maxZ || y < minY || y >= maxY {
				continue
			}
			id := internBlock(block.state)
			chunk.setBlockIDInRange(x, y, z, id)
			if block.entity != nil {
				chunk.SetBlockEntity(x, y, z, *block.entity)
			}
		}
		return
	}
	if piece.materialized {
		// materialized 片段保存的是模板全量方块（含空气）；模板语义里空气
		// 只覆盖空气，不能像专用生成器的绝对方块那样清空水体/地形。
		for i := range piece.blocks {
			block := &piece.blocks[i]
			if block.state.IsAir() && !chunk.BlockAt(block.pos[0], block.pos[1], block.pos[2]).IsAir() {
				continue
			}
			chunk.SetBlock(block.pos[0], block.pos[1], block.pos[2], block.state)
			if block.entity != nil {
				chunk.SetBlockEntity(block.pos[0], block.pos[1], block.pos[2], *block.entity)
			}
		}
		return
	}
	for i := range piece.blocks {
		block := &piece.blocks[i]
		chunk.SetBlock(block.pos[0], block.pos[1], block.pos[2], block.state)
		if block.entity != nil {
			chunk.SetBlockEntity(block.pos[0], block.pos[1], block.pos[2], *block.entity)
		}
	}
}
