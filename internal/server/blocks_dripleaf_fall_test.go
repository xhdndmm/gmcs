//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"io"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 大滴水叶（minecraft:big_dripleaf）倾斜：
//   - 状态布局派生（1.21.11 reports/blocks.json：facing 外层 × tilt 中层 ×
//     waterlogged 内层，见 blocks.go 的 bigDripleafRangeOf 注释）；
//   - 实体脚部站在叶面格内 20 tick 后倾斜为 full，并保留 facing/waterlogged；
//   - 完全倾斜时把站着的玩家/生物下推到方块底面之下；
//   - 实体离开后计划刻把倾斜恢复为 none；
//   - 其它方块不启动倾斜计时。
//
// 已知限制：gmcs 没有该方块的碰撞盒（tools/genregistries/shapes.go 的
// emptyTypes），因此站立判定用“脚部所在格”近似、下落用位置下推近似，
// 不表示服务端已实现该方块的碰撞或倾斜动画。

// dripleafTestServer 创建只含主世界、无生物的测试服务器。
func dripleafTestServer(t *testing.T) *Server {
	t.Helper()
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = instance.testWorld().Close() })
	return instance
}

// dripleafTestPlayer 注册一个已加入主世界的假玩家（无网络连接，写包丢弃）。
func dripleafTestPlayer(t *testing.T, instance *Server, name string) *session {
	t.Helper()
	player := &session{server: instance, name: name, writer: io.Discard}
	player.uuid = [16]byte{0xd1}
	player.joined.Store(true)
	instance.mu.Lock()
	instance.players[player.uuid] = player
	instance.publishPlayersSnapshotLocked()
	instance.mu.Unlock()
	t.Cleanup(func() {
		instance.mu.Lock()
		delete(instance.players, player.uuid)
		instance.publishPlayersSnapshotLocked()
		instance.mu.Unlock()
	})
	return player
}

// dripleafTestMob 生成一只测试生物并登记清理。
func dripleafTestMob(t *testing.T, instance *Server, x, y, z float64) *mob {
	t.Helper()
	m := instance.addMob(world.DimensionOverworld, mobPig, x, y, z)
	if m == nil {
		t.Fatal("无法生成测试生物")
	}
	t.Cleanup(func() {
		instance.entityMu.Lock()
		delete(instance.mobs, m.ID)
		instance.entityMu.Unlock()
	})
	return m
}

// dripleafTick 推进一帧大滴水叶逻辑：站立计时 + 计划刻结算。顺序与 tickFrame
// 一致，但不推进其它世界模拟，避免测试依赖地形/生物 AI。
func dripleafTick(instance *Server) {
	instance.tickBigDripleaf(instance.playerSnapshot())
	instance.tickRedstoneOnce()
}

// dripleafStateRange 返回大滴水叶的状态区间。
func dripleafStateRange(t *testing.T) registry.BlockStateRange {
	t.Helper()
	defaultState, ok := registry.BlockStateIDs[bigDripleafBlockName]
	if !ok {
		t.Fatalf("缺少方块 %s", bigDripleafBlockName)
	}
	r, ok := registry.BlockStateRangeOf(defaultState)
	if !ok {
		t.Fatal("缺少大滴水叶状态区间")
	}
	return r
}

// placeDripleafTestBlock 在测试地形上方放置大滴水叶并返回方块坐标。
func placeDripleafTestBlock(t *testing.T, instance *Server, state uint16) (int, int, int) {
	t.Helper()
	x, y, z := 2, 65, 2
	if !instance.testWorld().SetBlock(x, y, z, state) {
		t.Fatalf("无法放置大滴水叶 (%d,%d,%d)", x, y, z)
	}
	return x, y, z
}

// TestBigDripleafStateLayout 固定派生逻辑依赖的状态布局：32 个状态、
// waterlogged 最内层（dry/wet 相邻且 true 在前）、tilt 每级 2 个状态、
// facing 每级 8 个状态，默认状态是“北/无倾斜/不含水”。
func TestBigDripleafStateLayout(t *testing.T) {
	r := dripleafStateRange(t)
	if got := int(r.End-r.Start) + 1; got != bigDripleafStateCount {
		t.Fatalf("状态数 = %d，want %d", got, bigDripleafStateCount)
	}
	defaultState := registry.BlockStateIDs[bigDripleafBlockName]
	if defaultState != r.Start+1 {
		t.Fatalf("默认状态 = %d，want %d（north/none/不含水）", defaultState, r.Start+1)
	}
	if registry.BlockStateWaterlogged(defaultState) {
		t.Fatal("默认状态不应含水")
	}
	for facing := 0; facing < 4; facing++ {
		for tilt := bigDripleafTiltNone; tilt <= bigDripleafTiltFull; tilt++ {
			for wet := 0; wet < 2; wet++ {
				state := r.Start + uint16(facing*bigDripleafFacingStride+tilt*bigDripleafTiltStride+wet)
				gotTilt, ok := bigDripleafTiltOf(state)
				if !ok || gotTilt != tilt {
					t.Fatalf("状态 %d 的 tilt = %d（ok=%v），want %d", state, gotTilt, ok, tilt)
				}
				wetFlag := registry.BlockStateWaterlogged(state)
				if wetFlag != (wet == 0) {
					t.Fatalf("状态 %d 的 waterlogged = %v，want %v", state, wetFlag, wet == 0)
				}
				next, ok := bigDripleafStateWithTilt(state, bigDripleafTiltFull)
				if !ok {
					t.Fatalf("状态 %d 无法改为 tilt=full", state)
				}
				if int(next-r.Start)/bigDripleafFacingStride != facing {
					t.Fatalf("状态 %d → %d 改变了 facing", state, next)
				}
				if registry.BlockStateWaterlogged(next) != wetFlag {
					t.Fatalf("状态 %d → %d 改变了 waterlogged", state, next)
				}
			}
		}
	}
	// 非大滴水叶状态必须 fail-closed。
	stone := registry.BlockStateIDs["minecraft:stone"]
	if _, ok := bigDripleafTiltOf(stone); ok {
		t.Fatal("石头状态不应被识别为大滴水叶")
	}
	if _, ok := bigDripleafStateWithTilt(stone, bigDripleafTiltFull); ok {
		t.Fatal("石头状态不应能改成倾斜状态")
	}
}

// TestBigDripleafTiltsAfterStandingTicks 验证站在叶面上满 20 tick 才倾斜。
func TestBigDripleafTiltsAfterStandingTicks(t *testing.T) {
	instance := dripleafTestServer(t)
	w := instance.testWorld()
	state := registry.BlockStateIDs[bigDripleafBlockName]
	x, y, z := placeDripleafTestBlock(t, instance, state)
	player := dripleafTestPlayer(t, instance, "Dripleaf")
	// 原版叶面站立高度是 11/16（见 blocks.go 的布局注释），脚部仍在该方块格内。
	player.setPlayerPosition(float64(x)+0.5, float64(y)+0.6875, float64(z)+0.5, 0, 0)

	for i := 0; i < bigDripleafTiltTicks-1; i++ {
		dripleafTick(instance)
	}
	if tilt, ok := bigDripleafTiltOf(w.BlockAt(x, y, z)); !ok || tilt != bigDripleafTiltNone {
		t.Fatalf("第 %d tick 已倾斜：tilt=%d（ok=%v）", bigDripleafTiltTicks-1, tilt, ok)
	}
	dripleafTick(instance)
	if tilt, ok := bigDripleafTiltOf(w.BlockAt(x, y, z)); !ok || tilt != bigDripleafTiltFull {
		t.Fatalf("第 %d tick 未完全倾斜：tilt=%d（ok=%v）", bigDripleafTiltTicks, tilt, ok)
	}
}

// TestBigDripleafKeepsFacingAndWaterlogged 验证倾斜只改 tilt：
// 从“西向/含水的无倾斜”状态倾斜后 facing 分组与 waterlogged 都不变。
func TestBigDripleafKeepsFacingAndWaterlogged(t *testing.T) {
	instance := dripleafTestServer(t)
	w := instance.testWorld()
	r := dripleafStateRange(t)
	// facing=west 是第 3 个 facing 分组（步长 8），waterlogged=true 是该组最内层首状态。
	state := r.Start + uint16(2*bigDripleafFacingStride)
	if !registry.BlockStateWaterlogged(state) {
		t.Fatalf("状态 %d 应为含水状态", state)
	}
	x, y, z := placeDripleafTestBlock(t, instance, state)
	player := dripleafTestPlayer(t, instance, "WetDripleaf")
	player.setPlayerPosition(float64(x)+0.5, float64(y)+0.6875, float64(z)+0.5, 0, 0)

	for i := 0; i < bigDripleafTiltTicks; i++ {
		dripleafTick(instance)
	}
	tilted := w.BlockAt(x, y, z)
	if tilt, ok := bigDripleafTiltOf(tilted); !ok || tilt != bigDripleafTiltFull {
		t.Fatalf("倾斜后 tilt = %d（ok=%v），want full", tilt, ok)
	}
	if !registry.BlockStateWaterlogged(tilted) {
		t.Fatal("倾斜后 waterlogged 未保留")
	}
	if int(tilted-r.Start)/bigDripleafFacingStride != 2 {
		t.Fatalf("倾斜后 facing 分组 = %d，want 2", int(tilted-r.Start)/bigDripleafFacingStride)
	}
}

// TestBigDripleafDropsStandingPlayer 验证完全倾斜时把玩家下推到方块底面之下。
func TestBigDripleafDropsStandingPlayer(t *testing.T) {
	instance := dripleafTestServer(t)
	state := registry.BlockStateIDs[bigDripleafBlockName]
	x, y, z := placeDripleafTestBlock(t, instance, state)
	player := dripleafTestPlayer(t, instance, "Falling")
	player.setPlayerPosition(float64(x)+0.5, float64(y)+0.6875, float64(z)+0.5, 0, 0)

	for i := 0; i < bigDripleafTiltTicks; i++ {
		dripleafTick(instance)
	}
	_, feetY, _, _, _ := player.playerPosition()
	if feetY >= float64(y) {
		t.Fatalf("玩家脚部 Y = %v，未被下推到方块底面（%d）之下", feetY, y)
	}
}

// TestBigDripleafDropsStandingMob 验证生物同样在完全倾斜时被下推。
func TestBigDripleafDropsStandingMob(t *testing.T) {
	instance := dripleafTestServer(t)
	state := registry.BlockStateIDs[bigDripleafBlockName]
	x, y, z := placeDripleafTestBlock(t, instance, state)
	m := dripleafTestMob(t, instance, float64(x)+0.5, float64(y)+0.6875, float64(z)+0.5)

	for i := 0; i < bigDripleafTiltTicks; i++ {
		dripleafTick(instance)
	}
	instance.entityMu.Lock()
	mobY := m.Y
	instance.entityMu.Unlock()
	if mobY >= float64(y) {
		t.Fatalf("生物 Y = %v，未被下推到方块底面（%d）之下", mobY, y)
	}
}

// TestBigDripleafRestoresAfterEntityLeaves 验证实体离开后计划刻把倾斜恢复为 none。
func TestBigDripleafRestoresAfterEntityLeaves(t *testing.T) {
	instance := dripleafTestServer(t)
	w := instance.testWorld()
	state := registry.BlockStateIDs[bigDripleafBlockName]
	x, y, z := placeDripleafTestBlock(t, instance, state)
	player := dripleafTestPlayer(t, instance, "Leaving")
	player.setPlayerPosition(float64(x)+0.5, float64(y)+0.6875, float64(z)+0.5, 0, 0)

	for i := 0; i < bigDripleafTiltTicks; i++ {
		dripleafTick(instance)
	}
	if tilt, ok := bigDripleafTiltOf(w.BlockAt(x, y, z)); !ok || tilt != bigDripleafTiltFull {
		t.Fatalf("倾斜后 tilt = %d（ok=%v），want full", tilt, ok)
	}
	// 实体离开叶面格（换到相邻方块格），计划刻到期后恢复无倾斜。
	player.setPlayerPosition(float64(x)+3.5, float64(y), float64(z)+0.5, 0, 0)
	for i := 0; i < bigDripleafTiltTicks; i++ {
		dripleafTick(instance)
	}
	if tilt, ok := bigDripleafTiltOf(w.BlockAt(x, y, z)); !ok || tilt != bigDripleafTiltNone {
		t.Fatalf("实体离开后 tilt = %d（ok=%v），want none", tilt, ok)
	}
}

// TestBigDripleafIgnoresOtherBlocks 验证站在其它方块上不启动倾斜计时。
func TestBigDripleafIgnoresOtherBlocks(t *testing.T) {
	instance := dripleafTestServer(t)
	w := instance.testWorld()
	x, y, z := 2, 65, 2
	if !w.SetBlock(x, y, z, world.StoneBlock) {
		t.Fatalf("无法放置石头 (%d,%d,%d)", x, y, z)
	}
	player := dripleafTestPlayer(t, instance, "Stone")
	player.setPlayerPosition(float64(x)+0.5, float64(y), float64(z)+0.5, 0, 0)

	for i := 0; i < bigDripleafTiltTicks; i++ {
		dripleafTick(instance)
	}
	if got := w.BlockAt(x, y, z); got != world.StoneBlock {
		t.Fatalf("石头方块状态 = %d，不应被修改", got)
	}
	if instance.hasRedstoneTick(world.DimensionOverworld, [3]int{x, y, z}) {
		t.Fatal("非大滴水叶方块不应安排倾斜计划刻")
	}
}
