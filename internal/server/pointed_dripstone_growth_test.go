//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// TestPointedDripstoneThicknessCalculation 锁定 calculateDripstoneThickness
// 的 tip/frustum/middle/base 与 tip_merge 规则。
func TestPointedDripstoneThicknessCalculation(t *testing.T) {
	instance := newHopperTestServer(t)
	w := instance.testWorld()
	groundY := hopperTestPad(t, instance, 0, 0, 12)
	x, z := 0, 0
	baseY := groundY + 6
	downTip := dripstoneStateForTest(t, pointedDripstoneThicknessTip, true, false)
	downFrustum := dripstoneStateForTest(t, 2, true, false)
	upTip := dripstoneStateForTest(t, pointedDripstoneThicknessTip, false, false)

	// 前方（下方）空气 → tip。
	if got := pointedDripstoneThickness(w, x, baseY, z, true, false); got != pointedDripstoneThicknessTip {
		t.Fatalf("前方空气厚度 = %d, want tip", got)
	}
	// 前方同向 tip → frustum。
	if !w.SetBlock(x, baseY-1, z, downTip) {
		t.Fatal("放置 tip 失败")
	}
	if got := pointedDripstoneThickness(w, x, baseY, z, true, false); got != 2 {
		t.Fatalf("前方 tip 厚度 = %d, want frustum", got)
	}
	// 前方 frustum 且后方同向 → middle；后方不同向/空气 → base。
	if !w.SetBlock(x, baseY-1, z, downFrustum) {
		t.Fatal("放置 frustum 失败")
	}
	if got := pointedDripstoneThickness(w, x, baseY, z, true, false); got != 4 {
		t.Fatalf("后方空气厚度 = %d, want base", got)
	}
	if !w.SetBlock(x, baseY+1, z, downTip) {
		t.Fatal("放置后方同向锥体失败")
	}
	if got := pointedDripstoneThickness(w, x, baseY, z, true, false); got != 3 {
		t.Fatalf("后方同向厚度 = %d, want middle", got)
	}
	// 前方反向 tip → merged 或普通 tip。
	if !w.SetBlock(x, baseY-1, z, upTip) {
		t.Fatal("放置反向 tip 失败")
	}
	if got := pointedDripstoneThickness(w, x, baseY, z, true, false); got != pointedDripstoneThicknessTip {
		t.Fatalf("前方反向 tip（merged=false）厚度 = %d, want tip", got)
	}
	if got := pointedDripstoneThickness(w, x, baseY, z, true, true); got != pointedDripstoneThicknessTipMerge {
		t.Fatalf("前方反向 tip（merged=true）厚度 = %d, want tip_merge", got)
	}
}

// TestPointedDripstoneThicknessUpdatesOnNeighborChange 验证放置/移除相邻锥体
// 后自动重算厚度（tip → frustum → tip）。
func TestPointedDripstoneThicknessUpdatesOnNeighborChange(t *testing.T) {
	instance := newHopperTestServer(t)
	w := instance.testWorld()
	groundY := hopperTestPad(t, instance, 0, 0, 12)
	x, z := 0, 0
	stone := registry.BlockStateIDs["minecraft:stone"]
	topY := groundY + 5
	tip := dripstoneStateForTest(t, pointedDripstoneThicknessTip, true, false)
	if !w.SetBlock(x, topY+1, z, stone) ||
		!w.SetBlock(x, topY, z, tip) {
		t.Fatal("搭建测试结构失败")
	}
	// 下方加入另一段 tip 后，上方由 tip 变为 frustum。
	if !w.SetBlock(x, topY-1, z, tip) {
		t.Fatal("放置下方 tip 失败")
	}
	instance.broadcastBlockUpdate(world.DimensionOverworld, x, topY-1, z, int32(tip))
	if got := w.BlockAt(x, topY, z); got != dripstoneStateForTest(t, 2, true, false) {
		t.Fatalf("加入下方锥体后上方厚度状态 = %d, want frustum", got)
	}
	// 移除下方锥体后，上方恢复 tip。
	w.SetBlock(x, topY-1, z, world.AirBlock)
	instance.broadcastBlockUpdate(world.DimensionOverworld, x, topY-1, z, int32(world.AirBlock))
	if got := w.BlockAt(x, topY, z); got != tip {
		t.Fatalf("移除下方锥体后上方状态 = %d, want tip", got)
	}
}

// TestPointedDripstoneGrowthMergesAndGrows 验证随机刻生长条件：水源+滴水石块
// 下方锥体按随机分支向下延长或在下方支撑面生成石笋；反向 tip 相遇时合并
// 为 tip_merge。
func TestPointedDripstoneGrowthMergesAndGrows(t *testing.T) {
	instance := newHopperTestServer(t)
	w := instance.testWorld()
	groundY := hopperTestPad(t, instance, 0, 0, 12)
	dim := world.DimensionOverworld
	x, z := 0, 0
	water, ok := fluidSourceState(waterBlockName)
	if !ok {
		t.Fatal("缺少水源状态")
	}
	dripBlock := registry.BlockStateIDs["minecraft:dripstone_block"]
	tipDown := dripstoneStateForTest(t, pointedDripstoneThicknessTip, true, false)
	tipUp := dripstoneStateForTest(t, pointedDripstoneThicknessTip, false, false)
	startY := groundY + 4
	if !w.SetBlock(x, startY+2, z, water) ||
		!w.SetBlock(x, startY+1, z, dripBlock) ||
		!w.SetBlock(x, startY, z, tipDown) {
		t.Fatal("搭建生长测试结构失败")
	}
	grown := false
	for i := 0; i < 32 && !grown; i++ {
		grown = instance.growPointedDripstoneIfPossible(w, dim, x, startY, z, tipDown)
	}
	if !grown {
		t.Fatal("符合水源+滴水石块条件的锥体未生长")
	}
	// 两个分支：向下延长（startY-1）或在支撑面生成石笋（startY-2/更低）。
	foundGrowth := false
	for y := startY - 1; y >= groundY+1; y-- {
		if _, ok := pointedDripstonePropertiesOf(w.BlockAt(x, y, z)); ok {
			foundGrowth = true
			break
		}
	}
	if !foundGrowth {
		t.Fatal("生长后下方未出现滴水石锥")
	}

	// 合并：上下两个反向 tip 相遇时双方变为 tip_merge。
	mergeY := groundY + 8
	ceilY := mergeY + 2
	if !w.SetBlock(x, ceilY, z, registry.BlockStateIDs["minecraft:stone"]) ||
		!w.SetBlock(x, mergeY+1, z, tipDown) ||
		!w.SetBlock(x, mergeY, z, tipUp) ||
		!w.SetBlock(x, mergeY-1, z, registry.BlockStateIDs["minecraft:stone"]) {
		t.Fatal("搭建合并测试结构失败")
	}
	if !instance.growPointedDripstone(w, dim, x, mergeY+1, z, true) {
		t.Fatal("反向 tip 生长合并失败")
	}
	wantMergeDown := dripstoneStateForTest(t, pointedDripstoneThicknessTipMerge, true, false)
	wantMergeUp := dripstoneStateForTest(t, pointedDripstoneThicknessTipMerge, false, false)
	if got := w.BlockAt(x, mergeY+1, z); got != wantMergeDown {
		t.Fatalf("上方合并状态 = %d, want %d", got, wantMergeDown)
	}
	if got := w.BlockAt(x, mergeY, z); got != wantMergeUp {
		t.Fatalf("下方合并状态 = %d, want %d", got, wantMergeUp)
	}
}

// TestPointedDripstonePlacementStateAndWaterlogged 验证放置时按点击面选择
// 朝上/朝下、计算厚度、水中放置 waterlogged=true，并拒绝水平点击。
func TestPointedDripstonePlacementStateAndWaterlogged(t *testing.T) {
	instance := newHopperTestServer(t)
	w := instance.testWorld()
	groundY := hopperTestPad(t, instance, 0, 0, 8)
	x, z := 0, 0
	player := newOfflineTestSession(t, instance, "DripPlacer", 77, nil)
	player.setPlayerPosition(float64(x)+0.5, float64(groundY+2), float64(z)+1.5, 0, 0)
	f30InteractHold(t, player, pointedDripstoneBlockName)

	// 点击顶面 → 朝上石笋 tip。
	f30InteractUse(player, x, groundY, z, 1)
	wantUp := dripstoneStateForTest(t, pointedDripstoneThicknessTip, false, false)
	if got := w.BlockAt(x, groundY+1, z); got != wantUp {
		t.Fatalf("顶面放置状态 = %d, want 朝上 tip %d", got, wantUp)
	}

	// 点击底面（在头顶方块底面）→ 朝下石钟乳 tip。
	headY := groundY + 5
	if !w.SetBlock(x, headY, z, registry.BlockStateIDs["minecraft:stone"]) {
		t.Fatal("放置天花板失败")
	}
	player.setPlayerPosition(float64(x)+0.5, float64(groundY+2), float64(z)+1.5, 0, 0)
	f30InteractHold(t, player, pointedDripstoneBlockName)
	f30InteractUse(player, x, headY, z, 0)
	wantDown := dripstoneStateForTest(t, pointedDripstoneThicknessTip, true, false)
	if got := w.BlockAt(x, headY-1, z); got != wantDown {
		t.Fatalf("底面放置状态 = %d, want 朝下 tip %d", got, wantDown)
	}

	// 目标格是水：waterlogged=true。先清空整列，避免上方已有锥体触发合并。
	for cy := groundY + 1; cy <= groundY+7; cy++ {
		w.SetBlock(x, cy, z, world.AirBlock)
	}
	waterY := groundY + 3
	water, ok := fluidSourceState(waterBlockName)
	if !ok {
		t.Fatal("缺少水源状态")
	}
	if !w.SetBlock(x, waterY, z, water) || !w.SetBlock(x, waterY-1, z, registry.BlockStateIDs["minecraft:stone"]) {
		t.Fatal("搭建水中放置结构失败")
	}
	player.setPlayerPosition(float64(x)+0.5, float64(waterY), float64(z)+1.5, 0, 0)
	f30InteractHold(t, player, pointedDripstoneBlockName)
	f30InteractUse(player, x, waterY-1, z, 1)
	wantWet := dripstoneStateForTest(t, pointedDripstoneThicknessTip, false, true)
	if got := w.BlockAt(x, waterY, z); got != wantWet {
		t.Fatalf("水中放置状态 = %d, want waterlogged tip %d", got, wantWet)
	}

	// 水平点击面不放置。
	sideX := x + 2
	if !w.SetBlock(sideX, groundY+1, z, registry.BlockStateIDs["minecraft:stone"]) {
		t.Fatal("放置侧墙失败")
	}
	player.setPlayerPosition(float64(sideX)+0.5, float64(groundY+1), float64(z)+1.5, 0, 0)
	f30InteractHold(t, player, pointedDripstoneBlockName)
	f30InteractUse(player, sideX, groundY+1, z, 2) // 北面
	if got := w.BlockAt(sideX, groundY+1, z-1); got != world.AirBlock {
		t.Fatalf("水平点击不应放置滴水石锥：state=%d", got)
	}
}

// TestPointedDripstoneBrokenByFastProjectile 验证速度 > 0.6 的弹射物命中时
// 破坏滴水石锥并掉落物品。
func TestPointedDripstoneBrokenByFastProjectile(t *testing.T) {
	instance := newHopperTestServer(t)
	w := instance.testWorld()
	groundY := hopperTestPad(t, instance, 0, 0, 10)
	x, z := 0, 0
	y := groundY + 4
	stone := registry.BlockStateIDs["minecraft:stone"]
	tip := dripstoneStateForTest(t, pointedDripstoneThicknessTip, true, false)
	if !w.SetBlock(x, y+1, z, stone) || !w.SetBlock(x, y, z, tip) {
		t.Fatal("搭建投射物测试结构失败")
	}
	instance.arrowsEnabled = true
	if instance.arrows == nil {
		instance.arrows = make(map[int32]*arrowEntity)
	}
	player := newOfflineTestSession(t, instance, "DripArrow", 78, nil)
	arrow := &arrowEntity{
		ID: instance.entityIDs.Add(1), Dim: world.DimensionOverworld,
		X: 1.5, Y: float64(y) + 0.5, Z: 0.5,
		VelX: -1.0, VelY: 0, VelZ: 0,
		Yaw: 180, Damage: 1, OwnerID: player.entityID,
	}
	instance.entityMu.Lock()
	instance.arrows[arrow.ID] = arrow
	instance.entityMu.Unlock()
	instance.tickArrows(nil)

	if got := w.BlockAt(x, y, z); got != world.AirBlock {
		t.Fatalf("高速弹射物未破坏滴水石锥：state=%d", got)
	}
	if got := specialSupportTestDropCount(t, instance, pointedDripstoneBlockName); got != 1 {
		t.Fatalf("弹射物破坏滴水石锥掉落 = %d, want 1", got)
	}
}

// TestPointedDripstoneWaterloggedStateHelpers 验证含水状态构造及 canDrip 门控。
func TestPointedDripstoneWaterloggedStateHelpers(t *testing.T) {
	base, ok := registry.BlockStateIDs[pointedDripstoneBlockName]
	if !ok {
		t.Fatal("缺少 pointed_dripstone")
	}
	wet, ok := pointedDripstoneStateFor(base, pointedDripstoneThicknessTip, true, true)
	if !ok {
		t.Fatal("构造含水锥体失败")
	}
	p, ok := pointedDripstonePropertiesOf(wet)
	if !ok || !p.stalactite || !p.waterlogged || p.thickness != pointedDripstoneThicknessTip {
		t.Fatalf("含水状态属性 = %+v ok=%v", p, ok)
	}
	if canDripFromPointedDripstone(wet) {
		t.Fatal("含水锥尖不应滴水")
	}
	dry, ok := pointedDripstoneDryState(wet)
	if !ok {
		t.Fatal("去除含水失败")
	}
	dp, ok := pointedDripstonePropertiesOf(dry)
	if !ok || dp.waterlogged || !canDripFromPointedDripstone(dry) {
		t.Fatalf("去水状态属性 = %+v ok=%v canDrip=%v", dp, ok, canDripFromPointedDripstone(dry))
	}
}
