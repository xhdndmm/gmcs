//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// TestVillagerGossipOnlineUUIDAndOfflineRename 验证 gossip 目标归属：
//   - 在线模式以 UUID 为键，改名重连仍命中同一份声望；
//   - 离线模式 UUID 由用户名派生，同名重连保留声望，改名后属于不同 UUID；
//   - UUID 全零的退化会话按名称 n:<name> 归属。
func TestVillagerGossipOnlineUUIDAndOfflineRename(t *testing.T) {
	instance := &Server{}
	villager := &mob{Kind: mobVillager}

	onlineUUID := [16]byte{0x11, 0x22, 0x33, 0x44, 0x55, 0x66, 0x77, 0x88,
		0x99, 0xaa, 0xbb, 0xcc, 0xdd, 0xee, 0xff, 0x01}
	alice := &session{name: "Alice", uuid: onlineUUID}
	instance.entityMu.Lock()
	instance.recordVillagerCureGossipLocked(villager, playerGossipKey(alice), alice.name)
	instance.entityMu.Unlock()
	onlineKey := playerGossipKey(alice)
	if !strings.HasPrefix(onlineKey, "u:") {
		t.Fatalf("在线玩家 gossip key = %q, want u:<uuid>", onlineKey)
	}
	aliceRenamed := &session{name: "AliceRenamed", uuid: onlineUUID}
	if got := playerGossipKey(aliceRenamed); got != onlineKey {
		t.Fatalf("在线改名后 key = %q, want %q（必须继续按 UUID 归属）", got, onlineKey)
	}
	if got := villager.Gossips.reputation(playerGossipKey(aliceRenamed)); got != 125 {
		t.Fatalf("在线改名重连后声望 = %d, want 125", got)
	}

	offlineBob := &session{name: "Bob", uuid: protocol.OfflineUUID("Bob")}
	offlineKey := playerGossipKey(offlineBob)
	instance.entityMu.Lock()
	instance.recordVillagerCureGossipLocked(villager, offlineKey, offlineBob.name)
	instance.entityMu.Unlock()
	if !strings.HasPrefix(offlineKey, "u:") {
		t.Fatalf("离线玩家 gossip key = %q, want u:<offline uuid>", offlineKey)
	}
	offlineBobReconnect := &session{name: "Bob", uuid: protocol.OfflineUUID("Bob")}
	if got := villager.Gossips.reputation(playerGossipKey(offlineBobReconnect)); got != 125 {
		t.Fatalf("离线同名重连声望 = %d, want 125", got)
	}
	offlineBobby := &session{name: "Bobby", uuid: protocol.OfflineUUID("Bobby")}
	if got := playerGossipKey(offlineBobby); got == offlineKey {
		t.Fatal("离线改名不应复用旧用户名派生的 UUID")
	}
	if got := villager.Gossips.reputation(playerGossipKey(offlineBobby)); got != 0 {
		t.Fatalf("离线改名后新 UUID 声望 = %d, want 0（旧声望仍归属旧 UUID）", got)
	}
	if got := villager.Gossips.reputation(offlineKey); got != 125 {
		t.Fatalf("离线改名后旧 UUID 声望 = %d, want 125", got)
	}

	zero := &session{name: "Fallback", uuid: [16]byte{}}
	if got := playerGossipKey(zero); got != "n:Fallback" {
		t.Fatalf("零 UUID 会话 key = %q, want n:Fallback", got)
	}
	zeroRenamed := &session{name: "Fallback2", uuid: [16]byte{}}
	if got := playerGossipKey(zeroRenamed); got != "n:Fallback2" {
		t.Fatalf("零 UUID 改名 key = %q, want n:Fallback2", got)
	}
}

// TestVillagerGossipLastTickAutosavePersists 验证最后一次 tick 结算后的
// gossip 衰减与摘要由自动保存写入 entities.json，重启后可恢复（异常退出时
// 已经落盘的最后一帧不丢失）。
func TestVillagerGossipLastTickAutosavePersists(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	first, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	x, y, z := first.spawnPositionFor(world.DimensionOverworld)
	w := first.testWorld()
	for dx := -4; dx <= 4; dx++ {
		for dz := -4; dz <= 4; dz++ {
			w.SetBlock(int(x)+dx, int(y)-1, int(z)+dz, world.StoneBlock)
			for dy := 0; dy <= 4; dy++ {
				w.SetBlock(int(x)+dx, int(y)+dy, int(z)+dz, world.AirBlock)
			}
		}
	}
	villager := first.addMobSpawnConfigured(world.DimensionOverworld, mobVillager, x+0.5, y, z+0.5, 0, false,
		func(m *mob) { m.NoAI = true; m.PersistenceRequired = true; m.Baby = false })
	if villager == nil {
		t.Fatal("生成村民失败")
	}
	key := gossipKeyFromUUID(protocol.OfflineUUID("AutosaveVictim"))
	first.entityMu.Lock()
	villager.Gossips.add(key, gossipMajorPositive, gossipEverlastingReputation)
	villager.Gossips.add(key, gossipMinorPositive, gossipEventReputation)
	villager.Gossips.add(key, gossipTrading, gossipTradeReputation)
	villager.LastGossipDecayTime = 1000
	// 让村民在本次 tick 中完成一次每日衰减并把 LastGossipDecayTime 更新为 25000。
	first.worldAge.Store(25000)
	first.entityMu.Unlock()
	first.tickMobs(nil)
	first.entityMu.Lock()
	decayTime := villager.LastGossipDecayTime
	major := villager.Gossips.entries[key].values[gossipMajorPositive]
	minor := villager.Gossips.entries[key].values[gossipMinorPositive]
	trading := villager.Gossips.entries[key].values[gossipTrading]
	reputation := villager.Gossips.totalReputation()
	first.entityMu.Unlock()
	if decayTime != 25000 || major != 20 || minor != 24 || trading != 0 || reputation != 124 {
		t.Fatalf("末次 tick 衰减 = time:%d major:%d minor:%d trading:%d rep:%d, want 25000/20/24/0/124",
			decayTime, major, minor, trading, reputation)
	}
	// 模拟实体自动保存（entityAutosaveLoop 调用的同一路径）。
	if err := first.saveEntities(); err != nil {
		t.Fatal(err)
	}
	content, err := os.ReadFile(filepath.Join(cfg.WorldDir, entityFileName))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"last_gossip_decay_time": 25000`, `"major_positive"`, `"value": 20`, `"value": 24`} {
		if !strings.Contains(string(content), want) {
			t.Fatalf("自动保存的 entities.json 缺少 %s：%s", want, string(content))
		}
	}
	if err := first.testWorld().Close(); err != nil {
		t.Fatal(err)
	}

	second, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = second.testWorld().Close() })
	restored := integrationVillagers(second)
	if len(restored) != 1 {
		t.Fatalf("重启后村民数 = %d, want 1", len(restored))
	}
	if got := restored[0].Gossips.reputation(key); got != 124 {
		t.Fatalf("末次 tick 自动保存后重启声望 = %d, want 124", got)
	}
}

// TestVillagerGossipPropagationBoundaries 验证传播边界：不同维度、死亡/移除
// 中村民、未加载区块中的村民都不参与传播；重新加载区块后恢复传播。
func TestVillagerGossipPropagationBoundaries(t *testing.T) {
	newPair := func(t *testing.T) (*Server, *mob, *mob, string) {
		t.Helper()
		instance := newHopperTestServer(t)
		if !instance.mobsEnabled {
			t.Skip("生物系统未启用")
		}
		groundY := hopperTestPad(t, instance, 8, 8, 8)
		flattenTestArea(instance, 8, groundY+1, 8, 12)
		makeVillager := func(px, pz float64) *mob {
			m := instance.addMobSpawnConfigured(world.DimensionOverworld, mobVillager, px, float64(groundY+1), pz, 0, false,
				func(m *mob) { m.NoAI = true; m.PersistenceRequired = true; m.Baby = false })
			if m == nil {
				t.Fatal("生成村民失败")
			}
			return m
		}
		giver := makeVillager(7.5, 7.5)
		receiver := makeVillager(9.5, 7.5)
		key := gossipKeyFromUUID(protocol.OfflineUUID("BoundarySource"))
		instance.worldAge.Store(gossipTransferCooldownTicks)
		instance.entityMu.Lock()
		giver.Gossips.add(key, gossipMinorPositive, gossipEventReputation)
		giver.LastGossipDecayTime = gossipTransferCooldownTicks
		receiver.LastGossipDecayTime = gossipTransferCooldownTicks
		instance.entityMu.Unlock()
		return instance, giver, receiver, key
	}

	t.Run("different_dimension", func(t *testing.T) {
		instance, _, receiver, key := newPair(t)
		instance.entityMu.Lock()
		receiver.Dim = world.DimensionEnd
		instance.entityMu.Unlock()
		for i := 0; i < 3; i++ {
			instance.tickMobs(nil)
		}
		if got := receiver.Gossips.reputation(key); got != 0 {
			t.Fatalf("跨维度传播声望 = %d, want 0", got)
		}
	})

	t.Run("dead_giver_or_receiver", func(t *testing.T) {
		instance, giver, receiver, key := newPair(t)
		instance.entityMu.Lock()
		giver.Dead = true
		instance.entityMu.Unlock()
		for i := 0; i < 3; i++ {
			instance.tickMobs(nil)
		}
		if got := receiver.Gossips.reputation(key); got != 0 {
			t.Fatalf("死亡村民传播声望 = %d, want 0", got)
		}
		// 恢复 giver，转而标记 receiver 死亡。
		instance.entityMu.Lock()
		giver.Dead = false
		receiver.Dead = true
		instance.entityMu.Unlock()
		for i := 0; i < 3; i++ {
			instance.tickMobs(nil)
		}
		if got := receiver.Gossips.reputation(key); got != 0 {
			t.Fatalf("已死亡接收者声望 = %d, want 0", got)
		}
	})

	t.Run("spread_state_conditions", func(t *testing.T) {
		cases := []struct {
			name  string
			apply func(giver, receiver *mob)
			clear func(giver, receiver *mob)
		}{
			{"sleeping_giver", func(g, _ *mob) { g.VillagerSleeping = true }, func(g, _ *mob) { g.VillagerSleeping = false }},
			{"sleeping_receiver", func(_, r *mob) { r.VillagerSleeping = true }, func(_, r *mob) { r.VillagerSleeping = false }},
			{"passenger_giver", func(g, _ *mob) { g.PassengerParentID = 77 }, func(g, _ *mob) { g.PassengerParentID = 0 }},
			{"passenger_receiver", func(_, r *mob) { r.PassengerParentID = 77 }, func(_, r *mob) { r.PassengerParentID = 0 }},
			{"death_animation", func(g, _ *mob) { g.DeadTicks = 5 }, func(g, _ *mob) { g.DeadTicks = 0 }},
			{"hurt_cooldown", func(g, _ *mob) { g.HurtCooldown = 10; g.HurtByTicks = 100 }, func(g, _ *mob) { g.HurtCooldown = 0; g.HurtByTicks = 0 }},
			{"trade_quiet", func(g, _ *mob) { g.TradeQuietTicks = gossipTradeQuietTicks }, func(g, _ *mob) { g.TradeQuietTicks = 0 }},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				instance, giver, receiver, key := newPair(t)
				instance.entityMu.Lock()
				tc.apply(giver, receiver)
				instance.entityMu.Unlock()
				for i := 0; i < 3; i++ {
					instance.tickMobs(nil)
				}
				instance.entityMu.Lock()
				blocked := receiver.Gossips.reputation(key)
				instance.entityMu.Unlock()
				if blocked != 0 {
					t.Fatalf("状态 %s 下仍传播声望 = %d, want 0", tc.name, blocked)
				}
				instance.entityMu.Lock()
				tc.clear(giver, receiver)
				instance.entityMu.Unlock()
				for i := 0; i < 3; i++ {
					instance.tickMobs(nil)
				}
				instance.entityMu.Lock()
				recovered := receiver.Gossips.reputation(key)
				instance.entityMu.Unlock()
				if recovered <= 0 {
					t.Fatalf("状态 %s 恢复后未传播声望: %d", tc.name, recovered)
				}
			})
		}
	})

	t.Run("line_of_sight_blocked", func(t *testing.T) {
		instance, giver, receiver, key := newPair(t)
		w := instance.testWorld()
		wallX := int(math.Floor((giver.X + receiver.X) / 2))
		for dy := 0; dy <= 1; dy++ {
			w.SetBlock(wallX, int(math.Floor(giver.Y))+dy, int(math.Floor(giver.Z)), world.StoneBlock)
		}
		for i := 0; i < 3; i++ {
			instance.tickMobs(nil)
		}
		instance.entityMu.Lock()
		blockedRep := receiver.Gossips.reputation(key)
		instance.entityMu.Unlock()
		if blockedRep != 0 {
			t.Fatalf("被墙遮挡仍传播声望 = %d, want 0", blockedRep)
		}
		for dy := 0; dy <= 1; dy++ {
			w.SetBlock(wallX, int(math.Floor(giver.Y))+dy, int(math.Floor(giver.Z)), world.AirBlock)
		}
		for i := 0; i < 3; i++ {
			instance.tickMobs(nil)
		}
		instance.entityMu.Lock()
		openRep := receiver.Gossips.reputation(key)
		instance.entityMu.Unlock()
		if openRep <= 0 {
			t.Fatalf("移墙后未恢复传播: %d", openRep)
		}
	})

	t.Run("unloaded_chunk_then_reload", func(t *testing.T) {
		instance, giver, receiver, key := newPair(t)
		w := instance.testWorld()
		if !w.ChunkLoaded(int(math.Floor(giver.X)), int(math.Floor(giver.Z))) {
			t.Fatal("测试区块初始未加载")
		}
		if _, err := w.UnloadAll(); err != nil {
			t.Fatal(err)
		}
		if w.ChunkLoaded(int(math.Floor(giver.X)), int(math.Floor(giver.Z))) {
			t.Fatal("UnloadAll 后区块仍标记为加载")
		}
		instance.entityMu.Lock()
		lastDecayBefore := giver.LastGossipDecayTime
		gossipBefore := giver.Gossips.reputation(key)
		instance.entityMu.Unlock()
		for i := 0; i < 3; i++ {
			instance.tickMobs(nil)
		}
		instance.entityMu.Lock()
		if got := receiver.Gossips.reputation(key); got != 0 {
			instance.entityMu.Unlock()
			t.Fatalf("未加载区块传播声望 = %d, want 0", got)
		}
		if giver.LastGossipDecayTime != lastDecayBefore || giver.Gossips.reputation(key) != gossipBefore {
			instance.entityMu.Unlock()
			t.Fatal("未加载区块的村民不应推进衰减/传播状态")
		}
		instance.entityMu.Unlock()
		// 重新加载区块后恢复传播。
		w.SetBlock(int(math.Floor(giver.X)), int(giver.Y)+2, int(math.Floor(giver.Z)), world.AirBlock)
		if !w.ChunkLoaded(int(math.Floor(giver.X)), int(math.Floor(giver.Z))) {
			t.Fatal("重新 SetBlock 后区块仍未加载")
		}
		for i := 0; i < 3; i++ {
			instance.tickMobs(nil)
		}
		instance.entityMu.Lock()
		rep := receiver.Gossips.reputation(key)
		instance.entityMu.Unlock()
		if rep <= 0 {
			t.Fatalf("重新加载区块后传播声望 = %d, want >0", rep)
		}
	})
}

// TestMerchantVanillaDiscountFormula 逐项核对原版交易价格公式：
// demand = floor(base * multiplier * demand)；声望折扣 = floor(reputation * multiplier)；
// 村庄英雄折扣 = floor(base * (0.3 + 0.0625 * amplifier))；成本至少 1 且
// 不超过购买物品最大堆叠数；基础数量 <=1 时不调整。
func TestMerchantVanillaDiscountFormula(t *testing.T) {
	stick := func(count int32) item.Stack {
		return merchantTestStack(t, "minecraft:stick", count)
	}
	emerald := func(count int32) item.Stack {
		return merchantTestStack(t, "minecraft:emerald", count)
	}
	cases := []struct {
		name       string
		offer      merchantOffer
		heroLevel  int32
		reputation int32
		want       int32
	}{
		{"base-count-1-unchanged", merchantOffer{Buy: emerald(1), Demand: 4, SpecialPrice: 3, PriceMultiplier: 0.5}, 2, -100, 1},
		{"hero-amp0", merchantOffer{Buy: stick(10)}, 1, 0, 7},
		{"hero-amp1", merchantOffer{Buy: stick(10)}, 2, 0, 7},
		{"hero-amp2", merchantOffer{Buy: stick(10)}, 3, 0, 6},
		{"hero-amp3", merchantOffer{Buy: stick(10)}, 4, 0, 6},
		{"hero-amp4", merchantOffer{Buy: stick(10)}, 5, 0, 5},
		{"reputation-and-hero-amp0", merchantOffer{Buy: stick(10), PriceMultiplier: 0.05}, 1, 125, 1},
		{"reputation-and-hero-amp1", merchantOffer{Buy: stick(64), PriceMultiplier: 0.1}, 2, 150, 26},
		{"negative-reputation-markup", merchantOffer{Buy: stick(10), PriceMultiplier: 0.05}, 0, -25, 12},
		{"negative-reputation-plus-hero", merchantOffer{Buy: stick(10), PriceMultiplier: 0.05}, 1, -25, 9},
		{"demand-and-special", merchantOffer{Buy: stick(10), Demand: 4, SpecialPrice: 3, PriceMultiplier: 0.5}, 1, 0, 30},
		{"clamped-max-stack", merchantOffer{Buy: stick(64), Demand: 100, PriceMultiplier: 1}, 0, 0, 64},
		{"clamped-min-one", merchantOffer{Buy: stick(2), SpecialPrice: -9}, 3, 0, 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			base := tc.offer.Buy.Count
			got := merchantAdjustedBuyWithReputation(tc.offer, tc.heroLevel, tc.reputation)
			if got.Count != tc.want {
				t.Fatalf("cost = %d, want %d", got.Count, tc.want)
			}
			if tc.offer.Buy.Count != base {
				t.Fatalf("调整价格修改了存储报价：%d -> %d", base, tc.offer.Buy.Count)
			}
		})
	}
}

// 确保 registry 在本文件测试筛选下仍被引用（merchantTestStack 依赖注册表）。
var _ = registry.ItemIDs
