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

// TestTargetBlockStateMapping 验证 power→状态映射：0/8/15 都落在标靶自己的
// 连续状态区间内、逐级 +1，并且反解回同一 power。
//
// 注意：注册表没有标靶的属性状态表，映射是按“区间起始 = power 0、单整型
// 属性升序”推断的（见 target_block.go），本测试只保证推断结果自洽、且
// 状态区间确实属于 minecraft:target，不表示已与 reports/blocks.json 核对。
func TestTargetBlockStateMapping(t *testing.T) {
	base, ok := registry.BlockStateIDs[targetBlockName]
	if !ok {
		t.Fatal("注册表缺少 minecraft:target")
	}
	if mapping, ok := targetBlockStates(); !ok {
		t.Fatal("标靶状态映射自校验失败")
	} else if mapping.table[0] != base {
		t.Fatalf("power 0 状态 = %d, want %d", mapping.table[0], base)
	}
	previous := uint16(0)
	for power, want := range []int{0, 8, 15} {
		state, ok := targetBlockStateForPower(want)
		if !ok {
			t.Fatalf("power %d 无状态映射", want)
		}
		name, ok := registry.BlockNameByState(state)
		if !ok || name != targetBlockName {
			t.Fatalf("power %d 状态 %d 属于 %q, want %q", want, state, name, targetBlockName)
		}
		if got, ok := targetBlockPowerOfState(state); !ok || got != want {
			t.Fatalf("状态 %d 反解 = %d,%v, want %d", state, got, ok, want)
		}
		if power > 0 && state <= previous {
			t.Fatalf("power %d 状态 %d 未按升序排列（上一个 %d）", want, state, previous)
		}
		previous = state
	}
}

// TestTargetBlockStateMappingFailClosed 验证越界 power 与非标靶状态不会
// 产生映射（fail-closed，不做顺序猜测）。
func TestTargetBlockStateMappingFailClosed(t *testing.T) {
	for _, power := range []int{-1, targetBlockPowerValues, 99} {
		if state, ok := targetBlockStateForPower(power); ok {
			t.Fatalf("越界 power %d 仍得到状态 %d", power, state)
		}
	}
	for _, state := range []uint16{world.AirBlock, world.StoneBlock, world.GrassBlock} {
		if power, ok := targetBlockPowerOfState(state); ok {
			t.Fatalf("非标靶状态 %d 反解出 power %d", state, power)
		}
	}
	base, _ := registry.BlockStateIDs[targetBlockName]
	if power, ok := targetBlockPowerOfState(base + targetBlockPowerValues); ok {
		t.Fatalf("区间外状态 %d 反解出 power %d", base+targetBlockPowerValues, power)
	}
}

// TestTargetSignalStrength 验证命中点越接近命中面中心信号越强、边界为 1–15。
func TestTargetBlockSignalStrength(t *testing.T) {
	pos := [3]int{4, 65, 4}
	cases := []struct {
		name        string
		x, y, z     float64
		wantAtLeast int
		wantAtMost  int
	}{
		{"面中心", 4.5, 65.5, 4.0, 15, 15},
		{"偏离四分之一", 4.5, 65.75, 4.0, 9, 11},
		{"贴近边缘", 4.5, 65.99, 4.0, 4, 6},
		{"方块角附近", 4.02, 65.02, 4.0, 1, 1},
	}
	for _, tc := range cases {
		got := targetSignalStrength(tc.x, tc.y, tc.z, pos)
		if got < tc.wantAtLeast || got > tc.wantAtMost {
			t.Errorf("%s: power = %d, want %d–%d", tc.name, got, tc.wantAtLeast, tc.wantAtMost)
		}
	}
	// 单调：同一面内偏移越大强度不增。
	last := 16
	for offset := 0.0; offset <= 0.5; offset += 0.05 {
		got := targetSignalStrength(4.5, 65.5+offset, 4.0, pos)
		if got > last {
			t.Fatalf("偏移 %.2f 强度 %d 大于更靠中心的值 %d", offset, got, last)
		}
		last = got
	}
}

// TestTargetBlockEmitsSignal 验证 power>0 的标靶向相邻方向发射自身强度
// （红石信号模型走 target_block.go 的状态反解）。
func TestTargetBlockEmitsSignal(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer instance.testWorld().Close()

	pos := [3]int{4, 70, 4}
	state, ok := targetBlockStateForPower(12)
	if !ok {
		t.Fatal("power 12 无状态映射")
	}
	w := instance.testWorld()
	w.SetBlock(pos[0], pos[1], pos[2], state)
	for _, dir := range []string{"north", "east", "up", "down"} {
		if got := instance.emittedSignal(w, pos, dir); got != 12 {
			t.Fatalf("dir %s: 发射值 = %d, want 12", dir, got)
		}
	}
	if got := instance.bestNeighborSignal(w, [3]int{pos[0], pos[1], pos[2] + 1}); got != 12 {
		t.Fatalf("相邻方块收到 = %d, want 12", got)
	}
}

// TestTargetBlockProjectileHit 验证弹射物命中标靶时写入 0–15 信号，并在
// 20 tick 后由计划刻复位为 0。
func TestTargetBlockProjectileHit(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer instance.testWorld().Close()
	instance.arrowsEnabled = true

	w := instance.testWorld()
	pos := [3]int{4, 66, 4}
	initial, ok := targetBlockStateForPower(0)
	if !ok {
		t.Fatal("power 0 无状态映射")
	}
	w.SetBlock(pos[0], pos[1], pos[2], initial)
	// 目标方块前方留空，箭矢沿 +Z 直线飞行，命中 +Z 面。
	for z := pos[2] - 4; z < pos[2]; z++ {
		w.SetBlock(pos[0], pos[1], z, world.AirBlock)
		w.SetBlock(pos[0], pos[1]-1, z, world.AirBlock)
		w.SetBlock(pos[0], pos[1]+1, z, world.AirBlock)
	}
	if instance.spawnArrow(world.DimensionOverworld, float64(pos[0])+0.5, float64(pos[1])+0.5,
		float64(pos[2])-1.5, 0, 0, 1, 0, 0, 0, false, 0) == nil {
		t.Fatal("生成测试箭失败")
	}
	for i := 0; i < 8 && len(instance.arrows) > 0; i++ {
		instance.tickArrows(nil)
	}
	// 原版箭矢命中标靶后插在标靶里（inGround），实体保留；命中判定以
	// 方块信号为准。
	if got := func() bool {
		instance.entityMu.Lock()
		defer instance.entityMu.Unlock()
		for _, a := range instance.arrows {
			if a.Stuck {
				return true
			}
		}
		return false
	}(); !got {
		t.Fatal("箭矢未插在标靶中")
	}
	state := w.BlockAt(pos[0], pos[1], pos[2])
	power, ok := targetBlockPowerOfState(state)
	if !ok {
		name, _, _ := registry.StateProps(state)
		t.Fatalf("命中后方块状态 %d 不是标靶（%q）", state, name)
	}
	if power < 1 || power > 15 {
		t.Fatalf("命中后 power = %d, want 1–15", power)
	}
	if power < 10 {
		t.Fatalf("近中心命中 power = %d, want >= 10", power)
	}
	if !instance.hasRedstoneTick(world.DimensionOverworld, pos) {
		t.Fatal("命中后未安排复位计划刻")
	}
	for i := 0; i < targetBlockPowerTicks-1; i++ {
		instance.tickRedstone()
	}
	if got, _ := targetBlockPowerOfState(w.BlockAt(pos[0], pos[1], pos[2])); got != power {
		t.Fatalf("未满 20 tick 就复位：power = %d, want %d", got, power)
	}
	for i := 0; i < 2; i++ {
		instance.tickRedstone()
	}
	if got, ok := targetBlockPowerOfState(w.BlockAt(pos[0], pos[1], pos[2])); !ok || got != 0 {
		t.Fatalf("20 tick 后 power = %d,%v, want 0", got, ok)
	}
	if instance.hasRedstoneTick(world.DimensionOverworld, pos) {
		t.Fatal("复位后仍存在计划刻")
	}
}

// TestTargetBlockRepeatHitRefreshes 验证重复命中同时刷新强度与 20 tick 计时。
func TestTargetBlockRepeatHitRefreshes(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer instance.testWorld().Close()

	w := instance.testWorld()
	pos := [3]int{6, 66, 6}
	initial, ok := targetBlockStateForPower(0)
	if !ok {
		t.Fatal("power 0 无状态映射")
	}
	w.SetBlock(pos[0], pos[1], pos[2], initial)

	// 第一次：靠边缘命中（弱信号）。
	instance.applyTargetHit(targetBlockHit{
		dim: world.DimensionOverworld, pos: pos,
		x: float64(pos[0]) + 0.5, y: float64(pos[1]) + 0.98, z: float64(pos[2]),
	})
	weak, ok := targetBlockPowerOfState(w.BlockAt(pos[0], pos[1], pos[2]))
	if !ok || weak < 1 || weak >= 10 {
		t.Fatalf("边缘命中 power = %d,%v, want 1–9", weak, ok)
	}
	for i := 0; i < 10; i++ {
		instance.tickRedstone()
	}
	// 第二次：面中心命中，强度与计时都应刷新。
	instance.applyTargetHit(targetBlockHit{
		dim: world.DimensionOverworld, pos: pos,
		x: float64(pos[0]) + 0.5, y: float64(pos[1]) + 0.5, z: float64(pos[2]),
	})
	if got, _ := targetBlockPowerOfState(w.BlockAt(pos[0], pos[1], pos[2])); got != 15 {
		t.Fatalf("中心命中 power = %d, want 15", got)
	}
	for i := 0; i < 10; i++ {
		instance.tickRedstone()
	}
	if got, _ := targetBlockPowerOfState(w.BlockAt(pos[0], pos[1], pos[2])); got != 15 {
		t.Fatalf("重复命中后计时未刷新：10 tick 后 power = %d, want 15", got)
	}
	for i := 0; i < targetBlockPowerTicks-10; i++ {
		instance.tickRedstone()
	}
	if got, _ := targetBlockPowerOfState(w.BlockAt(pos[0], pos[1], pos[2])); got != 0 {
		t.Fatalf("最后一次命中 20 tick 后 power = %d, want 0", got)
	}
}

// TestTargetBlockIgnoresOtherBlocks 验证弹射物命中普通方块时不改动方块状态、
// 也不安排红石计划刻。
func TestTargetBlockIgnoresOtherBlocks(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer instance.testWorld().Close()
	instance.arrowsEnabled = true

	w := instance.testWorld()
	pos := [3]int{8, 66, 8}
	w.SetBlock(pos[0], pos[1], pos[2], world.StoneBlock)
	for z := pos[2] - 4; z < pos[2]; z++ {
		w.SetBlock(pos[0], pos[1], z, world.AirBlock)
		w.SetBlock(pos[0], pos[1]-1, z, world.AirBlock)
	}
	if instance.spawnArrow(world.DimensionOverworld, float64(pos[0])+0.5, float64(pos[1])+0.5,
		float64(pos[2])-1.5, 0, 0, 1, 0, 0, 0, false, 0) == nil {
		t.Fatal("生成测试箭失败")
	}
	for i := 0; i < 8 && len(instance.arrows) > 0; i++ {
		instance.tickArrows(nil)
	}
	if state := w.BlockAt(pos[0], pos[1], pos[2]); state != world.StoneBlock {
		t.Fatalf("石头被改成状态 %d", state)
	}
	if instance.hasRedstoneTick(world.DimensionOverworld, pos) {
		t.Fatal("命中普通方块却安排了计划刻")
	}
}
