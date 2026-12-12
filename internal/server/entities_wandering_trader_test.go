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

// 流浪商人生成/消失生命周期测试（实现与近似说明见 wandering_trader.go）：
//   - 冷却到期后在随机玩家 24–48 格内生成一只商人；
//   - 已有活跃商人时不会重复生成；
//   - 寿命到期/远离玩家后移除，并关闭已打开的交易窗口；
//   - 和平难度与 mobsEnabled=false 时不生成；
//   - 生成器生成的商人仍能打开既有的流浪商人交易表。

// newWanderingTraderTestServer 启动测试服务端并让一名玩家完成登录。
func newWanderingTraderTestServer(t *testing.T, name string) (*Server, *session) {
	t.Helper()
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, name)
	player := findSession(t, instance, name)
	processBarrier(t, conn)
	return instance, player
}

// forceWanderingTraderSpawn 从初始冷却开始推进生成器，直到商人生成；
// 返回生成的实体 ID。世界生成偶尔给出不可站立列，因此允许有限次重试。
func forceWanderingTraderSpawn(t *testing.T, instance *Server, players []*session) int32 {
	t.Helper()
	instance.wanderingTrader.started = false
	instance.worldAge.Store(0)
	instance.tickWanderingTrader(players)
	if id := instance.wanderingTrader.activeID; id != 0 {
		t.Fatalf("wandering trader spawned before cooldown: id=%d", id)
	}
	at := instance.wanderingTrader.nextSpawnTick
	for attempt := 0; attempt < 16; attempt++ {
		instance.worldAge.Store(at)
		instance.wanderingTrader.nextSpawnTick = at
		instance.tickWanderingTrader(players)
		if id := instance.wanderingTrader.activeID; id != 0 {
			return id
		}
		at += wanderingTraderSpawnRetryTicks
	}
	t.Fatal("wandering trader did not spawn")
	return 0
}

// wanderingTraderTestMob 返回测试商人的实体；不存在时终止测试。
func wanderingTraderTestMob(t *testing.T, instance *Server, id int32) *mob {
	t.Helper()
	instance.entityMu.Lock()
	defer instance.entityMu.Unlock()
	m := instance.mobs[id]
	if m == nil || m.Dead || m.Kind != mobWanderingTrader {
		t.Fatalf("wandering trader %d missing", id)
	}
	return m
}

// moveWanderingTraderNearPlayer 把商人放到玩家身旁，满足交易窗口的 6 格
// 距离校验。
func moveWanderingTraderNearPlayer(t *testing.T, instance *Server, player *session, id int32) {
	t.Helper()
	m := wanderingTraderTestMob(t, instance, id)
	px, py, pz, _, _ := player.playerPosition()
	instance.entityMu.Lock()
	m.X, m.Y, m.Z = px+2, py, pz
	instance.entityMu.Unlock()
}

func TestWanderingTraderSpawnsAfterCooldownNearPlayer(t *testing.T) {
	instance, player := newWanderingTraderTestServer(t, "TraderSpawn")
	players := []*session{player}
	instance.wanderingTrader.started = false
	instance.worldAge.Store(0)
	instance.tickWanderingTrader(players)
	if id := instance.wanderingTrader.activeID; id != 0 {
		t.Fatalf("wandering trader spawned on the scheduling tick: id=%d", id)
	}
	if cooldown := instance.wanderingTrader.nextSpawnTick; cooldown < wanderingTraderSpawnCooldownTicks {
		t.Fatalf("first spawn tick = %d, want at least %d", cooldown, wanderingTraderSpawnCooldownTicks)
	}

	id := forceWanderingTraderSpawn(t, instance, players)
	m := wanderingTraderTestMob(t, instance, id)
	px, _, pz, _, _ := player.playerPosition()
	distance := math.Hypot(m.X-px, m.Z-pz)
	minDistance := wanderingTraderSpawnMinDistance
	maxDistance := wanderingTraderSpawnMinDistance + wanderingTraderSpawnDistanceRange
	if distance < minDistance || distance > maxDistance {
		t.Fatalf("wandering trader distance = %.2f, want %.0f..%.0f", distance, minDistance, maxDistance)
	}
	if instance.wanderingTrader.activeSince != instance.worldAge.Load() {
		t.Fatalf("activeSince = %d, worldAge = %d", instance.wanderingTrader.activeSince, instance.worldAge.Load())
	}
}

func TestWanderingTraderNoDuplicateWhileActive(t *testing.T) {
	instance, player := newWanderingTraderTestServer(t, "TraderDuplicate")
	players := []*session{player}
	id := forceWanderingTraderSpawn(t, instance, players)

	instance.worldAge.Store(instance.wanderingTrader.activeSince + 100)
	instance.wanderingTrader.nextSpawnTick = instance.worldAge.Load()
	instance.tickWanderingTrader(players)
	if got := instance.wanderingTrader.activeID; got != id {
		t.Fatalf("active wandering trader = %d, want %d", got, id)
	}
	count := 0
	instance.entityMu.Lock()
	for _, m := range instance.mobs {
		if m.Kind == mobWanderingTrader && !m.Dead {
			count++
		}
	}
	instance.entityMu.Unlock()
	if count != 1 {
		t.Fatalf("active wandering traders = %d, want 1", count)
	}
}

func TestWanderingTraderDespawnAfterLifetimeClosesWindow(t *testing.T) {
	instance, player := newWanderingTraderTestServer(t, "TraderLifetime")
	players := []*session{player}
	id := forceWanderingTraderSpawn(t, instance, players)
	moveWanderingTraderNearPlayer(t, instance, player, id)
	if !instance.tryOpenMerchant(player, id) {
		t.Fatal("wandering trader window did not open")
	}
	if container := player.connContainer(); container == nil || container.merchant == nil {
		t.Fatal("wandering trader container missing")
	}

	instance.worldAge.Store(instance.wanderingTrader.activeSince + wanderingTraderLifetimeTicks)
	instance.tickWanderingTrader(players)
	if container := player.connContainer(); container != nil {
		t.Fatal("merchant window remained open after wandering trader despawn")
	}
	instance.entityMu.Lock()
	_, exists := instance.mobs[id]
	instance.entityMu.Unlock()
	if exists {
		t.Fatal("wandering trader remained after lifetime expiry")
	}
	if instance.wanderingTrader.activeID != 0 {
		t.Fatalf("activeID = %d after despawn, want 0", instance.wanderingTrader.activeID)
	}
}

func TestWanderingTraderDespawnsFarFromPlayers(t *testing.T) {
	instance, player := newWanderingTraderTestServer(t, "TraderFar")
	players := []*session{player}
	id := forceWanderingTraderSpawn(t, instance, players)
	m := wanderingTraderTestMob(t, instance, id)
	instance.entityMu.Lock()
	m.X += wanderingTraderDespawnRange + 50
	instance.entityMu.Unlock()

	instance.worldAge.Store(instance.wanderingTrader.activeSince + 100)
	instance.tickWanderingTrader(players)
	instance.entityMu.Lock()
	_, exists := instance.mobs[id]
	instance.entityMu.Unlock()
	if exists {
		t.Fatal("wandering trader remained beyond the despawn range")
	}
}

func TestWanderingTraderSpawnGates(t *testing.T) {
	spawnReady := func(t *testing.T, instance *Server, player *session) {
		t.Helper()
		instance.wanderingTrader.started = true
		instance.wanderingTrader.activeID = 0
		instance.wanderingTrader.nextSpawnTick = 0
		instance.worldAge.Store(1)
		instance.tickWanderingTrader([]*session{player})
	}

	t.Run("peaceful", func(t *testing.T) {
		instance, player := newWanderingTraderTestServer(t, "TraderPeaceful")
		instance.setDifficulty(config.DifficultyPeaceful, false)
		spawnReady(t, instance, player)
		if id := instance.wanderingTrader.activeID; id != 0 {
			t.Fatalf("wandering trader spawned in peaceful difficulty: id=%d", id)
		}
	})

	t.Run("mobs disabled", func(t *testing.T) {
		instance, player := newWanderingTraderTestServer(t, "TraderMobsOff")
		instance.mobsEnabled = false
		spawnReady(t, instance, player)
		if id := instance.wanderingTrader.activeID; id != 0 {
			t.Fatalf("wandering trader spawned with mobs disabled: id=%d", id)
		}
	})

	t.Run("trader already nearby", func(t *testing.T) {
		instance, player := newWanderingTraderTestServer(t, "TraderNearby")
		px, py, pz, _, _ := player.playerPosition()
		existing := instance.addMob(world.DimensionOverworld, mobWanderingTrader, px+8, py, pz)
		if existing == nil {
			t.Fatal("failed to place nearby wandering trader")
		}
		spawnReady(t, instance, player)
		if id := instance.wanderingTrader.activeID; id != 0 {
			t.Fatalf("wandering trader spawned while another trader was nearby: id=%d", id)
		}
	})
}

func TestWanderingTraderSpawnedOffersOpenTradeWindow(t *testing.T) {
	instance, player := newWanderingTraderTestServer(t, "TraderTrades")
	players := []*session{player}
	id := forceWanderingTraderSpawn(t, instance, players)
	moveWanderingTraderNearPlayer(t, instance, player, id)
	if !instance.tryOpenMerchant(player, id) {
		t.Fatal("wandering trader trade window did not open")
	}
	container := player.connContainer()
	if container == nil || container.merchant == nil {
		t.Fatal("wandering trader merchant state missing")
	}
	if container.merchant.title != "Wandering Trader" {
		t.Fatalf("merchant title = %q, want %q", container.merchant.title, "Wandering Trader")
	}
	offers := container.merchant.offers
	if len(offers) != 9 {
		t.Fatalf("wandering trader offers = %d, want 9", len(offers))
	}
	for i, offer := range offers {
		if offer.Buy.IsEmpty() || offer.Sell.IsEmpty() {
			t.Fatalf("offer %d has an empty buy/sell stack: %+v", i, offer)
		}
	}
}
