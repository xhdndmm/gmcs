//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// C2 农业补充测试：常见单格作物随机刻/骨粉矩阵、双格瓶子草骨粉上下半格
// 同步与蜜蜂催熟矩阵。

func TestC2CropRandomTickAndBoneMealMatrix(t *testing.T) {
	instance := newHopperTestServer(t)
	x, z := 40, 40
	groundY := hopperTestPad(t, instance, x, z, 8)
	w := instance.testWorld()
	dim := world.DimensionOverworld
	for _, name := range []string{
		"minecraft:wheat", "minecraft:carrots", "minecraft:potatoes", "minecraft:beetroots",
	} {
		t.Run(name, func(t *testing.T) {
			base, ok := registry.BlockStateIDs[name]
			if !ok {
				t.Fatalf("缺少作物方块状态 %s", name)
			}
			age0, ok := registry.BlockStateWithAge(base, 0)
			if !ok {
				t.Fatalf("%s 缺少 age=0 状态", name)
			}
			maxAge, ok := registry.BlockStateMaxAge(age0)
			if !ok || maxAge <= 0 {
				t.Fatalf("%s 缺少 max_age", name)
			}
			setFarmland(t, instance, x, groundY, z, 7)
			if !w.SetBlock(x, groundY+1, z, age0) {
				t.Fatalf("放置 %s 失败", name)
			}
			if light := cropLightLevel(w, x, groundY+1, z); light < cropPlaceLight {
				t.Fatalf("测试场地光照 = %d，不满足露天条件", light)
			}
			grew := false
			for attempt := 0; attempt < 20000 && !grew; attempt++ {
				_, grew = instance.cropRandomTick(w, x, groundY+1, z, age0)
			}
			if !grew {
				t.Fatalf("%s 随机刻未生长", name)
			}

			// 骨粉：每次至少 +1 且最终到顶；成熟后拒绝骨粉。
			if !w.SetBlock(x, groundY+1, z, age0) {
				t.Fatalf("重置 %s 失败", name)
			}
			prev := 0
			for step := 0; step < 8; step++ {
				state := w.BlockAt(x, groundY+1, z)
				age, _ := registry.BlockStateAge(state)
				if age >= maxAge {
					break
				}
				if !instance.applyBoneMeal(w, dim, [3]int{x, groundY + 1, z}, state) {
					t.Fatalf("%s age=%d 应接受骨粉", name, age)
				}
				nextAge, ok := registry.BlockStateAge(w.BlockAt(x, groundY+1, z))
				if !ok || nextAge <= prev || nextAge > maxAge {
					t.Fatalf("%s 骨粉后 age = %d (prev=%d max=%d)", name, nextAge, prev, maxAge)
				}
				prev = nextAge
			}
			mature := w.BlockAt(x, groundY+1, z)
			if age, _ := registry.BlockStateAge(mature); age != maxAge {
				t.Fatalf("%s 骨粉未催熟到 max_age=%d，当前 %d", name, maxAge, age)
			}
			if instance.applyBoneMeal(w, dim, [3]int{x, groundY + 1, z}, mature) {
				t.Fatalf("%s 成熟后不应接受骨粉", name)
			}
		})
	}
}

func TestC2PitcherBoneMealUpdatesBothHalves(t *testing.T) {
	instance := newHopperTestServer(t)
	x, z := 40, 40
	groundY := hopperTestPad(t, instance, x, z, 8)
	w := instance.testWorld()
	dim := world.DimensionOverworld
	setFarmland(t, instance, x, groundY, z, 7)
	base, ok := registry.BlockStateIDs[pitcherCropName]
	if !ok {
		t.Fatal("缺少瓶子草方块状态")
	}
	lowerAge0, ok := pitcherHalfState(base, 0, false)
	if !ok {
		t.Fatal("缺少瓶子草下半格 age=0 状态")
	}
	upperAge0, ok := pitcherHalfState(base, 0, true)
	if !ok {
		t.Fatal("缺少瓶子草上半格 age=0 状态")
	}
	if !w.SetBlock(x, groundY+1, z, lowerAge0) || !w.SetBlock(x, groundY+2, z, upperAge0) {
		t.Fatal("放置双格瓶子草失败")
	}
	// 点击上半格也应对下半格应用骨粉，并同步上下两格。
	if !instance.applyBoneMeal(w, dim, [3]int{x, groundY + 2, z}, upperAge0) {
		t.Fatal("瓶子草上半格应接受骨粉")
	}
	lower := w.BlockAt(x, groundY+1, z)
	upper := w.BlockAt(x, groundY+2, z)
	lowerAge, _ := registry.BlockStateAge(lower)
	upperAge, _ := registry.BlockStateAge(upper)
	if lowerAge != upperAge || lowerAge <= 0 {
		t.Fatalf("瓶子草上下半格 age = %d/%d, want 相同且 >0", lowerAge, upperAge)
	}
	if up, ok := registry.BlockStateCropUpperHalf(lower); !ok || up {
		t.Fatal("下半格 upper half 标记被破坏")
	}
	if up, ok := registry.BlockStateCropUpperHalf(upper); !ok || !up {
		t.Fatal("上半格 upper half 标记被破坏")
	}
	// 反复骨粉直到 4，之后拒绝。
	for i := 0; i < 4; i++ {
		state := w.BlockAt(x, groundY+1, z)
		if age, _ := registry.BlockStateAge(state); age >= 4 {
			break
		}
		if !instance.applyBoneMeal(w, dim, [3]int{x, groundY + 1, z}, state) {
			t.Fatalf("瓶子草未到 4 时应接受骨粉（当前 age=%d）", mustAge(t, state))
		}
	}
	if got := mustAge(t, w.BlockAt(x, groundY+1, z)); got != 4 {
		t.Fatalf("瓶子草最终 age = %d, want 4", got)
	}
	if instance.applyBoneMeal(w, dim, [3]int{x, groundY + 1, z}, w.BlockAt(x, groundY+1, z)) {
		t.Fatal("age=4 的瓶子草不应接受骨粉")
	}
}

func TestC2BeePollinatesTorchflowerAndCaps(t *testing.T) {
	instance := newHopperTestServer(t)
	w := instance.testWorld()
	x, y, z := 40, 120, 40
	base, ok := registry.BlockStateIDs["minecraft:torchflower_crop"]
	if !ok {
		t.Fatal("缺少火把花作物方块状态")
	}
	maxAge, ok := registry.BlockStateMaxAge(base)
	if !ok || maxAge <= 0 {
		t.Fatal("火把花缺少 max_age")
	}
	mature, _ := registry.BlockStateWithAge(base, maxAge)
	if !w.SetBlock(x, y, z, base) || !w.SetBlock(x+1, y, z, mature) {
		t.Fatal("放置火把花失败")
	}
	instance.pollinateNearbyCrops(w, world.DimensionOverworld, float64(x)+0.5, float64(y), float64(z)+0.5)
	if age, ok := registry.BlockStateAge(w.BlockAt(x, y, z)); !ok || age != 1 {
		t.Fatalf("蜜蜂授粉后火把花 age=%d ok=%v, want 1", age, ok)
	}
	if got := w.BlockAt(x+1, y, z); got != mature {
		t.Fatalf("成熟火把花被授粉改变：%d, want %d", got, mature)
	}
}

func mustAge(t *testing.T, state uint16) int {
	t.Helper()
	age, ok := registry.BlockStateAge(state)
	if !ok {
		t.Fatalf("方块状态 %d 没有 age", state)
	}
	return age
}
