//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/world"
)

// f52 / Phase 4：Brain / Activity 调度与 Frog/Tadpole 迁移测试。

func TestBrainActivityPriorityPreemptionAndMemoryExpiry(t *testing.T) {
	m := &mob{Kind: mobFrog, Dim: world.DimensionOverworld, X: 0, Y: 64, Z: 0}
	ctx := &aiContext{s: &Server{}, m: m}
	starts, stops, ticks := map[brainActivity]int{}, map[brainActivity]int{}, map[brainActivity]int{}
	spec := &brainSpec{
		activities: []brainActivitySpec{
			{
				activity: brainActivityIdle,
				priority: 10,
				canUse:   func(*aiContext) bool { return true },
				start:    func(*aiContext) { starts[brainActivityIdle]++ },
				tick:     func(*aiContext) { ticks[brainActivityIdle]++ },
				stop:     func(*aiContext) { stops[brainActivityIdle]++ },
			},
			{
				activity:    brainActivityHunt,
				priority:    0,
				canUse:      func(*aiContext) bool { return m.PanicTicks > 0 },
				canContinue: func(*aiContext) bool { return m.PanicTicks > 0 },
				start:       func(*aiContext) { starts[brainActivityHunt]++ },
				tick:        func(*aiContext) { ticks[brainActivityHunt]++; m.PanicTicks-- },
				stop:        func(*aiContext) { stops[brainActivityHunt]++ },
			},
		},
	}
	// 初始选择 IDLE 并在进入当帧 tick。
	tickBrainActivity(ctx, spec)
	if m.AI.brainActivity != brainActivityIdle || starts[brainActivityIdle] != 1 || ticks[brainActivityIdle] != 1 {
		t.Fatalf("初始 Activity = %v starts=%v ticks=%v", m.AI.brainActivity, starts, ticks)
	}
	// memory=2 触发高优先级 HUNT 抢占 IDLE：先 STOP IDLE，再 START/TICK HUNT。
	m.PanicTicks = 2
	tickBrainActivity(ctx, spec)
	if m.AI.brainActivity != brainActivityHunt || stops[brainActivityIdle] != 1 ||
		starts[brainActivityHunt] != 1 || ticks[brainActivityHunt] != 1 || m.PanicTicks != 1 {
		t.Fatalf("抢占后 Activity=%v stops=%v starts=%v ticks=%v memory=%d",
			m.AI.brainActivity, stops, starts, ticks, m.PanicTicks)
	}
	// 继续 HUNT 直到 memory 归零。
	tickBrainActivity(ctx, spec)
	if m.AI.brainActivity != brainActivityHunt || ticks[brainActivityHunt] != 2 || m.PanicTicks != 0 {
		t.Fatalf("HUNT 继续状态异常: activity=%v ticks=%v memory=%d", m.AI.brainActivity, ticks, m.PanicTicks)
	}
	// memory 过期后 CanContinue=false：STOP HUNT 并回到 IDLE。
	tickBrainActivity(ctx, spec)
	if m.AI.brainActivity != brainActivityIdle || stops[brainActivityHunt] != 1 || starts[brainActivityIdle] != 2 {
		t.Fatalf("记忆过期后 Activity=%v stops=%v starts=%v", m.AI.brainActivity, stops, starts)
	}
}

func TestBrainSpecValidation(t *testing.T) {
	valid := func() *brainSpec {
		return &brainSpec{activities: []brainActivitySpec{{
			activity: brainActivityIdle, priority: 0, tick: func(*aiContext) {},
		}}}
	}
	if err := validateBrainSpec(valid()); err != nil {
		t.Fatalf("valid brain rejected: %v", err)
	}
	cases := map[string]*brainSpec{
		"nil":       nil,
		"empty":     {activities: nil},
		"none id":   {activities: []brainActivitySpec{{activity: brainActivityNone, tick: func(*aiContext) {}}}},
		"nil tick":  {activities: []brainActivitySpec{{activity: brainActivityIdle}}},
		"duplicate": {activities: []brainActivitySpec{{activity: brainActivityIdle, tick: func(*aiContext) {}}, {activity: brainActivityIdle, tick: func(*aiContext) {}}}},
		"negative":  {activities: []brainActivitySpec{{activity: brainActivityIdle, priority: -1, tick: func(*aiContext) {}}}},
	}
	for name, spec := range cases {
		if err := validateBrainSpec(spec); err == nil {
			t.Fatalf("%s: expected validation error", name)
		}
	}
}

func TestPhase4FrogTadpoleBrainRegistered(t *testing.T) {
	for _, kind := range []mobKind{mobFrog, mobTadpole} {
		spec := mobAISpecs[kind]
		if spec.brain == nil || spec.tick == nil {
			t.Fatalf("%s 未注册 Brain/Activity", mobKinds[kind].name)
		}
	}
	frog := mobAISpecs[mobFrog].brain
	if len(frog.activities) != 2 || frog.activities[0].activity != brainActivityHunt ||
		frog.activities[1].activity != brainActivityIdle {
		t.Fatalf("frog Brain activities 顺序异常: %+v", frog.activities)
	}
}

func TestPhase4FrogBrainHuntAndReturnIdle(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "Phase4FrogBrain")
	defer conn.Close()
	instance.worldAge.Store(worldNightStart)
	player := findSession(t, instance, "Phase4FrogBrain")
	px, py, pz, _, _ := player.playerPosition()
	clearCorridor(instance, int(px), int(py)-1, int(pz), 4, 14)
	frog := instance.addMob(world.DimensionOverworld, mobFrog, px, py, pz)
	slime := instance.addMob(world.DimensionOverworld, mobSlime, px, py, pz+6)
	if frog == nil || slime == nil {
		t.Fatal("生成青蛙/史莱姆失败")
	}
	instance.entityMu.Lock()
	slime.Size = 1
	slime.NoAI = true
	instance.entityMu.Unlock()
	sawHunt := false
	sawIdleAfter := false
	wasHunt := false
	for i := 0; i < 240; i++ {
		instance.tickMobs(instance.playerSnapshot())
		instance.entityMu.Lock()
		act := frog.AI.brainActivity
		instance.entityMu.Unlock()
		if act == brainActivityHunt {
			sawHunt = true
			wasHunt = true
		}
		if wasHunt && act == brainActivityIdle && frog.FrogTongueState == frogTongueIdle {
			sawIdleAfter = true
		}
	}
	if !sawHunt {
		t.Fatal("青蛙没有进入 Brain HUNT Activity")
	}
	if !sawIdleAfter {
		t.Fatal("青蛙舌头结束后没有回到 Brain IDLE Activity")
	}
}

func TestPhase4TadpoleBrainActivity(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "Phase4Tadpole")
	defer conn.Close()
	px, py, pz := instance.spawnPositionFor(world.DimensionOverworld)
	w := instance.testWorld()
	baseX, floorY, baseZ := int(px), int(py)-1, int(pz)
	for dx := -1; dx <= 1; dx++ {
		for dz := -1; dz <= 1; dz++ {
			for dy := 1; dy <= 2; dy++ {
				w.SetBlock(baseX+dx, floorY+dy, baseZ+dz, world.WaterBlock)
			}
		}
	}
	tad := instance.addMob(world.DimensionOverworld, mobTadpole, px, py+1, pz)
	if tad == nil {
		t.Fatal("生成蝌蚪失败")
	}
	instance.entityMu.Lock()
	tad.PanicTicks = 3
	instance.entityMu.Unlock()
	instance.tickMobs(instance.playerSnapshot())
	instance.entityMu.Lock()
	act := tad.AI.brainActivity
	panicLeft := tad.PanicTicks
	instance.entityMu.Unlock()
	if act != brainActivityIdle {
		t.Fatalf("蝌蚪 Activity = %v, want idle", act)
	}
	if panicLeft != 2 {
		t.Fatalf("蝌蚪 panic memory = %d, want 2", panicLeft)
	}
}
