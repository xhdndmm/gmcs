//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package world

import (
	"gmcs/internal/registry"
	"gmcs/internal/world/vanilla"
)

// VanillaChunkSnapshot 返回已加载区块的原版生成视图快照，供 /place 命令的
// 地物/结构放置读取地形。快照只保留方块名（不保留属性），并且不触发区块
// 加载或生成；区块不在内存时返回 false。调用方用完后应调用 Release 归还
// 方块数组。
func (w *World) VanillaChunkSnapshot(chunkX, chunkZ int) (*vanilla.GeneratedChunk, bool) {
	if w == nil {
		return nil, false
	}
	w.mu.RLock()
	chunk := w.chunks[ChunkPos{X: chunkX, Z: chunkZ}]
	w.mu.RUnlock()
	if chunk == nil {
		return nil, false
	}
	chunk.mu.RLock()
	defer chunk.mu.RUnlock()
	dim := chunk.dim
	snapshot := vanilla.NewGeneratedChunk(chunkX, chunkZ, dim.MinY(), dim.Height())
	minY, maxY := dim.MinY(), dim.MinY()+dim.Height()
	type r2002StateNameEntry struct {
		state uint16
		block vanilla.SurfaceBlock
		ok    bool
		valid bool
	}
	var cache [256]r2002StateNameEntry
	lookupBlock := func(state uint16) (vanilla.SurfaceBlock, bool) {
		slot := &cache[state&255]
		if slot.valid && slot.state == state {
			return slot.block, slot.ok
		}
		name, ok := registry.BlockNameByState(state)
		var block vanilla.SurfaceBlock
		if ok {
			block = vanilla.SurfaceBlock{Name: name}
		}
		*slot = r2002StateNameEntry{state: state, block: block, ok: ok, valid: true}
		return block, ok
	}
	baseX := chunkX * SectionSize
	baseZ := chunkZ * SectionSize
	for sectionIndex, section := range chunk.sections {
		if section == nil || section.storage.allAir() {
			continue
		}
		baseY := WorldMinY + sectionIndex*SectionSize
		if baseY+SectionSize <= minY || baseY >= maxY {
			continue
		}
		st := &section.storage
		if st.bits == 0 {
			state := st.uniform
			if state == AirBlock {
				continue
			}
			block, ok := lookupBlock(state)
			if !ok {
				continue
			}
			for dy := 0; dy < SectionSize; dy++ {
				y := baseY + dy
				for dz := 0; dz < SectionSize; dz++ {
					z := baseZ + dz
					for dx := 0; dx < SectionSize; dx++ {
						snapshot.SetBlock(baseX+dx, y, z, block)
					}
				}
			}
			continue
		}
		if st.validLayout() && st.bits <= 8 {
			var paletteBlocks [256]vanilla.SurfaceBlock
			var paletteValid [256]bool
			var paletteAir [256]bool
			for pi, state := range st.palette {
				if state == AirBlock {
					paletteAir[pi] = true
					continue
				}
				block, ok := lookupBlock(state)
				if ok {
					paletteBlocks[pi] = block
					paletteValid[pi] = true
				}
			}
			bits := uint(st.bits)
			mask := (uint64(1) << bits) - 1
			paletteLen := len(st.palette)
			data := st.data
			perWord := 64 / bits
			index := 0
			for _, word := range data {
				w := word
				for slot := uint(0); slot < perWord && index < SectionVolume; slot++ {
					raw := int(w & mask)
					w >>= bits
					if raw < paletteLen && !paletteAir[raw] && paletteValid[raw] {
						x := baseX + (index & (SectionSize - 1))
						z := baseZ + ((index >> 4) & (SectionSize - 1))
						y := baseY + (index >> 8)
						snapshot.SetBlock(x, y, z, paletteBlocks[raw])
					}
					index++
				}
			}
			continue
		}
		for index := 0; index < SectionVolume; index++ {
			state := st.at(index)
			if state == AirBlock {
				continue
			}
			block, ok := lookupBlock(state)
			if !ok {
				continue
			}
			x := baseX + (index & (SectionSize - 1))
			z := baseZ + ((index >> 4) & (SectionSize - 1))
			y := baseY + (index >> 8)
			snapshot.SetBlock(x, y, z, block)
		}
	}
	return snapshot, true
}
