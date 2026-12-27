//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

// [#0000]
package server

import (
	"testing"

	"bytes"

	"os"
	"path/filepath"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

func TestVillagerGossipNetworkTradeReconnectHeroDemandRestock(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	first, conn1 := joinServer(t, cfg, "CureClient")
	player1 := findSession(t, first, "CureClient")
	processBarrier(t, conn1)
	x, y, z := first.spawnPositionFor(world.DimensionOverworld)
	villager := first.addMobSpawnConfigured(world.DimensionOverworld, mobVillager, x+1, y, z+1, 0, false,
		func(m *mob) {
			m.NoAI = true
			m.PersistenceRequired = true
			m.Baby = false
			m.TradeLevel = 1
			m.TradeOffers = []merchantOffer{{
				Buy:             merchantTestStack(t, "minecraft:stick", 10),
				Sell:            merchantTestStack(t, "minecraft:emerald", 1),
				MaxUses:         12,
				XP:              2,
				PriceMultiplier: 0.05,
			}}
		})
	if villager == nil {
		t.Fatal("生成村民失败")
	}
	key := playerGossipKey(player1)
	first.entityMu.Lock()
	first.recordVillagerCureGossipLocked(villager, key, player1.name)
	first.entityMu.Unlock()
	if err := first.saveEntities(); err != nil {
		t.Fatal(err)
	}
	_ = conn1.Close()
	if err := first.closeWorlds(); err != nil {
		t.Fatal(err)
	}

	second, conn2 := joinServer(t, cfg, "CureClient")
	defer conn2.Close()
	player2 := findSession(t, second, "CureClient")
	processBarrier(t, conn2)
	// 重连后的离线 UUID 相同，找到保存的村民并确认治愈声望保留。
	var restored *mob
	for _, candidate := range integrationVillagers(second) {
		restored = candidate
		break
	}
	if restored == nil {
		t.Fatal("重连后未恢复村民")
	}
	second.entityMu.Lock()
	if rep := restored.Gossips.reputation(playerGossipKey(player2)); rep != 125 {
		second.entityMu.Unlock()
		t.Fatalf("重连后治愈声望 = %d, want 125", rep)
	}
	second.entityMu.Unlock()
	// 真实网络交易窗口：治愈声望 floor(125×0.05)=6，村庄英雄 I floor(10×0.3)=3，
	// 10-6-3=1。
	player2.applyEffect(registry.MobEffectHeroOfTheVillage, 1200, 0, false)
	if !second.tryOpenMerchant(player2, restored.ID) {
		t.Fatal("重连后打开交易窗口失败")
	}
	offerPacket := expectPlayPacket(t, conn2, protocol.PlayPacketIDMerchantOffers)
	offers, _, _ := decodeMerchantOffersPacket(t, offerPacket)
	if len(offers) != 1 || offers[0].buy.count != 1 {
		t.Fatalf("重连+治愈+英雄网络报价 = %+v, want buy=1", offers)
	}
	container := player2.connContainer()
	if container == nil || container.merchant == nil {
		t.Fatal("缺少交易窗口服务端状态")
	}
	cursor, _ := tradeMerchantTestOffer(second, player2, container, merchantTestStack(t, "minecraft:stick", 1))
	if name, ok := registry.ItemName(cursor.ItemID); !ok || name != "minecraft:emerald" || cursor.Count != 1 {
		t.Fatalf("网络交易结果 = %+v, want 1 emerald", cursor)
	}
	second.entityMu.Lock()
	uses := restored.TradeOffers[0].Uses
	trading := restored.Gossips.entries[playerGossipKey(player2)].values[gossipTrading]
	second.entityMu.Unlock()
	if uses != 1 || trading != 2 {
		t.Fatalf("交易后 uses/trading = %d/%d, want 1/2", uses, trading)
	}
	// 需求变化：把报价推到接近售罄，下一次成交后 demand 上升并影响下一次报价。
	container.merchant.mu.Lock()
	for i := range container.merchant.offers {
		container.merchant.offers[i].Uses = 10
	}
	container.merchant.mu.Unlock()
	second.entityMu.Lock()
	restored.TradeOffers[0].Uses = 10
	second.entityMu.Unlock()
	// 直接通过容器的交易结算更新 Uses/Demand。
	container.mu.Lock()
	container.slots[merchantInputSlotA] = merchantTestStack(t, "minecraft:stick", 1)
	working := append([]item.Stack(nil), container.slots...)
	container.mu.Unlock()
	container.merchant.mu.Lock()
	container.merchant.selected = 0
	container.merchant.mu.Unlock()
	second.merchantResultClick(player2,
		merchantSlotBacking{server: second, player: player2, container: container},
		working, item.Empty(), protocol.ContainerClick{
			Slot: merchantResultSlot, Mode: protocol.ClickModePickup, MouseButton: 0,
		})
	second.entityMu.Lock()
	demand := restored.TradeOffers[0].Demand
	second.entityMu.Unlock()
	if demand <= 0 {
		t.Fatalf("接近售罄成交后 Demand = %d, want >0", demand)
	}
	// 补货：到期后 Uses 清零、restockAt 清零。
	second.worldAge.Store(12000)
	second.entityMu.Lock()
	restored.TradeRestockAt = 1000
	second.entityMu.Unlock()
	second.entityMu.Lock()
	second.restockMerchantIfDue(restored)
	usesAfterRestock := restored.TradeOffers[0].Uses
	restockAt := restored.TradeRestockAt
	second.entityMu.Unlock()
	if usesAfterRestock != 0 || restockAt != 0 {
		t.Fatalf("补货后 uses/restockAt = %d/%d, want 0/0", usesAfterRestock, restockAt)
	}
}

// TestVillagerGossipNetworkTradeDailyDecayClick 验证每日衰减后通过真实容器
// 点击链路成交：声望 60（major_positive 11 + minor_positive 5）经一天衰减
// 到 59，购买数量从 7 变为 8，网络报价与点击结果保持一致。
func TestVillagerGossipNetworkTradeDailyDecayClick(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "DecayClient")
	defer conn.Close()
	player := findSession(t, instance, "DecayClient")
	processBarrier(t, conn)
	x, y, z := instance.spawnPositionFor(world.DimensionOverworld)
	villager := instance.addMobSpawnConfigured(world.DimensionOverworld, mobVillager, x+1, y, z+1, 0, false,
		func(m *mob) {
			m.NoAI = true
			m.PersistenceRequired = true
			m.Baby = false
			m.TradeLevel = 1
			m.TradeOffers = []merchantOffer{{
				Buy:             merchantTestStack(t, "minecraft:stick", 10),
				Sell:            merchantTestStack(t, "minecraft:emerald", 1),
				MaxUses:         12,
				XP:              2,
				PriceMultiplier: 0.05,
			}}
		})
	if villager == nil {
		t.Fatal("生成村民失败")
	}
	key := playerGossipKey(player)
	instance.entityMu.Lock()
	villager.Gossips.add(key, gossipMajorPositive, 11) // 55
	villager.Gossips.add(key, gossipMinorPositive, 5)  // +5 = 60
	villager.LastGossipDecayTime = 0
	instance.entityMu.Unlock()
	if rep := villager.Gossips.reputation(key); rep != 60 {
		t.Fatalf("衰减前声望 = %d, want 60", rep)
	}
	instance.worldAge.Store(gossipDecayTicks)
	instance.tickMobs([]*session{player})
	instance.entityMu.Lock()
	decayed := villager.Gossips.reputation(key)
	instance.entityMu.Unlock()
	if decayed != 59 {
		t.Fatalf("一天衰减后声望 = %d, want 59", decayed)
	}
	if !instance.tryOpenMerchant(player, villager.ID) {
		t.Fatal("衰减后打开交易窗口失败")
	}
	offerPacket := expectPlayPacket(t, conn, protocol.PlayPacketIDMerchantOffers)
	offers, _, _ := decodeMerchantOffersPacket(t, offerPacket)
	if len(offers) != 1 || offers[0].buy.count != 8 {
		t.Fatalf("衰减后网络报价 = %+v, want buy=8 (10-floor(59*0.05))", offers)
	}
	container := player.connContainer()
	if container == nil || container.merchant == nil {
		t.Fatal("缺少交易窗口服务端状态")
	}
	// 真实容器点击：放入恰好 8 根木棍，结果槽点击取出 1 个绿宝石。
	container.mu.Lock()
	container.slots[merchantInputSlotA] = merchantTestStack(t, "minecraft:stick", 8)
	container.mu.Unlock()
	instance.handleSelectTrade(player, 0)
	player.setCursor(item.Empty())
	instance.handleContainerClick(player, protocol.ContainerClick{
		WindowID: player.windowID, StateID: player.windowState,
		Slot: merchantResultSlot, Mode: protocol.ClickModePickup, MouseButton: 0,
	})
	cursor := player.getCursor()
	if name, ok := registry.ItemName(cursor.ItemID); !ok || name != "minecraft:emerald" || cursor.Count != 1 {
		t.Fatalf("衰减后点击交易结果 = %+v, want 1 emerald", cursor)
	}
	container.mu.Lock()
	remaining := container.slots[merchantInputSlotA]
	container.mu.Unlock()
	if !remaining.IsEmpty() {
		t.Fatalf("8 根木棍应全部消耗，剩余 %+v", remaining)
	}
}

// TestDamagedOfficialSaveFallsBackToBackup 验证正式 players.json / entities.json
// 损坏而 .bak 有效时自动从备份恢复并修复正式文件；没有备份时保持原错误语义。
func TestDamagedOfficialSaveFallsBackToBackup(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	first, conn := joinServer(t, cfg, "BackupClient")
	player := findSession(t, first, "BackupClient")
	processBarrier(t, conn)
	x, y, z := first.spawnPositionFor(world.DimensionOverworld)
	first.addMobSpawnConfigured(world.DimensionOverworld, mobVillager, x+1, y, z+1, 0, false, func(m *mob) {
		m.PersistenceRequired = true
		m.Gossips.add(playerGossipKey(player), gossipMajorPositive, 12)
	})
	if err := first.saveAllWorlds(); err != nil {
		t.Fatal(err)
	}
	_ = conn.Close()
	_ = first.closeWorlds()
	playerPath := filepath.Join(cfg.WorldDir, playerFileName)
	entityPath := filepath.Join(cfg.WorldDir, entityFileName)
	for _, path := range []string{playerPath, entityPath} {
		backup, err := os.ReadFile(path + saveBackupSuffix)
		if err != nil || len(backup) == 0 {
			t.Fatalf("缺少有效备份 %s: %v", path, err)
		}
		if err := os.WriteFile(path, []byte("{corrupted"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	second, conn2 := joinServer(t, cfg, "BackupClient")
	defer conn2.Close()
	processBarrier(t, conn2)
	restored := findSession(t, second, "BackupClient")
	if restored == nil {
		t.Fatal("从备份恢复后未加载玩家")
	}
	// 正式文件已被修复为合法 JSON。
	for _, path := range []string{playerPath, entityPath} {
		content, err := os.ReadFile(path)
		if err != nil || bytes.HasPrefix(content, []byte("{corrupted")) {
			t.Fatalf("正式文件 %s 未被备份修复: %v", path, err)
		}
	}
	second.entityMu.Lock()
	foundGossip := false
	for _, m := range second.mobs {
		if m.Kind == mobVillager {
			if m.Gossips.reputation(playerGossipKey(restored)) == 60 {
				foundGossip = true
			}
		}
	}
	second.entityMu.Unlock()
	if !foundGossip {
		t.Fatal("从 entities.json.bak 恢复后丢失 gossip 持久化数据")
	}
}
