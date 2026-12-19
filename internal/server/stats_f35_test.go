//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"encoding/json"
	"net"
	"strings"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 本文件覆盖 F35 统计残差的落地测试：移动/跳跃/摔落/死亡统计累加、
// 统计计数器与统计准则记分项的同步、Award Statistics（0x03）的应答与
// 按注册名的持久化恢复。
//
// 原版依据：
//   - ServerPlayer.checkMovementStatistics 按 游泳/水下/水面/可攀爬/着地/
//     滑翔/腾空 分类累加 *_one_cm 自定义统计；
//   - LivingEntity.jumpFromGround 对 ServerPlayer 记 Stats.JUMP；
//   - ServerPlayer 落地时按 fallDistance 记 Stats.FALL_ONE_CM；
//   - ServerPlayer.die 记 Stats.DEATHS；
//   - Player.awardStat 同时把增量加到匹配的统计准则记分项；
//   - ServerStatsCounter.sendStats 应答 Client Status action 1，只发变化项。
// 近似点写在 internal/server/stats.go 与 internal/protocol/stats.go 的注释里。

// f35StatsNewPlayer 在测试场地准备一名未连接（离线）会话：地面顶面在
// groundTop，玩家脚部站在地面上。
func f35StatsNewPlayer(t *testing.T, instance *Server, name string, id byte, x, z int, groundTop float64) *session {
	t.Helper()
	player := newOfflineTestSession(t, instance, name, id, nil)
	player.setPlayerPosition(float64(x)+0.5, groundTop, float64(z)+0.5, 0, 0)
	player.setPlayerOnGround(true)
	return player
}

// f35StatsCustom 返回自定义统计当前值。
func f35StatsCustom(player *session, stat int32) int32 {
	return player.statValue(protocol.StatTypeCustom, stat)
}

// TestF35StatsMovementDistances 验证移动距离统计的分类与厘米换算：步行/
// 疾跑/潜行/水面/水下/游泳/攀爬/飞行/滑翔各自累加到对应 *_one_cm，
// 未移动与骑乘（原版 isPassenger）不累加。
func TestF35StatsMovementDistances(t *testing.T) {
	instance := newHopperTestServer(t)
	groundY := hopperTestPad(t, instance, 8, 8, 8)
	groundTop := float64(groundY + 1)
	w := instance.testWorld()
	player := f35StatsNewPlayer(t, instance, "F35MoveStats", 61, 8, 8, groundTop)

	// 步行：+1 格水平位移 = 100 厘米。
	player.awardMovementStatistics(w, 8.5, groundTop, 8.5, 9.5, groundTop, 8.5)
	if got := f35StatsCustom(player, protocol.CustomStatWalkOneCm); got != 100 {
		t.Fatalf("walk_one_cm = %d, want 100", got)
	}
	// 疾跑：潜行/疾跑状态互斥，只累加 sprint_one_cm。
	player.setSprinting(true)
	player.awardMovementStatistics(w, 8.5, groundTop, 8.5, 9.0, groundTop, 8.5)
	if got := f35StatsCustom(player, protocol.CustomStatSprintOneCm); got != 50 {
		t.Fatalf("sprint_one_cm = %d, want 50", got)
	}
	if got := f35StatsCustom(player, protocol.CustomStatWalkOneCm); got != 100 {
		t.Fatalf("疾跑不应再累加 walk_one_cm，得到 %d", got)
	}
	// 潜行。
	player.setSprinting(false)
	player.sneaking = true
	player.awardMovementStatistics(w, 8.5, groundTop, 8.5, 8.75, groundTop, 8.5)
	if got := f35StatsCustom(player, protocol.CustomStatCrouchOneCm); got != 25 {
		t.Fatalf("crouch_one_cm = %d, want 25", got)
	}
	player.sneaking = false

	// 未移动：原版 didNotMove（三个分量都小于 1e-5）不记。
	before := f35StatsCustom(player, protocol.CustomStatWalkOneCm)
	player.awardMovementStatistics(w, 8.5, groundTop, 8.5, 8.5, groundTop, 8.5)
	if got := f35StatsCustom(player, protocol.CustomStatWalkOneCm); got != before {
		t.Fatalf("未移动时 walk_one_cm = %d, want %d", got, before)
	}

	// 骑乘：原版 checkMovementStatistics 在 isPassenger 时整段跳过。
	player.mountedVehicle.Store(4242)
	player.awardMovementStatistics(w, 8.5, groundTop, 8.5, 9.5, groundTop, 8.5)
	if got := f35StatsCustom(player, protocol.CustomStatWalkOneCm); got != before {
		t.Fatalf("骑乘时 walk_one_cm = %d, want %d", got, before)
	}
	player.mountedVehicle.Store(0)

	// 水面移动：脚在水中、眼睛在水面之上 → walk_on_water_one_cm（水平位移）。
	placeBlockAt(t, instance, 8, groundY+1, 8, "minecraft:water")
	player.awardMovementStatistics(w, 8.5, groundTop, 8.5, 8.9, groundTop, 8.5)
	if got := f35StatsCustom(player, protocol.CustomStatWalkOnWaterOneCm); got != 40 {
		t.Fatalf("walk_on_water_one_cm = %d, want 40", got)
	}
	// 眼睛也在水下 → walk_under_water_one_cm（三维位移）。
	placeBlockAt(t, instance, 8, groundY+2, 8, "minecraft:water")
	player.awardMovementStatistics(w, 8.5, groundTop, 8.5, 8.9, groundTop, 8.5)
	if got := f35StatsCustom(player, protocol.CustomStatWalkUnderWaterOneCm); got != 40 {
		t.Fatalf("walk_under_water_one_cm = %d, want 40", got)
	}
	if got := f35StatsCustom(player, protocol.CustomStatWalkOnWaterOneCm); got != 40 {
		t.Fatalf("水下移动不应再累加 walk_on_water_one_cm，得到 %d", got)
	}
	// 游泳（原版 isSwimming，这里以“在水中且疾跑”近似）→ swim_one_cm。
	player.setSprinting(true)
	player.awardMovementStatistics(w, 8.5, groundTop, 8.5, 8.9, groundTop, 8.5)
	if got := f35StatsCustom(player, protocol.CustomStatSwimOneCm); got != 40 {
		t.Fatalf("swim_one_cm = %d, want 40", got)
	}
	player.setSprinting(false)
	w.SetBlock(8, groundY+1, 8, world.AirBlock)
	w.SetBlock(8, groundY+2, 8, world.AirBlock)

	// 可攀爬方块上的上升 → climb_one_cm（只记上升分量）。
	placeBlockAt(t, instance, 8, groundY+1, 8, "minecraft:ladder")
	player.setPlayerOnGround(false)
	player.awardMovementStatistics(w, 8.5, groundTop, 8.5, 8.5, groundTop+0.5, 8.5)
	if got := f35StatsCustom(player, protocol.CustomStatClimbOneCm); got != 50 {
		t.Fatalf("climb_one_cm = %d, want 50", got)
	}
	// 可攀爬方块上的水平位移不记 climb（原版只在 dy > 0 时记）。
	player.awardMovementStatistics(w, 8.5, groundTop, 8.5, 9.5, groundTop, 8.5)
	if got := f35StatsCustom(player, protocol.CustomStatClimbOneCm); got != 50 {
		t.Fatalf("水平攀爬位移后 climb_one_cm = %d, want 50", got)
	}
	w.SetBlock(8, groundY+1, 8, world.AirBlock)

	// 能力飞行（原版 else 分支的近似）→ fly_one_cm（三维位移，纯水平 1 格）。
	player.flying.Store(true)
	player.awardMovementStatistics(w, 8.5, groundTop, 8.5, 9.5, groundTop, 8.5)
	if got := f35StatsCustom(player, protocol.CustomStatFlyOneCm); got != 100 {
		t.Fatalf("fly_one_cm = %d, want 100", got)
	}
	// 鞘翅滑翔 → aviate_one_cm；滑翔优先于能力飞行分支。
	player.elytraGliding.Store(true)
	player.awardMovementStatistics(w, 8.5, groundTop, 8.5, 9.5, groundTop, 8.5)
	if got := f35StatsCustom(player, protocol.CustomStatAviateOneCm); got != 100 {
		t.Fatalf("aviate_one_cm = %d, want 100", got)
	}
	if got := f35StatsCustom(player, protocol.CustomStatFlyOneCm); got != 100 {
		t.Fatalf("滑翔不应累加 fly_one_cm，得到 %d", got)
	}
	player.elytraGliding.Store(false)
	player.flying.Store(false)

	// 全部统计都应进入待下发集合（原版 sendStats 只写变化项）。
	if len(player.drainDirtyStats()) == 0 {
		t.Fatal("移动统计没有标记为待下发")
	}
}

// TestF35StatsJumpInputRisingEdge 验证跳跃统计只在跳跃输入的上升沿、且客户端
// 上报着地时累加；按住不放与悬空中的输入不重复计入。
// 原版依据：LivingEntity.jumpFromGround 对 ServerPlayer 记 Stats.JUMP。
func TestF35StatsJumpInputRisingEdge(t *testing.T) {
	instance := newHopperTestServer(t)
	groundY := hopperTestPad(t, instance, 12, 12, 6)
	player := f35StatsNewPlayer(t, instance, "F35Jump", 62, 12, 12, float64(groundY+1))

	player.noteJumpInput(true)
	if got := f35StatsCustom(player, protocol.CustomStatJump); got != 1 {
		t.Fatalf("jump = %d, want 1", got)
	}
	player.noteJumpInput(true) // 按住不放：不再累加
	if got := f35StatsCustom(player, protocol.CustomStatJump); got != 1 {
		t.Fatalf("按住跳跃输入时 jump = %d, want 1", got)
	}
	player.noteJumpInput(false)
	player.noteJumpInput(true)
	if got := f35StatsCustom(player, protocol.CustomStatJump); got != 2 {
		t.Fatalf("第二次起跳后 jump = %d, want 2", got)
	}
	// 悬空（客户端上报未着地）时的跳跃输入不计入。
	player.noteJumpInput(false)
	player.setPlayerOnGround(false)
	player.noteJumpInput(true)
	if got := f35StatsCustom(player, protocol.CustomStatJump); got != 2 {
		t.Fatalf("悬空跳跃输入后 jump = %d, want 2", got)
	}
}

// TestF35StatsFallDistanceOnLanding 验证落地时按整段落差累加 fall_one_cm。
// 原版依据：ServerPlayer 落地时按 Entity.fallDistance 记 Stats.FALL_ONE_CM；
// gmcs 用 updateFallState 的 fallStartY-top 近似（只在方块落地分支记）。
func TestF35StatsFallDistanceOnLanding(t *testing.T) {
	instance := newHopperTestServer(t)
	groundY := hopperTestPad(t, instance, 16, 16, 24)
	groundTop := float64(groundY + 1)
	w := instance.testWorld()
	player := f35StatsNewPlayer(t, instance, "F35Fall", 63, 16, 16, groundTop)

	player.resetFallState()
	player.updateFallState(w, 16.5, groundTop+10, 16.5) // 开始下落
	player.updateFallState(w, 16.5, groundTop, 16.5)    // 落地
	if got := f35StatsCustom(player, protocol.CustomStatFallOneCm); got != 1000 {
		t.Fatalf("fall_one_cm = %d, want 1000", got)
	}
	// 已经在地面：再次调用同一位置的落地分支不应重复累加。
	player.updateFallState(w, 16.5, groundTop, 16.5)
	if got := f35StatsCustom(player, protocol.CustomStatFallOneCm); got != 1000 {
		t.Fatalf("重复落地后 fall_one_cm = %d, want 1000", got)
	}
}

// TestF35StatsDeathCounter 验证玩家死亡时累加自定义统计 deaths。
// 原版依据：ServerPlayer.die 记 Stats.DEATHS。
func TestF35StatsDeathCounter(t *testing.T) {
	instance := newHopperTestServer(t)
	groundY := hopperTestPad(t, instance, 20, 20, 6)
	player := f35StatsNewPlayer(t, instance, "F35Deaths", 64, 20, 20, float64(groundY+1))

	if !instance.damagePlayer(player, 1000, "test source", 0, 0, nil) {
		t.Fatal("致命伤害没有生效")
	}
	if !player.isDead() {
		t.Fatal("玩家未进入死亡状态")
	}
	if got := f35StatsCustom(player, protocol.CustomStatDeaths); got != 1 {
		t.Fatalf("deaths = %d, want 1", got)
	}
}

// TestF35StatsAwardFeedsCounterAndScoreboard 验证统计事件统一入口同时累加
// 统计计数器（下发/持久化的数据源）与匹配的统计准则记分项。
// 原版依据：Player.awardStat 先 stats.increment，再
// Scoreboard.forAllObjectives(stat, ...) 加分。
func TestF35StatsAwardFeedsCounterAndScoreboard(t *testing.T) {
	instance := newHopperTestServer(t)
	groundY := hopperTestPad(t, instance, 24, 24, 6)
	player := f35StatsNewPlayer(t, instance, "F35Award", 65, 24, 24, float64(groundY+1))
	f28ScoreAddObjective(t, instance, "killedZombie", "minecraft:killed.minecraft:zombie")

	instance.awardPlayerStat(player, scoreboardStatKilled, "minecraft:zombie", 1)

	zombieID, ok := registry.StaticEntryID("minecraft:entity_type", "minecraft:zombie")
	if !ok {
		t.Fatal("缺少 minecraft:zombie 实体类型")
	}
	if got := player.statValue(protocol.StatTypeKilled, zombieID); got != 1 {
		t.Fatalf("killed.minecraft:zombie 统计 = %d, want 1", got)
	}
	if got := f28ScoreValue(instance, "killedZombie", player.name); got != 1 {
		t.Fatalf("killed 准则分数 = %d, want 1", got)
	}
	// 未知注册名只影响记分准则，不应写入统计计数器（没有可下发的 ID）。
	instance.awardPlayerStat(player, scoreboardStatKilled, "minecraft:not_a_mob", 1)
	if got := player.statValue(protocol.StatTypeKilled, 0); got != 0 {
		t.Fatalf("未知实体的统计值为 %d, want 0", got)
	}
}

// TestF35StatsPersistByName 验证统计按注册名持久化并在新会话恢复：
// players.json 记录里是注册名而不是注册表 ID（跨版本可读），无法解析的
// 条目被跳过。
func TestF35StatsPersistByName(t *testing.T) {
	instance := newHopperTestServer(t)
	groundY := hopperTestPad(t, instance, 28, 28, 6)
	player := f35StatsNewPlayer(t, instance, "F35Persist", 66, 28, 28, float64(groundY+1))
	stoneID, ok := registry.StaticEntryID("minecraft:block", "minecraft:stone")
	if !ok {
		t.Fatal("缺少 minecraft:stone 方块")
	}
	instance.awardPlayerStat(player, scoreboardStatMined, "minecraft:stone", 3)
	player.awardCustomStat(protocol.CustomStatWalkOneCm, 1250)

	records := storedPlayerStats(player)
	if len(records) != 2 {
		t.Fatalf("持久化条目数 = %d, want 2（%+v）", len(records), records)
	}
	if records[0].Category != statCategoryCustom || records[0].Stat != "minecraft:walk_one_cm" || records[0].Value != 1250 {
		t.Fatalf("自定义统计记录 = %+v, want custom/minecraft:walk_one_cm/1250", records[0])
	}
	if records[1].Category != scoreboardStatMined || records[1].Stat != "minecraft:stone" || records[1].Value != 3 {
		t.Fatalf("方块统计记录 = %+v, want mined/minecraft:stone/3", records[1])
	}

	// 记录写进 players.json 的 stats 字段（按注册名的 JSON）。
	record := playerRecordFromSession(player)
	encoded, err := json.Marshal(record)
	if err != nil {
		t.Fatalf("序列化玩家记录失败：%v", err)
	}
	if !strings.Contains(string(encoded), `"stats":[{"category":"custom","stat":"minecraft:walk_one_cm","value":1250}`) {
		t.Fatalf("players.json 记录缺少按名保存的统计：%s", encoded)
	}

	// 新会话恢复：统计值按注册名解析回注册表 ID，并标记为待下发。
	restored := newOfflineTestSession(t, instance, "F35PersistRestored", 67, nil)
	restored.restorePlayerStats(append(records, storedStat{Category: "custom", Stat: "minecraft:total_world_time", Value: 7}))
	if got := restored.statValue(protocol.StatTypeMined, stoneID); got != 3 {
		t.Fatalf("恢复后 mined.minecraft:stone = %d, want 3", got)
	}
	if got := f35StatsCustom(restored, protocol.CustomStatWalkOneCm); got != 1250 {
		t.Fatalf("恢复后 walk_one_cm = %d, want 1250", got)
	}
	if entries := restored.drainDirtyStats(); len(entries) != 2 {
		t.Fatalf("恢复后待下发条目数 = %d, want 2（未接入的 total_world_time 必须被跳过）", len(entries))
	}
}

// f35StatsSendClientCommand 发送 Client Status（0x0B）指定 action。
func f35StatsSendClientCommand(t *testing.T, conn net.Conn, action int32) {
	t.Helper()
	packet := protocol.AppendVarInt(nil, protocol.PlayServerboundPacketIDClientCommand)
	packet = protocol.AppendVarInt(packet, action)
	if err := protocol.WritePacketWithCompression(conn, packet, compressionThreshold); err != nil {
		t.Fatal(err)
	}
}

// f35StatsDecodeAwardStatistics 解析 Award Statistics（0x03）负载。
func f35StatsDecodeAwardStatistics(t *testing.T, payload []byte) []protocol.StatisticEntry {
	t.Helper()
	packetID, offset, err := protocol.DecodeVarInt(payload)
	if err != nil {
		t.Fatalf("解析包 ID 失败：%v", err)
	}
	if packetID != protocol.PlayPacketIDAwardStatistics {
		t.Fatalf("包 ID = %#x, want %#x", packetID, protocol.PlayPacketIDAwardStatistics)
	}
	count, n, err := protocol.DecodeVarInt(payload[offset:])
	if err != nil {
		t.Fatalf("解析统计条目数失败：%v", err)
	}
	offset += n
	entries := make([]protocol.StatisticEntry, 0, count)
	for i := int32(0); i < count; i++ {
		category, n, err := protocol.DecodeVarInt(payload[offset:])
		if err != nil {
			t.Fatalf("解析第 %d 条的类别失败：%v", i, err)
		}
		offset += n
		stat, n, err := protocol.DecodeVarInt(payload[offset:])
		if err != nil {
			t.Fatalf("解析第 %d 条的条目 ID 失败：%v", i, err)
		}
		offset += n
		value, n, err := protocol.DecodeVarInt(payload[offset:])
		if err != nil {
			t.Fatalf("解析第 %d 条的数值失败：%v", i, err)
		}
		offset += n
		entries = append(entries, protocol.StatisticEntry{Category: category, Stat: stat, Value: value})
	}
	if offset != len(payload) {
		t.Fatalf("Award Statistics 有 %d 字节多余负载", len(payload)-offset)
	}
	return entries
}

// TestF35StatsRequestStatisticsResponds 验证 serverbound Client Status（0x0B）
// action 1（请求统计）会收到 Award Statistics（0x03）应答，且第二次请求只
// 发送期间变化的条目（原版“只发送变化值”）。
func TestF35StatsRequestStatisticsResponds(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "F35StatsRequest")
	defer conn.Close()
	player := findSession(t, instance, "F35StatsRequest")
	processBarrier(t, conn)

	player.awardCustomStat(protocol.CustomStatWalkOneCm, 250)
	player.awardCustomStat(protocol.CustomStatDeaths, 2)

	f35StatsSendClientCommand(t, conn, 1)
	entries := f35StatsDecodeAwardStatistics(t, expectPlayPacket(t, conn, protocol.PlayPacketIDAwardStatistics))
	if len(entries) != 2 {
		t.Fatalf("首次应答条目数 = %d, want 2（%+v）", len(entries), entries)
	}
	// 编码按 (stat_type, stat_id) 排序；walk_one_cm(6) 在 deaths(31) 前。
	if entries[0] != (protocol.StatisticEntry{
		Category: protocol.StatTypeCustom, Stat: protocol.CustomStatWalkOneCm, Value: 250,
	}) || entries[1] != (protocol.StatisticEntry{
		Category: protocol.StatTypeCustom, Stat: protocol.CustomStatDeaths, Value: 2,
	}) {
		t.Fatalf("首次应答条目 = %+v, want walk_one_cm=250 与 deaths=2 按 stat id 升序", entries)
	}

	// 没有新变化：应答为空表（dirty 已清空）。
	f35StatsSendClientCommand(t, conn, 1)
	if entries := f35StatsDecodeAwardStatistics(t, expectPlayPacket(t, conn,
		protocol.PlayPacketIDAwardStatistics)); len(entries) != 0 {
		t.Fatalf("无变化时报文条目 = %+v, want 空表", entries)
	}

	// 再次累加后只下发变化项。
	player.awardCustomStat(protocol.CustomStatJump, 1)
	f35StatsSendClientCommand(t, conn, 1)
	entries = f35StatsDecodeAwardStatistics(t, expectPlayPacket(t, conn, protocol.PlayPacketIDAwardStatistics))
	if len(entries) != 1 || entries[0].Stat != protocol.CustomStatJump || entries[0].Value != 1 {
		t.Fatalf("增量应答 = %+v, want 只有 jump=1", entries)
	}
}

// TestF35StatsSendStatsWithoutWriter 验证没有写通道的轻量会话不会 panic，
// 且统计不会被误清空（sendStats 返回 false 时保留待下发状态）。
func TestF35StatsSendStatsWithoutWriter(t *testing.T) {
	instance := newHopperTestServer(t)
	player := &session{server: instance, name: "F35NoWriter"}
	player.awardCustomStat(protocol.CustomStatWalkOneCm, 100)
	if player.sendStats() {
		t.Fatal("没有写通道的会话不应报告发送成功")
	}
	if got := f35StatsCustom(player, protocol.CustomStatWalkOneCm); got != 100 {
		t.Fatalf("统计值 = %d, want 100", got)
	}
	buffer := &bytes.Buffer{}
	setSessionWriter(player, buffer)
	if !player.sendStats() {
		t.Fatal("有写通道后应发送成功")
	}
	if buffer.Len() == 0 {
		t.Fatal("Award Statistics 没有写入缓冲")
	}
}
