//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/world"
)

// 巨型蘑菇测试：
//   - 骨粉让红/棕色小蘑菇长成对应的巨型蘑菇（菌柄 + 圆形菌盖）；
//   - 下方不是 #minecraft:dirt / #minecraft:mushroom_grow_block 时不生长；
//   - 菌盖体积被占用时不生长：不生成方块、不消耗骨粉、小蘑菇保留。

// TestHugeMushroomBonemealGrows 验证骨粉把红/棕色小蘑菇催成巨型蘑菇。
func TestHugeMushroomBonemealGrows(t *testing.T) {
	cases := []struct {
		mushroom, soil string
	}{
		{mushroomBrownBlockName, "minecraft:dirt"},
		{mushroomRedBlockName, "minecraft:mycelium"},
	}
	for _, tc := range cases {
		t.Run(tc.mushroom, func(t *testing.T) {
			spec, ok := megaMushroomSpecFor(tc.mushroom)
			if !ok {
				t.Fatalf("缺少 %s 的巨型蘑菇模板", tc.mushroom)
			}
			instance, _, w, x, y, z := growthArena(t, "HugeMushroom", tc.soil, 4, 12)
			mushroomState := treeState(t, tc.mushroom)
			if !w.SetBlock(x, y, z, mushroomState) {
				t.Fatal("无法放置小蘑菇")
			}
			if !instance.applyBoneMeal(w, world.DimensionOverworld, [3]int{x, y, z}, mushroomState) {
				t.Fatal("骨粉未让蘑菇长成巨型蘑菇")
			}
			for _, block := range megaMushroomBlocks(spec) {
				bx, by, bz := x+block.dx, y+block.dy, z+block.dz
				if got := w.BlockAt(bx, by, bz); got != block.state {
					t.Fatalf("巨型蘑菇方块 (%d,%d,%d) = %d, want %d",
						block.dx, block.dy, block.dz, got, block.state)
				}
			}
			if got := w.BlockAt(x, y, z); got != spec.stem {
				t.Fatalf("小蘑菇位置 = %d, want 菌柄 %d", got, spec.stem)
			}
			// 菌盖最宽处半径 3：菌盖外一格仍是空气。
			if got := w.BlockAt(x+4, y+spec.stemHeight, z); got != world.AirBlock {
				t.Fatalf("菌盖外 (%d,%d,%d) = %d, want 空气", 4, spec.stemHeight, 0, got)
			}
		})
	}
}

// TestHugeMushroomBlockedSpaceNoGrowth 验证菌盖体积被占用时不生长：小蘑菇
// 保留、不写入菌柄/菌盖（applyBoneMeal 返回 false 即不消耗骨粉）。
func TestHugeMushroomBlockedSpaceNoGrowth(t *testing.T) {
	spec, ok := megaMushroomSpecFor(mushroomBrownBlockName)
	if !ok {
		t.Fatal("缺少棕色巨型蘑菇模板")
	}
	instance, _, w, x, y, z := growthArena(t, "HugeMushSpace", "minecraft:dirt", 4, 12)
	mushroomState := treeState(t, mushroomBrownBlockName)
	if !w.SetBlock(x, y, z, mushroomState) {
		t.Fatal("无法放置小蘑菇")
	}
	if !w.SetBlock(x+1, y+spec.stemHeight, z, world.StoneBlock) {
		t.Fatal("无法放置石头")
	}
	if instance.applyBoneMeal(w, world.DimensionOverworld, [3]int{x, y, z}, mushroomState) {
		t.Fatal("菌盖体积被占用时仍生长（骨粉被消耗）")
	}
	if got := w.BlockAt(x, y, z); got != mushroomState {
		t.Fatalf("小蘑菇 = %d, want %d", got, mushroomState)
	}
	if got := w.BlockAt(x, y+1, z); got != world.AirBlock {
		t.Fatalf("菌柄位置 = %d, want 空气", got)
	}
	if got := w.BlockAt(x+1, y+spec.stemHeight, z); got != world.StoneBlock {
		t.Fatalf("遮挡方块 = %d, want %d", got, world.StoneBlock)
	}
}

// TestHugeMushroomGrowsOnMushroomGrowBlock 验证 #minecraft:mushroom_grow_block
// 标签（绯红菌岩不在 #minecraft:dirt 内）也能让蘑菇长成巨型蘑菇：覆盖
// megaMushroomSoil 的第二个标签分支。
func TestHugeMushroomGrowsOnMushroomGrowBlock(t *testing.T) {
	instance, _, w, x, y, z := growthArena(t, "HugeMushroomTag", "minecraft:crimson_nylium", 4, 12)
	mushroomState := treeState(t, mushroomBrownBlockName)
	if !w.SetBlock(x, y, z, mushroomState) {
		t.Fatal("无法放置小蘑菇")
	}
	if !instance.applyBoneMeal(w, world.DimensionOverworld, [3]int{x, y, z}, mushroomState) {
		t.Fatal("菌岩上的蘑菇未长成巨型蘑菇")
	}
	stem := treeState(t, "minecraft:mushroom_stem")
	if got := w.BlockAt(x, y, z); got != stem {
		t.Fatalf("小蘑菇位置 = %d, want 菌柄 %d", got, stem)
	}
}

// TestHugeMushroomWrongSoilNoGrowth 验证下方不是可生长土壤时不生长。
func TestHugeMushroomWrongSoilNoGrowth(t *testing.T) {
	for _, mushroom := range []string{mushroomBrownBlockName, mushroomRedBlockName} {
		t.Run(mushroom, func(t *testing.T) {
			instance, _, w, x, y, z := growthArena(t, "HugeMushSoil", "minecraft:sand", 4, 12)
			mushroomState := treeState(t, mushroom)
			if !w.SetBlock(x, y, z, mushroomState) {
				t.Fatal("无法放置小蘑菇")
			}
			if instance.applyBoneMeal(w, world.DimensionOverworld, [3]int{x, y, z}, mushroomState) {
				t.Fatal("沙地上的蘑菇长成了巨型蘑菇")
			}
			if got := w.BlockAt(x, y, z); got != mushroomState {
				t.Fatalf("小蘑菇 = %d, want %d", got, mushroomState)
			}
			if got := w.BlockAt(x, y+1, z); got != world.AirBlock {
				t.Fatalf("菌柄位置 = %d, want 空气", got)
			}
		})
	}
}
