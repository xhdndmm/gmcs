//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"encoding/binary"
	"math"
	"sync"

	"gmcs/internal/protocol"
)

var commandArgumentsCache = sync.OnceValue(func() map[string][]protocol.CommandArg {
	cache := make(map[string][]protocol.CommandArg, len(commands))
	for _, cmd := range commands {
		if args := buildCommandArguments(cmd.Name); len(args) > 0 {
			cache[cmd.Name] = args
		}
	}
	return cache
})

// commandArguments 返回命令的参数/子命令树（用于 Declare Commands 提示）。
// 结构尽量贴近原版 Brigadier 树；literal 子命令保持 literal 类型。
// 已知范围的整数使用 BrigadierIntegerParser；资源/标签等仍用 string parser，
// 由服务端执行时给出具体错误。
func commandArguments(name string) []protocol.CommandArg {
	return commandArgumentsCache()[name]
}

var r1710EntityFlags = [4][1]byte{{0}, {1}, {2}, {3}}

func buildCommandArguments(name string) []protocol.CommandArg {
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
	intArg := func(name string, minValue, maxValue int32, executable bool, children ...protocol.CommandArg) protocol.CommandArg {
		properties := make([]byte, 9)
		properties[0] = 3 // 同时带 min 与 max
		binary.BigEndian.PutUint32(properties[1:5], uint32(minValue))
		binary.BigEndian.PutUint32(properties[5:9], uint32(maxValue))
		return protocol.CommandArg{
			Name: name, Parser: protocol.BrigadierIntegerParser, Executable: executable,
			Properties: properties, Children: children,
		}
	}
	floatArg := func(name string, minValue, maxValue float32, executable bool, children ...protocol.CommandArg) protocol.CommandArg {
		properties := make([]byte, 9)
		properties[0] = 3
		binary.BigEndian.PutUint32(properties[1:5], math.Float32bits(minValue))
		binary.BigEndian.PutUint32(properties[5:9], math.Float32bits(maxValue))
		return protocol.CommandArg{
			Name: name, Parser: protocol.BrigadierFloatParser, Executable: executable,
			Properties: properties, Children: children,
		}
	}
	doubleArg := func(name string, minValue, maxValue float64, executable bool, children ...protocol.CommandArg) protocol.CommandArg {
		properties := make([]byte, 17)
		properties[0] = 3
		binary.BigEndian.PutUint64(properties[1:9], math.Float64bits(minValue))
		binary.BigEndian.PutUint64(properties[9:17], math.Float64bits(maxValue))
		return protocol.CommandArg{
			Name: name, Parser: protocol.BrigadierDoubleParser, Executable: executable,
			Properties: properties, Children: children,
		}
	}
	timeArg := func(name string, minTicks int32, executable bool, children ...protocol.CommandArg) protocol.CommandArg {
		properties := make([]byte, 4)
		binary.BigEndian.PutUint32(properties, uint32(minTicks))
		return protocol.CommandArg{
			Name: name, Parser: protocol.TimeParser, Executable: executable,
			Properties: properties, Children: children,
		}
	}
	boolArg := func(name string, executable bool, children ...protocol.CommandArg) protocol.CommandArg {
		return protocol.CommandArg{
			Name: name, Parser: protocol.BrigadierBoolParser, Executable: executable,
			Children: children,
		}
	}
	entity := func(single, executable bool, children ...protocol.CommandArg) protocol.CommandArg {
		flags := byte(2) // players, multiple
		if single {
			flags = 3 // players, single
		}
		return protocol.CommandArg{Name: "targets", Parser: protocol.EntityParser, Executable: executable, Properties: r1710EntityFlags[flags][:], Children: children}
	}
	entityAny := func(single, executable bool, children ...protocol.CommandArg) protocol.CommandArg {
		flags := byte(0) // all entities, multiple
		if single {
			flags = 1 // all entities, single
		}
		return protocol.CommandArg{Name: "entities", Parser: protocol.EntityParser, Executable: executable, Properties: r1710EntityFlags[flags][:], Children: children}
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
	case "playsound":
		return []protocol.CommandArg{str("sound", false,
			str("source", false,
				entity(false, false,
					arg("pos", protocol.Vec3Parser, false,
						str("volume", true, str("pitch", true, str("min_volume", true)))))))}
	case "stopsound":
		return []protocol.CommandArg{entity(false, false, str("source", true, str("sound", true)))}
	case "title":
		return []protocol.CommandArg{entity(false, false,
			lit("title", false, greedy("title")),
			lit("subtitle", false, greedy("subtitle")),
			lit("actionbar", false, greedy("actionbar")),
			lit("times", false, intArg("fadeIn", 0, 2147483647, false, intArg("stay", 0, 2147483647, false, intArg("fadeOut", 0, 2147483647, true)))),
			lit("clear", true), lit("reset", true))}
	case "bossbar":
		return []protocol.CommandArg{
			lit("add", false, str("id", false, greedy("name"))),
			lit("remove", false, str("id", true)),
			lit("list", true),
			lit("get", false, str("id", false,
				lit("value", true), lit("max", true), lit("players", true), lit("visible", true))),
			lit("set", false, str("id", false,
				lit("name", false, greedy("name")),
				lit("color", false, str("color", true)),
				lit("style", false, str("style", true)),
				lit("value", false, intArg("value", 0, 2147483647, true)),
				lit("max", false, intArg("max", 1, 2147483647, true)),
				lit("visible", false, boolArg("visible", true)),
				lit("players", false, entity(false, true)))),
		}
	case "particle":
		return []protocol.CommandArg{str("name", false,
			arg("pos", protocol.Vec3Parser, false,
				arg("delta", protocol.Vec3Parser, false,
					floatArg("speed", 0, math.MaxFloat32, true,
						intArg("count", 0, 1000000, true,
							lit("force", true, entity(false, true)),
							lit("normal", true, entity(false, true)))))))}
	case "fill":
		strict := lit("strict", true)
		return []protocol.CommandArg{arg("from", protocol.BlockPosParser, false,
			arg("to", protocol.BlockPosParser, false,
				arg("block", protocol.BlockStateParser, true,
					strict,
					lit("replace", true, strict, arg("filter", protocol.BlockPredicateParser, true, strict)),
					lit("keep", true, strict), lit("destroy", true, strict),
					lit("hollow", true, strict), lit("outline", true, strict))))}
	case "clone":
		return []protocol.CommandArg{arg("from", protocol.BlockPosParser, false,
			arg("to", protocol.BlockPosParser, false,
				arg("destination", protocol.BlockPosParser, false,
					lit("replace", true), lit("masked", true),
					lit("filtered", false, arg("filter", protocol.BlockStateParser, true)))))}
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
		return []protocol.CommandArg{
			lit("clear", false, timeArg("duration", 1, true)),
			lit("rain", false, timeArg("duration", 1, true)),
			lit("thunder", false, timeArg("duration", 1, true)),
		}
	case "gamerule":
		return []protocol.CommandArg{str("rule", true, str("value", true))}
	case "give":
		return []protocol.CommandArg{arg("item", protocol.ItemStackParser, true,
			intArg("count", 1, 6400, true, entity(false, true)))}
	case "item":
		return []protocol.CommandArg{
			lit("replace", false,
				lit("entity", false, entity(true, false, str("slot", false,
					lit("with", false, arg("item", protocol.ItemStackParser, true,
						intArg("count", 1, 6400, true)))))),
				lit("block", false, arg("pos", protocol.BlockPosParser, false, str("slot", false,
					lit("with", false, arg("item", protocol.ItemStackParser, true,
						intArg("count", 1, 6400, true))))))),
			lit("modify", false,
				lit("entity", false, entity(true, false, str("slot", false,
					lit("set_count", false, intArg("count", 1, 6400, true)),
					lit("set_damage", false, floatArg("damage", 0, 1, true)),
					lit("set_name", false, greedy("name"))))),
				lit("block", false, arg("pos", protocol.BlockPosParser, false, str("slot", false,
					lit("set_count", false, intArg("count", 1, 6400, true)),
					lit("set_damage", false, floatArg("damage", 0, 1, true)),
					lit("set_name", false, greedy("name")))))),
		}
	case "fetchprofile":
		return []protocol.CommandArg{str("name", true)}
	case "xp", "experience":
		return []protocol.CommandArg{
			lit("add", false, intArg("amount", 1, 1000000, true, entity(false, true))),
			lit("set", false, intArg("amount", 1, 1000000, true, entity(false, true))),
			lit("query", true, entity(false, true)),
		}
	case "enchant":
		return []protocol.CommandArg{
			entity(false, false, str("enchantment", false, intArg("level", 1, 255, true))),
			str("enchantment", false, intArg("level", 1, 255, true)),
		}
	case "effect":
		return []protocol.CommandArg{
			lit("give", false, entity(false, false), str("effect", false,
				intArg("seconds", 1, 1000000, true, intArg("amplifier", 0, 255, true)))),
			lit("clear", false, entity(false, true), str("effect", true)),
		}
	case "tp":
		return []protocol.CommandArg{entityAny(false, true),
			entity(true, true),
			arg("location", protocol.Vec3Parser, true,
				arg("rotation", protocol.RotationParser, true)),
		}
	case "clear":
		return []protocol.CommandArg{entity(false, true, str("item", true, intArg("count", 0, 1000000, true)))}
	case "kill":
		return []protocol.CommandArg{entityAny(false, true)}
	case "ban-ip":
		return []protocol.CommandArg{str("ip", false, str("reason", true))}
	case "pardon-ip":
		return []protocol.CommandArg{str("ip", true)}
	case "forceload":
		return []protocol.CommandArg{
			lit("add", false, arg("from", protocol.BlockPosParser, false, arg("to", protocol.BlockPosParser, true))),
			lit("remove", false, arg("from", protocol.BlockPosParser, true)),
			lit("query", true, arg("pos", protocol.BlockPosParser, true)),
		}
	case "random":
		return []protocol.CommandArg{
			lit("value", false, intArg("min", -2147483648, 2147483647, false, intArg("max", -2147483648, 2147483647, true))),
			lit("roll", false, intArg("max", 1, 2147483647, true)),
		}
	case "tick":
		return []protocol.CommandArg{
			lit("freeze", true), lit("unfreeze", true),
			lit("step", true, intArg("steps", 1, 1000000, true)),
			lit("rate", false, intArg("rate", 1, 10000, true)),
			lit("query", true),
		}
	case "ride":
		return []protocol.CommandArg{entity(false, false,
			lit("mount", false, entityAny(true, true)),
			lit("dismount", true))}
	case "damage":
		return []protocol.CommandArg{entityAny(false, false,
			floatArg("amount", 0, math.MaxFloat32, true, str("damageType", true,
				lit("at", false, arg("pos", protocol.Vec3Parser, true)),
				lit("by", false, str("entity", true, lit("from", false, str("cause", true)))))))}
	case "kick":
		return []protocol.CommandArg{entity(false, true, greedy("reason"))}
	case "dimension":
		return []protocol.CommandArg{arg("dimension", protocol.DimensionParser, true)}
	case "data":
		return []protocol.CommandArg{
			lit("get", false,
				lit("entity", false, entity(true, true, str("path", true))),
				lit("block", false, arg("pos", protocol.BlockPosParser, true, str("path", true)))),
			lit("merge", false,
				lit("entity", false, entity(true, false, str("nbt", true))),
				lit("block", false, arg("pos", protocol.BlockPosParser, false, str("nbt", true)))),
			lit("modify", false,
				lit("entity", false, entity(true, false, str("path", false, str("operation", false, str("value", true))))),
				lit("block", false, arg("pos", protocol.BlockPosParser, false, str("path", false, str("operation", false, str("value", true)))))),
			lit("remove", false,
				lit("entity", false, entity(true, false, str("path", true))),
				lit("block", false, arg("pos", protocol.BlockPosParser, false, str("path", true)))),
		}
	case "locate":
		return []protocol.CommandArg{lit("biome", false, str("biome", true))}
	case "tag":
		return []protocol.CommandArg{entityAny(false, false,
			lit("add", false, str("tag", true)),
			lit("remove", false, str("tag", true)),
			lit("list", true))}
	case "op":
		return []protocol.CommandArg{str("player", true, intArg("level", 1, 4, true))}
	case "deop":
		return []protocol.CommandArg{str("player", true)}
	case "ban":
		return []protocol.CommandArg{str("player", true, greedy("reason"))}
	case "pardon":
		return []protocol.CommandArg{str("player", true)}
	case "banlist":
		return []protocol.CommandArg{}
	case "save-off", "save-on", "stop":
		return []protocol.CommandArg{}
	case "whitelist":
		return []protocol.CommandArg{
			lit("on", true), lit("off", true),
			lit("add", false, str("player", true)),
			lit("remove", false, str("player", true)),
			lit("list", true), lit("reload", true),
		}
	case "team":
		return []protocol.CommandArg{
			lit("add", false, str("team", true, str("display_name", true))),
			lit("remove", false, str("team", true)),
			lit("empty", false, str("team", true)),
			lit("join", false, str("team", false, str("members", true))),
			lit("leave", false, str("members", true)),
			lit("list", true, str("team", true)),
			lit("modify", false, str("team", false, str("option", false, str("value", true)))),
		}
	case "scoreboard":
		return []protocol.CommandArg{
			lit("objectives", false,
				lit("add", false, str("objective", false, str("criteria", true, str("display", true)))),
				lit("remove", false, str("objective", true)),
				lit("modify", false, str("objective", false, str("option", false, str("value", true)))),
				lit("list", true),
				lit("setdisplay", false, str("slot", false, str("objective", true)))),
			lit("players", false,
				lit("set", false, entityAny(false, false, str("objective", false, intArg("score", -2147483648, 2147483647, true)))),
				lit("add", false, entityAny(false, false, str("objective", false, intArg("score", -2147483648, 2147483647, true)))),
				lit("remove", false, entityAny(false, false, str("objective", false, intArg("score", -2147483648, 2147483647, true)))),
				lit("get", false, entityAny(false, false, str("objective", true))),
				lit("reset", false, entityAny(false, false, str("objective", true))),
				lit("operation", false, entityAny(false, false, str("objective", false,
					str("operation", false, entityAny(false, false, str("source_objective", true)))))),
				lit("list", true)),
		}
	case "attribute":
		return []protocol.CommandArg{entity(false, false,
			str("attribute", false,
				lit("get", true),
				lit("base", false,
					lit("get", true),
					lit("set", false, doubleArg("value", -math.MaxFloat64, math.MaxFloat64, true))),
				lit("modifier", false,
					lit("add", false, str("uuid", false, str("name", false,
						doubleArg("value", -math.MaxFloat64, math.MaxFloat64, false,
							str("operation", true))))),
					lit("remove", false, str("uuid", true)),
					lit("value", false, lit("get", false, str("uuid", true))))))}
	case "schedule":
		return []protocol.CommandArg{
			lit("function", false, str("function", false, timeArg("time", 0, true))),
			lit("clear", false, str("function", true)),
		}
	case "spreadplayers":
		return []protocol.CommandArg{doubleArg("centerX", -30000000, 30000000, false,
			doubleArg("centerZ", -30000000, 30000000, false,
				floatArg("spreadDistance", 0, math.MaxFloat32, false,
					floatArg("maxRange", 1, math.MaxFloat32, false,
						boolArg("respectTeams", false,
							entity(false, true))))))}
	case "transfer":
		return []protocol.CommandArg{str("host", true, intArg("port", 1, 65535, true))}
	case "worldborder":
		return []protocol.CommandArg{
			lit("set", false, doubleArg("distance", 1, 59999968, true)),
			lit("center", false, doubleArg("x", -30000000, 30000000, false, doubleArg("z", -30000000, 30000000, true))),
			lit("damage", false, floatArg("damagePerBlock", 0, math.MaxFloat32, false, intArg("seconds", 0, 2147483647, false, intArg("maxDamage", 0, 2147483647, true)))),
			lit("get", true), lit("list", true),
			lit("warn", false, intArg("distance", 0, 2147483647, true, intArg("time", 0, 2147483647, true))),
			lit("warning", false, doubleArg("distance", 0, 2147483647, false, intArg("time", 0, 2147483647, true))),
		}
	case "fillbiome":
		return []protocol.CommandArg{arg("from", protocol.BlockPosParser, false,
			arg("to", protocol.BlockPosParser, false, str("biome", true)))}
	case "place":
		return []protocol.CommandArg{
			lit("feature", false, str("feature", true, arg("pos", protocol.BlockPosParser, true))),
			lit("structure", false, str("structure", true, arg("pos", protocol.BlockPosParser, true))),
			lit("jigsaw", false, str("start_pool", false, str("target_pool", true, arg("pos", protocol.BlockPosParser, true)))),
			lit("template", false, str("template", true,
				arg("pos", protocol.BlockPosParser, true,
					str("rotation", true,
						str("mirror", true,
							floatArg("integrity", 0, 1, true,
								intArg("seed", -2147483648, 2147483647, true,
									lit("strict", true)))))))),
		}
	case "say", "teammsg", "tm", "me":
		return []protocol.CommandArg{greedy("message")}
	case "msg", "tell", "w":
		return []protocol.CommandArg{entity(false, false, greedy("message"))}
	case "tellraw":
		return []protocol.CommandArg{entity(false, false, greedy("message"))}
	case "spawnpoint":
		return []protocol.CommandArg{entity(false, true, arg("pos", protocol.Vec3Parser, true))}
	case "setworldspawn":
		return []protocol.CommandArg{arg("pos", protocol.Vec3Parser, true)}
	case "difficulty":
		return []protocol.CommandArg{str("difficulty", true)}
	case "loot":
		return []protocol.CommandArg{
			lit("give", false, entity(false, false, lit("loot", false, str("source", true)))),
			lit("spawn", false, arg("targetPos", protocol.Vec3Parser, false, lit("loot", false, str("source", true)))),
			lit("insert", false, arg("targetPos", protocol.BlockPosParser, false, lit("loot", false, str("source", true)))),
			lit("replace", false, lit("block", false,
				arg("targetPos", protocol.BlockPosParser, false, str("slot", false,
					lit("loot", false, str("source", true))))),
				lit("entity", false, entity(false, false, str("slot", false,
					lit("loot", false, str("source", true)))))),
		}
	case "function":
		return []protocol.CommandArg{str("name", true, greedy("arguments"))}
	case "advancement":
		return []protocol.CommandArg{
			lit("grant", false, entity(false, false, str("advancement", false,
				lit("only", false, str("criterion", true)),
				lit("until", false, str("criterion", true))))),
			lit("revoke", false, entity(false, false, str("advancement", false,
				lit("only", false, str("criterion", true)),
				lit("until", false, str("criterion", true))))),
		}
	case "recipe":
		return []protocol.CommandArg{
			lit("give", false, entity(false, false, str("recipe", true))),
			lit("take", false, entity(false, false, str("recipe", true))),
		}
	case "execute":
		run := lit("run", false, greedy("command"))
		condition := []protocol.CommandArg{
			lit("block", false, arg("pos", protocol.BlockPosParser, false, arg("block", protocol.BlockStateParser, false, run))),
			lit("blocks", false, arg("start", protocol.BlockPosParser, false, arg("end", protocol.BlockPosParser, false, arg("destination", protocol.BlockPosParser, false,
				lit("all", false, run), lit("masked", false, run))))),
			lit("entity", false, entityAny(false, false, run)),
			lit("score", false, entity(false, false, str("objective", false, str("operation", false, str("source", false, str("sourceObjective", true)))))),
			lit("data", false, lit("entity", false, entityAny(false, false, str("path", false, run)))),
			lit("block", false, arg("pos", protocol.BlockPosParser, false, str("path", false, run))),
		}
		ifClause := lit("if", false, condition...)
		unlessClause := lit("unless", false, condition...)
		ifClause.Executable = false
		unlessClause.Executable = false
		store := lit("store", false,
			lit("result", false, lit("score", false, entity(false, false, str("objective", true, run)))),
			lit("success", false, lit("score", false, entity(false, false, str("objective", true, run)))),
			lit("result", false, lit("bossbar", false, str("id", false, lit("value", false, run)))),
			lit("success", false, lit("bossbar", false, str("id", false, lit("value", false, run)))),
			lit("result", false, lit("storage", false, str("target", false, str("path", false, str("type", false, str("scale", true)))))),
			lit("success", false, lit("storage", false, str("target", false, str("path", false, str("type", false, str("scale", true)))))),
			lit("result", false, lit("entity", false, entity(false, false, str("path", false, str("type", false, str("scale", true)))))),
			lit("success", false, lit("entity", false, entity(false, false, str("path", false, str("type", false, str("scale", true)))))),
			lit("result", false, lit("block", false, arg("pos", protocol.BlockPosParser, false, str("path", false, str("type", false, str("scale", true)))))),
			lit("success", false, lit("block", false, arg("pos", protocol.BlockPosParser, false, str("path", false, str("type", false, str("scale", true)))))),
		)
		return []protocol.CommandArg{
			lit("run", false, greedy("command")),
			lit("as", false, entity(false, false, run)),
			lit("at", false, entityAny(false, false, run)),
			lit("positioned", false,
				arg("pos", protocol.Vec3Parser, false, run),
				lit("as", false, entity(false, false, run)),
				lit("over", false, arg("heightmap", protocol.BlockPosParser, false, run))),
			lit("rotated", false,
				arg("rot", protocol.RotationParser, false, run),
				lit("as", false, entity(false, false, run))),
			lit("align", false, str("axes", false, run)),
			lit("anchored", false, lit("eyes", false, run), lit("feet", false, run)),
			lit("facing", false,
				arg("pos", protocol.Vec3Parser, false, run),
				lit("entity", false, entity(false, false, lit("eyes", false, run), lit("feet", false, run)))),
			lit("in", false, arg("dimension", protocol.DimensionParser, false, run)),
			ifClause, unlessClause, store,
		}
	}
	return nil
}
