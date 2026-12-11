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
	paletteIndex := make(map[string]uint16, 16)
	for i, block := range c.blocks {
		key := compactBlockKey(block)
		id, ok := paletteIndex[key]
		if !ok {
			id = uint16(len(snapshot.palette))
			paletteIndex[key] = id
			snapshot.palette = append(snapshot.palette, block)
		}
		snapshot.blocks[i] = id
	}
	return snapshot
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

// compactBlockKey 为 SurfaceBlock 生成稳定调色板键；无属性的方块走快速路径，
// 只有带属性的方块才排序拼接属性，避免每个方块都分配复合字符串。
func compactBlockKey(block SurfaceBlock) string {
	if len(block.Properties) == 0 {
		return block.Name
	}
	keys := make([]string, 0, len(block.Properties))
	for key := range block.Properties {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	var b strings.Builder
	b.Grow(len(block.Name) + len(keys)*8)
	b.WriteString(block.Name)
	b.WriteByte('[')
	for i, key := range keys {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(key)
		b.WriteByte('=')
		b.WriteString(block.Properties[key])
	}
	b.WriteByte(']')
	return b.String()
}
