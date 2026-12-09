//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// ironGolemArmAxis 是铁傀儡结构手臂行的两个水平朝向（原版 BlockPattern 会
// 尝试 4 个水平旋转，等价于手臂沿 X 轴或沿 Z 轴两种形状）。
type ironGolemArmAxis int

const (
	ironGolemArmsAlongX ironGolemArmAxis = iota
	ironGolemArmsAlongZ
)

// placeIronGolemStructure 在 (x, baseY, z) 处搭建铁傀儡结构：底层铁块在
// baseY，手臂行在 baseY+1（沿 axis 展开），南瓜在 baseY+2。
// pumpkinName 为放置的南瓜方块名，用于验证普通南瓜不会触发。
func placeIronGolemStructure(t *testing.T, instance *Server, x, baseY, z int, axis ironGolemArmAxis, pumpkinName string) (pumpkinY int) {
	t.Helper()
	w := instance.testWorld()
	ironState, ok := registry.BlockStateIDs[ironGolemBuildBodyName]
	if !ok {
		t.Fatalf("注册表缺少 %s", ironGolemBuildBodyName)
	}
	pumpkinState, ok := registry.BlockStateIDs[pumpkinName]
	if !ok {
		t.Fatalf("注册表缺少 %s", pumpkinName)
	}
	arms := [2][3]int{{x - 1, baseY + 1, z}, {x + 1, baseY + 1, z}}
	if axis == ironGolemArmsAlongZ {
		arms = [2][3]int{{x, baseY + 1, z - 1}, {x, baseY + 1, z + 1}}
	}
	pumpkinY = baseY + 2
	// 4 块铁块：南瓜正下方的手臂行中心、手臂行两侧，以及其下方的腿块。
	for _, pos := range [][3]int{
		{x, baseY, z}, {x, baseY + 1, z}, arms[0], arms[1], {x, pumpkinY, z},
	} {
		state := ironState
		if pos[1] == pumpkinY {
			state = pumpkinState
		}
		if !w.SetBlock(pos[0], pos[1], pos[2], state) {
			t.Fatalf("SetBlock(%v) 失败", pos)
		}
	}
	return pumpkinY
}

// countMobsOfKind 返回存活生物中指定种类的数量。
func countMobsOfKind(instance *Server, kind mobKind) int {
	instance.entityMu.Lock()
	defer instance.entityMu.Unlock()
	count := 0
	for _, m := range instance.mobs {
		if m != nil && !m.Dead && m.Kind == kind {
			count++
		}
	}
	return count
}

// TestIronGolemBuildSpawnsGolem 验证雕纹南瓜放在 4 块铁块组成的 T 形结构上会
// 生成铁傀儡，并消耗南瓜与铁块（原版 CarvedPumpkinBlock 的结构感应）。
func TestIronGolemBuildSpawnsGolem(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "GolemBuild")
	if !instance.mobsEnabled {
		t.Skip("生物系统未启用")
	}
	px, py, pz := instance.spawnPositionFor(world.DimensionOverworld)
	baseX := int(math.Floor(px)) + 3
	floorY := int(math.Floor(py)) - 1
	baseZ := int(math.Floor(pz)) + 3
	clearCorridor(instance, baseX, floorY, baseZ, 1, 1)
	pumpkinY := placeIronGolemStructure(t, instance, baseX, floorY+1, baseZ, ironGolemArmsAlongX, ironGolemBuildPumpkinName)
	for i := 0; i < 5 && countMobsOfKind(instance, mobIronGolem) == 0; i++ {
		instance.tick()
	}
	if got := countMobsOfKind(instance, mobIronGolem); got != 1 {
		t.Fatalf("铁傀儡数量 = %d，期望 1", got)
	}
	// 结构方块被消耗：南瓜与 4 块铁块都变为空气。
	for _, pos := range [][3]int{
		{baseX, pumpkinY, baseZ},
		{baseX, pumpkinY - 1, baseZ},
		{baseX, pumpkinY - 2, baseZ},
		{baseX - 1, pumpkinY - 1, baseZ},
		{baseX + 1, pumpkinY - 1, baseZ},
	} {
		if state := instance.testWorld().BlockAt(pos[0], pos[1], pos[2]); state != world.AirBlock {
			t.Fatalf("结构方块 %v 状态 = %d，期望空气", pos, state)
		}
	}
}

// TestIronGolemBuildIgnoresInvalidStructure 验证结构不完整或南瓜未雕刻时不会
// 生成铁傀儡（原版只接受 4 块铁块 + 雕纹南瓜/南瓜灯）。
func TestIronGolemBuildIgnoresInvalidStructure(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "GolemBadBuild")
	if !instance.mobsEnabled {
		t.Skip("生物系统未启用")
	}
	px, py, pz := instance.spawnPositionFor(world.DimensionOverworld)
	floorY := int(math.Floor(py)) - 1
	baseX := int(math.Floor(px))
	baseZ := int(math.Floor(pz))
	cases := []struct {
		name    string
		offset  int
		axis    ironGolemArmAxis
		pumpkin string
		// remove 是搭建后要挖掉的方块（模拟结构缺块）。
		remove [3]int
	}{
		{
			name: "缺少腿方块", offset: 3, axis: ironGolemArmsAlongX,
			pumpkin: ironGolemBuildPumpkinName,
			remove:  [3]int{baseX + 3, floorY + 1, baseZ},
		},
		{
			name: "缺少手臂方块", offset: 9, axis: ironGolemArmsAlongZ,
			pumpkin: ironGolemBuildPumpkinName,
			remove:  [3]int{baseX + 9, floorY + 2, baseZ + 1},
		},
		{
			name: "普通南瓜", offset: 15, axis: ironGolemArmsAlongX,
			pumpkin: "minecraft:pumpkin",
		},
	}
	for _, tc := range cases {
		clearCorridor(instance, baseX+tc.offset, floorY, baseZ, 1, 1)
		placeIronGolemStructure(t, instance, baseX+tc.offset, floorY+1, baseZ, tc.axis, tc.pumpkin)
		if tc.remove != ([3]int{}) {
			if !instance.testWorld().SetBlock(tc.remove[0], tc.remove[1], tc.remove[2], world.AirBlock) {
				t.Fatalf("%s: 清除方块 %v 失败", tc.name, tc.remove)
			}
		}
	}
	for i := 0; i < 10; i++ {
		instance.tick()
	}
	if got := countMobsOfKind(instance, mobIronGolem); got != 0 {
		t.Fatalf("无效结构生成了 %d 只铁傀儡，期望 0", got)
	}
}

// TestBuiltIronGolemAttacksHostileMob 验证搭建生成的铁傀儡会攻击附近的敌对
// 生物（原版 IronGolem 的 ActiveTargetGoal）。
func TestBuiltIronGolemAttacksHostileMob(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "GolemBuildAttack")
	if !instance.mobsEnabled {
		t.Skip("生物系统未启用")
	}
	px, py, pz := instance.spawnPositionFor(world.DimensionOverworld)
	baseX := int(math.Floor(px)) + 3
	floorY := int(math.Floor(py)) - 1
	baseZ := int(math.Floor(pz)) + 3
	clearCorridor(instance, baseX, floorY, baseZ, 1, 3)
	placeIronGolemStructure(t, instance, baseX, floorY+1, baseZ, ironGolemArmsAlongX, ironGolemBuildPumpkinName)
	for i := 0; i < 5 && countMobsOfKind(instance, mobIronGolem) == 0; i++ {
		instance.tick()
	}
	if countMobsOfKind(instance, mobIronGolem) != 1 {
		t.Fatal("结构没有生成铁傀儡")
	}
	zombie := instance.addMob(world.DimensionOverworld, mobZombie,
		float64(baseX)+0.5, float64(floorY+1), float64(baseZ)+2.5)
	if zombie == nil {
		t.Skip("注册表缺少僵尸实体类型")
	}
	instance.entityMu.Lock()
	zombie.Health = mobKinds[mobZombie].health
	zombieID := zombie.ID
	instance.entityMu.Unlock()
	for i := 0; i < 40; i++ {
		instance.tick()
		instance.entityMu.Lock()
		current := instance.mobs[zombieID]
		health := float32(0)
		if current != nil {
			health = current.Health
		}
		instance.entityMu.Unlock()
		if health < mobKinds[mobZombie].health {
			return
		}
	}
	t.Fatal("铁傀儡没有攻击附近的僵尸")
}

// TestIronGolemDefendsVillagers 验证铁傀儡优先攻击威胁村民的敌对生物
// （原版 DefendVillageTargetGoal），即使铁傀儡身边另有更近的敌对生物。
func TestIronGolemDefendsVillagers(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "GolemVillage")
	if !instance.mobsEnabled {
		t.Skip("生物系统未启用")
	}
	px, py, pz := instance.spawnPositionFor(world.DimensionOverworld)
	golem := instance.addMob(world.DimensionOverworld, mobIronGolem, px, py, pz)
	villager := instance.addMob(world.DimensionOverworld, mobVillager, px+16, py, pz)
	threat := instance.addMob(world.DimensionOverworld, mobZombie, px+17, py, pz)
	closer := instance.addMob(world.DimensionOverworld, mobZombie, px+1.5, py, pz)
	if golem == nil || villager == nil || threat == nil || closer == nil {
		t.Skip("注册表缺少铁傀儡/村民/僵尸实体类型")
	}
	instance.entityMu.Lock()
	nearest := instance.nearestHostileMobLocked(golem)
	target := instance.ironGolemTargetLocked(golem)
	instance.entityMu.Unlock()
	if nearest != closer {
		t.Fatalf("最近敌对生物 = %v，期望身边的僵尸", nearest)
	}
	if target != threat {
		t.Fatalf("铁傀儡目标 = %v，期望威胁村民的僵尸", target)
	}
}
