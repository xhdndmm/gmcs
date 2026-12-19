//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/world"
)

// C2 流体衰减/找坡参数矩阵与岩浆实际扩散等级测试。
func TestC2FluidDecayAndSlopeMatrix(t *testing.T) {
	cases := []struct {
		name       string
		fluid      string
		dim        world.Dimension
		delay      int
		dropOff    int
		slopeLimit int
	}{
		{"water/overworld", waterBlockName, world.DimensionOverworld, 5, 1, 4},
		{"water/nether", waterBlockName, world.DimensionNether, 5, 1, 4},
		{"lava/overworld", lavaBlockName, world.DimensionOverworld, 30, 2, 2},
		{"lava/nether", lavaBlockName, world.DimensionNether, 10, 1, 4},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := fluidTickDelay(tc.fluid, tc.dim); got != tc.delay {
				t.Fatalf("fluidTickDelay = %d, want %d", got, tc.delay)
			}
			if got := fluidDropOff(tc.fluid, tc.dim); got != tc.dropOff {
				t.Fatalf("fluidDropOff = %d, want %d", got, tc.dropOff)
			}
			if got := fluidSlopeDistance(tc.fluid, tc.dim); got != tc.slopeLimit {
				t.Fatalf("fluidSlopeDistance = %d, want %d", got, tc.slopeLimit)
			}
		})
	}
}

// TestC2LavaOverworldSpreadDecay 验证主世界岩浆按 dropOff=2 扩散：
// 距离 1/2/3 为 level 2/4/6（amount 6/4/2），距离 4 无岩浆。
func TestC2LavaOverworldSpreadDecay(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "FluidLavaDecay")
	baseX, floorY, baseZ := fluidBase(t, instance)
	dim := world.DimensionOverworld

	source, ok := fluidSourceState(lavaBlockName)
	if !ok {
		t.Fatal("缺少岩浆源状态")
	}
	if !instance.testWorld().SetBlock(baseX, floorY, baseZ, source) {
		t.Fatal("放置岩浆源失败")
	}
	instance.scheduleFluidTick(dim, [3]int{baseX, floorY, baseZ}, 1)
	for i := 0; i < 400; i++ {
		instance.tickFluids()
	}
	for distance, wantLevel := range []string{"2", "4", "6"} {
		name, level, ok := fluidProps(t, instance, baseX+1+distance, floorY, baseZ)
		if !ok || name != lavaBlockName || level != wantLevel {
			t.Fatalf("主世界岩浆距离 %d = (%q, level %q, ok=%v), want lava level %s",
				distance+1, name, level, ok, wantLevel)
		}
	}
	if name, _, ok := fluidProps(t, instance, baseX+4, floorY, baseZ); ok && name == lavaBlockName {
		t.Fatalf("主世界岩浆距离 4 不应有岩浆（dropOff=2 应在 3 格停止）")
	}
}
