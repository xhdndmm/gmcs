//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/world"
)

func TestPhase4DragonBrainActivityTransitions(t *testing.T) {
	instance := &Server{dragonTypeID: 1}
	dragon := &dragonEntity{
		ID: 9, Dim: world.DimensionEnd, Health: dragonMaxHealth,
		PerchY: dragonPerchYFallback,
		Brain:  dragonBrainState{Activity: dragonActivityOrbit},
	}
	instance.dragon = dragon
	player, _ := f20DragonJoinedPlayer(instance, world.DimensionEnd, 10, 70, 10)
	players := []*session{player}
	if got := dragon.Brain.Activity.String(); got != "orbit" {
		t.Fatalf("初始活动 = %s, want orbit", got)
	}
	startX, startZ := dragon.X, dragon.Z
	for i := 0; i < 10; i++ {
		instance.tickDragon(players)
	}
	if dragon.X == startX && dragon.Z == startZ {
		t.Fatal("路径点盘旋没有移动龙")
	}
	if dragon.Brain.Activity != dragonActivityOrbit {
		t.Fatalf("盘旋活动 = %s, want orbit", dragon.Brain.Activity)
	}
	// 进入栖息 → 起飞 → 回到盘旋。
	instance.entityMu.Lock()
	instance.setDragonPhaseLocked(dragon, dragonPhaseLandingApproach)
	instance.entityMu.Unlock()
	if dragon.Brain.Activity != dragonActivityPerch {
		t.Fatalf("栖息活动 = %s, want perch", dragon.Brain.Activity)
	}
	dragon.X, dragon.Y, dragon.Z = 20, 70, 0
	instance.entityMu.Lock()
	instance.setDragonPhaseLocked(dragon, dragonPhaseTakeoff)
	instance.entityMu.Unlock()
	instance.tickDragon(players)
	if dragon.Brain.Activity != dragonActivityTakeoff || dragon.TakeoffTicks == 0 {
		t.Fatalf("起飞活动 = %s ticks=%d, want takeoff", dragon.Brain.Activity, dragon.TakeoffTicks)
	}
	instance.tickDragon(players)
	if dragon.Brain.Activity != dragonActivityOrbit {
		t.Fatalf("起飞结束活动 = %s, want orbit", dragon.Brain.Activity)
	}
	// 俯冲活动（原版 CHARGING_PLAYER）。
	dragon.ChargeTarget = dragonPathPoint{X: 10, Y: 70, Z: 10}
	dragon.ChargeTargetValid = true
	dragon.DivePlayer = player
	instance.entityMu.Lock()
	instance.setDragonPhaseLocked(dragon, dragonPhaseChargingPlayer)
	instance.entityMu.Unlock()
	instance.tickDragon(players)
	if dragon.Brain.Activity != dragonActivityDive {
		t.Fatalf("俯冲活动 = %s, want dive", dragon.Brain.Activity)
	}
}

func TestPhase4DragonOrbitWaypointLoops(t *testing.T) {
	d := &dragonEntity{X: 60, Y: 73, Z: 0}
	d.Brain = dragonBrainState{Activity: dragonActivityOrbit, Clockwise: true}
	d.advanceOrbitWaypoint()
	if len(d.Brain.Path) == 0 {
		t.Fatal("节点路径为空")
	}
	for i := 0; i < 200; i++ {
		d.advanceOrbitWaypoint()
	}
	if d.Brain.Waypoint < 0 || d.Brain.Waypoint >= dragonOrbitWaypointCount {
		t.Fatalf("Waypoint 越界: %d", d.Brain.Waypoint)
	}
}
