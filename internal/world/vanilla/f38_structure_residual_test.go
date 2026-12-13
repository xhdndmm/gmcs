//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"strings"
	"testing"
)

// f38StructBlocksNamed 统计一个片段里指定方块名的放置数。
func f38StructBlocksNamed(piece structurePiece, name string) int {
	count := 0
	for _, block := range piece.blocks {
		if block.state.Name == name {
			count++
		}
	}
	return count
}

// f38StructStartBlocksNamed 统计整个结构起点里指定方块名的放置数。
func f38StructStartBlocksNamed(start *structureStart, name string) int {
	count := 0
	for _, piece := range start.pieces {
		count += f38StructBlocksNamed(piece, name)
	}
	return count
}

// f38StructListElement 在一个模板池里找到第一个 list_pool_element。
// 1.21.11 只有 pillager_outpost/towers 与 ancient_city/structures 使用它。
func f38StructListElement(t *testing.T, runtime *structureRuntime, poolName string) templatePoolElementDef {
	t.Helper()
	pool, err := runtime.pool(poolName)
	if err != nil {
		t.Fatalf("解析模板池 %s 失败：%v", poolName, err)
	}
	if pool == nil {
		t.Fatalf("缺少模板池 %s", poolName)
	}
	for _, entry := range pool.Elements {
		if isListPoolElement(entry.Element) {
			return entry.Element
		}
	}
	t.Fatalf("模板池 %s 缺少 list_pool_element", poolName)
	return templatePoolElementDef{}
}

// TestF38StructPillagerOutpostTowerList 校验掠夺者前哨站的
// list_pool_element 会展开成 watchtower 与 watchtower_overgrown 两个片段，
// 并且实际起点包含瞭望塔。修复前 list 子元素被直接丢弃，前哨站只有
// base_plate，没有塔。
func TestF38StructPillagerOutpostTowerList(t *testing.T) {
	runtime, err := loadStructureRuntime()
	if err != nil {
		t.Fatal(err)
	}
	list := f38StructListElement(t, runtime, "minecraft:pillager_outpost/towers")
	if len(list.Elements) != 2 {
		t.Fatalf("前哨站瞭望塔 list 子元素数=%d, want 2", len(list.Elements))
	}
	pieces := runtime.jigsawElementPiecesAtBox(list, [3]int{0, 100, 0}, rotateNone)
	if len(pieces) != 2 {
		t.Fatalf("瞭望塔 list 展开片段数=%d, want 2", len(pieces))
	}
	wantNames := []string{
		"minecraft:pillager_outpost/watchtower",
		"minecraft:pillager_outpost/watchtower_overgrown",
	}
	for index, piece := range pieces {
		if piece.templateName != wantNames[index] {
			t.Fatalf("瞭望塔片段 %d 模板=%q, want %q", index, piece.templateName, wantNames[index])
		}
		if piece.template == nil || len(piece.template.Blocks) == 0 {
			t.Fatalf("瞭望塔片段 %d 没有解析出模板方块", index)
		}
	}
	if pieces[1].processors != "minecraft:outpost_rot" {
		t.Fatalf("watchtower_overgrown processor=%q, want minecraft:outpost_rot", pieces[1].processors)
	}

	router := mustRouter(t, 4321)
	def, ok := runtime.defs["minecraft:pillager_outpost"]
	if !ok {
		t.Fatal("缺少 minecraft:pillager_outpost 定义")
	}
	start := runtime.buildStructure(def, 4321, 0, 0, 0, 0, router)
	if start == nil || len(start.pieces) == 0 {
		t.Fatal("掠夺者前哨站起点未生成")
	}
	foundTower := false
	for _, piece := range start.pieces {
		if strings.HasPrefix(piece.templateName, "minecraft:pillager_outpost/watchtower") {
			foundTower = true
			break
		}
	}
	if !foundTower {
		t.Fatal("前哨站起点没有瞭望塔片段")
	}
}

// TestF38StructAncientCityCampList 校验远古城市的 structures 池会把
// camp_1/camp_2/camp_3 三个 list 子元素物化。修复前整个池解析失败，
// 城市中心与城墙之外没有任何 structure 房间。
func TestF38StructAncientCityCampList(t *testing.T) {
	runtime, err := loadStructureRuntime()
	if err != nil {
		t.Fatal(err)
	}
	list := f38StructListElement(t, runtime, "minecraft:ancient_city/structures")
	if len(list.Elements) != 3 {
		t.Fatalf("远古城市 structures list 子元素数=%d, want 3", len(list.Elements))
	}
	pieces := runtime.jigsawElementPiecesAtBox(list, [3]int{0, -27, 0}, rotateNone)
	if len(pieces) != 3 {
		t.Fatalf("远古城市 structures list 展开片段数=%d, want 3", len(pieces))
	}
	wantNames := []string{
		"minecraft:ancient_city/structures/camp_1",
		"minecraft:ancient_city/structures/camp_2",
		"minecraft:ancient_city/structures/camp_3",
	}
	for index, piece := range pieces {
		want := wantNames[index]
		if piece.templateName != want {
			t.Fatalf("远古城市片段 %d 模板=%q, want %q", index, piece.templateName, want)
		}
		if piece.template == nil || len(piece.template.Blocks) == 0 {
			t.Fatalf("远古城市片段 %d 没有解析出模板方块", index)
		}
		if piece.processors != "minecraft:ancient_city_generic_degradation" {
			t.Fatalf("远古城市片段 %d processor=%q", index, piece.processors)
		}
	}
}

// TestF38StructOceanMonumentRooms 校验海底神殿包含核心房间与四个翼房，
// 五个箱子都使用 monument 战利品表，并保留海晶灯/金块/湿海绵。修复前
// 只有一个中空海晶石盒子和一个箱子。
func TestF38StructOceanMonumentRooms(t *testing.T) {
	runtime, err := loadStructureRuntime()
	if err != nil {
		t.Fatal(err)
	}
	router := mustRouter(t, 4321)
	start := runtime.buildOceanMonument(4321, 0, 0, router)
	if start == nil {
		t.Fatal("海底神殿未生成")
	}
	if len(start.pieces) != 6 {
		t.Fatalf("海底神殿片段数=%d, want 6（外壳 + 核心 + 4 翼房）", len(start.pieces))
	}
	if start.pieces[0].name != "minecraft:ocean_monument" {
		t.Fatalf("海底神殿首片段=%q", start.pieces[0].name)
	}
	wantY := runtime.projectStartHeight(router, "OCEAN_FLOOR_WG", 8, 8)
	if start.pieces[0].origin[1] != wantY {
		t.Fatalf("海底神殿起点 y=%d, want %d", start.pieces[0].origin[1], wantY)
	}
	coreCount, wingCount := 0, 0
	for _, piece := range start.pieces {
		switch piece.name {
		case "minecraft:ocean_monument/core":
			coreCount++
		case "minecraft:ocean_monument/wing":
			wingCount++
		}
	}
	if coreCount != 1 || wingCount != 4 {
		t.Fatalf("海底神殿核心=%d 翼房=%d, want 1/4", coreCount, wingCount)
	}
	chests := 0
	for _, piece := range start.pieces {
		for _, block := range piece.blocks {
			if block.state.Name != "minecraft:chest" {
				continue
			}
			chests++
			if block.entity == nil || block.entity.LootTable != "minecraft:chests/monument" {
				t.Fatalf("海底神殿箱子 %v 的战利品表=%+v", block.pos, block.entity)
			}
		}
	}
	if chests != 5 {
		t.Fatalf("海底神殿箱子数=%d, want 5", chests)
	}
	if lanterns := f38StructStartBlocksNamed(start, "minecraft:sea_lantern"); lanterns != 12 {
		t.Fatalf("海底神殿海晶灯数=%d, want 12", lanterns)
	}
	if gold := f38StructStartBlocksNamed(start, "minecraft:gold_block"); gold != 8 {
		t.Fatalf("海底神殿金块数=%d, want 8", gold)
	}
	if sponges := f38StructStartBlocksNamed(start, "minecraft:wet_sponge"); sponges != 4 {
		t.Fatalf("海底神殿湿海绵数=%d, want 4", sponges)
	}
	again := runtime.buildOceanMonument(4321, 0, 0, router)
	if again == nil || len(again.pieces) != len(start.pieces) {
		t.Fatal("海底神殿布局不稳定：两次片段数不同")
	}
	for index := range start.pieces {
		if start.pieces[index].name != again.pieces[index].name ||
			start.pieces[index].origin != again.pieces[index].origin ||
			len(start.pieces[index].blocks) != len(again.pieces[index].blocks) {
			t.Fatalf("海底神殿片段 %d 两次构建不同", index)
		}
	}
}

// TestF38StructDesertPyramidTreasure 校验沙漠神殿的地下宝藏室：四个角落
// 箱子、中央 9 个 TNT、两层压力板与橙/蓝陶瓦纹样。修复前只有一个地表
// 箱子，没有隐藏宝藏室和陷阱。
func TestF38StructDesertPyramidTreasure(t *testing.T) {
	runtime, err := loadStructureRuntime()
	if err != nil {
		t.Fatal(err)
	}
	router := mustRouter(t, 4321)
	start := runtime.buildDesertPyramid(4321, 0, 0, router)
	if start == nil || len(start.pieces) != 1 {
		t.Fatalf("沙漠神殿片段=%+v", start)
	}
	piece := start.pieces[0]
	wantY := runtime.projectStartHeight(router, "WORLD_SURFACE_WG", 8, 8)
	if piece.origin[1] != wantY {
		t.Fatalf("沙漠神殿起点 y=%d, want %d", piece.origin[1], wantY)
	}
	chests := 0
	for _, block := range piece.blocks {
		if block.state.Name != "minecraft:chest" {
			continue
		}
		chests++
		if block.entity == nil || block.entity.LootTable != "minecraft:chests/desert_pyramid" {
			t.Fatalf("沙漠神殿箱子 %v 的战利品表=%+v", block.pos, block.entity)
		}
	}
	if chests != 4 {
		t.Fatalf("沙漠神殿箱子数=%d, want 4", chests)
	}
	if tnt := f38StructBlocksNamed(piece, "minecraft:tnt"); tnt != 9 {
		t.Fatalf("沙漠神殿 TNT 数=%d, want 9", tnt)
	}
	if plates := f38StructBlocksNamed(piece, "minecraft:stone_pressure_plate"); plates != 2 {
		t.Fatalf("沙漠神殿压力板数=%d, want 2", plates)
	}
	if orange := f38StructBlocksNamed(piece, "minecraft:orange_terracotta"); orange == 0 {
		t.Fatal("沙漠神殿缺少橙色陶瓦纹样")
	}
	if blue := f38StructBlocksNamed(piece, "minecraft:blue_terracotta"); blue == 0 {
		t.Fatal("沙漠神殿缺少蓝色陶瓦纹样")
	}
	again := runtime.buildDesertPyramid(4321, 0, 0, router)
	if again == nil || len(again.pieces) != 1 || len(again.pieces[0].blocks) != len(piece.blocks) {
		t.Fatal("沙漠神殿布局不稳定：两次方块数不同")
	}
}

// TestF38StructSwampHutRaisedHut 校验沼泽小屋是 7×7 抬升木屋：四角
// 4 格栅栏腿、49 格云杉地板、炼药锅/工作台/花盆，并且不再生成矿洞箱子。
func TestF38StructSwampHutRaisedHut(t *testing.T) {
	runtime, err := loadStructureRuntime()
	if err != nil {
		t.Fatal(err)
	}
	router := mustRouter(t, 4321)
	start := runtime.buildSwampHut(4321, 0, 0, router)
	if start == nil || len(start.pieces) != 1 {
		t.Fatalf("沼泽小屋片段=%+v", start)
	}
	piece := start.pieces[0]
	wantY := runtime.projectStartHeight(router, "WORLD_SURFACE_WG", 8, 8)
	if piece.origin[1] != wantY {
		t.Fatalf("沼泽小屋起点 y=%d, want %d", piece.origin[1], wantY)
	}
	if piece.size != [3]int{7, 13, 7} {
		t.Fatalf("沼泽小屋尺寸=%v, want [7 13 7]", piece.size)
	}
	if legs := f38StructBlocksNamed(piece, "minecraft:spruce_fence"); legs != 16 {
		t.Fatalf("沼泽小屋栅栏腿=%d, want 16", legs)
	}
	floorY := piece.origin[1] + 4
	floor := 0
	for _, block := range piece.blocks {
		if block.state.Name == "minecraft:spruce_planks" && block.pos[1] == floorY {
			floor++
		}
	}
	if floor != 49 {
		t.Fatalf("沼泽小屋 %d 层云杉地板=%d, want 49", floorY, floor)
	}
	if tables := f38StructBlocksNamed(piece, "minecraft:crafting_table"); tables != 1 {
		t.Fatalf("沼泽小屋工作台=%d, want 1", tables)
	}
	if cauldrons := f38StructBlocksNamed(piece, "minecraft:cauldron"); cauldrons != 1 {
		t.Fatalf("沼泽小屋炼药锅=%d, want 1", cauldrons)
	}
	if pots := f38StructBlocksNamed(piece, "minecraft:flower_pot"); pots != 1 {
		t.Fatalf("沼泽小屋花盆=%d, want 1", pots)
	}
	if chests := f38StructBlocksNamed(piece, "minecraft:chest"); chests != 0 {
		t.Fatalf("沼泽小屋不应生成箱子，实际=%d", chests)
	}
}

// TestF38StructVillageHousePools 审计五种村庄的房屋池：每池都能解析，
// 且非空元素都指向本群系的 village/<biome>/houses 模板。村庄房屋本身
// 已由通用 jigsaw 展开实现，本用例锁定其数据入口未被结构池修复破坏。
func TestF38StructVillageHousePools(t *testing.T) {
	runtime, err := loadStructureRuntime()
	if err != nil {
		t.Fatal(err)
	}
	for _, biome := range []string{"plains", "desert", "savanna", "snowy", "taiga"} {
		poolName := "minecraft:village/" + biome + "/houses"
		pool, err := runtime.pool(poolName)
		if err != nil {
			t.Fatalf("解析 %s 失败：%v", poolName, err)
		}
		if pool == nil {
			t.Fatalf("缺少模板池 %s", poolName)
		}
		houses := 0
		for _, entry := range pool.Elements {
			if isEmptyPoolElement(entry.Element) {
				continue
			}
			if !isSinglePoolElement(entry.Element) {
				t.Fatalf("%s 出现非 single/legacy 房屋元素 %q", poolName, entry.Element.Type)
			}
			prefix := "minecraft:village/" + biome + "/houses/"
			if !strings.HasPrefix(entry.Element.Location, prefix) {
				t.Fatalf("%s 房屋模板=%q, want 前缀 %q", poolName, entry.Element.Location, prefix)
			}
			houses++
		}
		if houses < 20 {
			t.Fatalf("%s 房屋元素数=%d, want >=20", poolName, houses)
		}
	}
}
