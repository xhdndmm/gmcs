//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/world"
)

// 本文件验证服务端的结构 start 缓存接线：server.go 在创建主世界与其它维度时
// 都调用 VanillaGenerator.SetStructureCacheDir(<WorldDir>/structure_starts)，
// 因此重启（同一个 WorldDir）后仍然是同一个目录，已经落盘的结构 start 会被
// 直接读回，而不是重新展开成另一份布局。
//
// 断言的判据：
//   - 第一次启动生成区块后，<WorldDir>/structure_starts 下出现以世界种子开头的
//     JSON 缓存文件，WorldDir 其它位置不会出现同类文件；
//   - 重启前把缓存文件重新缩进排版（json.Indent），第二次启动重新生成同一区块后
//     文件必须逐字节保持不变：命中磁盘时不会回写，只有“没读到 → 重建 → save”
//     才会被覆盖成紧凑 JSON；
//   - 第二次启动的缓存文件集合与第一次完全相同（同一目录、不新增/不丢失）。

// structureStartFilePattern 匹配 structureStartStore 的缓存文件名
// <dimension>_<seed>_<set>_<originX>_<originZ>.json。
var structureStartFilePattern = regexp.MustCompile(`^[a-z_]+_-?\d+_-?\d+_-?\d+_-?\d+\.json$`)

// worldStructureTestChunk 是测试生成的区块。种子 4321 的 (0,0) 周围有结构起点，
// 因此生成该区块必然读取/写入结构 start 缓存。
const (
	worldStructureTestChunkX = 0
	worldStructureTestChunkZ = 0
	worldStructureTestSeed   = 4321
	worldStructureCacheDir   = "structure_starts"
)

// openWorldStructureTestServer 用真实原版生成器打开一个使用 cfg.WorldDir 的服务器。
func openWorldStructureTestServer(t *testing.T, cfg config.Config) *Server {
	t.Helper()
	instance, err := newServer(cfg, nil)
	if err != nil {
		t.Fatalf("创建服务器失败：%v", err)
	}
	return instance
}

// generateWorldStructureTestChunk 生成测试区块，触发结构放置与结构 start 缓存写入。
func generateWorldStructureTestChunk(t *testing.T, instance *Server) {
	t.Helper()
	gameWorld := instance.worldFor(world.DimensionOverworld)
	if gameWorld == nil {
		t.Fatal("主世界未加载")
	}
	if _, err := gameWorld.Chunk(worldStructureTestChunkX, worldStructureTestChunkZ); err != nil {
		t.Fatalf("生成区块失败：%v", err)
	}
}

// closeWorldStructureTestServer 关闭服务器并保存区块，模拟进程退出。
func closeWorldStructureTestServer(t *testing.T, instance *Server) {
	t.Helper()
	if err := instance.closeWorlds(); err != nil {
		t.Fatalf("关闭世界失败：%v", err)
	}
}

// readStructureStartFiles 返回 dir 下的结构 start 缓存文件（文件名 → 内容）。
func readStructureStartFiles(t *testing.T, dir string) map[string][]byte {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("读取结构缓存目录失败：%v", err)
	}
	files := make(map[string][]byte, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || !structureStartFilePattern.MatchString(entry.Name()) {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		if err != nil {
			t.Fatalf("读取结构缓存文件 %s 失败：%v", entry.Name(), err)
		}
		files[entry.Name()] = raw
	}
	return files
}

// removeWorldChunkData 删除 WorldDir 里除结构缓存外的所有数据，强制重启后重新
// 生成区块（否则区块会从区域文件读回，不会触碰结构 start 缓存）。
func removeWorldChunkData(t *testing.T, worldDir string) {
	t.Helper()
	entries, err := os.ReadDir(worldDir)
	if err != nil {
		t.Fatalf("读取世界目录失败：%v", err)
	}
	for _, entry := range entries {
		if entry.Name() == worldStructureCacheDir {
			continue
		}
		if err := os.RemoveAll(filepath.Join(worldDir, entry.Name())); err != nil {
			t.Fatalf("删除世界数据 %s 失败：%v", entry.Name(), err)
		}
	}
}

// findStrayStructureStartFiles 在 worldDir 下查找结构缓存目录以外的缓存文件。
func findStrayStructureStartFiles(t *testing.T, worldDir string) []string {
	t.Helper()
	var stray []string
	err := filepath.WalkDir(worldDir, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if path != worldDir && filepath.Base(path) == worldStructureCacheDir {
				return filepath.SkipDir
			}
			return nil
		}
		if structureStartFilePattern.MatchString(entry.Name()) {
			stray = append(stray, path)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("遍历世界目录失败：%v", err)
	}
	sort.Strings(stray)
	return stray
}

// TestWorldStructureStartCacheSurvivesRestart 验证结构 start 缓存目录接线：
// 第一次启动把缓存写进 <WorldDir>/structure_starts，重启（同一个 WorldDir、
// 删掉区块数据后重新生成同一区块）后仍然是同一目录、同一批条目，且没有任何
// 条目被重写。
//
// 注意：结构 start 的内存缓存是 vanilla 包内的包级单例，同一测试进程里的
// “重启”不会清空它，因此这里只能断言目录/文件集合与“没有重写”。
// “重启后确实从磁盘读回而不是重新展开”由 vanilla 包的
// TestStructureStartRestartReadsDiskInsteadOfRebuilding 与
// TestStructureStartRestartAfterCacheEviction 覆盖（那里可以直接清空内存缓存）。
func TestWorldStructureStartCacheSurvivesRestart(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.WorldSeed = worldStructureTestSeed
	cfg.SpawnMonsters = false
	// 出生点搜索会生成多个候选区块（与结构持久化无关，但会拖慢测试）。
	// 把世界边界收到配置允许的最小值，搜索候选就只剩原点附近，
	// 每个服务器实例只多生成一个候选区块。
	cfg.WorldBorderSize = 16
	cacheDir := filepath.Join(cfg.WorldDir, worldStructureCacheDir)

	first := openWorldStructureTestServer(t, cfg)
	generateWorldStructureTestChunk(t, first)
	closeWorldStructureTestServer(t, first)

	firstFiles := readStructureStartFiles(t, cacheDir)
	if len(firstFiles) == 0 {
		t.Fatal("首次生成后结构 start 缓存目录为空：服务端没有把缓存写到 <WorldDir>/structure_starts")
	}
	// 文件名格式：<dimension>_<seed>_<set>_<x>_<z>.json（维度参与缓存键，
	// 避免不同维度复用同名 (set, cell) 的结构起点）。
	seedPrefix := fmt.Sprintf("overworld_%d_", worldStructureTestSeed)
	for name := range firstFiles {
		if !strings.HasPrefix(name, seedPrefix) {
			t.Fatalf("缓存文件名 %q 不以 <dimension>_<seed>_ 开头（%q）", name, seedPrefix)
		}
	}
	if stray := findStrayStructureStartFiles(t, cfg.WorldDir); len(stray) != 0 {
		t.Fatalf("结构缓存文件出现在 <WorldDir>/structure_starts 之外：%v", stray)
	}

	// 重启前把缓存文件重新缩进排版：命中磁盘时不会回写，重建才会写成紧凑 JSON。
	marked := make(map[string][]byte, len(firstFiles))
	for name, raw := range firstFiles {
		var indented bytes.Buffer
		if err := json.Indent(&indented, raw, "", "  "); err != nil {
			t.Fatalf("缓存文件 %s 不是合法 JSON：%v", name, err)
		}
		indented.WriteByte('\n')
		if err := os.WriteFile(filepath.Join(cacheDir, name), indented.Bytes(), 0o644); err != nil {
			t.Fatalf("改写缓存文件 %s 失败：%v", name, err)
		}
		marked[name] = indented.Bytes()
	}
	// 模拟重启：删掉区块数据与存档，只保留 <WorldDir>/structure_starts。
	removeWorldChunkData(t, cfg.WorldDir)
	second := openWorldStructureTestServer(t, cfg)
	generateWorldStructureTestChunk(t, second)
	closeWorldStructureTestServer(t, second)

	secondFiles := readStructureStartFiles(t, cacheDir)
	if len(secondFiles) != len(marked) {
		t.Fatalf("重启后缓存文件数量 = %d，期望 %d（第一次 %v）",
			len(secondFiles), len(marked), sortedFileNames(marked))
	}
	for name, wantRaw := range marked {
		gotRaw, ok := secondFiles[name]
		if !ok {
			t.Fatalf("重启后缓存文件 %s 丢失（第一次 %v）", name, sortedFileNames(marked))
		}
		if !bytes.Equal(gotRaw, wantRaw) {
			t.Fatalf("重启后缓存文件 %s 被重写为紧凑 JSON：说明该结构 start 没有被复用，而是重新展开后重新落盘", name)
		}
	}
	if stray := findStrayStructureStartFiles(t, cfg.WorldDir); len(stray) != 0 {
		t.Fatalf("重启后结构缓存文件出现在 <WorldDir>/structure_starts 之外：%v", stray)
	}
}

// sortedFileNames 返回稳定的文件名列表，用于失败信息。
func sortedFileNames(files map[string][]byte) []string {
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}
