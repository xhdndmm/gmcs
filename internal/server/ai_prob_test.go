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

// aiProbTestServer 启动一台测试服务器并返回玩家出生点附近的直接环境。
// 默认关闭自然刷怪；需要测试僵尸增援的用例会单独打开 SpawnMonsters。
func aiProbTestServer(t *testing.T, name string, spawnMonsters bool) (*Server, *session, float64, float64, float64) {
	t.Helper()
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = spawnMonsters
	// 增援落点在 7–40 格，MaxMobs 需要给测试预留空间。
	cfg.MaxMobs = 64
	instance, _ := joinServer(t, cfg, name)
	player := activeSession(t, instance, name)
	px, py, pz, _, _ := player.playerPosition()
	// 出生点周围整平一小段通道，避免地形/视线影响近战命中与门测试。
	clearCorridor(instance, int(math.Floor(px)), int(math.Floor(py))-1, int(math.Floor(pz)), 3, 10)
	return instance, player, px, py, pz
}

// aiProbPlaceDoor 在 (x,y,z) 放置双层木门/铁门，并清出上下的空气空间。
func aiProbPlaceDoor(t *testing.T, w *world.World, x, y, z int, iron bool) {
	t.Helper()
	material := "minecraft:oak_door"
	if iron {
		material = "minecraft:iron_door"
	}
	w.SetBlock(x, y-1, z, world.StoneBlock)
	w.SetBlock(x, y, z, registry.PlacementDoors[material][0][0][0])
	w.SetBlock(x, y+1, z, registry.PlacementDoors[material][1][0][0])
}

// TestAIProbZombieReinforcementOnlyOnHard 验证 Zombie.hurtServer 的增援只在
// 困难难度触发：同样的 source/caller 概率在 normal 返回空请求，在 hard
// 返回一只待生成的增援，并由锁外生成函数落地。
func TestAIProbZombieReinforcementOnlyOnHard(t *testing.T) {
	instance, player, px, py, pz := aiProbTestServer(t, "AIProbReinforce", true)
	zombie := instance.addMob(world.DimensionOverworld, mobZombie, px+1.5, py, pz)
	if zombie == nil {
		t.Fatal("生成僵尸失败")
	}
	instance.entityMu.Lock()
	zombie.ReinforcementChance = 1
	zombie.ReinforcementCalls = 0
	instance.entityMu.Unlock()

	instance.difficulty.Store(uint32(config.DifficultyNormal))
	instance.entityMu.Lock()
	pending := instance.alertZombieGroupWithReinforcementLocked(zombie, player.name)
	callsAfterNormal := zombie.ReinforcementCalls
	instance.entityMu.Unlock()
	if len(pending) != 0 {
		t.Fatalf("normal 难度返回了 %d 个增援请求，want 0", len(pending))
	}
	if callsAfterNormal != 0 {
		t.Fatalf("normal 难度消耗了增援次数 = %d，want 0", callsAfterNormal)
	}

	instance.difficulty.Store(uint32(config.DifficultyHard))
	instance.entityMu.Lock()
	before := len(instance.mobs)
	pending = instance.alertZombieGroupWithReinforcementLocked(zombie, player.name)
	instance.entityMu.Unlock()
	if len(pending) != 1 {
		t.Fatalf("hard 难度增援请求 = %d，want 1", len(pending))
	}
	if pending[0].chance < 0 || pending[0].chance > 0.05 {
		t.Fatalf("增援僵尸概率 = %v，want 0–0.05", pending[0].chance)
	}
	if pending[0].attacker != player.name {
		t.Fatalf("增援目标 = %q，want %q", pending[0].attacker, player.name)
	}

	instance.spawnZombieReinforcements(pending)
	instance.entityMu.Lock()
	after := len(instance.mobs)
	instance.entityMu.Unlock()
	if after <= before {
		t.Fatalf("hard 难度没有生成增援僵尸：%d -> %d", before, after)
	}
}

// TestAIProbZombieHitOnNormalDoesNotSpawn 验证 handleAttack 的近战路径在
// normal 难度不会生成增援（与 TestZombieReinforcementSpawnsNearbyZombie
// 的 hard 路径形成对照）。
func TestAIProbZombieHitOnNormalDoesNotSpawn(t *testing.T) {
	instance, player, px, py, pz := aiProbTestServer(t, "AIProbHitNormal", true)
	zombie := instance.addMob(world.DimensionOverworld, mobZombie, px+2, py, pz)
	if zombie == nil {
		t.Fatal("生成僵尸失败")
	}
	instance.difficulty.Store(uint32(config.DifficultyNormal))
	instance.entityMu.Lock()
	zombie.Health = 200
	zombie.ReinforcementChance = 1
	instance.entityMu.Unlock()
	before := countMobsOfKind(instance, mobZombie)
	instance.handleAttack(player, zombie.ID)
	instance.entityMu.Lock()
	health := zombie.Health
	instance.entityMu.Unlock()
	if health >= 200 {
		t.Fatalf("近战未命中僵尸：生命 %v", health)
	}
	if after := countMobsOfKind(instance, mobZombie); after != before {
		t.Fatalf("normal 难度近战命中生成了增援：%d -> %d", before, after)
	}
}

// TestAIProbZombieReinforcementCallLimit 验证单只僵尸的呼叫次数上限：达到
// gmcs 的保护上限后，即使属性概率为 1 也不再返回增援请求。
func TestAIProbZombieReinforcementCallLimit(t *testing.T) {
	instance, player, px, py, pz := aiProbTestServer(t, "AIProbLimit", true)
	zombie := instance.addMob(world.DimensionOverworld, mobZombie, px+1.5, py, pz)
	if zombie == nil {
		t.Fatal("生成僵尸失败")
	}
	instance.difficulty.Store(uint32(config.DifficultyHard))
	instance.entityMu.Lock()
	zombie.ReinforcementChance = 1
	zombie.ReinforcementCalls = zombieReinforcementMaxCallsPerSource
	pending := instance.alertZombieGroupWithReinforcementLocked(zombie, player.name)
	instance.entityMu.Unlock()
	if len(pending) != 0 {
		t.Fatalf("达到呼叫上限后仍返回 %d 个增援请求", len(pending))
	}
}

// TestAIProbZombieReinforcementNearbyCap 验证附近同类数量达到保护上限后
// 不再生成增援，避免概率链无限扩张。
func TestAIProbZombieReinforcementNearbyCap(t *testing.T) {
	instance, player, px, py, pz := aiProbTestServer(t, "AIProbNearCap", true)
	zombie := instance.addMob(world.DimensionOverworld, mobZombie, px+1.5, py, pz)
	if zombie == nil {
		t.Fatal("生成僵尸失败")
	}
	for i := 1; i < zombieReinforcementMaxNearby; i++ {
		if instance.addMob(world.DimensionOverworld, mobZombie, px+3, py, pz+float64(i)) == nil {
			t.Fatal("生成附近僵尸失败")
		}
	}
	instance.difficulty.Store(uint32(config.DifficultyHard))
	instance.entityMu.Lock()
	zombie.ReinforcementChance = 1
	zombie.ReinforcementCalls = 0
	pending := instance.alertZombieGroupWithReinforcementLocked(zombie, player.name)
	instance.entityMu.Unlock()
	if len(pending) != 0 {
		t.Fatalf("附近同类达到上限后仍返回 %d 个增援请求", len(pending))
	}
}

// TestAIProbZombieBreaksWoodDoorOnHard 验证困难难度下 Zombie BreakDoorGoal
// 在 240 tick 后完成，并移除木门上下两半。
func TestAIProbZombieBreaksWoodDoorOnHard(t *testing.T) {
	instance, _, px, py, pz := aiProbTestServer(t, "AIProbDoorHard", false)
	w := instance.testWorld()
	x, y, z := int(px)+3, int(py), int(pz)
	aiProbPlaceDoor(t, w, x, y, z, false)
	// 僵尸在门西侧，目标（玩家方向）在门东侧，门夹在两者之间。
	zombie := &mob{
		ID: 9001, Kind: mobZombie, Dim: world.DimensionOverworld,
		X: float64(x) - 0.5, Y: float64(y), Z: float64(z) + 0.5,
	}
	instance.difficulty.Store(uint32(config.DifficultyHard))

	var broken *pendingZombieDoorBreak
	for tick := 0; tick < zombieDoorBreakTicks; tick++ {
		instance.entityMu.Lock()
		_, completed := instance.zombieDoorBreakStepLocked(w, zombie, float64(x)+2.5, float64(z)+0.5)
		instance.entityMu.Unlock()
		if completed != nil {
			broken = completed
			break
		}
	}
	if broken == nil {
		t.Fatalf("%d tick 后仍未完成破门：ticks=%d", zombieDoorBreakTicks, zombie.BreakDoorTicks)
	}
	instance.applyZombieDoorBreak(*broken)
	if lower := w.BlockAt(x, y, z); lower != world.AirBlock {
		t.Fatalf("破门后下半门 = %d，want air", lower)
	}
	if upper := w.BlockAt(x, y+1, z); upper != world.AirBlock {
		t.Fatalf("破门后上半门 = %d，want air", upper)
	}
}

// TestAIProbZombieDoesNotBreakDoorOnNormalOrPeaceful 验证普通/和平难度不推进
// 也不移除木门。
func TestAIProbZombieDoesNotBreakDoorOnNormalOrPeaceful(t *testing.T) {
	for _, tc := range []struct {
		name       string
		difficulty config.Difficulty
	}{
		{name: "normal", difficulty: config.DifficultyNormal},
		{name: "peaceful", difficulty: config.DifficultyPeaceful},
	} {
		t.Run(tc.name, func(t *testing.T) {
			instance, _, px, py, pz := aiProbTestServer(t, map[config.Difficulty]string{config.DifficultyNormal: "AIProbDoorNormal", config.DifficultyPeaceful: "AIProbDoorPeace"}[tc.difficulty], false)
			w := instance.testWorld()
			x, y, z := int(px)+3, int(py), int(pz)
			aiProbPlaceDoor(t, w, x, y, z, false)
			closed := w.BlockAt(x, y, z)
			zombie := &mob{
				ID: 9002, Kind: mobZombie, Dim: world.DimensionOverworld,
				X: float64(x) - 0.5, Y: float64(y), Z: float64(z) + 0.5,
			}
			instance.difficulty.Store(uint32(tc.difficulty))

			for tick := 0; tick < zombieDoorBreakTicks+20; tick++ {
				instance.entityMu.Lock()
				_, completed := instance.zombieDoorBreakStepLocked(w, zombie, float64(x)+2.5, float64(z)+0.5)
				instance.entityMu.Unlock()
				if completed != nil {
					t.Fatalf("%s 难度不应完成破门", tc.name)
				}
			}
			if zombie.BreakDoorTicks != 0 {
				t.Fatalf("%s 难度累计了 %d 个破门 tick，want 0", tc.name, zombie.BreakDoorTicks)
			}
			if current := w.BlockAt(x, y, z); current != closed {
				t.Fatalf("%s 难度下门被改变：%d -> %d", tc.name, closed, current)
			}
		})
	}
}

// TestAIProbZombieDoesNotBreakIronDoor 验证困难难度也不会破坏铁门
// （原版 BreakDoorGoal 的 door predicate 只接受木门）。
func TestAIProbZombieDoesNotBreakIronDoor(t *testing.T) {
	instance, _, px, py, pz := aiProbTestServer(t, "AIProbDoorIron", false)
	w := instance.testWorld()
	x, y, z := int(px)+3, int(py), int(pz)
	aiProbPlaceDoor(t, w, x, y, z, true)
	iron := w.BlockAt(x, y, z)
	zombie := &mob{
		ID: 9003, Kind: mobZombie, Dim: world.DimensionOverworld,
		X: float64(x) - 0.5, Y: float64(y), Z: float64(z) + 0.5,
	}
	instance.difficulty.Store(uint32(config.DifficultyHard))

	for tick := 0; tick < zombieDoorBreakTicks+20; tick++ {
		instance.entityMu.Lock()
		_, completed := instance.zombieDoorBreakStepLocked(w, zombie, float64(x)+2.5, float64(z)+0.5)
		instance.entityMu.Unlock()
		if completed != nil {
			t.Fatal("铁门不应被僵尸破坏")
		}
	}
	if zombie.BreakDoorTicks != 0 {
		t.Fatalf("铁门被累计了 %d 个破门 tick，want 0", zombie.BreakDoorTicks)
	}
	if current := w.BlockAt(x, y, z); current != iron {
		t.Fatalf("铁门被改变：%d -> %d", iron, current)
	}
}
