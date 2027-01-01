//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"strings"
	"unicode/utf8"

	"gmcs/internal/protocol"
)

// handleTeamMsgCommand 实现 /teammsg <消息>（/tm 别名）：只发送给同队在线玩家。
func (s *Server) handleTeamMsgCommand(player *session, argument string) {
	if s == nil || player == nil || !player.isJoined() {
		return
	}
	message := strings.TrimSpace(sanitizeChatCommandText(argument))
	if message == "" {
		player.tryWrite(protocol.EncodeSystemChat("用法：/teammsg <消息>"))
		return
	}
	if utf8.RuneCountInString(message) > maxChatCommandLength {
		player.tryWrite(protocol.EncodeSystemChat("消息过长（最多 256 个字符）"))
		return
	}
	s.scoreboardMu.Lock()
	var team *scoreboardTeam
	for _, candidate := range s.teams {
		if candidate == nil {
			continue
		}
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
	display := sanitizeChatCommandText(team.display)
	if display == "" {
		display = sanitizeChatCommandText(team.name)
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
