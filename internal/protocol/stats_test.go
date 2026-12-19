//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package protocol

import "testing"

// TestF35StatsEncodeAwardStatistics 验证 Award Statistics（0x03）的字节布局：
// 包 ID、count、以及每个条目的（category, stat, value）三个 VarInt。
// 原版依据：ClientboundAwardStatsPacket 写入 Map<Stat, Integer>，线上编码为
// 前置 VarInt 数量的 (类别 ID, 条目 ID, 数值) 三元组（1.21.11 协议 774）。
func TestF35StatsEncodeAwardStatistics(t *testing.T) {
	entries := []StatisticEntry{
		{Category: StatTypeCustom, Stat: CustomStatWalkOneCm, Value: 1234},
		{Category: StatTypeMined, Stat: 1, Value: 1},
	}
	packet := EncodeAwardStatistics(entries)
	want := AppendVarInt(nil, PlayPacketIDAwardStatistics)
	want = AppendVarInt(want, 2)
	want = AppendVarInt(want, StatTypeCustom)
	want = AppendVarInt(want, CustomStatWalkOneCm)
	want = AppendVarInt(want, 1234)
	want = AppendVarInt(want, StatTypeMined)
	want = AppendVarInt(want, 1)
	want = AppendVarInt(want, 1)
	if string(packet) != string(want) {
		t.Fatalf("EncodeAwardStatistics = %#v, want %#v", packet, want)
	}
	// 空表仍然是一个合法的包（count=0），用于应答“请求统计”。
	empty := EncodeAwardStatistics(nil)
	if len(empty) != 2 || empty[0] != PlayPacketIDAwardStatistics || empty[1] != 0 {
		t.Fatalf("空表编码 = %#v, want 包 ID + count=0", empty)
	}
}

// TestF35StatsCustomStatNames 验证自定义统计 ID 与资源位置的双向映射，
// 并回归线上常量（错一个 ID 客户端就会把统计显示成别的项目）。
func TestF35StatsCustomStatNames(t *testing.T) {
	cases := []struct {
		id   int32
		name string
	}{
		{CustomStatLeaveGame, "minecraft:leave_game"},
		{CustomStatPlayTime, "minecraft:play_time"},
		{CustomStatWalkOneCm, "minecraft:walk_one_cm"},
		{CustomStatCrouchOneCm, "minecraft:crouch_one_cm"},
		{CustomStatSprintOneCm, "minecraft:sprint_one_cm"},
		{CustomStatWalkOnWaterOneCm, "minecraft:walk_on_water_one_cm"},
		{CustomStatFallOneCm, "minecraft:fall_one_cm"},
		{CustomStatClimbOneCm, "minecraft:climb_one_cm"},
		{CustomStatFlyOneCm, "minecraft:fly_one_cm"},
		{CustomStatWalkUnderWaterOneCm, "minecraft:walk_under_water_one_cm"},
		{CustomStatAviateOneCm, "minecraft:aviate_one_cm"},
		{CustomStatSwimOneCm, "minecraft:swim_one_cm"},
		{CustomStatJump, "minecraft:jump"},
		{CustomStatDrop, "minecraft:drop"},
		{CustomStatDeaths, "minecraft:deaths"},
		{CustomStatMobKills, "minecraft:mob_kills"},
		{CustomStatPlayerKills, "minecraft:player_kills"},
		{CustomStatFishCaught, "minecraft:fish_caught"},
		{CustomStatTradedWithVillager, "minecraft:traded_with_villager"},
		{CustomStatEatCakeSlice, "minecraft:eat_cake_slice"},
		{CustomStatEnchantItem, "minecraft:enchant_item"},
		{CustomStatSleepInBed, "minecraft:sleep_in_bed"},
		{CustomStatBellRing, "minecraft:bell_ring"},
		{CustomStatRaidTrigger, "minecraft:raid_trigger"},
		{CustomStatRaidWin, "minecraft:raid_win"},
	}
	for _, tc := range cases {
		if id, ok := CustomStatID(tc.name); !ok || id != tc.id {
			t.Fatalf("CustomStatID(%q) = (%d, %v), want %d", tc.name, id, ok, tc.id)
		}
		if name, ok := CustomStatName(tc.id); !ok || name != tc.name {
			t.Fatalf("CustomStatName(%d) = (%q, %v), want %q", tc.id, name, ok, tc.name)
		}
	}
	if _, ok := CustomStatID("minecraft:total_world_time"); ok {
		t.Fatal("未接入的自定义统计不应有映射")
	}
	if _, ok := CustomStatName(2); ok {
		t.Fatal("未接入的自定义统计 ID 不应有映射")
	}
}
