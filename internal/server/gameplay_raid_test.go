//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 最小袭击系统测试：不祥之兆触发、波次推进、清空胜利、离场失败与重复触发
// 抑制。

// raidTestRaid 返回当前唯一一场袭击的快照（测试专用）。
func raidTestRaid(t *testing.T, instance *Server) (raidState, bool) {
	t.Helper()
	instance.raidMu.Lock()
	defer instance.raidMu.Unlock()
	for _, raid := range instance.raids {
		snapshot := *raid
		snapshot.MobIDs = make(map[int32]struct{}, len(raid.MobIDs))
		for id := range raid.MobIDs {
			snapshot.MobIDs[id] = struct{}{}
		}
		return snapshot, true
	}
	return raidState{}, false
}

// tickRaidOnce 用给定玩家推进一 tick 袭击逻辑。
func tickRaidOnce(instance *Server, players []*session) {
	instance.tickRaids(players)
}

// advanceRaidDelay 推进一波间隔并触发下一波生成。
func advanceRaidDelay(t *testing.T, instance *Server, player *session) {
	t.Helper()
	for i := 0; i < raidWaveDelayTicks+1; i++ {
		tickRaidOnce(instance, []*session{player})
	}
}

// TestRaidTriggersFromBellAndClearsWaves 验证带不祥之兆敲钟触发袭击、3 波
// 清空后胜利。
func TestRaidTriggersFromBellAndClearsWaves(t *testing.T) {
	instance := newHopperTestServer(t)
	groundY := hopperTestPad(t, instance, 8, 8, 6)
	x, y, z := 8, groundY+1, 8
	player := trialChamberTestPlayer(t, instance, float64(x)+0.5, float64(y), float64(z)+0.5)
	player.uuid = [16]byte{0xEE}
	instance.mu.Lock()
	if instance.players == nil {
		instance.players = make(map[[16]byte]*session)
	}
	instance.players[player.uuid] = player
	instance.publishPlayersSnapshotLocked()
	instance.mu.Unlock()
	player.applyEffect(registry.MobEffectBadOmen, 120000, 1, false)

	if !instance.tryStartRaidFromBell(player, world.DimensionOverworld, x, y, z) {
		t.Fatal("带不祥之兆敲钟未触发袭击")
	}
	if player.hasEffect(registry.MobEffectBadOmen) {
		t.Fatal("触发袭击后未移除不祥之兆")
	}
	raid, ok := raidTestRaid(t, instance)
	if !ok || raid.Wave != 0 || len(raid.MobIDs) != len(raidWaves[0]) {
		t.Fatalf("第一波状态错误：%+v", raid)
	}
	// 同区域重复触发被拒绝。
	other := trialChamberTestPlayer(t, instance, float64(x)+0.5, float64(y), float64(z)+0.5)
	other.applyEffect(registry.MobEffectBadOmen, 120000, 0, false)
	if instance.tryStartRaidFromBell(other, world.DimensionOverworld, x, y, z) {
		t.Fatal("同区域重复触发了袭击")
	}

	// 第 1 波清空 → 延迟 → 第 2 波。
	killTrialChamberMobs(instance, raid.MobIDs)
	tickRaidOnce(instance, []*session{player})
	raid, ok = raidTestRaid(t, instance)
	if !ok || raid.Wave != 1 || raid.Delay != raidWaveDelayTicks {
		t.Fatalf("第一波清空后状态错误：%+v", raid)
	}
	advanceRaidDelay(t, instance, player)
	raid, ok = raidTestRaid(t, instance)
	if !ok || raid.Wave != 1 || len(raid.MobIDs) != len(raidWaves[1]) {
		t.Fatalf("第二波未生成：%+v", raid)
	}

	// 第 2 波清空 → 第 3 波。
	killTrialChamberMobs(instance, raid.MobIDs)
	tickRaidOnce(instance, []*session{player})
	advanceRaidDelay(t, instance, player)
	raid, ok = raidTestRaid(t, instance)
	if !ok || raid.Wave != 2 || len(raid.MobIDs) != len(raidWaves[2]) {
		t.Fatalf("第三波未生成：%+v", raid)
	}

	// 最后一波清空 → 胜利，袭击从表中移除。
	killTrialChamberMobs(instance, raid.MobIDs)
	tickRaidOnce(instance, []*session{player})
	if _, ok := raidTestRaid(t, instance); ok {
		t.Fatal("最后一波清空后袭击未结束")
	}
	if got := player.statValue(protocol.StatTypeCustom, protocol.CustomStatRaidTrigger); got != 1 {
		t.Fatalf("raid_trigger = %d, want 1", got)
	}
	if got := player.statValue(protocol.StatTypeCustom, protocol.CustomStatRaidWin); got != 1 {
		t.Fatalf("raid_win = %d, want 1", got)
	}
}

// TestRaidFailsWhenPlayersLeave 验证现场无存活玩家超过宽限期后袭击失败并移除
// 剩余袭击者。
func TestRaidFailsWhenPlayersLeave(t *testing.T) {
	instance := newHopperTestServer(t)
	groundY := hopperTestPad(t, instance, 8, 8, 6)
	x, y, z := 8, groundY+1, 8
	player := trialChamberTestPlayer(t, instance, float64(x)+0.5, float64(y), float64(z)+0.5)
	player.applyEffect(registry.MobEffectBadOmen, 120000, 0, false)
	if !instance.tryStartRaidFromBell(player, world.DimensionOverworld, x, y, z) {
		t.Fatal("未触发袭击")
	}
	raid, _ := raidTestRaid(t, instance)
	for i := 0; i < raidFailTicks; i++ {
		tickRaidOnce(instance, nil)
	}
	if _, ok := raidTestRaid(t, instance); ok {
		t.Fatal("无玩家超过宽限期后袭击未失败")
	}
	instance.entityMu.Lock()
	remaining := 0
	for id := range raid.MobIDs {
		if m := instance.mobs[id]; m != nil && !m.Dead {
			remaining++
		}
	}
	instance.entityMu.Unlock()
	if remaining != 0 {
		t.Fatalf("袭击失败后仍有 %d 名存活的袭击者", remaining)
	}
}

// TestRaidRequiresBadOmen 验证没有不祥之兆时敲钟不触发袭击。
func TestRaidRequiresBadOmen(t *testing.T) {
	instance := newHopperTestServer(t)
	groundY := hopperTestPad(t, instance, 8, 8, 6)
	x, y, z := 8, groundY+1, 8
	player := trialChamberTestPlayer(t, instance, float64(x)+0.5, float64(y), float64(z)+0.5)
	if instance.tryStartRaidFromBell(player, world.DimensionOverworld, x, y, z) {
		t.Fatal("没有不祥之兆却触发了袭击")
	}
	if _, ok := raidTestRaid(t, instance); ok {
		t.Fatal("没有不祥之兆却创建了袭击状态")
	}
}

// TestRaidBossBarTracksRaidLifecycle 验证袭击拥有 Boss 血条，并在胜利后移除。
func TestRaidBossBarTracksRaidLifecycle(t *testing.T) {
	instance := newHopperTestServer(t)
	groundY := hopperTestPad(t, instance, 8, 8, 6)
	x, y, z := 8, groundY+1, 8
	player := trialChamberTestPlayer(t, instance, float64(x)+0.5, float64(y), float64(z)+0.5)
	player.applyEffect(registry.MobEffectBadOmen, 120000, 0, false)
	if !instance.tryStartRaidFromBell(player, world.DimensionOverworld, x, y, z) {
		t.Fatal("未触发袭击")
	}
	findRaidBar := func() bool {
		for _, bar := range instance.bossBarSnapshot() {
			if bar.titleKey == "event.minecraft.raid" {
				return true
			}
		}
		return false
	}
	if !findRaidBar() {
		t.Fatal("袭击没有 Boss 血条")
	}
	// 清空全部波次后血条消失。
	for wave := 0; wave < len(raidWaves); wave++ {
		raid, ok := raidTestRaid(t, instance)
		if !ok {
			break
		}
		killTrialChamberMobs(instance, raid.MobIDs)
		tickRaidOnce(instance, []*session{player})
		if wave < len(raidWaves)-1 {
			advanceRaidDelay(t, instance, player)
		}
	}
	if findRaidBar() {
		t.Fatal("袭击结束后 Boss 血条仍存在")
	}
}
