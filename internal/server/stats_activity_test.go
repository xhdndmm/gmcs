//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/protocol"
)

// TestStatsKillsAndTradesCustom 验证击杀/玩家击杀与村民交易对应的 custom_stat
// 累加，并检查协议映射与状态效果无关。
func TestStatsKillsAndTradesCustom(t *testing.T) {
	instance, player, _ := newMerchantTradeTestPlayer(t, "StatActivity")
	instance.awardPlayerStat(player, scoreboardStatKilled, "minecraft:zombie", 1)
	instance.awardPlayerStat(player, scoreboardStatKilled, "minecraft:zombie", 1)
	instance.awardPlayerStat(player, scoreboardStatKilled, "minecraft:player", 1)
	if got := player.statValue(protocol.StatTypeCustom, protocol.CustomStatMobKills); got != 2 {
		t.Fatalf("mob_kills = %d, want 2", got)
	}
	if got := player.statValue(protocol.StatTypeCustom, protocol.CustomStatPlayerKills); got != 1 {
		t.Fatalf("player_kills = %d, want 1", got)
	}

	offer := merchantOffer{
		Buy:             merchantTestStack(t, "minecraft:stick", 1),
		Sell:            merchantTestStack(t, "minecraft:emerald", 1),
		MaxUses:         12,
		XP:              1,
		PriceMultiplier: 0.05,
	}
	container, _ := openMerchantTestWindow(t, instance, player, []merchantOffer{offer})
	_, _ = tradeMerchantTestOffer(instance, player, container,
		merchantTestStack(t, "minecraft:stick", 1))
	if got := player.statValue(protocol.StatTypeCustom, protocol.CustomStatTradedWithVillager); got != 1 {
		t.Fatalf("traded_with_villager = %d, want 1", got)
	}
}
