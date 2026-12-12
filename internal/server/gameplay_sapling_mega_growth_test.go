//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"net"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/world"
)

// 2×2 巨型树测试：
//   - 四个同种树苗摆成 2×2 时长成 2×2 树干 + 大型树冠（橡木/云杉/丛林/
//     深色橡木）；
//   - 少一棵树苗时橡木仍长小树，深色橡木不生长（没有小树变种）；
//   - 树冠体积被占用时不生长，四格树苗全部保留；
//   - 树冠跨未加载区块时拒绝生长；
//   - 骨粉与随机刻都会长成巨型树，且写入时广播方块更新。

// growthArena 在出生点附近清出一块空域并铺上 soil：以 (x,z) 为西北角的
// 2×2 树苗区域外再预留 radius 格，上空 height 格被清空。返回服务器、玩家
// 连接、世界与 2×2 树苗区域西北角的第一格空气（即树苗位置）。
func growthArena(t *testing.T, name, soil string, radius, height int) (*Server, net.Conn, *world.World, int, int, int) {
	t.Helper()
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, name)
	t.Cleanup(func() { conn.Close() })
	bx, _, bz := instance.spawnPositionFor(world.DimensionOverworld)
	x, z := int(math.Floor(bx)), int(math.Floor(bz))
	w := instance.testWorld()
	groundYf, ok := w.GroundY(x, z)
	if !ok {
		t.Fatal("出生点附近没有地形")
	}
	groundY := int(math.Floor(groundYf)) - 1
	if groundY <= world.SeaLevel {
		t.Fatalf("出生点地面 y=%d 不高于海平面 %d", groundY, world.SeaLevel)
	}
	soilState := treeState(t, soil)
	for dx := -radius; dx <= radius+1; dx++ {
		for dz := -radius; dz <= radius+1; dz++ {
			for dy := 1; dy <= height; dy++ {
				w.SetBlock(x+dx, groundY+dy, z+dz, world.AirBlock)
			}
			w.SetBlock(x+dx, groundY, z+dz, soilState)
		}
	}
	return instance, conn, w, x, groundY + 1, z
}

// placeMegaSaplings 在 (x,y,z) 起 2×2 的 2×2 区域放四格同种树苗。
func placeMegaSaplings(t *testing.T, w *world.World, x, y, z int, sapling string) uint16 {
	t.Helper()
	saplingState := treeState(t, sapling)
	for dx := 0; dx < sapling2x2Side; dx++ {
		for dz := 0; dz < sapling2x2Side; dz++ {
			if !w.SetBlock(x+dx, y, z+dz, saplingState) {
				t.Fatalf("无法放置树苗 (%d,%d,%d)", x+dx, y, z+dz)
			}
		}
	}
	return saplingState
}

// trunkHeightAt 返回 (x,z) 列上自 y 起连续原木的数量。
func trunkHeightAt(w *world.World, x, y, z int, logState uint16) int {
	height := 0
	for w.BlockAt(x, y+height, z) == logState {
		height++
	}
	return height
}

// TestMegaSaplingsGrowLargeTrees 验证四种 2×2 树苗长成 2×2 树干 + 大树冠。
func TestMegaSaplingsGrowLargeTrees(t *testing.T) {
	cases := []struct {
		sapling, log, leaves string
		minTrunk, maxTrunk   int
	}{
		{"minecraft:oak_sapling", "minecraft:oak_log", "minecraft:oak_leaves", 10, 13},
		{"minecraft:spruce_sapling", "minecraft:spruce_log", "minecraft:spruce_leaves", 13, 16},
		{"minecraft:jungle_sapling", "minecraft:jungle_log", "minecraft:jungle_leaves", 14, 18},
		{"minecraft:dark_oak_sapling", "minecraft:dark_oak_log", "minecraft:dark_oak_leaves", 7, 9},
	}
	for _, tc := range cases {
		t.Run(tc.sapling, func(t *testing.T) {
			instance, _, w, x, y, z := growthArena(t, "MegaTree", "minecraft:grass_block", 4, 24)
			placeMegaSaplings(t, w, x, y, z, tc.sapling)
			if !isGrowableCropState(treeState(t, tc.sapling)) {
				t.Fatalf("%s 未登记随机刻表", tc.sapling)
			}
			if !instance.growSaplingTree(w, world.DimensionOverworld, x, y, z, tc.sapling) {
				t.Fatalf("%s 未长成巨型树", tc.sapling)
			}
			logState := treeState(t, tc.log)
			leafState := treeState(t, tc.leaves)
			trunkHeight := trunkHeightAt(w, x, y, z, logState)
			if trunkHeight < tc.minTrunk || trunkHeight > tc.maxTrunk {
				t.Fatalf("树干高度 = %d, want %d..%d", trunkHeight, tc.minTrunk, tc.maxTrunk)
			}
			// 2×2 树干：四列原木同高。
			for dx := 0; dx < sapling2x2Side; dx++ {
				for dz := 0; dz < sapling2x2Side; dz++ {
					if got := trunkHeightAt(w, x+dx, y, z+dz, logState); got != trunkHeight {
						t.Fatalf("树干列 (%d,%d) 高度 = %d, want %d", dx, dz, got, trunkHeight)
					}
				}
			}
			// 树冠超出 2×2 树干，且树干上方还有树尖。
			if got := w.BlockAt(x-1, y+trunkHeight-1, z); got != leafState {
				t.Fatalf("树冠 (%d,%d,%d) = %d, want 树叶 %d", x-1, y+trunkHeight-1, z, got, leafState)
			}
			if got := w.BlockAt(x, y+trunkHeight, z); got != leafState {
				t.Fatalf("树尖 (%d,%d,%d) = %d, want 树叶 %d", x, y+trunkHeight, z, got, leafState)
			}
			if leaves := countGrowthBlocks(w, x-3, y, z-3, x+4, y+trunkHeight, z+4, leafState); leaves < 40 {
				t.Fatalf("树叶数量 = %d, want >= 40", leaves)
			}
			// 四格树苗全部被替换。
			saplingState := treeState(t, tc.sapling)
			for dx := -3; dx <= 4; dx++ {
				for dz := -3; dz <= 4; dz++ {
					if w.BlockAt(x+dx, y, z+dz) == saplingState {
						t.Fatalf("残留树苗 (%d,%d)", dx, dz)
					}
				}
			}
		})
	}
}

// TestMegaSaplingNeedsFull2x2 验证少一棵树苗时不会长成巨型树：橡木退回
// 小树（细树干，其余树苗保留），深色橡木（没有小树变种）完全不生长。
func TestMegaSaplingNeedsFull2x2(t *testing.T) {
	t.Run("oak", func(t *testing.T) {
		instance, _, w, x, y, z := growthArena(t, "MegaPartial", "minecraft:dirt", 4, 24)
		saplingState := placeMegaSaplings(t, w, x, y, z, saplingOakBlockName)
		if !w.SetBlock(x+1, y, z+1, world.AirBlock) {
			t.Fatal("无法移除树苗")
		}
		if !instance.growSaplingTree(w, world.DimensionOverworld, x, y, z, saplingOakBlockName) {
			t.Fatal("单棵树苗应长成小树")
		}
		logState := treeState(t, "minecraft:oak_log")
		trunk := trunkHeightAt(w, x, y, z, logState)
		if trunk < 4 || trunk > 6 {
			t.Fatalf("小树树干高度 = %d, want 4..6", trunk)
		}
		// 未参与生长的树苗保持原样。
		if got := w.BlockAt(x+1, y, z); got != saplingState {
			t.Fatalf("相邻树苗 = %d, want %d", got, saplingState)
		}
	})
	t.Run("dark_oak", func(t *testing.T) {
		instance, _, w, x, y, z := growthArena(t, "MegaPartial", "minecraft:dirt", 4, 24)
		saplingState := placeMegaSaplings(t, w, x, y, z, saplingDarkOakBlockName)
		if !w.SetBlock(x+1, y, z+1, world.AirBlock) {
			t.Fatal("无法移除树苗")
		}
		if instance.growSaplingTree(w, world.DimensionOverworld, x, y, z, saplingDarkOakBlockName) {
			t.Fatal("深色橡木单棵树苗不应生长")
		}
		if got := w.BlockAt(x, y, z); got != saplingState {
			t.Fatalf("树苗 = %d, want %d", got, saplingState)
		}
	})
}

// TestMegaTreeBlockedSpaceKeepsSaplings 验证巨型树树冠体积被占用时不生长，
// 四格树苗全部保留（不会退化成小树）。
func TestMegaTreeBlockedSpaceKeepsSaplings(t *testing.T) {
	instance, _, w, x, y, z := growthArena(t, "MegaBlocked", "minecraft:dirt", 4, 24)
	saplingState := placeMegaSaplings(t, w, x, y, z, saplingOakBlockName)
	// y+9 与 2×2 橡木的所有可能树干高度（10..13）都落在树冠层内。
	if !w.SetBlock(x-1, y+9, z, world.StoneBlock) {
		t.Fatal("无法放置石头")
	}
	if instance.growSaplingTree(w, world.DimensionOverworld, x, y, z, saplingOakBlockName) {
		t.Fatal("树冠体积被占用时仍长树")
	}
	for dx := 0; dx < sapling2x2Side; dx++ {
		for dz := 0; dz < sapling2x2Side; dz++ {
			if got := w.BlockAt(x+dx, y, z+dz); got != saplingState {
				t.Fatalf("树苗 (%d,%d) = %d, want %d", dx, dz, got, saplingState)
			}
		}
	}
	if got := w.BlockAt(x-1, y+9, z); got != world.StoneBlock {
		t.Fatalf("遮挡方块 = %d, want %d", got, world.StoneBlock)
	}
}

// TestMegaOakBonemealGrowsLargeTree 验证骨粉让 2×2 橡木立即长成巨型树。
func TestMegaOakBonemealGrowsLargeTree(t *testing.T) {
	instance, _, w, x, y, z := growthArena(t, "MegaBonemeal", "minecraft:dirt", 4, 24)
	saplingState := placeMegaSaplings(t, w, x, y, z, saplingOakBlockName)
	if !instance.applyBoneMeal(w, world.DimensionOverworld, [3]int{x, y, z}, saplingState) {
		t.Fatal("骨粉未让 2×2 橡木生长")
	}
	logState := treeState(t, "minecraft:oak_log")
	if trunk := trunkHeightAt(w, x, y, z, logState); trunk < 10 || trunk > 13 {
		t.Fatalf("骨粉长出的树干高度 = %d, want 10..13", trunk)
	}
	for dx := 0; dx < sapling2x2Side; dx++ {
		for dz := 0; dz < sapling2x2Side; dz++ {
			if got := w.BlockAt(x+dx, y, z+dz); got != logState {
				t.Fatalf("树苗 (%d,%d) = %d, want 树干 %d", dx, dz, got, logState)
			}
		}
	}
}

// TestMegaSaplingRandomTickGrowsLargeTree 验证随机刻路径也会长成巨型树
// （2×2 中任意一棵树苗的随机刻都会消耗整组树苗）。
func TestMegaSaplingRandomTickGrowsLargeTree(t *testing.T) {
	instance, _, w, x, y, z := growthArena(t, "MegaTick", "minecraft:dirt", 4, 24)
	saplingState := placeMegaSaplings(t, w, x, y, z, saplingSpruceBlockName)
	key := containerKey{dim: world.DimensionOverworld, x: x + 1, y: y, z: z + 1}
	// 512 次随机刻仍未生长的概率为 (6/7)^512 ≈ 1e-35。
	for i := 0; i < 512 && w.BlockAt(x, y, z) == saplingState; i++ {
		instance.tickSaplingAt(w, key, saplingSpruceBlockName)
	}
	logState := treeState(t, "minecraft:spruce_log")
	if trunk := trunkHeightAt(w, x, y, z, logState); trunk < 13 || trunk > 16 {
		t.Fatalf("随机刻长出的树干高度 = %d, want 13..16", trunk)
	}
}

// TestMegaJungleTreePlacesVines 验证 2×2 巨型丛林树在最低树冠层正下方挂上
// 单格藤蔓（见 trees.go 的已知近似：只做 up 面吸附，不做垂挂与扩散）。
func TestMegaJungleTreePlacesVines(t *testing.T) {
	instance, _, w, x, y, z := growthArena(t, "MegaVines", "minecraft:dirt", 4, 24)
	placeMegaSaplings(t, w, x, y, z, saplingJungleBlockName)
	if !instance.growSaplingTree(w, world.DimensionOverworld, x, y, z, saplingJungleBlockName) {
		t.Fatal("2×2 丛林树未长成")
	}
	trunk := trunkHeightAt(w, x, y, z, treeState(t, "minecraft:jungle_log"))
	leaves := treeState(t, "minecraft:jungle_leaves")
	vine, ok := vineStateWithMask(vineFaceUp)
	if !ok {
		t.Fatal("缺少 minecraft:vine 状态")
	}
	// 树冠最下层为 top-3（top=trunk-1），藤蔓在 top-4；偏移与
	// megaJungleBlocks 一致，且上方一格是树叶。
	for _, off := range [4][2]int{{-2, 0}, {2, 1}, {0, -2}, {1, 2}} {
		by := y + trunk - 5
		if got := w.BlockAt(x+off[0], by, z+off[1]); got != vine {
			t.Fatalf("藤蔓 (%d,%d,%d) = %d, want %d", off[0], trunk-5, off[1], got, vine)
		}
		if got := w.BlockAt(x+off[0], by+1, z+off[1]); got != leaves {
			t.Fatalf("藤蔓上方 (%d,%d,%d) = %d, want 树叶 %d", off[0], trunk-4, off[1], got, leaves)
		}
	}
}

// TestMegaTreeBroadcastsBlockUpdates 验证巨型树写入时广播方块更新：第一个
// 方块更新是 2×2 树干西北角（树苗位置）上的原木。
func TestMegaTreeBroadcastsBlockUpdates(t *testing.T) {
	instance, conn, w, x, y, z := growthArena(t, "MegaBroadcast", "minecraft:dirt", 4, 24)
	placeMegaSaplings(t, w, x, y, z, saplingOakBlockName)
	if !instance.growSaplingTree(w, world.DimensionOverworld, x, y, z, saplingOakBlockName) {
		t.Fatal("2×2 橡木未长成")
	}
	expectBlockUpdate(t, conn, x, y, z, int32(treeState(t, "minecraft:oak_log")))
}

// TestMegaTreeRefusesAcrossUnloadedChunk 验证树冠跨未加载区块时拒绝生长：
// 远离出生点（只有树苗所在区块被加载）的 2×2 树苗不会只写入半棵树。
func TestMegaTreeRefusesAcrossUnloadedChunk(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "MegaChunk")
	defer conn.Close()
	w := instance.testWorld()
	bx, _, bz := instance.spawnPositionFor(world.DimensionOverworld)
	// 树苗放在区块内 x/z 局部 14..15：树冠必然伸进相邻区块。
	baseX, baseZ := int(math.Floor(bx))+400, int(math.Floor(bz))
	x := baseX - baseX%world.SectionSize + world.SectionSize - sapling2x2Side
	z := baseZ - baseZ%world.SectionSize + world.SectionSize - sapling2x2Side
	groundY := world.SeaLevel + 1 // 测试地形：y=64 草方块
	dirt := treeState(t, "minecraft:dirt")
	saplingState := treeState(t, saplingOakBlockName)
	for dx := 0; dx < sapling2x2Side; dx++ {
		for dz := 0; dz < sapling2x2Side; dz++ {
			if !w.SetBlock(x+dx, groundY, z+dz, dirt) {
				t.Fatalf("无法铺设土壤 (%d,%d)", dx, dz)
			}
			if !w.SetBlock(x+dx, groundY+1, z+dz, saplingState) {
				t.Fatalf("无法放置树苗 (%d,%d)", dx, dz)
			}
		}
	}
	if !w.ChunkLoaded(x, z) {
		t.Fatal("树苗所在区块未加载")
	}
	if w.ChunkLoaded(x+4, z) {
		t.Fatal("树冠跨入的相邻区块不应被加载")
	}
	if instance.growSaplingTree(w, world.DimensionOverworld, x, groundY+1, z, saplingOakBlockName) {
		t.Fatal("树冠跨未加载区块时仍生长")
	}
	if got := w.BlockAt(x, groundY+1, z); got != saplingState {
		t.Fatalf("树苗 = %d, want %d", got, saplingState)
	}
}

// countGrowthBlocks 统计 [x1..x2]×[y1..y2]×[z1..z2] 范围内的指定方块数量。
func countGrowthBlocks(w *world.World, x1, y1, z1, x2, y2, z2 int, state uint16) int {
	count := 0
	for x := x1; x <= x2; x++ {
		for y := y1; y <= y2; y++ {
			for z := z1; z <= z2; z++ {
				if w.BlockAt(x, y, z) == state {
					count++
				}
			}
		}
	}
	return count
}
