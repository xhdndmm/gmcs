//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gmcs/internal/world"
)

// 固定种子末影龙阶段/动作 trace（对照 1.21.11 反编译 EnderDragonPhaseManager
// 与各 Dragon*Phase；公式与常量见 dragon_phases.go 与 dragon_vanilla_phases_test.go）。
// trace 记录：
//   - phase 切换 tick（STRAFE_PLAYER / LANDING_APPROACH / LANDING / SITTING_* /
//     TAKEOFF / CHARGING_PLAYER）；
//   - 每次切换/关键 tick 的龙位置、Yaw、当前飞行目标；
//   - 世界动作：STRAFE 龙火球发射目标、栖息吐息云生成位置。

type dragonTraceSample struct {
	tick   int
	phase  dragonPhase
	x      float64
	y      float64
	z      float64
	yaw    float32
	target dragonPathPoint
	hasTgt bool
}

type dragonTraceAction struct {
	tick  int
	kind  string
	x     float64
	y     float64
	z     float64
	phase dragonPhase
}

type dragonTrace struct {
	samples   []dragonTraceSample
	actions   []dragonTraceAction
	canonical string
	hash      string
}

const fixedDragonTraceSeed = uint64(0x5EED1234)

func runFixedSeedDragonTrace(t *testing.T) dragonTrace {
	t.Helper()
	instance := &Server{
		dragonTypeID: 1, endCrystalTypeID: 42,
		arrowsEnabled: true, dragonFireballTypeID: 77,
		arrows: make(map[int32]*arrowEntity),
	}
	instance.randState.Store(fixedDragonTraceSeed)
	player := &session{writer: &discardWriter{}, server: instance, health: maxPlayerHealth, food: maxPlayerFood}
	player.joined.Store(true)
	player.pose.Store(&playerPose{dim: world.DimensionEnd, x: 0, y: 70, z: 0})
	dragon := &dragonEntity{
		ID: 9, Dim: world.DimensionEnd, X: 60, Y: 73, Z: 0, Health: dragonMaxHealth,
		PerchY: 70, Brain: dragonBrainState{Activity: dragonActivityOrbit, Clockwise: true},
		Phase: dragonPhaseHoldingPattern,
	}
	dragon.ensureDragonNodes(nil)
	instance.dragon = dragon
	players := []*session{player}

	trace := dragonTrace{samples: make([]dragonTraceSample, 0, 256)}
	tick := 0
	lastPhase := dragonPhaseNone
	step := func() {
		tick++
		beforeClouds := len(dragon.BreathClouds)
		beforeFireballs := len(dragon.Fireballs)
		instance.tickDragon(players)
		instance.entityMu.Lock()
		// 新龙火球：记录射手龙发射时的目标（由箭矢速度反推玩家位置不是稳定值，
		// 这里直接按 fireball 剩余飞行方向与当前玩家位置记录；动作事件本身
		// 只在 STRAFE 瞄准命中时发生）。
		if len(dragon.Fireballs) > beforeFireballs {
			last := dragon.Fireballs[len(dragon.Fireballs)-1]
			trace.actions = append(trace.actions, dragonTraceAction{
				tick: tick, kind: "dragon_fireball",
				x: last.arrow.X, y: last.arrow.Y, z: last.arrow.Z, phase: dragon.Phase,
			})
		}
		if len(dragon.BreathClouds) > beforeClouds {
			for _, cloud := range dragon.BreathClouds[beforeClouds:] {
				trace.actions = append(trace.actions, dragonTraceAction{
					tick: tick, kind: "breath_cloud",
					x: cloud.x, y: cloud.y, z: cloud.z, phase: dragon.Phase,
				})
			}
		}
		if dragon.Phase != lastPhase || tick <= 3 {
			lastPhase = dragon.Phase
			trace.samples = append(trace.samples, dragonTraceSample{
				tick: tick, phase: dragon.Phase,
				x: dragon.X, y: dragon.Y, z: dragon.Z, yaw: dragon.Yaw,
				target: dragon.PhaseTarget, hasTgt: dragon.PhaseTargetValid,
			})
		}
		instance.entityMu.Unlock()
	}
	phaseIs := func(p dragonPhase) bool {
		instance.entityMu.Lock()
		defer instance.entityMu.Unlock()
		return dragon.Phase == p
	}
	stepUntil := func(want dragonPhase, limit int) {
		t.Helper()
		for i := 0; i < limit; i++ {
			if phaseIs(want) {
				return
			}
			step()
		}
		t.Fatalf("等待阶段 %s 超时（当前 %s）", want, dragon.Phase)
	}

	// 1. HOLDING_PATTERN：固定种子下沿 24 节点图盘旋 20 tick。
	for i := 0; i < 20; i++ {
		step()
	}
	if !phaseIs(dragonPhaseHoldingPattern) {
		t.Fatalf("初始盘旋 20 tick 后阶段 = %s", dragon.Phase)
	}
	// 2. STRAFE_PLAYER：把目标玩家放到龙附近 15 格并切入突刺，直到火球命中
	// 瞄准角条件后回到 HOLDING_PATTERN。
	instance.entityMu.Lock()
	instance.setDragonPhaseLocked(dragon, dragonPhaseHoldingPattern)
	targetX, targetZ := dragon.X, dragon.Z+15
	player.pose.Store(&playerPose{dim: world.DimensionEnd, x: targetX, y: 70, z: targetZ})
	dragon.TargetPlayer = player
	instance.setDragonPhaseLocked(dragon, dragonPhaseStrafePlayer)
	instance.entityMu.Unlock()
	stepUntil(dragonPhaseHoldingPattern, 600)
	// 3. LANDING_APPROACH → LANDING → 栖息扫描/咆哮/4 次吐息 → TAKEOFF。
	player.pose.Store(&playerPose{dim: world.DimensionEnd, x: 5, y: 70, z: 0})
	instance.entityMu.Lock()
	instance.setDragonPhaseLocked(dragon, dragonPhaseLandingApproach)
	instance.entityMu.Unlock()
	stepUntil(dragonPhaseLanding, 1200)
	stepUntil(dragonPhaseTakeoff, 2400)
	// 4. TAKEOFF → HOLDING_PATTERN：脱离传送门中心 >=10 格。
	stepUntil(dragonPhaseHoldingPattern, 800)
	// 5. 栖息扫描无近身目标但有 150 格内目标 → TAKEOFF+CHARGING_PLAYER。
	instance.entityMu.Lock()
	dragon.X, dragon.Y, dragon.Z = 0.5, 70, 0.5
	dragon.Yaw = 90
	dragon.PhaseTargetValid = false
	instance.setDragonPhaseLocked(dragon, dragonPhaseSittingScanning)
	instance.entityMu.Unlock()
	player.pose.Store(&playerPose{dim: world.DimensionEnd, x: 60, y: 70, z: 0})
	stepUntil(dragonPhaseChargingPlayer, 300)
	stepUntil(dragonPhaseHoldingPattern, 800)

	var b strings.Builder
	for _, sample := range trace.samples {
		hasTgt := 0
		if sample.hasTgt {
			hasTgt = 1
		}
		fmt.Fprintf(&b, "%d|%s|%.4f|%.4f|%.4f|%.3f|%d|%.3f|%.3f|%.3f\n",
			sample.tick, sample.phase, sample.x, sample.y, sample.z, sample.yaw,
			hasTgt, sample.target.X, sample.target.Y, sample.target.Z)
	}
	for _, action := range trace.actions {
		fmt.Fprintf(&b, "A|%d|%s|%.4f|%.4f|%.4f|%s\n",
			action.tick, action.kind, action.x, action.y, action.z, action.phase)
	}
	trace.canonical = b.String()
	sum := sha256.Sum256([]byte(trace.canonical))
	trace.hash = hex.EncodeToString(sum[:])
	return trace
}

func TestDragonFixedSeedPhaseTraceDeterministic(t *testing.T) {
	first := runFixedSeedDragonTrace(t)
	second := runFixedSeedDragonTrace(t)
	if first.hash != second.hash || first.canonical != second.canonical {
		t.Fatalf("固定种子 trace 不一致：%s != %s", first.hash, second.hash)
	}
	// 可审查 golden 文件逐行列出：tick|phase|x|y|z|yaw|hasTarget|tx|ty|tz，
	// 以及 A|tick|action|x|y|z|phase 世界动作。哈希锁定整份序列。
	goldenPath := filepath.Join("testdata", "dragon_phase_trace.golden")
	if os.Getenv("UPDATE_DRAGON_GOLDEN") != "" {
		if err := os.MkdirAll("testdata", 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(goldenPath, []byte(first.canonical), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	golden, err := os.ReadFile(goldenPath)
	if err != nil {
		t.Fatalf("读取 golden %s 失败: %v", goldenPath, err)
	}
	if string(golden) != first.canonical {
		t.Fatalf("固定种子 trace 与 golden 不一致：hash=%s\n%s", first.hash, first.canonical)
	}
	const wantHash = "d0786678064d2afa86668c052b867f6cffd14a1333617168f998fdd4d8695999"
	if first.hash != wantHash {
		t.Fatalf("固定种子 trace 哈希变化：%s，want %s", first.hash, wantHash)
	}
	// 关键阶段切换 tick 直接断言，便于快速定位哪一阶段回归。
	wantTransitions := []struct {
		tick  int
		phase dragonPhase
	}{
		{1, dragonPhaseHoldingPattern},
		{2, dragonPhaseHoldingPattern},
		{3, dragonPhaseHoldingPattern},
		{21, dragonPhaseStrafePlayer},
		{317, dragonPhaseHoldingPattern},
		{318, dragonPhaseLandingApproach},
		{407, dragonPhaseLanding},
		{570, dragonPhaseSittingScanning},
		{595, dragonPhaseSittingAttacking},
		{635, dragonPhaseSittingFlaming},
		{834, dragonPhaseSittingScanning},
		{859, dragonPhaseSittingAttacking},
		{899, dragonPhaseSittingFlaming},
		{1098, dragonPhaseSittingScanning},
		{1123, dragonPhaseSittingAttacking},
		{1163, dragonPhaseSittingFlaming},
		{1362, dragonPhaseSittingScanning},
		{1387, dragonPhaseSittingAttacking},
		{1427, dragonPhaseSittingFlaming},
		{1626, dragonPhaseTakeoff},
		{1648, dragonPhaseHoldingPattern},
		{1649, dragonPhaseSittingScanning},
		{1748, dragonPhaseChargingPlayer},
		{1817, dragonPhaseHoldingPattern},
	}
	if len(first.samples) != len(wantTransitions) {
		t.Fatalf("trace 样本数 = %d, want %d", len(first.samples), len(wantTransitions))
	}
	for i, want := range wantTransitions {
		got := first.samples[i]
		if got.tick != want.tick || got.phase != want.phase {
			t.Fatalf("阶段切换[%d] = %d:%s, want %d:%s",
				i, got.tick, got.phase, want.tick, want.phase)
		}
	}
	if len(first.actions) != 5 {
		t.Fatalf("trace 动作数 = %d, want 5（1 火球 + 4 龙息云）", len(first.actions))
	}
	if first.actions[0].kind != "dragon_fireball" || first.actions[0].tick != 317 {
		t.Fatalf("首个动作 = %+v, want tick317 dragon_fireball", first.actions[0])
	}
	for i := 1; i < len(first.actions); i++ {
		if first.actions[i].kind != "breath_cloud" {
			t.Fatalf("动作[%d] = %+v, want breath_cloud", i, first.actions[i])
		}
	}
}

type discardWriter struct{}

func (*discardWriter) Write(p []byte) (int, error) { return len(p), nil }

// runNaturalDragonTrace 使用固定种子 5 和真实 tickDragon 驱动完整自然龙战
// （不主动 setDragonPhase）：玩家先在中心传送门附近触发 STRAFE_PLAYER 与
// 4 轮 SITTING 吐息，龙 TAKEOFF 后玩家移动到 55 格远处，下一次自然栖息
// 扫描 100 tick 后触发 TAKEOFF→CHARGING_PLAYER→HOLDING_PATTERN。
func runNaturalDragonTrace(t *testing.T) dragonTrace {
	t.Helper()
	const naturalSeed = uint64(5)
	instance := &Server{
		dragonTypeID: 1, endCrystalTypeID: 42,
		arrowsEnabled: true, dragonFireballTypeID: 77,
		arrows: make(map[int32]*arrowEntity),
	}
	instance.rules.mobGriefing.Store(true)
	instance.randState.Store(naturalSeed)
	player := &session{writer: &discardWriter{}, server: instance, health: maxPlayerHealth, food: maxPlayerFood}
	player.joined.Store(true)
	player.pose.Store(&playerPose{dim: world.DimensionEnd, x: 0.5, y: 70, z: 0.5})
	dragon := &dragonEntity{
		ID: 9, UUID: [16]byte{9}, Dim: world.DimensionEnd, X: 60, Y: 73, Z: 0, Health: dragonMaxHealth,
		PerchY: 70, Brain: dragonBrainState{Activity: dragonActivityOrbit, Clockwise: true},
		Phase: dragonPhaseHoldingPattern,
	}
	dragon.ensureDragonNodes(nil)
	instance.dragon = dragon
	instance.dragonCrystals = make([]*endCrystal, dragonCrystalCount)
	for i := range instance.dragonCrystals {
		instance.dragonCrystals[i] = &endCrystal{
			ID: int32(100 + i), Dim: world.DimensionEnd,
			X: dragonCrystalRadius, Y: dragonCrystalHeight, Z: 0,
		}
	}
	players := []*session{player}
	trace := dragonTrace{samples: make([]dragonTraceSample, 0, 128)}
	lastPhase := dragonPhaseNone
	movedAway := false
	for tick := 1; tick <= 3000; tick++ {
		beforeClouds := len(dragon.BreathClouds)
		beforeFireballs := len(dragon.Fireballs)
		instance.tickDragon(players)
		instance.entityMu.Lock()
		if dragon.Phase == dragonPhaseTakeoff && !movedAway {
			movedAway = true
			player.pose.Store(&playerPose{dim: world.DimensionEnd, x: 55, y: 70, z: 0})
		}
		if len(dragon.Fireballs) > beforeFireballs {
			last := dragon.Fireballs[len(dragon.Fireballs)-1]
			trace.actions = append(trace.actions, dragonTraceAction{
				tick: tick, kind: "dragon_fireball",
				x: last.arrow.X, y: last.arrow.Y, z: last.arrow.Z, phase: dragon.Phase,
			})
		}
		if len(dragon.BreathClouds) > beforeClouds {
			for _, cloud := range dragon.BreathClouds[beforeClouds:] {
				trace.actions = append(trace.actions, dragonTraceAction{
					tick: tick, kind: "breath_cloud",
					x: cloud.x, y: cloud.y, z: cloud.z, phase: dragon.Phase,
				})
			}
		}
		if dragon.Phase != lastPhase {
			lastPhase = dragon.Phase
			trace.samples = append(trace.samples, dragonTraceSample{
				tick: tick, phase: dragon.Phase,
				x: dragon.X, y: dragon.Y, z: dragon.Z, yaw: dragon.Yaw,
				target: dragon.PhaseTarget, hasTgt: dragon.PhaseTargetValid,
			})
		}
		instance.entityMu.Unlock()
		if movedAway && lastPhase == dragonPhaseHoldingPattern {
			// 等到 CHARGING_PLAYER 结束回到 HOLDING_PATTERN 后仍有足够样本。
			seenCharging := false
			for _, s := range trace.samples {
				if s.phase == dragonPhaseChargingPlayer {
					seenCharging = true
					break
				}
			}
			if seenCharging {
				break
			}
		}
	}
	var b strings.Builder
	for _, sample := range trace.samples {
		hasTgt := 0
		if sample.hasTgt {
			hasTgt = 1
		}
		fmt.Fprintf(&b, "%d|%s|%.4f|%.4f|%.4f|%.3f|%d|%.3f|%.3f|%.3f\n",
			sample.tick, sample.phase, sample.x, sample.y, sample.z, sample.yaw,
			hasTgt, sample.target.X, sample.target.Y, sample.target.Z)
	}
	for _, action := range trace.actions {
		fmt.Fprintf(&b, "A|%d|%s|%.4f|%.4f|%.4f|%s\n",
			action.tick, action.kind, action.x, action.y, action.z, action.phase)
	}
	trace.canonical = b.String()
	sum := sha256.Sum256([]byte(trace.canonical))
	trace.hash = hex.EncodeToString(sum[:])
	return trace
}

func TestDragonNaturalFightGoldenTrace(t *testing.T) {
	first := runNaturalDragonTrace(t)
	second := runNaturalDragonTrace(t)
	if first.hash != second.hash || first.canonical != second.canonical {
		t.Fatalf("自然龙战 trace 不确定：%s != %s", first.hash, second.hash)
	}
	goldenPath := filepath.Join("testdata", "dragon_natural_trace.golden")
	if os.Getenv("UPDATE_DRAGON_NATURAL_GOLDEN") != "" {
		if err := os.WriteFile(goldenPath, []byte(first.canonical), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	golden, err := os.ReadFile(goldenPath)
	if err != nil {
		t.Fatalf("读取自然龙战 golden 失败: %v", err)
	}
	if string(golden) != first.canonical {
		t.Fatalf("自然龙战 trace 与 golden 不一致：hash=%s\n%s", first.hash, first.canonical)
	}
	// 不主动切阶段：初始 HOLDING 自然触发 STRFE→...→4 轮吐息→TAKEOFF→
	// 第二次自然落地扫描→CHARGING_PLAYER→HOLDING 的完整顺序。
	var phases []string
	last := dragonPhaseNone
	for _, sample := range first.samples {
		if sample.phase == last {
			continue
		}
		last = sample.phase
		phases = append(phases, sample.phase.String())
	}
	wantSubsequence := []string{
		"HOLDING_PATTERN", "STRAFE_PLAYER", "HOLDING_PATTERN",
		"LANDING_APPROACH", "LANDING", "SITTING_SCANNING",
		"SITTING_ATTACKING", "SITTING_FLAMING", "TAKEOFF",
		"HOLDING_PATTERN", "LANDING_APPROACH", "LANDING",
		"SITTING_SCANNING", "CHARGING_PLAYER", "HOLDING_PATTERN",
	}
	idx := 0
	for _, p := range phases {
		if idx < len(wantSubsequence) && p == wantSubsequence[idx] {
			idx++
		}
	}
	if idx != len(wantSubsequence) {
		t.Fatalf("自然阶段顺序不完整 (%d/%d): %v", idx, len(wantSubsequence), phases)
	}
	cloudActions := 0
	for _, a := range first.actions {
		if a.kind == "breath_cloud" {
			cloudActions++
		}
	}
	if cloudActions != 4 {
		t.Fatalf("自然龙战龙息云动作 = %d, want 4", cloudActions)
	}
}
