//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/protocol"
	"gmcs/internal/world"
)

func integrationVillagers(instance *Server) []*mob {
	instance.entityMu.Lock()
	defer instance.entityMu.Unlock()
	var villagers []*mob
	for _, m := range instance.mobs {
		if m.Kind == mobVillager && !m.Dead {
			villagers = append(villagers, m)
		}
	}
	return villagers
}

// TestVillagerGossipPersistenceAndReconnectDiscount 验证 gossip 写入
// entities.json，重启并重连同一玩家后声望/折扣保持，旧摘要字段也同步恢复。
func TestVillagerGossipPersistenceAndReconnectDiscount(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	first, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	x, y, z := first.spawnPositionFor(world.DimensionOverworld)
	villager := first.addMobSpawnConfigured(world.DimensionOverworld, mobVillager, x+1, y, z+1, 0, false, func(m *mob) {
		m.NoAI = true
		m.PersistenceRequired = true
	})
	if villager == nil {
		t.Fatal("生成村民失败")
	}
	playerName := "GossipReconnect"
	key := gossipKeyFromUUID(protocol.OfflineUUID(playerName))
	first.entityMu.Lock()
	first.worldAge.Store(720)
	first.recordVillagerCureGossipLocked(villager, key, playerName)
	villager.LastGossipDecayTime = 720
	villager.LastVillagerGossipTime = 720
	first.recordVillagerTradeGossipLocked(villager, key)
	first.entityMu.Unlock()
	if err := first.saveEntities(); err != nil {
		t.Fatal(err)
	}
	content, err := os.ReadFile(filepath.Join(cfg.WorldDir, entityFileName))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"gossips"`, `"major_positive"`, `"minor_positive"`, `"trading"`} {
		if !strings.Contains(string(content), want) {
			t.Fatalf("entities.json 缺少 %s：%s", want, string(content))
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
		t.Fatalf("重启后村民数量 = %d, want 1", len(restored))
	}
	got := restored[0]
	second.entityMu.Lock()
	reputation := got.Gossips.reputation(key)
	summary := got.VillagerGossipReputation
	major := 0
	if entry := got.Gossips.entries[key]; entry != nil {
		major = entry.values[gossipMajorPositive]
	}
	second.entityMu.Unlock()
	if reputation != 127 || summary != 127 || major != 20 {
		t.Fatalf("重载后 gossip = rep %d summary %d major %d, want 127/127/20", reputation, summary, major)
	}
	// 重连玩家（离线 UUID 相同）打开交易：floor(127*0.05)=6，10-6=4。
	offer := merchantOffer{
		Buy:             merchantTestStack(t, "minecraft:stick", 10),
		Sell:            merchantTestStack(t, "minecraft:emerald", 1),
		PriceMultiplier: 0.05,
	}
	if got := merchantAdjustedBuyWithReputation(offer, 0, int32(reputation)); got.Count != 4 {
		t.Fatalf("重连后报价 = %d, want 4", got.Count)
	}
}

// TestVillagerMurderWitnessGossipIntegration 验证玩家击杀村民时，16 格内
// 村民目击者记录 MAJOR_NEGATIVE(25)，范围外村民不受影响。
func TestVillagerMurderWitnessGossipIntegration(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "GossipKiller")
	player := findSession(t, instance, "GossipKiller")
	x, y, z, _, _ := player.playerPosition()
	baseX, baseY, baseZ := int(x), int(y), int(z)
	flattenTestArea(instance, baseX, baseY, baseZ, 6)
	flattenTestArea(instance, baseX, baseY, baseZ, 6)
	player.setPlayerPosition(float64(baseX)+0.5, float64(baseY), float64(baseZ)+0.5, 0, 0)
	makeVillager := func(px, pz float64) *mob {
		m := instance.addMobSpawnConfigured(world.DimensionOverworld, mobVillager, px, float64(baseY), pz, 0, false, func(m *mob) {
			m.NoAI = true
			m.PersistenceRequired = true
		})
		if m == nil {
			t.Fatal("生成村民失败")
		}
		return m
	}
	victim := makeVillager(float64(baseX)+1.5, float64(baseZ)+0.5)
	near := makeVillager(float64(baseX)+4.5, float64(baseZ)+0.5)
	far := makeVillager(float64(baseX)+50.5, float64(baseZ)+0.5)
	instance.entityMu.Lock()
	victim.Health = 1
	instance.entityMu.Unlock()
	instance.handleAttack(player, victim.ID)
	key := playerGossipKey(player)
	instance.entityMu.Lock()
	nearRep := near.Gossips.reputation(key)
	farRep := far.Gossips.reputation(key)
	nearMajor := 0
	if entry := near.Gossips.entries[key]; entry != nil {
		nearMajor = entry.values[gossipMajorNegative]
	}
	instance.entityMu.Unlock()
	if !victim.Dead {
		t.Fatal("村民未被击杀")
	}
	if nearRep != -125 || nearMajor != 25 {
		t.Fatalf("近处目击者声望/强度 = %d/%d, want -125/25", nearRep, nearMajor)
	}
	if farRep != 0 {
		t.Fatalf("范围外村民声望 = %d, want 0", farRep)
	}
}

// TestVillagerTradeGossipDiscountStackingIntegration 验证交易写入 TRADING(2)
// 并与治愈声望叠加，达到上限后不再提高折扣。
func TestVillagerTradeGossipDiscountStackingIntegration(t *testing.T) {
	instance := &Server{}
	villager := &mob{Kind: mobVillager}
	key := gossipKeyFromUUID(protocol.OfflineUUID("Trader"))
	villager.Gossips.add(key, gossipMajorPositive, gossipEverlastingReputation)
	villager.Gossips.add(key, gossipMinorPositive, gossipEventReputation)
	offer := merchantOffer{
		Buy:             merchantTestStack(t, "minecraft:emerald", 64),
		Sell:            merchantTestStack(t, "minecraft:stick", 1),
		PriceMultiplier: 0.1,
	}
	if got := merchantAdjustedBuyWithReputation(offer, 0, int32(villager.Gossips.reputation(key))).Count; got != 52 {
		t.Fatalf("治愈后报价 = %d, want 52", got)
	}
	for i := 0; i < 13; i++ {
		instance.entityMu.Lock()
		instance.recordVillagerTradeGossipLocked(villager, key)
		instance.entityMu.Unlock()
	}
	rep := villager.Gossips.reputation(key)
	if rep != 150 {
		t.Fatalf("交易叠加后声望 = %d, want 150", rep)
	}
	if got := merchantAdjustedBuyWithReputation(offer, 0, int32(rep)).Count; got != 49 {
		t.Fatalf("交易叠加后报价 = %d, want 49", got)
	}
	// 继续交易不突破 trading 上限 25；与村庄英雄折扣同时叠加。
	instance.entityMu.Lock()
	for i := 0; i < 5; i++ {
		instance.recordVillagerTradeGossipLocked(villager, key)
	}
	instance.entityMu.Unlock()
	if villager.Gossips.entries[key].values[gossipTrading] != 25 {
		t.Fatalf("trading gossip = %d, want 25", villager.Gossips.entries[key].values[gossipTrading])
	}
	if got := merchantAdjustedBuyWithReputation(offer, 2, int32(rep)).Count; got != 26 {
		t.Fatalf("交易+英雄折扣报价 = %d, want 26", got)
	}
}

// TestVillagerGossipDailyDecayIntegration 验证每 24000 tick 衰减一次，
// 类型上限/删除阈值与旧摘要字段同步。
func TestVillagerGossipDailyDecayIntegration(t *testing.T) {
	instance := newHopperTestServer(t)
	if !instance.mobsEnabled {
		t.Skip("生物系统未启用")
	}
	groundY := hopperTestPad(t, instance, 8, 8, 8)
	flattenTestArea(instance, 8, groundY+1, 8, 12)
	villager := instance.addMobSpawnConfigured(world.DimensionOverworld, mobVillager, 8.5, float64(groundY+1), 8.5, 0, false,
		func(m *mob) { m.NoAI = true; m.PersistenceRequired = true; m.Baby = false })
	if villager == nil {
		t.Fatal("生成村民失败")
	}
	key := gossipKeyFromUUID(protocol.OfflineUUID("DecayPlayer"))
	instance.entityMu.Lock()
	villager.Gossips.add(key, gossipMajorNegative, gossipEventReputation)
	villager.Gossips.add(key, gossipMinorNegative, gossipEventReputation)
	villager.Gossips.add(key, gossipMajorPositive, gossipEverlastingReputation)
	villager.Gossips.add(key, gossipTrading, gossipTradeReputation)
	villager.LastGossipDecayTime = 0
	instance.entityMu.Unlock()
	// 首次 tick 初始化衰减基准（LastGossipDecayTime=now），再推进一天。
	instance.tickMobs(nil)
	instance.worldAge.Add(gossipDecayTicks)
	instance.tickMobs(nil)
	instance.entityMu.Lock()
	entry := villager.Gossips.entries[key]
	repDay1 := villager.Gossips.reputation(key)
	instance.entityMu.Unlock()
	if entry.values[gossipMajorNegative] != 15 || entry.values[gossipMinorNegative] != 5 ||
		entry.values[gossipMajorPositive] != 20 || entry.values[gossipTrading] != 0 {
		t.Fatalf("第一天衰减 = %+v, want major_neg 15 minor_neg 5 major_pos 20 trading 0 (age=%d last=%d dead=%v)", entry.values, instance.worldAge.Load(), villager.LastGossipDecayTime, villager.Dead)
	}
	if repDay1 != 20 {
		t.Fatalf("第一天声望 = %d, want 20", repDay1)
	}
	// 同一天内不重复衰减。
	instance.tickMobs(nil)
	instance.entityMu.Lock()
	again := villager.Gossips.entries[key].values
	instance.entityMu.Unlock()
	if again[gossipMajorNegative] != 15 {
		t.Fatalf("同日重复衰减 = %d, want 15", again[gossipMajorNegative])
	}
	instance.worldAge.Add(gossipDecayTicks)
	instance.tickMobs(nil)
	instance.entityMu.Lock()
	repDay2 := villager.Gossips.reputation(key)
	instance.entityMu.Unlock()
	if repDay2 != 75 {
		t.Fatalf("第二天声望 = %d, want 75", repDay2)
	}
}

// TestVillagerGossipPropagationIntegration 验证相遇村民在 1200 tick 冷却后
// 传播 gossip（扣除传播衰减），空容器也能接收，距离过远不传播。
func TestVillagerGossipPropagationIntegration(t *testing.T) {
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
	outOfRange := makeVillager(30.5, 7.5)
	key := gossipKeyFromUUID(protocol.OfflineUUID("GossipSource"))
	instance.entityMu.Lock()
	giver.Gossips.add(key, gossipMajorNegative, gossipEventReputation) // 25，传播 -10 = 15
	giver.Gossips.add(key, gossipMajorPositive, gossipEverlastingReputation)
	instance.worldAge.Store(gossipTransferCooldownTicks)
	giver.LastGossipDecayTime = gossipTransferCooldownTicks
	receiver.LastGossipDecayTime = gossipTransferCooldownTicks
	outOfRange.LastGossipDecayTime = gossipTransferCooldownTicks
	instance.entityMu.Unlock()
	for i := 0; i < 3; i++ {
		instance.tickMobs(nil)
	}
	instance.entityMu.Lock()
	receiverRep := receiver.Gossips.reputation(key)
	outRep := outOfRange.Gossips.reputation(key)
	entry := receiver.Gossips.entries[key]
	majorNeg := 0
	if entry != nil {
		majorNeg = entry.values[gossipMajorNegative]
	}
	instance.entityMu.Unlock()
	if receiverRep != -75 || majorNeg != 15 {
		t.Fatalf("传播后接收方声望/强度 = %d/%d, want -75/15", receiverRep, majorNeg)
	}
	if outRep != 0 {
		t.Fatalf("范围外村民声望 = %d, want 0", outRep)
	}
	// 冷却内再次相遇不会继续叠加（保留 max 值 15）。
	for i := 0; i < 3; i++ {
		instance.tickMobs(nil)
	}
	instance.entityMu.Lock()
	again := receiver.Gossips.reputation(key)
	instance.entityMu.Unlock()
	if again != -75 {
		t.Fatalf("冷却内重复传播声望 = %d, want -75", again)
	}
}
