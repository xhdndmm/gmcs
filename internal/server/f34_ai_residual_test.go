//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"testing"

	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// f34 批次 AI/生物行为残差测试：
//   - 村民工作/休息日程（工作站/床目标）；
//   - 铁傀儡围绕生成点巡逻；
//   - 袭击者攻击村民/铁傀儡；
//   - 蜜蜂夜晚/降雨归巢（无花蜜时不改变 honey_level）；
//   - 成年猪灵狩猎疣猪兽。
//
// 原版依据与近似写在对应实现文件的注释中；本文件只锁定可观察行为。

// f34AIFlatArea 在 (baseX, floorY, baseZ) 周围铺石质地面并清空上方空气。
func f34AIFlatArea(instance *Server, baseX, floorY, baseZ, radius, height int) {
	w := instance.testWorld()
	for dx := -radius; dx <= radius; dx++ {
		for dz := -radius; dz <= radius; dz++ {
			w.SetBlock(baseX+dx, floorY, baseZ+dz, world.StoneBlock)
			for dy := 1; dy <= height; dy++ {
				w.SetBlock(baseX+dx, floorY+dy, baseZ+dz, world.AirBlock)
			}
		}
	}
}

// f34AIMobPosition 在 entityMu 下读取生物位置。
func f34AIMobPosition(instance *Server, m *mob) (float64, float64, float64) {
	instance.entityMu.Lock()
	defer instance.entityMu.Unlock()
	return m.X, m.Y, m.Z
}

// f34AIMobHealth 在 entityMu 下读取生物生命值。
func f34AIMobHealth(instance *Server, m *mob) float32 {
	instance.entityMu.Lock()
	defer instance.entityMu.Unlock()
	return m.Health
}

// f34AIBeeState 在 entityMu 下读取蜜蜂的归巢状态。
func f34AIBeeState(instance *Server, bee *mob) (stay int, nectar bool, targetX, targetZ float64) {
	instance.entityMu.Lock()
	defer instance.entityMu.Unlock()
	return bee.beeState().Stay, bee.beeState().Nectar, bee.beeState().TargetX, bee.beeState().TargetZ
}

// TestF34AIVillagerSchedulePhase 验证工作/休息时段边界与全天归一化。
func TestF34AIVillagerSchedulePhase(t *testing.T) {
	cases := []struct {
		dayTime int64
		want    villagerSchedulePhase
	}{
		{0, villagerScheduleIdle},
		{villagerWorkStart - 1, villagerScheduleIdle},
		{villagerWorkStart, villagerScheduleWork},
		{villagerWorkEnd - 1, villagerScheduleWork},
		{villagerWorkEnd, villagerScheduleIdle},
		{villagerRestStart - 1, villagerScheduleIdle},
		{villagerRestStart, villagerScheduleRest},
		{worldDayLength - 1, villagerScheduleRest},
		{worldDayLength + villagerWorkStart, villagerScheduleWork},
	}
	for _, tc := range cases {
		if got := villagerSchedulePhaseFor(tc.dayTime); got != tc.want {
			t.Fatalf("%d tick 的日程 = %d, want %d", tc.dayTime, got, tc.want)
		}
	}
}

// TestF34AIVillagerWorkRestSchedule 验证村民在工作时段走向工作站、休息时段
// 走向床，并在到达后停止。
func TestF34AIVillagerWorkRestSchedule(t *testing.T) {
	instance := newHopperTestServer(t)
	if !instance.mobsEnabled {
		t.Skip("生物系统未启用")
	}
	groundY := hopperTestPad(t, instance, 8, 8, 8)
	f34AIFlatArea(instance, 8, groundY, 8, 14, 8)
	// 工作站放在东侧、床放在西侧，避免两个目标方向混淆。
	placeBlockAt(t, instance, 12, groundY+1, 8, "minecraft:composter")
	placeBlockAt(t, instance, 4, groundY+1, 8, "minecraft:red_bed")

	villager := instance.addMob(world.DimensionOverworld, mobVillager,
		8.5, float64(groundY+1), 8.5)
	if villager == nil {
		t.Fatal("生成村民失败")
	}
	instance.entityMu.Lock()
	villager.Baby = false
	villager.AgeTicks = 0
	villager.HasJobSite = true
	villager.JobSite = [3]int{12, groundY + 1, 8}
	instance.entityMu.Unlock()

	// 工作时段：走向 x=12 的工作站，在 2 格外停下。
	instance.worldAge.Store(int64(villagerWorkStart))
	for i := 0; i < 80; i++ {
		instance.tickMobs(nil)
	}
	workX, _, workZ := f34AIMobPosition(instance, villager)
	if workX < 10.0 {
		t.Fatalf("工作时段村民 X = %v, want >= 10（工作站目标附近）", workX)
	}
	if math.Hypot(workX-12.5, workZ-8.5) > villagerScheduleArriveRange+1.0 {
		t.Fatalf("工作时段村民距工作站 = %v, want <= %v",
			math.Hypot(workX-12.5, workZ-8.5), villagerScheduleArriveRange)
	}

	// 休息时段：掉头走向 x=4 的床。
	instance.worldAge.Store(int64(villagerRestStart))
	for i := 0; i < 180; i++ {
		instance.tickMobs(nil)
	}
	restX, _, restZ := f34AIMobPosition(instance, villager)
	if restX > workX-1.0 {
		t.Fatalf("休息时段村民 X = %v, want 明显小于工作时段 %v", restX, workX)
	}
	if math.Hypot(restX-4.5, restZ-8.5) > villagerScheduleArriveRange+1.0 {
		t.Fatalf("休息时段村民距床 = %v, want <= %v",
			math.Hypot(restX-4.5, restZ-8.5), villagerScheduleArriveRange)
	}
}

// TestF34AIIronGolemPatrolStaysNearHome 验证铁傀儡在没有目标时围绕生成点
// 巡逻，而不是像普通游荡那样缓慢漂离。
func TestF34AIIronGolemPatrolStaysNearHome(t *testing.T) {
	instance := newHopperTestServer(t)
	if !instance.mobsEnabled {
		t.Skip("生物系统未启用")
	}
	groundY := hopperTestPad(t, instance, 8, 8, 8)
	f34AIFlatArea(instance, 8, groundY, 8, 16, 8)
	golem := instance.addMob(world.DimensionOverworld, mobIronGolem,
		8.5, float64(groundY+1), 8.5)
	if golem == nil {
		t.Fatal("生成铁傀儡失败")
	}
	homeX, _, homeZ := f34AIMobPosition(instance, golem)
	moved := false
	for i := 0; i < 400; i++ {
		instance.tickMobs(nil)
		x, _, z := f34AIMobPosition(instance, golem)
		if math.Hypot(x-homeX, z-homeZ) > 0.5 {
			moved = true
		}
		if distance := math.Hypot(x-homeX, z-homeZ); distance > ironGolemPatrolRadius+2 {
			t.Fatalf("第 %d tick 铁傀儡距巡逻中心 = %v, want <= %v",
				i, distance, ironGolemPatrolRadius+2)
		}
	}
	if !moved {
		t.Fatal("铁傀儡 400 tick 内没有离开生成点巡逻")
	}
	instance.entityMu.Lock()
	patrolSet := golem.IronGolemPatrolSet
	instance.entityMu.Unlock()
	if !patrolSet {
		t.Fatal("铁傀儡未初始化巡逻中心")
	}
}

// TestF34AIRaiderAttacksVillager 验证掠夺者会主动攻击附近的村民；袭击
// 波次成员复用同一 AI 路径。
func TestF34AIRaiderAttacksVillager(t *testing.T) {
	instance := newHopperTestServer(t)
	if !instance.mobsEnabled {
		t.Skip("生物系统未启用")
	}
	groundY := hopperTestPad(t, instance, 8, 8, 8)
	f34AIFlatArea(instance, 8, groundY, 8, 14, 8)
	villager := instance.addMob(world.DimensionOverworld, mobVillager,
		8.5, float64(groundY+1), 8.5)
	pillager := instance.addMob(world.DimensionOverworld, mobPillager,
		11.5, float64(groundY+1), 8.5)
	if villager == nil || pillager == nil {
		t.Fatal("生成村民/掠夺者失败")
	}
	instance.entityMu.Lock()
	villager.Baby = false
	villager.AgeTicks = 0
	pillager.Baby = false
	instance.entityMu.Unlock()

	before := f34AIMobHealth(instance, villager)
	for i := 0; i < 160; i++ {
		instance.tickMobs(nil)
		if f34AIMobHealth(instance, villager) < before {
			return
		}
	}
	t.Fatalf("掠夺者 160 tick 内没有攻击村民：生命仍为 %v", before)
}

// TestF34AIBeeReturnsToHiveAtNight 验证夜晚没有花蜜的蜜蜂也会回巢停留，
// 且不会把空手回巢误当成采蜜而提升 honey_level。
func TestF34AIBeeReturnsToHiveAtNight(t *testing.T) {
	instance := newHopperTestServer(t)
	if !instance.mobsEnabled {
		t.Skip("生物系统未启用")
	}
	groundY := hopperTestPad(t, instance, 8, 8, 8)
	f34AIFlatArea(instance, 8, groundY, 8, 10, 8)
	placeBlockAt(t, instance, 12, groundY+1, 8, "minecraft:bee_nest")
	bee := instance.addMob(world.DimensionOverworld, mobBee,
		8.5, float64(groundY+1), 8.5)
	if bee == nil {
		t.Fatal("生成蜜蜂失败")
	}
	instance.worldAge.Store(worldNightStart)

	rested := false
	for i := 0; i < 240; i++ {
		instance.tickMobs(nil)
		stay, _, _, _ := f34AIBeeState(instance, bee)
		if stay > 0 {
			rested = true
			break
		}
	}
	if !rested {
		t.Fatal("蜜蜂 240 tick 内没有在夜晚回巢停留")
	}
	if _, nectar, _, _ := f34AIBeeState(instance, bee); nectar {
		t.Fatal("空手回巢的蜜蜂被错误标记为携带花蜜")
	}
	if _, props, ok := registry.StateProps(instance.testWorld().BlockAt(12, groundY+1, 8)); !ok || props["honey_level"] != "0" {
		t.Fatalf("夜晚空手回巢后 honey_level = %q ok=%v, want 0", props["honey_level"], ok)
	}
}

// TestF34AIPiglinHuntsHoglin 验证成年猪灵会追击并攻击附近的疣猪兽。
func TestF34AIPiglinHuntsHoglin(t *testing.T) {
	instance := newHopperTestServer(t)
	if !instance.mobsEnabled {
		t.Skip("生物系统未启用")
	}
	groundY := hopperTestPad(t, instance, 8, 8, 8)
	f34AIFlatArea(instance, 8, groundY, 8, 14, 8)
	piglin := instance.addMob(world.DimensionOverworld, mobPiglin,
		8.5, float64(groundY+1), 8.5)
	hoglin := instance.addMob(world.DimensionOverworld, mobHoglin,
		12.5, float64(groundY+1), 8.5)
	if piglin == nil || hoglin == nil {
		t.Fatal("生成猪灵/疣猪兽失败")
	}
	instance.entityMu.Lock()
	piglin.Baby = false
	hoglin.Baby = false
	instance.entityMu.Unlock()

	before := f34AIMobHealth(instance, hoglin)
	for i := 0; i < 180; i++ {
		instance.tickMobs(nil)
		if f34AIMobHealth(instance, hoglin) < before {
			return
		}
	}
	t.Fatalf("猪灵 180 tick 内没有狩猎疣猪兽：生命仍为 %v", before)
}
