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
	type stateNameEntry struct {
		state uint16
		name  string
		ok    bool
		valid bool
	}
	var cache [128]stateNameEntry
	for sectionIndex, section := range chunk.sections {
		if section == nil || section.storage.allAir() {
			continue
		}
		baseY := WorldMinY + sectionIndex*SectionSize
		if baseY+SectionSize <= minY || baseY >= maxY {
			continue
		}
		for index := 0; index < SectionVolume; index++ {
			state := section.storage.at(index)
			if state == AirBlock {
				continue
			}
			slot := &cache[state&127]
			var name string
			var ok bool
			if slot.valid && slot.state == state {
				name, ok = slot.name, slot.ok
			} else {
				name, ok = registry.BlockNameByState(state)
				*slot = stateNameEntry{state: state, name: name, ok: ok, valid: true}
			}
			if !ok {
				continue
			}
			x := chunkX*SectionSize + (index & (SectionSize - 1))
			z := chunkZ*SectionSize + ((index >> 4) & (SectionSize - 1))
			y := baseY + (index >> 8)
			snapshot.SetBlock(x, y, z, vanilla.SurfaceBlock{Name: name})
		}
	}
	return snapshot, true
}
