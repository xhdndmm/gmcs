//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"gmcs/internal/protocol"
)

type scoreboardObjective struct {
	name     string
	criteria string
	display  string
}

// handleScoreboardCommand 实现常用的 /scoreboard 子集：
//
//	/scoreboard objectives add|remove|list ...
//	/scoreboard players set|add|remove|get|reset|list ...
//
// 记分板目前是进程内状态；未实现 sidebar/belowname 显示与 criteria 自动计分。
func (s *Server) handleScoreboardCommand(player *session, source commandSource, argument string) {
	fields := strings.Fields(argument)
	if len(fields) < 2 {
		player.tryWrite(protocol.EncodeSystemChat("用法：/scoreboard objectives|players ..."))
		return
	}
	switch strings.ToLower(fields[0]) {
	case "objectives":
		s.handleScoreboardObjectives(player, fields[1:])
	case "players":
		s.handleScoreboardPlayers(player, source, fields[1:])
	default:
		player.tryWrite(protocol.EncodeSystemChat("用法：/scoreboard objectives|players ..."))
	}
}

func (s *Server) handleScoreboardObjectives(player *session, fields []string) {
	if len(fields) == 0 {
		player.tryWrite(protocol.EncodeSystemChat("用法：/scoreboard objectives add|remove|list"))
		return
	}
	switch strings.ToLower(fields[0]) {
	case "add":
		if len(fields) < 3 || len(fields) > 4 {
			player.tryWrite(protocol.EncodeSystemChat("用法：/scoreboard objectives add <名称> <准则> [显示名]"))
			return
		}
		name := fields[1]
		criteria := fields[2]
		display := name
		if len(fields) == 4 {
			display = fields[3]
		}
		s.scoreboardMu.Lock()
		if s.objectives == nil {
			s.objectives = make(map[string]*scoreboardObjective)
		}
		if _, exists := s.objectives[name]; exists {
			s.scoreboardMu.Unlock()
			player.tryWrite(protocol.EncodeSystemChat("记分项已存在：" + name))
			return
		}
		s.objectives[name] = &scoreboardObjective{name: name, criteria: criteria, display: display}
		s.scoreboardMu.Unlock()
		s.broadcastScoreboard(protocol.EncodeSetObjective(name, display, protocol.ObjectiveMethodAdd))
		player.tryWrite(protocol.EncodeSystemChat("已添加记分项 " + name + "（" + criteria + "）"))
	case "remove":
		if len(fields) != 2 {
			player.tryWrite(protocol.EncodeSystemChat("用法：/scoreboard objectives remove <名称>"))
			return
		}
		name := fields[1]
		s.scoreboardMu.Lock()
		_, exists := s.objectives[name]
		delete(s.objectives, name)
		delete(s.scores, name)
		for slot, objective := range s.scoreboardDisplay {
			if objective == name {
				delete(s.scoreboardDisplay, slot)
			}
		}
		s.scoreboardMu.Unlock()
		if !exists {
			player.tryWrite(protocol.EncodeSystemChat("未知记分项：" + name))
			return
		}
		s.broadcastScoreboard(protocol.EncodeSetObjective(name, "", protocol.ObjectiveMethodRemove))
		player.tryWrite(protocol.EncodeSystemChat("已移除记分项 " + name))
	case "setdisplay":
		if len(fields) < 2 || len(fields) > 3 {
			player.tryWrite(protocol.EncodeSystemChat("用法：/scoreboard objectives setdisplay <list|sidebar|below_name> [记分项]"))
			return
		}
		slot, ok := scoreboardSlotID(fields[1])
		if !ok {
			player.tryWrite(protocol.EncodeSystemChat("未知显示槽：" + fields[1]))
			return
		}
		key := scoreboardDisplaySlotKey(slot)
		objective := ""
		if len(fields) == 3 {
			objective = fields[2]
		}
		s.scoreboardMu.Lock()
		if objective != "" {
			if _, exists := s.objectives[objective]; !exists {
				s.scoreboardMu.Unlock()
				player.tryWrite(protocol.EncodeSystemChat("未知记分项：" + objective))
				return
			}
			if s.scoreboardDisplay == nil {
				s.scoreboardDisplay = make(map[string]string)
			}
			s.scoreboardDisplay[key] = objective
		} else {
			delete(s.scoreboardDisplay, key)
		}
		s.scoreboardMu.Unlock()
		s.broadcastScoreboard(protocol.EncodeSetDisplayObjective(slot, objective))
		if objective == "" {
			player.tryWrite(protocol.EncodeSystemChat("已清除显示槽 " + fields[1]))
		} else {
			player.tryWrite(protocol.EncodeSystemChat("已设置 " + fields[1] + " = " + objective))
		}
	case "list":
		if len(fields) != 1 {
			player.tryWrite(protocol.EncodeSystemChat("用法：/scoreboard objectives list"))
			return
		}
		s.scoreboardMu.Lock()
		names := make([]string, 0, len(s.objectives))
		for name := range s.objectives {
			names = append(names, name)
		}
		s.scoreboardMu.Unlock()
		sort.Strings(names)
		if len(names) == 0 {
			player.tryWrite(protocol.EncodeSystemChat("没有记分项。"))
			return
		}
		player.tryWrite(protocol.EncodeSystemChat("记分项：" + strings.Join(names, ", ")))
	default:
		player.tryWrite(protocol.EncodeSystemChat("用法：/scoreboard objectives add|remove|list"))
	}
}

func (s *Server) handleScoreboardPlayers(player *session, source commandSource, fields []string) {
	if len(fields) < 2 {
		player.tryWrite(protocol.EncodeSystemChat("用法：/scoreboard players set|add|remove|get|reset|list ..."))
		return
	}
	action := strings.ToLower(fields[0])
	switch action {
	case "set", "add", "remove":
		if len(fields) != 4 {
			player.tryWrite(protocol.EncodeSystemChat("用法：/scoreboard players " + action + " <目标> <记分项> <分数>"))
			return
		}
		score, err := strconv.ParseInt(fields[3], 10, 32)
		if err != nil {
			player.tryWrite(protocol.EncodeSystemChat("分数无效：" + fields[3]))
			return
		}
		s.applyScoreboardScore(player, source, fields[1], fields[2], int32(score), action)
	case "get":
		if len(fields) != 3 {
			player.tryWrite(protocol.EncodeSystemChat("用法：/scoreboard players get <目标> <记分项>"))
			return
		}
		entities, err := s.resolveCommandEntitiesFrom(player, source, fields[1])
		if err != nil || len(entities) == 0 {
			if err != nil {
				player.tryWrite(protocol.EncodeSystemChat(err.Error()))
			} else {
				player.tryWrite(protocol.EncodeSystemChat("没有匹配的目标。"))
			}
			return
		}
		s.scoreboardMu.Lock()
		value := s.scores[fields[2]][entities[0].name]
		s.scoreboardMu.Unlock()
		player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf("%s 的 %s 分数为 %d", entities[0].name, fields[2], value)))
	case "reset":
		if len(fields) < 2 || len(fields) > 3 {
			player.tryWrite(protocol.EncodeSystemChat("用法：/scoreboard players reset <目标> [记分项]"))
			return
		}
		entities, err := s.resolveCommandEntitiesFrom(player, source, fields[1])
		if err != nil {
			player.tryWrite(protocol.EncodeSystemChat(err.Error()))
			return
		}
		objective := ""
		if len(fields) == 3 {
			objective = fields[2]
		}
		s.scoreboardMu.Lock()
		reset := make([]struct{ owner, objective string }, 0)
		for _, entity := range entities {
			if objective != "" {
				if _, ok := s.scores[objective][entity.name]; ok {
					reset = append(reset, struct{ owner, objective string }{entity.name, objective})
				}
				delete(s.scores[objective], entity.name)
			} else {
				for name := range s.scores {
					if _, ok := s.scores[name][entity.name]; ok {
						reset = append(reset, struct{ owner, objective string }{entity.name, name})
					}
					delete(s.scores[name], entity.name)
				}
			}
		}
		s.scoreboardMu.Unlock()
		for _, entry := range reset {
			s.broadcastScoreboard(protocol.EncodeResetScore(entry.owner, entry.objective, true))
		}
		player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf("已重置 %d 个目标的分数。", len(entities))))
	case "list":
		if len(fields) != 1 {
			player.tryWrite(protocol.EncodeSystemChat("用法：/scoreboard players list"))
			return
		}
		s.scoreboardMu.Lock()
		seen := make(map[string]struct{})
		for _, scores := range s.scores {
			for name := range scores {
				seen[name] = struct{}{}
			}
		}
		names := make([]string, 0, len(seen))
		for name := range seen {
			names = append(names, name)
		}
		s.scoreboardMu.Unlock()
		sort.Strings(names)
		if len(names) == 0 {
			player.tryWrite(protocol.EncodeSystemChat("没有分数记录。"))
			return
		}
		player.tryWrite(protocol.EncodeSystemChat("有分数的目标：" + strings.Join(names, ", ")))
	default:
		player.tryWrite(protocol.EncodeSystemChat("用法：/scoreboard players set|add|remove|get|reset|list ..."))
	}
}

func (s *Server) applyScoreboardScore(player *session, source commandSource, targetText, objective string, score int32, action string) {
	entities, err := s.resolveCommandEntitiesFrom(player, source, targetText)
	if err != nil {
		player.tryWrite(protocol.EncodeSystemChat(err.Error()))
		return
	}
	s.scoreboardMu.Lock()
	if s.objectives == nil {
		s.objectives = make(map[string]*scoreboardObjective)
	}
	if _, ok := s.objectives[objective]; !ok {
		s.scoreboardMu.Unlock()
		player.tryWrite(protocol.EncodeSystemChat("未知记分项：" + objective))
		return
	}
	if s.scores == nil {
		s.scores = make(map[string]map[string]int32)
	}
	if s.scores[objective] == nil {
		s.scores[objective] = make(map[string]int32)
	}
	updates := make([]struct {
		name  string
		score int32
	}, 0, len(entities))
	for _, entity := range entities {
		current := s.scores[objective][entity.name]
		switch action {
		case "set":
			current = score
		case "add":
			current += score
		case "remove":
			current -= score
		}
		s.scores[objective][entity.name] = current
		updates = append(updates, struct {
			name  string
			score int32
		}{name: entity.name, score: current})
	}
	s.scoreboardMu.Unlock()
	for _, update := range updates {
		s.broadcastScoreboard(protocol.EncodeSetScore(update.name, objective, update.score))
	}
	player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf("已更新 %d 个目标的 %s 分数。", len(entities), objective)))
}
