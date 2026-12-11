//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/world"
)

// 蝌蚪成长测试：TadpoleAge 达到 mobTadpoleGrowTicks 后蝌蚪被移除，
// 原位置生成按群系选择变体的青蛙（原版 Tadpole.ageUp）。

// TestTadpoleGrowsIntoFrog 验证成长后蝌蚪消失、青蛙出现在原位置，且
// 自定义名与成年状态被保留。
func TestTadpoleGrowsIntoFrog(t *testing.T) {
	instance := newTadpoleGrowthTestServer(t, "TadpoleGrow")
	x, y, z := instance.spawnPositionFor(world.DimensionOverworld)
	tadpole := instance.addMob(world.DimensionOverworld, mobTadpole, x, y, z)
	if tadpole == nil {
		t.Fatal("生成蝌蚪失败")
	}
	instance.entityMu.Lock()
	tadpole.TadpoleAge = mobTadpoleGrowTicks - 1
	tadpole.CustomName = "Grow"
	tadpole.CustomNameVisible = true
	tadpoleID := tadpole.ID
	instance.entityMu.Unlock()

	before := tadpoleTestMobIDs(instance)
	instance.tick()

	if still := tadpoleTestMob(instance, tadpoleID); still != nil {
		t.Fatal("成长后的蝌蚪仍在生物表中")
	}
	instance.entityMu.Lock()
	for _, tracker := range instance.entityTrack {
		if tracker.ids.has(tadpoleID) {
			instance.entityMu.Unlock()
			t.Fatal("成长后的蝌蚪仍留在实体跟踪集中")
		}
	}
	instance.entityMu.Unlock()
	frog := tadpoleTestSingleNewMob(t, instance, before, mobFrog)
	if frog == nil {
		t.Fatal("蝌蚪未长成青蛙")
	}
	if frog.X != x || frog.Y != y || frog.Z != z {
		t.Fatalf("青蛙位置 = (%.2f, %.2f, %.2f), want (%.2f, %.2f, %.2f)",
			frog.X, frog.Y, frog.Z, x, y, z)
	}
	if frog.CustomName != "Grow" || !frog.CustomNameVisible {
		t.Fatalf("自定义名 = %q (visible=%v), want \"Grow\" (visible=true)",
			frog.CustomName, frog.CustomNameVisible)
	}
	if frog.Baby {
		t.Fatal("蝌蚪成长生成的青蛙是幼年，want 成年")
	}
}

// TestTadpoleGrowthVariantByBiome 验证青蛙变体取蝌蚪所在位置的群系：
// desert → warm、snowy_plains → cold、plains → temperate。
func TestTadpoleGrowthVariantByBiome(t *testing.T) {
	cases := []struct {
		name    string
		suffix  string
		biome   string
		variant uint8
	}{
		{"temperate", "T", "minecraft:plains", frogVariantTemperate},
		{"warm", "W", "minecraft:desert", frogVariantWarm},
		{"cold", "C", "minecraft:snowy_plains", frogVariantCold},
	}
	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			instance := newTadpoleGrowthTestServer(t, "Tadpole"+tc.suffix)
			x, y, z := instance.spawnPositionFor(world.DimensionOverworld)
			setTestBiome(t, instance.testWorld(), int(x), int(z), uint16(frogBiomeID(t, tc.biome)))
			tadpole := instance.addMob(world.DimensionOverworld, mobTadpole, x, y, z)
			if tadpole == nil {
				t.Fatal("生成蝌蚪失败")
			}
			instance.entityMu.Lock()
			tadpole.TadpoleAge = mobTadpoleGrowTicks - 1
			instance.entityMu.Unlock()

			before := tadpoleTestMobIDs(instance)
			instance.tick()

			frog := tadpoleTestSingleNewMob(t, instance, before, mobFrog)
			if frog == nil {
				t.Fatal("蝌蚪未长成青蛙")
			}
			if frog.FrogVariant != tc.variant {
				t.Fatalf("群系 %s 的青蛙变体 = %d, want %d", tc.biome, frog.FrogVariant, tc.variant)
			}
		})
	}
}

// TestTadpoleGrowthIgnoresOtherMobs 验证成长计时只作用于蝌蚪：其他生物
// 即使 TadpoleAge 达到阈值也不会被转化。
func TestTadpoleGrowthIgnoresOtherMobs(t *testing.T) {
	instance := newTadpoleGrowthTestServer(t, "TadpoleOther")
	x, y, z := instance.spawnPositionFor(world.DimensionOverworld)
	cod := instance.addMob(world.DimensionOverworld, mobCod, x+1, y, z)
	frog := instance.addMob(world.DimensionOverworld, mobFrog, x+2, y, z)
	if cod == nil || frog == nil {
		t.Fatal("生成对照生物失败")
	}
	instance.entityMu.Lock()
	cod.TadpoleAge = mobTadpoleGrowTicks
	frog.TadpoleAge = mobTadpoleGrowTicks
	codID, frogID := cod.ID, frog.ID
	instance.entityMu.Unlock()

	instance.tick()

	if tadpoleTestMob(instance, codID) == nil {
		t.Fatal("鳕鱼被成长计时移除")
	}
	if tadpoleTestMob(instance, frogID) == nil {
		t.Fatal("成年青蛙被成长计时替换")
	}
	instance.entityMu.Lock()
	codAge, frogAge := cod.TadpoleAge, frog.TadpoleAge
	instance.entityMu.Unlock()
	if codAge != mobTadpoleGrowTicks || frogAge != mobTadpoleGrowTicks {
		t.Fatalf("非蝌蚪的 TadpoleAge 被推进 = (%d, %d), want (%d, %d)",
			codAge, frogAge, mobTadpoleGrowTicks, mobTadpoleGrowTicks)
	}
}

// TestTadpoleGrowthTimerBoundary 验证成长阈值的边界语义：还差 2 tick 时
// 不成长、计时被重置后重新累计，达到阈值的那一 tick 才转化成青蛙。
func TestTadpoleGrowthTimerBoundary(t *testing.T) {
	instance := newTadpoleGrowthTestServer(t, "TadpoleTimer")
	x, y, z := instance.spawnPositionFor(world.DimensionOverworld)
	tadpole := instance.addMob(world.DimensionOverworld, mobTadpole, x, y, z)
	if tadpole == nil {
		t.Fatal("生成蝌蚪失败")
	}
	tadpoleID := tadpole.ID

	// 还差 2 tick：第一 tick 后仍是蝌蚪，计时推进到阈值 -1。
	instance.entityMu.Lock()
	tadpole.TadpoleAge = mobTadpoleGrowTicks - 2
	instance.entityMu.Unlock()
	instance.tick()
	if tadpoleTestMob(instance, tadpoleID) == nil {
		t.Fatal("未到成长阈值的蝌蚪被提前转化")
	}
	instance.entityMu.Lock()
	age := tadpole.TadpoleAge
	instance.entityMu.Unlock()
	if age != mobTadpoleGrowTicks-1 {
		t.Fatalf("成长计时 = %d, want %d", age, mobTadpoleGrowTicks-1)
	}

	// 重置计时后重新累计：归零后的下一 tick 仍不应成长。
	instance.entityMu.Lock()
	tadpole.TadpoleAge = 0
	instance.entityMu.Unlock()
	instance.tick()
	if tadpoleTestMob(instance, tadpoleID) == nil {
		t.Fatal("计时重置后的蝌蚪在下一 tick 就成长")
	}
	instance.entityMu.Lock()
	age = tadpole.TadpoleAge
	instance.entityMu.Unlock()
	if age != 1 {
		t.Fatalf("重置后的成长计时 = %d, want 1", age)
	}

	// 阈值前最后一 tick：本次 tick 达到 mobTadpoleGrowTicks 并转化。
	before := tadpoleTestMobIDs(instance)
	instance.entityMu.Lock()
	tadpole.TadpoleAge = mobTadpoleGrowTicks - 1
	instance.entityMu.Unlock()
	instance.tick()
	if tadpoleTestMob(instance, tadpoleID) != nil {
		t.Fatal("达到成长阈值的蝌蚪仍留在生物表中")
	}
	if frog := tadpoleTestSingleNewMob(t, instance, before, mobFrog); frog == nil {
		t.Fatal("达到成长阈值的蝌蚪未长成青蛙")
	}
}

// newTadpoleGrowthTestServer 建立关闭怪物生成、使用临时世界目录的测试
// 服务器（蝌蚪成长只依赖 mob 状态与群系，不需要真实客户端交互）。
func newTadpoleGrowthTestServer(t *testing.T, name string) *Server {
	t.Helper()
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, name)
	return instance
}

// tadpoleTestMobIDs 返回当前全部生物 ID 的快照，用于识别 tick 后新生成
// 的生物（自然生成的其他生物不会干扰断言）。
func tadpoleTestMobIDs(instance *Server) map[int32]bool {
	instance.entityMu.Lock()
	defer instance.entityMu.Unlock()
	ids := make(map[int32]bool, len(instance.mobs))
	for id := range instance.mobs {
		ids[id] = true
	}
	return ids
}

// tadpoleTestMob 返回指定 ID 的生物，不存在时返回 nil。
func tadpoleTestMob(instance *Server, id int32) *mob {
	instance.entityMu.Lock()
	defer instance.entityMu.Unlock()
	return instance.mobs[id]
}

// tadpoleTestSingleNewMob 返回 before 快照之后新出现的指定种类生物；
// 出现多只时判定测试失败。
func tadpoleTestSingleNewMob(t *testing.T, instance *Server, before map[int32]bool, kind mobKind) *mob {
	t.Helper()
	var found *mob
	instance.entityMu.Lock()
	for id, m := range instance.mobs {
		if before[id] || m == nil || m.Kind != kind {
			continue
		}
		if found != nil {
			instance.entityMu.Unlock()
			t.Fatalf("tick 后新增了多只 %s", mobKinds[kind].name)
		}
		found = m
	}
	instance.entityMu.Unlock()
	return found
}
