//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/world"
)

// f51 / Phase 2.6：蜘蛛家族（mobSpider / mobCaveSpider）Goal/Selector 测试。

func TestPhase26SpiderFamilyGoalRegistered(t *testing.T) {
	for _, kind := range []mobKind{mobSpider, mobCaveSpider} {
		spec := mobAISpecs[kind]
		if spec.tick == nil {
			t.Fatalf("%s 未注册 Goal/Selector", mobKinds[kind].name)
		}
		if len(spec.targetGoals) != 1 || spec.targetGoals[0].goal.Flags() != goalTarget {
			t.Fatalf("%s target selector 异常", mobKinds[kind].name)
		}
		if len(spec.goals) != 1 {
			t.Fatalf("%s behavior selector 数量 = %d, want 1", mobKinds[kind].name, len(spec.goals))
		}
	}
}

func TestPhase26SpiderTargetNeutralByDay(t *testing.T) {
	player := &session{name: "PlayerA"}
	server := &Server{}
	server.worldAge.Store(0) // 白天
	spider := &mob{Kind: mobSpider, Dim: world.DimensionOverworld, X: 0, Y: 64, Z: 0}
	ctx := &aiContext{
		s: server, m: spider, stats: mobKinds[mobSpider],
		senses: aiSenses{nearest: player, nearestDistance: 5},
	}
	if got, _ := resolveSpiderTarget(ctx); got != nil {
		t.Fatalf("白天未激怒普通蜘蛛目标 = %v, want nil", got)
	}
	// 洞穴蜘蛛白天仍索敌。
	cave := &mob{Kind: mobCaveSpider, Dim: world.DimensionOverworld, X: 0, Y: 64, Z: 0}
	ctx.m, ctx.stats = cave, mobKinds[mobCaveSpider]
	if got, _ := resolveSpiderTarget(ctx); got != player {
		t.Fatalf("洞穴蜘蛛白天目标 = %v, want PlayerA", got)
	}
	// 夜晚普通蜘蛛主动索敌。
	server.worldAge.Store(worldNightStart)
	ctx.m, ctx.stats = spider, mobKinds[mobSpider]
	if got, _ := resolveSpiderTarget(ctx); got != player {
		t.Fatalf("夜晚普通蜘蛛目标 = %v, want PlayerA", got)
	}
	// 白天被激怒后也可锁定攻击者。
	server.worldAge.Store(0)
	spider.Angry = true
	if got, _ := resolveSpiderTarget(ctx); got != player {
		t.Fatalf("白天激怒蜘蛛目标 = %v, want PlayerA", got)
	}
}

func TestPhase26SpiderGoalClimbsWallTowardTarget(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "Phase26Spider")
	defer conn.Close()
	instance.worldAge.Store(worldNightStart)
	player := findSession(t, instance, "Phase26Spider")
	px, py, pz := instance.spawnPositionFor(world.DimensionOverworld)
	baseX, floorY, baseZ := int(math.Floor(px)), int(math.Floor(py))-1, int(math.Floor(pz))
	w := instance.testWorld()
	for dx := -3; dx <= 3; dx++ {
		for dz := -2; dz <= 8; dz++ {
			w.SetBlock(baseX+dx, floorY, baseZ+dz, world.StoneBlock)
			for dy := 1; dy <= 8; dy++ {
				w.SetBlock(baseX+dx, floorY+dy, baseZ+dz, world.AirBlock)
			}
		}
	}
	for dz := -1; dz <= 8; dz++ {
		for dy := 1; dy <= 5; dy++ {
			w.SetBlock(baseX-1, floorY+dy, baseZ+dz, world.StoneBlock)
			w.SetBlock(baseX+1, floorY+dy, baseZ+dz, world.StoneBlock)
		}
	}
	for dx := -1; dx <= 1; dx++ {
		for dy := 1; dy <= 4; dy++ {
			w.SetBlock(baseX+dx, floorY+dy, baseZ+3, world.StoneBlock)
		}
		for dy := 1; dy <= 5; dy++ {
			w.SetBlock(baseX+dx, floorY+dy, baseZ+8, world.StoneBlock)
		}
	}
	spider := instance.addMob(world.DimensionOverworld, mobSpider, px, py, pz+4)
	if spider == nil {
		t.Fatal("生成蜘蛛失败")
	}
	instance.entityMu.Lock()
	startY := spider.Y
	spider.HurtByName = player.name
	spider.HurtByTicks = 20000
	spider.Angry = true
	instance.entityMu.Unlock()
	for i := 0; i < 100; i++ {
		instance.tickMobs(instance.playerSnapshot())
	}
	instance.entityMu.Lock()
	endY := spider.Y
	instance.entityMu.Unlock()
	if endY <= startY+0.1 {
		t.Fatalf("蜘蛛没有通过 Goal 沿墙攀爬: Y %.3f -> %.3f", startY, endY)
	}
}
