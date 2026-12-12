//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"encoding/json"
	"strconv"
	"testing"
)

// TestComplexTreePlacersProduceCanopy 覆盖从原版反编译逐条移植的复杂树干/树叶
// 放置器：至少应生成连接的地面树干与树冠，并且同种子结果确定。
func TestComplexTreePlacersProduceCanopy(t *testing.T) {
	data, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	router, err := NewRouter(data, "minecraft:overworld", 4321)
	if err != nil {
		t.Fatal(err)
	}
	names := []string{
		"minecraft:acacia", "minecraft:fancy_oak", "minecraft:dark_oak",
		"minecraft:mega_pine", "minecraft:mega_jungle_tree",
		"minecraft:cherry", "minecraft:mangrove",
	}
	for _, name := range names {
		raw, ok := data.ConfiguredFeatures[name]
		if !ok {
			t.Fatalf("缺少 configured_feature %s", name)
		}
		var configured struct {
			Config json.RawMessage `json:"config"`
		}
		if err := json.Unmarshal(raw, &configured); err != nil {
			t.Fatal(err)
		}
		tree, err := parseTreeConfiguration(configured.Config)
		if err != nil || tree == nil {
			t.Fatalf("%s 树木配置解析失败: %v", name, err)
		}
		chunk := NewGeneratedChunk(0, 0, router.setting.MinY, router.setting.Height)
		for x := 0; x < 16; x++ {
			for z := 0; z < 16; z++ {
				for y := 55; y <= 63; y++ {
					block := SurfaceBlock{Name: "minecraft:stone"}
					if y == 63 {
						block = SurfaceBlock{Name: "minecraft:grass_block"}
					}
					chunk.SetBlock(x, y, z, block)
				}
			}
		}
		logs, leaves := 0, 0
		random := newLegacyRandom(17)
		router.placeTree(chunk, nil, random, *tree, 8, 64, 8)
		chunk.ForEachBlock(func(_, _ int, _ int, block SurfaceBlock) {
			if block.Name == tree.trunk.Name {
				logs++
			}
			if block.Name == tree.leaves.Name {
				leaves++
			}
		})
		if logs == 0 || leaves == 0 {
			t.Fatalf("%s 未生成树干/树冠：logs=%d leaves=%d", name, logs, leaves)
		}
		// treeLogs 是本次树木的树干/树枝列表（PlaceOnGround 与 leaves distance
		// 的上下文）。它只能包含树干方块，不能混入 setTreeDirt 的泥土；
		// 反过来，本次写入 chunk 的树干/树枝方块都应出现在 treeLogs 中，
		// 否则 leaves distance 的 BFS 会缺少分支根。
		trunkBlocks := 0
		chunk.ForEachBlock(func(_, _, _ int, block SurfaceBlock) {
			if block.Name == tree.trunk.Name {
				trunkBlocks++
			}
		})
		if trunkBlocks != len(router.treeLogs) {
			t.Fatalf("%s 树干方块 = %d，treeLogs = %d", name, trunkBlocks, len(router.treeLogs))
		}
		for _, pos := range router.treeLogs {
			if got := chunk.BlockAt(pos.x, pos.y, pos.z).Name; got != tree.trunk.Name {
				t.Fatalf("%s treeLogs 含非树干方块 %s @ (%d,%d,%d)", name, got, pos.x, pos.y, pos.z)
			}
		}
		// roots 集合记录树干下方实际写入的 dirt，POG 的纵向包围盒从这一层
		// 开始；它不能混入原木，否则 POG 会退回错误的 y 范围。
		if len(router.treeRoots) == 0 {
			t.Fatalf("%s 未记录 treeRoots", name)
		}
		for _, pos := range router.treeRoots {
			if got := chunk.BlockAt(pos.x, pos.y, pos.z).Name; got != "minecraft:dirt" {
				t.Fatalf("%s treeRoots 含非泥土方块 %s @ (%d,%d,%d)", name, got, pos.x, pos.y, pos.z)
			}
		}
		// 树叶 distance 必须由 updateLeavesDistance 写入，并且与 BFS 语义
		// 一致：贴着日志的树叶为 1，d>1 的树叶至少要有一个 d-1 的树叶邻居。
		chunk.ForEachBlock(func(bx, by, bz int, block SurfaceBlock) {
			if block.Name != tree.leaves.Name {
				return
			}
			raw, ok := block.Properties["distance"]
			if !ok {
				t.Fatalf("%s 树叶 (%d,%d,%d) 缺少 distance 属性", name, bx, by, bz)
			}
			distance, err := strconv.Atoi(raw)
			if err != nil || distance < 1 || distance > 7 {
				t.Fatalf("%s 树叶 (%d,%d,%d) distance=%q 非法", name, bx, by, bz, raw)
			}
			adjacentLog := false
			predecessor := false
			for _, direction := range leafDistanceNeighbors {
				neighbor := chunk.BlockAt(bx+direction[0], by+direction[1], bz+direction[2])
				if isLogSurfaceName(neighbor.Name) {
					adjacentLog = true
				}
				if isLeafBlock(neighbor.Name) && leafBlockDistance(neighbor) == distance-1 {
					predecessor = true
				}
			}
			if adjacentLog && distance != 1 {
				t.Fatalf("%s 树叶 (%d,%d,%d) 贴着日志但 distance=%d", name, bx, by, bz, distance)
			}
			if distance > 1 && distance < 7 && !predecessor {
				t.Fatalf("%s 树叶 (%d,%d,%d) distance=%d 没有 distance-1 的邻居", name, bx, by, bz, distance)
			}
		})
	}
}

func TestTreeLogAndDirtCaptureOutsideChunk(t *testing.T) {
	chunk := NewGeneratedChunk(0, 0, -64, 384)
	var writes []featureWrite
	chunk.capture = &writes
	router := &Router{}
	configuration := treeConfiguration{trunk: SurfaceBlock{Name: "minecraft:oak_log"}}

	if !router.placeTreeLog(chunk, nil, configuration, 16, 200, 0) {
		t.Fatal("越界树干写入被拒绝")
	}
	router.setTreeDirt(chunk, nil, 16, 199, 0)
	if len(writes) != 2 {
		t.Fatalf("越界写入数 = %d，want 2", len(writes))
	}
	if writes[0].x != 16 || writes[0].block.Name != "minecraft:oak_log" {
		t.Fatalf("树干写入 = %+v", writes[0])
	}
	// 越界写入只进入 capture，不能改变源区块。
	if !chunk.BlockAt(16, 200, 0).IsAir() {
		t.Fatal("越界树干污染了源区块")
	}
}
