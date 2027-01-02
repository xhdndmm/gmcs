//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"strings"

	"gmcs/internal/protocol"
	"gmcs/internal/registry"
)

// 记分板自动计分：1.21.11 ServerPlayer.tick 会持续把 health/food/air/armor/
// xp/level 写回对应 criteria 的记分项；死亡/击杀分别累加 deathCount、
// playerKillCount 与 totalKillCount。这里实现其中服务器可观察且常用的子集。
//
// totalKillCount 覆盖玩家近战、横扫与箭矢击杀；环境/生物击杀不计入。
//
// 统计 criteria（原版 Stats）使用 minecraft:<类别>.<注册表名> 形式，例如
// minecraft:mined.minecraft:stone、minecraft:used.minecraft:cooked_beef、
// minecraft:crafted.minecraft:stick、minecraft:killed.minecraft:zombie 与
// minecraft:killed_by.minecraft:zombie。gmcs 不单独维护原版 Stats 表：事件
// 发生时直接累加匹配准则的分数（与 deathCount/totalKillCount 的既有做法
// 一致），因此事件发生后才创建的统计记分项不会补算历史统计；这是本实现的
// 近似点，原版 Stats 会持久化并在创建准则时读取累计值。

// 记分板统计 criteria 的类别（1.21.11 ScoreboardCriterion 的统计准则
// 命名空间；只实现本轮接入事件源的五类）。
const (
	scoreboardStatMined    = "mined"
	scoreboardStatCrafted  = "crafted"
	scoreboardStatUsed     = "used"
	scoreboardStatBroken   = statCategoryBroken
	scoreboardStatPickedUp = statCategoryPickedUp
	scoreboardStatDropped  = statCategoryDropped
	scoreboardStatKilled   = "killed"
	scoreboardStatKilledBy = "killed_by"
)

// isScoreboardStatCategory 报告类别是否属于已接入的统计 criteria。
func isScoreboardStatCategory(category string) bool {
	switch category {
	case scoreboardStatMined, scoreboardStatCrafted, scoreboardStatUsed,
		scoreboardStatBroken, scoreboardStatPickedUp, scoreboardStatDropped,
		scoreboardStatKilled, scoreboardStatKilledBy:
		return true
	default:
		return false
	}
}

func normalizeScoreboardLowerTrim(s string) string {
	start, end := 0, len(s)
	for start < end && (s[start] == ' ' || s[start] == '\t' || s[start] == '\n' || s[start] == '\r') {
		start++
	}
	for end > start && (s[end-1] == ' ' || s[end-1] == '\t' || s[end-1] == '\n' || s[end-1] == '\r') {
		end--
	}
	s = s[start:end]
	hasUpper := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 'A' && c <= 'Z' {
			hasUpper = true
			break
		}
		if c >= 0x80 {
			return strings.ToLower(strings.TrimSpace(s))
		}
	}
	if !hasUpper {
		return s
	}
	return strings.ToLower(s)
}

func normalizedScoreboardCriteria(criteria string) string {
	criteria = normalizeScoreboardLowerTrim(criteria)
	criteria = strings.TrimPrefix(criteria, "minecraft:")
	// 统计准则内层是资源位置；原版资源位置缺省命名空间为 minecraft，
	// 因此 minecraft:mined.stone 与 minecraft:mined.minecraft:stone 等价。
	if dot := strings.IndexByte(criteria, '.'); dot > 0 && dot+1 < len(criteria) &&
		isScoreboardStatCategory(criteria[:dot]) {
		object := criteria[dot+1:]
		if strings.IndexByte(object, ':') < 0 {
			criteria = criteria[:dot+1] + "minecraft:" + object
		}
	}
	return criteria
}

// scoreboardStatCriterion 返回统计准则的规范化键（不含外层 minecraft:）。
// object 是注册表名；缺少命名空间时按原版默认命名空间补全。
func scoreboardStatCriterion(category, object string) string {
	return scoreboardStatCriterionNormalized(category, normalizeScoreboardLowerTrim(object))
}

func scoreboardStatCriterionNormalized(category, object string) string {
	if object == "" {
		return category
	}
	if strings.IndexByte(object, ':') < 0 {
		return category + ".minecraft:" + object
	}
	return category + "." + object
}

// statScoreboardCriteria 报告 criteria 是否为已接入的统计准则。
func statScoreboardCriteria(criteria string) bool {
	normalized := normalizedScoreboardCriteria(criteria)
	dot := strings.IndexByte(normalized, '.')
	if dot <= 0 || dot+1 >= len(normalized) {
		return false
	}
	return isScoreboardStatCategory(normalized[:dot])
}

// autoScoreboardCriteria 报告是否为持续写入的只读 criteria。
func autoScoreboardCriteria(criteria string) bool {
	switch normalizedScoreboardCriteria(criteria) {
	case "health", "food", "air", "armor", "xp", "level":
		return true
	default:
		return false
	}
}

// readOnlyScoreboardCriteria 报告是否为服务器维护、禁止命令写入的 criteria：
// 每 tick 自动写入的 health 等，以及事件驱动的统计准则。
func readOnlyScoreboardCriteria(criteria string) bool {
	return autoScoreboardCriteria(criteria) || statScoreboardCriteria(criteria)
}

// notePlayerItemUseWithScoreboard 在物品使用入口同时发出 sculk 振动近似
// 并累加 used 统计（minecraft:used.<item>）。原版 ItemStack.use 在 use 返回
// consume 时累加 ITEM_USED；gmcs 没有统一的 InteractionResult，多数“开始使用”
// 路径会到达这里，少数立即失败的交互（如冷却中的山羊角）也可能被记一次，
// 这是已知近似。方块放置（UseItemOn）不经过本入口，由 handleUseItemOn 单独
// 记分。
func (s *Server) notePlayerItemUseWithScoreboard(sess *session, itemID int32) {
	s.notePlayerItemUse(sess)
	if name, ok := registry.ItemName(itemID); ok {
		s.awardPlayerStat(sess, scoreboardStatUsed, name, 1)
	}
}

// 统计事件的统一入口是 stats.go 的 awardPlayerStat：它同时累加原版统计
// 计数器（Award Statistics 下发/持久化的数据源）与匹配的统计准则记分项。

// scoreboardEntityTypeName 返回实体 ID 对应的原版实体类型注册名，用于
// killed_by 准则（原版 ServerPlayer.die 按伤害来源实体类型记分）。环境伤害
// （sourceMobID=0）或已不存在的来源返回 false，不记 killed_by。
func (s *Server) scoreboardEntityTypeName(entityID int32) (string, bool) {
	if entityID == 0 {
		return "", false
	}
	if player := s.playerByEntityID(entityID); player != nil {
		return "minecraft:player", true
	}
	s.entityMu.Lock()
	m := s.mobs[entityID]
	dragonID := int32(0)
	if s.dragon != nil {
		dragonID = s.dragon.ID
	}
	s.entityMu.Unlock()
	if m != nil {
		if m.Kind < 0 || int(m.Kind) >= len(mobKinds) {
			return "", false
		}
		return mobKinds[m.Kind].name, true
	}
	if dragonID == entityID {
		return "minecraft:ender_dragon", true
	}
	return "", false
}

// scoreboardAutoObjectives 返回 criteria -> 记分项名 的快照。
func (s *Server) scoreboardAutoObjectives() map[string][]string {
	s.scoreboardMu.Lock()
	defer s.scoreboardMu.Unlock()
	var objectives map[string][]string
	for name, objective := range s.objectives {
		if objective == nil {
			continue
		}
		key := normalizedScoreboardCriteria(objective.criteria)
		switch key {
		case "health", "food", "air", "armor", "xp", "level":
		default:
			continue
		}
		if objectives == nil {
			objectives = make(map[string][]string, 6)
		}
		objectives[key] = append(objectives[key], name)
	}
	return objectives
}

// ceilToInt32 converts a float64 to int32 with ceiling semantics, mapping NaN to 0
// and clamping out-of-range or infinite values to [math.MinInt32, math.MaxInt32].
func ceilToInt32(v float64) int32 {
	if math.IsNaN(v) {
		return 0
	}
	c := math.Ceil(v)
	if c >= math.MaxInt32 {
		return math.MaxInt32
	}
	if c <= math.MinInt32 {
		return math.MinInt32
	}
	return int32(c)
}

// scoreboardCriteriaValues 读取玩家当前 criteria 数值（与原版 ceil 语义一致）。
// 只计算确实存在对应记分项的 criteria，避免无谓的物品栏/经验锁开销。
func (s *session) scoreboardCriteriaValues(objectives map[string][]string) map[string]int32 {
	values := make(map[string]int32, len(objectives))
	_, needHealth := objectives["health"]
	_, needFood := objectives["food"]
	if needHealth || needFood {
		health, food, _ := s.healthStatus()
		if needHealth {
			values["health"] = int32(math.Ceil(float64(health + s.absorptionStatus())))
		}
		if needFood {
			values["food"] = int32(math.Ceil(float64(food)))
		}
	}
	if _, ok := objectives["air"]; ok {
		values["air"] = ceilToInt32(float64(s.air.Load()))
	}
	if _, ok := objectives["armor"]; ok {
		armor, _ := s.armorValues()
		values["armor"] = ceilToInt32(float64(armor))
	}
	_, needXP := objectives["xp"]
	_, needLevel := objectives["level"]
	if needXP || needLevel {
		_, level, totalExperience := s.experienceStatus()
		if needXP {
			values["xp"] = int32(math.Ceil(float64(totalExperience)))
		}
		if needLevel {
			values["level"] = int32(math.Ceil(float64(level)))
		}
	}
	return values
}

const (
	r1410ScoreHealth uint8 = 1 << iota
	r1410ScoreFood
	r1410ScoreAir
	r1410ScoreArmor
	r1410ScoreXP
	r1410ScoreLevel
)

func r1410ScoreboardCriteriaMask(objectives map[string][]string) uint8 {
	var mask uint8
	if _, ok := objectives["health"]; ok {
		mask |= r1410ScoreHealth
	}
	if _, ok := objectives["food"]; ok {
		mask |= r1410ScoreFood
	}
	if _, ok := objectives["air"]; ok {
		mask |= r1410ScoreAir
	}
	if _, ok := objectives["armor"]; ok {
		mask |= r1410ScoreArmor
	}
	if _, ok := objectives["xp"]; ok {
		mask |= r1410ScoreXP
	}
	if _, ok := objectives["level"]; ok {
		mask |= r1410ScoreLevel
	}
	return mask
}

// tickScoreboardCriteria 每 tick 为在线玩家更新只读 criteria。
func (s *Server) tickScoreboardCriteria(players []*session) {
	if s == nil {
		return
	}
	objectives := s.scoreboardAutoObjectives()
	if len(objectives) == 0 {
		return
	}
	mask := r1410ScoreboardCriteriaMask(objectives)
	for _, player := range players {
		if player == nil || !player.isJoined() {
			continue
		}
		var vals [6]int32
		if mask&(r1410ScoreHealth|r1410ScoreFood) != 0 {
			health, food, _ := player.healthStatus()
			if mask&r1410ScoreHealth != 0 {
				vals[0] = int32(math.Ceil(float64(health + player.absorptionStatus())))
			}
			if mask&r1410ScoreFood != 0 {
				vals[1] = int32(math.Ceil(float64(food)))
			}
		}
		if mask&r1410ScoreAir != 0 {
			vals[2] = ceilToInt32(float64(player.air.Load()))
		}
		if mask&r1410ScoreArmor != 0 {
			armor, _ := player.armorValues()
			vals[3] = ceilToInt32(float64(armor))
		}
		if mask&(r1410ScoreXP|r1410ScoreLevel) != 0 {
			_, level, totalExperience := player.experienceStatus()
			if mask&r1410ScoreXP != 0 {
				vals[4] = int32(math.Ceil(float64(totalExperience)))
			}
			if mask&r1410ScoreLevel != 0 {
				vals[5] = int32(math.Ceil(float64(level)))
			}
		}
		s.r1410ApplyScoreboardCriteriaArray(player.name, mask, vals, objectives)
	}
}

var r1410ScoreboardCriteriaNames = [6]string{"health", "food", "air", "armor", "xp", "level"}

func (s *Server) r1410ApplyScoreboardCriteriaArray(owner string, mask uint8, vals [6]int32, objectives map[string][]string) {
	if s == nil || owner == "" || mask == 0 || len(objectives) == 0 {
		return
	}
	type update struct {
		objective string
		score     int32
	}
	var updateBuf [6]update
	updates := updateBuf[:0]
	s.scoreboardMu.Lock()
	if s.scores == nil {
		s.scores = make(map[string]map[string]int32)
	}
	for i := 0; i < 6; i++ {
		if mask&(1<<i) == 0 {
			continue
		}
		value := vals[i]
		for _, objective := range objectives[r1410ScoreboardCriteriaNames[i]] {
			objScores := s.scores[objective]
			if objScores == nil {
				objScores = make(map[string]int32)
				s.scores[objective] = objScores
			}
			if current, ok := objScores[owner]; ok && current == value {
				continue
			}
			objScores[owner] = value
			updates = append(updates, update{objective: objective, score: value})
		}
	}
	s.scoreboardMu.Unlock()
	for _, entry := range updates {
		s.broadcastScoreboard(protocol.EncodeSetScore(owner, entry.objective, entry.score))
	}
}

// applyScoreboardCriteriaSnapshot 把一组 criteria 数值写入对应记分项；只有
// 分数变化时才广播 Set Score。
func (s *Server) applyScoreboardCriteriaSnapshot(owner string, values map[string]int32, objectives map[string][]string) {
	if s == nil || owner == "" || len(values) == 0 || len(objectives) == 0 {
		return
	}
	type update struct {
		objective string
		score     int32
	}
	var updateBuf [6]update
	updates := updateBuf[:0]
	s.scoreboardMu.Lock()
	if s.scores == nil {
		s.scores = make(map[string]map[string]int32)
	}
	for criteria, value := range values {
		for _, objective := range objectives[criteria] {
			objScores := s.scores[objective]
			if objScores == nil {
				objScores = make(map[string]int32)
				s.scores[objective] = objScores
			}
			if current, ok := objScores[owner]; ok && current == value {
				continue
			}
			objScores[owner] = value
			updates = append(updates, update{objective: objective, score: value})
		}
	}
	s.scoreboardMu.Unlock()
	for _, entry := range updates {
		s.broadcastScoreboard(protocol.EncodeSetScore(owner, entry.objective, entry.score))
	}
}

func saturatingAddInt32(a, b int32) int32 {
	if b > 0 && a > math.MaxInt32-b {
		return math.MaxInt32
	}
	if b < 0 && a < math.MinInt32-b {
		return math.MinInt32
	}
	return a + b
}

// incrementScoreboardCriteria 累加 criteria（deathCount/playerKillCount/
// totalKillCount 与事件驱动的统计准则），并广播变化。
func (s *Server) incrementScoreboardCriteria(owner, criteria string, delta int32) {
	if s == nil || owner == "" || delta == 0 {
		return
	}
	type update struct {
		objective string
		score     int32
	}
	var updateBuf [4]update
	updates := updateBuf[:0]
	s.scoreboardMu.Lock()
	if len(s.objectives) == 0 {
		s.scoreboardMu.Unlock()
		return
	}
	target := normalizedScoreboardCriteria(criteria)
	if s.scores == nil {
		s.scores = make(map[string]map[string]int32)
	}
	for name, objective := range s.objectives {
		if objective == nil || (objective.criteria != target && normalizedScoreboardCriteria(objective.criteria) != target) {
			continue
		}
		objScores := s.scores[name]
		if objScores == nil {
			objScores = make(map[string]int32)
			s.scores[name] = objScores
		}
		value := saturatingAddInt32(objScores[owner], delta)
		objScores[owner] = value
		updates = append(updates, update{objective: name, score: value})
	}
	s.scoreboardMu.Unlock()
	for _, entry := range updates {
		s.broadcastScoreboard(protocol.EncodeSetScore(owner, entry.objective, entry.score))
	}
}

// playerByEntityID 返回在线玩家中实体 ID 匹配者（只用于低频击杀/死亡结算）。
func (s *Server) playerByEntityID(entityID int32) *session {
	if entityID == 0 {
		return nil
	}
	for _, player := range s.playerSnapshot() {
		if player != nil && player.entityID == entityID {
			return player
		}
	}
	return nil
}
