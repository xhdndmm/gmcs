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

// 袭击队长（Raider.isCaptain）的最小实现测试：波次生成时标记队长、队长
// 死亡给击杀玩家不祥之兆、非队长/环境死亡不奖励，以及 entities.json
// 往返保留队长标记。

// newRaidCaptainTestPlayer 加入一名真实在线玩家：tickMobs 的击杀玩家查找
// 使用在线玩家快照，未注册的测试会话不会出现在快照中。
func newRaidCaptainTestPlayer(t *testing.T, name string) (*Server, *session) {
	t.Helper()
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, name)
	t.Cleanup(func() { _ = instance.testWorld().Close() })
	return instance, findSession(t, instance, name)
}

// raidCaptainSnapshot 是队长标记的只读快照（在 entityMu 下读取）。
type raidCaptainSnapshot struct {
	kind mobKind
	x, z float64
}

// raidWaveCaptains 返回当前波次袭击者中被标记为队长的生物快照。
func raidWaveCaptains(t *testing.T, instance *Server, raid raidState) []raidCaptainSnapshot {
	t.Helper()
	instance.entityMu.Lock()
	defer instance.entityMu.Unlock()
	var captains []raidCaptainSnapshot
	for id := range raid.MobIDs {
		if m := instance.mobs[id]; m != nil && m.RaidCaptain {
			captains = append(captains, raidCaptainSnapshot{kind: m.Kind, x: m.X, z: m.Z})
		}
	}
	return captains
}

// killMeleeMob 把生物生命设为 1 并通过玩家近战击杀（写入 HurtByName）。
func killMeleeMob(t *testing.T, instance *Server, player *session, m *mob, captain bool) {
	t.Helper()
	instance.entityMu.Lock()
	m.RaidCaptain = captain
	m.Health = 1
	instance.entityMu.Unlock()
	instance.handleAttack(player, m.ID)
	instance.entityMu.Lock()
	dead := m.Dead
	instance.entityMu.Unlock()
	if !dead {
		t.Fatal("pillager did not die from the melee attack")
	}
}

// TestRaidWaveSpawnsCaptain 验证每个袭击波次只把第一名劫掠者标记为队长，
// 没有劫掠者的波次不产生队长。
func TestRaidWaveSpawnsCaptain(t *testing.T) {
	instance := newHopperTestServer(t)
	groundY := hopperTestPad(t, instance, 8, 8, 6)
	x, y, z := 8, groundY+1, 8
	player := trialChamberTestPlayer(t, instance, float64(x)+0.5, float64(y), float64(z)+0.5)
	player.applyEffect(registry.MobEffectBadOmen, 120000, 0, false)
	if !instance.tryStartRaidFromBell(player, world.DimensionOverworld, x, y, z) {
		t.Fatal("raid did not start")
	}

	for wave := 0; wave < len(raidWaves); wave++ {
		raid, ok := raidTestRaid(t, instance)
		if !ok {
			t.Fatalf("wave %d: raid missing", wave)
		}
		captains := raidWaveCaptains(t, instance, raid)
		if len(captains) != 1 {
			t.Fatalf("wave %d: captains = %d, want 1", wave, len(captains))
		}
		if captains[0].kind != mobPillager {
			t.Fatalf("wave %d: captain kind = %v, want pillager",
				wave, mobKinds[captains[0].kind].name)
		}
		index := raidWaveCaptainIndex(raidWaves[wave])
		if index < 0 {
			t.Fatalf("wave %d: composition has no pillager", wave)
		}
		angle := 2 * math.Pi * float64(index) / float64(len(raidWaves[wave]))
		wantX := raid.CenterX + math.Cos(angle)*raidSpawnRadius
		wantZ := raid.CenterZ + math.Sin(angle)*raidSpawnRadius
		if math.Hypot(captains[0].x-wantX, captains[0].z-wantZ) > 0.5 {
			t.Fatalf("wave %d: captain at (%.2f,%.2f), want first pillager spawn (%.2f,%.2f)",
				wave, captains[0].x, captains[0].z, wantX, wantZ)
		}

		killTrialChamberMobs(instance, raid.MobIDs)
		tickRaidOnce(instance, []*session{player})
		if wave < len(raidWaves)-1 {
			advanceRaidDelay(t, instance, player)
		}
	}

	// 没有劫掠者的波次不发明队长。
	if index := raidWaveCaptainIndex([]mobKind{mobVindicator, mobRavager}); index != -1 {
		t.Fatalf("pillager-less wave captain index = %d, want -1", index)
	}
}

// TestRaidCaptainDeathGrantsBadOmen 验证击杀袭击队长后，击杀玩家获得
// 不祥之兆 I（amplifier 0，120000 tick）。
func TestRaidCaptainDeathGrantsBadOmen(t *testing.T) {
	instance, player := newRaidCaptainTestPlayer(t, "CaptainSlayer")
	px, py, pz, _, _ := player.playerPosition()
	clearCorridor(instance, int(math.Floor(px)), int(math.Floor(py))-1, int(math.Floor(pz)), 4, 2)
	captain := instance.addMob(world.DimensionOverworld, mobPillager, px+1.5, py, pz)
	if captain == nil {
		t.Fatal("spawn pillager failed")
	}

	killMeleeMob(t, instance, player, captain, true)
	instance.tick()

	if level := player.effectLevel(registry.MobEffectBadOmen); level != 1 {
		t.Fatalf("bad omen level = %d, want 1", level)
	}
	player.stateMu.Lock()
	effect := player.effects[registry.MobEffectBadOmen]
	player.stateMu.Unlock()
	if !effect.active || effect.amplifier != 0 {
		t.Fatalf("bad omen effect = %+v, want active amplifier 0", effect)
	}
	if effect.duration < raidCaptainBadOmenTicks-20 || effect.duration > raidCaptainBadOmenTicks {
		t.Fatalf("bad omen duration = %d, want %d", effect.duration, raidCaptainBadOmenTicks)
	}

	// 奖励只结算一次：队长标记在结算后清除。
	instance.entityMu.Lock()
	cleared := !captain.RaidCaptain
	instance.entityMu.Unlock()
	if !cleared {
		t.Fatal("captain flag not cleared after the reward")
	}
}

// TestRaidCaptainUnrewardedDeaths 验证非队长击杀与环境死亡都不施加不祥之兆。
func TestRaidCaptainUnrewardedDeaths(t *testing.T) {
	t.Run("non-captain melee", func(t *testing.T) {
		instance, player := newRaidCaptainTestPlayer(t, "NonCaptainSlayer")
		px, py, pz, _, _ := player.playerPosition()
		clearCorridor(instance, int(math.Floor(px)), int(math.Floor(py))-1, int(math.Floor(pz)), 4, 2)
		m := instance.addMob(world.DimensionOverworld, mobPillager, px+1.5, py, pz)
		if m == nil {
			t.Fatal("spawn pillager failed")
		}

		killMeleeMob(t, instance, player, m, false)
		instance.tick()

		if player.hasEffect(registry.MobEffectBadOmen) {
			t.Fatal("non-captain kill granted bad omen")
		}
	})

	t.Run("captain environmental death", func(t *testing.T) {
		instance, player := newRaidCaptainTestPlayer(t, "Environmental")
		px, py, pz, _, _ := player.playerPosition()
		m := instance.addMob(world.DimensionOverworld, mobPillager, px+4, py, pz)
		if m == nil {
			t.Fatal("spawn pillager failed")
		}
		instance.entityMu.Lock()
		m.RaidCaptain = true
		var env mobEnvironment
		damaged := instance.damageMob(m, 100, instance.fireDamageTypeID, &env)
		dead := m.Dead
		instance.entityMu.Unlock()
		if !damaged || !dead {
			t.Fatal("environmental damage did not kill the captain")
		}

		instance.tick()

		if player.hasEffect(registry.MobEffectBadOmen) {
			t.Fatal("environmental death granted bad omen")
		}
	})
}

// TestEntitiesRaidCaptainPersistence 验证 entities.json 往返保留队长标记，
// 且普通生物不会恢复成队长。
func TestEntitiesRaidCaptainPersistence(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	first, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	x, y, z := first.spawnPositionFor(world.DimensionOverworld)
	captain := first.addMob(world.DimensionOverworld, mobPillager, x+1, y, z+1)
	ordinary := first.addMob(world.DimensionOverworld, mobPillager, x+2, y, z+1)
	if captain == nil || ordinary == nil {
		t.Fatal("spawn pillagers failed")
	}
	first.entityMu.Lock()
	captain.RaidCaptain = true
	first.entityMu.Unlock()
	if err := first.saveEntities(); err != nil {
		t.Fatal(err)
	}
	if err := first.testWorld().Close(); err != nil {
		t.Fatal(err)
	}

	second, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer second.testWorld().Close()
	second.entityMu.Lock()
	var restoredCaptain, restoredOrdinary *mob
	for _, restored := range second.mobs {
		switch restored.UUID {
		case captain.UUID:
			restoredCaptain = restored
		case ordinary.UUID:
			restoredOrdinary = restored
		}
	}
	second.entityMu.Unlock()
	if restoredCaptain == nil {
		t.Fatal("captain was not restored from entities.json")
	}
	if !restoredCaptain.RaidCaptain {
		t.Fatal("restored captain lost the RaidCaptain flag")
	}
	if restoredOrdinary == nil {
		t.Fatal("ordinary pillager was not restored from entities.json")
	}
	if restoredOrdinary.RaidCaptain {
		t.Fatal("ordinary pillager restored as a raid captain")
	}
}
