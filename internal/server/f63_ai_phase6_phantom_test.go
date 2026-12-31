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

func TestPhase6PhantomBrainRegistered(t *testing.T) {
	spec := mobAISpecs[mobPhantom]
	if spec.brain == nil || len(spec.brain.activities) != 3 ||
		spec.brain.activities[0].activity != brainActivityPanic ||
		spec.brain.activities[1].activity != brainActivityFight ||
		spec.brain.activities[2].activity != brainActivityIdle {
		t.Fatalf("Phantom Brain 注册异常: %+v", spec.brain)
	}
}

func TestPhase6PhantomSwoopAndIdle(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "Phase6Phantom")
	defer conn.Close()
	player := findSession(t, instance, "Phase6Phantom")
	px, py, pz, _, _ := player.playerPosition()
	flattenTraceGround(instance, player, 12)
	phantom := instance.addMob(world.DimensionOverworld, mobPhantom, px+10, py+4, pz+6)
	if phantom == nil {
		t.Fatal("生成幻翼失败")
	}
	startX, startY, startZ := phantom.X, phantom.Y, phantom.Z
	instance.tickMobs(instance.playerSnapshot())
	instance.entityMu.Lock()
	act := phantom.AI.brainActivity
	phase := phantom.phantomState().AttackPhase
	orbit := phantom.phantomState().Flags&phantomFlagOrbitActive != 0
	anc := phantom.phantomState().Flags&phantomFlagAnchorSet != 0
	dist := phantom.phantomState().Distance
	height := phantom.phantomState().Height
	clock := phantom.phantomState().Clockwise
	ax, ay, az := float64(phantom.phantomState().AnchorX), float64(phantom.phantomState().AnchorY), float64(phantom.phantomState().AnchorZ)
	tx, ty, tz := phantom.phantomState().TargetX, phantom.phantomState().TargetY, phantom.phantomState().TargetZ
	instance.entityMu.Unlock()
	if act != brainActivityFight || phase != phantomAttackPhaseCircle || !orbit || !anc {
		t.Fatalf("Phantom 初始 FIGHT 状态异常: act=%v phase=%d orbit=%v anchor=%v", act, phase, orbit, anc)
	}
	if dist < phantomOrbitMinDistance || dist > phantomOrbitMaxDistance {
		t.Fatalf("Phantom 盘旋半径 = %v, want [5,15]", dist)
	}
	if height < phantomOrbitMinHeight || height > phantomOrbitMinHeight+phantomOrbitHeightRange {
		t.Fatalf("Phantom 盘旋高度 = %v, want [-4,5]", height)
	}
	if clock != 1 && clock != -1 {
		t.Fatalf("Phantom 盘旋方向 = %v, want ±1", clock)
	}
	horiz := math.Hypot(tx-ax, tz-az)
	if math.Abs(horiz-float64(dist)) > 1e-4 || math.Abs(ty-(ay-4+float64(height))) > 1e-4 {
		t.Fatalf("Phantom 盘旋目标点异常: target=(%v,%v,%v) anchor=(%v,%v,%v) dist=%v height=%v",
			tx, ty, tz, ax, ay, az, dist, height)
	}
	if phantom.X == startX && phantom.Y == startY && phantom.Z == startZ {
		t.Fatal("Phantom 盘旋未移动")
	}
	// 初始 sweep 延迟为 5 tick（start 当帧已 tick 一次，剩余 4 tick）。
	for i := 0; i < 8 && phantom.phantomState().AttackPhase != phantomAttackPhaseSwoop; i++ {
		instance.tickMobs(instance.playerSnapshot())
	}
	instance.entityMu.Lock()
	phase = phantom.phantomState().AttackPhase
	nextSweep := phantom.phantomState().NextSweepTicks
	instance.entityMu.Unlock()
	if phase != phantomAttackPhaseSwoop {
		t.Fatalf("Phantom 未进入 SWOOP: phase=%d", phase)
	}
	if nextSweep < phantomSweepTicksBase*phantomSweepTicksScale ||
		nextSweep > (phantomSweepTicksBase+phantomSweepTicksRand-1)*phantomSweepTicksScale {
		t.Fatalf("Phantom 下一次俯冲延迟 = %d, want [80,110]", nextSweep)
	}
	// 无目标时回到 IDLE 并恢复盘旋。
	player.pose.Store(&playerPose{dim: world.DimensionEnd, x: px, y: py, z: pz})
	instance.tickMobs(instance.playerSnapshot())
	instance.entityMu.Lock()
	act = phantom.AI.brainActivity
	orbit = phantom.phantomState().Flags&phantomFlagOrbitActive != 0
	phase = phantom.phantomState().AttackPhase
	instance.entityMu.Unlock()
	if act != brainActivityIdle || !orbit || phase != phantomAttackPhaseCircle {
		t.Fatalf("Phantom 无目标状态异常: act=%v orbit=%v phase=%d", act, orbit, phase)
	}
}

func TestPhase6PhantomSwoopAttackResetsToCircle(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "Phase6PhantomHit")
	defer conn.Close()
	instance.rules.naturalRegeneration.Store(false)
	player := findSession(t, instance, "Phase6PhantomHit")
	px, py, pz, _, _ := player.playerPosition()
	flattenTraceGround(instance, player, 12)
	phantom := instance.addMob(world.DimensionOverworld, mobPhantom, px+1.5, py, pz)
	if phantom == nil {
		t.Fatal("生成幻翼失败")
	}
	instance.tickMobs(instance.playerSnapshot())
	before, _, _ := player.healthStatus()
	instance.entityMu.Lock()
	phantom.X, phantom.Y, phantom.Z = px+1.5, py, pz
	phantom.phantomState().AttackPhase = phantomAttackPhaseSwoop
	phantom.phantomState().Flags &^= phantomFlagOrbitActive
	phantom.AttackCooldown = 0
	phantom.WasInRange = false
	instance.entityMu.Unlock()
	var after float32
	for i := 0; i < 20; i++ {
		instance.tickMobs(instance.playerSnapshot())
		after, _, _ = player.healthStatus()
		instance.entityMu.Lock()
		phase := phantom.phantomState().AttackPhase
		instance.entityMu.Unlock()
		if phase == phantomAttackPhaseCircle {
			break
		}
	}
	instance.entityMu.Lock()
	phase := phantom.phantomState().AttackPhase
	orbit := phantom.phantomState().Flags&phantomFlagOrbitActive != 0
	instance.entityMu.Unlock()
	if after >= before {
		t.Fatalf("Phantom 俯冲攻击未命中: health %v -> %v", before, after)
	}
	if phase != phantomAttackPhaseCircle || orbit {
		t.Fatalf("Phantom 命中后状态异常: phase=%d orbit=%v", phase, orbit)
	}
}
