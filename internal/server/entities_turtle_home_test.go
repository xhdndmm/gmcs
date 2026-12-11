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

// 海龟出生沙滩（原版 Turtle.homePos）测试：海龟第一次在沙地上被 tick 到时
// 记录出生沙滩坐标；产卵周期只在出生沙滩 16 格内且脚下仍是沙子时放置蛋块，
// 离巢或脚下不是沙子时只重置计时器、不产卵，也不做归巢寻路。

// turtleHomeSetSand 把 (x,y,z) 准备成脚下为沙子的空格子。
func turtleHomeSetSand(t *testing.T, w *world.World, x, y, z int) {
	t.Helper()
	sand, ok := registry.BlockStateIDs["minecraft:sand"]
	if !ok {
		t.Fatal("注册表缺少沙子")
	}
	if !w.SetBlock(x, y-1, z, sand) || !w.SetBlock(x, y, z, world.AirBlock) {
		t.Fatalf("无法准备沙地产卵格 (%d,%d,%d)", x, y, z)
	}
}

// turtleHomeArena 在出生点附近准备一格沙地和一只成年海龟，返回服务器、
// 世界、海龟与沙地方块坐标。
func turtleHomeArena(t *testing.T, name string, dx, dz int) (*Server, *world.World, *mob, int, int, int) {
	t.Helper()
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, name)
	x, y, z := spawnAreaBlock(t, instance, dx, dz)
	w := instance.testWorld()
	turtleHomeSetSand(t, w, x, y, z)
	turtle := instance.addMob(world.DimensionOverworld, mobTurtle, float64(x)+0.5, float64(y), float64(z)+0.5)
	if turtle == nil {
		t.Fatal("生成海龟失败")
	}
	turtle.Baby = false
	turtle.AgeTicks = 0
	return instance, w, turtle, x, y, z
}

// TestTurtleHomeBeachInitializedOnSand 验证海龟第一次站在沙地上时记录出生
// 沙滩，之后即使离开也不会改写；生成在非沙地上的海龟不会记录，直到它第一
// 次站上沙地。
func TestTurtleHomeBeachInitializedOnSand(t *testing.T) {
	instance, w, turtle, x, y, z := turtleHomeArena(t, "TurtleHomeInit", 4, 0)
	if turtle.HomeBeachSet {
		t.Fatal("未站上沙地前不应有出生沙滩")
	}
	if !instance.ensureTurtleHome(w, turtle) {
		t.Fatal("沙地上的海龟没有记录出生沙滩")
	}
	if !turtle.HomeBeachSet || turtle.HomeBeachX != x || turtle.HomeBeachY != y || turtle.HomeBeachZ != z {
		t.Fatalf("出生沙滩 = set=%v (%d,%d,%d), want (%d,%d,%d)",
			turtle.HomeBeachSet, turtle.HomeBeachX, turtle.HomeBeachY, turtle.HomeBeachZ, x, y, z)
	}
	// 离开后再次调用不会把出生沙滩改成当前位置。
	turtle.X = float64(x) + 30.5
	if !instance.ensureTurtleHome(w, turtle) {
		t.Fatal("已有出生沙滩的海龟应保持记录")
	}
	if turtle.HomeBeachX != x || turtle.HomeBeachY != y || turtle.HomeBeachZ != z {
		t.Fatal("出生沙滩不应在离开后改写")
	}

	// 生成在石地上的海龟没有出生沙滩，也不能产卵；第一次站上沙地才记录。
	x2, y2, z2 := spawnAreaBlock(t, instance, 12, 6)
	stoneTurtle := instance.addMob(world.DimensionOverworld, mobTurtle, float64(x2)+0.5, float64(y2), float64(z2)+0.5)
	if stoneTurtle == nil {
		t.Fatal("生成海龟失败")
	}
	stoneTurtle.Baby = false
	stoneTurtle.AgeTicks = 0
	if instance.ensureTurtleHome(w, stoneTurtle) || stoneTurtle.HomeBeachSet {
		t.Fatal("石地上的海龟不应记录出生沙滩")
	}
	if _, ok := instance.turtleEggLayFor(w, stoneTurtle); ok {
		t.Fatal("没有出生沙滩的海龟不应产卵")
	}
	turtleHomeSetSand(t, w, x2, y2, z2)
	if !instance.ensureTurtleHome(w, stoneTurtle) {
		t.Fatal("站上沙地后应记录出生沙滩")
	}
	if stoneTurtle.HomeBeachX != x2 || stoneTurtle.HomeBeachY != y2 || stoneTurtle.HomeBeachZ != z2 {
		t.Fatal("出生沙滩应记录第一次站上沙地的位置")
	}
}

// TestTurtleLaysEggAtHomeBeach 验证在出生沙滩上仍按原规则放置 1–4 枚蛋。
func TestTurtleLaysEggAtHomeBeach(t *testing.T) {
	instance, w, turtle, x, y, z := turtleHomeArena(t, "TurtleHomeLay", 6, 0)
	if !instance.ensureTurtleHome(w, turtle) {
		t.Fatal("沙地上的海龟没有记录出生沙滩")
	}
	lay, ok := instance.turtleEggLayFor(w, turtle)
	if !ok {
		t.Fatal("出生沙滩上的海龟应产卵")
	}
	if lay.dim != world.DimensionOverworld || lay.x != x || lay.y != y || lay.z != z {
		t.Fatalf("产卵 = dim=%v (%d,%d,%d), want overworld (%d,%d,%d)",
			lay.dim, lay.x, lay.y, lay.z, x, y, z)
	}
	eggs, hatch, ok := turtleEggStateInfo(lay.state)
	if !ok || eggs < 1 || eggs > turtleEggMaxClusterEggs || hatch != 0 {
		t.Fatalf("产卵状态 eggs=%d hatch=%d ok=%v, want 1–%d/0",
			eggs, hatch, ok, turtleEggMaxClusterEggs)
	}
}

// TestTurtleEggLayRequiresHomeProximity 验证离开出生沙滩 16 格后不产卵，
// 回到出生沙滩后恢复产卵；出生沙滩只作为距离参照，不要求 home 坐标处有
// 真实方块。
func TestTurtleEggLayRequiresHomeProximity(t *testing.T) {
	instance, w, turtle, x, y, z := turtleHomeArena(t, "TurtleHomeFar", 8, 0)
	turtle.HomeBeachSet = true
	turtle.HomeBeachX, turtle.HomeBeachY, turtle.HomeBeachZ = x-17, y, z
	if _, ok := instance.turtleEggLayFor(w, turtle); ok {
		t.Fatal("离开出生沙滩 17 格时不应产卵")
	}
	if turtle.HomeBeachX != x-17 || turtle.HomeBeachY != y || turtle.HomeBeachZ != z {
		t.Fatal("离巢不应改写出生沙滩")
	}
	turtle.HomeBeachX = x
	if _, ok := instance.turtleEggLayFor(w, turtle); !ok {
		t.Fatal("回到出生沙滩后应恢复产卵")
	}
}

// TestTurtleEggLayRejectsNonSandAtHome 验证即使还在出生沙滩范围内，脚下不是
// 沙子也不会产卵，并且不会改写出生沙滩。
func TestTurtleEggLayRejectsNonSandAtHome(t *testing.T) {
	instance, w, turtle, x, y, z := turtleHomeArena(t, "TurtleHomeNonSand", 10, 0)
	if !instance.ensureTurtleHome(w, turtle) {
		t.Fatal("沙地上的海龟没有记录出生沙滩")
	}
	if !w.SetBlock(x, y-1, z, world.StoneBlock) {
		t.Fatal("无法把出生沙滩换成石头")
	}
	if _, ok := instance.turtleEggLayFor(w, turtle); ok {
		t.Fatal("脚下不是沙子时不应产卵")
	}
	if turtle.HomeBeachX != x || turtle.HomeBeachY != y || turtle.HomeBeachZ != z {
		t.Fatal("脚下非沙子不应改写出生沙滩")
	}
}

// TestTurtleEggLayTimerResetsOutsideHomeBeach 验证离巢的产卵周期只重置计时
// 器，不放置蛋块。
func TestTurtleEggLayTimerResetsOutsideHomeBeach(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "TurtleHomeTimer")
	player := activeSession(t, instance, "TurtleHomeTimer")
	x, y, z := spawnAreaBlock(t, instance, 10, 10)
	w := instance.testWorld()
	turtleHomeSetSand(t, w, x, y, z)
	turtle := instance.addMob(world.DimensionOverworld, mobTurtle, float64(x)+0.5, float64(y), float64(z)+0.5)
	if turtle == nil {
		t.Fatal("生成海龟失败")
	}
	turtle.Baby = false
	turtle.AgeTicks = 0
	turtle.HomeBeachSet = true
	turtle.HomeBeachX, turtle.HomeBeachY, turtle.HomeBeachZ = x-30, y, z
	turtle.EggTicks = 1
	player.setPlayerPosition(float64(x)+0.5, float64(y), float64(z)+1.5, 0, 0)

	instance.tickMobs([]*session{player})

	if turtle.EggTicks < mobChickenEggMinTicks || turtle.EggTicks > mobChickenEggMaxTicks {
		t.Fatalf("跳过的产卵周期后倒计时 = %d, want %d–%d",
			turtle.EggTicks, mobChickenEggMinTicks, mobChickenEggMaxTicks)
	}
	for dx := -2; dx <= 2; dx++ {
		for dz := -2; dz <= 2; dz++ {
			if name, _ := registry.BlockNameByState(w.BlockAt(x+dx, y, z+dz)); name == turtleEggBlockName {
				t.Fatalf("离巢周期不应产卵，(%d,%d,%d) 出现海龟蛋", x+dx, y, z+dz)
			}
		}
	}
}
