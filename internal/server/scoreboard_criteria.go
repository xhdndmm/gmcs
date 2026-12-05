//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"strings"

	"gmcs/internal/protocol"
)

// 记分板自动计分：1.21.11 ServerPlayer.tick 会持续把 health/food/air/armor/
// xp/level 写回对应 criteria 的记分项；死亡/击杀分别累加 deathCount、
// playerKillCount 与 totalKillCount。这里实现其中服务器可观察且常用的子集。
//
// totalKillCount 覆盖玩家近战、横扫与箭矢击杀；环境/生物击杀不计入。

func normalizedScoreboardCriteria(criteria string) string {
	criteria = strings.ToLower(strings.TrimSpace(criteria))
	return strings.TrimPrefix(criteria, "minecraft:")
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

// scoreboardAutoObjectives 返回 criteria -> 记分项名 的快照。
func (s *Server) scoreboardAutoObjectives() map[string][]string {
	s.scoreboardMu.Lock()
	defer s.scoreboardMu.Unlock()
	var objectives map[string][]string
	for name, objective := range s.objectives {
		if objective == nil || !autoScoreboardCriteria(objective.criteria) {
			continue
		}
		if objectives == nil {
			objectives = make(map[string][]string, 6)
		}
		key := normalizedScoreboardCriteria(objective.criteria)
		objectives[key] = append(objectives[key], name)
	}
	return objectives
}

// scoreboardCriteriaValues 读取玩家当前 criteria 数值（与原版 ceil 语义一致）。
// 只计算确实存在对应记分项的 criteria，避免无谓的物品栏/经验锁开销。
func (s *session) scoreboardCriteriaValues(objectives map[string][]string) map[string]int32 {
	values := make(map[string]int32, len(objectives))
	if _, ok := objectives["health"]; ok {
		health, _, _ := s.healthStatus()
		values["health"] = int32(math.Ceil(float64(health + s.absorptionStatus())))
	}
	if _, ok := objectives["food"]; ok {
		_, food, _ := s.healthStatus()
		values["food"] = int32(math.Ceil(float64(food)))
	}
	if _, ok := objectives["air"]; ok {
		values["air"] = int32(math.Ceil(float64(s.air.Load())))
	}
	if _, ok := objectives["armor"]; ok {
		armor, _ := s.armorValues()
		values["armor"] = int32(math.Ceil(float64(armor)))
	}
	if _, ok := objectives["xp"]; ok {
		_, _, totalExperience := s.experienceStatus()
		values["xp"] = int32(math.Ceil(float64(totalExperience)))
	}
	if _, ok := objectives["level"]; ok {
		_, level, _ := s.experienceStatus()
		values["level"] = int32(math.Ceil(float64(level)))
	}
	return values
}

// tickScoreboardCriteria 每 tick 为在线玩家更新只读 criteria。
func (s *Server) tickScoreboardCriteria(players []*session) {
	objectives := s.scoreboardAutoObjectives()
	if len(objectives) == 0 {
		return
	}
	for _, player := range players {
		if player == nil || !player.isJoined() {
			continue
		}
		values := player.scoreboardCriteriaValues(objectives)
		s.applyScoreboardCriteriaSnapshot(player.name, values, objectives)
	}
}

// applyScoreboardCriteriaSnapshot 把一组 criteria 数值写入对应记分项；只有
// 分数变化时才广播 Set Score。
func (s *Server) applyScoreboardCriteriaSnapshot(owner string, values map[string]int32, objectives map[string][]string) {
	type update struct {
		objective string
		score     int32
	}
	updates := make([]update, 0, 4)
	s.scoreboardMu.Lock()
	if s.scores == nil {
		s.scores = make(map[string]map[string]int32)
	}
	for criteria, value := range values {
		for _, objective := range objectives[criteria] {
			if s.scores[objective] == nil {
				s.scores[objective] = make(map[string]int32)
			}
			if current, ok := s.scores[objective][owner]; ok && current == value {
				continue
			}
			s.scores[objective][owner] = value
			updates = append(updates, update{objective: objective, score: value})
		}
	}
	s.scoreboardMu.Unlock()
	for _, entry := range updates {
		s.broadcastScoreboard(protocol.EncodeSetScore(owner, entry.objective, entry.score))
	}
}

// incrementScoreboardCriteria 累加非只读 criteria（deathCount/playerKillCount/
// totalKillCount），并广播变化。
func (s *Server) incrementScoreboardCriteria(owner, criteria string, delta int32) {
	if owner == "" || delta == 0 {
		return
	}
	target := normalizedScoreboardCriteria(criteria)
	type update struct {
		objective string
		score     int32
	}
	updates := make([]update, 0, 2)
	s.scoreboardMu.Lock()
	if s.scores == nil {
		s.scores = make(map[string]map[string]int32)
	}
	for name, objective := range s.objectives {
		if objective == nil || normalizedScoreboardCriteria(objective.criteria) != target {
			continue
		}
		if s.scores[name] == nil {
			s.scores[name] = make(map[string]int32)
		}
		value := s.scores[name][owner] + delta
		s.scores[name][owner] = value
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
