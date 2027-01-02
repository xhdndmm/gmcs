//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"log/slog"
	"strings"
	"time"
	"unicode/utf8"

	"gmcs/internal/protocol"
	"gmcs/internal/registry"
)

const maxChatCommandLength = 256

// sanitizeChatCommandText 移除 ASCII 控制字符（0x00–0x1F、0x7F），避免日志注入与客户端异常渲染。
func sanitizeChatCommandText(s string) string {
	// UTF-8 multi-byte sequences never contain bytes < 0x80, so scanning bytes
	// for < 0x20 || == 0x7f is exact and avoids allocating on clean strings.
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c < 0x20 || c == 0x7f {
			var b strings.Builder
			b.Grow(len(s) - 1)
			if i > 0 {
				b.WriteString(s[:i])
			}
			last := i + 1
			for j := i + 1; j < len(s); j++ {
				cj := s[j]
				if cj < 0x20 || cj == 0x7f {
					if j > last {
						b.WriteString(s[last:j])
					}
					last = j + 1
				}
			}
			if last < len(s) {
				b.WriteString(s[last:])
			}
			return b.String()
		}
	}
	return s
}

// resolveChatTypeIDs 查询命令聊天使用的 chat_type 注册表 ID。缺失时回退到
// 普通 chat 类型，命令仍可发送，但客户端显示样式可能不同。
func (s *Server) resolveChatTypeIDs() {
	lookup := func(name string) int32 {
		id, ok := registry.ChatTypeID(name)
		if !ok {
			slog.Warn("缺少 chat_type 注册表条目，命令聊天将回退到普通 chat", "entry", name)
			return registry.ChatTypeChatID
		}
		return id
	}
	s.chatTypeEmoteID = lookup("minecraft:emote_command")
	s.chatTypeMsgIncomingID = lookup("minecraft:msg_command_incoming")
	s.chatTypeMsgOutgoingID = lookup("minecraft:msg_command_outgoing")
}

// sendCommandChat 向单个接收者发送一条服务器生成的未签名玩家聊天。
// chatTypeID 选择 emote/msg 样式，targetName 仅 msg outgoing 使用。
func (s *Server) sendCommandChat(recipient, sender *session, content string, chatTypeID int32, targetName string) {
	if s == nil || recipient == nil || sender == nil || !recipient.isJoined() {
		return
	}
	content = sanitizeChatCommandText(content)
	if len(content) > maxChatCommandLength && utf8.RuneCountInString(content) > maxChatCommandLength {
		return
	}
	data := protocol.PlayerChatData{
		GlobalIndex: recipient.nextChatGlobalIndex(),
		SenderUUID:  sender.uuid,
		Message:     content,
		Timestamp:   time.Now().UnixMilli(),
		DisplayName: sender.name,
		ChatTypeID:  chatTypeID,
		TargetName:  targetName,
	}
	recipient.tryWrite(protocol.EncodePlayerChatMessage(data))
}

// executeMeCommand 对应 /me：向所有在线玩家广播 emote 聊天。
func (s *Server) executeMeCommand(sender *session, action string) {
	if s == nil || sender == nil || !sender.isJoined() {
		return
	}
	action = r1910TrimSpace(sanitizeChatCommandText(action))
	if action == "" {
		sender.tryWrite(protocol.EncodeSystemChat("用法：/me <动作>"))
		return
	}
	if len(action) > maxChatCommandLength && utf8.RuneCountInString(action) > maxChatCommandLength {
		sender.tryWrite(protocol.EncodeSystemChat("消息过长（最多 256 个字符）"))
		return
	}
	for _, recipient := range s.playerSnapshot() {
		s.sendCommandChat(recipient, sender, action, s.chatTypeEmoteID, "")
	}
	slog.Info("command me", "name", sender.name, "message", action)
}

// executeMsgCommand 对应 /msg、/tell、/w：向目标发送 incoming，向发送者
// 发送 outgoing；目标可以大小写不敏感匹配。
func (s *Server) executeMsgCommand(sender *session, targetName, message string) {
	if s == nil || sender == nil || !sender.isJoined() {
		return
	}
	targetName = r1910TrimSpace(sanitizeChatCommandText(targetName))
	message = r1910TrimSpace(sanitizeChatCommandText(message))
	if targetName == "" || message == "" {
		sender.tryWrite(protocol.EncodeSystemChat("用法：/msg <玩家> <消息>"))
		return
	}
	if len(message) > maxChatCommandLength && utf8.RuneCountInString(message) > maxChatCommandLength {
		sender.tryWrite(protocol.EncodeSystemChat("消息过长（最多 256 个字符）"))
		return
	}
	target := s.findJoinedPlayer(targetName)
	if target == nil {
		sender.tryWrite(protocol.EncodeSystemChat("找不到玩家：" + targetName))
		return
	}
	s.sendCommandChat(target, sender, message, s.chatTypeMsgIncomingID, "")
	if target != sender {
		s.sendCommandChat(sender, sender, message, s.chatTypeMsgOutgoingID, target.name)
	}
	slog.Info("command msg", "from", sender.name, "to", target.name, "message", message)
}
