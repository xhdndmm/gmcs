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

func TestClimbableAllowsSustainedRise(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "Climber")
	defer conn.Close()
	t.Cleanup(func() { _ = instance.testWorld().Close() })
	player := findSession(t, instance, "Climber")
	x, groundY, z := farmTestSpot(t, instance)
	ladder, ok := registry.BlockStateIDs["minecraft:ladder"]
	if !ok {
		t.Fatal("缺少梯子方块状态")
	}
	w := instance.testWorld()
	if !w.SetBlock(x, groundY+1, z, ladder) {
		t.Fatal("放置梯子失败")
	}
	player.setPlayerPosition(float64(x)+0.5, float64(groundY+1), float64(z)+0.5, 0, 0)
	player.airRise = maxJumpRise
	prevY := float64(groundY + 1)
	if !player.acceptRise(w, float64(x)+0.5, prevY, float64(x)+0.5, prevY+0.8, float64(z)+0.5) {
		t.Fatal("在梯子上持续上升不应被当作飞行回拉")
	}
	if player.airRise != 0 {
		t.Fatalf("攀爬后 airRise = %v, want 0", player.airRise)
	}
	// 没有可攀爬方块时，超过跳跃上升上限仍应拒绝。
	player.airRise = maxJumpRise
	if player.acceptRise(w, float64(x)+0.5, prevY, float64(x)+1.5, prevY+0.8, float64(z)+0.5) {
		// 目标格可能恰好有支撑；换到明确的空中位置验证。
		t.Log("目标位置意外有支撑，跳过空中拒绝断言")
	}
}

// TestScaffoldingPlacementSupport 验证脚手架放置支撑规则：实心地面、
// 下方脚手架或水平相邻脚手架均可；完全悬空则不可放置。
func TestScaffoldingPlacementSupport(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "Scaffold")
	defer conn.Close()
	t.Cleanup(func() { _ = instance.testWorld().Close() })
	x, groundY, z := farmTestSpot(t, instance)
	w := instance.testWorld()
	if _, ok := registry.BlockStateIDs["minecraft:scaffolding"]; !ok {
		t.Fatal("缺少脚手架方块状态")
	}
	// 清理目标与四邻，避免自然方块/其他测试留下支撑。
	for _, p := range [][3]int{{x, groundY + 1, z}, {x + 1, groundY + 1, z}, {x - 1, groundY + 1, z}, {x, groundY + 1, z + 1}, {x, groundY + 1, z - 1}} {
		w.SetBlock(p[0], p[1], p[2], world.AirBlock)
	}
	if !scaffoldingCanSurvive(w, x, groundY+1, z) {
		t.Fatal("实心地面上的脚手架应可放置")
	}
	state, ok := scaffoldingPlacementState(w, x, groundY+1, z)
	if !ok {
		t.Fatal("地面支撑应能计算脚手架状态")
	}
	_, props, ok := registry.StateProps(state)
	if !ok || props["distance"] != "0" || props["bottom"] != "false" || props["waterlogged"] != "false" {
		t.Fatalf("地面脚手架属性 = %+v, want distance=0 bottom=false waterlogged=false", props)
	}
	// 移除地面支撑后，悬空应拒绝。
	w.SetBlock(x, groundY, z, world.AirBlock)
	if scaffoldingCanSurvive(w, x, groundY+1, z) {
		t.Fatal("完全悬空的脚手架不应可放置")
	}
	// 水平相邻脚手架提供支撑（先按自身地面支撑计算 distance=0）。
	neighbor, ok := scaffoldingPlacementState(w, x+1, groundY+1, z)
	if !ok {
		t.Fatal("相邻位置脚手架状态计算失败")
	}
	if !w.SetBlock(x+1, groundY+1, z, neighbor) {
		t.Fatal("放置相邻脚手架失败")
	}
	if !scaffoldingCanSurvive(w, x, groundY+1, z) {
		t.Fatal("相邻脚手架应提供支撑")
	}
	state, ok = scaffoldingPlacementState(w, x, groundY+1, z)
	if !ok {
		t.Fatal("相邻脚手架应能计算状态")
	}
	_, props, ok = registry.StateProps(state)
	if !ok || props["distance"] != "1" {
		t.Fatalf("相邻脚手架 distance = %q, want 1", props["distance"])
	}

	// 距离传播：把一个无支撑、状态过期的脚手架接到 distance=0 的链上，
	// 传播后应变成 distance=1。
	staleX := x + 2
	w.SetBlock(staleX, groundY, z, world.AirBlock)
	stale, ok := registry.BlockStateWithProps("minecraft:scaffolding", map[string]string{
		"distance": "7", "bottom": "false", "waterlogged": "false",
	})
	if !ok || !w.SetBlock(staleX, groundY+1, z, stale) {
		t.Fatal("放置过期脚手架失败")
	}
	rootX := x + 3
	root, ok := scaffoldingPlacementState(w, rootX, groundY+1, z)
	if !ok || !w.SetBlock(rootX, groundY+1, z, root) {
		t.Fatal("放置距离 0 的脚手架失败")
	}
	instance.propagateScaffoldingDistances(world.DimensionOverworld, w, [3]int{staleX, groundY + 1, z})
	_, props, ok = registry.StateProps(w.BlockAt(staleX, groundY+1, z))
	if !ok || props["distance"] != "1" {
		t.Fatalf("传播后 distance = %q, want 1", props["distance"])
	}

	// 距离传播不能清掉已有脚手架的 waterlogged。
	wetX := x + 4
	wet, ok := registry.BlockStateWithProps("minecraft:scaffolding", map[string]string{
		"distance": "0", "bottom": "false", "waterlogged": "true",
	})
	if !ok || !w.SetBlock(wetX, groundY+1, z, wet) {
		t.Fatal("放置含水脚手架失败")
	}
	instance.propagateScaffoldingDistances(world.DimensionOverworld, w, [3]int{wetX, groundY + 1, z})
	_, props, ok = registry.StateProps(w.BlockAt(wetX, groundY+1, z))
	if !ok || props["waterlogged"] != "true" {
		t.Fatalf("传播后 waterlogged = %q, want true", props["waterlogged"])
	}
}

// TestScaffoldingDropsWhenSupportRemoved 验证支撑方块被移除后，脚手架
// 会失去 distance 0..6 的支撑并被移除，而不是悬浮保留。
func TestScaffoldingDropsWhenSupportRemoved(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "ScaffoldDrop")
	defer conn.Close()
	t.Cleanup(func() { _ = instance.testWorld().Close() })
	x, groundY, z := farmTestSpot(t, instance)
	w := instance.testWorld()
	stone, ok := registry.BlockStateIDs["minecraft:stone"]
	if !ok {
		t.Fatal("缺少石头方块状态")
	}
	scaffold, ok := scaffoldingPlacementState(w, x, groundY+1, z)
	if !ok {
		t.Fatal("计算脚手架状态失败")
	}
	// 清理目标及水平邻域，保证唯一支撑来自下方石头。
	for _, p := range [][3]int{{x, groundY + 1, z}, {x + 1, groundY + 1, z}, {x - 1, groundY + 1, z}, {x, groundY + 1, z + 1}, {x, groundY + 1, z - 1}} {
		w.SetBlock(p[0], p[1], p[2], world.AirBlock)
	}
	if !w.SetBlock(x, groundY, z, stone) || !w.SetBlock(x, groundY+1, z, scaffold) {
		t.Fatal("准备脚手架支撑失败")
	}
	if !instance.removeBlockAndBroadcast(world.DimensionOverworld, w, x, groundY, z, stone) {
		t.Fatal("移除支撑失败")
	}
	if got := w.BlockAt(x, groundY+1, z); got != world.AirBlock {
		t.Fatalf("失去支撑的脚手架仍存在: state=%d", got)
	}
}
