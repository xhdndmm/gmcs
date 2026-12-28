//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"fmt"
	"strings"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// TestFillCommand 验证 /fill 区域填充、keep 与体积上限。
func TestFillCommand(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.Ops = []string{"Builder"}
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer instance.testWorld().Close()
	var buffer bytes.Buffer
	player := &session{server: instance, writer: &buffer, name: "Builder"}
	w := instance.testWorld()

	instance.handleCommand(player, "/fill 0 100 0 2 100 2 minecraft:stone")
	stone := registry.BlockStateIDs["minecraft:stone"]
	for x := 0; x <= 2; x++ {
		for z := 0; z <= 2; z++ {
			if got := w.BlockAt(x, 100, z); got != stone {
				t.Fatalf("(%d,100,%d) = %d, want stone", x, z, got)
			}
		}
	}
	// keep 不应替换已有石头。
	instance.handleCommand(player, "/fill 0 100 0 1 100 1 minecraft:dirt keep")
	if got := w.BlockAt(0, 100, 0); got != stone {
		t.Fatalf("keep 模式替换了已有方块：%d", got)
	}
	// hollow：外壳填充，内部清空。
	instance.handleCommand(player, "/fill 0 100 0 2 102 2 minecraft:stone hollow")
	for x := 0; x <= 2; x++ {
		for y := 100; y <= 102; y++ {
			for z := 0; z <= 2; z++ {
				shell := x == 0 || x == 2 || y == 100 || y == 102 || z == 0 || z == 2
				want := stone
				if !shell {
					want = registry.BlockStateIDs["minecraft:air"]
				}
				if got := w.BlockAt(x, y, z); got != want {
					t.Fatalf("hollow (%d,%d,%d) = %d, want %d", x, y, z, got, want)
				}
			}
		}
	}
	// outline：只替换外壳，内部保持不变。
	dirt := registry.BlockStateIDs["minecraft:dirt"]
	instance.handleCommand(player, "/fill 0 100 0 2 102 2 minecraft:dirt outline")
	if got := w.BlockAt(1, 101, 1); got != registry.BlockStateIDs["minecraft:air"] {
		t.Fatalf("outline 内部被修改：%d", got)
	}
	if got := w.BlockAt(0, 100, 0); got != dirt {
		t.Fatalf("outline 外壳 = %d, want dirt", got)
	}

	// 超大区域应拒绝。
	buffer.Reset()
	instance.handleCommand(player, "/fill 0 0 0 100 100 100 minecraft:stone")
	if text := sessionOutputText(t, buffer.Bytes()); !strings.Contains(text, "超出上限") {
		t.Fatalf("超限输出 = %q", text)
	}
}

// TestFillUpdatesStairShapes 校验批量 fill 放置台阶后，相邻已有台阶会按
// StairsBlock.getStairsShape 重算并更新 shape。
func TestFillUpdatesStairShapes(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.Ops = []string{"Builder"}
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer instance.testWorld().Close()
	var buffer bytes.Buffer
	player := &session{server: instance, writer: &buffer, name: "Builder"}
	w := instance.testWorld()

	// 直接用注册表状态放置初始台阶（/setblock 的台阶属性解析是独立问题）：
	// half=bottom、facing=east、shape=straight。
	initial := registry.PlacementStairsShape["minecraft:oak_stairs"][0][3][0]
	if !w.SetBlock(0, 100, 0, initial) {
		t.Fatal("无法放置初始台阶")
	}
	if got := w.BlockAt(0, 100, 0); got != initial {
		t.Fatalf("初始台阶 = %d, want %d", got, initial)
	}
	instance.handleCommand(player, "/fill 1 100 0 1 100 0 minecraft:oak_stairs")
	// facing=east 的台阶在东侧出现 facing=north 的同 half 台阶后应为
	// outer_left（shape 索引 3）。
	want := registry.PlacementStairsShape["minecraft:oak_stairs"][0][3][3]
	if got := w.BlockAt(0, 100, 0); got != want {
		t.Fatalf("fill 后西侧台阶 = %d, want outer_left=%d", got, want)
	}
}

// TestFillRemovesOldBlockEntity 校验 /fill 覆盖箱子等内容容器时清理旧方块实体，
// 避免已覆盖坐标上的容器内容被保存/读取。
func TestFillRemovesOldBlockEntity(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.Ops = []string{"Builder"}
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer instance.testWorld().Close()
	var buffer bytes.Buffer
	player := &session{server: instance, writer: &buffer, name: "Builder"}
	w := instance.testWorld()
	if !w.SetBlock(3, 100, 3, registry.BlockStateIDs["minecraft:chest"]) {
		t.Fatal("无法放置箱子")
	}
	if err := w.SetBlockEntity(3, 100, 3, world.BlockEntity{LootTable: "minecraft:chests/simple_dungeon"}); err != nil {
		t.Fatal(err)
	}
	instance.handleCommand(player, "/fill 3 100 3 3 100 3 minecraft:stone")
	entity, err := w.BlockEntityAt(3, 100, 3)
	if err != nil {
		t.Fatal(err)
	}
	if !entity.Empty() {
		t.Fatalf("/fill 覆盖后旧方块实体仍存在: %+v", entity)
	}
}

// TestFillDestroyDropsContainerContents 校验 /fill ... destroy 覆盖箱子时，
// 箱子内容物也掉落，而不是只掉落箱子方块。
func TestFillDestroyDropsContainerContents(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.Ops = []string{"Builder"}
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer instance.testWorld().Close()
	var buffer bytes.Buffer
	player := &session{server: instance, writer: &buffer, name: "Builder"}
	w := instance.testWorld()
	if !w.SetBlock(5, 100, 5, registry.BlockStateIDs["minecraft:chest"]) {
		t.Fatal("无法放置箱子")
	}
	stoneID, err := registry.ItemID("minecraft:stone")
	if err != nil {
		t.Fatal(err)
	}
	if err := w.SetBlockEntity(5, 100, 5, world.BlockEntity{Items: []world.ContainerItem{{ItemID: stoneID, Count: 3}}}); err != nil {
		t.Fatal(err)
	}
	instance.handleCommand(player, "/fill 5 100 5 5 100 5 minecraft:stone destroy")
	instance.entityMu.Lock()
	defer instance.entityMu.Unlock()
	found := false
	for _, e := range instance.items {
		if e.Stack.ItemID == stoneID && e.Stack.Count == 3 {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("箱子内容物没有掉落；items=%d", len(instance.items))
	}
}

// TestFillUpdatesFluids 校验 /fill 放置流体后调度邻域流体 tick。
func TestFillUpdatesFluids(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.Ops = []string{"Builder"}
	instance, _ := joinServer(t, cfg, "Builder")
	player := findSession(t, instance, "Builder")
	baseX, floorY, baseZ := fluidBase(t, instance)
	instance.handleCommand(player, fmt.Sprintf("/fill %d %d %d %d %d %d minecraft:water",
		baseX, floorY, baseZ, baseX, floorY, baseZ))
	runTicks(instance, 10)
	if !isWaterState(instance.testWorld().BlockAt(baseX+1, floorY, baseZ)) {
		t.Fatal("/fill 放置水流后没有向相邻格流动")
	}
}

// TestFillUpdatesRedstone 校验 /fill 放置红石块后点亮相邻红石灯。
func TestFillUpdatesRedstone(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.Ops = []string{"Builder"}
	instance, _ := joinServer(t, cfg, "Builder")
	player := findSession(t, instance, "Builder")
	baseX, baseY, baseZ := redstoneBase(instance)
	y := baseY + 1
	instance.testWorld().SetBlock(baseX, y, baseZ, world.AirBlock)
	instance.testWorld().SetBlock(baseX+1, y, baseZ, world.AirBlock)
	placeState(t, instance, baseX+1, y, baseZ, lampName, map[string]string{"lit": "false"})
	instance.handleCommand(player, fmt.Sprintf("/fill %d %d %d %d %d %d minecraft:redstone_block",
		baseX, y, baseZ, baseX, y, baseZ))
	if _, props := blockProps(t, instance, baseX+1, y, baseZ); props["lit"] != "true" {
		t.Fatal("/fill 放置红石块后相邻红石灯未点亮")
	}
}

// TestFillReplaceFilter 校验 /fill ... replace <过滤方块> 只替换匹配方块。
func TestFillReplaceFilter(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.Ops = []string{"Builder"}
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer instance.testWorld().Close()
	var buffer bytes.Buffer
	player := &session{server: instance, writer: &buffer, name: "Builder"}
	w := instance.testWorld()
	stone := registry.BlockStateIDs["minecraft:stone"]
	dirt := registry.BlockStateIDs["minecraft:dirt"]
	stoneSrc := registry.BlockStateIDs["minecraft:cobblestone"]
	if !w.SetBlock(0, 100, 0, stone) || !w.SetBlock(1, 100, 0, dirt) {
		t.Fatal("放置测试方块失败")
	}
	instance.handleCommand(player, "/fill 0 100 0 1 100 0 minecraft:cobblestone replace minecraft:dirt")
	if got := w.BlockAt(0, 100, 0); got != stone {
		t.Fatalf("replace 过滤误替换 stone: %d", got)
	}
	if got := w.BlockAt(1, 100, 0); got != stoneSrc {
		t.Fatalf("replace 过滤未替换 dirt: %d", got)
	}
}

// TestFillReplaceMatchesAllStatesAndPropertySubset 验证 replace 谓词对齐原版：
// 无属性方块名匹配该方块的全部状态，带属性匹配指定属性子集，#tag 匹配标签集合。
func TestFillReplaceMatchesAllStatesAndPropertySubset(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.Ops = []string{"Builder"}
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer instance.testWorld().Close()
	var buffer bytes.Buffer
	player := &session{server: instance, writer: &buffer, name: "Builder"}
	w := instance.testWorld()

	logStates := registry.PlacementAxis["minecraft:oak_log"]
	logX, logY, logZ := logStates[0], logStates[1], logStates[2]
	stone := registry.BlockStateIDs["minecraft:stone"]
	dirt := registry.BlockStateIDs["minecraft:dirt"]

	w.SetBlock(0, 100, 0, logX)
	w.SetBlock(1, 100, 0, logY)
	w.SetBlock(2, 100, 0, logZ)
	w.SetBlock(3, 100, 0, stone)

	// 仅替换 axis=x 的原木。
	instance.handleCommand(player, "/fill 0 100 0 3 100 0 minecraft:dirt replace minecraft:oak_log[axis=x]")
	if got := w.BlockAt(0, 100, 0); got != dirt {
		t.Fatalf("axis=x 原木未被替换: got %d, want dirt", got)
	}
	if got := w.BlockAt(1, 100, 0); got != logY {
		t.Fatalf("axis=y 原木被误替换: got %d, want logY", got)
	}
	if got := w.BlockAt(2, 100, 0); got != logZ {
		t.Fatalf("axis=z 原木被误替换: got %d, want logZ", got)
	}

	// 不带属性的 minecraft:oak_log 应匹配剩余所有朝向（y 和 z）。
	instance.handleCommand(player, "/fill 0 100 0 3 100 0 minecraft:cobblestone replace minecraft:oak_log")
	cobble := registry.BlockStateIDs["minecraft:cobblestone"]
	if got := w.BlockAt(1, 100, 0); got != cobble || w.BlockAt(2, 100, 0) != cobble {
		t.Fatalf("无属性 replace 未匹配全部原木状态: (1)=%d (2)=%d", w.BlockAt(1, 100, 0), w.BlockAt(2, 100, 0))
	}
	if got := w.BlockAt(3, 100, 0); got != stone {
		t.Fatalf("非目标 stone 被误替换: got %d", got)
	}
}

// TestFillKeepReplacesCaveAirAndVoidAir 验证 keep 模式按原版 isAir() 语义
// 填充 cave_air 与 void_air，同时保留非空气方块。
func TestFillKeepReplacesCaveAirAndVoidAir(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.Ops = []string{"Builder"}
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer instance.testWorld().Close()
	var buffer bytes.Buffer
	player := &session{server: instance, writer: &buffer, name: "Builder"}
	w := instance.testWorld()

	stone := registry.BlockStateIDs["minecraft:stone"]
	dirt := registry.BlockStateIDs["minecraft:dirt"]
	caveAir := registry.BlockStateIDs["minecraft:cave_air"]
	voidAir := registry.BlockStateIDs["minecraft:void_air"]

	w.SetBlock(0, 100, 0, caveAir)
	w.SetBlock(1, 100, 0, voidAir)
	w.SetBlock(2, 100, 0, dirt)

	instance.handleCommand(player, "/fill 0 100 0 2 100 0 minecraft:stone keep")
	if w.BlockAt(0, 100, 0) != stone || w.BlockAt(1, 100, 0) != stone {
		t.Fatalf("keep 未填充 cave_air/void_air: (0)=%d (1)=%d", w.BlockAt(0, 100, 0), w.BlockAt(1, 100, 0))
	}
	if w.BlockAt(2, 100, 0) != dirt {
		t.Fatalf("keep 误覆盖了 dirt: got %d", w.BlockAt(2, 100, 0))
	}
}

// TestFillStrictSkipsNeighborUpdates 验证 1.21.11 strict 修饰符跳过红石/邻域更新。
func TestFillStrictSkipsNeighborUpdates(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.Ops = []string{"Builder"}
	instance, _ := joinServer(t, cfg, "Builder")
	player := findSession(t, instance, "Builder")
	baseX, baseY, baseZ := redstoneBase(instance)
	y := baseY + 1
	instance.testWorld().SetBlock(baseX, y, baseZ, world.AirBlock)
	instance.testWorld().SetBlock(baseX+1, y, baseZ, world.AirBlock)
	placeState(t, instance, baseX+1, y, baseZ, lampName, map[string]string{"lit": "false"})

	instance.handleCommand(player, fmt.Sprintf("/fill %d %d %d %d %d %d minecraft:redstone_block strict",
		baseX, y, baseZ, baseX, y, baseZ))
	if _, props := blockProps(t, instance, baseX+1, y, baseZ); props["lit"] != "false" {
		t.Fatal("strict 模式不应触发相邻红石灯点亮")
	}
}

// TestFillResultZeroFailureDestroySameBlockAndRuleLimit 验证命令返回值、
// 零填充报错、destroy 同方块破坏掉落、commandModificationBlockLimit 与 nil 玩家安全。
func TestFillResultZeroFailureDestroySameBlockAndRuleLimit(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.Ops = []string{"Builder"}
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer instance.testWorld().Close()
	var buffer bytes.Buffer
	player := &session{server: instance, writer: &buffer, name: "Builder"}
	w := instance.testWorld()
	stone := registry.BlockStateIDs["minecraft:stone"]

	// 首次填充 4 格应返回 success=true, result=4。
	res := instance.executeCommandWithResult(player, player, commandSourceForSession(player), "/fill 0 100 0 1 100 1 minecraft:stone")
	if !res.success || res.result != 4 {
		t.Fatalf("首次填充结果 = %+v, want success=true result=4", res)
	}
	// 再次填充相同方块应返回 failure（0 变更）。
	buffer.Reset()
	res = instance.executeCommandWithResult(player, player, commandSourceForSession(player), "/fill 0 100 0 1 100 1 minecraft:stone")
	if res.success || res.result != 0 {
		t.Fatalf("零变更填充结果 = %+v, want failure", res)
	}
	if text := sessionOutputText(t, buffer.Bytes()); !strings.Contains(text, "没有填充任何方块") {
		t.Fatalf("零变更提示 = %q", text)
	}

	// destroy 模式下同方块也会破坏并产生掉落（且 nil 玩家不崩溃）。
	w.SetBlock(5, 100, 5, stone)
	res = instance.handleFillCommand(nil, commandSource{dim: world.DimensionOverworld}, "5 100 5 5 100 5 minecraft:stone destroy")
	if !res.success || res.result != 1 {
		t.Fatalf("destroy 同方块结果 = %+v, want success=true result=1", res)
	}

	// commandModificationBlockLimit 限制生效。
	if err := instance.rules.set("minecraft:max_block_modifications", "4"); err != nil {
		t.Fatal(err)
	}
	buffer.Reset()
	res = instance.executeCommandWithResult(player, player, commandSourceForSession(player), "/fill 10 100 10 11 101 11 minecraft:dirt")
	if res.success {
		t.Fatalf("超出 commandModificationBlockLimit=4 时应拒绝，got %+v", res)
	}
	if text := sessionOutputText(t, buffer.Bytes()); !strings.Contains(text, "超出上限 4") {
		t.Fatalf("超限提示 = %q", text)
	}
}
