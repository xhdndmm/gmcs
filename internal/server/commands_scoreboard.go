//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"gmcs/internal/protocol"
)

type scoreboardObjective struct {
	name       string
	criteria   string
	display    string
	renderType int32
}

// handleScoreboardCommand 实现常用的 /scoreboard 子集：
//
//	/scoreboard objectives add|remove|list ...
//	/scoreboard players set|add|remove|operation|get|reset|list ...
//
// 记分板随 command_state.json 持久化；sidebar/belowname 显示、operation 与
// criteria 自动计分已接入，统计/进度等原版元系统仍见 docs/TODO.md。
func (s *Server) handleScoreboardCommand(player *session, source commandSource, argument string) {
	var fieldBuf [8]string
	fields := r1610SplitFields(argument, fieldBuf[:])
	if len(fields) < 2 {
		player.tryWrite(protocol.EncodeSystemChat("用法：/scoreboard objectives|players ..."))
		return
	}
	switch r1610LowerASCII(fields[0]) {
	case "objectives":
		s.handleScoreboardObjectives(player, argument, fields[1:])
	case "players":
		s.handleScoreboardPlayers(player, source, fields[1:])
	default:
		player.tryWrite(protocol.EncodeSystemChat("用法：/scoreboard objectives|players ..."))
	}
}

const (
	maxScoreboardObjectives          = 256
	maxScoreboardObjectiveNameLen    = 64
	maxScoreboardDisplayLen          = 256
	maxScoreboardEntriesPerObjective = 4096
)

func (s *Server) handleScoreboardObjectives(player *session, argument string, fields []string) {
	if len(fields) == 0 {
		player.tryWrite(protocol.EncodeSystemChat("用法：/scoreboard objectives add|remove|list"))
		return
	}
	switch r1610LowerASCII(fields[0]) {
	case "add":
		if len(fields) < 3 {
			player.tryWrite(protocol.EncodeSystemChat("用法：/scoreboard objectives add <名称> <准则> [显示名]"))
			return
		}
		name := fields[1]
		if len(name) > maxScoreboardObjectiveNameLen {
			player.tryWrite(protocol.EncodeSystemChat("记分项名称过长。"))
			return
		}
		criteria := fields[2]
		// [显示名] 取剩余的整段文本（原版接受带空格的字符串或 JSON 文本
		// 组件），不能按空格拆成多个参数。
		display := name
		if rest := commandArgumentRemainder(argument, 4); rest != "" {
			display = normalizeScoreboardDisplayName(rest)
		}
		if len(display) > maxScoreboardDisplayLen {
			player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf("记分项显示名过长（最多 %d 字节）。", maxScoreboardDisplayLen)))
			return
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
		if len(s.objectives) >= maxScoreboardObjectives {
			s.scoreboardMu.Unlock()
			player.tryWrite(protocol.EncodeSystemChat("记分项数量已达上限。"))
			return
		}
		s.objectives[name] = &scoreboardObjective{name: name, criteria: criteria, display: display}
		s.scoreboardMu.Unlock()
		s.broadcastScoreboard(protocol.EncodeSetObjectiveWithRenderTypeComponent(name,
			scoreboardDisplayComponent(display), protocol.ObjectiveMethodAdd, 0))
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
	case "modify":
		s.handleScoreboardObjectiveModify(player, fields[1:])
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
		slices.Sort(names)
		if len(names) == 0 {
			player.tryWrite(protocol.EncodeSystemChat("没有记分项。"))
			return
		}
		player.tryWrite(protocol.EncodeSystemChat("记分项：" + strings.Join(names, ", ")))
	default:
		player.tryWrite(protocol.EncodeSystemChat("用法：/scoreboard objectives add|remove|list"))
	}
}

func (s *Server) handleScoreboardObjectiveModify(player *session, fields []string) {
	if len(fields) < 3 {
		player.tryWrite(protocol.EncodeSystemChat("用法：/scoreboard objectives modify <记分项> displayname|rendertype <值>"))
		return
	}
	name, option := fields[0], r1610LowerASCII(fields[1])
	value := normalizeScoreboardDisplayName(strings.Join(fields[2:], " "))
	s.scoreboardMu.Lock()
	objective := s.objectives[name]
	if objective == nil {
		s.scoreboardMu.Unlock()
		player.tryWrite(protocol.EncodeSystemChat("未知记分项：" + name))
		return
	}
	switch option {
	case "displayname":
		if value == "" {
			s.scoreboardMu.Unlock()
			player.tryWrite(protocol.EncodeSystemChat("显示名不能为空。"))
			return
		}
		if len(value) > maxScoreboardDisplayLen {
			s.scoreboardMu.Unlock()
			player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf("记分项显示名过长（最多 %d 字节）。", maxScoreboardDisplayLen)))
			return
		}
		objective.display = value
	case "rendertype":
		switch r1610LowerASCII(value) {
		case "integer":
			objective.renderType = 0
		case "hearts":
			objective.renderType = 1
		default:
			s.scoreboardMu.Unlock()
			player.tryWrite(protocol.EncodeSystemChat("未知渲染类型：" + value))
			return
		}
	default:
		s.scoreboardMu.Unlock()
		player.tryWrite(protocol.EncodeSystemChat("未知记分项选项：" + option))
		return
	}
	display, renderType := objective.display, objective.renderType
	s.scoreboardMu.Unlock()
	s.broadcastScoreboard(protocol.EncodeSetObjectiveWithRenderTypeComponent(name,
		scoreboardDisplayComponent(display), protocol.ObjectiveMethodChange, renderType))
	player.tryWrite(protocol.EncodeSystemChat("已修改记分项 " + name + " 的 " + option))
}

func (s *Server) handleScoreboardPlayers(player *session, source commandSource, fields []string) {
	if len(fields) < 2 {
		player.tryWrite(protocol.EncodeSystemChat("用法：/scoreboard players set|add|remove|operation|get|reset|list ..."))
		return
	}
	action := r1610LowerASCII(fields[0])
	switch action {
	case "operation":
		if len(fields) != 6 {
			player.tryWrite(protocol.EncodeSystemChat("用法：/scoreboard players operation <目标> <记分项> <操作> <来源> <来源记分项>"))
			return
		}
		s.applyScoreboardOperation(player, source, fields[1], fields[2], fields[3], fields[4], fields[5])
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
		if _, exists := s.objectives[fields[2]]; !exists {
			s.scoreboardMu.Unlock()
			player.tryWrite(protocol.EncodeSystemChat("未知记分项：" + fields[2]))
			return
		}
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
		var reset []struct{ owner, objective string }
		if objective != "" {
			objScores := s.scores[objective]
			if objScores != nil {
				reset = make([]struct{ owner, objective string }, 0, min(len(entities), len(objScores)))
				for _, entity := range entities {
					if _, ok := objScores[entity.name]; ok {
						reset = append(reset, struct{ owner, objective string }{entity.name, objective})
						delete(objScores, entity.name)
					}
				}
			}
		} else {
			for _, entity := range entities {
				for name, objScores := range s.scores {
					if _, ok := objScores[entity.name]; ok {
						reset = append(reset, struct{ owner, objective string }{entity.name, name})
						delete(objScores, entity.name)
					}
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
		seenHint := 0
		for _, scores := range s.scores {
			if len(scores) > seenHint {
				seenHint = len(scores)
			}
		}
		seen := make(map[string]struct{}, seenHint)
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
		slices.Sort(names)
		if len(names) == 0 {
			player.tryWrite(protocol.EncodeSystemChat("没有分数记录。"))
			return
		}
		player.tryWrite(protocol.EncodeSystemChat("有分数的目标：" + strings.Join(names, ", ")))
	default:
		player.tryWrite(protocol.EncodeSystemChat("用法：/scoreboard players set|add|remove|operation|get|reset|list ..."))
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
	targetObjective, ok := s.objectives[objective]
	if !ok {
		s.scoreboardMu.Unlock()
		player.tryWrite(protocol.EncodeSystemChat("未知记分项：" + objective))
		return
	}
	if readOnlyScoreboardCriteria(targetObjective.criteria) {
		s.scoreboardMu.Unlock()
		player.tryWrite(protocol.EncodeSystemChat("该记分项由服务器自动更新，不能手动修改。"))
		return
	}
	if s.scores == nil {
		s.scores = make(map[string]map[string]int32)
	}
	objScores := s.scores[objective]
	if objScores == nil {
		objScores = make(map[string]int32)
		s.scores[objective] = objScores
	}
	type scoreUpdate struct {
		name  string
		score int32
	}
	var updateBuf [1]scoreUpdate
	var updates []scoreUpdate
	if len(entities) <= len(updateBuf) {
		updates = updateBuf[:0]
	} else {
		updates = make([]scoreUpdate, 0, len(entities))
	}
	for _, entity := range entities {
		current, exists := objScores[entity.name]
		if !exists && len(objScores) >= maxScoreboardEntriesPerObjective {
			continue
		}
		switch action {
		case "set":
			current = score
		case "add":
			current += score
		case "remove":
			current -= score
		}
		objScores[entity.name] = current
		updates = append(updates, scoreUpdate{name: entity.name, score: current})
	}
	s.scoreboardMu.Unlock()
	for _, update := range updates {
		s.broadcastScoreboard(protocol.EncodeSetScore(update.name, objective, update.score))
	}
	player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf("已更新 %d 个目标的 %s 分数。", len(entities), objective)))
}

// applyScoreboardOperation 实现 /scoreboard players operation，语义对照
// 1.21.11 OperationArgument：= += -= *= /= %= < > ><。
func (s *Server) applyScoreboardOperation(player *session, source commandSource, targetText, targetObjective, op, sourceText, sourceObjective string) {
	targets, err := s.resolveCommandEntitiesFrom(player, source, targetText)
	if err != nil || len(targets) == 0 {
		if err != nil {
			player.tryWrite(protocol.EncodeSystemChat(err.Error()))
		} else {
			player.tryWrite(protocol.EncodeSystemChat("没有匹配的目标。"))
		}
		return
	}
	sources, err := s.resolveCommandEntitiesFrom(player, source, sourceText)
	if err != nil || len(sources) != 1 {
		if err != nil {
			player.tryWrite(protocol.EncodeSystemChat(err.Error()))
		} else {
			player.tryWrite(protocol.EncodeSystemChat("来源必须匹配单个实体。"))
		}
		return
	}
	op = r1610LowerASCII(r1610TrimSpace(op))
	switch op {
	case "=", "+=", "-=", "*=", "/=", "%=", "<", ">", "><":
	default:
		player.tryWrite(protocol.EncodeSystemChat("未知操作：" + op))
		return
	}

	s.scoreboardMu.Lock()
	targetObj, ok := s.objectives[targetObjective]
	if !ok {
		s.scoreboardMu.Unlock()
		player.tryWrite(protocol.EncodeSystemChat("未知记分项：" + targetObjective))
		return
	}
	if readOnlyScoreboardCriteria(targetObj.criteria) {
		s.scoreboardMu.Unlock()
		player.tryWrite(protocol.EncodeSystemChat("该记分项由服务器自动更新，不能手动修改。"))
		return
	}
	if _, ok := s.objectives[sourceObjective]; !ok {
		s.scoreboardMu.Unlock()
		player.tryWrite(protocol.EncodeSystemChat("未知记分项：" + sourceObjective))
		return
	}
	if s.scores == nil {
		s.scores = make(map[string]map[string]int32)
	}
	targetScores := s.scores[targetObjective]
	if targetScores == nil {
		targetScores = make(map[string]int32)
		s.scores[targetObjective] = targetScores
	}
	sourceScores := s.scores[sourceObjective]
	if sourceScores == nil {
		sourceScores = make(map[string]int32)
		s.scores[sourceObjective] = sourceScores
	}
	sourceName := sources[0].name
	sourceScore := sourceScores[sourceName]
	if (op == "/=" || op == "%=") && sourceScore == 0 {
		s.scoreboardMu.Unlock()
		player.tryWrite(protocol.EncodeSystemChat("不能除以零。"))
		return
	}
	type update struct {
		owner  string
		score  int32
		source bool
	}
	var updateBuf [2]update
	var updates []update
	if len(targets) == 1 {
		updates = updateBuf[:0]
	} else {
		updates = make([]update, 0, len(targets))
	}
	for _, targetEntity := range targets {
		current, exists := targetScores[targetEntity.name]
		if !exists && len(targetScores) >= maxScoreboardEntriesPerObjective {
			continue
		}
		var next int32
		switch op {
		case "=":
			next = sourceScore
		case "+=":
			next = current + sourceScore
		case "-=":
			next = current - sourceScore
		case "*=":
			next = current * sourceScore
		case "/=":
			next = scoreboardFloorDiv(current, sourceScore)
		case "%=":
			next = scoreboardPositiveModulo(current, sourceScore)
		case "<":
			next = min(current, sourceScore)
		case ">":
			next = max(current, sourceScore)
		case "><":
			// 原版按 ScoreAccess 逐个目标交换；来源分数可能在不同目标间变化。
			currentSource, sourceExists := sourceScores[sourceName]
			if !sourceExists && len(sourceScores) >= maxScoreboardEntriesPerObjective {
				continue
			}
			targetScores[targetEntity.name] = currentSource
			sourceScores[sourceName] = current
			updates = append(updates, update{owner: targetEntity.name, score: currentSource})
			if sourceName != targetEntity.name {
				updates = append(updates, update{owner: sourceName, score: current, source: true})
			}
			continue
		}
		targetScores[targetEntity.name] = next
		updates = append(updates, update{owner: targetEntity.name, score: next})
	}
	s.scoreboardMu.Unlock()
	for _, entry := range updates {
		objective := targetObjective
		if entry.source {
			objective = sourceObjective
		}
		s.broadcastScoreboard(protocol.EncodeSetScore(entry.owner, objective, entry.score))
	}
	player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf("已对 %d 个目标执行 %s。", len(targets), op)))
}

func scoreboardFloorDiv(a, b int32) int32 {
	q := a / b
	if a%b != 0 && (a < 0) != (b < 0) {
		q--
	}
	return q
}

func scoreboardPositiveModulo(a, b int32) int32 {
	r := a % b
	if r != 0 && (r < 0) != (b < 0) {
		r += b
	}
	return r
}

// validateExecuteStoreScore 在 /execute store 执行 run 之前校验目标记分项，
// 避免命令已经产生副作用后才发现无法写入。
func (s *Server) validateExecuteStoreScore(objective string) error {
	s.scoreboardMu.Lock()
	defer s.scoreboardMu.Unlock()
	target, ok := s.objectives[objective]
	if !ok {
		return fmt.Errorf("未知记分项：%s", objective)
	}
	if readOnlyScoreboardCriteria(target.criteria) {
		return fmt.Errorf("该记分项由服务器自动更新，不能通过 execute store 修改。")
	}
	return nil
}

// setExecuteStoreScore 写入 /execute store 的结果。目标应已通过
// validateExecuteStoreScore；这里再次检查以防御并发删除。
func (s *Server) setExecuteStoreScore(holder, objective string, score int32) {
	if holder == "" {
		return
	}
	s.scoreboardMu.Lock()
	target, ok := s.objectives[objective]
	if !ok || readOnlyScoreboardCriteria(target.criteria) {
		s.scoreboardMu.Unlock()
		return
	}
	if s.scores == nil {
		s.scores = make(map[string]map[string]int32)
	}
	objScores := s.scores[objective]
	if objScores == nil {
		objScores = make(map[string]int32)
		s.scores[objective] = objScores
	}
	if _, exists := objScores[holder]; !exists && len(objScores) >= maxScoreboardEntriesPerObjective {
		s.scoreboardMu.Unlock()
		return
	}
	objScores[holder] = score
	s.scoreboardMu.Unlock()
	s.broadcastScoreboard(protocol.EncodeSetScore(holder, objective, score))
}

// commandArgumentRemainder 返回命令行原始文本中跳过前 n 个空白分隔 token
// 之后的剩余文本（已去掉首尾空白）。用于解析必须保留空格的可变长参数
// （如 /scoreboard objectives add 的显示名）。
func commandArgumentRemainder(argument string, n int) string {
	i := 0
	for ; n > 0; n-- {
		for i < len(argument) && (argument[i] == ' ' || argument[i] == '\t') {
			i++
		}
		for i < len(argument) && argument[i] != ' ' && argument[i] != '\t' {
			i++
		}
	}
	return r1610TrimSpace(argument[i:])
}

// normalizeScoreboardDisplayName 去掉显示名外层成对的引号（原版接受
// "带空格的字符串" 形式）；JSON 文本组件原样保留。
func normalizeScoreboardDisplayName(expr string) string {
	expr = r1610TrimSpace(expr)
	if len(expr) >= 2 && (expr[0] == '"' && expr[len(expr)-1] == '"' ||
		expr[0] == '\'' && expr[len(expr)-1] == '\'') {
		return r1610TrimSpace(expr[1 : len(expr)-1])
	}
	return expr
}
