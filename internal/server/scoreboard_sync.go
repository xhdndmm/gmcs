//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"strconv"
	"strings"

	"gmcs/internal/protocol"
)

// scoreboardSlotID 把显示槽名称映射为协议枚举。
func scoreboardSlotID(slot string) (int32, bool) {
	switch slot {
	case "list":
		return protocol.ScoreboardSlotList, true
	case "sidebar":
		return protocol.ScoreboardSlotSidebar, true
	case "below_name", "belowname":
		return protocol.ScoreboardSlotBelowName, true
	}
	slot = strings.ToLower(strings.TrimSpace(slot))
	switch slot {
	case "list":
		return protocol.ScoreboardSlotList, true
	case "sidebar":
		return protocol.ScoreboardSlotSidebar, true
	case "below_name", "belowname":
		return protocol.ScoreboardSlotBelowName, true
	default:
		if strings.HasPrefix(slot, "sidebar.team.") {
			color, ok := teamColorID(strings.TrimPrefix(slot, "sidebar.team."))
			if !ok || color < 0 {
				return 0, false
			}
			return protocol.ScoreboardSlotTeamBlack + color, true
		}
		return 0, false
	}
}

func (s *Server) broadcastScoreboard(packet []byte) {
	if s == nil {
		return
	}
	for _, player := range s.playerSnapshot() {
		if player != nil {
			player.tryWrite(packet)
		}
	}
}

// syncScoreboard 在玩家加入时发送现有记分项、分数与显示槽。
func (s *Server) syncScoreboard(player *session) {
	if s == nil || player == nil {
		return
	}
	type scoreEntry struct {
		owner, objective string
		score            int32
	}
	type displayEntry struct {
		id        int32
		objective string
	}
	type teamSnapshot struct {
		name       string
		parameters protocol.TeamParameters
		members    []string
	}
	s.scoreboardMu.Lock()
	objectives := make([]scoreboardObjective, 0, len(s.objectives))
	for _, objective := range s.objectives {
		if objective != nil {
			objectives = append(objectives, *objective)
		}
	}
	totalScores := 0
	for _, entries := range s.scores {
		totalScores += len(entries)
	}
	scores := make([]scoreEntry, 0, totalScores)
	for objective, entries := range s.scores {
		for owner, score := range entries {
			scores = append(scores, scoreEntry{owner: owner, objective: objective, score: score})
		}
	}
	display := make([]displayEntry, 0, len(s.scoreboardDisplay))
	for slot, objective := range s.scoreboardDisplay {
		if id, ok := scoreboardSlotID(slot); ok {
			display = append(display, displayEntry{id: id, objective: objective})
		}
	}
	teams := make([]teamSnapshot, 0, len(s.teams))
	for _, team := range s.teams {
		if team == nil {
			continue
		}
		teams = append(teams, teamSnapshot{
			name:       team.name,
			parameters: team.parameters(),
			members:    team.memberNames(),
		})
	}
	s.scoreboardMu.Unlock()
	for i := range objectives {
		objective := &objectives[i]
		player.tryWrite(protocol.EncodeSetObjectiveWithRenderTypeComponent(objective.name,
			scoreboardDisplayComponent(objective.display), protocol.ObjectiveMethodAdd, objective.renderType))
	}
	for i := range scores {
		entry := &scores[i]
		player.tryWrite(protocol.EncodeSetScore(entry.owner, entry.objective, entry.score))
	}
	for _, entry := range display {
		player.tryWrite(protocol.EncodeSetDisplayObjective(entry.id, entry.objective))
	}
	for i := range teams {
		team := &teams[i]
		player.tryWrite(protocol.EncodeSetPlayerTeam(team.name, protocol.TeamMethodAdd, team.parameters, team.members))
	}
}

func scoreboardDisplaySlotKey(id int32) string {
	switch id {
	case protocol.ScoreboardSlotList:
		return "list"
	case protocol.ScoreboardSlotSidebar:
		return "sidebar"
	case protocol.ScoreboardSlotBelowName:
		return "below_name"
	default:
		if id >= protocol.ScoreboardSlotTeamBlack && id <= protocol.ScoreboardSlotTeamWhite {
			idx := int(id - protocol.ScoreboardSlotTeamBlack)
			if idx >= 0 && idx < len(teamColorNames) {
				return "sidebar.team." + teamColorNames[idx]
			}
		}
		return strconv.Itoa(int(id))
	}
}

// scoreboardDisplayComponent 把记分项显示名编码为文本组件（网络 NBT）。
// 以 "{" 或 "[" 开头的显示名按 JSON 文本组件解析；其他按纯文本编码。
func scoreboardDisplayComponent(display string) []byte {
	if len(display) > maxScoreboardDisplayLen {
		display = display[:maxScoreboardDisplayLen]
	}
	trimmed := strings.TrimSpace(display)
	if len(trimmed) > 0 && (trimmed[0] == '{' || trimmed[0] == '[') {
		if component, err := encodeTellrawComponent(trimmed); err == nil {
			return component
		}
	}
	return protocol.AppendNBTString(make([]byte, 0, len(display)+4), display)
}
