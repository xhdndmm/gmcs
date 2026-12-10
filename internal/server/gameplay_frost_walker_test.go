//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"io"
	"math"
	"testing"
	"time"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 冰霜行者（minecraft:frost_walker）测试：
//   - 冻结范围与等级半径（原版 f = min(16, 2 + 等级)：I 级 3 格、II 级 4 格，
//     候选格中心到玩家脚部 3D 距离必须 < f）；
//   - 只有“上方是空气的水源（level=0）”会被冻成 age=0 的霜冰，流动水、岩浆、
//     上方被遮挡的水不受影响；
//   - 霜冰在方块光 > 11 - age 时按 age 0→3 老化，age=3 融回水源；
//     方块光不足时不老化（原版 FrostedIceBlock 的计划刻/随机刻光照门槛）；
//   - 无附魔与腾空（onGround=false）时不冻结。
//
// 近似说明（与 player_physics.go 的“冰霜行者”段一致）：老化由
// tickFrostWalkerIce 的每帧玩家遍历推进，延迟取原版 scheduleTick 的随机区间
// （首次 60–120 tick、每级 20–40 tick），未与原版逐 tick 对齐。

// frostWalkerTestPlayer 返回一名带指定冰霜行者等级的假玩家（等级 0 = 普通靴子，
// 无附魔对照）。不加入玩家列表：测试直接调用冻结/老化入口，写包被丢弃。
func frostWalkerTestPlayer(t *testing.T, instance *Server, bootsLevel int32) *session {
	t.Helper()
	player := &session{server: instance, name: "FrostWalker", writer: io.Discard}
	player.uuid = [16]byte{0xf5}
	stack := item.Stack{ItemID: mustItemID(t, "minecraft:diamond_boots"), Count: 1}
	if bootsLevel > 0 {
		id, ok := registry.EnchantmentID("minecraft:frost_walker")
		if !ok {
			t.Fatal("缺少冰霜行者附魔")
		}
		stack.Enchantments = []item.EnchantmentEntry{{ID: id, Level: bootsLevel}}
	}
	player.inventory.Set(item.SlotFeet, stack)
	return player
}

// frostWalkerWaterPad 在封闭测试平台上铺一块水面（水源 level=0，上方空气），
// 返回中心格坐标与水面所在的 y（即霜冰冻结层）。
func frostWalkerWaterPad(t *testing.T, instance *Server, radius int) (int, int, int) {
	t.Helper()
	baseX, floorY, baseZ := fluidBase(t, instance)
	source, ok := fluidSourceState(waterBlockName)
	if !ok {
		t.Fatal("缺少水源方块状态")
	}
	gameWorld := instance.testWorld()
	for dx := -radius - 1; dx <= radius+1; dx++ {
		for dz := -radius - 1; dz <= radius+1; dz++ {
			if !gameWorld.SetBlock(baseX+dx, floorY, baseZ+dz, source) {
				t.Fatalf("放置水源失败 (%d,%d,%d)", baseX+dx, floorY, baseZ+dz)
			}
			if !gameWorld.SetBlock(baseX+dx, floorY+1, baseZ+dz, world.AirBlock) {
				t.Fatalf("清空水面上方失败 (%d,%d,%d)", baseX+dx, floorY+1, baseZ+dz)
			}
		}
	}
	return baseX, floorY, baseZ
}

// frostWalkerPadIsFrostedIce 报告平台上某格是否是霜冰并返回其 age。
func frostWalkerPadIsFrostedIce(t *testing.T, instance *Server, x, y, z int) (int, bool) {
	t.Helper()
	return frostedIceAgeOf(instance.testWorld().BlockAt(x, y, z))
}

// TestFrostWalkerRadiusByLevel 验证冻结半径随附魔等级变化（原版 min(16, 2+等级)）。
func TestFrostWalkerRadiusByLevel(t *testing.T) {
	for _, tc := range []struct {
		level int32
		want  int
	}{
		{0, 0}, {1, 3}, {2, 4},
		// 原版附魔最高 II 级；公式本身的封顶在 16，便于验证 clamp。
		{14, 16}, {20, 16},
	} {
		if got := frostWalkerRadius(tc.level); got != tc.want {
			t.Errorf("frostWalkerRadius(%d) = %d, want %d", tc.level, got, tc.want)
		}
	}
}

// TestFrostWalkerFreezeRadiusByLevel 验证 I 级 3 格、II 级 4 格的冻结范围：
// 边界格（3D 距离 > 半径）保持水源，范围内格变成 age=0 的霜冰。
func TestFrostWalkerFreezeRadiusByLevel(t *testing.T) {
	const padRadius = 5
	cases := []struct {
		name      string
		level     int32
		radius    float64
		frozen    []frostWalkerCell
		notFrozen []frostWalkerCell
	}{
		{
			name:   "I 级半径 3",
			level:  1,
			radius: 3,
			// 距离² = dx²+dz²+0.5²（格中心到脚部的竖直差 0.5）。
			// (2,2)：8.25 < 9 冻结；(3,0)/(0,3)/(3,3)：> 9 保留水源。
			frozen:    []frostWalkerCell{{0, 0, 0}, {2, 0, 2}, {2, 0, 0}},
			notFrozen: []frostWalkerCell{{3, 0, 0}, {0, 0, 3}, {3, 0, 3}},
		},
		{
			name:   "II 级半径 4",
			level:  2,
			radius: 4,
			// (3,0)：9.25 < 16 冻结；(2,3)：13.25 < 16 冻结；
			// (3,3)：18.25 > 16、(4,0)：16.25 > 16 保留水源。
			frozen:    []frostWalkerCell{{0, 0, 0}, {3, 0, 0}, {2, 0, 3}},
			notFrozen: []frostWalkerCell{{3, 0, 3}, {4, 0, 0}},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			instance := newHopperTestServer(t)
			centerX, waterY, centerZ := frostWalkerWaterPad(t, instance, padRadius)
			player := frostWalkerTestPlayer(t, instance, tc.level)
			feetX := float64(centerX) + 0.5
			feetY := float64(waterY) + 1
			feetZ := float64(centerZ) + 0.5

			frozen := instance.freezeFrostWalkerWater(player, instance.testWorld(), feetX, feetY, feetZ, true)
			if frozen == 0 {
				t.Fatal("冰霜行者应冻结脚下的水源")
			}
			for _, cell := range tc.frozen {
				age, ok := frostWalkerPadIsFrostedIce(t, instance, centerX+cell[0], waterY+cell[1], centerZ+cell[2])
				if !ok {
					t.Errorf("格 (%d,%d,%d) 应冻结为霜冰", cell[0], cell[1], cell[2])
					continue
				}
				if age != 0 {
					t.Errorf("格 (%d,%d,%d) 霜冰 age = %d, want 0", cell[0], cell[1], cell[2], age)
				}
			}
			for _, cell := range tc.notFrozen {
				if age, ok := frostWalkerPadIsFrostedIce(t, instance, centerX+cell[0], waterY+cell[1], centerZ+cell[2]); ok {
					t.Errorf("格 (%d,%d,%d) 超出半径 %.0f，不应冻结（age=%d）",
						cell[0], cell[1], cell[2], tc.radius, age)
				}
			}
			// 平台内所有霜冰格到脚部的 3D 距离都必须小于半径。
			limit := tc.radius * tc.radius
			for dx := -padRadius - 1; dx <= padRadius+1; dx++ {
				for dz := -padRadius - 1; dz <= padRadius+1; dz++ {
					if _, ok := frostWalkerPadIsFrostedIce(t, instance, centerX+dx, waterY, centerZ+dz); !ok {
						continue
					}
					ddx := float64(dx)
					ddy := 0.5
					ddz := float64(dz)
					if ddx*ddx+ddy*ddy+ddz*ddz >= limit {
						t.Errorf("格 (%d,%d) 距脚部 %v 格，超出半径 %.0f 却冻结了",
							dx, dz, math.Sqrt(ddx*ddx+ddy*ddy+ddz*ddz), tc.radius)
					}
				}
			}
		})
	}
}

// TestFrostWalkerIgnoresNonSourceWaterAndLava 验证冻结条件只覆盖“上方是空气的
// 水源”：流动水、岩浆、上方被方块遮挡的水、上方是水的水都被保留。
func TestFrostWalkerIgnoresNonSourceWaterAndLava(t *testing.T) {
	instance := newHopperTestServer(t)
	centerX, waterY, centerZ := frostWalkerWaterPad(t, instance, 5)
	gameWorld := instance.testWorld()
	source, ok := fluidSourceState(waterBlockName)
	if !ok {
		t.Fatal("缺少水源方块状态")
	}
	flowing, ok := fluidFlowingState(waterBlockName, 3)
	if !ok {
		t.Fatal("缺少流动水状态")
	}
	lava, ok := fluidSourceState(lavaBlockName)
	if !ok {
		t.Fatal("缺少岩浆源状态")
	}
	// 流动水、岩浆、上方被石头遮挡的水、上方是水的深水格各一格，
	// 全部落在 I 级（半径 3）的冻结范围内。
	flowingPos := [3]int{centerX + 1, waterY, centerZ}
	lavaPos := [3]int{centerX, waterY, centerZ + 1}
	coveredPos := [3]int{centerX + 1, waterY, centerZ + 1}
	deepPos := [3]int{centerX - 1, waterY, centerZ}
	if !gameWorld.SetBlock(flowingPos[0], flowingPos[1], flowingPos[2], flowing) {
		t.Fatal("放置流动水失败")
	}
	if !gameWorld.SetBlock(lavaPos[0], lavaPos[1], lavaPos[2], lava) {
		t.Fatal("放置岩浆失败")
	}
	if !gameWorld.SetBlock(coveredPos[0], coveredPos[1], coveredPos[2], source) ||
		!gameWorld.SetBlock(coveredPos[0], coveredPos[1]+1, coveredPos[2], world.StoneBlock) {
		t.Fatal("放置被遮挡的水失败")
	}
	// 深水格：冰面格上方再放一层水，判定为“上方不是空气”。
	if !gameWorld.SetBlock(deepPos[0], deepPos[1], deepPos[2], source) ||
		!gameWorld.SetBlock(deepPos[0], deepPos[1]+1, deepPos[2], source) {
		t.Fatal("放置深水失败")
	}

	player := frostWalkerTestPlayer(t, instance, 1)
	feetX := float64(centerX) + 0.5
	feetY := float64(waterY) + 1
	feetZ := float64(centerZ) + 0.5
	if frozen := instance.freezeFrostWalkerWater(player, gameWorld, feetX, feetY, feetZ, true); frozen == 0 {
		t.Fatal("脚下水源应被冻结")
	}

	// 脚下中心格是水源，应被冻结。
	if _, isIce := frostWalkerPadIsFrostedIce(t, instance, centerX, waterY, centerZ); !isIce {
		t.Error("脚下的水源应冻结为霜冰")
	}
	for _, tc := range []struct {
		name string
		pos  [3]int
		want uint16
	}{
		{"流动水", flowingPos, flowing},
		{"岩浆", lavaPos, lava},
	} {
		if got := gameWorld.BlockAt(tc.pos[0], tc.pos[1], tc.pos[2]); got != tc.want {
			t.Errorf("%s (%d,%d,%d) 状态 = %d, want %d（不应被冻结）",
				tc.name, tc.pos[0], tc.pos[1], tc.pos[2], got, tc.want)
		}
	}
	if got := gameWorld.BlockAt(coveredPos[0], coveredPos[1], coveredPos[2]); got != source {
		t.Errorf("上方被遮挡的水状态 = %d, want %d（上方不是空气，不应冻结）", got, source)
	}
	if got := gameWorld.BlockAt(deepPos[0], deepPos[1], deepPos[2]); got != source {
		t.Errorf("上方是水的水状态 = %d, want %d（上方不是空气，不应冻结）", got, source)
	}
}

// TestFrostWalkerIceMeltsBackToWater 验证霜冰在方块光满足时按 age 0→3 老化、
// 到 age 3 融回水源，并且融化后停止跟踪该格。
func TestFrostWalkerIceMeltsBackToWater(t *testing.T) {
	instance := newHopperTestServer(t)
	centerX, waterY, centerZ := frostWalkerWaterPad(t, instance, 5)
	gameWorld := instance.testWorld()
	player := frostWalkerTestPlayer(t, instance, 1)
	feetX := float64(centerX) + 0.5
	feetY := float64(waterY) + 1
	feetZ := float64(centerZ) + 0.5
	frozen := instance.freezeFrostWalkerWater(player, gameWorld, feetX, feetY, feetZ, true)
	if frozen == 0 {
		t.Fatal("脚下水源应被冻结")
	}
	if tracked := player.trackFrostWalkerIceCount(); tracked != frozen {
		t.Fatalf("霜冰跟踪格数 = %d, want %d", tracked, frozen)
	}
	// 冻结后把相邻格替换为萤石：中心格的方块光变为 14 > 11 - age，
	// 满足原版 FrostedIcePlayerTick 的光照门槛（该格本身不再是霜冰，
	// 老化时会被移出跟踪表）。
	glowstone, err := registry.BlockStateID("minecraft:glowstone")
	if err != nil {
		t.Fatal(err)
	}
	if !gameWorld.SetBlock(centerX+1, waterY, centerZ, glowstone) {
		t.Fatal("放置萤石失败")
	}
	if light := gameWorld.LightAt(centerX, waterY, centerZ, false); light <= frostWalkerIceLightBase {
		t.Fatalf("中心格方块光 = %d, want > %d", light, frostWalkerIceLightBase)
	}

	source, ok := fluidSourceState(waterBlockName)
	if !ok {
		t.Fatal("缺少水源方块状态")
	}
	// 最坏情况：首次延迟 120 tick + 3 次老化各 40 tick = 240 tick。
	const limit = 400
	seenAges := map[int]bool{}
	meltedAt := -1
	for tick := 1; tick <= limit; tick++ {
		instance.tickFrostWalkerIce([]*session{player})
		if age, isIce := frostWalkerPadIsFrostedIce(t, instance, centerX, waterY, centerZ); isIce {
			seenAges[age] = true
			continue
		}
		meltedAt = tick
		break
	}
	if meltedAt < 0 {
		t.Fatalf("%d tick 内霜冰未融化：age 观测到 %v", limit, seenAges)
	}
	if got := gameWorld.BlockAt(centerX, waterY, centerZ); got != source {
		t.Errorf("融化后方块状态 = %d, want 水源 %d", got, source)
	}
	info, ok := fluidInfoOf(gameWorld.BlockAt(centerX, waterY, centerZ))
	if !ok || !info.source {
		t.Errorf("融化后应是水源（level=0），实际 %+v (ok=%v)", info, ok)
	}
	// 老化是逐级推进的：必须观测到 age 1–3 中的中间等级。
	intermediate := false
	for age := 1; age <= frostWalkerIceMaxAge; age++ {
		if seenAges[age] {
			intermediate = true
		}
	}
	if !intermediate {
		t.Errorf("未观测到中间老化等级：%v", seenAges)
	}
	// 融化成水的格不再需要跟踪（原版计划刻随方块一起消失）。
	centerKey := containerKey{dim: player.dimensionID(), x: centerX, y: waterY, z: centerZ}
	if frostWalkerTracked(player, centerKey) {
		t.Error("融化成水的格仍留在霜冰老化表里")
	}
}

// frostWalkerTracked 报告该格是否仍在会话的霜冰老化表里。
func frostWalkerTracked(player *session, key containerKey) bool {
	player.frostWalkerMu.Lock()
	_, ok := player.frostWalkerIce[key]
	player.frostWalkerMu.Unlock()
	return ok
}

// TestFrostWalkerIceStaysInDark 验证方块光不足时霜冰不老化（原版
// FrostedIceBlock 的光照门槛：方块光 > 11 - age 才融化）。
func TestFrostWalkerIceStaysInDark(t *testing.T) {
	instance := newHopperTestServer(t)
	centerX, waterY, centerZ := frostWalkerWaterPad(t, instance, 3)
	gameWorld := instance.testWorld()
	player := frostWalkerTestPlayer(t, instance, 1)
	feetX := float64(centerX) + 0.5
	feetY := float64(waterY) + 1
	feetZ := float64(centerZ) + 0.5
	frozen := instance.freezeFrostWalkerWater(player, gameWorld, feetX, feetY, feetZ, true)
	if frozen == 0 {
		t.Fatal("脚下水源应被冻结")
	}
	if light := gameWorld.LightAt(centerX, waterY, centerZ, false); light > frostWalkerIceLightBase {
		t.Fatalf("暗处方块光 = %d, want ≤ %d", light, frostWalkerIceLightBase)
	}
	for tick := 0; tick < 400; tick++ {
		instance.tickFrostWalkerIce([]*session{player})
	}
	age, ok := frostWalkerPadIsFrostedIce(t, instance, centerX, waterY, centerZ)
	if !ok {
		t.Fatal("方块光不足时霜冰不应融化")
	}
	if age != 0 {
		t.Errorf("方块光不足时霜冰 age = %d, want 0", age)
	}
	if tracked := player.trackFrostWalkerIceCount(); tracked != frozen {
		t.Errorf("仍应跟踪全部 %d 个霜冰格，实际 %d", frozen, tracked)
	}
}

// TestFrostWalkerWithoutEnchantmentOrOnGround 验证无附魔与腾空时不冻结
// （原版 FrostWalkerEnchantment 只在物品带附魔且实体 onGround 时触发）。
func TestFrostWalkerWithoutEnchantmentOrOnGround(t *testing.T) {
	instance := newHopperTestServer(t)
	centerX, waterY, centerZ := frostWalkerWaterPad(t, instance, 3)
	gameWorld := instance.testWorld()
	source, ok := fluidSourceState(waterBlockName)
	if !ok {
		t.Fatal("缺少水源方块状态")
	}
	feetX := float64(centerX) + 0.5
	feetY := float64(waterY) + 1
	feetZ := float64(centerZ) + 0.5

	// 无附魔对照：普通钻石靴子不冻结任何水源。
	plain := frostWalkerTestPlayer(t, instance, 0)
	if frozen := instance.freezeFrostWalkerWater(plain, gameWorld, feetX, feetY, feetZ, true); frozen != 0 {
		t.Errorf("无附魔冻结格数 = %d, want 0", frozen)
	}
	if got := gameWorld.BlockAt(centerX, waterY, centerZ); got != source {
		t.Errorf("无附魔时脚下状态 = %d, want 水源 %d", got, source)
	}

	// 有附魔但腾空（onGround=false）：不冻结。
	player := frostWalkerTestPlayer(t, instance, 2)
	if frozen := instance.freezeFrostWalkerWater(player, gameWorld, feetX, feetY, feetZ, false); frozen != 0 {
		t.Errorf("腾空时冻结格数 = %d, want 0", frozen)
	}
	if got := gameWorld.BlockAt(centerX, waterY, centerZ); got != source {
		t.Errorf("腾空时脚下状态 = %d, want 水源 %d", got, source)
	}

	// 旁观者不参与方块碰撞（原版 isSpectator 时 noPhysics），不冻结。
	player.gameMode.Store(uint32(config.GameModeSpectator))
	if frozen := instance.freezeFrostWalkerWater(player, gameWorld, feetX, feetY, feetZ, true); frozen != 0 {
		t.Errorf("旁观者冻结格数 = %d, want 0", frozen)
	}
}

// TestFrostWalkerHandleMoveFreezesWater 验证移动包路径的接线：站立移动时
// handleMove 会把脚下水源冻结并登记老化。
func TestFrostWalkerHandleMoveFreezesWater(t *testing.T) {
	instance := newHopperTestServer(t)
	centerX, waterY, centerZ := frostWalkerWaterPad(t, instance, 4)
	player := frostWalkerTestPlayer(t, instance, 1)
	feetX := float64(centerX) + 0.5
	feetY := float64(waterY) + 1
	feetZ := float64(centerZ) + 0.5
	// 起点在西侧两格（同区块），终点是被水覆盖的中心格。
	player.setPlayerPosition(feetX-2, feetY, feetZ, 0, 0)
	player.centerChunk = world.ChunkPos{X: centerX >> 4, Z: centerZ >> 4}
	player.handleMove(feetX, feetY, feetZ, 0, 0, false, time.Now())

	if _, ok := frostWalkerPadIsFrostedIce(t, instance, centerX, waterY, centerZ); !ok {
		t.Fatal("移动包路径应冻结脚下的水源")
	}
	if tracked := player.trackFrostWalkerIceCount(); tracked == 0 {
		t.Fatal("冻结后的霜冰应登记到老化表")
	}
}
