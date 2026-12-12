//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"strings"
	"testing"
)

// f30WorldgenJigsawDefinition 复制一个结构定义并关闭子片段展开，只验证
// 起点位置（Size=0 时 expandJigsawStart 不会从普通池追加子片段）。
func f30WorldgenJigsawDefinition(t *testing.T, runtime *structureRuntime, name string) structureDefinition {
	t.Helper()
	def, ok := runtime.defs[name]
	if !ok {
		t.Fatalf("缺少结构定义 %s", name)
	}
	def.Size = 0
	return def
}

// TestF30WorldgenAncientCityStartAnchor 校验 ancient_city 的
// start_jigsaw_name=minecraft:city_anchor 被用于锚定起点：city_anchor 的
// 世界坐标必须等于结构生成点 (chunkMinX, start_height, chunkMinZ)。
// 原版依据：JigsawPlacement.addPieces 在 start_jigsaw_name 存在时把起点
// 模板按该 jigsaw 方块对准生成点；ancient_city 的 start_height 是 absolute
// -27，因此 anchor 必须落在 y=-27，而不是模板最小角或再高 24 格。
func TestF30WorldgenAncientCityStartAnchor(t *testing.T) {
	runtime, err := loadStructureRuntime()
	if err != nil {
		t.Fatal(err)
	}
	def := f30WorldgenJigsawDefinition(t, runtime, "minecraft:ancient_city")
	if def.StartJigsawName != "minecraft:city_anchor" {
		t.Fatalf("ancient_city start_jigsaw_name = %q", def.StartJigsawName)
	}
	router := mustRouter(t, 4321)
	// 先确认官方 city_center 模板确实带有命名 jigsaw，避免数据缺失时测试
	// 只验证了一个空锚点。
	raw, err := runtime.data.ParsedTemplate("minecraft:ancient_city/city_center/city_center_1")
	if err != nil {
		t.Fatal(err)
	}
	if anchor, ok := jigsawStartAnchorOffset(raw, rotateNone, def.StartJigsawName); !ok || anchor == ([3]int{}) {
		t.Fatalf("city_center_1 没有可用的 %s jigsaw：anchor=%v ok=%v", def.StartJigsawName, anchor, ok)
	}
	for _, origin := range [][2]int{{3, -2}, {-5, 7}, {0, 0}} {
		for seed := int64(0); seed < 4; seed++ {
			start := runtime.buildStructure(def, seed, origin[0], origin[1], origin[0], origin[1], router)
			if start == nil || len(start.pieces) == 0 {
				t.Fatalf("ancient_city 起点未生成：origin=%v seed=%d", origin, seed)
			}
			piece := start.pieces[0]
			if piece.template == nil {
				t.Fatal("ancient_city 起点片段缺少模板")
			}
			anchor, ok := jigsawStartAnchorOffset(piece.template, piece.rotation, def.StartJigsawName)
			if !ok {
				t.Fatalf("起点模板旋转 %v 后找不到 city_anchor", piece.rotation)
			}
			got := [3]int{
				piece.position[0] + anchor[0],
				piece.position[1] + anchor[1],
				piece.position[2] + anchor[2],
			}
			want := [3]int{
				origin[0] * 16,
				runtime.startHeight(router, def, origin[0]*16, origin[1]*16),
				origin[1] * 16,
			}
			if got != want {
				t.Fatalf("seed=%d origin=%v：city_anchor=%v，生成点应为 %v（片段 position=%v rotation=%v anchor=%v）",
					seed, origin, got, want, piece.position, piece.rotation, anchor)
			}
		}
	}
}

// TestF30WorldgenTrialChamberPoolAliases 校验 trial_chambers 的 pool_aliases：
// 四个 spawner/contents/* 别名都要解析成真实模板池，random_group 要让
// ranged 与 slow_ranged 选中同一种骷髅变体；并且带别名的连接展开必须真的
// 生成 spawner/ranged/* 片段，而移除别名后同一连接点不再生成。
func TestF30WorldgenTrialChamberPoolAliases(t *testing.T) {
	runtime, err := loadStructureRuntime()
	if err != nil {
		t.Fatal(err)
	}
	def, ok := runtime.defs["minecraft:trial_chambers"]
	if !ok {
		t.Fatal("缺少 minecraft:trial_chambers 结构定义")
	}
	if len(def.PoolAliases) != 3 {
		t.Fatalf("trial_chambers pool_aliases 解析出 %d 条，want 3（random_group + 2 个 random）", len(def.PoolAliases))
	}
	aliases := resolveStructurePoolAliases(def, newLegacyRandom(4321))
	aliasPrefix := "minecraft:trial_chambers/spawner/contents/"
	names := []string{"ranged", "slow_ranged", "melee", "small_melee"}
	for _, name := range names {
		target, ok := aliases[aliasPrefix+name]
		if !ok {
			t.Fatalf("别名 %s 没有解析结果：%v", name, aliases)
		}
		if pool, err := runtime.pool(target); err != nil || pool == nil {
			t.Fatalf("别名 %s 的目标池 %q 不存在（err=%v）", name, target, err)
		}
	}
	ranged := aliases[aliasPrefix+"ranged"]
	slowRanged := aliases[aliasPrefix+"slow_ranged"]
	if strings.TrimPrefix(ranged, "minecraft:trial_chambers/spawner/ranged/") !=
		strings.TrimPrefix(slowRanged, "minecraft:trial_chambers/spawner/slow_ranged/") {
		t.Fatalf("random_group 未让 ranged/slow_ranged 使用同一变体：%q vs %q", ranged, slowRanged)
	}

	router := mustRouter(t, 4321)
	connectorLocation := "minecraft:trial_chambers/spawner/connectors/ranged"
	connector, err := runtime.data.ParsedTemplate(connectorLocation)
	if err != nil {
		t.Fatal(err)
	}
	element := templatePoolElementDef{
		Type:       "minecraft:single_pool_element",
		Location:   connectorLocation,
		Projection: "rigid",
	}
	piece := makeJigsawPiece(runtime, element, connector, 0, -30, 0, rotateNone)
	expandDef := def
	expandDef.Size = 1
	start := &structureStart{pieces: []structurePiece{piece}}
	runtime.expandJigsawStart(expandDef, piece, start, newLegacyRandom(1), router, "")
	spawnerPiece := false
	for _, child := range start.pieces[1:] {
		if strings.HasPrefix(child.templateName, "minecraft:trial_chambers/spawner/ranged/") {
			spawnerPiece = true
		}
	}
	if !spawnerPiece {
		t.Fatalf("别名展开没有生成 spawner/ranged/* 片段：%v", f30WorldgenPieceNames(start.pieces))
	}

	// 对照：同样的连接点在没有 pool_aliases 时找不到 contents/ranged 池，
	// 不应展开任何子片段。
	withoutAliases := expandDef
	withoutAliases.PoolAliases = nil
	startWithout := &structureStart{pieces: []structurePiece{piece}}
	runtime.expandJigsawStart(withoutAliases, piece, startWithout, newLegacyRandom(1), router, "")
	if len(startWithout.pieces) != 1 {
		t.Fatalf("移除 pool_aliases 后仍展开了 %d 个子片段：%v",
			len(startWithout.pieces)-1, f30WorldgenPieceNames(startWithout.pieces))
	}
}

func f30WorldgenPieceNames(pieces []structurePiece) []string {
	names := make([]string, 0, len(pieces))
	for _, piece := range pieces {
		names = append(names, piece.templateName)
	}
	return names
}

// TestF30WorldgenJigsawStartHeightProvider 校验 absolute/uniform start_height
// 直接作为生成点：项目投影路径仍使用 getFirstFreeHeight 的 +1，但
// trial_chambers（uniform -40..-20）和 bastion_remnant（absolute 33）没有
// 高度图投影，不能再额外 +1。
func TestF30WorldgenJigsawStartHeightProvider(t *testing.T) {
	runtime, err := loadStructureRuntime()
	if err != nil {
		t.Fatal(err)
	}
	router := mustRouter(t, 4321)
	cases := []struct {
		name    string
		originX int
		originZ int
	}{
		{"minecraft:trial_chambers", 3, -2},
		{"minecraft:bastion_remnant", -5, 7},
	}
	for _, c := range cases {
		def := f30WorldgenJigsawDefinition(t, runtime, c.name)
		if def.ProjectStart != "" {
			t.Fatalf("%s 不应有 project_start_to_heightmap", c.name)
		}
		wantY := runtime.startHeight(router, def, c.originX*16, c.originZ*16)
		start := runtime.buildStructure(def, 4321, c.originX, c.originZ, c.originX, c.originZ, router)
		if start == nil || len(start.pieces) == 0 {
			t.Fatalf("%s 起点未生成", c.name)
		}
		if got := start.pieces[0].origin[1]; got != wantY {
			t.Fatalf("%s 起点 y=%d，HeightProvider 采样值应为 %d（absolute/uniform 不额外 +1）",
				c.name, got, wantY)
		}
	}
}

// f30WorldgenRuinedPortalBoundaryTemplate 构造 5 格宽的单层模板：石头、石头、
// 石头、火把、石头。用于把不同世界方块放在同一模板目标位置，验证放置后的
// protected_blocks / lava_submerged 边界。
func f30WorldgenRuinedPortalBoundaryTemplate() *structureTemplate {
	return &structureTemplate{
		Size: [3]int{5, 1, 1},
		Palette: []SurfaceBlock{
			{Name: "minecraft:stone_bricks"},
			{Name: "minecraft:torch"},
		},
		Blocks: []templateBlock{
			{Pos: [3]int{0, 0, 0}, State: 0},
			{Pos: [3]int{1, 0, 0}, State: 0},
			{Pos: [3]int{2, 0, 0}, State: 0},
			{Pos: [3]int{3, 0, 0}, State: 1},
			{Pos: [3]int{4, 0, 0}, State: 0},
		},
	}
}

// TestF30WorldgenRuinedPortalNonAirProcessorBoundaries 校验废弃传送门的
// ProtectedBlockProcessor 与 LavaSubmergedBlockProcessor 对非空气模板方块
// 同样生效：bedrock/chest 不被覆盖，火把这类非完整方块不把岩浆替换掉，
// 普通石头和完整石砖仍可正常覆盖地形/岩浆。原版这两个处理器位于
// RuleProcessor/BlockAgeProcessor 之后，之前 gmcs 只在 air pocket 挖空时
// 检查边界，普通模板方块会直接覆盖 protected 方块与岩浆。
func TestF30WorldgenRuinedPortalNonAirProcessorBoundaries(t *testing.T) {
	router := mustRouter(t, 4321)
	chunk := NewGeneratedChunk(0, 0, 0, 64)
	stone := SurfaceBlock{Name: "minecraft:stone"}
	bedrock := SurfaceBlock{Name: "minecraft:bedrock"}
	lava := SurfaceBlock{Name: "minecraft:lava"}
	chest := SurfaceBlock{Name: "minecraft:chest"}
	for x, state := range []SurfaceBlock{stone, bedrock, lava, lava, chest} {
		chunk.SetBlock(x, 0, 0, state)
	}
	piece := structurePiece{
		origin:       [3]int{0, 0, 0},
		template:     f30WorldgenRuinedPortalBoundaryTemplate(),
		ruinedPortal: &ruinedPortalPostProcess{},
	}
	router.placeStructurePieces(chunk, []structurePiece{piece}, nil, newLegacyRandom(1), nil, true)

	if got := chunk.BlockAt(0, 0, 0); got.Name != "minecraft:stone_bricks" {
		t.Fatalf("普通石头位置被放置为 %q，want minecraft:stone_bricks", got.Name)
	}
	if got := chunk.BlockAt(1, 0, 0); got.Name != "minecraft:bedrock" {
		t.Fatalf("protected bedrock 被覆盖为 %q", got.Name)
	}
	if got := chunk.BlockAt(2, 0, 0); got.Name != "minecraft:stone_bricks" {
		t.Fatalf("完整石砖应能覆盖岩浆，实际 %q", got.Name)
	}
	if got := chunk.BlockAt(3, 0, 0); !got.IsLava() {
		t.Fatalf("火把不应替换岩浆，实际 %q", got.Name)
	}
	if got := chunk.BlockAt(4, 0, 0); got.Name != "minecraft:chest" {
		t.Fatalf("protected chest 被覆盖为 %q", got.Name)
	}
}

// TestF30WorldgenMansionRoomGrid 校验林地府邸从单个随机房间改为官方 1x1
// 房间的 3×3 网格：9 个片段、7 格间距、每个片段使用 woodland_mansion/1x1_*
// 模板且互不重叠。原版 WoodlandMansionPieces 的房间/走廊/楼梯递归仍未移植，
// 这里锁定当前近似实现的布局约束。
func TestF30WorldgenMansionRoomGrid(t *testing.T) {
	runtime, err := loadStructureRuntime()
	if err != nil {
		t.Fatal(err)
	}
	router := mustRouter(t, 4321)
	start := runtime.buildWoodlandMansion(4321, 0, 0, router)
	if start == nil {
		t.Fatal("林地府邸未生成")
	}
	const grid = 3
	const roomStride = 7
	if len(start.pieces) != grid*grid {
		t.Fatalf("林地府邸房间数 = %d，want %d", len(start.pieces), grid*grid)
	}
	baseX, baseZ := 8, 8
	seen := make(map[[2]int]bool)
	for _, piece := range start.pieces {
		if !strings.HasPrefix(piece.name, "minecraft:woodland_mansion/1x1_") {
			t.Fatalf("林地府邸片段使用了非 1x1 房间模板：%q", piece.name)
		}
		if piece.template == nil {
			t.Fatalf("%q 缺少模板", piece.name)
		}
		size := transformedSize(piece.template.Size, piece.rotation)
		if size[0] != roomStride || size[2] != roomStride {
			t.Fatalf("%q 旋转后占地 %v，want %dx%d", piece.name, size, roomStride, roomStride)
		}
		dx, dz := piece.origin[0]-baseX, piece.origin[2]-baseZ
		if dx%roomStride != 0 || dz%roomStride != 0 {
			t.Fatalf("%q origin=%v 不在 %d 格房间网格上", piece.name, piece.origin, roomStride)
		}
		cell := [2]int{dx / roomStride, dz / roomStride}
		if cell[0] < 0 || cell[0] >= grid || cell[1] < 0 || cell[1] >= grid {
			t.Fatalf("%q 房间单元格 %v 越界", piece.name, cell)
		}
		if seen[cell] {
			t.Fatalf("房间单元格 %v 被重复占用（%q origin=%v）", cell, piece.name, piece.origin)
		}
		seen[cell] = true
	}
	if len(seen) != grid*grid {
		t.Fatalf("房间单元格覆盖 %d 个，want %d", len(seen), grid*grid)
	}
	again := runtime.buildWoodlandMansion(4321, 0, 0, router)
	if again == nil || len(again.pieces) != len(start.pieces) {
		t.Fatal("林地府邸布局不稳定：两次构建片段数不同")
	}
	for index := range start.pieces {
		if start.pieces[index].name != again.pieces[index].name ||
			start.pieces[index].origin != again.pieces[index].origin ||
			start.pieces[index].rotation != again.pieces[index].rotation {
			t.Fatalf("林地府邸布局不稳定：片段 %d 两次构建不同", index)
		}
	}
}
