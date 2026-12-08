//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// TestFloorTorchDropsWhenSupportRemoved 验证地面火把在支撑方块被移除后
// 立即消失并掉落自身。
func TestFloorTorchDropsWhenSupportRemoved(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "TorchSupport")
	px, py, pz := instance.spawnPositionFor(world.DimensionOverworld)
	x, y, z := int(px), int(py)+3, int(pz)
	w := instance.worldFor(world.DimensionOverworld)
	stone := registry.BlockStateIDs["minecraft:stone"]
	torch := registry.BlockStateIDs["minecraft:torch"]
	if !w.SetBlock(x, y, z, stone) || !w.SetBlock(x, y+1, z, torch) {
		t.Fatal("无法放置测试方块")
	}
	w.SetBlock(x, y, z, world.AirBlock)
	instance.broadcastBlockUpdate(world.DimensionOverworld, x, y, z, int32(world.AirBlock))
	if got := w.BlockAt(x, y+1, z); got != world.AirBlock {
		t.Fatalf("失去支撑的火把未移除：state=%d", got)
	}
	torchItem, err := registry.ItemID("minecraft:torch")
	if err != nil {
		t.Fatal(err)
	}
	instance.entityMu.Lock()
	found := false
	for _, entity := range instance.items {
		if entity.Stack.ItemID == torchItem && entity.Stack.Count > 0 {
			found = true
			break
		}
	}
	instance.entityMu.Unlock()
	if !found {
		t.Fatal("火把未掉落")
	}
}

// TestFloorTorchKeepsSupport 确保支撑仍在时不会误删火把。
func TestFloorTorchKeepsSupport(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "TorchKeep")
	px, py, pz := instance.spawnPositionFor(world.DimensionOverworld)
	x, y, z := int(px), int(py)+3, int(pz)
	w := instance.worldFor(world.DimensionOverworld)
	stone := registry.BlockStateIDs["minecraft:stone"]
	torch := registry.BlockStateIDs["minecraft:torch"]
	w.SetBlock(x, y, z, stone)
	w.SetBlock(x, y+1, z, torch)
	instance.broadcastBlockUpdate(world.DimensionOverworld, x, y+1, z, int32(torch))
	if got := w.BlockAt(x, y+1, z); got != torch {
		t.Fatalf("有支撑的火把被误删：state=%d", got)
	}
}

// TestAttachedBlocksDropWithSupport 覆盖墙式火把、梯子、拉杆、按钮、
// 墙式告示牌、铁轨和压力板在支撑被移除后的掉落。
func TestAttachedBlocksDropWithSupport(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "AttachedDrop")
	px, py, pz := instance.spawnPositionFor(world.DimensionOverworld)
	baseX, baseY, baseZ := int(px), int(py)+4, int(pz)
	w := instance.worldFor(world.DimensionOverworld)
	stone := registry.BlockStateIDs["minecraft:stone"]
	west := horizontalFacingIndex("west")
	east := horizontalFacingIndex("east")
	cases := []struct {
		name   string
		state  uint16
		offset [3]int
	}{
		{"wall_torch", registry.PlacementWallTorches["minecraft:wall_torch"][west], [3]int{1, 0, 0}},
		{"ladder", registry.PlacementLadders["minecraft:ladder"][west], [3]int{1, 0, 0}},
		{"lever", registry.PlacementFaceAttached["minecraft:lever"][1][west], [3]int{1, 0, 0}},
		{"oak_button", registry.PlacementFaceAttached["minecraft:oak_button"][1][west], [3]int{1, 0, 0}},
		{"oak_wall_sign", registry.PlacementWallSigns["minecraft:oak_wall_sign"][east], [3]int{1, 0, 0}},
		{"rail", registry.BlockStateIDs["minecraft:rail"], [3]int{0, 1, 0}},
		{"stone_pressure_plate", registry.BlockStateIDs["minecraft:stone_pressure_plate"], [3]int{0, 1, 0}},
		{"wheat", registry.BlockStateIDs["minecraft:wheat"], [3]int{0, 1, 0}},
		{"dandelion", registry.BlockStateIDs["minecraft:dandelion"], [3]int{0, 1, 0}},
		{"oak_sapling", registry.BlockStateIDs["minecraft:oak_sapling"], [3]int{0, 1, 0}},
		{"brown_mushroom", registry.BlockStateIDs["minecraft:brown_mushroom"], [3]int{0, 1, 0}},
		{"sugar_cane", registry.BlockStateIDs["minecraft:sugar_cane"], [3]int{0, 1, 0}},
		{"cactus", registry.BlockStateIDs["minecraft:cactus"], [3]int{0, 1, 0}},
		{"nether_wart", registry.BlockStateIDs["minecraft:nether_wart"], [3]int{0, 1, 0}},
		{"lily_pad", registry.BlockStateIDs["minecraft:lily_pad"], [3]int{0, 1, 0}},
		{"cocoa", cocoaFacingWestState(t), [3]int{1, 0, 0}},
	}
	for i, tc := range cases {
		x := baseX + i*3
		sx, sy, sz := x, baseY, baseZ
		ax, ay, az := sx+tc.offset[0], sy+tc.offset[1], sz+tc.offset[2]
		if !w.SetBlock(sx, sy, sz, stone) || !w.SetBlock(ax, ay, az, tc.state) {
			t.Fatalf("%s: 放置测试方块失败", tc.name)
		}
		w.SetBlock(sx, sy, sz, world.AirBlock)
		instance.broadcastBlockUpdate(world.DimensionOverworld, sx, sy, sz, int32(world.AirBlock))
		if got := w.BlockAt(ax, ay, az); got != world.AirBlock {
			t.Fatalf("%s: 失去支撑后未移除，state=%d", tc.name, got)
		}
	}
}

// TestDoublePlantDropsWithSupport 验证双格植物失去支撑时两半都被移除，
// 且由 removeDoublePlantPair 统一处理，避免递归双倍掉落。
func TestDoublePlantDropsWithSupport(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "DoublePlant")
	px, py, pz := instance.spawnPositionFor(world.DimensionOverworld)
	x, y, z := int(px), int(py)+4, int(pz)
	w := instance.worldFor(world.DimensionOverworld)
	stone := registry.BlockStateIDs["minecraft:stone"]
	defaultState := registry.BlockStateIDs["minecraft:tall_grass"]
	r, ok := registry.BlockStateRangeOf(defaultState)
	if !ok || r.End-r.Start != 1 {
		t.Fatalf("tall_grass 状态区间异常: %+v", r)
	}
	lower := r.Start
	upper := r.End
	if isUpper, known := registry.BlockStateHalfUpper(lower); known && isUpper {
		lower, upper = upper, lower
	}
	if !w.SetBlock(x, y, z, stone) || !w.SetBlock(x, y+1, z, lower) || !w.SetBlock(x, y+2, z, upper) {
		t.Fatal("无法放置测试方块")
	}
	w.SetBlock(x, y, z, world.AirBlock)
	instance.broadcastBlockUpdate(world.DimensionOverworld, x, y, z, int32(world.AirBlock))
	if got := w.BlockAt(x, y+1, z); got != world.AirBlock {
		t.Fatalf("双格植物下半未移除: %d", got)
	}
	if got := w.BlockAt(x, y+2, z); got != world.AirBlock {
		t.Fatalf("双格植物上半未移除: %d", got)
	}
}

// TestSugarCaneLosesWater 验证甘蔗在相邻水源被移除后立即掉落，且整列
// 甘蔗随下方支撑消失一并移除。
func TestSugarCaneLosesWater(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "CaneWater")
	px, py, pz := instance.spawnPositionFor(world.DimensionOverworld)
	x, y, z := int(px), int(py)+4, int(pz)
	w := instance.worldFor(world.DimensionOverworld)
	sand := registry.BlockStateIDs["minecraft:sand"]
	cane := registry.BlockStateIDs["minecraft:sugar_cane"]
	water := registry.BlockStateIDs["minecraft:water"]
	if !w.SetBlock(x, y, z, sand) || !w.SetBlock(x+1, y+1, z, water) ||
		!w.SetBlock(x, y+1, z, cane) || !w.SetBlock(x, y+2, z, cane) {
		t.Fatal("无法放置甘蔗测试方块")
	}
	w.SetBlock(x+1, y+1, z, world.AirBlock)
	instance.broadcastBlockUpdate(world.DimensionOverworld, x+1, y+1, z, int32(world.AirBlock))
	if got := w.BlockAt(x, y+1, z); got != world.AirBlock {
		t.Fatalf("甘蔗下半未掉落: %d", got)
	}
	if got := w.BlockAt(x, y+2, z); got != world.AirBlock {
		t.Fatalf("甘蔗上半未掉落: %d", got)
	}
}

// TestSugarCaneKeepsOtherWater 验证仍有其他水源时不误删甘蔗。
func TestSugarCaneKeepsOtherWater(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "CaneKeep")
	px, py, pz := instance.spawnPositionFor(world.DimensionOverworld)
	x, y, z := int(px), int(py)+4, int(pz)
	w := instance.worldFor(world.DimensionOverworld)
	sand := registry.BlockStateIDs["minecraft:sand"]
	cane := registry.BlockStateIDs["minecraft:sugar_cane"]
	water := registry.BlockStateIDs["minecraft:water"]
	stone := registry.BlockStateIDs["minecraft:stone"]
	w.SetBlock(x, y, z, sand)
	w.SetBlock(x, y+1, z, cane)
	w.SetBlock(x+1, y+1, z, water)
	w.SetBlock(x-1, y+1, z, stone)
	w.SetBlock(x-1, y+1, z, world.AirBlock)
	instance.broadcastBlockUpdate(world.DimensionOverworld, x-1, y+1, z, int32(world.AirBlock))
	if got := w.BlockAt(x, y+1, z); got != cane {
		t.Fatalf("仍有东侧水源时误删甘蔗: %d", got)
	}
}

// cocoaFacingWestState 返回 age=0、facing=west 的可可豆状态（状态布局 age×facing）。
func cocoaFacingWestState(t *testing.T) uint16 {
	t.Helper()
	state, ok := registry.BlockStateIDs[cocoaBlockName]
	if !ok {
		t.Fatal("缺少可可豆方块")
	}
	r, ok := registry.BlockStateRangeOf(state)
	if !ok || r.End-r.Start != 11 {
		t.Fatalf("可可豆状态区间异常: %+v", r)
	}
	return r.Start + 2
}

// TestVineFacesUpdateWithSupport 验证藤蔓失去一面支撑时只清除对应朝向，
// 全部支撑消失后整块藤蔓掉落。
func TestVineFacesUpdateWithSupport(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "VineSupport")
	px, py, pz := instance.spawnPositionFor(world.DimensionOverworld)
	x, y, z := int(px), int(py)+6, int(pz)
	w := instance.worldFor(world.DimensionOverworld)
	stone := registry.BlockStateIDs["minecraft:stone"]
	vineDefault := registry.BlockStateIDs["minecraft:vine"]
	r, ok := registry.BlockStateRangeOf(vineDefault)
	if !ok || r.End-r.Start != 31 {
		t.Fatal("藤蔓状态区间异常")
	}
	vine := r.Start // 全部面为 true
	supports := [][3]int{{0, 1, 0}, {0, 0, 1}, {0, 0, -1}, {1, 0, 0}, {-1, 0, 0}}
	for _, off := range supports {
		if !w.SetBlock(x+off[0], y+off[1], z+off[2], stone) {
			t.Fatal("无法放置藤蔓支撑")
		}
	}
	if !w.SetBlock(x, y, z, vine) {
		t.Fatal("无法放置藤蔓")
	}
	// 移除西侧支撑：只清除 west 面（状态 ID +1）。
	w.SetBlock(x-1, y, z, world.AirBlock)
	instance.broadcastBlockUpdate(world.DimensionOverworld, x-1, y, z, int32(world.AirBlock))
	if got, want := w.BlockAt(x, y, z), vine+1; got != want {
		t.Fatalf("西侧支撑移除后藤蔓状态 = %d, want %d", got, want)
	}
	// 依次移除其余支撑，最终藤蔓应消失。
	for _, off := range [][3]int{{0, 1, 0}, {0, 0, 1}, {0, 0, -1}, {1, 0, 0}} {
		w.SetBlock(x+off[0], y+off[1], z+off[2], world.AirBlock)
		instance.broadcastBlockUpdate(world.DimensionOverworld, x+off[0], y+off[1], z+off[2], int32(world.AirBlock))
	}
	if got := w.BlockAt(x, y, z); got != world.AirBlock {
		t.Fatalf("全部支撑移除后藤蔓仍存在: %d", got)
	}
}
