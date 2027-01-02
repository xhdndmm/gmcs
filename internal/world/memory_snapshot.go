//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package world

import (
	"fmt"
	"sync"
)

// WorldMemorySnapshot 保存一个维度所有已加载区块的内存级快照（零磁盘 I/O）。
// 回滚时仅对 revision 发生变化的区块执行复制恢复，未修改区块 O(1) 跳过。
type WorldMemorySnapshot struct {
	Dimension Dimension
	Chunks    map[ChunkPos]*chunkSnapshot
}

type chunkSnapshot struct {
	pos           ChunkPos
	dim           Dimension
	revision      uint64
	sections      [SectionCount]*section
	biomes        [16]uint16
	blockEntities map[int]BlockEntity
}

func cloneSectionInto(dst, src *section) *section {
	if src == nil {
		return nil
	}
	if dst == nil {
		dst = &section{}
	}
	dst.nonAir = src.nonAir
	dst.storage.uniform = src.storage.uniform
	dst.storage.bits = src.storage.bits
	if len(src.storage.palette) > 0 {
		if cap(dst.storage.palette) >= len(src.storage.palette) {
			dst.storage.palette = dst.storage.palette[:len(src.storage.palette)]
		} else {
			dst.storage.palette = make([]uint16, len(src.storage.palette))
		}
		copy(dst.storage.palette, src.storage.palette)
	} else {
		dst.storage.palette = nil
	}
	if len(src.storage.data) > 0 {
		if cap(dst.storage.data) >= len(src.storage.data) {
			dst.storage.data = dst.storage.data[:len(src.storage.data)]
		} else {
			dst.storage.data = make([]uint64, len(src.storage.data))
		}
		copy(dst.storage.data, src.storage.data)
	} else {
		dst.storage.data = nil
	}
	return dst
}

func cloneSection(src *section) *section {
	return cloneSectionInto(nil, src)
}

func cloneBlockEntity(v BlockEntity) BlockEntity {
	if len(v.Items) > 0 {
		items := make([]ContainerItem, len(v.Items))
		copy(items, v.Items)
		for i := range items {
			it := &items[i]
			if len(it.Enchantments) > 0 {
				ench := make([]EnchantedItem, len(it.Enchantments))
				copy(ench, it.Enchantments)
				it.Enchantments = ench
			}
			if len(it.Components) > 0 {
				comps := make([]StoredComponent, len(it.Components))
				copy(comps, it.Components)
				for j := range comps {
					if len(comps[j].Data) > 0 {
						data := make([]byte, len(comps[j].Data))
						copy(data, comps[j].Data)
						comps[j].Data = data
					}
				}
				it.Components = comps
			}
		}
		v.Items = items
	}
	if len(v.Bees) > 0 {
		bees := make([]BeeEntry, len(v.Bees))
		copy(bees, v.Bees)
		v.Bees = bees
	}
	if len(v.TrialSpawnerMobIDs) > 0 {
		mobs := make([]int32, len(v.TrialSpawnerMobIDs))
		copy(mobs, v.TrialSpawnerMobIDs)
		v.TrialSpawnerMobIDs = mobs
	}
	if len(v.VaultRewarded) > 0 {
		rewarded := make([][16]byte, len(v.VaultRewarded))
		copy(rewarded, v.VaultRewarded)
		v.VaultRewarded = rewarded
	}
	if len(v.ProfileProperties) > 0 {
		props := make([]BlockEntityProfileProperty, len(v.ProfileProperties))
		copy(props, v.ProfileProperties)
		v.ProfileProperties = props
	}
	return v
}

func cloneBlockEntitiesInto(dst, src map[int]BlockEntity) map[int]BlockEntity {
	if len(src) == 0 {
		return nil
	}
	if dst == nil {
		dst = make(map[int]BlockEntity, len(src))
	} else {
		clear(dst)
	}
	for k, v := range src {
		dst[k] = cloneBlockEntity(v)
	}
	return dst
}

func cloneBlockEntities(src map[int]BlockEntity) map[int]BlockEntity {
	return cloneBlockEntitiesInto(nil, src)
}

func snapshotChunk(c *Chunk) *chunkSnapshot {
	if c == nil {
		return nil
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	snap := &chunkSnapshot{
		pos:           ChunkPos{X: c.X, Z: c.Z},
		dim:           c.dim,
		revision:      c.revision,
		biomes:        c.biomes,
		blockEntities: cloneBlockEntities(c.blockEntities),
	}
	for i := 0; i < SectionCount; i++ {
		if c.sections[i] != nil {
			snap.sections[i] = cloneSection(c.sections[i])
		}
	}
	return snap
}

func restoreChunkFromSnapshot(c *Chunk, snap *chunkSnapshot) bool {
	if c == nil || snap == nil {
		return false
	}
	c.mu.RLock()
	unchanged := c.revision == snap.revision
	c.mu.RUnlock()
	if unchanged {
		return false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.revision == snap.revision {
		return false
	}
	for i := 0; i < SectionCount; i++ {
		c.sections[i] = cloneSectionInto(c.sections[i], snap.sections[i])
	}
	c.biomes = snap.biomes
	c.blockEntities = cloneBlockEntitiesInto(c.blockEntities, snap.blockEntities)
	c.blockEntityCount.Store(int32(len(c.blockEntities)))
	c.heights = nil
	c.revision = snap.revision
	c.lightMu.Lock()
	c.light = nil
	c.lightOnce = sync.Once{}
	c.lightMu.Unlock()
	return true
}

// CaptureMemorySnapshot 捕获当前世界所有已加载区块的紧凑内存快照（不触碰磁盘）。
func (w *World) CaptureMemorySnapshot() *WorldMemorySnapshot {
	if w == nil {
		return nil
	}
	w.mu.RLock()
	snap := &WorldMemorySnapshot{
		Dimension: w.dimension,
		Chunks:    make(map[ChunkPos]*chunkSnapshot, len(w.chunks)),
	}
	for pos, c := range w.chunks {
		if c != nil {
			snap.Chunks[pos] = snapshotChunk(c)
		}
	}
	w.mu.RUnlock()
	return snap
}

// RestoreMemorySnapshot 将世界快速回滚到指定内存快照：
// 仅重建 revision 发生变化的区块与缺失区块，未改动的区块 O(1) 原地复用。
// 返回实际恢复的区块数量。
func (w *World) RestoreMemorySnapshot(snap *WorldMemorySnapshot) (int, error) {
	if w == nil {
		return 0, fmt.Errorf("世界实例不能为空")
	}
	if snap == nil {
		return 0, fmt.Errorf("内存快照不能为空")
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if snap.Dimension != w.dimension {
		return 0, fmt.Errorf("内存快照维度 %v 与当前世界维度 %v 不匹配", snap.Dimension, w.dimension)
	}

	restored := 0
	hasDirty := len(w.dirty) > 0
	// 移除快照之后新加载的区块，保持加载集合一致
	for pos := range w.chunks {
		if cs, ok := snap.Chunks[pos]; !ok || cs == nil {
			delete(w.chunks, pos)
			if hasDirty {
				delete(w.dirty, pos)
			}
			restored++
		}
	}
	// 恢复已修改或缺失的快照区块
	for pos, cs := range snap.Chunks {
		if cs == nil {
			continue
		}
		existing := w.chunks[pos]
		if existing != nil {
			if restoreChunkFromSnapshot(existing, cs) {
				if hasDirty {
					delete(w.dirty, pos)
				}
				restored++
			}
			continue
		}
		c := NewChunkDim(pos.X, pos.Z, cs.dim)
		c.revision = cs.revision + 1 // 强制写入
		restoreChunkFromSnapshot(c, cs)
		w.chunks[pos] = c
		if hasDirty {
			delete(w.dirty, pos)
		}
		restored++
	}
	return restored, nil
}

// LoadedChunkPositions 返回当前内存中所有已加载区块的坐标列表（用于可观测性与热力图）。
func (w *World) LoadedChunkPositions() []ChunkPos {
	if w == nil {
		return nil
	}
	w.mu.RLock()
	out := make([]ChunkPos, 0, len(w.chunks))
	for pos := range w.chunks {
		out = append(out, pos)
	}
	w.mu.RUnlock()
	return out
}
