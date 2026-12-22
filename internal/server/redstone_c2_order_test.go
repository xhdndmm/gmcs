//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"testing"

	"gmcs/internal/protocol"
	"gmcs/internal/world"
)

// C2 计划刻同 tick 结算顺序：红石优先级优先于调度序号；原版 ServerLevel
// 单 tick 先结算 blockTicks 再结算 fluidTicks（ServerLevel.tick：
// blockTicks.tick(...) 后 fluidTicks.tick(...)）。

func c2BlockUpdatePositions(t *testing.T, buf *bytes.Buffer) [][3]int {
	t.Helper()
	var positions [][3]int
	for _, packet := range f22CombatReadPackets(t, buf) {
		id, offset, err := protocol.DecodeVarInt(packet)
		if err != nil || id != protocol.PlayPacketIDBlockUpdate {
			continue
		}
		packed, next, err := protocol.DecodeInt64(packet, offset)
		if err != nil || next > len(packet) {
			t.Fatalf("解析 Block Update 位置失败：%v", err)
		}
		x, y, z := protocol.UnpackPosition(packed)
		positions = append(positions, [3]int{x, y, z})
	}
	return positions
}

func c2FirstPositionIndex(positions [][3]int, want [3]int) int {
	for i, pos := range positions {
		if pos == want {
			return i
		}
	}
	return -1
}

func TestC2ScheduledTickPriorityOverridesSubOrder(t *testing.T) {
	instance := newHopperTestServer(t)
	floor := hopperTestPad(t, instance, 40, 40, 8)
	var buf bytes.Buffer
	player := newOfflineTestSession(t, instance, "C2TickPriority", 51, &buf)
	player.sentChunks = map[world.ChunkPos]struct{}{{X: 2, Z: 2}: {}}
	player.setPlayerPosition(40.5, float64(floor+1), 40.5, 0, 0)
	dim := world.DimensionOverworld
	y := floor + 1

	// 先调度 NORMAL 优先级的红石灯熄灭，再调度 EXTREMELY_HIGH 的红石火把点亮；
	// 同一 tick 火把（优先级 -3）必须先于红石灯（优先级 0）结算。
	lampPos := [3]int{38, y, 40}
	torchPos := [3]int{42, y, 40}
	placeState(t, instance, lampPos[0], lampPos[1], lampPos[2], lampName,
		map[string]string{"lit": "true"})
	placeState(t, instance, torchPos[0], torchPos[1], torchPos[2], redstoneTorchName,
		map[string]string{"lit": "false"})
	instance.scheduleRedstoneTick(dim, lampPos, 1)
	instance.scheduleRedstoneTick(dim, torchPos, 1)
	instance.redstoneMu.Lock()
	lampPriority := instance.redstonePriority[scheduledTickKey{
		containerKey: containerKey{dim: dim, x: lampPos[0], y: lampPos[1], z: lampPos[2]}, kind: lampName,
	}]
	torchPriority := instance.redstonePriority[scheduledTickKey{
		containerKey: containerKey{dim: dim, x: torchPos[0], y: torchPos[1], z: torchPos[2]}, kind: redstoneTorchName,
	}]
	instance.redstoneMu.Unlock()
	if lampPriority != redstonePriorityNormal || torchPriority != redstonePriorityExtremelyHigh {
		t.Fatalf("计划刻优先级 = lamp %d / torch %d, want 0 / -3", lampPriority, torchPriority)
	}
	instance.tick()
	positions := c2BlockUpdatePositions(t, &buf)
	torchIdx := c2FirstPositionIndex(positions, torchPos)
	lampIdx := c2FirstPositionIndex(positions, lampPos)
	if torchIdx < 0 || lampIdx < 0 {
		t.Fatalf("同 tick 方块更新缺失：torch=%d lamp=%d positions=%v", torchIdx, lampIdx, positions)
	}
	if torchIdx >= lampIdx {
		t.Fatalf("火把更新顺序 %d 应早于红石灯 %d（位置序 %v）", torchIdx, lampIdx, positions)
	}
	if name, props := blockProps(t, instance, torchPos[0], torchPos[1], torchPos[2]); name != redstoneTorchName || props["lit"] != "true" {
		t.Fatalf("火把状态 = %s %v, want lit=true", name, props)
	}
	if _, props := blockProps(t, instance, lampPos[0], lampPos[1], lampPos[2]); props["lit"] != "false" {
		t.Fatalf("红石灯状态 = %v, want lit=false", props)
	}
}

func TestC2BlockTicksSettleBeforeFluidTicks(t *testing.T) {
	instance := newHopperTestServer(t)
	floor := hopperTestPad(t, instance, 40, 40, 8)
	var buf bytes.Buffer
	player := newOfflineTestSession(t, instance, "C2TickCrossType", 52, &buf)
	player.sentChunks = map[world.ChunkPos]struct{}{{X: 2, Z: 2}: {}}
	player.setPlayerPosition(40.5, float64(floor+1), 40.5, 0, 0)
	w := instance.testWorld()
	dim := world.DimensionOverworld
	y := floor + 1

	torchPos := [3]int{38, y, 40}
	placeState(t, instance, torchPos[0], torchPos[1], torchPos[2], redstoneTorchName,
		map[string]string{"lit": "false"})
	instance.scheduleRedstoneTick(dim, torchPos, 1)

	waterPos := [3]int{41, y, 40}
	source, ok := fluidSourceState(waterBlockName)
	if !ok {
		t.Fatal("缺少水源状态")
	}
	if !w.SetBlock(waterPos[0], waterPos[1], waterPos[2], source) {
		t.Fatal("放置水源失败")
	}
	instance.scheduleFluidTick(dim, waterPos, 1)

	instance.tick()
	positions := c2BlockUpdatePositions(t, &buf)
	torchIdx := c2FirstPositionIndex(positions, torchPos)
	waterIdx := -1
	for i, pos := range positions {
		if pos[1] == y && pos != torchPos && pos != waterPos &&
			c2AbsInt(pos[0]-waterPos[0])+c2AbsInt(pos[2]-waterPos[2]) == 1 {
			waterIdx = i
			break
		}
	}
	if torchIdx < 0 || waterIdx < 0 {
		t.Fatalf("同 tick 方块更新缺失：torch=%d waterSpread=%d positions=%v", torchIdx, waterIdx, positions)
	}
	if torchIdx >= waterIdx {
		t.Fatalf("方块计划刻顺序 %d 应早于流体计划刻 %d（位置序 %v）", torchIdx, waterIdx, positions)
	}
}

func c2AbsInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}
