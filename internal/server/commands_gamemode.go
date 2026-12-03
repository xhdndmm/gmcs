//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"log/slog"

	"gmcs/internal/config"
	"gmcs/internal/protocol"
)

// changeGameMode 是 /gamemode 与 F3+F4 Change Game Mode 包共用的结算路径。
// announce 为 false 时只发 Game Event（F3+F4 原版不在聊天栏提示）。
func (s *Server) changeGameMode(actor, target *session, mode config.GameMode, announce bool) {
	if target == nil {
		return
	}
	target.setGameMode(uint8(mode))
	// Game Event（reason 3 = 切换游戏模式，值为模式 ID）。
	target.tryWrite(protocol.EncodeGameEvent(3, float32(mode)))
	name, _ := config.GameModeName(mode)
	if announce {
		if target == actor {
			actor.tryWrite(protocol.EncodeSystemChat("已将你的游戏模式设为 " + name))
		} else {
			target.tryWrite(protocol.EncodeSystemChat("你的游戏模式已被 " + actor.name + " 设为 " + name))
			actor.tryWrite(protocol.EncodeSystemChat("已将 " + target.name + " 的游戏模式设为 " + name))
		}
	}
	slog.Info("game mode changed", "name", target.name, "by", actor.name, "mode", name)
}

// handleChangeGameModePacket 处理客户端 F3+F4 游戏模式切换器发来的包。
// 与原版一致，只有拥有 /gamemode 权限（等级 2 或对应节点）的玩家可以使用。
func (s *Server) handleChangeGameModePacket(player *session, mode int32) {
	command, ok := commandByName("gamemode")
	if !ok || !s.canUseCommand(player, command) {
		player.tryWrite(protocol.EncodeSystemChat(permissionDeniedMessage(command)))
		return
	}
	if mode < 0 || mode > 3 {
		return
	}
	s.changeGameMode(player, player, config.GameMode(mode), false)
}
