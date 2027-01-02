//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"log/slog"
	"strconv"
	"strings"

	"gmcs/internal/protocol"
)

// consoleHelpText 是服务器控制台支持的命令说明。
const consoleHelpText = `控制台命令：
  help                 显示此帮助
  list                 列出在线玩家
  seed                 显示世界种子
  say <消息>           向所有玩家发送服务器消息
  save-all             立即保存世界、玩家与实体
  op <玩家> [等级]      授予管理员权限（1-4）
  deop <玩家>           移除管理员权限
  stop                 优雅停止服务器
`

const (
	maxConsoleCommandLen  = 4096
	r1909ConsoleTooLong   = "命令过长（最大 4096 字节）"
	r1909ConsoleSayPrefix = "[Server] "
)

// ExecuteConsoleCommand 执行一条服务器控制台命令（不经过玩家权限校验）。
// 控制台与游戏内命令一样接受可选的前导 "/"。返回应打印的文本，以及是否
// 请求停止服务器；停止由启动器负责取消 Serve context。
func (s *Server) ExecuteConsoleCommand(line string) (output string, stop bool) {
	if s == nil {
		return "服务器未初始化", false
	}
	if len(line) > maxConsoleCommandLen {
		return r1909ConsoleTooLong, false
	}
	fields, err := splitCommandTokens(line)
	if err != nil {
		return "命令语法错误：" + err.Error(), false
	}
	if len(fields) == 0 {
		return "", false
	}
	name := lowerASCII(strings.TrimPrefix(fields[0], "/"))
	args := fields[1:]
	switch name {
	case "help", "?":
		return consoleHelpText, false
	case "list":
		names := s.onlineNames()
		var buf [128]byte
		b := append(buf[:0], "当前有 "...)
		b = strconv.AppendInt(b, int64(len(names)), 10)
		b = append(b, '/')
		b = strconv.AppendInt(b, int64(s.serverMaxPlayers()), 10)
		b = append(b, " 名玩家在线："...)
		for i, n := range names {
			if i > 0 {
				b = append(b, ", "...)
			}
			b = append(b, n...)
		}
		return string(b), false
	case "seed":
		if len(args) > 0 {
			return "用法：seed", false
		}
		var buf [64]byte
		b := append(buf[:0], "世界种子："...)
		b = strconv.AppendInt(b, s.config.WorldSeed, 10)
		return string(b), false
	case "say":
		var message string
		if len(args) == 1 {
			message = strings.TrimSpace(args[0])
		} else if len(args) > 1 {
			message = strings.TrimSpace(strings.Join(args, " "))
		}
		if message == "" {
			return "用法：say <消息>", false
		}
		s.broadcastPacket(protocol.EncodeSystemChat(r1909ConsoleSayPrefix + message))
		slog.Info("console say", "message", message)
		return "已广播：" + message, false
	case "save-all", "save":
		if len(args) > 1 || (len(args) == 1 && !r1102EqualFoldASCII(args[0], "flush")) {
			return "用法：save-all [flush]", false
		}
		if err := s.saveAllWorlds(); err != nil {
			return "保存失败：" + err.Error(), false
		}
		slog.Info("console save-all")
		return "已保存全部世界。", false
	case "op":
		if len(args) < 1 || len(args) > 2 {
			return "用法：op <玩家> [等级 1-4]", false
		}
		if len(args[0]) > maxSessionUsernameLen || hasControlChar(args[0]) {
			return "玩家名无效", false
		}
		level := 4
		if len(args) == 2 {
			parsed, err := strconv.Atoi(args[1])
			if err != nil || parsed < 1 || parsed > 4 {
				return "等级必须是 1–4", false
			}
			level = parsed
		}
		s.opsCommandMu.Lock()
		err := s.setOpLevel(args[0], level)
		s.opsCommandMu.Unlock()
		if err != nil {
			return "保存管理员名单失败：" + err.Error(), false
		}
		s.sendPlayerPermissionLevel(args[0], level)
		var buf [96]byte
		b := append(buf[:0], "已将 "...)
		b = append(b, args[0]...)
		b = append(b, " 设为管理员（等级 "...)
		b = strconv.AppendInt(b, int64(level), 10)
		b = append(b, "）"...)
		return string(b), false
	case "deop":
		if len(args) != 1 {
			return "用法：deop <玩家>", false
		}
		if len(args[0]) > maxSessionUsernameLen || hasControlChar(args[0]) {
			return "玩家名无效", false
		}
		s.opsCommandMu.Lock()
		err := s.removeOpLevel(args[0])
		s.opsCommandMu.Unlock()
		if err != nil {
			return "保存管理员名单失败：" + err.Error(), false
		}
		s.sendPlayerPermissionLevel(args[0], 0)
		return "已移除管理员 " + args[0], false
	case "stop", "end":
		slog.Info("console stop")
		return "正在停止服务器...", true
	default:
		return "未知控制台命令：" + name + "（输入 help 查看可用命令）", false
	}
}
