//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"strings"

	"gmcs/internal/protocol"
)

// handleTeamMsgCommand 实现 /teammsg <消息>（/tm 别名）：只发送给同队在线玩家。
func (s *Server) handleTeamMsgCommand(player *session, argument string) {
	message := strings.TrimSpace(argument)
	if message == "" {
		player.tryWrite(protocol.EncodeSystemChat("用法：/teammsg <消息>"))
		return
	}
	s.scoreboardMu.Lock()
	var team *scoreboardTeam
	for _, candidate := range s.teams {
		if _, ok := candidate.members[player.name]; ok {
			team = candidate
			break
		}
	}
	if team == nil {
		s.scoreboardMu.Unlock()
		player.tryWrite(protocol.EncodeSystemChat("你不在任何队伍中"))
		return
	}
	display := team.display
	if display == "" {
		display = team.name
	}
	s.scoreboardMu.Unlock()
	line := display + " " + player.name + ": " + message
	packet := protocol.EncodeSystemChat(line)
	for _, target := range s.playerSnapshot() {
		if target == nil || !target.isJoined() {
			continue
		}
		s.scoreboardMu.Lock()
		_, member := team.members[target.name]
		s.scoreboardMu.Unlock()
		if member {
			target.tryWrite(packet)
		}
	}
}
