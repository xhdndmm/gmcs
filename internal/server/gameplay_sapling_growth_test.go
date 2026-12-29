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

// 树苗长树测试：
//   - 橡木/白桦/云杉登记进随机刻表，随机刻按 1/7 概率长树；
//   - 树干 4..6 根原木（云杉 5..7），树干竖直连续，树苗位置被树干替换，
//     树顶上方一层是树叶；
//   - 错误土壤（沙地）与体积被占用（石头）时不生长；树叶可被树干覆盖；
//   - 骨粉立即长树；树苗被移除后不再长树。

// saplingArena 在出生点附近铺好土壤并放上树苗，返回树苗坐标。
func saplingArena(t *testing.T, name, soil, sapling string) (*Server, *world.World, int, int, int) {
	t.Helper()
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, name)
	x, groundY, z := farmTestSpot(t, instance)
	w := instance.testWorld()
	soilState := treeState(t, soil)
	if !w.SetBlock(x, groundY, z, soilState) {
		t.Fatalf("无法铺设土壤 %s", soil)
	}
	saplingState := treeState(t, sapling)
	if !w.SetBlock(x, groundY+1, z, saplingState) {
		t.Fatalf("无法放置树苗 %s", sapling)
	}
	return instance, w, x, groundY + 1, z
}

// treeState 返回方块名对应的默认方块状态（缺失时终止测试）。
func treeState(t *testing.T, name string) uint16 {
	t.Helper()
	state, ok := registry.BlockStateIDs[name]
	if !ok {
		t.Fatalf("缺少方块状态 %s", name)
	}
	return state
}

// treeBlockCounts 统计树苗周围 5×5×9 体积内的原木与树叶数量。
func treeBlockCounts(w *world.World, x, y, z int, logState, leafState uint16) (logs, leaves int) {
	for dx := -saplingCanopyRadius; dx <= saplingCanopyRadius; dx++ {
		for dz := -saplingCanopyRadius; dz <= saplingCanopyRadius; dz++ {
			for dy := 0; dy <= 8; dy++ {
				switch w.BlockAt(x+dx, y+dy, z+dz) {
				case logState:
					logs++
				case leafState:
					leaves++
				}
			}
		}
	}
	return logs, leaves
}

// TestSaplingsGrowTrees 验证三种树苗长出的树干高度与树叶形状。
func TestSaplingsGrowTrees(t *testing.T) {
	cases := []struct {
		sapling, log, leaves string
		minTrunk, maxTrunk   int
	}{
		{"minecraft:oak_sapling", "minecraft:oak_log", "minecraft:oak_leaves", 4, 6},
		{"minecraft:birch_sapling", "minecraft:birch_log", "minecraft:birch_leaves", 4, 6},
		{"minecraft:spruce_sapling", "minecraft:spruce_log", "minecraft:spruce_leaves", 5, 7},
	}
	for _, tc := range cases {
		t.Run(tc.sapling, func(t *testing.T) {
			instance, w, x, y, z := saplingArena(t, "SaplingGrow", "minecraft:grass_block", tc.sapling)
			saplingState := treeState(t, tc.sapling)
			logState := treeState(t, tc.log)
			leafState := treeState(t, tc.leaves)
			if !isGrowableCropState(saplingState) {
				t.Fatalf("%s 未登记随机刻表", tc.sapling)
			}
			if !instance.growSaplingTree(w, world.DimensionOverworld, x, y, z, tc.sapling) {
				t.Fatalf("%s 未长成", tc.sapling)
			}
			logs, leaves := treeBlockCounts(w, x, y, z, logState, leafState)
			if logs < tc.minTrunk || logs > tc.maxTrunk {
				t.Fatalf("树干高度 = %d, want %d..%d", logs, tc.minTrunk, tc.maxTrunk)
			}
			for dy := 0; dy < logs; dy++ {
				if got := w.BlockAt(x, y+dy, z); got != logState {
					t.Fatalf("树干 y+%d = %d, want %d", dy, got, logState)
				}
			}
			// 树干上方一层是树冠顶部树叶（树苗位置为 y，树干最后一格为
			// y+logs-1，树冠顶部在 y+logs）。
			if got := w.BlockAt(x, y+logs, z); got != leafState {
				t.Fatalf("树冠顶部 = %d, want %d", got, leafState)
			}
			if leaves == 0 {
				t.Fatal("没有生成树叶")
			}
			if got := w.BlockAt(x, y, z); got != logState {
				t.Fatalf("树苗位置 = %d, want 树干 %d", got, logState)
			}
		})
	}
}

// TestSaplingRandomTickGrowsTree 验证随机刻路径（每次 1/7 概率）最终长树。
func TestSaplingRandomTickGrowsTree(t *testing.T) {
	instance, w, x, y, z := saplingArena(t, "SaplingTick", "minecraft:dirt", saplingOakBlockName)
	saplingState := treeState(t, saplingOakBlockName)
	logState := treeState(t, "minecraft:oak_log")
	key := containerKey{dim: world.DimensionOverworld, x: x, y: y, z: z}
	// 512 次随机刻仍未生长的概率为 (6/7)^512 ≈ 1e-35，可按确定性用例处理。
	for i := 0; i < 512 && w.BlockAt(x, y, z) == saplingState; i++ {
		instance.tickSaplingAt(w, key, saplingOakBlockName)
	}
	if got := w.BlockAt(x, y, z); got != logState {
		t.Fatalf("随机刻后树苗位置 = %d, want 树干 %d", got, logState)
	}
}

// TestSaplingWrongSoilNoGrowth 验证沙地上的树苗不生长。
func TestSaplingWrongSoilNoGrowth(t *testing.T) {
	instance, w, x, y, z := saplingArena(t, "SaplingSoil", "minecraft:sand", saplingOakBlockName)
	saplingState := treeState(t, saplingOakBlockName)
	if instance.growSaplingTree(w, world.DimensionOverworld, x, y, z, saplingOakBlockName) {
		t.Fatal("沙地上的树苗长成了")
	}
	if got := w.BlockAt(x, y, z); got != saplingState {
		t.Fatalf("树苗 = %d, want %d", got, saplingState)
	}
	logs, _ := treeBlockCounts(w, x, y, z, treeState(t, "minecraft:oak_log"), treeState(t, "minecraft:oak_leaves"))
	if logs != 0 {
		t.Fatalf("错误土壤上出现 %d 根原木", logs)
	}
}

// TestSaplingNoSpaceNoGrowth 验证体积被石头占用时不生长；树叶属于可替换
// 方块，树干可以覆盖树叶。
func TestSaplingNoSpaceNoGrowth(t *testing.T) {
	instance, w, x, y, z := saplingArena(t, "SaplingSpace", "minecraft:dirt", saplingOakBlockName)
	saplingState := treeState(t, saplingOakBlockName)
	logState := treeState(t, "minecraft:oak_log")
	if !w.SetBlock(x, y+1, z, world.StoneBlock) {
		t.Fatal("无法放置石头")
	}
	if instance.growSaplingTree(w, world.DimensionOverworld, x, y, z, saplingOakBlockName) {
		t.Fatal("体积被石头占用时仍长树")
	}
	if got := w.BlockAt(x, y, z); got != saplingState {
		t.Fatalf("树苗 = %d, want %d", got, saplingState)
	}
	if got := w.BlockAt(x, y+1, z); got != world.StoneBlock {
		t.Fatalf("石头 = %d, want %d", got, world.StoneBlock)
	}
	leafState := treeState(t, "minecraft:oak_leaves")
	if !w.SetBlock(x, y+1, z, leafState) {
		t.Fatal("无法放置树叶")
	}
	if !instance.growSaplingTree(w, world.DimensionOverworld, x, y, z, saplingOakBlockName) {
		t.Fatal("树叶阻挡了树干")
	}
	if got := w.BlockAt(x, y+1, z); got != logState {
		t.Fatalf("被覆盖的树叶位置 = %d, want 树干 %d", got, logState)
	}
}

// TestSaplingBonemealGrowsImmediately 验证骨粉立即长树（不经过随机刻）。
func TestSaplingBonemealGrowsImmediately(t *testing.T) {
	instance, w, x, y, z := saplingArena(t, "SaplingBonemeal", "minecraft:dirt", saplingBirchBlockName)
	saplingState := treeState(t, saplingBirchBlockName)
	logState := treeState(t, "minecraft:birch_log")
	// 原版树苗骨粉每次约 45% 成功率，多次施用后应稳定长成树。
	for attempt := 0; attempt < 32 && w.BlockAt(x, y, z) == saplingState; attempt++ {
		if !instance.applyBoneMeal(w, world.DimensionOverworld, [3]int{x, y, z}, saplingState) {
			t.Fatal("骨粉未生效")
		}
	}
	if got := w.BlockAt(x, y, z); got != logState {
		t.Fatalf("骨粉后树苗位置 = %d, want 树干 %d", got, logState)
	}
	logs, leaves := treeBlockCounts(w, x, y, z, logState, treeState(t, "minecraft:birch_leaves"))
	if logs < 4 || logs > 6 {
		t.Fatalf("骨粉长出的树干高度 = %d, want 4..6", logs)
	}
	if leaves == 0 {
		t.Fatal("骨粉长出的树没有树叶")
	}
}

// TestSaplingRemovedNoTree 验证树苗被移除后不会长树。
func TestSaplingRemovedNoTree(t *testing.T) {
	instance, w, x, y, z := saplingArena(t, "SaplingRemoved", "minecraft:dirt", saplingSpruceBlockName)
	if !w.SetBlock(x, y, z, world.AirBlock) {
		t.Fatal("无法移除树苗")
	}
	if instance.growSaplingTree(w, world.DimensionOverworld, x, y, z, saplingSpruceBlockName) {
		t.Fatal("树苗已移除仍长树")
	}
	if got := w.BlockAt(x, y, z); got != world.AirBlock {
		t.Fatalf("树苗位置 = %d, want 空气", got)
	}
	logs, _ := treeBlockCounts(w, x, y, z, treeState(t, "minecraft:spruce_log"), treeState(t, "minecraft:spruce_leaves"))
	if logs != 0 {
		t.Fatalf("移除树苗后出现 %d 根原木", logs)
	}
}
