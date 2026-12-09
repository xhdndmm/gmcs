//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"os"
	"path/filepath"
	"testing"
)

// 本文件用文件系统状态构造 structure start 磁盘缓存（structureStore）的崩溃现场：
//   - 写入在 rename 之前崩溃：目录里残留 *.json.tmp-*，它必须被忽略；
//   - 正式文件被截断/清零（写入未落盘或磁盘损坏）：重新加载不能 panic，
//     也不能返回半截的 pieces；此时按缓存未命中处理，由生成流程重建。
//
// 崩溃现场不依赖进程终止方式，Windows 与 Linux CI 行为一致。

// crashTestStart 返回一份可直接落盘的 structure start（方块已展开，不依赖模板数据）。
func crashTestStart() *structureStart {
	return &structureStart{pieces: []structurePiece{{
		name:             "crash-test",
		origin:           [3]int{10, 64, -20},
		size:             [3]int{2, 1, 1},
		groundLevelDelta: 4,
		rotation:         rotateClockwise90,
		blocks: []structureBlockPlacement{
			{pos: [3]int{10, 64, -20}, state: SurfaceBlock{Name: "minecraft:stone"}},
			{pos: [3]int{11, 64, -20}, state: SurfaceBlock{Name: "minecraft:oak_planks"}, entity: &GeneratedBlockEntity{
				Type:  "minecraft:chest",
				Items: []GeneratedItem{{Name: "minecraft:apple", Count: 3}},
			}},
		},
	}}}
}

// newCrashTestStore 返回配置了独立缓存目录的 structure start store 与运行时。
func newCrashTestStore(t *testing.T) (*structureStartStore, *structureRuntime, structureStartKey) {
	t.Helper()
	runtime, err := loadStructureRuntime()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	runtime.SetStructureCacheDir(dir)
	t.Cleanup(func() { runtime.SetStructureCacheDir("") })
	key := structureStartKey{seed: 99, set: 1, originX: -7, originZ: 12}
	store := runtime.startStore()
	if path := store.path(key); filepath.Dir(path) != filepath.Clean(dir) {
		t.Fatalf("缓存路径 %q 不在临时目录 %q 中", path, dir)
	}
	return store, runtime, key
}

// checkCrashTestStart 断言加载结果就是写入的那份 start（pieces 与方块实体逐项检查）。
func checkCrashTestStart(t *testing.T, start *structureStart) {
	t.Helper()
	if start == nil {
		t.Fatal("加载结果为空")
	}
	if len(start.pieces) != 1 {
		t.Fatalf("pieces 数量 = %d，期望 1", len(start.pieces))
	}
	piece := start.pieces[0]
	if piece.name != "crash-test" || piece.origin != [3]int{10, 64, -20} || piece.groundLevelDelta != 4 {
		t.Fatalf("piece 元数据 = %q %v %d", piece.name, piece.origin, piece.groundLevelDelta)
	}
	if len(piece.blocks) != 2 {
		t.Fatalf("方块数量 = %d，期望 2", len(piece.blocks))
	}
	if piece.blocks[0].state.Name != "minecraft:stone" {
		t.Fatalf("首个方块 = %q", piece.blocks[0].state.Name)
	}
	entity := piece.blocks[1].entity
	if entity == nil || entity.Type != "minecraft:chest" || len(entity.Items) != 1 || entity.Items[0].Count != 3 {
		t.Fatalf("方块实体 = %+v", entity)
	}
}

// TestStructureStartStoreIgnoresLeftoverTempFile 验证 rename 之前崩溃留下的
// *.json.tmp-* 不会被当作缓存条目读取，已提交文件仍可完整加载。
func TestStructureStartStoreIgnoresLeftoverTempFile(t *testing.T) {
	store, runtime, key := newCrashTestStore(t)
	store.save(key, crashTestStart())
	path := store.path(key)
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("正式缓存文件缺失：%v", err)
	}
	// 模拟 rename 之前崩溃：临时文件里是半截 JSON，内容与正式文件不同。
	leftover := filepath.Join(filepath.Dir(path), filepath.Base(path)+".tmp-12345")
	if err := os.WriteFile(leftover, []byte(`{"pieces":[{"name":"torn"`), 0o644); err != nil {
		t.Fatal(err)
	}
	start, ok := store.load(key, runtime)
	if !ok {
		t.Fatal("残留临时文件导致已提交的缓存条目加载失败")
	}
	checkCrashTestStart(t, start)
	if _, err := os.Stat(leftover); err != nil {
		t.Fatalf("残留临时文件不应被删除（属于崩溃现场）：%v", err)
	}
}

// TestStructureStartStoreCorruptFileFallsBackToRebuild 验证正式缓存文件被截断或
// 清零时（写入内容未落盘、磁盘损坏）重新加载不会 panic，也不会返回半截数据；
// 之后在同一条目上重新写入仍然可以正常读回。
func TestStructureStartStoreCorruptFileFallsBackToRebuild(t *testing.T) {
	cases := []struct {
		name   string
		damage func(t *testing.T, path string)
	}{
		{
			name: "truncated",
			damage: func(t *testing.T, path string) {
				t.Helper()
				info, err := os.Stat(path)
				if err != nil {
					t.Fatal(err)
				}
				if err := os.Truncate(path, info.Size()/2); err != nil {
					t.Fatal(err)
				}
			},
		},
		{
			name: "empty",
			damage: func(t *testing.T, path string) {
				t.Helper()
				if err := os.WriteFile(path, nil, 0o644); err != nil {
					t.Fatal(err)
				}
			},
		},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			store, runtime, key := newCrashTestStore(t)
			store.save(key, crashTestStart())
			path := store.path(key)
			testCase.damage(t, path)
			start, ok := store.load(key, runtime)
			if ok {
				t.Fatalf("损坏的缓存文件不应返回条目：%#v", start)
			}
			if start != nil {
				t.Fatalf("缓存未命中时必须返回 nil，实际 %#v", start)
			}
			// 重建后写入同一条目，必须能正常读回（损坏不粘滞）。
			store.save(key, crashTestStart())
			reloaded, ok := store.load(key, runtime)
			if !ok {
				t.Fatal("重新写入后仍然无法加载")
			}
			checkCrashTestStart(t, reloaded)
		})
	}
}
