//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 原版 ServerLevel.tick 对 blockTicks/fluidTicks 各传 65536/tick 预算
// （LevelTicks.tick(maxTicks)）：超出预算的到期计划刻留在队列中，下一 tick
// 继续按原优先级/调度顺序结算，不能丢失。这里直接检查队列计数与后续结算。

func TestC2BlockTickBudgetPreservesOverflow(t *testing.T) {
	instance := newHopperTestServer(t)
	dim := world.DimensionOverworld
	total := maxScheduledTicksPerTick + 5
	for i := 0; i < total; i++ {
		pos := [3]int{i % 4096, 100, i / 4096}
		instance.scheduleRedstoneTickPriority(dim, pos, 1, redstonePriorityNormal)
	}
	instance.redstoneMu.Lock()
	before := len(instance.redstoneTicks)
	instance.redstoneMu.Unlock()
	if before != total {
		t.Fatalf("调度后计划刻数 = %d, want %d", before, total)
	}

	instance.tickRedstoneOnce()
	instance.redstoneMu.Lock()
	after := len(instance.redstoneTicks)
	remaining := make(map[scheduledTickKey]int, after)
	for key, ticks := range instance.redstoneTicks {
		remaining[key] = ticks
	}
	instance.redstoneMu.Unlock()
	if after != 5 {
		t.Fatalf("第一 tick 结算后剩余计划刻 = %d, want 5（预算 %d）", after, maxScheduledTicksPerTick)
	}
	for key, ticks := range remaining {
		if ticks != 1 {
			t.Fatalf("溢出计划刻 %v 剩余 = %d, want 1", key, ticks)
		}
	}

	instance.tickRedstoneOnce()
	instance.redstoneMu.Lock()
	afterSecond := len(instance.redstoneTicks)
	instance.redstoneMu.Unlock()
	if afterSecond != 0 {
		t.Fatalf("第二 tick 后仍剩余 %d 个溢出计划刻，want 0", afterSecond)
	}
}

func TestC2FluidTickBudgetPreservesOverflow(t *testing.T) {
	instance := newHopperTestServer(t)
	dim := world.DimensionOverworld
	total := maxScheduledTicksPerTick + 3
	for i := 0; i < total; i++ {
		pos := [3]int{i % 4096, 100, i / 4096}
		instance.scheduleFluidTick(dim, pos, 1)
	}
	instance.fluidMu.Lock()
	before := len(instance.fluidTicks)
	instance.fluidMu.Unlock()
	if before != total {
		t.Fatalf("调度后流体计划刻数 = %d, want %d", before, total)
	}

	instance.tickFluids()
	instance.fluidMu.Lock()
	after := len(instance.fluidTicks)
	instance.fluidMu.Unlock()
	if after != 3 {
		t.Fatalf("第一 tick 结算后剩余流体计划刻 = %d, want 3（预算 %d）", after, maxScheduledTicksPerTick)
	}
	instance.tickFluids()
	instance.fluidMu.Lock()
	afterSecond := len(instance.fluidTicks)
	instance.fluidMu.Unlock()
	if afterSecond != 0 {
		t.Fatalf("第二 tick 后仍剩余 %d 个溢出流体计划刻，want 0", afterSecond)
	}
}

// TestC2ScheduledTickStaleBlockTypeIgnored 验证同一位置换方块后，旧方块类型
// 挂起的计划刻到期会因类型不匹配被丢弃，不会误触发新方块的 tick
// （对应原版 ServerLevel.tickBlock 的 state.is(tick.type()) 门控）。
func TestC2ScheduledTickStaleBlockTypeIgnored(t *testing.T) {
	instance := newHopperTestServer(t)
	w := instance.testWorld()
	groundY := hopperTestPad(t, instance, 0, 0, 6)
	dim := world.DimensionOverworld
	x, y, z := 0, groundY+1, 0
	pos := [3]int{x, y, z}

	fire, ok := registry.BlockStateIDs["minecraft:fire"]
	if !ok {
		t.Fatal("缺少 minecraft:fire")
	}
	if !w.SetBlock(x, y, z, fire) {
		t.Fatal("无法放置火")
	}
	instance.scheduleRedstoneTick(dim, pos, 1)
	instance.redstoneMu.Lock()
	fireKey := scheduledTickKey{containerKey: containerKey{dim: dim, x: x, y: y, z: z}, kind: fireBlockName}
	_, scheduled := instance.redstoneTicks[fireKey]
	instance.redstoneMu.Unlock()
	if !scheduled {
		t.Fatal("火方块计划刻未登记")
	}

	button, ok := registry.BlockStateWithProps("minecraft:oak_button", map[string]string{
		"face": "floor", "facing": "north", "powered": "true",
	})
	if !ok {
		t.Fatal("缺少 oak_button powered=true 状态")
	}
	if !w.SetBlock(x, y, z, button) {
		t.Fatal("无法替换为按钮")
	}
	instance.tickRedstoneOnce()
	if got := w.BlockAt(x, y, z); got != button {
		t.Fatalf("旧火计划刻误触发了新按钮的 tick：state=%d want=%d", got, button)
	}
}

// TestC2ScheduledTicksOfDifferentBlockTypesCoexist 验证同一位置不同方块类型
// 的计划刻可共存（原版 ScheduledTick 去重键为 type+pos），同类型重复调度
// 仍被忽略。
func TestC2ScheduledTicksOfDifferentBlockTypesCoexist(t *testing.T) {
	instance := newHopperTestServer(t)
	w := instance.testWorld()
	groundY := hopperTestPad(t, instance, 0, 0, 6)
	dim := world.DimensionOverworld
	x, y, z := 0, groundY+1, 0
	pos := [3]int{x, y, z}
	base := containerKey{dim: dim, x: x, y: y, z: z}

	stone := registry.BlockStateIDs["minecraft:stone"]
	if !w.SetBlock(x, y, z, stone) {
		t.Fatal("无法放置石头")
	}
	instance.scheduleRedstoneTick(dim, pos, 1)
	instance.scheduleRedstoneTick(dim, pos, 1) // 同类型重复：忽略
	stoneKey := scheduledTickKey{containerKey: base, kind: "minecraft:stone"}
	instance.redstoneMu.Lock()
	_, stoneScheduled := instance.redstoneTicks[stoneKey]
	stoneOrder := instance.redstoneOrder[stoneKey]
	instance.redstoneMu.Unlock()
	if !stoneScheduled {
		t.Fatal("石头计划刻未登记")
	}

	if !w.SetBlock(x, y, z, world.AirBlock) {
		t.Fatal("无法替换为空气")
	}
	instance.scheduleRedstoneTick(dim, pos, 1)
	airKey := scheduledTickKey{containerKey: base, kind: "minecraft:air"}
	instance.redstoneMu.Lock()
	_, airScheduled := instance.redstoneTicks[airKey]
	count := 0
	for key := range instance.redstoneTicks {
		if key.containerKey == base {
			count++
		}
	}
	instance.redstoneMu.Unlock()
	if !airScheduled || count != 2 {
		t.Fatalf("同位置不同类型计划刻共存失败：air=%v count=%d want 2", airScheduled, count)
	}
	if airKey == stoneKey || stoneOrder == instance.redstoneOrder[airKey] {
		t.Fatal("不同类型计划刻的键或调度序号不应相同")
	}

	instance.tickRedstoneOnce()
	instance.redstoneMu.Lock()
	remaining := 0
	for key := range instance.redstoneTicks {
		if key.containerKey == base {
			remaining++
		}
	}
	instance.redstoneMu.Unlock()
	if remaining != 0 {
		t.Fatalf("到期后仍残留 %d 个计划刻", remaining)
	}
}

// TestC2FluidTickTypeMismatchIgnored 验证流体计划刻也携带流体类型：水计划刻
// 挂起后位置被替换为岩浆，旧水 tick 到期不会触发现有的岩浆 tick。
func TestC2FluidTickTypeMismatchIgnored(t *testing.T) {
	instance := newHopperTestServer(t)
	w := instance.testWorld()
	x, floorY, z := fluidBase(t, instance)
	dim := world.DimensionOverworld
	pos := [3]int{x, floorY, z}

	water, ok := fluidSourceState(waterBlockName)
	if !ok {
		t.Fatal("缺少水源状态")
	}
	lava, ok := fluidSourceState(lavaBlockName)
	if !ok {
		t.Fatal("缺少岩浆源状态")
	}
	if !w.SetBlock(x, floorY, z, water) {
		t.Fatal("放置水源失败")
	}
	instance.scheduleFluidTick(dim, pos, 1)
	waterKey := scheduledTickKey{containerKey: containerKey{dim: dim, x: x, y: floorY, z: z}, kind: waterBlockName}
	instance.fluidMu.Lock()
	_, scheduled := instance.fluidTicks[waterKey]
	instance.fluidMu.Unlock()
	if !scheduled {
		t.Fatal("水计划刻未登记")
	}
	if !w.SetBlock(x, floorY, z, lava) {
		t.Fatal("放置岩浆失败")
	}
	instance.tickFluids()
	// 旧水 tick 因类型不匹配被丢弃，不应给岩浆扩散排程或直接扩散。
	if got := w.BlockAt(x+1, floorY, z); got != world.AirBlock {
		t.Fatalf("旧水计划刻误触发岩浆扩散：(%d,%d,%d) state=%d", x+1, floorY, z, got)
	}
	instance.fluidMu.Lock()
	remaining := len(instance.fluidTicks)
	instance.fluidMu.Unlock()
	if remaining != 0 {
		t.Fatalf("类型不匹配的流体计划刻到期后仍残留 %d 项", remaining)
	}
}
