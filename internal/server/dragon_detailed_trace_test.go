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

// runDetailedNaturalDragonTrace 与自然龙战使用同一固定种子 5，但记录每个
// 关键检查点的完整飞行状态：速度、YawA、HeadYaw、Pitch、头/颈/身体/双翼/
// 三尾段独立坐标、生命与阶段目标，用于锁定多部位/朝向/速度公式的逐 tick
// 行为。检查点包含每 150 tick、阶段切换 tick 及应用世界动作的 tick。
func runDetailedNaturalDragonTrace(t *testing.T) (string, string) {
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
	var b strings.Builder
	lastPhase := dragonPhaseNone
	movedAway := false
	seenCharging := false
	part := func(v dragonVec3) string {
		return fmt.Sprintf("%.4f|%.4f|%.4f", v.X, v.Y, v.Z)
	}
	for tick := 1; tick <= 3000; tick++ {
		beforeClouds := len(dragon.BreathClouds)
		beforeFireballs := len(dragon.Fireballs)
		instance.tickDragon(players)
		instance.entityMu.Lock()
		if dragon.Phase == dragonPhaseTakeoff && !movedAway {
			movedAway = true
			player.pose.Store(&playerPose{dim: world.DimensionEnd, x: 55, y: 70, z: 0})
		}
		if dragon.Phase == dragonPhaseChargingPlayer {
			seenCharging = true
		}
		action := len(dragon.BreathClouds) > beforeClouds || len(dragon.Fireballs) > beforeFireballs
		if tick == 1 || tick%150 == 0 || dragon.Phase != lastPhase || action {
			lastPhase = dragon.Phase
			p := dragon.Parts
			header := fmt.Sprintf("%d|%s|%.4f|%.4f|%.4f|%.4f|%.4f|%.4f|%.4f|%.4f|%.4f|%.4f|%.4f",
				tick, dragon.Phase,
				dragon.X, dragon.Y, dragon.Z, dragon.Yaw, dragon.Pitch,
				dragon.VelocityX, dragon.VelocityY, dragon.VelocityZ,
				dragon.YawA, dragon.HeadYaw, dragon.Health)
			fmt.Fprintf(&b, "%s|%s|%s|%s|%s|%s|%s|%s|%s|%d|%v|%.3f|%.3f|%.3f\n",
				header, part(p.Head), part(p.Neck), part(p.Body), part(p.WingL), part(p.WingR),
				part(p.Tail1), part(p.Tail2), part(p.Tail3),
				len(dragon.BreathClouds), dragon.PhaseTargetValid,
				dragon.PhaseTarget.X, dragon.PhaseTarget.Y, dragon.PhaseTarget.Z)
		}
		instance.entityMu.Unlock()
		if movedAway && seenCharging && dragon.Phase == dragonPhaseHoldingPattern {
			break
		}
	}
	canonical := b.String()
	sum := sha256.Sum256([]byte(canonical))
	return canonical, hex.EncodeToString(sum[:])
}

func TestDragonNaturalFightDetailedGoldenTrace(t *testing.T) {
	first, hash := runDetailedNaturalDragonTrace(t)
	second, hash2 := runDetailedNaturalDragonTrace(t)
	if first != second || hash != hash2 {
		t.Fatalf("详细自然龙战 trace 不确定：%s != %s", hash, hash2)
	}
	goldenPath := filepath.Join("testdata", "dragon_natural_detailed_trace.golden")
	if os.Getenv("UPDATE_DRAGON_DETAILED_GOLDEN") != "" {
		if err := os.WriteFile(goldenPath, []byte(first), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	golden, err := os.ReadFile(goldenPath)
	if err != nil {
		t.Fatalf("读取详细龙战 golden 失败: %v", err)
	}
	if string(golden) != first {
		t.Fatalf("详细龙战 trace 与 golden 不一致：hash=%s\n%s", hash, first)
	}
	const wantHash = "8bfad4b50f3698ea07a527bb146c075075a1333a7ea4c9a9ff973ee500143ddb"
	if wantHash != "" && hash != wantHash {
		t.Fatalf("详细龙战 trace 哈希变化：%s，want %s", hash, wantHash)
	}
	// 逐 tick 检查点至少包含自然阶段切换、4 次吐息云、第二次冲锋与最终盘旋。
	for _, want := range []string{
		"|HOLDING_PATTERN|", "|STRAFE_PLAYER|", "|LANDING_APPROACH|", "|LANDING|",
		"|SITTING_SCANNING|", "|SITTING_ATTACKING|", "|SITTING_FLAMING|",
		"|TAKEOFF|", "|CHARGING_PLAYER|",
	} {
		if !strings.Contains(first, want) {
			t.Fatalf("详细龙战 trace 缺少阶段 %s", want)
		}
	}
}
