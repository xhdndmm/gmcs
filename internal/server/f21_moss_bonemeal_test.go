//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"strings"
	"testing"

	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 苔藓块骨粉植被生成测试（1.21.11 minecraft:moss_vegetation）。
//
// 对照数据（internal/world/vanilla/data/worldgen.json.gz）：
// minecraft:moss_patch_bonemeal 是 vegetation_patch（floor、radius 2..3、
// vegetation_chance 0.6），植被来自 minecraft:moss_vegetation 的
// weighted_state_provider（flowering_azalea 4、azalea 7、moss_carpet 25、
// short_grass 50、tall_grass 10）。原版该表没有小型花，因此“花/小型植被”
// 一项选择 tall_grass（小型植被）。
//
// 骨粉结果依赖 Server 的确定性随机源；测试对同一场地反复重置并施用骨粉，
// 直到出现目标植被，避免把随机权重写死成某个期望数量。

const (
	// f21MossArenaRadius 是测试场地半径（moss_patch_bonemeal 最大半径 3）。
	f21MossArenaRadius = 4
	// f21MossMaxAttempts 是寻找目标植被的最大骨粉次数。
	f21MossMaxAttempts = 48
)

// f21MossTestArena 创建平坦测试世界，并在出生区块内铺一块 9×9 石头平台。
// 返回中心坐标（y 为苔藓块所在的地面高度）。
func f21MossTestArena(t *testing.T) (instance *Server, x, groundY, z int) {
	t.Helper()
	instance = newHopperTestServer(t)
	x, groundY, z = 8, 64, 8
	f21MossResetArena(t, instance, x, groundY, z)
	return instance, x, groundY, z
}

// f21MossResetArena 把中心周围 9×9 恢复成石头地面 + 空气，中心放苔藓块。
func f21MossResetArena(t *testing.T, instance *Server, x, groundY, z int) {
	t.Helper()
	w := instance.testWorld()
	moss, ok := registry.BlockStateIDs["minecraft:moss_block"]
	if !ok {
		t.Fatal("缺少 minecraft:moss_block")
	}
	for dx := -f21MossArenaRadius; dx <= f21MossArenaRadius; dx++ {
		for dz := -f21MossArenaRadius; dz <= f21MossArenaRadius; dz++ {
			if !w.SetBlock(x+dx, groundY, z+dz, world.StoneBlock) {
				t.Fatalf("设置地面失败 (%d,%d,%d)", x+dx, groundY, z+dz)
			}
			for dy := 1; dy <= 3; dy++ {
				w.SetBlock(x+dx, groundY+dy, z+dz, world.AirBlock)
			}
		}
	}
	if !w.SetBlock(x, groundY, z, moss) {
		t.Fatal("无法放置苔藓块")
	}
}

// f21MossScan 在场地内从低到高扫描满足 match 的方块。
func f21MossScan(instance *Server, x, groundY, z int, match func(name string, state uint16) bool) (int, int, int, bool) {
	w := instance.testWorld()
	for dy := 1; dy <= 3; dy++ {
		for dx := -f21MossArenaRadius; dx <= f21MossArenaRadius; dx++ {
			for dz := -f21MossArenaRadius; dz <= f21MossArenaRadius; dz++ {
				state := w.BlockAtNoLoad(x+dx, groundY+dy, z+dz)
				name, ok := registry.BlockNameByState(state)
				if ok && match(name, state) {
					return x + dx, groundY + dy, z + dz, true
				}
			}
		}
	}
	return 0, 0, 0, false
}

// f21MossGrowUntil 反复重置场地并施用骨粉，直到生成 want 对应的植被。
func f21MossGrowUntil(t *testing.T, instance *Server, x, groundY, z int, want string, match func(name string, state uint16) bool) (int, int, int) {
	t.Helper()
	for attempt := 0; attempt < f21MossMaxAttempts; attempt++ {
		f21MossResetArena(t, instance, x, groundY, z)
		instance.applyMossBoneMeal(instance.testWorld(), world.DimensionOverworld, [3]int{x, groundY, z})
		if px, py, pz, ok := f21MossScan(instance, x, groundY, z, match); ok {
			return px, py, pz
		}
	}
	t.Fatalf("%d 次苔藓骨粉都没有生成 %s", f21MossMaxAttempts, want)
	return 0, 0, 0
}

// f21MossAssertOnMoss 断言植被下方是骨粉生成的苔藓块。
func f21MossAssertOnMoss(t *testing.T, instance *Server, x, y, z int) {
	t.Helper()
	if name, _ := registry.BlockNameByState(instance.testWorld().BlockAtNoLoad(x, y-1, z)); name != "minecraft:moss_block" {
		t.Fatalf("(%d,%d,%d) 下方 = %s, want minecraft:moss_block", x, y, z, name)
	}
}

// TestF21MossVegetationTableMatchesVanilla 校验实现使用的植被表与 1.21.11
// minecraft:moss_vegetation 的条目和权重一致，并验证高草上下半格换算。
func TestF21MossVegetationTableMatchesVanilla(t *testing.T) {
	want := map[string]int{
		"minecraft:flowering_azalea": 4,
		"minecraft:azalea":           7,
		"minecraft:moss_carpet":      25,
		"minecraft:short_grass":      50,
		"minecraft:tall_grass":       10,
	}
	if len(mossVegetationTable) != len(want) {
		t.Fatalf("植被表条目 = %d, want %d", len(mossVegetationTable), len(want))
	}
	total := 0
	for _, entry := range mossVegetationTable {
		weight, ok := want[entry.name]
		if !ok {
			t.Fatalf("植被表出现未知方块 %s", entry.name)
		}
		if entry.weight != weight {
			t.Fatalf("%s 权重 = %d, want %d", entry.name, entry.weight, weight)
		}
		if _, ok := registry.BlockStateIDs[entry.name]; !ok {
			t.Fatalf("缺少方块状态 %s", entry.name)
		}
		total += entry.weight
	}
	if total != mossVegetationTotalWeight {
		t.Fatalf("权重合计 = %d, want %d", total, mossVegetationTotalWeight)
	}
	tallGrass, ok := registry.BlockStateIDs["minecraft:tall_grass"]
	if !ok {
		t.Fatal("缺少 minecraft:tall_grass")
	}
	lower, upper, ok := mossTallGrassStates(tallGrass)
	if !ok {
		t.Fatal("tall_grass 上下半格换算失败")
	}
	if isUpper, known := registry.BlockStateHalfUpper(lower); !known || isUpper {
		t.Fatalf("tall_grass 下半格状态 = %d, want half=lower", lower)
	}
	if isUpper, known := registry.BlockStateHalfUpper(upper); !known || !isUpper {
		t.Fatalf("tall_grass 上半格状态 = %d, want half=upper", upper)
	}
}

// TestF21MossBoneMealGrowsShortGrass 验证骨粉在生成的苔藓块上生成短草。
func TestF21MossBoneMealGrowsShortGrass(t *testing.T) {
	instance, x, groundY, z := f21MossTestArena(t)
	px, py, pz := f21MossGrowUntil(t, instance, x, groundY, z, "short_grass", func(name string, _ uint16) bool {
		return name == "minecraft:short_grass"
	})
	f21MossAssertOnMoss(t, instance, px, py, pz)
}

// TestF21MossBoneMealGrowsAzaleaBush 验证骨粉生成杜鹃花丛（普通与开花两种）。
func TestF21MossBoneMealGrowsAzaleaBush(t *testing.T) {
	instance, x, groundY, z := f21MossTestArena(t)
	for _, target := range []string{"minecraft:azalea", "minecraft:flowering_azalea"} {
		target := target
		t.Run(strings.TrimPrefix(target, "minecraft:"), func(t *testing.T) {
			px, py, pz := f21MossGrowUntil(t, instance, x, groundY, z, target, func(name string, _ uint16) bool {
				return name == target
			})
			f21MossAssertOnMoss(t, instance, px, py, pz)
		})
	}
}

// TestF21MossBoneMealGrowsMossCarpet 验证骨粉生成苔藓地毯。
func TestF21MossBoneMealGrowsMossCarpet(t *testing.T) {
	instance, x, groundY, z := f21MossTestArena(t)
	px, py, pz := f21MossGrowUntil(t, instance, x, groundY, z, "moss_carpet", func(name string, _ uint16) bool {
		return name == "minecraft:moss_carpet"
	})
	f21MossAssertOnMoss(t, instance, px, py, pz)
}

// TestF21MossBoneMealGrowsTallGrass 验证骨粉生成小型植被高草，并同时放置
// half=lower/upper 两格。
func TestF21MossBoneMealGrowsTallGrass(t *testing.T) {
	instance, x, groundY, z := f21MossTestArena(t)
	px, py, pz := f21MossGrowUntil(t, instance, x, groundY, z, "tall_grass", func(name string, state uint16) bool {
		if name != "minecraft:tall_grass" {
			return false
		}
		upper, ok := registry.BlockStateHalfUpper(state)
		return ok && !upper
	})
	f21MossAssertOnMoss(t, instance, px, py, pz)
	upperState := instance.testWorld().BlockAtNoLoad(px, py+1, pz)
	if name, _ := registry.BlockNameByState(upperState); name != "minecraft:tall_grass" {
		t.Fatalf("(%d,%d,%d) 上方 = %s, want minecraft:tall_grass", px, py+1, pz, name)
	}
	if upper, ok := registry.BlockStateHalfUpper(upperState); !ok || !upper {
		t.Fatalf("(%d,%d,%d) = %d, want half=upper", px, py+1, pz, upperState)
	}
}
