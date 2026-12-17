//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import "testing"

// TestDimensionChunkHeightSeparatesNoiseAndDimensionHeight 验证下界/末地
// 区块按 dimension_type.height=256 建块，而密度地形仍只覆盖
// noise_settings.height=128。末地城等结构需要写到 y>=128，不能按噪声
// 高度建块后把越界写入静默丢掉。
func TestDimensionChunkHeightSeparatesNoiseAndDimensionHeight(t *testing.T) {
	data, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		setting string
		chunk   int
		noise   int
	}{
		{"minecraft:overworld", 384, 384},
		{"minecraft:nether", 256, 128},
		{"minecraft:end", 256, 128},
	}
	for _, tc := range cases {
		router, err := NewRouter(data, tc.setting, 4321)
		if err != nil {
			t.Fatalf("%s NewRouter: %v", tc.setting, err)
		}
		if router.chunkHeight != tc.chunk {
			t.Fatalf("%s chunkHeight = %d, want %d", tc.setting, router.chunkHeight, tc.chunk)
		}
		if router.setting.Height != tc.noise {
			t.Fatalf("%s noise height = %d, want %d", tc.setting, router.setting.Height, tc.noise)
		}
		chunk, _, err := router.generateBaseChunk(0, 0)
		if err != nil {
			t.Fatalf("%s generateBaseChunk: %v", tc.setting, err)
		}
		if chunk.Height != tc.chunk {
			t.Fatalf("%s chunk height = %d, want %d", tc.setting, chunk.Height, tc.chunk)
		}
		// 密度/表面/雕刻不能越过 noise_settings.height。
		limit := router.setting.MinY + router.setting.Height
		for y := limit; y < chunk.MinY+chunk.Height; y++ {
			for z := 0; z < 16; z++ {
				for x := 0; x < 16; x++ {
					if block := chunk.BlockAt(chunk.MinX+x, y, chunk.MinZ+z); !block.IsAir() {
						t.Fatalf("%s 在噪声范围外 y=%d 生成了 %s", tc.setting, y, block.Name)
					}
				}
			}
		}
		if tc.chunk <= tc.noise {
			continue
		}
		// 结构/地物仍可以写入维度高度内、但噪声范围外的坐标。
		targetY := limit + 10
		if !chunk.InRange(chunk.MinX+8, targetY, chunk.MinZ+8) {
			t.Fatalf("%s 目标 y=%d 不在区块范围内", tc.setting, targetY)
		}
		chunk.SetBlock(chunk.MinX+8, targetY, chunk.MinZ+8, SurfaceBlock{Name: "minecraft:end_stone"})
		if got := chunk.BlockAt(chunk.MinX+8, targetY, chunk.MinZ+8).Name; got != "minecraft:end_stone" {
			t.Fatalf("%s 在 y=%d 写入失败：%s", tc.setting, targetY, got)
		}
	}
}
