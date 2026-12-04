//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import "gmcs/internal/protocol"

// commandArguments 返回命令的参数/子命令树（用于 Declare Commands 提示）。
// 结构尽量贴近原版 Brigadier 树；literal 子命令保持 literal 类型。
// 带范围/注册表属性的参数（如整数、资源标签）仍用 string parser，
// 由服务端执行时给出具体错误，避免声明与解析器属性不一致。
func commandArguments(name string) []protocol.CommandArg {
	str := func(name string, executable bool, children ...protocol.CommandArg) protocol.CommandArg {
		return protocol.CommandArg{Name: name, Parser: protocol.BrigadierStringParser, Executable: executable, Children: children}
	}
	arg := func(name string, parser int32, executable bool, children ...protocol.CommandArg) protocol.CommandArg {
		return protocol.CommandArg{Name: name, Parser: parser, Executable: executable, Children: children}
	}
	lit := func(name string, executable bool, children ...protocol.CommandArg) protocol.CommandArg {
		return protocol.CommandArg{Name: name, Literal: true, Executable: executable, Children: children}
	}
	greedy := func(name string) protocol.CommandArg {
		return protocol.CommandArg{Name: name, Parser: protocol.BrigadierStringParser, Greedy: true, Executable: true}
	}
	entity := func(single, executable bool, children ...protocol.CommandArg) protocol.CommandArg {
		flags := byte(2) // players, multiple
		if single {
			flags = 3 // players, single
		}
		return protocol.CommandArg{Name: "targets", Parser: protocol.EntityParser, Executable: executable, Properties: []byte{flags}, Children: children}
	}
	entityAny := func(single, executable bool, children ...protocol.CommandArg) protocol.CommandArg {
		flags := byte(0) // all entities, multiple
		if single {
			flags = 1 // all entities, single
		}
		return protocol.CommandArg{Name: "entities", Parser: protocol.EntityParser, Executable: executable, Properties: []byte{flags}, Children: children}
	}
	switch name {
	case "help":
		return []protocol.CommandArg{str("command", true)}
	case "gamemode":
		return []protocol.CommandArg{arg("mode", protocol.GameModeParser, true, entity(true, true))}
	case "setblock":
		return []protocol.CommandArg{arg("pos", protocol.BlockPosParser, false,
			arg("block", protocol.BlockStateParser, true,
				lit("replace", true), lit("keep", true), lit("destroy", true)))}
	case "fill":
		return []protocol.CommandArg{arg("from", protocol.BlockPosParser, false,
			arg("to", protocol.BlockPosParser, false,
				arg("block", protocol.BlockStateParser, true,
					lit("replace", true), lit("keep", true), lit("destroy", true),
					lit("hollow", true), lit("outline", true))))}
	case "summon":
		return []protocol.CommandArg{str("entity", true,
			arg("pos", protocol.Vec3Parser, true))}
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
		return []protocol.CommandArg{arg("item", protocol.ItemStackParser, true,
			str("count", true, entity(false, true)))}
	case "xp", "experience":
		return []protocol.CommandArg{
			lit("add", false, str("amount", true, entity(false, true))),
			lit("set", false, str("amount", true, entity(false, true))),
			lit("query", true, entity(false, true)),
		}
	case "enchant":
		return []protocol.CommandArg{
			entity(false, false, str("enchantment", false, str("level", true))),
			str("enchantment", false, str("level", true)),
		}
	case "effect":
		return []protocol.CommandArg{
			lit("give", false, entity(false, false), str("effect", false, str("seconds", true, str("amplifier", true)))),
			lit("clear", false, entity(false, true), str("effect", true)),
		}
	case "tp":
		return []protocol.CommandArg{entityAny(false, true),
			entity(true, true),
			arg("location", protocol.Vec3Parser, true,
				arg("rotation", protocol.RotationParser, true)),
		}
	case "clear":
		return []protocol.CommandArg{entity(false, true, str("item", true, str("count", true)))}
	case "kill":
		return []protocol.CommandArg{entityAny(false, true)}
	case "kick":
		return []protocol.CommandArg{entity(false, true)}
	case "dimension":
		return []protocol.CommandArg{arg("dimension", protocol.DimensionParser, true)}
	case "execute":
		run := lit("run", false, greedy("command"))
		return []protocol.CommandArg{
			lit("run", false, greedy("command")),
			lit("as", false, entity(false, false, run)),
			lit("at", false, entityAny(false, false, run)),
			lit("positioned", false, str("x", false, str("y", false, str("z", false, run)))),
			lit("rotated", false, str("yaw", false, str("pitch", false, run))),
		}
	}
	return nil
}
