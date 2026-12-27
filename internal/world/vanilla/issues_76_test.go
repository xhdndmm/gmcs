//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"encoding/json"
	"testing"
)

func TestIssue76HugeMushroomCrossesChunkBoundary(t *testing.T) {
	router := mustRouter(t, 1)
	raw := json.RawMessage(`{"cap_provider":{"state":{"Name":"minecraft:brown_mushroom_block"},"type":"minecraft:simple_state_provider"},` +
		`"stem_provider":{"state":{"Name":"minecraft:mushroom_stem"},"type":"minecraft:simple_state_provider"},` +
		`"foliage_radius":3}`)
	chunk := NewGeneratedChunk(0, 0, router.setting.MinY, router.setting.Height)
	// 树干列：地面 + 4 格空气，树干放在 x=15（区块边界前一列）。
	chunk.SetBlock(15, 63, 8, SurfaceBlock{Name: "minecraft:grass_block"})
	for y := 64; y < 70; y++ {
		chunk.SetBlock(15, y, 8, SurfaceBlock{Name: "minecraft:air"})
	}
	world := router.newFeatureWorld(chunk)
	router.placeHugeMushroom(chunk, world, newLegacyRandom(3), "minecraft:huge_brown_mushroom", raw, 15, 64, 8)
	found := false
	for y := 63; y < 72 && !found; y++ {
		if world.BlockAt(16, y, 8).Name == "minecraft:brown_mushroom_block" ||
			world.BlockAt(17, y, 8).Name == "minecraft:brown_mushroom_block" {
			found = true
		}
	}
	if !found {
		t.Fatal("巨型蘑菇帽没有写入 x>=16 的相邻区块（被区块边界裁掉）")
	}
}
