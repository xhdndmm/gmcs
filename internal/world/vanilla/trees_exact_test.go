//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"encoding/json"
	"strconv"
	"testing"

	"gmcs/internal/registry"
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
			got := chunk.BlockAt(pos.x, pos.y, pos.z).Name
			// alter_ground 等装饰器可在 placeDirt 之后把泥土改成 podzol 等
			// #dirt 变体；带 mangrove_root_placer 的红树则记录树根/泥根/苔藓地毯。
			validRoot := registry.BlockNameInTag("minecraft:dirt", got)
			if tree.rootPlacer != nil {
				validRoot = validRoot || got == "minecraft:mangrove_roots" ||
					got == "minecraft:muddy_mangrove_roots" || got == "minecraft:moss_carpet"
			}
			if got == tree.trunk.Name || !validRoot {
				t.Fatalf("%s treeRoots 含非法方块 %s @ (%d,%d,%d)", name, got, pos.x, pos.y, pos.z)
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
			for _, direction := range multifaceDirections {
				neighbor := chunk.BlockAt(bx+direction.dx, by+direction.dy, bz+direction.dz)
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

	if !router.placeTreeLog(chunk, nil, configuration, newLegacyRandom(1), 16, 200, 0) {
		t.Fatal("越界树干写入被拒绝")
	}
	router.setTreeDirt(chunk, nil, treeConfiguration{}, newLegacyRandom(1), 16, 199, 0)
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

func TestTreeWritesVisibleWithinFeatureWorld(t *testing.T) {
	source := NewGeneratedChunk(0, 0, -64, 384)
	neighbor := NewGeneratedChunk(1, 0, -64, 384)
	world := f32WorldgenFeatureWorldWithNeighbor(t, source, neighbor)
	oak := SurfaceBlock{Name: "minecraft:oak_leaves", Properties: map[string]string{"persistent": "false"}}
	birch := SurfaceBlock{Name: "minecraft:birch_leaves", Properties: map[string]string{"persistent": "false"}}
	log := SurfaceBlock{Name: "minecraft:oak_log"}
	world.setPrior(map[biomeKey]uint16{makeBiomeKey(15, 64, 8): internBlock(oak)})
	var writes []compactFeatureWrite
	source.captureCompact = &writes

	var router Router
	router.placeTreeLog(source, world, treeConfiguration{trunk: log}, newLegacyRandom(1), 15, 64, 8)
	if got := world.BlockAt(15, 64, 8); !got.Equal(log) {
		t.Fatalf("log over prior write = %v, want %v", got, log)
	}

	attachment := treeAttachment{x: 16, y: 64, z: 8}
	random := newLegacyRandom(1)
	var leaves []featurePosition
	router.placeTreeLeavesRow(source, world, random, treeConfiguration{leaves: oak}, attachment, 16, 64, 8, 0, &leaves, nil)
	router.placeTreeLeavesRow(source, world, random, treeConfiguration{leaves: birch}, attachment, 16, 64, 8, 0, &leaves, nil)
	if got := world.BlockAt(16, 64, 8); !got.Equal(oak) {
		t.Fatalf("neighbor canopy = %v, want %v", got, oak)
	}
	if len(leaves) != 1 || len(writes) != 2 || writes[1].x != 16 || writes[1].blockID != internBlock(oak) {
		t.Fatalf("leaves = %v, writes = %v, want one neighbor leaf write after the trunk", leaves, writes)
	}
	if got := neighbor.BlockAt(16, 64, 8); !got.IsAir() {
		t.Fatalf("neighbor terrain snapshot was mutated: %v", got)
	}
}

func TestPlaceOnGroundCrossesChunkBoundary(t *testing.T) {
	source := NewGeneratedChunk(0, 0, -64, 384)
	neighbor := NewGeneratedChunk(1, 0, -64, 384)
	neighbor.SetBlock(16, 63, 8, SurfaceBlock{Name: "minecraft:grass_block"})
	world := f32WorldgenFeatureWorldWithNeighbor(t, source, neighbor)
	var writes []compactFeatureWrite
	source.captureCompact = &writes
	state := SurfaceBlock{Name: "minecraft:leaf_litter"}
	configuration := treeConfiguration{decorators: []treeDecorator{{
		kind: "minecraft:place_on_ground", radius: 1, tries: 80,
		provider: &stateProvider{kind: "minecraft:simple_state_provider", entries: []weightedState{{state: state, weight: 1}}},
	}}}
	router := Router{treeLogs: []featurePosition{{x: 15, y: 63, z: 8}}}
	router.applyTreeDecorators(source, world, newLegacyRandom(1), configuration, 15, 63, 8, 1, nil)
	if got := world.BlockAt(16, 64, 8); !got.Equal(state) {
		t.Fatalf("neighbor decoration = %v, want %v", got, state)
	}
	if len(writes) != 1 || writes[0].x != 16 || writes[0].y != 64 || writes[0].z != 8 || writes[0].blockID != internBlock(state) {
		t.Fatalf("writes = %v, want one neighbor decoration", writes)
	}
	if got := neighbor.BlockAt(16, 64, 8); !got.IsAir() {
		t.Fatalf("neighbor terrain snapshot was mutated: %v", got)
	}
}

func TestTreeLeafDistanceCrossesChunkBoundary(t *testing.T) {
	source := NewGeneratedChunk(0, 0, -64, 384)
	neighbor := NewGeneratedChunk(1, 0, -64, 384)
	log := SurfaceBlock{Name: "minecraft:oak_log"}
	leaf := SurfaceBlock{Name: "minecraft:oak_leaves", Properties: map[string]string{
		"distance": "7", "persistent": "false", "waterlogged": "false",
	}}
	source.SetBlock(15, 64, 8, log)
	neighbor.SetBlock(16, 64, 8, leaf)
	world := f32WorldgenFeatureWorldWithNeighbor(t, source, neighbor)
	var writes []compactFeatureWrite
	source.captureCompact = &writes
	finishTreePlacement(source, world, []featurePosition{{x: 15, y: 64, z: 8}},
		[]featurePosition{{x: 16, y: 64, z: 8}}, nil)

	if got := leafBlockDistance(world.BlockAt(16, 64, 8)); got != 1 {
		t.Fatalf("cross-chunk leaf distance = %d, want 1", got)
	}
	if len(writes) != 1 || writes[0].x != 16 || leafBlockDistance(SurfaceBlockByID(writes[0].blockID)) != 1 {
		t.Fatalf("writes = %v, want one distance=1 leaf write in the neighboring chunk", writes)
	}
	if got := leafBlockDistance(neighbor.BlockAt(16, 64, 8)); got != 7 {
		t.Fatalf("neighbor terrain snapshot distance = %d, want unchanged 7", got)
	}
}

func TestTreeLeafVinesCrossChunkBoundary(t *testing.T) {
	source := NewGeneratedChunk(0, 0, -64, 384)
	neighbor := NewGeneratedChunk(1, 0, -64, 384)
	wall := SurfaceBlock{Name: "minecraft:stone"}
	source.SetBlock(15, 64, 8, SurfaceBlock{Name: "minecraft:oak_leaves"})
	neighbor.SetBlock(16, 62, 8, wall)
	world := f32WorldgenFeatureWorldWithNeighbor(t, source, neighbor)
	var writes []compactFeatureWrite
	source.captureCompact = &writes
	configuration := treeConfiguration{decorators: []treeDecorator{{
		kind: "minecraft:leave_vine", probability: 1,
	}}}
	var router Router
	router.applyTreeDecorators(source, world, newLegacyRandom(1), configuration, 15, 64, 8, 1,
		[]featurePosition{{x: 15, y: 64, z: 8}})
	var captured int
	for _, write := range writes {
		if write.x == 16 && write.z == 8 && SurfaceBlockByID(write.blockID).Name == "minecraft:vine" {
			captured++
		}
	}
	if captured != 2 {
		t.Fatalf("captured %d vines in neighboring chunk, want 2", captured)
	}
	for _, y := range []int{63, 64} {
		if got := world.BlockAt(16, y, 8); !got.Equal(vineState("west")) {
			t.Fatalf("neighbor block at y=%d = %v, want west-facing vine", y, got)
		}
	}
	if got := world.BlockAt(16, 62, 8); !got.Equal(wall) {
		t.Fatalf("neighbor obstruction = %v, want %v", got, wall)
	}
}

func TestTreeLeafDistanceStopsAtPlacementBounds(t *testing.T) {
	chunk := NewGeneratedChunk(0, 0, -64, 384)
	log := SurfaceBlock{Name: "minecraft:oak_log"}
	leaf := SurfaceBlock{Name: "minecraft:oak_leaves", Properties: map[string]string{
		"distance": "7", "persistent": "false", "waterlogged": "false",
	}}
	positions := []featurePosition{{x: 6, y: 64, z: 8}, {x: 7, y: 64, z: 8}, {x: 8, y: 64, z: 8}, {x: 9, y: 64, z: 8}}
	chunk.SetBlock(5, 64, 8, log)
	for _, pos := range positions {
		chunk.SetBlock(pos.x, pos.y, pos.z, leaf)
	}
	finishTreePlacement(chunk, nil, []featurePosition{{x: 5, y: 64, z: 8}}, positions[:3], positions[1:2])
	for i, want := range []int{1, 7, 7, 7} {
		pos := positions[i]
		if got := leafBlockDistance(chunk.BlockAt(pos.x, pos.y, pos.z)); got != want {
			t.Errorf("leaf %v distance = %d, want %d", pos, got, want)
		}
	}
	leaf = chunk.BlockAt(7, 64, 8)
	finishTreePlacement(chunk, nil, []featurePosition{{x: 5, y: 64, z: 8}}, positions[:3], nil)
	if got := leafBlockDistance(chunk.BlockAt(8, 64, 8)); got != 3 {
		t.Errorf("leaf inside the box distance = %d, want 3", got)
	}
	if got := leafBlockDistance(chunk.BlockAt(9, 64, 8)); got != 7 {
		t.Errorf("leaf outside the box distance = %d, want 7", got)
	}
	if got := leafBlockDistance(leaf); got != 7 {
		t.Errorf("original leaf state was mutated: distance = %d, want 7", got)
	}
}

func TestTreeVineEdgeDropsUnsupportedFace(t *testing.T) {
	chunk := NewGeneratedChunk(0, 0, -64, 384)
	log := featurePosition{x: 8, y: 64, z: 8}
	vine := featurePosition{x: 9, y: 64, z: 8}
	chunk.SetBlock(log.x, log.y, log.z, SurfaceBlock{Name: "minecraft:oak_log"})
	state := vineState("west")
	state.Properties["north"] = "true"
	chunk.SetBlock(vine.x, vine.y, vine.z, state)
	finishTreePlacement(chunk, nil, []featurePosition{log}, nil, []featurePosition{vine})
	if got := chunk.BlockAt(vine.x, vine.y, vine.z); !got.Equal(vineState("west")) {
		t.Errorf("vine = %v, want only the supported west face", got)
	}
	chunk.SetBlock(log.x, log.y, log.z, SurfaceBlock{Name: "minecraft:stone_slab", Properties: map[string]string{
		"type": "top", "waterlogged": "false",
	}})
	finishTreePlacement(chunk, nil, nil, []featurePosition{log}, []featurePosition{vine})
	if got := chunk.BlockAt(vine.x, vine.y, vine.z); !got.IsAir() {
		t.Errorf("unsupported vine = %v, want air", got)
	}
}

func TestVinesFeatureChecksNeighborInVanillaOrderWithoutRandom(t *testing.T) {
	source := NewGeneratedChunk(0, 0, -64, 384)
	neighbor := NewGeneratedChunk(1, 0, -64, 384)
	world := f32WorldgenFeatureWorldWithNeighbor(t, source, neighbor)
	stone := SurfaceBlock{Name: "minecraft:stone"}
	source.SetBlock(15, 63, 8, stone)
	source.SetBlock(15, 64, 7, SurfaceBlock{Name: "minecraft:short_grass"})
	neighbor.SetBlock(16, 64, 8, stone)
	router := &Router{}
	random := newLegacyRandom(42)
	wantRandom := newLegacyRandom(42)
	feature := extraFeature{kind: "minecraft:vines"}

	router.placeExtra(source, world, random, feature, 15, 64, 8)
	if got := source.BlockAt(15, 64, 8); !got.Equal(vineState("east")) {
		t.Fatalf("vine = %v, want east face supported by the neighboring chunk", got)
	}
	source.SetBlock(15, 64, 8, SurfaceBlock{Name: "minecraft:air"})
	source.SetBlock(15, 65, 8, stone)
	router.placeExtra(source, world, random, feature, 15, 64, 8)
	if got := source.BlockAt(15, 64, 8); !got.Equal(vineState("up")) {
		t.Fatalf("vine = %v, want the ceiling to take priority over the east wall", got)
	}
	router.placeExtra(source, world, random, feature, 10, 64, 10)
	if got := source.BlockAt(10, 64, 10); !got.IsAir() {
		t.Fatalf("unsupported position = %v, want air", got)
	}
	if got, want := random.nextInt(), wantRandom.nextInt(); got != want {
		t.Fatalf("next random value = %d, want %d", got, want)
	}
}
