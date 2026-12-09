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

// TestMobBoxHasWaterBatched 验证按列批量读取的水判定与原逐格语义一致：
// 盒内任意高度（脚部/头部）的水都命中，盒外的水不命中。
func TestMobBoxHasWaterBatched(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "BoxWater")
	w := instance.testWorld()

	water, ok := registry.BlockStateIDs["minecraft:water"]
	if !ok {
		t.Fatal("missing minecraft:water state")
	}
	const x, y, z = 9, 65, 9
	box := mobBox(float64(x)+0.5, float64(y), float64(z)+0.5)
	if mobBoxHasWater(w, box) {
		t.Fatal("干燥碰撞盒被误判为含水")
	}

	// 脚部方块含水。
	w.SetBlock(x, y, z, water)
	if !mobBoxHasWater(w, box) {
		t.Fatal("脚部的水未被检测")
	}
	w.SetBlock(x, y, z, world.AirBlock)

	// 头部方块含水（碰撞盒覆盖 y..y+1）。
	w.SetBlock(x, y+1, z, water)
	if !mobBoxHasWater(w, box) {
		t.Fatal("头部的水未被检测")
	}
	w.SetBlock(x, y+1, z, world.AirBlock)

	// 盒外两格的水不应命中。
	w.SetBlock(x+2, y, z, water)
	if mobBoxHasWater(w, box) {
		t.Fatal("碰撞盒外的水被误判为盒内")
	}
	w.SetBlock(x+2, y, z, world.AirBlock)
}

// TestMobGroundYBlockSelection 验证 mobGroundY 的列扫描语义：空气/水跳过、
// 打开的門不算地面、炽足兽把岩浆表面视作地面、cave_air 与 air 一样按
// “上方方块”参与地面判定。
func TestMobGroundYBlockSelection(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "GroundY")
	w := instance.testWorld()
	zombie := &mob{Kind: mobZombie}
	const x, z = 5, 5

	// 平坦测试世界：y=64 草地，上方空气 → 可站立 Y = 65。
	if ground, ok := instance.mobGroundY(w, zombie, x, z, 64); !ok || ground != 65 {
		t.Fatalf("草地地面 = (%v, %v), want (65, true)", ground, ok)
	}

	// 挖掉草地：脚下是空气，落到 y=63 的石头上 → 可站立 Y = 64。
	w.SetBlock(x, 64, z, world.AirBlock)
	if ground, ok := instance.mobGroundY(w, zombie, x, z, 64); !ok || ground != 64 {
		t.Fatalf("坑底地面 = (%v, %v), want (64, true)", ground, ok)
	}

	// cave_air 与 air 同属空气类状态：其结果仍由“上方方块是否为空气”决定。
	caveAir, ok := registry.BlockStateIDs["minecraft:cave_air"]
	if !ok {
		t.Fatal("missing minecraft:cave_air state")
	}
	w.SetBlock(x, 64, z, world.GrassBlock)
	w.SetBlock(x, 65, z, caveAir)
	if ground, ok := instance.mobGroundY(w, zombie, x, z, 64); !ok || ground != 66 {
		t.Fatalf("cave_air 地面 = (%v, %v), want (66, true)", ground, ok)
	}
	w.SetBlock(x, 65, z, world.AirBlock)

	// 打开的門没有碰撞，不能当作地面：继续向下找到石地板。
	doorY := 70
	stoneBelowDoor := doorY - 4
	for yy := stoneBelowDoor + 1; yy <= doorY+2; yy++ {
		w.SetBlock(x, yy, z, world.AirBlock)
	}
	w.SetBlock(x, stoneBelowDoor, z, world.StoneBlock)
	closed := registry.PlacementDoors["minecraft:oak_door"][0][0][0]
	upper := registry.PlacementDoors["minecraft:oak_door"][1][0][0]
	w.SetBlock(x, doorY, z, closed)
	w.SetBlock(x, doorY+1, z, upper)
	villager := &mob{Kind: mobVillager, Dim: world.DimensionOverworld,
		X: float64(x) - 0.5, Y: float64(doorY), Z: float64(z) + 0.5}
	if !instance.openDoorForMob(w, villager, x, z) {
		t.Fatal("村民没有打开木门")
	}
	if ground, ok := instance.mobGroundY(w, zombie, x, z, float64(doorY)); !ok || ground != float64(stoneBelowDoor+1) {
		t.Fatalf("开门后的地面 = (%v, %v), want (%d, true)", ground, ok, stoneBelowDoor+1)
	}

	// 炽足兽把岩浆表面视作可站立地面。
	w.SetBlock(x, 64, z, world.AirBlock)
	w.SetBlock(x, 63, z, world.AirBlock)
	lava, ok := registry.BlockStateIDs["minecraft:lava"]
	if !ok {
		t.Fatal("missing minecraft:lava state")
	}
	w.SetBlock(x, 64, z, lava)
	strider := &mob{Kind: mobStrider}
	if ground, ok := instance.mobGroundY(w, strider, x, z, 64); !ok || ground != 65 {
		t.Fatalf("炽足兽岩浆地面 = (%v, %v), want (65, true)", ground, ok)
	}
}

// TestMobTargetsOnlyPlayersInSameDimension 验证按维度分桶后的玩家快照：
// 生物只会索敌同维度的玩家（跨维度玩家即使坐标重合也不进入目标候选）。
func TestMobTargetsOnlyPlayersInSameDimension(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "DimTarget")
	player := findSession(t, instance, "DimTarget")
	processBarrier(t, conn)

	px, py, pz, _, _ := player.playerPosition()
	zombie := instance.addMob(world.DimensionOverworld, mobZombie, px+1, py, pz)
	if zombie == nil {
		t.Fatal("addMob returned nil")
	}

	// 对照：同维度玩家会被选为目标。
	instance.tickMobs(instance.playerSnapshot())
	instance.entityMu.Lock()
	target := zombie.TargetName
	instance.entityMu.Unlock()
	if target != player.name {
		t.Fatalf("同维度目标 = %q, want %q", target, player.name)
	}

	// 玩家切到另一维度（只改会话快照，不触发维度流程）：不得再被索敌。
	player.pose.Store(&playerPose{dim: world.DimensionNether, x: px, y: py, z: pz})
	instance.tickMobs(instance.playerSnapshot())
	instance.entityMu.Lock()
	target = zombie.TargetName
	instance.entityMu.Unlock()
	if target != "" {
		t.Fatalf("异维度玩家仍被索敌：%q", target)
	}
}
