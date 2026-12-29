//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package world

import (
	"testing"

	"gmcs/internal/registry"
)

type flatHeightGenerator struct {
	surfaceY int
}

func (g flatHeightGenerator) SurfaceY(x, z int) int { return g.surfaceY }
func (g flatHeightGenerator) Dimension() Dimension  { return DimensionOverworld }

func (g flatHeightGenerator) GenerateChunk(cx, cz int) *Chunk {
	c := NewChunk(cx, cz)
	stone := registry.BlockStateIDs["minecraft:stone"]
	grass := registry.BlockStateIDs["minecraft:grass_block"]
	for x := 0; x < 16; x++ {
		for z := 0; z < 16; z++ {
			for y := 0; y < g.surfaceY; y++ {
				c.SetBlockState(x, y, z, stone)
			}
			c.SetBlockState(x, g.surfaceY, z, grass)
		}
	}
	return c
}

func TestBlendChunkSeamsSmoothTransition(t *testing.T) {
	oldChunk := flatHeightGenerator{surfaceY: 64}.GenerateChunk(0, 0)
	newChunk := flatHeightGenerator{surfaceY: 80}.GenerateChunk(1, 0)

	// west neighbor (cx=0, cz=0) touches newChunk (cx=1, cz=0) along lx=0
	modified := BlendChunkSeams(newChunk, seamBlendNeighbors{2: oldChunk})
	if modified == 0 {
		t.Fatal("expected seam columns to be modified")
	}
	// Verify monotonic smooth ramp from lx=0 (closest to 64) toward lx=4 (unchanged 80)
	var prevY int
	for lx := 0; lx <= seamBlendWidth; lx++ {
		y, ok := newChunk.TopSolidY(lx, 8)
		if !ok {
			t.Fatalf("missing solid top at lx=%d", lx)
		}
		if lx == 0 && (y <= 64 || y >= 72) {
			t.Fatalf("edge lx=0 height = %d, want smooth blend between 64 and 72", y)
		}
		if lx == seamBlendWidth && y != 80 {
			t.Fatalf("interior lx=%d height = %d, want unchanged 80", lx, y)
		}
		if lx > 0 && y < prevY {
			t.Fatalf("non-monotonic seam ramp at lx=%d: %d < %d", lx, y, prevY)
		}
		prevY = y
	}
}

func TestWorldSeamBlendingOnDiskNeighbor(t *testing.T) {
	dir := t.TempDir()
	// 1. 先用高度 64 生成并保存旧区块 (0,0)
	wOld, err := OpenDimension(dir, flatHeightGenerator{surfaceY: 64}, DimensionOverworld)
	if err != nil {
		t.Fatalf("OpenDimension old: %v", err)
	}
	cOld, err := wOld.Chunk(0, 0)
	if err != nil {
		t.Fatalf("load old chunk: %v", err)
	}
	wOld.SetBlock(0, 64, 0, cOld.GetBlockState(0, 64, 0))
	wOld.Close()

	// 2. 切换新地形生成器（高度 80）并开启接缝混合
	wNew, err := OpenDimension(dir, flatHeightGenerator{surfaceY: 80}, DimensionOverworld)
	if err != nil {
		t.Fatalf("OpenDimension new: %v", err)
	}
	defer wNew.Close()
	wNew.SetSeamBlending(true)

	// (0,0) 应从磁盘加载保留旧高度 64；新生成的 (1,0) 边缘应向 64 平滑过渡
	c0, err := wNew.Chunk(0, 0)
	if err != nil {
		t.Fatalf("load existing chunk (0,0): %v", err)
	}
	if y0, ok := c0.TopSolidY(15, 8); !ok || y0 != 64 {
		t.Fatalf("existing chunk (0,0) height = (%d, %v), want (64, true)", y0, ok)
	}

	c1, err := wNew.Chunk(1, 0)
	if err != nil {
		t.Fatalf("generate blended chunk (1,0): %v", err)
	}
	edgeY, ok := c1.TopSolidY(0, 8)
	if !ok || edgeY >= 74 || edgeY <= 64 {
		t.Fatalf("blended chunk (1,0) edge height = (%d, %v), want smooth transition in (64, 74)", edgeY, ok)
	}
	farY, ok := c1.TopSolidY(8, 8)
	if !ok || farY != 80 {
		t.Fatalf("blended chunk (1,0) interior height = (%d, %v), want (80, true)", farY, ok)
	}
}
