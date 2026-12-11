//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"fmt"
	"strings"
	"testing"

	"gmcs/internal/registry"
)

// executeOverBlockState 返回测试用的默认方块状态 ID。
func executeOverBlockState(t *testing.T, name string) uint16 {
	t.Helper()
	state, ok := registry.BlockStateIDs[name]
	if !ok {
		t.Fatalf("registry 缺少方块 %s", name)
	}
	return state
}

// TestExecutePositionedOverHeightmaps 验证世界表面/运动阻挡/海洋底面高度图
// 在同一构造列上的 Y 差异，以及 motion_blocking_no_leaves 排除树叶的行为。
func TestExecutePositionedOverHeightmaps(t *testing.T) {
	instance, player, _ := newExecuteTestServer(t)
	w := instance.testWorld()
	stone := executeOverBlockState(t, "minecraft:stone")
	water := executeOverBlockState(t, "minecraft:water")
	leaves := executeOverBlockState(t, "minecraft:oak_leaves")
	shortGrass := executeOverBlockState(t, "minecraft:short_grass")
	gold := executeOverBlockState(t, "minecraft:gold_block")

	// 每列地面以上构造：石头 y=70、水 y=80、矮草 y=90。
	// 矮草非空气但不阻挡运动，水含流体但不是 blocksMotion 方块，
	// 因此 world_surface/motion_blocking/ocean_floor 得到不同 Y。
	buildColumn := func(x int, withLeaves bool) {
		t.Helper()
		for _, block := range []struct {
			y     int
			state uint16
		}{{70, stone}, {80, water}, {90, shortGrass}} {
			if !w.SetBlock(x, block.y, 7, block.state) {
				t.Fatalf("SetBlock(%d,%d,7) 失败", x, block.y)
			}
		}
		if withLeaves {
			// 树叶在 y=85：阻挡运动但被 no_leaves 排除。
			if !w.SetBlock(x, 85, 7, leaves) {
				t.Fatalf("SetBlock(%d,85,7) 失败", x)
			}
		}
	}

	cases := []struct {
		heightmap  string
		x          int
		withLeaves bool
		wantY      int
	}{
		// world_surface：最高非空气方块是矮草 y=90 -> 91。
		{"world_surface", 5, false, 91},
		// motion_blocking：最高 blocksMotion 或含流体方块是水 y=80 -> 81。
		{"motion_blocking", 6, false, 81},
		// ocean_floor：最高 blocksMotion 方块是石头 y=70 -> 71。
		{"ocean_floor", 7, false, 71},
		// no_leaves：树叶 y=85 被排除，水 y=80 -> 81。
		{"motion_blocking_no_leaves", 8, true, 81},
	}
	for _, tc := range cases {
		t.Run(tc.heightmap, func(t *testing.T) {
			buildColumn(tc.x, tc.withLeaves)
			command := fmt.Sprintf("/execute positioned over %s %d 7 run setblock ~ ~ ~ minecraft:gold_block", strings.ToUpper(tc.heightmap), tc.x)
			instance.handleCommand(player, command)
			if got := w.BlockAt(tc.x, tc.wantY, 7); got != gold {
				t.Fatalf("%s: (%d,%d,7) = %d, want gold_block %d", tc.heightmap, tc.x, tc.wantY, got, gold)
			}
		})
	}
}

// TestExecutePositionedOverRelativeAndChained 验证 ~ 相对坐标与后续 rotated
// 链式子命令都基于 over 更新后的上下文位置。
func TestExecutePositionedOverRelativeAndChained(t *testing.T) {
	instance, player, _ := newExecuteTestServer(t)
	w := instance.testWorld()
	stone := executeOverBlockState(t, "minecraft:stone")
	gold := executeOverBlockState(t, "minecraft:gold_block")

	for _, x := range []int{12, 13} {
		if !w.SetBlock(x, 70, 9, stone) {
			t.Fatalf("SetBlock(%d,70,9) 失败", x)
		}
	}

	// 来源位置 (10,100,8)；~2 ~1 解析为列 (12,9)，Y 取 world_surface 上方 71。
	instance.handleCommand(player, "/execute positioned 10 100 8 positioned over world_surface ~2 ~1 run setblock ~ ~ ~ minecraft:gold_block")
	if got := w.BlockAt(12, 71, 9); got != gold {
		t.Fatalf("relative over block = %d, want gold_block %d", got, gold)
	}

	// 列 (13,9) 的高度图 Y 同样是 71；rotated 90 0 后 ^1 指向 +Z，
	// 即 (13,71,10)，证明链式 rotated 使用了 over 的位置。
	instance.handleCommand(player, "/execute positioned 10 100 8 positioned over world_surface ~3 ~1 rotated 90 0 run setblock ^1 ^ ^ minecraft:gold_block")
	if got := w.BlockAt(13, 71, 10); got != gold {
		t.Fatalf("chained over/rotated block = %d, want gold_block %d", got, gold)
	}
}

// TestExecutePositionedOverUnsupportedHeightmap 验证未知高度图返回明确错误，
// 且不会执行后续 run 命令。
func TestExecutePositionedOverUnsupportedHeightmap(t *testing.T) {
	instance, player, buffer := newExecuteTestServer(t)
	instance.handleCommand(player, "/execute positioned over not_a_heightmap 5 7 run setblock ~ ~ ~ minecraft:gold_block")
	if !strings.Contains(buffer.String(), "not_a_heightmap") || !strings.Contains(buffer.String(), "heightmap") {
		t.Fatalf("未返回明确的高度图错误：%q", buffer.String())
	}
	air := executeOverBlockState(t, "minecraft:air")
	if got := instance.testWorld().BlockAt(5, 65, 7); got != air {
		t.Fatalf("未知高度图仍执行了 run：方块 = %d, want air", got)
	}
}
