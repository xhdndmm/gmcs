//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// 本文件验证结构 start 的磁盘缓存在“服务器重启”后仍然可用，而不是只验证同一
// 进程内 save→load（structures_test.go 的 TestStructureStartStoreRoundTrip）：
//   - 重启：清空进程内 start 缓存 / 换成新的 store 实例后，从磁盘读回的
//     pieces、模板、旋转、origin、groundLevelDelta、方块与方块实体必须与首次
//     生成时完全一致；
//   - 驱逐：内存缓存超过 structureStartCacheLimit 后，被驱逐的条目仍能从磁盘
//     完整读回；
//   - 重复：同一 key 再次 save 是覆盖语义，不会产生重复 piece，也不会写坏文件；
//   - 不可用目录：空目录/普通文件占位/未配置目录时 load 返回未命中而不是 panic。
//
// 崩溃现场（临时文件残留、文件截断）由 structure_store_crash_test.go 覆盖，
// 两者互不重叠。

// restartTestTemplate 是重启测试使用的官方结构模板：trial_chambers 的储物桶
// 模板体积小且带战利品表（LootTable），因此物化后仍有方块实体可验证。
const restartTestTemplate = "minecraft:trial_chambers/decor/barrel"

// restartTestRuntime 返回配置了独立磁盘目录的共享结构运行时及其目录。
// 该运行时是包级单例，测试结束必须恢复：清空 start 缓存并关闭持久化，
// 否则会影响同包其它结构测试。
func restartTestRuntime(t *testing.T) (*structureRuntime, string) {
	t.Helper()
	runtime, err := loadStructureRuntime()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	runtime.SetStructureCacheDir(dir)
	t.Cleanup(func() {
		runtime.SetStructureCacheDir("")
		clearStructureStartCache(t, runtime)
	})
	return runtime, dir
}

// clearStructureStartCache 清空进程内结构 start 缓存，等价于重启后内存里什么都没有。
func clearStructureStartCache(t *testing.T, runtime *structureRuntime) {
	t.Helper()
	runtime.cacheMu.Lock()
	defer runtime.cacheMu.Unlock()
	clear(runtime.cache)
	runtime.cacheOrder = runtime.cacheOrder[:0]
}

// newRestartStore 返回指向同一磁盘目录、但没有任何内存状态的新 store，
// 用来模拟重启后的新进程（只保留磁盘内容）。
func newRestartStore(dir string) *structureStartStore {
	return &structureStartStore{dir: dir}
}

// restartTestDedicatedStart 用专用生成器构造一个要塞 start。
// 要塞是专用生成器路径（template 为 nil），pieces 里直接包含绝对坐标方块，
// 并且固定带有战利品箱（stronghold_corridor / crossing / library）与
// 银鱼刷怪笼，因此能覆盖 blocks + 方块实体 + 战利品的持久化。
func restartTestDedicatedStart(t *testing.T, runtime *structureRuntime) *structureStart {
	t.Helper()
	if _, ok := runtime.defs["minecraft:stronghold"]; !ok {
		t.Fatal("缺少要塞结构定义")
	}
	start := runtime.buildStronghold(4321, 0, 0, nil)
	if start == nil || len(start.pieces) == 0 {
		t.Fatal("要塞生成器没有产生结构起点")
	}
	if start.pieces[0].stronghold == nil {
		t.Fatal("要塞起点缺少精确片段状态")
	}
	return start
}

// restartTestJigsawStart 构造一个 jigsaw 风格的 start（piece 来自官方模板）：
//   - 第一个 piece 只带 template（没有 processor），保存时只记录模板名，
//     读回时按模板名重新解析；
//   - 第二个 piece 带 processor，保存时必须物化方块：processor 结果依赖随机
//     流（fossil_rot 的 block_rot 带 integrity 抽样），重启后不能重新抽样，
//     因此要覆盖 Materialized 分支。模板用带战利品桶的官方模板，
//     这样物化结果里也有方块实体 + 战利品。
//
// junctions 由 jigsaw 展开产生（point 是单个坐标，owner 是包围盒），
// 这里直接构造同形状的两条，验证持久化字段的往返。
func restartTestJigsawStart(t *testing.T, runtime *structureRuntime) *structureStart {
	t.Helper()
	templateName := restartTestTemplate
	template, err := runtime.data.ParsedTemplate(templateName)
	if err != nil {
		t.Fatalf("模板 %s 不可用：%v", templateName, err)
	}
	if len(template.Blocks) == 0 {
		t.Fatalf("模板 %s 没有方块", templateName)
	}
	processed := runtime.applyProcessorList(template, "minecraft:fossil_rot", newLegacyRandom(7))
	if processed == nil || len(processed.Blocks) == 0 {
		t.Fatal("processor_list 应用后模板为空")
	}
	if len(processed.rules) != 0 {
		t.Fatalf("fossil_rot 的 rules = %d，期望物化路径（rules 为 0）", len(processed.rules))
	}
	return &structureStart{
		pieces: []structurePiece{
			{
				name:              "restart-template",
				template:          template,
				templateName:      templateName,
				origin:            [3]int{104, 40, -61},
				rotation:          rotateClockwise90,
				mirror:            true,
				size:              template.Size,
				groundLevelDelta:  3,
				projection:        "rigid",
				terrainAdaptation: "beard_thin",
			},
			{
				name:             "restart-processed",
				template:         processed,
				templateName:     templateName,
				processors:       "minecraft:fossil_rot",
				origin:           [3]int{-30, 12, 45},
				rotation:         rotate180,
				size:             processed.Size,
				groundLevelDelta: -2,
			},
		},
		junctions: []structureJunction{
			{
				point: beardBox{MinX: 104, MinY: 41, MinZ: -61, MaxX: 104, MaxY: 41, MaxZ: -61},
				owner: beardBox{MinX: 104, MinY: 40, MinZ: -61, MaxX: 119, MaxY: 47, MaxZ: -46},
			},
			{
				point: beardBox{MinX: 120, MinY: 44, MinZ: -46, MaxX: 120, MaxY: 44, MaxZ: -46},
				owner: beardBox{MinX: 106, MinY: 41, MinZ: -61, MaxX: 121, MaxY: 49, MaxZ: -46},
			},
		},
	}
}

// persistedPieceBlocks 返回 store 落盘时该 piece 应该出现的方块列表。
// 带 block_rot 等随机 processor 的模板会被物化成绝对坐标方块；
// 其它 piece 直接使用自身 blocks（模板 piece 本身没有 blocks）。
func persistedPieceBlocks(piece structurePiece) (blocks []structureBlockPlacement, materialized bool) {
	if piece.template != nil && piece.processors != "" && len(piece.template.rules) == 0 {
		return materializeTemplatePiece(piece), true
	}
	return piece.blocks, false
}

// assertStructureStartEqual 逐字段断言 got 与首次生成时的 want 一致。
func assertStructureStartEqual(t *testing.T, caseName string, want, got *structureStart) {
	t.Helper()
	if got == nil {
		t.Fatalf("%s：读回的结构 start 为空", caseName)
	}
	if len(got.pieces) != len(want.pieces) {
		t.Fatalf("%s：piece 数量 = %d，期望 %d", caseName, len(got.pieces), len(want.pieces))
	}
	if len(got.junctions) != len(want.junctions) {
		t.Fatalf("%s：junction 数量 = %d，期望 %d", caseName, len(got.junctions), len(want.junctions))
	}
	for i := range want.junctions {
		if got.junctions[i].point != want.junctions[i].point || got.junctions[i].owner != want.junctions[i].owner {
			t.Fatalf("%s：junction[%d] = %+v / %+v，期望 %+v / %+v",
				caseName, i, got.junctions[i].point, got.junctions[i].owner,
				want.junctions[i].point, want.junctions[i].owner)
		}
	}
	for i := range want.pieces {
		wanted, loaded := want.pieces[i], got.pieces[i]
		wantBlocks, materialized := persistedPieceBlocks(wanted)
		// 物化后的 piece 在磁盘上只保存方块（模板名保留，但读回时不恢复
		// templateName：见 structure_store.go 的 materialized 分支）。
		wantTemplateName := wanted.templateName
		if materialized {
			wantTemplateName = ""
		}
		if loaded.name != wanted.name ||
			loaded.origin != wanted.origin ||
			loaded.rotation != wanted.rotation ||
			loaded.mirror != wanted.mirror ||
			loaded.size != wanted.size ||
			loaded.groundLevelDelta != wanted.groundLevelDelta ||
			loaded.templateName != wantTemplateName ||
			loaded.processors != wanted.processors ||
			loaded.projection != wanted.projection ||
			loaded.feature != wanted.feature ||
			loaded.terrainAdaptation != wanted.terrainAdaptation {
			t.Fatalf("%s：piece[%d] 元数据不一致\n读回 = %q origin=%v rot=%d mirror=%v size=%v gld=%d template=%q processors=%q projection=%q feature=%q adapt=%q\n"+
				"期望 = %q origin=%v rot=%d mirror=%v size=%v gld=%d template=%q processors=%q projection=%q feature=%q adapt=%q",
				caseName, i,
				loaded.name, loaded.origin, loaded.rotation, loaded.mirror, loaded.size, loaded.groundLevelDelta,
				loaded.templateName, loaded.processors, loaded.projection, loaded.feature, loaded.terrainAdaptation,
				wanted.name, wanted.origin, wanted.rotation, wanted.mirror, wanted.size, wanted.groundLevelDelta,
				wantTemplateName, wanted.processors, wanted.projection, wanted.feature, wanted.terrainAdaptation)
		}
		if materialized {
			// 物化后的 piece 读回时只有方块，没有模板。
			if loaded.template != nil {
				t.Fatalf("%s：piece[%d] 已物化，不应再带模板", caseName, i)
			}
		} else if wanted.template != nil {
			// 只记录模板名的 piece 读回时按名字重新解析，必须拿到同一份模板。
			if loaded.template == nil {
				t.Fatalf("%s：piece[%d] 读回后模板丢失（templateName=%q）", caseName, i, wanted.templateName)
			}
			if loaded.template.Size != wanted.template.Size || len(loaded.template.Blocks) != len(wanted.template.Blocks) {
				t.Fatalf("%s：piece[%d] 读回模板 = size %v blocks %d，期望 size %v blocks %d",
					caseName, i, loaded.template.Size, len(loaded.template.Blocks),
					wanted.template.Size, len(wanted.template.Blocks))
			}
		}
		if !reflect.DeepEqual(loaded.stronghold, wanted.stronghold) ||
			!reflect.DeepEqual(loaded.mineshaft, wanted.mineshaft) ||
			!reflect.DeepEqual(loaded.scattered, wanted.scattered) ||
			!reflect.DeepEqual(loaded.igloo, wanted.igloo) ||
			!reflect.DeepEqual(loaded.oceanRuin, wanted.oceanRuin) {
			t.Fatalf("%s：piece[%d] 精确结构片段状态不一致", caseName, i)
		}
		assertPersistedBlocks(t, caseName, i, wantBlocks, loaded.blocks)
	}
}

// assertPersistedBlocks 逐方块比较位置、状态与方块实体。
func assertPersistedBlocks(t *testing.T, caseName string, pieceIndex int, want, got []structureBlockPlacement) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%s：piece[%d] 方块数量 = %d，期望 %d", caseName, pieceIndex, len(got), len(want))
	}
	for i := range want {
		if got[i].pos != want[i].pos {
			t.Fatalf("%s：piece[%d] 方块[%d] 位置 = %v，期望 %v",
				caseName, pieceIndex, i, got[i].pos, want[i].pos)
		}
		if !got[i].state.Equal(want[i].state) {
			t.Fatalf("%s：piece[%d] 方块[%d] 状态 = %+v，期望 %+v",
				caseName, pieceIndex, i, got[i].state, want[i].state)
		}
		if !reflect.DeepEqual(got[i].entity, want[i].entity) {
			t.Fatalf("%s：piece[%d] 方块[%d] 方块实体 = %+v，期望 %+v",
				caseName, pieceIndex, i, got[i].entity, want[i].entity)
		}
	}
}

// countBlockEntities 统计 start 里的方块实体数量（用于确认测试数据确实覆盖到了）。
func countBlockEntities(start *structureStart) int {
	count := 0
	for _, piece := range start.pieces {
		for _, block := range piece.blocks {
			if block.entity != nil {
				count++
			}
		}
	}
	return count
}

// TestStructureStartRestartPreservesGeneratedStart 验证“重启后”从磁盘读回的
// 结构 start 与首次生成时完全一致：保存后清空进程内缓存并换成新的 store
// 实例（新进程只保留磁盘），再 load。
func TestStructureStartRestartPreservesGeneratedStart(t *testing.T) {
	runtime, dir := restartTestRuntime(t)
	cases := []struct {
		name  string
		key   structureStartKey
		build func(t *testing.T, runtime *structureRuntime) *structureStart
	}{
		{name: "dedicated_generator", key: structureStartKey{seed: 4321, set: 2, originX: 3, originZ: -5}, build: restartTestDedicatedStart},
		{name: "template_and_processor", key: structureStartKey{seed: 4321, set: 3, originX: 3, originZ: -5}, build: restartTestJigsawStart},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			key := testCase.key
			want := testCase.build(t, runtime)
			runtime.startStore().save(key, want)
			path := runtime.startStore().path(key)
			if _, err := os.Stat(path); err != nil {
				t.Fatalf("磁盘缓存文件缺失：%v", err)
			}
			// 模拟重启：内存里的展开结果全部丢弃，只保留磁盘。
			clearStructureStartCache(t, runtime)
			if cached, ok := runtime.cacheGet(key); ok || cached != nil {
				t.Fatalf("清空后缓存仍命中：%#v", cached)
			}
			loaded, ok := newRestartStore(dir).load(key, runtime)
			if !ok {
				t.Fatal("重启后无法从磁盘读回结构 start")
			}
			assertStructureStartEqual(t, testCase.name, want, loaded)
		})
	}
}

// TestStructureStartRestartTemplatePiecesKeepMaterializedLoot 验证带随机
// processor 的模板 piece 在重启后不会重新抽样：落盘时就物化成方块，读回时
// 战利品箱子里的物品与首次生成完全一致。
func TestStructureStartRestartTemplatePiecesKeepMaterializedLoot(t *testing.T) {
	runtime, dir := restartTestRuntime(t)
	key := structureStartKey{seed: 777, set: 4, originX: -8, originZ: 9}
	want := restartTestJigsawStart(t, runtime)
	processed := want.pieces[1]
	expected, materialized := persistedPieceBlocks(processed)
	if !materialized {
		t.Fatal("测试数据没有走到 processor 物化路径")
	}
	if len(expected) == 0 {
		t.Fatal("物化结果为空")
	}
	entities := 0
	for _, block := range expected {
		if block.entity != nil {
			entities++
		}
	}
	if entities == 0 {
		t.Fatal("测试模板没有方块实体，无法验证战利品持久化")
	}
	runtime.startStore().save(key, want)
	clearStructureStartCache(t, runtime)
	loaded, ok := newRestartStore(dir).load(key, runtime)
	if !ok {
		t.Fatal("重启后无法从磁盘读回结构 start")
	}
	assertPersistedBlocks(t, "materialized", 1, expected, loaded.pieces[1].blocks)
	if got := countBlockEntities(loaded); got != entities {
		t.Fatalf("读回方块实体数量 = %d，期望 %d", got, entities)
	}
}

// TestStructureStartRestartAfterCacheEviction 验证内存缓存被驱逐（超过
// structureStartCacheLimit）后，磁盘条目仍然完整可读回；否则重启/驱逐后
// 结构会被重新展开成另一份布局。
func TestStructureStartRestartAfterCacheEviction(t *testing.T) {
	runtime, dir := restartTestRuntime(t)
	key := structureStartKey{seed: 4321, set: 6, originX: 11, originZ: 11}
	want := restartTestDedicatedStart(t, runtime)
	store := runtime.startStore()
	store.save(key, want)
	if _, ok := store.load(key, runtime); !ok {
		t.Fatal("落盘后立即读取失败")
	}
	runtime.cachePut(key, want)
	if _, ok := runtime.cacheGet(key); !ok {
		t.Fatal("刚写入的 start 不在缓存中")
	}
	// 用无关 key 把缓存挤出上限：缓存里只保留最近 structureStartCacheLimit 条。
	noise := &structureStart{pieces: []structurePiece{{name: "evict-noise"}}}
	for i := 0; i < structureStartCacheLimit+64; i++ {
		runtime.cachePut(structureStartKey{seed: 1, set: i, originX: i, originZ: -i}, noise)
	}
	runtime.cacheMu.Lock()
	size := len(runtime.cache)
	runtime.cacheMu.Unlock()
	if size != structureStartCacheLimit {
		t.Fatalf("缓存条目数 = %d，期望上限 %d", size, structureStartCacheLimit)
	}
	if _, ok := runtime.cacheGet(key); ok {
		t.Fatal("缓存驱逐后目标 key 仍然在内存缓存里")
	}
	// 驱逐后必须从磁盘读回同一条目。
	loaded, ok := newRestartStore(dir).load(key, runtime)
	if !ok {
		t.Fatal("缓存驱逐后无法从磁盘读回结构 start")
	}
	assertStructureStartEqual(t, "eviction", want, loaded)
	// 生产读取路径同样必须命中磁盘（传 nil biomes/router：一旦走重建会失败），
	// 读回结果与首次生成完全一致，而不是重新展开的另一份布局。
	reloaded := runtime.cachedStart(key.seed, key.set, key.originX, key.originZ, nil, nil)
	assertStructureStartEqual(t, "eviction_cached_start", want, reloaded)
	if _, ok := runtime.cacheGet(key); !ok {
		t.Fatal("从磁盘读回后没有回填内存缓存")
	}
}

// TestStructureStartRestartReadsDiskInsteadOfRebuilding 验证生产读取路径
// （runtime.cachedStart）在清空缓存后优先使用磁盘条目，而不是重新展开结构。
// 为了让断言能区分“读盘”与“重建”，磁盘条目里放了一个生成器不会产出的
// 标记方块；cachedStart 传 nil biomes/router，一旦走重建路径会立刻失败。
func TestStructureStartRestartReadsDiskInsteadOfRebuilding(t *testing.T) {
	runtime, dir := restartTestRuntime(t)
	key := structureStartKey{seed: 4321, set: 0, originX: 0, originZ: 0}
	marker := &structureStart{pieces: []structurePiece{{
		name:             "restart-marker",
		origin:           [3]int{0, 50, 0},
		size:             [3]int{1, 1, 1},
		groundLevelDelta: 1,
		blocks: []structureBlockPlacement{{
			pos:   [3]int{0, 50, 0},
			state: SurfaceBlock{Name: "minecraft:diamond_block"},
			entity: &GeneratedBlockEntity{
				Type:      "minecraft:chest",
				LootTable: "minecraft:chests/abandoned_mineshaft",
				Items:     []GeneratedItem{{Name: "minecraft:diamond", Count: 2}},
			},
		}},
	}}}
	runtime.startStore().save(key, marker)
	if _, ok := newRestartStore(dir).load(key, runtime); !ok {
		t.Fatal("标记条目没有落盘")
	}
	// 模拟重启：内存缓存清空，磁盘保留。
	clearStructureStartCache(t, runtime)
	start := runtime.cachedStart(key.seed, key.set, key.originX, key.originZ, nil, nil)
	if start == nil {
		t.Fatal("重启后 cachedStart 未返回磁盘条目")
	}
	assertStructureStartEqual(t, "cached_start_disk_hit", marker, start)
	if got := start.pieces[0].blocks[0].state.Name; got != "minecraft:diamond_block" {
		t.Fatalf("读回方块 = %q，期望磁盘里的标记方块（说明走了重建路径）", got)
	}
}

// TestStructureStartRestartRepeatedSaveKeepsSingleEntry 验证同一 key 重复
// save 的语义：覆盖而不是追加（不产生重复 piece），也不会写坏文件。
func TestStructureStartRestartRepeatedSaveKeepsSingleEntry(t *testing.T) {
	runtime, dir := restartTestRuntime(t)
	key := structureStartKey{seed: 4242, set: 1, originX: -1, originZ: 7}
	store := runtime.startStore()
	first := restartTestDedicatedStart(t, runtime)
	store.save(key, first)
	path := store.path(key)
	firstRaw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	// 同一 key 再写一次同样的内容：文件内容稳定，目录里只有一个文件。
	store.save(key, first)
	secondRaw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(firstRaw) != string(secondRaw) {
		t.Fatal("同一份 start 重复保存后文件内容发生变化")
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		names := make([]string, 0, len(entries))
		for _, entry := range entries {
			names = append(names, entry.Name())
		}
		t.Fatalf("缓存目录条目 = %v，期望只有 1 个文件（无临时文件残留）", names)
	}
	if strings.Contains(entries[0].Name(), ".tmp-") {
		t.Fatalf("缓存目录残留临时文件 %q", entries[0].Name())
	}
	// 覆盖语义：写入只有 1 个 piece 的 start 后读回只有 1 个 piece，
	// 不会把两次写入的 piece 拼接起来。
	replacement := &structureStart{pieces: first.pieces[:1]}
	store.save(key, replacement)
	loaded, ok := newRestartStore(dir).load(key, runtime)
	if !ok {
		t.Fatal("覆盖写入后无法读回")
	}
	if len(loaded.pieces) != 1 {
		t.Fatalf("覆盖写入后 piece 数量 = %d，期望 1", len(loaded.pieces))
	}
	assertStructureStartEqual(t, "overwrite", replacement, loaded)
}

// TestStructureStartStoreUnavailableDirectoryMiss 验证目录不可用时 load 返回
// 未命中（nil）而不是 panic，save 也不会制造文件或崩溃。
func TestStructureStartStoreUnavailableDirectoryMiss(t *testing.T) {
	dir := t.TempDir()
	fileAsDir := filepath.Join(dir, "not_a_dir")
	if err := os.WriteFile(fileAsDir, []byte("occupied"), 0o644); err != nil {
		t.Fatal(err)
	}
	key := structureStartKey{seed: 1, set: 0, originX: 0, originZ: 0}
	// 目录存在但为空：未保存过任何条目，load 必须未命中。
	emptyDir := filepath.Join(dir, "empty")
	if err := os.Mkdir(emptyDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if start, ok := (&structureStartStore{dir: emptyDir}).load(key, nil); ok || start != nil {
		t.Fatalf("空目录不应命中：%#v", start)
	}
	cases := []struct {
		name  string
		store *structureStartStore
	}{
		{name: "nil_store", store: nil},
		{name: "persistence_disabled", store: &structureStartStore{}},
		{name: "path_is_a_file", store: &structureStartStore{dir: fileAsDir}},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			start, ok := testCase.store.load(key, nil)
			if ok {
				t.Fatalf("不可用目录不应命中：%#v", start)
			}
			if start != nil {
				t.Fatalf("未命中时必须返回 nil，实际 %#v", start)
			}
			if path := testCase.store.path(key); testCase.store == nil && path != "" {
				t.Fatalf("nil store 的路径 = %q，期望空字符串", path)
			}
			// save 不应 panic，也不应在不可用目录上制造出可读条目。
			testCase.store.save(key, &structureStart{pieces: []structurePiece{{name: "unavailable"}}})
			if start, ok := testCase.store.load(key, nil); ok || start != nil {
				t.Fatalf("不可用目录保存后却读出了条目：%#v", start)
			}
		})
	}
	// 目录被普通文件占用时，save 不能把这个文件当成目录写坏。
	if raw, err := os.ReadFile(fileAsDir); err != nil || string(raw) != "occupied" {
		t.Fatalf("目录占位文件内容 = %q, err=%v", raw, err)
	}
	// 不存在的目录：load 未命中，但 save 会自己创建目录并写入（重启后目录丢失时
	// 不需要人工干预）。
	missingDir := filepath.Join(dir, "missing", "nested")
	missingStore := &structureStartStore{dir: missingDir}
	if start, ok := missingStore.load(key, nil); ok || start != nil {
		t.Fatalf("缺失目录不应命中：%#v", start)
	}
	want := &structureStart{pieces: []structurePiece{{name: "created"}}}
	missingStore.save(key, want)
	created, ok := missingStore.load(key, nil)
	if !ok {
		t.Fatal("save 没有自动创建缓存目录")
	}
	assertStructureStartEqual(t, "created_directory", want, created)
}

// TestStructureStartStoreRouterCacheDirectoryWiring 验证生产生成路径的接线：
// 默认 Router 启用结构放置（structuresEnabled 默认 true），
// Router.SetStructureCacheDir 指定的目录会被真正写入，NewSession 派生的
// 会话（VanillaGenerator 的 worker 路径）继承开关与目录；
// SetStructuresEnabled(false) 仍然能完全关闭结构放置且不会写缓存。
func TestStructureStartStoreRouterCacheDirectoryWiring(t *testing.T) {
	runtime, _ := restartTestRuntime(t)
	if runtime == nil {
		t.Fatal("结构运行时不可用")
	}
	// 用独立种子：结构 start 的内存缓存是包级共享的，若复用其它测试的种子，
	// 生成时可能全部命中内存缓存而不写磁盘，测试就观察不到接线。
	const seed = 8623157
	dir := t.TempDir()
	router := mustRouter(t, seed)
	if !router.structuresEnabled {
		t.Fatal("默认 Router 未启用结构放置：生产服务器生成的区块不会有结构")
	}
	router.SetStructureCacheDir(dir)
	session := router.NewSession()
	if !session.structuresEnabled || session.structureCacheDir != dir {
		t.Fatalf("会话未继承结构开关/缓存目录：enabled=%v dir=%q，期望 true %q",
			session.structuresEnabled, session.structureCacheDir, dir)
	}
	chunk, err := router.GenerateChunk(0, 0)
	if err != nil {
		t.Fatalf("生成区块失败：%v", err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("结构缓存目录未被创建：%v", err)
	}
	if len(entries) == 0 {
		t.Fatal("默认结构放置没有写入任何结构 start（缓存目录为空）")
	}
	for _, entry := range entries {
		// 文件名格式：<dimension>_<seed>_<set>_<x>_<z>.json（维度参与缓存键，
		// 避免不同维度复用同名 (set, cell) 的结构起点）。
		if !strings.HasPrefix(entry.Name(), "overworld_8623157_") || !strings.HasSuffix(entry.Name(), ".json") {
			t.Fatalf("缓存文件名 %q 不是 <dimension>_<seed>_<set>_<x>_<z>.json", entry.Name())
		}
	}
	// 关闭后：Beardifier 不再展开结构，重新生成同一区块也不会写缓存。
	offDir := t.TempDir()
	router.SetStructuresEnabled(false)
	router.SetStructureCacheDir(offDir)
	offChunk, err := router.GenerateChunk(0, 0)
	if err != nil {
		t.Fatalf("关闭结构后生成区块失败：%v", err)
	}
	biomes, err := router.Biomes()
	if err != nil {
		t.Fatalf("读取群系源失败：%v", err)
	}
	if beard := router.BeardifierForChunk(offChunk, biomes); beard != nil {
		t.Fatal("SetStructuresEnabled(false) 后仍然构造了 Beardifier")
	}
	if beard := router.BeardifierForChunk(chunk, biomes); beard != nil {
		t.Fatal("关闭结构后仍然为已生成区块构造了 Beardifier")
	}
	offEntries, err := os.ReadDir(offDir)
	if err != nil {
		t.Fatalf("读取关闭后的缓存目录失败：%v", err)
	}
	if len(offEntries) != 0 {
		t.Fatalf("关闭结构后仍写入了 %d 个缓存文件", len(offEntries))
	}
}
