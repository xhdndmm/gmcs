//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"testing"

	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// TestClientVisibleFarmingAndFluidPackets 验证农业骨粉与世界流体的客户端
// 可见网络输出：方块更新、世界事件 1505（骨粉粒子）与农业音效；水流动时
// 向附近玩家广播新的流体方块状态。
func TestClientVisibleFarmingAndFluidPackets(t *testing.T) {
	// 骨粉：方块更新 + WorldEvent 1505 + 音效。
	instance := newHopperTestServer(t)
	ground := hopperTestPad(t, instance, 5, 5, 4)
	x, y, z := 5, ground+1, 5
	w := instance.testWorld()
	setFarmland(t, instance, x, ground, z, 7)
	wheat, ok := registry.BlockStateIDs["minecraft:wheat"]
	if !ok {
		t.Fatal("缺少小麦状态")
	}
	if !w.SetBlock(x, y, z, wheat) {
		t.Fatal("放置小麦失败")
	}
	var buf bytes.Buffer
	viewer := newOfflineTestSession(t, instance, "FarmPacketViewer", 0x71, &buf)
	viewer.setPlayerPosition(float64(x)+0.5, float64(y), float64(z)+0.5, 0, 0)
	viewer.chunkMu.Lock()
	viewer.sentChunks = map[world.ChunkPos]struct{}{world.ChunkPos{X: x >> 4, Z: z >> 4}: {}}
	viewer.chunkMu.Unlock()
	instance.playersSnap.Store(nil)
	if !instance.applyBoneMeal(w, world.DimensionOverworld, [3]int{x, y, z}, wheat) {
		t.Fatal("骨粉催熟失败")
	}
	packets := f20DragonReadPackets(t, &buf)
	sawBlockUpdate := false
	sawWorldEvent := false
	sawSound := false
	wantEvent := protocol.EncodeWorldEvent(boneMealGrowthEvent, x, y, z, 15, false)
	for _, packet := range packets {
		id, _, err := protocol.DecodeVarInt(packet)
		if err != nil {
			continue
		}
		switch id {
		case protocol.PlayPacketIDBlockUpdate:
			sawBlockUpdate = true
		case protocol.PlayPacketIDWorldEvent:
			if bytes.Equal(packet, wantEvent) {
				sawWorldEvent = true
			}
		case protocol.PlayPacketIDSoundEffect:
			sawSound = true
		}
	}
	if !sawBlockUpdate || !sawWorldEvent || !sawSound {
		t.Fatalf("骨粉客户端可见包缺失: block=%v event=%v sound=%v packets=%d",
			sawBlockUpdate, sawWorldEvent, sawSound, len(packets))
	}

	// 流体：水从源方块扩散时广播邻格 BlockUpdate。
	fluidInstance := newHopperTestServer(t)
	fw := fluidInstance.testWorld()
	floorY := hopperTestPad(t, fluidInstance, 6, 6, 5)
	// 清出一条水道（源格 (6,floorY,6) 与东侧邻格）。
	for dx := 6; dx <= 8; dx++ {
		for dz := 5; dz <= 7; dz++ {
			fw.SetBlock(dx, floorY+1, dz, world.AirBlock)
		}
	}
	source, ok := fluidSourceState(waterBlockName)
	if !ok {
		t.Fatal("缺少水源状态")
	}
	if !fw.SetBlock(6, floorY+1, 6, source) {
		t.Fatal("放置水源失败")
	}
	// 另设一个观察者在流体源附近。
	fbuf := &bytes.Buffer{}
	fviewer := newOfflineTestSession(t, fluidInstance, "FluidPacketViewer", 0x72, fbuf)
	fviewer.setPlayerPosition(6.5, float64(floorY+1), 6.5, 0, 0)
	fviewer.chunkMu.Lock()
	fviewer.sentChunks = map[world.ChunkPos]struct{}{world.ChunkPos{X: 0, Z: 0}: {}}
	fviewer.chunkMu.Unlock()
	fluidInstance.playersSnap.Store(nil)
	fluidInstance.updateFluidsAround(world.DimensionOverworld, 6, floorY+1, 6)
	fluidInstance.scheduleFluidTick(world.DimensionOverworld, [3]int{6, floorY + 1, 6}, 5)
	for i := 0; i < 20; i++ {
		fluidInstance.tick()
	}
	fpackets := f20DragonReadPackets(t, fbuf)
	sawWaterUpdate := false
	for _, packet := range fpackets {
		id, _, err := protocol.DecodeVarInt(packet)
		if err == nil && id == protocol.PlayPacketIDBlockUpdate {
			sawWaterUpdate = true
			break
		}
	}
	if !sawWaterUpdate {
		t.Fatalf("水流扩散未广播 BlockUpdate，packets=%d", len(fpackets))
	}
}
