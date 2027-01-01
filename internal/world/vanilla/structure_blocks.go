//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

// placeStructureBlocks 写入 template=nil 片段（专用生成器、门洞覆盖层或
// 已物化的模板片段）的绝对坐标方块。
func placeStructureBlocks(chunk *GeneratedChunk, piece structurePiece) {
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
