//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"strconv"
	"testing"

	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// TestE2FluidStateTableMatchesProperties 守卫 E2 预计算的流体状态表：每一个
// 水/岩浆属性状态都必须与 registry 属性（level）解析出的 source/falling/
// amount 一致，避免热路径缓存与数据包定义漂移。
func TestE2FluidStateTableMatchesProperties(t *testing.T) {
	for _, tc := range []struct {
		name string
		want string
	}{
		{waterBlockName, waterBlockName},
		{lavaBlockName, lavaBlockName},
	} {
		for _, state := range registry.BlockPropertyStates[tc.name] {
			level, err := strconv.Atoi(state.Props["level"])
			if err != nil {
				t.Fatalf("%s state %d has invalid level %q", tc.name, state.ID, state.Props["level"])
			}
			info, ok := fluidInfoOf(state.ID)
			if !ok {
				t.Fatalf("fluidInfoOf(%s state %d) = false", tc.name, state.ID)
			}
			if info.name != tc.want {
				t.Fatalf("fluidInfoOf(%s state %d).name = %q, want %q", tc.name, state.ID, info.name, tc.want)
			}
			switch {
			case level == 0:
				if !info.source || info.falling || info.amount != 8 {
					t.Fatalf("%s state %d level 0 info = %+v, want source amount 8", tc.name, state.ID, info)
				}
			case level >= 8:
				if info.source || !info.falling || info.amount != 8 {
					t.Fatalf("%s state %d level %d info = %+v, want falling amount 8", tc.name, state.ID, level, info)
				}
			default:
				if info.source || info.falling || info.amount != 8-level {
					t.Fatalf("%s state %d level %d info = %+v, want amount %d", tc.name, state.ID, level, info, 8-level)
				}
			}
		}
	}
	for _, state := range []uint16{worldAirStateForTest, 1 /* stone */} {
		if _, ok := fluidInfoOf(state); ok {
			t.Fatalf("非流体状态 %d 被 fluidInfoOf 识别为流体", state)
		}
	}
}

const worldAirStateForTest uint16 = 0

// TestE2MobQueryIndexFallsBackOutsideTick 验证 tick 之外（索引未激活）调用
// 目标扫描 helper 仍按原逻辑工作，不会读到上一帧遗留的候选切片。
func TestE2MobQueryIndexFallsBackOutsideTick(t *testing.T) {
	instance := newHopperTestServer(t)
	instance.entityMu.Lock()
	defer instance.entityMu.Unlock()
	source := &mob{ID: 1, Kind: mobZombie, Dim: world.DimensionOverworld, X: 10, Z: 10, Health: 20}
	prey := &mob{ID: 2, Kind: mobVillager, Dim: world.DimensionOverworld, X: 12, Z: 10, Health: 20}
	instance.mobs[source.ID] = source
	instance.mobs[prey.ID] = prey
	if got := instance.nearestZombiePreyLocked(source); got != prey {
		t.Fatalf("tick 外 nearestZombiePreyLocked = %v, want %v", got, prey)
	}
	// 确认索引未在 tick 外被标记为 active/ready。
	if instance.tickScratch.mobQuery.active || instance.tickScratch.mobQuery.ready {
		t.Fatal("tick 外不应激活 mobQueryIndex")
	}
}
