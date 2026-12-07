//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"log/slog"
	"time"

	"gmcs/internal/protocol"
	"gmcs/internal/registry"
)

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
	if recipient == nil || sender == nil || !recipient.isJoined() {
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
	if action == "" {
		sender.tryWrite(protocol.EncodeSystemChat("用法：/me <动作>"))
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
	if targetName == "" || message == "" {
		sender.tryWrite(protocol.EncodeSystemChat("用法：/msg <玩家> <消息>"))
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
