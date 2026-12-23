//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/registry"
)

// TestGossipContainerTypesDecayAndReputation 验证 5 类 gossip 的权重/上限、
// 每日衰减阈值与传播衰减合并规则。
func TestGossipContainerTypesDecayAndReputation(t *testing.T) {
	var g gossipContainer
	g.add("player-a", gossipMajorPositive, gossipEverlastingReputation)
	g.add("player-a", gossipMinorPositive, gossipEventReputation)
	g.add("player-a", gossipMajorPositive, gossipEverlastingReputation) // 上限 20，不叠加超过
	if got, want := g.reputation("player-a"), 20*5+25; got != want {
		t.Fatalf("治愈声望 = %d, want %d", got, want)
	}

	// minor_positive 每日 -1，major_positive 不衰减；trivial 值 < 2 被丢弃。
	g.add("player-a", gossipTrading, 2)
	g.decay()
	if got, want := g.reputation("player-a"), 20*5+24; got != want {
		t.Fatalf("一天衰减后声望 = %d, want %d", got, want)
	}

	// 负面类型：受击 MINOR_NEGATIVE 25 → 权重 -1 = -25。
	var h gossipContainer
	h.add("mob-zombie", gossipMinorNegative, gossipEventReputation)
	if got := h.reputation("mob-zombie"); got != -25 {
		t.Fatalf("受击声望 = %d, want -25", got)
	}
	// 击杀目击：MAJOR_NEGATIVE 25 → 权重 -5 = -125。
	h.add("player-b", gossipMajorNegative, gossipEventReputation)
	if got := h.reputation("player-b"); got != -125 {
		t.Fatalf("击杀目击声望 = %d, want -125", got)
	}

	// 传播：MAJOR_NEGATIVE 25 传播后减去 decayPerTransfer(10)=15，
	// 接收方已有更大值时保留较大值。
	var src, dst gossipContainer
	src.add("player-c", gossipMajorNegative, 25)
	if transferred := dst.transferFrom(&src, func() uint64 { return 0 }, gossipTransferMaxCount); transferred != 1 {
		t.Fatalf("传播条数 = %d, want 1", transferred)
	}
	if got := dst.reputation("player-c"); got != -15*5 {
		t.Fatalf("传播后声望 = %d, want %d", got, -75)
	}
	src2 := gossipContainer{}
	src2.add("player-c", gossipMajorNegative, 25)
	// dst 已有 15，新传播值仍是 15，取 max 保持 15。
	dst.transferFrom(&src2, func() uint64 { return 0 }, gossipTransferMaxCount)
	if got := dst.reputation("player-c"); got != -75 {
		t.Fatalf("重复传播后声望 = %d, want -75", got)
	}

	// 高强度负面条目按类型上限截断。
	for i := 0; i < 20; i++ {
		h.add("mob-zombie", gossipMinorNegative, gossipEventReputation)
	}
	if got := h.reputation("mob-zombie"); got != -200 {
		t.Fatalf("minor_negative 上限声望 = %d, want -200", got)
	}
}

// TestGossipReputationMerchantPriceStacking 验证声望折扣按
// floor(reputation × priceMultiplier) 叠加到 SpecialPrice/Demand 与村庄英雄折扣上，
// 且不修改存储报价。
func TestGossipReputationMerchantPriceStacking(t *testing.T) {
	offer := merchantOffer{
		Buy:             merchantTestStack(t, "minecraft:stick", 10),
		Sell:            merchantTestStack(t, "minecraft:emerald", 1),
		PriceMultiplier: 0.05,
	}
	cases := []struct {
		name       string
		reputation int32
		hero       int32
		want       int32
	}{
		{"no-reputation", 0, 0, 10},
		{"cured-reputation-discount", 125, 0, 4},
		{"negative-reputation-markup", -25, 0, 12},
		{"cured-plus-hero-one", 125, 1, 1},
		{"negative-plus-hero-one", -25, 1, 9},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			base := offer.Buy.Count
			if got := merchantAdjustedBuyWithReputation(offer, tc.hero, tc.reputation); got.Count != tc.want {
				t.Fatalf("merchantAdjustedBuyWithReputation() = %d, want %d", got.Count, tc.want)
			}
			if offer.Buy.Count != base {
				t.Fatalf("调整价格修改了存储报价：%d -> %d", base, offer.Buy.Count)
			}
		})
	}
}

// TestVillagerCureWritesGossipAndDiscountsOffer 验证治愈完成写入
// MAJOR_POSITIVE(20) 与 MINOR_POSITIVE(25)，并让同一玩家的村民报价获得折扣。
func TestVillagerCureWritesGossipAndDiscountsOffer(t *testing.T) {
	instance, player, target := newZombieCureFixture(t, "GossipCurer", mobZombieVillager)
	applyMobEffectInstance(&target.Effects, registry.MobEffectWeakness, 20*600, 0)
	holdItem(t, player, "minecraft:golden_apple", 1)
	cureInteract(instance, player, target)

	instance.entityMu.Lock()
	target.CureTicks = 1
	instance.entityMu.Unlock()
	instance.tickMobs([]*session{player})

	key := playerGossipKey(player)
	if key == "" {
		t.Fatal("玩家 gossip key 为空")
	}
	instance.entityMu.Lock()
	var villager *mob
	for _, m := range instance.mobs {
		if m.Kind == mobVillager {
			villager = m
			break
		}
	}
	instance.entityMu.Unlock()
	if villager == nil {
		t.Fatal("治愈完成后没有生成村民")
	}
	if got := villager.Gossips.reputation(key); got != 125 {
		t.Fatalf("治愈后玩家声望 = %d, want 125", got)
	}
	entry := villager.Gossips.entries[key]
	if entry == nil {
		t.Fatal("治愈后缺少 gossip 条目")
	}
	if entry.values[gossipMajorPositive] != 20 || entry.values[gossipMinorPositive] != 25 {
		t.Fatalf("治愈 gossip = major_positive %d / minor_positive %d, want 20 / 25",
			entry.values[gossipMajorPositive], entry.values[gossipMinorPositive])
	}
	offer := merchantOffer{
		Buy:             merchantTestStack(t, "minecraft:stick", 10),
		Sell:            merchantTestStack(t, "minecraft:emerald", 1),
		PriceMultiplier: 0.05,
	}
	if got := merchantAdjustedBuyWithReputation(offer, 0, int32(villager.Gossips.reputation(key))); got.Count != 4 {
		t.Fatalf("治愈前/后报价对比：治愈后购买数量 = %d, want 4（未治愈为 10）", got.Count)
	}
}
