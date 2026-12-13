//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"sort"
	"strings"
)

// baseChunk 是基础地形缓存使用的紧凑快照。
//
// 基础地形缓存是冷加载的最大的常驻内存项之一。GeneratedChunk 直接保存
// 16×384×16 个 SurfaceBlock（每个含 string + map），128 块缓存会占用数百 MiB。
// 这里把方块压缩成“调色板 + uint16 下标”，地形查询仍保持 O(1)，但缓存
// 体积约降至原来的 1/10。需要被地物修改的区块再 materialize 成完整对象。
type baseChunk struct {
	chunkX, chunkZ int
	minX, minZ     int
	minY, height   int

	palette []SurfaceBlock
	blocks  []uint16
	heights [256]int
	ocean   [256]int
	// plain 表示快照只含基础地形（密度/含水层/表面/雕刻器），没有叠加
	// Beardifier。只有 plain 快照与同位置的冷生成结果逐方块一致；
	// 叠加过 Beardifier 的地形只对生成它的区块有效，不能复用。
	plain bool
}

func newBaseChunk(c *GeneratedChunk) *baseChunk {
	if c == nil {
		return nil
	}
	snapshot := &baseChunk{
		chunkX: c.ChunkX, chunkZ: c.ChunkZ,
		minX: c.MinX, minZ: c.MinZ, minY: c.MinY, height: c.Height,
		heights: c.heights, ocean: c.oceanHeights,
		blocks: make([]uint16, len(c.blocks)),
		plain:  !c.bearded,
	}
	// 调色板键使用 64 位哈希而不是拼接字符串：每个区块有 98,304 个方块，
	// 旧的 compactBlockKey 会为每个带属性的方块分配排序切片与字符串
	// （300 人压测中 alloc_space 占 14%）。哈希命中时用 Equal 复核；
	// 一旦出现哈希碰撞（不同方块状态映射到同一哈希），该哈希的后续查找
	// 退回到精确字符串键，避免碰撞状态下反复追加调色板项导致 uint16 溢出。
	paletteIndex := make(map[uint64]uint16, 16)
	var collisionIndex map[string]uint16
	for i, block := range c.blocks {
		key := blockPaletteHash(block)
		id, ok := paletteIndex[key]
		if ok && !snapshot.palette[id].Equal(block) {
			// 哈希碰撞：用精确键在碰撞表里查（只在碰撞时分配/拼接字符串）。
			if collisionIndex == nil {
				collisionIndex = make(map[string]uint16)
			}
			exact := compactBlockKey(block)
			if existing, hit := collisionIndex[exact]; hit {
				id, ok = existing, true
			} else {
				ok = false
			}
			if !ok {
				if len(snapshot.palette) >= 1<<16 {
					// 调色板占满 uint16：保持正确性优先，直接返回不带调色板的
					// 展开结果由调用方处理是不可能的（baseChunk 用 uint16 索引），
					// 这里 panic 而不是静默写出错误方块。
					panic("vanilla: base chunk palette overflow")
				}
				id = uint16(len(snapshot.palette))
				collisionIndex[exact] = id
				snapshot.palette = append(snapshot.palette, block)
			}
			snapshot.blocks[i] = id
			continue
		}
		if !ok {
			if len(snapshot.palette) >= 1<<16 {
				panic("vanilla: base chunk palette overflow")
			}
			id = uint16(len(snapshot.palette))
			paletteIndex[key] = id
			snapshot.palette = append(snapshot.palette, block)
		}
		snapshot.blocks[i] = id
	}
	return snapshot
}

// compactBlockKey 为 SurfaceBlock 生成精确的调色板键：无属性方块直接返回方块名，
// 带属性方块按属性名排序拼接。只在 baseChunk 调色板哈希碰撞时使用，正常路径
// 不分配字符串。
func compactBlockKey(block SurfaceBlock) string {
	if len(block.Properties) == 0 {
		return block.Name
	}
	keys := make([]string, 0, len(block.Properties))
	for key := range block.Properties {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	var builder strings.Builder
	builder.Grow(len(block.Name) + len(keys)*8)
	builder.WriteString(block.Name)
	builder.WriteByte('[')
	for i, key := range keys {
		if i > 0 {
			builder.WriteByte(',')
		}
		builder.WriteString(key)
		builder.WriteByte('=')
		builder.WriteString(block.Properties[key])
	}
	builder.WriteByte(']')
	return builder.String()
}

// materialize 展开成可修改的 GeneratedChunk；只用于即将执行地物的中心区块。
func (b *baseChunk) materialize() *GeneratedChunk {
	if b == nil {
		return nil
	}
	chunk := &GeneratedChunk{
		ChunkX: b.chunkX, ChunkZ: b.chunkZ,
		MinX: b.minX, MinZ: b.minZ, MinY: b.minY, Height: b.height,
		heights: b.heights, oceanHeights: b.ocean,
		blocks: acquireGeneratedBlocks(len(b.blocks)),
	}
	for i, id := range b.blocks {
		chunk.blocks[i] = b.palette[id]
	}
	return chunk
}

func (b *baseChunk) InRange(x, y, z int) bool {
	return b != nil && x >= b.minX && x < b.minX+16 && z >= b.minZ && z < b.minZ+16 &&
		y >= b.minY && y < b.minY+b.height
}

func (b *baseChunk) BlockAt(x, y, z int) SurfaceBlock {
	if !b.InRange(x, y, z) {
		return SurfaceBlock{Name: "minecraft:air"}
	}
	index := ((y-b.minY)*16+(z-b.minZ))*16 + (x - b.minX)
	return b.palette[b.blocks[index]]
}

func (b *baseChunk) OceanFloorHeights() *[256]int {
	if b == nil {
		return nil
	}
	return &b.ocean
}

func (b *baseChunk) OceanFloorHeight(x, z int) int {
	if b == nil {
		return 0
	}
	if x < b.minX || x >= b.minX+16 || z < b.minZ || z >= b.minZ+16 {
		return b.minY - 1
	}
	return b.ocean[(z-b.minZ)*16+(x-b.minX)]
}

// blockPaletteHash 返回方块状态的 64 位调色板哈希（FNV-1a 混合名字与属性）。
//
// 属性部分与 map 迭代顺序无关：每个属性的哈希相乘后 XOR 累积，因此同一
// 方块状态在任意 map 顺序下得到同一哈希。哈希只用于调色板快速查找，
// 命中后仍需 SurfaceBlock.Equal 复核，碰撞不会产生错误结果。
func blockPaletteHash(block SurfaceBlock) uint64 {
	const (
		fnvOffset = uint64(1469598103934665603)
		fnvPrime  = uint64(1099511628211)
	)
	h := fnvOffset
	for i := 0; i < len(block.Name); i++ {
		h ^= uint64(block.Name[i])
		h *= fnvPrime
	}
	if len(block.Properties) == 0 {
		return h
	}
	var props uint64
	for key, value := range block.Properties {
		ph := fnvOffset
		for i := 0; i < len(key); i++ {
			ph ^= uint64(key[i])
			ph *= fnvPrime
		}
		ph ^= 0x3d // '='
		ph *= fnvPrime
		for i := 0; i < len(value); i++ {
			ph ^= uint64(value[i])
			ph *= fnvPrime
		}
		props ^= ph*fnvPrime + 0x9e3779b97f4a7c15
	}
	return h ^ props
}
