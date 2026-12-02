//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package world

import "testing"

// spawnTestGenerator 生成地表 y=64（海平面 63 上方一格）的平坦世界。
type spawnTestGenerator struct{}

func (spawnTestGenerator) Dimension() Dimension  { return DimensionOverworld }
func (spawnTestGenerator) SurfaceY(int, int) int { return 64 }
func (spawnTestGenerator) GenerateChunk(x, z int) *Chunk {
	chunk := NewChunkDim(x, z, DimensionOverworld)
	for localX := 0; localX < SectionSize; localX++ {
		for localZ := 0; localZ < SectionSize; localZ++ {
			chunk.SetBlockState(localX, WorldMinY, localZ, BedrockBlock)
			for y := WorldMinY + 1; y < 64; y++ {
				chunk.SetBlockState(localX, y, localZ, StoneBlock)
			}
			chunk.SetBlockState(localX, 64, localZ, GrassBlock)
		}
	}
	return chunk
}

// TestFindSpawnSurfaceJustAboveSeaLevel 验证地表 y=64（海平面 +1）不会被
// spawnHint 误判为海洋；否则所有服务端测试都会回退到原点并打印 WARN。
func TestFindSpawnSurfaceJustAboveSeaLevel(t *testing.T) {
	w, err := Open(t.TempDir(), spawnTestGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	x, y, z, ok := w.FindSpawn(0)
	if !ok {
		t.Fatal("地表 y=64 应能找到出生点")
	}
	if x != 0.5 || z != 0.5 || y != 65 {
		t.Fatalf("出生点 = (%.1f, %.1f, %.1f), want (0.5, 65, 0.5)", x, y, z)
	}
}
