//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"log/slog"
	"sync"

	"gmcs/internal/config"
	"gmcs/internal/protocol"
)

type r2007GamemodeCommandEntry struct {
	cmd commandSpec
	ok  bool
}

var r2007GamemodeCommand = sync.OnceValue(func() r2007GamemodeCommandEntry {
	cmd, ok := commandByName("gamemode")
	return r2007GamemodeCommandEntry{cmd: cmd, ok: ok}
})

// changeGameMode 是 /gamemode 与 F3+F4 Change Game Mode 包共用的结算路径。
// announce 为 false 时只发 Game Event（F3+F4 原版不在聊天栏提示）。
func (s *Server) changeGameMode(actor, target *session, mode config.GameMode, announce bool) {
	if s == nil || actor == nil || target == nil {
		return
	}
	if mode > config.GameModeSpectator {
		return
	}
	target.setGameMode(uint8(mode))
	// Game Event（reason 3 = 切换游戏模式，值为模式 ID）。
	target.tryWrite(protocol.EncodeGameEvent(3, float32(mode)))
	// 1.21.11 ServerPlayer.setGameMode 随后发送 Player Abilities：
	// 旁观者必须拿到 invulnerable+flying+allow flying，客户端才会进入
	// 无碰撞/飞行状态；创造模式带 creative 位。只发 Game Event 时客户端
	// 游戏模式变了但仍保留旧能力，表现为“旁观者不能穿墙/飞行”。
	target.tryWrite(protocol.EncodePlayerAbilities(
		gameModeAbilityFlags(mode), 0.05, 0.1))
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

// gameModeAbilityFlags 返回 Player Abilities 的 flags 位（1.21.11
// ServerPlayer.onUpdateAbilities 的口径）。生存/冒险关闭飞行；旁观者
// 无敌 + 飞行 + 允许飞行；创造模式再追加 creative 位。
func gameModeAbilityFlags(mode config.GameMode) uint8 {
	switch mode {
	case config.GameModeCreative:
		return 0x0F
	case config.GameModeSpectator:
		return 0x07
	default:
		return 0
	}
}

// handleChangeGameModePacket 处理客户端 F3+F4 游戏模式切换器发来的包。
// 与原版一致，只有拥有 /gamemode 权限（等级 2 或对应节点）的玩家可以使用。
func (s *Server) handleChangeGameModePacket(player *session, mode int32) {
	if s == nil || player == nil {
		return
	}
	entry := r2007GamemodeCommand()
	if !entry.ok || !s.canUseCommand(player, entry.cmd) {
		player.tryWrite(protocol.EncodeSystemChat(permissionDeniedMessage(entry.cmd)))
		return
	}
	if mode < 0 || mode > 3 {
		return
	}
	s.changeGameMode(player, player, config.GameMode(mode), false)
}
