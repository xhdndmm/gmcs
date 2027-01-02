//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package protocol

// 1.21.11（协议 774）clientbound Play 0x03 Award Statistics
// （minecraft:award_stats）的编码。
//
// 布局（对照官方 ClientboundAwardStatsPacket 的 StreamCodec）：
//
//	VarInt count
//	每个条目：
//	  VarInt 统计类别——minecraft:stat_type 注册表 ID（见 StatType*）
//	  VarInt 统计条目——该类别对应注册表的 ID
//	  VarInt 数值——原版 setValue 的绝对值（不是本次增量）
//
// 类别对应的注册表（官方数据）：mined→minecraft:block、crafted/used/
// broken/picked_up/dropped→minecraft:item、killed/killed_by→
// minecraft:entity_type、custom→minecraft:custom_stat。
//
// 该包只在客户端发送 Serverbound Client Status（0x0B）action 1（请求统计，
// 打开统计界面时发出）后发送；原版 ServerGamePacketListenerImpl 的
// REQUEST_STATS 分支调用 ServerStatsCounter.sendStats，只写自上次发送以来
// 变化的条目。gmcs 的发送路径见 internal/server/stats.go。
const (
	// PlayPacketIDAwardStatistics 是 Award Statistics（clientbound）包 ID。
	PlayPacketIDAwardStatistics = 0x03

	// StatType* 是 minecraft:stat_type 注册表的条目 ID（原版 Stats 的静态
	// 注册顺序）。
	StatTypeMined    int32 = 0 // minecraft:mined
	StatTypeCrafted  int32 = 1 // minecraft:crafted
	StatTypeUsed     int32 = 2 // minecraft:used
	StatTypeBroken   int32 = 3 // minecraft:broken
	StatTypePickedUp int32 = 4 // minecraft:picked_up
	StatTypeDropped  int32 = 5 // minecraft:dropped
	StatTypeKilled   int32 = 6 // minecraft:killed
	StatTypeKilledBy int32 = 7 // minecraft:killed_by
	StatTypeCustom   int32 = 8 // minecraft:custom

	// CustomStat* 是 minecraft:custom_stat 注册表条目 ID 中 gmcs 实际累加的
	// 子集（时间/距离/跳跃/死亡/丢弃/附魔/离开）。其余原版自定义统计
	// （total_world_time 等）尚未接入，收发两端都不会出现这些 ID。
	CustomStatLeaveGame           int32 = 0
	CustomStatPlayTime            int32 = 1
	CustomStatWalkOneCm           int32 = 6
	CustomStatCrouchOneCm         int32 = 7
	CustomStatSprintOneCm         int32 = 8
	CustomStatWalkOnWaterOneCm    int32 = 9
	CustomStatFallOneCm           int32 = 10
	CustomStatClimbOneCm          int32 = 11
	CustomStatFlyOneCm            int32 = 12
	CustomStatWalkUnderWaterOneCm int32 = 13
	CustomStatAviateOneCm         int32 = 19
	CustomStatSwimOneCm           int32 = 20
	CustomStatJump                int32 = 22
	CustomStatDrop                int32 = 23
	CustomStatDeaths              int32 = 31
	CustomStatMobKills            int32 = 32
	CustomStatPlayerKills         int32 = 34
	CustomStatFishCaught          int32 = 35
	CustomStatTradedWithVillager  int32 = 37
	CustomStatEatCakeSlice        int32 = 38
	CustomStatEnchantItem         int32 = 54
	CustomStatSleepInBed          int32 = 59
	CustomStatBellRing            int32 = 70
	CustomStatRaidTrigger         int32 = 71
	CustomStatRaidWin             int32 = 72
)

// customStatEntries 是已接入的自定义统计（注册表 ID → 资源位置），用于
// players.json 的按名持久化与回归测试；ID 全部引用上面的常量，避免与线上
// 编码不一致。
var customStatEntries = []struct {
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

var (
	r1901CustomStatIDByName = func() map[string]int32 {
		m := make(map[string]int32, len(customStatEntries))
		for _, entry := range customStatEntries {
			m[entry.name] = entry.id
		}
		return m
	}()
	r1901CustomStatNameByID = func() [CustomStatRaidWin + 1]string {
		var tbl [CustomStatRaidWin + 1]string
		for _, entry := range customStatEntries {
			if entry.id >= 0 && int(entry.id) < len(tbl) {
				tbl[entry.id] = entry.name
			}
		}
		return tbl
	}()
)

// CustomStatID 返回自定义统计资源位置对应的 minecraft:custom_stat 注册表 ID。
func CustomStatID(name string) (int32, bool) {
	id, ok := r1901CustomStatIDByName[name]
	return id, ok
}

// CustomStatName 返回 minecraft:custom_stat 注册表 ID 对应的资源位置。
func CustomStatName(id int32) (string, bool) {
	if uint32(id) >= uint32(len(r1901CustomStatNameByID)) {
		return "", false
	}
	name := r1901CustomStatNameByID[id]
	if name == "" {
		return "", false
	}
	return name, true
}

// StatisticEntry 是 Award Statistics 的一个条目。
type StatisticEntry struct {
	// Category 是 minecraft:stat_type 注册表 ID。
	Category int32
	// Stat 是类别对应注册表（block/item/entity_type/custom_stat）的条目 ID。
	Stat int32
	// Value 是该统计的当前值。
	Value int32
}

// EncodeAwardStatistics 编码 Award Statistics（0x03）包。entries 为空时
// 写入 count=0 的空表（对客户端无副作用，仅作为请求的应答）。
func EncodeAwardStatistics(entries []StatisticEntry) []byte {
	size := 1 + varIntLen(int32(len(entries)))
	for i := range entries {
		entry := &entries[i]
		size += varIntLen(entry.Category) + varIntLen(entry.Stat) + varIntLen(entry.Value)
	}
	packet := make([]byte, size)
	packet[0] = PlayPacketIDAwardStatistics
	off := r1501PutVarInt(packet, 1, int32(len(entries)))
	for i := range entries {
		entry := &entries[i]
		off = r1501PutVarInt(packet, off, entry.Category)
		off = r1501PutVarInt(packet, off, entry.Stat)
		off = r1501PutVarInt(packet, off, entry.Value)
	}
	return packet
}
