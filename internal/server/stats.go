//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"sort"

	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 玩家统计计数器：原版 ServerStatsCounter 的近似。
//
// 原版把统计存进玩家数据的 stats 表（Stat → int），Player.awardStat 在累加
// 统计的同时把增量加到记分板里匹配的统计准则上；客户端打开统计界面时发送
// Serverbound Client Status（0x0B）action 1，服务端
// （ServerStatsCounter.sendStats）把自上次发送以来变化的条目写进
// Award Statistics（0x03）。gmcs 用会话内的同一个计数器实现这条链路：
//
//   - 计数器按 (minecraft:stat_type 注册表 ID, 条目注册表 ID) 存储，与线上
//     格式一一对应；
//   - 每次累加把键放进 dirty 集合，收到请求时只下发 dirty 条目（与原版
//     “只发送变化值”一致），下发后集合清空；
//   - players.json 按注册名持久化（跨版本可读），见 storedPlayerStats /
//     restorePlayerStats。
//
// 与原版的差异（近似点）：
//   - 已接入 mined/crafted/used/broken/picked_up/dropped/killed/killed_by
//     与 leave_game/play_time 及移动/跳跃/摔落/死亡/丢弃/附魔自定义统计；
//     total_world_time 等其余自定义统计尚未累加，数值恒为 0（不会出现在包里）；
//   - 统计准则的分数仍由 awardPlayerStat 直接累加，不读统计表回填历史，
//     因此“先发生事件、后创建统计准则”不会补算（与 1.60 起的既有做法一致）。
const (
	// statCategoryCustom 是 minecraft:stat_type 的 custom 类别名（原版
	// ScoreboardCriterion 的 custom 统计前缀）。
	statCategoryCustom = "custom"
	// statCategoryBroken/PickedUp/Dropped 是 gmcs 尚未接入事件源、但持久化
	// 与下发格式需要识别的统计类别名。
	statCategoryBroken   = "broken"
	statCategoryPickedUp = "picked_up"
	statCategoryDropped  = "dropped"
)

// statKey 是统计计数器的主键。
type statKey struct {
	category int32
	stat     int32
}

// statDidNotMoveEpsilon 是“没有位移”的判定阈值（原版
// Entity.didNotMove：三个分量都小于 1.0E-5 视为未移动）。
const statDidNotMoveEpsilon = 1.0e-5

// statEyeProbeHalfWidth 是判定“眼睛在水下”时眼睛点探针盒的半宽（方块）。
// 原版用 Entity.isEyeInFluid 读取眼睛所在位置的流体状态，这里用很小的盒
// 避开浮点误差落在方块边界上的情况。
const statEyeProbeHalfWidth = 0.01

// maxPlayerStatEntries 限制单个玩家统计表中的最大条目数，防止异常键导致内存无界增长。
const maxPlayerStatEntries = 16384

// awardStat 累加一条统计并标记为待下发。delta 必须为正（原版
// ServerStatsCounter 的增量只有正值）。
func (s *session) awardStat(category, stat int32, delta int32) {
	if s == nil || delta <= 0 {
		return
	}
	s.statsMu.Lock()
	if s.stats == nil {
		s.stats = make(map[statKey]int32, 16)
	}
	if s.statsDirty == nil {
		s.statsDirty = make(map[statKey]struct{}, 16)
	}
	key := statKey{category: category, stat: stat}
	current, exists := s.stats[key]
	if !exists && len(s.stats) >= maxPlayerStatEntries {
		s.statsMu.Unlock()
		return
	}
	if current > math.MaxInt32-delta {
		s.stats[key] = math.MaxInt32
	} else {
		s.stats[key] = current + delta
	}
	s.statsDirty[key] = struct{}{}
	s.statsMu.Unlock()
}

// awardCustomStat 累加一条 minecraft:custom 统计（stat 是 custom_stat ID）。
func (s *session) awardCustomStat(stat int32, delta int32) {
	s.awardStat(protocol.StatTypeCustom, stat, delta)
}

// awardDistanceStat 把方块位移换算成原版的距离统计（1 格 = 100 厘米）。
// 原版 checkMovementStatistics 用 Math.round(distance * 100)，因此四舍五入
// 后为 0 的位移不记。
func (s *session) awardDistanceStat(stat int32, blocks float64) {
	if blocks <= 0 || math.IsNaN(blocks) || math.IsInf(blocks, 0) {
		return
	}
	cm := math.Round(blocks * 100)
	if cm <= 0 {
		return
	}
	if cm >= math.MaxInt32 {
		s.awardCustomStat(stat, math.MaxInt32)
		return
	}
	s.awardCustomStat(stat, int32(cm))
}

// statValue 返回某条统计的当前值（0 表示未记过）。
func (s *session) statValue(category, stat int32) int32 {
	if s == nil {
		return 0
	}
	s.statsMu.Lock()
	defer s.statsMu.Unlock()
	return s.stats[statKey{category: category, stat: stat}]
}

// drainDirtyStats 取出自上次下发以来新增/变化的统计（按类别、条目 ID 升序，
// 保证同一状态编码出相同字节），并清空 dirty 集合。
func (s *session) drainDirtyStats() []protocol.StatisticEntry {
	s.statsMu.Lock()
	defer s.statsMu.Unlock()
	if len(s.statsDirty) == 0 {
		return nil
	}
	entries := make([]protocol.StatisticEntry, 0, len(s.statsDirty))
	for key := range s.statsDirty {
		entries = append(entries, protocol.StatisticEntry{
			Category: key.category,
			Stat:     key.stat,
			Value:    s.stats[key],
		})
	}
	clear(s.statsDirty)
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].Category != entries[j].Category {
			return entries[i].Category < entries[j].Category
		}
		return entries[i].Stat < entries[j].Stat
	})
	return entries
}

// sendStats 应答“请求统计”（Client Status action 1）：把 dirty 统计写入
// Award Statistics 包。原版 sendStats 只写变化项；gmcs 在没有变化时仍回送
// 一个空表，作为对请求的应答（客户端对空表无副作用）。没有写通道的轻量
// 会话（纯逻辑测试）返回 false。
func (s *session) sendStats() bool {
	if s == nil || (s.writer == nil && s.output == nil) {
		return false
	}
	entries := s.drainDirtyStats()
	s.tryWrite(protocol.EncodeAwardStatistics(entries))
	return true
}

// awardPlayerStat 是一次统计事件的统一入口（原版 Player.awardStat）：先累加
// 统计计数器，再把增量加到所有匹配的统计准则记分项上。object 使用注册表名
// （例如 minecraft:stone / minecraft:zombie / minecraft:walk_one_cm）。
func (s *Server) awardPlayerStat(player *session, category, object string, delta int32) {
	if s == nil || player == nil || player.name == "" || delta == 0 || !isScoreboardStatCategory(category) {
		return
	}
	normObject := normalizeScoreboardLowerTrim(object)
	if normObject == "" {
		return
	}
	if categoryID, ok := statCategoryID(category); ok {
		if stat, ok := statRegistryIDNormalized(categoryID, normObject); ok {
			player.awardStat(categoryID, stat, delta)
		}
	}
	if category == scoreboardStatKilled {
		if normObject == "minecraft:player" {
			player.awardCustomStat(protocol.CustomStatPlayerKills, delta)
		} else {
			player.awardCustomStat(protocol.CustomStatMobKills, delta)
		}
	}
	s.incrementScoreboardCriteria(player.name, scoreboardStatCriterionNormalized(category, normObject), delta)
}

// awardMovementStatistics 按原版 ServerPlayer.checkMovementStatistics 的分类
// 累加移动距离统计（1 格 = 100 厘米）。分类判定与顺序对照原版：
// 游泳 → 眼睛在水下 → 脚在水中 → 可攀爬 → 着地（疾跑/潜行/步行）→ 鞘翅
// 滑翔 → 其余腾空移动。
//
// 近似点：
//   - 原版 isSwimming()（Pose 为游泳）用“在水中且客户端上报疾跑”近似；
//   - 原版最后一个 else 分支把任何非上述状态的腾空位移都记为 fly_one_cm
//     （跳跃弧线与下落也算），gmcs 只在服务端认可的能力飞行
//     （Serverbound Player Abilities 的 flying）时记，避免把跳跃弧线算成
//     飞行距离；
//   - 原版带载具时整段跳过（isPassenger），gmcs 在 handleMove 里已经忽略
//     骑乘玩家的位置包，这里是同一语义的兜底。
func (s *session) awardMovementStatistics(w *world.World, prevX, prevY, prevZ, x, y, z float64) {
	if s == nil || w == nil || s.dead.Load() || s.mountedVehicle.Load() != 0 {
		return
	}
	dx, dy, dz := x-prevX, y-prevY, z-prevZ
	if math.Abs(dx) < statDidNotMoveEpsilon && math.Abs(dy) < statDidNotMoveEpsilon &&
		math.Abs(dz) < statDidNotMoveEpsilon {
		return
	}
	inWater := feetInWater(w, x, y, z)
	sprinting := s.sprintingStatus()
	switch {
	case inWater && sprinting:
		s.awardDistanceStat(protocol.CustomStatSwimOneCm, math.Sqrt(dx*dx+dy*dy+dz*dz))
	case statEyesInWater(w, x, y, z):
		s.awardDistanceStat(protocol.CustomStatWalkUnderWaterOneCm, math.Sqrt(dx*dx+dy*dy+dz*dz))
	case inWater:
		s.awardDistanceStat(protocol.CustomStatWalkOnWaterOneCm, math.Sqrt(dx*dx+dz*dz))
	case feetOnClimbable(w, x, y, z):
		if dy > 0 {
			s.awardDistanceStat(protocol.CustomStatClimbOneCm, dy)
		}
	case s.playerOnGround():
		horizontal := math.Sqrt(dx*dx + dz*dz)
		switch {
		case sprinting:
			s.awardDistanceStat(protocol.CustomStatSprintOneCm, horizontal)
		case s.sneaking:
			s.awardDistanceStat(protocol.CustomStatCrouchOneCm, horizontal)
		default:
			s.awardDistanceStat(protocol.CustomStatWalkOneCm, horizontal)
		}
	case s.elytraGliding.Load():
		s.awardDistanceStat(protocol.CustomStatAviateOneCm, math.Sqrt(dx*dx+dy*dy+dz*dz))
	case s.flying.Load():
		s.awardDistanceStat(protocol.CustomStatFlyOneCm, math.Sqrt(dx*dx+dy*dy+dz*dz))
	}
}

// noteJumpInput 在 Player Input（0x2A）跳跃位的上升沿累加 minecraft:jump。
// 原版 LivingEntity.jumpFromGround 在实体真正从地面起跳时对 ServerPlayer
// 记一次 Stats.JUMP；gmcs 的玩家移动完全由客户端驱动，服务端没有
// jumpFromGround 调用点，因此用“跳跃输入的上升沿 + 客户端上报的 onGround”
// 近似，并在水中/可攀爬方块上忽略（原版那两种情况由游泳/攀爬位移接管，
// 不调用 jumpFromGround）。仅由会话读循环调用。
func (s *session) noteJumpInput(pressed bool) {
	wasPressed := s.jumpInput
	s.jumpInput = pressed
	if !pressed || wasPressed || !s.playerOnGround() || s.dead.Load() {
		return
	}
	if w := s.playerWorld(); w != nil {
		x, y, z, _, _ := s.playerPosition()
		if feetInWater(w, x, y, z) || feetOnClimbable(w, x, y, z) {
			return
		}
	}
	s.awardCustomStat(protocol.CustomStatJump, 1)
}

// statEyesInWater 报告玩家眼睛是否在水下（原版
// Entity.isEyeInFluid(FluidTags.WATER)）：以站立/当前姿态的眼睛高度做一个
// 极小的探针盒，命中水体即算水下。
func statEyesInWater(w *world.World, x, y, z float64) bool {
	eyeY := y + playerEyeHeight
	return boxInWater(w, world.Box{
		MinX: x - statEyeProbeHalfWidth, MinY: eyeY - statEyeProbeHalfWidth, MinZ: z - statEyeProbeHalfWidth,
		MaxX: x + statEyeProbeHalfWidth, MaxY: eyeY + statEyeProbeHalfWidth, MaxZ: z + statEyeProbeHalfWidth,
	})
}

// statCategoryName 返回统计类别名（minecraft:stat_type 的注册名去掉命名空间）。
func statCategoryName(category int32) (string, bool) {
	switch category {
	case protocol.StatTypeMined:
		return scoreboardStatMined, true
	case protocol.StatTypeCrafted:
		return scoreboardStatCrafted, true
	case protocol.StatTypeUsed:
		return scoreboardStatUsed, true
	case protocol.StatTypeBroken:
		return statCategoryBroken, true
	case protocol.StatTypePickedUp:
		return statCategoryPickedUp, true
	case protocol.StatTypeDropped:
		return statCategoryDropped, true
	case protocol.StatTypeKilled:
		return scoreboardStatKilled, true
	case protocol.StatTypeKilledBy:
		return scoreboardStatKilledBy, true
	case protocol.StatTypeCustom:
		return statCategoryCustom, true
	}
	return "", false
}

// statCategoryID 是 statCategoryName 的逆映射。
func statCategoryID(category string) (int32, bool) {
	switch category {
	case scoreboardStatMined:
		return protocol.StatTypeMined, true
	case scoreboardStatCrafted:
		return protocol.StatTypeCrafted, true
	case scoreboardStatUsed:
		return protocol.StatTypeUsed, true
	case statCategoryBroken:
		return protocol.StatTypeBroken, true
	case statCategoryPickedUp:
		return protocol.StatTypePickedUp, true
	case statCategoryDropped:
		return protocol.StatTypeDropped, true
	case scoreboardStatKilled:
		return protocol.StatTypeKilled, true
	case scoreboardStatKilledBy:
		return protocol.StatTypeKilledBy, true
	case statCategoryCustom:
		return protocol.StatTypeCustom, true
	}
	return 0, false
}

// statCategoryRegistryName 返回统计类别对应的静态注册表名；custom 统计来自
// minecraft:custom_stat（数据包注册表，不在静态表中）返回 false。
func statCategoryRegistryName(category int32) (string, bool) {
	switch category {
	case protocol.StatTypeMined:
		return "minecraft:block", true
	case protocol.StatTypeCrafted, protocol.StatTypeUsed, protocol.StatTypeBroken,
		protocol.StatTypePickedUp, protocol.StatTypeDropped:
		return "minecraft:item", true
	case protocol.StatTypeKilled, protocol.StatTypeKilledBy:
		return "minecraft:entity_type", true
	}
	return "", false
}

// statRegistryID 把注册名解析成该统计类别下的注册表 ID。
func statRegistryID(category int32, name string) (int32, bool) {
	return statRegistryIDNormalized(category, normalizeScoreboardLowerTrim(name))
}

func statRegistryIDNormalized(category int32, name string) (int32, bool) {
	if name == "" {
		return 0, false
	}
	if category == protocol.StatTypeCustom {
		return protocol.CustomStatID(name)
	}
	// 物品类统计使用 registry.ItemIDs（minecraft:item 注册表），不能走
	// StaticEntryIDs：后者只包含 block/entity_type/menu 等静态内置表，
	// 没有 minecraft:item，曾导致 crafted/used/broken/picked_up/dropped 统计
	// 始终无法落到客户端注册表 ID。
	switch category {
	case protocol.StatTypeCrafted, protocol.StatTypeUsed, protocol.StatTypeBroken,
		protocol.StatTypePickedUp, protocol.StatTypeDropped:
		if id, err := registry.ItemID(name); err == nil {
			return id, true
		}
		return 0, false
	}
	registryName, ok := statCategoryRegistryName(category)
	if !ok {
		return 0, false
	}
	return registry.StaticEntryID(registryName, name)
}

// statRegistryName 把统计类别下的注册表 ID 解析成注册名。
func statRegistryName(category int32, stat int32) (string, bool) {
	if category == protocol.StatTypeCustom {
		return protocol.CustomStatName(stat)
	}
	switch category {
	case protocol.StatTypeCrafted, protocol.StatTypeUsed, protocol.StatTypeBroken,
		protocol.StatTypePickedUp, protocol.StatTypeDropped:
		return registry.ItemName(stat)
	}
	registryName, ok := statCategoryRegistryName(category)
	if !ok {
		return "", false
	}
	return registry.StaticEntryName(registryName, stat)
}

// storedStat 是统计计数器的持久化条目。按注册名而不是注册表 ID 保存：
// 原版数值 ID 会随版本变化（方块/物品/实体类型注册表每次更新都会插入新条目），
// 按名保存才能像 players.json 的其他字段一样跨版本读取。
type storedStat struct {
	// Category 是统计类别名（mined/crafted/used/broken/picked_up/dropped/
	// killed/killed_by/custom）。
	Category string `json:"category"`
	// Stat 是注册名（minecraft:stone / minecraft:zombie /
	// minecraft:walk_one_cm）。
	Stat string `json:"stat"`
	// Value 是该统计的当前值。
	Value int32 `json:"value"`
}

// storedPlayerStats 把统计计数器转成持久化条目；无法映回注册名的键（例如
// 数据包重载后已删除的方块、未接入的自定义统计）跳过。
func storedPlayerStats(player *session) []storedStat {
	if player == nil {
		return nil
	}
	player.statsMu.Lock()
	defer player.statsMu.Unlock()
	if len(player.stats) == 0 {
		return nil
	}
	out := make([]storedStat, 0, len(player.stats))
	for key, value := range player.stats {
		if value <= 0 {
			continue
		}
		category, ok := statCategoryName(key.category)
		if !ok {
			continue
		}
		name, ok := statRegistryName(key.category, key.stat)
		if !ok {
			continue
		}
		out = append(out, storedStat{Category: category, Stat: name, Value: value})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Category != out[j].Category {
			return out[i].Category < out[j].Category
		}
		return out[i].Stat < out[j].Stat
	})
	return out
}

// restorePlayerStats 恢复持久化统计（注册名 → 注册表 ID）。未知类别/条目
// （其他版本新增或已删除）跳过；恢复的条目全部标记为待下发，使客户端首次
// 请求统计时拿到完整快照。
func (s *session) restorePlayerStats(records []storedStat) {
	if s == nil {
		return
	}
	for _, record := range records {
		if record.Value <= 0 {
			continue
		}
		category, ok := statCategoryID(record.Category)
		if !ok {
			continue
		}
		stat, ok := statRegistryID(category, record.Stat)
		if !ok {
			continue
		}
		s.awardStat(category, stat, record.Value)
	}
}
