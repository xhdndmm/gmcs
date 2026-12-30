//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"math"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 巡逻队生成测试：玩家附近的掠夺者与唯一队长、和平/doMobSpawning/冷却
// 门槛、不触发袭击，以及队长击杀复用既有不祥之兆结算路径。

// patrolTestActive 返回活动巡逻队数量。
func patrolTestActive(instance *Server) int {
	instance.patrolMu.Lock()
	defer instance.patrolMu.Unlock()
	return len(instance.patrols)
}

// patrolTestMob 是巡逻队成员的只读快照。
type patrolTestMob struct {
	kind    mobKind
	x, z    float64
	captain bool
}

// patrolTestMobs 返回所有活动巡逻队成员的快照（在 entityMu 下读取）。
func patrolTestMobs(t *testing.T, instance *Server) []patrolTestMob {
	t.Helper()
	instance.patrolMu.Lock()
	ids := make(map[int32]struct{})
	for _, patrol := range instance.patrols {
		for id := range patrol.MobIDs {
			ids[id] = struct{}{}
		}
	}
	instance.patrolMu.Unlock()
	instance.entityMu.Lock()
	defer instance.entityMu.Unlock()
	mobs := make([]patrolTestMob, 0, len(ids))
	for id := range ids {
		if m := instance.mobs[id]; m != nil {
			mobs = append(mobs, patrolTestMob{kind: m.Kind, x: m.X, z: m.Z, captain: m.RaidCaptain})
		}
	}
	return mobs
}

// loadPatrolArea 预先加载玩家周围若干区块。生产环境里这些区块由视距流送
// 保证已加载（巡逻队只在已加载区块上取点，不在 Tick 线程同步生成地形）；
// 单元测试的平坦世界默认只加载了出生区块。
func loadPatrolArea(t *testing.T, instance *Server, x, z, radius int) {
	t.Helper()
	gameWorld := instance.testWorld()
	cx, cz := x>>4, z>>4
	for dx := -radius; dx <= radius; dx++ {
		for dz := -radius; dz <= radius; dz++ {
			if _, err := gameWorld.Chunk(cx+dx, cz+dz); err != nil {
				t.Fatalf("load chunk (%d,%d): %v", cx+dx, cz+dz, err)
			}
		}
	}
}

// enablePatrolSpawner 打开测试服务器的自然生成开关：newHopperTestServer 与
// joinServer 默认关闭它，巡逻生成断言需要显式启用。
func enablePatrolSpawner(instance *Server) {
	instance.config.SpawnMonsters = true
}

// TestPatrolSpawnsPillagersNearPlayer 验证巡逻队生成在随机玩家 24–48 格内、
// 成员均为掠夺者且恰好一只队长，并保持冷却。
func TestPatrolSpawnsPillagersNearPlayer(t *testing.T) {
	instance := newHopperTestServer(t)
	groundY := hopperTestPad(t, instance, 8, 8, 6)
	player := trialChamberTestPlayer(t, instance, 8.5, float64(groundY+1), 8.5)
	enablePatrolSpawner(instance)
	loadPatrolArea(t, instance, 8, 8, 4)

	instance.tickPatrols([]*session{player})

	if active := patrolTestActive(instance); active != 1 {
		t.Fatalf("active patrols = %d, want 1", active)
	}
	instance.patrolMu.Lock()
	cooldown := instance.patrolCooldown
	instance.patrolMu.Unlock()
	if cooldown < patrolSpawnMinTicks || cooldown > patrolSpawnMaxTicks {
		t.Fatalf("patrol cooldown = %d, want %d..%d",
			cooldown, patrolSpawnMinTicks, patrolSpawnMaxTicks)
	}
	mobs := patrolTestMobs(t, instance)
	if len(mobs) < patrolMinPillagers || len(mobs) > patrolMaxPillagers {
		t.Fatalf("patrol size = %d, want %d..%d",
			len(mobs), patrolMinPillagers, patrolMaxPillagers)
	}
	captains := 0
	for _, m := range mobs {
		if m.kind != mobPillager {
			t.Fatalf("patrol mob kind = %v, want pillager", mobKinds[m.kind].name)
		}
		if m.captain {
			captains++
		}
		if distance := math.Hypot(m.x-8.5, m.z-8.5); distance < 24 || distance > 48 {
			t.Fatalf("patrol member at distance %.2f, want 24..48", distance)
		}
	}
	if captains != 1 {
		t.Fatalf("patrol captains = %d, want exactly 1", captains)
	}
	instance.raidMu.Lock()
	raids := len(instance.raids)
	instance.raidMu.Unlock()
	if raids != 0 {
		t.Fatal("patrol spawn started a raid")
	}

	// 冷却期内不重复生成。
	instance.tickPatrols([]*session{player})
	if active := patrolTestActive(instance); active != 1 {
		t.Fatalf("active patrols after cooldown tick = %d, want 1", active)
	}
}

// TestPatrolSpawnerGatesAndCooldown 验证和平难度、关闭 doMobSpawning 与
// 未到期的冷却都会阻止巡逻生成。
func TestPatrolSpawnerGatesAndCooldown(t *testing.T) {
	newPlayer := func(t *testing.T, instance *Server) *session {
		t.Helper()
		groundY := hopperTestPad(t, instance, 8, 8, 6)
		return trialChamberTestPlayer(t, instance, 8.5, float64(groundY+1), 8.5)
	}

	t.Run("peaceful", func(t *testing.T) {
		instance := newHopperTestServer(t)
		player := newPlayer(t, instance)
		enablePatrolSpawner(instance)
		instance.setDifficulty(config.DifficultyPeaceful, false)

		instance.tickPatrols([]*session{player})

		if active := patrolTestActive(instance); active != 0 {
			t.Fatalf("peaceful: active patrols = %d, want 0", active)
		}
	})

	t.Run("doMobSpawning off", func(t *testing.T) {
		instance := newHopperTestServer(t)
		player := newPlayer(t, instance)
		enablePatrolSpawner(instance)
		if err := instance.rules.set("minecraft:spawn_mobs", "false"); err != nil {
			t.Fatalf("disable doMobSpawning: %v", err)
		}

		instance.tickPatrols([]*session{player})

		if active := patrolTestActive(instance); active != 0 {
			t.Fatalf("doMobSpawning=false: active patrols = %d, want 0", active)
		}
	})

	t.Run("cooldown", func(t *testing.T) {
		instance := newHopperTestServer(t)
		player := newPlayer(t, instance)
		enablePatrolSpawner(instance)
		loadPatrolArea(t, instance, 8, 8, 4)
		instance.patrolMu.Lock()
		instance.patrolCooldown = 3
		instance.patrolMu.Unlock()

		for i := 0; i < 3; i++ {
			instance.tickPatrols([]*session{player})
		}
		if active := patrolTestActive(instance); active != 0 {
			t.Fatalf("cooldown: active patrols = %d, want 0", active)
		}

		instance.tickPatrols([]*session{player})
		if active := patrolTestActive(instance); active != 1 {
			t.Fatalf("after cooldown: active patrols = %d, want 1", active)
		}
	})
}

// TestPatrolCaptainKillGrantsBadOmen 验证巡逻队长被玩家击杀后沿用既有死亡
// 结算路径获得不祥之兆 I，且不会触发袭击。
func TestPatrolCaptainKillGrantsBadOmen(t *testing.T) {
	instance, player := newRaidCaptainTestPlayer(t, "PatrolSlayer")
	enablePatrolSpawner(instance)
	px, _, pz, _, _ := player.playerPosition()
	loadPatrolArea(t, instance, int(px), int(pz), 4)
	instance.tickPatrols([]*session{player})
	if active := patrolTestActive(instance); active != 1 {
		t.Fatalf("active patrols = %d, want 1", active)
	}

	instance.patrolMu.Lock()
	ids := make([]int32, 0)
	for _, patrol := range instance.patrols {
		for id := range patrol.MobIDs {
			ids = append(ids, id)
		}
	}
	instance.patrolMu.Unlock()
	instance.entityMu.Lock()
	var captain *mob
	for _, id := range ids {
		m := instance.mobs[id]
		if m == nil || m.Dead {
			continue
		}
		if m.RaidCaptain {
			captain = m
			continue
		}
		// 只保留队长，避免其他巡逻成员在同一 tick 干扰击杀。
		m.Dead = true
	}
	instance.entityMu.Unlock()
	if captain == nil {
		t.Fatal("patrol has no captain")
	}

	player.setPlayerPosition(captain.X+0.5, captain.Y, captain.Z, 0, 0)
	killMeleeMob(t, instance, player, captain, true)
	// 完整 tick 只用于推进死亡结算；关闭自然生成避免额外生物干扰断言。
	instance.config.SpawnMonsters = false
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
	instance.raidMu.Lock()
	raids := len(instance.raids)
	instance.raidMu.Unlock()
	if raids != 0 {
		t.Fatal("patrol captain kill started a raid")
	}
}

// TestPatrolDisabledWhenMaxMobsZero 验证 max_mobs=0 的“不生成生物”契约
// 同样约束巡逻队；否则空服务器仍会加载 24–48 格外的新区块并造成 tick 尖峰。
func TestPatrolDisabledWhenMaxMobsZero(t *testing.T) {
	instance := newHopperTestServer(t)
	groundY := hopperTestPad(t, instance, 8, 8, 6)
	player := trialChamberTestPlayer(t, instance, 8.5, float64(groundY+1), 8.5)
	enablePatrolSpawner(instance)
	instance.config.MaxMobs = 0

	instance.tickPatrols([]*session{player})

	if active := patrolTestActive(instance); active != 0 {
		t.Fatalf("max_mobs=0: active patrols = %d, want 0", active)
	}
}

func TestPatrolAvoidsVillageAndVillagerPOIReacquire(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer instance.closeWorlds()
	w := instance.testWorld()
	if _, err := w.Chunk(0, 0); err != nil {
		t.Fatal(err)
	}

	// 1. 村民重寻工作站 POI 并广播 Entity Event 14（happy_villager）。
	var buf bytes.Buffer
	watcher := &session{server: instance, writer: &buf, name: "VillagerWatcher"}
	watcher.joined.Store(true)
	watcher.setPlayerPosition(4.5, 64, 4.5, 0, 0)
	instance.mu.Lock()
	instance.players[[16]byte{9}] = watcher
	instance.mu.Unlock()

	lectern, ok := registry.BlockStateIDs["minecraft:lectern"]
	if !ok {
		t.Fatal("missing lectern state")
	}
	w.SetBlock(6, 64, 4, lectern)
	villager := &mob{
		ID:         88,
		Kind:       mobVillager,
		Dim:        world.DimensionOverworld,
		X:          4.5,
		Y:          64.0,
		Z:          4.5,
		Profession: villagerProfessionUnemployed,
	}
	instance.entityMu.Lock()
	instance.mobs[villager.ID] = villager
	instance.entityMu.Unlock()

	if !instance.reacquireVillagerJobSite(villager, w) {
		t.Fatal("expected villager to reacquire lectern job site")
	}
	if !villager.HasJobSite || villager.Profession != villagerProfessionLibrarian {
		t.Fatalf("villager after reacquire: hasJobSite=%v prof=%d", villager.HasJobSite, villager.Profession)
	}
	wantEvt := protocol.EncodeEntityEvent(villager.ID, protocol.EntityEventVillagerHappy)
	if !bytes.Contains(buf.Bytes(), wantEvt) {
		t.Fatal("expected EntityEventVillagerHappy broadcast on job site acquisition")
	}

	// 2. 巡逻队与流浪商人规避 32 格内已认领 POI 的村庄。
	if !instance.patrolAreaBlocked(world.DimensionOverworld, 10.0, 10.0) {
		t.Fatal("expected patrolAreaBlocked=true within 32 blocks of village POI")
	}
	if instance.patrolAreaBlocked(world.DimensionOverworld, 100.0, 100.0) {
		t.Fatal("expected patrolAreaBlocked=false far from village POI")
	}
}
