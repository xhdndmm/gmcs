//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/registry"
)

// TestParseBlockStateSpec 覆盖 /setblock 的方块状态解析：
// 默认状态、柱状 axis、树叶完整属性以及错误输入。
func TestParseBlockStateSpec(t *testing.T) {
	axis := registry.PlacementAxis["minecraft:spruce_log"]
	cases := []struct {
		spec string
		want uint16
	}{
		{"minecraft:spruce_log", registry.BlockStateIDs["minecraft:spruce_log"]},
		{"spruce_log[axis=x]", axis[0]},
		{"minecraft:spruce_log[axis=y]", axis[1]},
		{"SPRUCE_LOG[AXIS=Z]", axis[2]},
		{"oak_leaves[persistent=true]", registry.LeafPersistentStates["minecraft:oak_leaves"]},
		{"minecraft:oak_leaves[distance=7]", registry.BlockStateIDs["minecraft:oak_leaves"]},
		{"oak_stairs[half=top,facing=east,shape=inner_left,waterlogged=true]",
			registry.PlacementStairsShapeWaterlogged["minecraft:oak_stairs"][1][3][1]},
		{"minecraft:oak_slab[type=top,waterlogged=true]",
			registry.PlacementSlabsWaterlogged["minecraft:oak_slab"][1]},
		{"oak_door[half=upper,facing=east,hinge=right,open=true,powered=false]",
			registry.PlacementDoorsOpen["minecraft:oak_door"][1][3][1]},
		{"oak_door[open=false,powered=true]",
			registry.PlacementDoorsClosedPowered["minecraft:oak_door"][0][0][0]},
		{"oak_trapdoor[half=top,facing=west,open=false,powered=true,waterlogged=true]",
			func() uint16 {
				wet, _ := registry.WaterloggedState(
					registry.PlacementTrapdoorsClosedPowered["minecraft:oak_trapdoor"][1][2], true)
				return wet
			}()},
		{"oak_fence_gate[in_wall=true,facing=south,open=false,powered=true]",
			registry.PlacementFenceGatesClosedPowered["minecraft:oak_fence_gate"][1][1]},
		{"ladder[facing=east,waterlogged=true]",
			func() uint16 {
				wet, _ := registry.WaterloggedState(registry.PlacementLadders["minecraft:ladder"][3], true)
				return wet
			}()},
		{"oak_sign[rotation=5,waterlogged=true]",
			func() uint16 {
				wet, _ := registry.WaterloggedState(registry.PlacementStandingSigns["minecraft:oak_sign"][5], true)
				return wet
			}()},
		{"oak_wall_sign[facing=west,waterlogged=false]",
			registry.PlacementWallSigns["minecraft:oak_wall_sign"][2]},
		{"oak_fence[north=true,east=false,south=true,west=false,waterlogged=true]",
			func() uint16 {
				wet, _ := registry.WaterloggedState(registry.PlacementFences["minecraft:oak_fence"][5], true)
				return wet
			}()},
		{"glass_pane[east=true,west=true,waterlogged=false]",
			registry.PlacementPanes["minecraft:glass_pane"][10]},
		{"cobblestone_wall[up=true,north=tall,east=low,south=none,west=none,waterlogged=true]",
			func() uint16 {
				wet, _ := registry.WaterloggedState(registry.PlacementWalls["minecraft:cobblestone_wall"][144], true)
				return wet
			}()},
	}
	for _, tc := range cases {
		got, err := parseBlockStateSpec(tc.spec)
		if err != nil {
			t.Fatalf("%q 解析失败：%v", tc.spec, err)
		}
		if got != tc.want {
			t.Fatalf("%q = %d, want %d", tc.spec, got, tc.want)
		}
	}

	// 树叶 distance 主序、persistent/waterlogged 次序：distance=1、两者 false，
	// 对应区间内偏移 3。
	leavesDefault := registry.BlockStateIDs["minecraft:oak_leaves"]
	leavesRange, ok := registry.BlockStateRangeOf(leavesDefault)
	if !ok {
		t.Fatal("oak_leaves 缺少状态区间")
	}
	got, err := parseBlockStateSpec("oak_leaves[distance=1,persistent=false,waterlogged=false]")
	if err != nil {
		t.Fatalf("树叶属性解析失败：%v", err)
	}
	if want := leavesRange.Start + 3; got != want {
		t.Fatalf("oak_leaves[distance=1,...] = %d, want %d", got, want)
	}

	invalid := []string{
		"",
		"minecraft:not_a_block",
		"spruce_log[axis=q]",
		"spruce_log[axis=y",
		"oak_leaves[]",
		"oak_leaves[distance=8]",
		"oak_leaves[persistent=yes]",
		"oak_leaves[unknown=true]",
		"stone[axis=y]",
		"stone[a=b,a=c]",
		"oak_stairs[shape=bad]",
		"oak_stairs[unknown=true]",
		"oak_slab[type=sideways]",
		"oak_door[hinge=sideways]",
		"oak_trapdoor[waterlogged=yes]",
		"oak_fence_gate[in_wall=yes]",
		"oak_sign[rotation=16]",
		"ladder[facing=up]",
		"oak_fence[up=true]",
		"glass_pane[north=maybe]",
		"cobblestone_wall[north=sideways]",
		"cobblestone_wall[up=maybe]",
	}
	for _, spec := range invalid {
		if _, err := parseBlockStateSpec(spec); err == nil {
			t.Fatalf("%q 应当解析失败", spec)
		}
	}
}

// TestSetBlockCommand 验证 /setblock 实际写入世界、覆盖旧方块，
// 并在参数错误时保持世界不变。
func TestSetBlockCommand(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.Ops = []string{"Admin"}
	cfg.SpawnMonsters = false
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer instance.testWorld().Close()

	var buffer bytes.Buffer
	admin := &session{server: instance, writer: &buffer, name: "Admin"}
	w := instance.testWorld()
	const x, y, z = 0, 100, 0

	axisY := registry.PlacementAxis["minecraft:spruce_log"][1]
	instance.handleCommand(admin, "/setblock 0 100 0 minecraft:spruce_log[axis=y]")
	if got := w.BlockAt(x, y, z); got != axisY {
		t.Fatalf("setblock spruce_log = %d, want %d", got, axisY)
	}

	leavesDefault := registry.BlockStateIDs["minecraft:oak_leaves"]
	leavesRange, ok := registry.BlockStateRangeOf(leavesDefault)
	if !ok {
		t.Fatal("oak_leaves 缺少状态区间")
	}
	wantLeaves := leavesRange.Start + (2-1)*4 + 2 + 1
	instance.handleCommand(admin, "/setblock 0 100 0 oak_leaves[distance=2,persistent=false,waterlogged=false]")
	if got := w.BlockAt(x, y, z); got != wantLeaves {
		t.Fatalf("setblock oak_leaves = %d, want %d", got, wantLeaves)
	}

	stone := registry.BlockStateIDs["minecraft:stone"]
	instance.handleCommand(admin, "/setblock 0 100 0 minecraft:stone")
	if got := w.BlockAt(x, y, z); got != stone {
		t.Fatalf("setblock stone = %d, want %d", got, stone)
	}

	// keep：已有方块时保持不变。
	instance.handleCommand(admin, "/setblock 0 100 0 minecraft:dirt keep")
	if got := w.BlockAt(x, y, z); got != stone {
		t.Fatalf("keep 模式改变了方块：%d, want %d", got, stone)
	}
	// destroy：替换并掉落旧方块。
	instance.handleCommand(admin, "/setblock 0 100 0 minecraft:spruce_log destroy")
	if got := w.BlockAt(x, y, z); got != axisY {
		t.Fatalf("destroy 模式未替换方块：%d, want %d", got, axisY)
	}
	if len(instance.items) == 0 {
		t.Fatal("destroy 模式没有掉落旧方块")
	}
	instance.handleCommand(admin, "/setblock 0 100 0 minecraft:stone")

	// 非法方块状态不应改变世界。
	instance.handleCommand(admin, "/setblock 0 100 0 spruce_log[axis=q]")
	if got := w.BlockAt(x, y, z); got != stone {
		t.Fatalf("非法 setblock 改变了方块：%d, want %d", got, stone)
	}
	// 参数数量不足也不应改变世界。
	instance.handleCommand(admin, "/setblock 0 100 0")
	if got := w.BlockAt(x, y, z); got != stone {
		t.Fatalf("缺少参数的 setblock 改变了方块：%d, want %d", got, stone)
	}
}
