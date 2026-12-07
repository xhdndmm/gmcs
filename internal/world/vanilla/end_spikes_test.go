//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import "testing"

// TestEndSpikesOfficialSeedLayout 锁定 SpikeFeature.getSpikesForLevel 的
// 世界种子布局。期望值来自 1.21.11 官方 SpikeCacheLoader（seed 4321）：
// key=10624，洗牌 [8,0,5,9,4,2,1,6,3,7]。
func TestEndSpikesOfficialSeedLayout(t *testing.T) {
	spikes := endSpikesForSeed(4321)
	want := []endSpike{
		{42, 0, 4, 100, false},
		{33, 24, 2, 76, false},
		{12, 39, 3, 91, false},
		{-13, 39, 5, 103, false},
		{-34, 24, 3, 88, false},
		{-42, -1, 2, 82, true},
		{-34, -25, 2, 79, true},
		{-13, -40, 4, 94, false},
		{12, -40, 3, 85, false},
		{33, -25, 4, 97, false},
	}
	if len(spikes) != len(want) {
		t.Fatalf("spike 数 = %d, want %d", len(spikes), len(want))
	}
	for i := range want {
		if spikes[i] != want[i] {
			t.Fatalf("spike[%d] = %+v, want %+v", i, spikes[i], want[i])
		}
	}
}

// TestEndSpikePlacementWritesPillarTop 校验柱体半径、顶部基岩/火与空气清理。
func TestEndSpikePlacementWritesPillarTop(t *testing.T) {
	data, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	router, err := NewRouter(data, "minecraft:end", 4321)
	if err != nil {
		t.Fatal(err)
	}
	chunk := NewGeneratedChunk(2, 0, router.Setting().MinY, router.Setting().Height)
	spike := endSpike{centerX: 42, centerZ: 0, radius: 4, height: 100}
	router.placeEndSpikeInChunk(chunk, spike)
	if got := chunk.BlockAt(42, 0, 0).Name; got != "minecraft:obsidian" {
		t.Fatalf("spike 中心底部 = %s, want obsidian", got)
	}
	if got := chunk.BlockAt(37, 0, 0).Name; got != "minecraft:air" {
		t.Fatalf("半径外 (37,0,0) = %s, want air", got)
	}
	if got := chunk.BlockAt(42, spike.height, 0).Name; got != "minecraft:bedrock" {
		t.Fatalf("spike 顶部 = %s, want bedrock", got)
	}
	if got := chunk.BlockAt(42, spike.height+1, 0).Name; got != "minecraft:fire" {
		t.Fatalf("spike 顶部火焰 = %s, want fire", got)
	}
}
