//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 雪层逐格融化（trySnowMeltAt）的测试。
//
// 原版 SnowLayerBlock.randomTick 对每个雪层方块位置单独判定，与它是不是
// 列顶无关。这里覆盖三种情况：列顶雪层融化（含掉落）、被上方方块遮住的
// 雪层融化、非雪层/低光不融化。降水与积雪逻辑本身由
// precipitation_test.go / weather_snow_freeze_test.go 覆盖。

// snowMeltDropItems 返回当前全部掉落物实体（调用方负责断言数量）。
func snowMeltDropItems(instance *Server) []*itemEntity {
	instance.entityMu.Lock()
	defer instance.entityMu.Unlock()
	drops := make([]*itemEntity, 0, len(instance.items))
	for _, e := range instance.items {
		drops = append(drops, e)
	}
	return drops
}

// TestTrySnowMeltColumnTopSnowMelts 验证列顶雪层在方块光 > 11 时融化，
// 并按既有掉落表掉落 1 个 minecraft:snow。
func TestTrySnowMeltColumnTopSnowMelts(t *testing.T) {
	instance := newHopperTestServer(t)
	w := instance.testWorld()
	baseX, floorY, baseZ := fluidBase(t, instance)
	snow, ok := snowLayerState(1)
	if !ok {
		t.Fatal("缺少雪层方块状态")
	}
	glowstone, err := registry.BlockStateID("minecraft:glowstone")
	if err != nil {
		t.Fatal(err)
	}
	if !w.SetBlock(baseX, floorY, baseZ, snow) {
		t.Fatal("放置雪层失败")
	}
	if !w.SetBlock(baseX+1, floorY, baseZ, glowstone) {
		t.Fatal("放置发光方块失败")
	}
	if light := w.LightAt(baseX, floorY, baseZ, false); light <= snowMeltBlockLight {
		t.Fatalf("雪层方块光 = %d, want > %d", light, snowMeltBlockLight)
	}

	if !instance.trySnowMelt(w, baseX, baseZ) {
		t.Fatal("列顶雪层应融化（方块光 > 11）")
	}
	if got := w.BlockAt(baseX, floorY, baseZ); got != world.AirBlock {
		t.Fatalf("融化后方块 = %d, want 空气", got)
	}

	snowItem, err := registry.ItemID("minecraft:snowball")
	if err != nil {
		t.Fatal(err)
	}
	drops := snowMeltDropItems(instance)
	if len(drops) != 1 {
		t.Fatalf("融化掉落物数量 = %d, want 1", len(drops))
	}
	if drops[0].Stack.ItemID != snowItem || drops[0].Stack.Count != 1 {
		t.Fatalf("融化掉落物 = {%d, %d}, want {minecraft:snowball, 1}",
			drops[0].Stack.ItemID, drops[0].Stack.Count)
	}
}

// TestTrySnowMeltAtMeltsCoveredSnow 验证不在列顶、被上方方块遮住的雪层也能
// 融化：按列顶的 trySnowMelt 判定不到它，逐格的 trySnowMeltAt 可以。
func TestTrySnowMeltAtMeltsCoveredSnow(t *testing.T) {
	instance := newHopperTestServer(t)
	w := instance.testWorld()
	baseX, floorY, baseZ := fluidBase(t, instance)
	snow, ok := snowLayerState(1)
	if !ok {
		t.Fatal("缺少雪层方块状态")
	}
	glowstone, err := registry.BlockStateID("minecraft:glowstone")
	if err != nil {
		t.Fatal(err)
	}
	if !w.SetBlock(baseX, floorY, baseZ, snow) {
		t.Fatal("放置雪层失败")
	}
	if !w.SetBlock(baseX, floorY+1, baseZ, world.StoneBlock) {
		t.Fatal("放置上方遮盖方块失败")
	}
	if !w.SetBlock(baseX+1, floorY, baseZ, glowstone) {
		t.Fatal("放置发光方块失败")
	}
	if light := w.LightAt(baseX, floorY, baseZ, false); light <= snowMeltBlockLight {
		t.Fatalf("被遮住的雪层方块光 = %d, want > %d", light, snowMeltBlockLight)
	}
	column, ok := w.ColumnAt(baseX, baseZ)
	if !ok || !column.HasTop || column.TopY != floorY+1 || column.TopState != world.StoneBlock {
		t.Fatalf("列顶 = (%d, %d), want 遮盖用的石头 (%d, %d)",
			column.TopY, column.TopState, floorY+1, world.StoneBlock)
	}
	if instance.trySnowMelt(w, baseX, baseZ) {
		t.Fatal("列顶是石头时按列顶判定不应融化下方的雪层")
	}
	if !instance.trySnowMeltAt(w, baseX, floorY, baseZ) {
		t.Fatal("被上方方块遮住的雪层也应融化（方块光 > 11）")
	}
	if got := w.BlockAt(baseX, floorY, baseZ); got != world.AirBlock {
		t.Fatalf("被遮住的雪层融化后 = %d, want 空气", got)
	}
	if got := w.BlockAt(baseX, floorY+1, baseZ); got != world.StoneBlock {
		t.Fatalf("上方遮盖方块 = %d, want 石头 %d（不应被移除）", got, world.StoneBlock)
	}
}

// TestTrySnowMeltAtIgnoresNonSnowAndLowLight 验证融化随机刻的门槛：
// 非雪层方块（石头、雪块）不融化、方块光 ≤ 11 的雪层不融化。
func TestTrySnowMeltAtIgnoresNonSnowAndLowLight(t *testing.T) {
	instance := newHopperTestServer(t)
	w := instance.testWorld()
	baseX, floorY, baseZ := fluidBase(t, instance)
	snow, ok := snowLayerState(1)
	if !ok {
		t.Fatal("缺少雪层方块状态")
	}
	glowstone, err := registry.BlockStateID("minecraft:glowstone")
	if err != nil {
		t.Fatal(err)
	}
	snowBlock, err := registry.BlockStateID("minecraft:snow_block")
	if err != nil {
		t.Fatal(err)
	}
	// 玻璃不遮挡方块光，用于确认“非雪层”判定不依赖光照（不透明方块自己
	// 那格的方块光本就是 0，挡不住类型判定）。
	glass, err := registry.BlockStateID("minecraft:glass")
	if err != nil {
		t.Fatal(err)
	}
	if !w.SetBlock(baseX, floorY, baseZ, glass) {
		t.Fatal("放置玻璃失败")
	}
	if !w.SetBlock(baseX+1, floorY, baseZ, glowstone) {
		t.Fatal("放置发光方块失败")
	}
	if light := w.LightAt(baseX, floorY, baseZ, false); light <= snowMeltBlockLight {
		t.Fatalf("亮处玻璃方块光 = %d, want > %d", light, snowMeltBlockLight)
	}
	if instance.trySnowMeltAt(w, baseX, floorY, baseZ) {
		t.Fatal("玻璃不应被融化随机刻移除")
	}
	if got := w.BlockAt(baseX, floorY, baseZ); got != glass {
		t.Fatalf("亮处玻璃 = %d, want %d", got, glass)
	}

	// 雪块没有该随机刻，亮处也不被移除。
	if !w.SetBlock(baseX, floorY, baseZ, snowBlock) {
		t.Fatal("放置雪块失败")
	}
	if instance.trySnowMeltAt(w, baseX, floorY, baseZ) {
		t.Fatal("雪块不应被融化随机刻移除")
	}
	if got := w.BlockAt(baseX, floorY, baseZ); got != snowBlock {
		t.Fatalf("雪块状态 = %d, want %d", got, snowBlock)
	}

	// 暗处雪层：方块光 ≤ 11 时保留（该列天空光仍是 15，确认日光不融雪）。
	darkX := baseX + 15
	if !w.SetBlock(darkX, floorY, baseZ, snow) {
		t.Fatal("放置暗处雪层失败")
	}
	if light := w.LightAt(darkX, floorY, baseZ, false); light > snowMeltBlockLight {
		t.Fatalf("暗处方块光 = %d, want ≤ %d", light, snowMeltBlockLight)
	}
	if instance.trySnowMeltAt(w, darkX, floorY, baseZ) {
		t.Fatal("方块光 ≤ 11 的雪层不应融化")
	}
	if layers, isSnow := snowLayerCount(w.BlockAt(darkX, floorY, baseZ)); !isSnow || layers != 1 {
		t.Fatalf("暗处雪层 = %d 层 (isSnow=%v), want 1 层", layers, isSnow)
	}

	// 世界高度之外的坐标（读作空气）不会被误判为雪层。
	if instance.trySnowMeltAt(w, baseX, world.WorldMinY+world.WorldHeight, baseZ) {
		t.Fatal("世界高度之外不应有融化")
	}
}
