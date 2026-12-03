//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import "gmcs/internal/protocol"

// commandArguments 返回命令的参数/子命令树（用于 Declare Commands 提示）。
// 这里只覆盖服务端实际支持的多参数语法；未列出的命令使用 commandSpec
// 的单一 ArgName。literal 子命令（如 /time set）在树中保持 literal 类型，
// 客户端会按层级显示参数提醒。
func commandArguments(name string) []protocol.CommandArg {
	str := func(name string, executable bool, children ...protocol.CommandArg) protocol.CommandArg {
		return protocol.CommandArg{Name: name, Parser: protocol.BrigadierStringParser, Executable: executable, Children: children}
	}
	lit := func(name string, executable bool, children ...protocol.CommandArg) protocol.CommandArg {
		return protocol.CommandArg{Name: name, Literal: true, Executable: executable, Children: children}
	}
	player := func() protocol.CommandArg { return str("player", true) }
	switch name {
	case "help":
		return []protocol.CommandArg{str("command", true)}
	case "gamemode":
		return []protocol.CommandArg{{
			Name: "mode", Parser: protocol.GameModeParser, Executable: true,
			Children: []protocol.CommandArg{player()},
		}}
	case "time":
		return []protocol.CommandArg{
			lit("set", false, str("value", true)),
			lit("add", false, str("value", true)),
			lit("query", true, str("mode", true)),
		}
	case "weather":
		return []protocol.CommandArg{str("type", true, str("seconds", true))}
	case "gamerule":
		return []protocol.CommandArg{str("rule", true, str("value", true))}
	case "give":
		return []protocol.CommandArg{str("item", true, str("count", true, player()))}
	case "xp", "experience":
		return []protocol.CommandArg{
			lit("add", false, str("amount", true, player())),
			lit("set", false, str("amount", true, player())),
			lit("query", true, player()),
		}
	case "summon":
		return []protocol.CommandArg{str("entity", true,
			str("x", false, str("y", false, str("z", true))),
		)}
	case "enchant":
		return []protocol.CommandArg{str("enchantment", true, str("level", true))}
	case "effect":
		return []protocol.CommandArg{
			lit("give", false, str("player", false), str("effect", true, str("seconds", true, str("amplifier", true)))),
			lit("clear", false, str("player", true), str("effect", true)),
		}
	case "tp":
		return []protocol.CommandArg{str("target", true)}
	}
	return nil
}
