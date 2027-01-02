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
// GeneratedChunk 与 baseChunk 均直接保存全局驻留后的 uint16 方块状态编号
// （192 KiB/区块，零 GC 指针），快照与展开只需一次整块 copy，无需逐方块哈希建表。
type baseChunk struct {
	chunkX, chunkZ int
	minX, minZ     int
	minY, height   int

	blocks        []uint16
	heights       [256]int
	baseHeights   [256]int
	ocean         [256]int
	terrainFluids []uint32
	// plain 表示快照只含基础地形（密度/含水层/表面/雕刻器），没有叠加
	// Beardifier。只有 plain 快照与同位置的冷生成结果逐方块一致；
	// 叠加过 Beardifier 的地形只对生成它的区块有效，不能复用。
	plain bool
}

// trimmedBlockLen 返回去除顶部连续空气层后的有效方块长度（按 256 格一层对齐）。
// 主世界通常高于 Y≈120 均为空气（占 384 高度的 55%–65%），末地空区块可裁剪至 0。
func trimmedBlockLen(blocks []uint16) int {
	last := len(blocks) - 1
	for last >= 7 {
		w := blocks[last-7 : last+1]
		if w[0]|w[1]|w[2]|w[3]|w[4]|w[5]|w[6]|w[7] != blockIDAir {
			break
		}
		last -= 8
	}
	for last >= 0 && blocks[last] == blockIDAir {
		last--
	}
	if last < 0 {
		return 0
	}
	return ((last >> 8) + 1) << 8
}

func newBaseChunk(c *GeneratedChunk) *baseChunk {
	if c == nil {
		return nil
	}
	var blocks []uint16
	if n := trimmedBlockLen(c.blocks); n > 0 {
		blocks = make([]uint16, n)
		copy(blocks, c.blocks[:n])
	}
	return &baseChunk{
		chunkX: c.ChunkX, chunkZ: c.ChunkZ,
		minX: c.MinX, minZ: c.MinZ, minY: c.MinY, height: c.Height,
		heights: c.heights, baseHeights: c.baseHeights, ocean: c.oceanHeights,
		blocks:        blocks,
		terrainFluids: c.terrainFluids,
		plain:         !c.bearded,
	}
}

// compactBlockKey 为 SurfaceBlock 生成精确的调色板键：无属性方块直接返回方块名，
// 带属性方块按属性名排序拼接。只在 baseChunk 调色板哈希碰撞时使用，正常路径
// 不分配字符串。
func compactBlockKey(block SurfaceBlock) string {
	n := len(block.Properties)
	if n == 0 {
		return block.Name
	}
	if n == 1 {
		for key, val := range block.Properties {
			return block.Name + "[" + key + "=" + val + "]"
		}
	}
	var stackKeys [4]string
	var keys []string
	if n <= len(stackKeys) {
		keys = stackKeys[:0]
	} else {
		keys = make([]string, 0, n)
	}
	for key := range block.Properties {
		keys = append(keys, key)
	}
	if len(keys) <= 16 {
		for i := 1; i < len(keys); i++ {
			k := keys[i]
			j := i - 1
			for j >= 0 && keys[j] > k {
				keys[j+1] = keys[j]
				j--
			}
			keys[j+1] = k
		}
	} else {
		sort.Strings(keys)
	}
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
	total := b.height * 16 * 16
	blocks := acquireGeneratedBlocksRaw(total)
	n := len(b.blocks)
	if n > total {
		n = total
	}
	copy(blocks[:n], b.blocks[:n])
	if n < total {
		clear(blocks[n:total])
	}
	return &GeneratedChunk{
		ChunkX: b.chunkX, ChunkZ: b.chunkZ,
		MinX: b.minX, MinZ: b.minZ, MinY: b.minY, Height: b.height,
		heights: b.heights, baseHeights: b.baseHeights, oceanHeights: b.ocean,
		blocks:        blocks,
		terrainFluids: b.terrainFluids,
		bearded:       !b.plain,
	}
}

// restoreBaseInto 把快照内容写回已有 GeneratedChunk，用于区域地物在重放
// 写入前清除 ensureFeatureResult 应用在中心区块上的地物结果。
func (b *baseChunk) restoreBaseInto(c *GeneratedChunk) {
	if b == nil || c == nil || b.height != c.Height || len(c.blocks) != b.height*16*16 {
		return
	}
	n := len(b.blocks)
	copy(c.blocks[:n], b.blocks)
	if n < len(c.blocks) {
		clear(c.blocks[n:])
	}
	c.heights = b.heights
	c.baseHeights = b.baseHeights
	c.oceanHeights = b.ocean
	c.terrainFluids = b.terrainFluids
	c.blockEntities = nil
	c.entities = nil
	c.featuresApplied = false
	c.bearded = !b.plain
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
	if uint(index) >= uint(len(b.blocks)) {
		return SurfaceBlock{Name: "minecraft:air"}
	}
	return SurfaceBlockByID(b.blocks[index])
}

func (b *baseChunk) BlockIDAt(x, y, z int) uint16 {
	if !b.InRange(x, y, z) {
		return blockIDAir
	}
	index := ((y-b.minY)*16+(z-b.minZ))*16 + (x - b.minX)
	if uint(index) >= uint(len(b.blocks)) {
		return blockIDAir
	}
	return b.blocks[index]
}

func (b *baseChunk) OceanFloorHeights() *[256]int {
	if b == nil {
		return nil
	}
	return &b.ocean
}

func (b *baseChunk) SurfaceHeights() *[256]int {
	if b == nil {
		return nil
	}
	return &b.heights
}

func (b *baseChunk) SurfaceHeight(x, z int) int {
	if b == nil {
		return 0
	}
	if x < b.minX || x >= b.minX+16 || z < b.minZ || z >= b.minZ+16 {
		return b.minY - 1
	}
	return b.heights[(z-b.minZ)*16+(x-b.minX)]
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
