//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"fmt"
	"log/slog"
	"math"
	"sort"
	"strconv"
	"strings"
	"sync"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
	"gmcs/internal/world/vanilla"
)

// 命令系统：命令表（名称、参数、权限等级与权限节点）、权限判定、
// 命令执行与 Tab 补全。
//
// 权限模型：
//   - 每个命令声明一个最低权限等级（0 = 所有玩家）与一个权限节点；
//   - ops 名单中的玩家按等级放行（name 等价 4 级）；
//   - 拥有权限节点（permissions 配置）的玩家同样放行，可用于在不授予
//     管理员等级的前提下开放单个命令；
//   - 命令树与 Tab 补全都按同一判定过滤，执行时再次校验。

// commandSpec 描述一个命令。
type commandSpec struct {
	Name string
	// ArgName/ArgParser 是命令的唯一参数（空表示无参数）。
	ArgName   string
	ArgParser int32
	// Executable 表示带 Args 的命令本身也可执行（如 /help [command]）。
	Executable bool
	// Level 是使用命令所需的最低权限等级（0 = 所有玩家）。
	Level int
	// Node 是使用命令所需的权限节点（空表示无节点）。
	Node string
}

// commands 是全部内建命令（顺序即 /help 与命令树顺序）。
var commands = []commandSpec{
	{Name: "help", Executable: true},
	{Name: "list"},
	{Name: "spawn"},
	{Name: "spawnpoint", ArgName: "[player] [x y z]", Level: 2, Node: "gmcs.command.spawnpoint"},
	{Name: "setworldspawn", ArgName: "[x y z]", Level: 2, Node: "gmcs.command.setworldspawn"},
	{Name: "playsound", ArgName: "sound [source] [targets] [x y z] [volume] [pitch] [min_volume]", Level: 2, Node: "gmcs.command.playsound"},
	{Name: "stopsound", ArgName: "targets [source] [sound]", Level: 2, Node: "gmcs.command.stopsound"},
	{Name: "seed", Level: 2, Node: "gmcs.command.seed"},
	{Name: "say", ArgName: "message", Level: 2, Node: "gmcs.command.say"},
	{Name: "tellraw", ArgName: "targets message", Level: 2, Node: "gmcs.command.tellraw"},
	{Name: "title", ArgName: "targets action", Level: 2, Node: "gmcs.command.title"},
	{Name: "bossbar", ArgName: "action", Level: 2, Node: "gmcs.command.bossbar"},
	{Name: "particle", ArgName: "name", Level: 2, Node: "gmcs.command.particle"},
	{Name: "me", ArgName: "action"},
	{Name: "msg", ArgName: "target message"},
	{Name: "tell", ArgName: "target message"},
	{Name: "w", ArgName: "target message"},
	{Name: "teammsg", ArgName: "message", Node: "gmcs.command.teammsg"},
	{Name: "tm", ArgName: "message", Node: "gmcs.command.teammsg"},
	{Name: "gamemode", ArgName: "mode [player]", Level: 2, Node: "gmcs.command.gamemode"},
	{Name: "setblock", ArgName: "block", Level: 2, Node: "gmcs.command.setblock"},
	{Name: "fill", ArgName: "region", Level: 2, Node: "gmcs.command.fill"},
	{Name: "clone", ArgName: "region", Level: 2, Node: "gmcs.command.clone"},
	{Name: "summon", ArgName: "entity", Level: 2, Node: "gmcs.command.summon"},
	{Name: "effect", ArgName: "effect", Level: 2, Node: "gmcs.command.effect"},
	{Name: "enchant", ArgName: "enchantment", Level: 2, Node: "gmcs.command.enchant"},
	{Name: "tp", ArgName: "target", Level: 2, Node: "gmcs.command.tp"},
	{Name: "give", ArgName: "target", Level: 2, Node: "gmcs.command.give"},
	{Name: "item", ArgName: "replace entity|block", Level: 2, Node: "gmcs.command.item"},
	{Name: "loot", ArgName: "give|spawn", Level: 2, Node: "gmcs.command.loot"},
	{Name: "time", ArgName: "value", Level: 2, Node: "gmcs.command.time"},
	{Name: "weather", ArgName: "type", Level: 2, Node: "gmcs.command.weather"},
	{Name: "difficulty", ArgName: "difficulty", Executable: true, Level: 2, Node: "gmcs.command.difficulty"},
	{Name: "worldborder", ArgName: "action", Level: 2, Node: "gmcs.command.worldborder"},
	{Name: "gamerule", ArgName: "rule", Level: 2, Node: "gmcs.command.gamerule"},
	{Name: "xp", ArgName: "amount", Level: 2, Node: "gmcs.command.xp"},
	{Name: "experience", ArgName: "amount", Level: 2, Node: "gmcs.command.xp"},
	{Name: "clear", ArgName: "target", Level: 2, Node: "gmcs.command.clear"},
	{Name: "recipe", ArgName: "give|take <targets> <recipe>", Level: 2, Node: "gmcs.command.recipe"},
	{Name: "fetchprofile", ArgName: "name|uuid", Level: 2, Node: "gmcs.command.fetchprofile"},
	{Name: "kick", ArgName: "player", Level: 3, Node: "gmcs.command.kick"},
	{Name: "kill", ArgName: "target", Level: 3, Node: "gmcs.command.kill"},
	{Name: "damage", ArgName: "target amount [type] [at|by]", Level: 2, Node: "gmcs.command.damage"},
	{Name: "ride", ArgName: "target mount|dismount", Level: 2, Node: "gmcs.command.ride"},
	{Name: "tick", ArgName: "action", Level: 3, Node: "gmcs.command.tick"},
	{Name: "random", ArgName: "value|roll", Level: 2, Node: "gmcs.command.random"},
	{Name: "spreadplayers", ArgName: "center spreadDistance maxRange respectTeams targets", Level: 2, Node: "gmcs.command.spreadplayers"},
	{Name: "forceload", ArgName: "action", Level: 2, Node: "gmcs.command.forceload"},
	{Name: "ban-ip", ArgName: "ip [reason]", Level: 3, Node: "gmcs.command.ban"},
	{Name: "pardon-ip", ArgName: "ip", Level: 3, Node: "gmcs.command.ban"},
	{Name: "dimension", ArgName: "name", Level: 3, Node: "gmcs.command.dimension"},
	{Name: "execute", ArgName: "command", Level: 2, Node: "gmcs.command.execute"},
	{Name: "function", ArgName: "name", Level: 2, Node: "gmcs.command.function"},
	{Name: "schedule", ArgName: "function|clear", Level: 2, Node: "gmcs.command.schedule"},
	{Name: "advancement", ArgName: "grant|revoke <targets> <advancement> [only <criterion>]", Level: 2, Node: "gmcs.command.advancement"},
	{Name: "attribute", ArgName: "targets attribute action", Level: 2, Node: "gmcs.command.attribute"},
	{Name: "data", ArgName: "action", Level: 2, Node: "gmcs.command.data"},
	{Name: "locate", ArgName: "type", Level: 2, Node: "gmcs.command.locate"},
	{Name: "tag", ArgName: "targets", Level: 2, Node: "gmcs.command.tag"},
	{Name: "scoreboard", ArgName: "action", Level: 2, Node: "gmcs.command.scoreboard"},
	{Name: "team", ArgName: "action", Level: 2, Node: "gmcs.command.team"},
	{Name: "whitelist", ArgName: "action", Level: 3, Node: "gmcs.command.whitelist"},
	{Name: "save-all", Level: 3, Node: "gmcs.command.save-all"},
	{Name: "reload", Level: 2, Node: "gmcs.command.reload"},
	{Name: "stop", Level: 4, Node: "gmcs.command.stop"},
	{Name: "save-off", Level: 4, Node: "gmcs.command.save-off"},
	{Name: "save-on", Level: 4, Node: "gmcs.command.save-on"},
	{Name: "ban", ArgName: "player [reason]", Level: 3, Node: "gmcs.command.ban"},
	{Name: "pardon", ArgName: "player", Level: 3, Node: "gmcs.command.ban"},
	{Name: "banlist", Executable: true, Level: 3, Node: "gmcs.command.ban"},
	{Name: "op", ArgName: "player [level]", Level: 3, Node: "gmcs.command.op"},
	{Name: "deop", ArgName: "player", Level: 3, Node: "gmcs.command.op"},
	{Name: "version"},
	{Name: "fillbiome", ArgName: "from to biome", Level: 2, Node: "gmcs.command.fillbiome"},
	{Name: "place", ArgName: "feature|structure|jigsaw|template", Level: 2, Node: "gmcs.command.place"},
	{Name: "transfer", ArgName: "host [port]", Level: 3, Node: "gmcs.command.transfer"},
	{Name: "stopwatch", ArgName: "create|query|restart|remove", Level: 2, Node: "gmcs.command.stopwatch"},
	{Name: "waypoint", ArgName: "list|modify", Level: 2, Node: "gmcs.command.waypoint"},
	{Name: "datapack", ArgName: "create|list|enable|disable", Level: 2, Node: "gmcs.command.datapack"},
}

var r1510CommandIndex = func() map[string]commandSpec {
	index := make(map[string]commandSpec, len(commands))
	for _, command := range commands {
		index[command.Name] = command
	}
	return index
}()

var commandIndex = sync.OnceValue(func() map[string]commandSpec {
	return r1510CommandIndex
})

// commandByName 按名查找命令。
func commandByName(name string) (commandSpec, bool) {
	command, ok := r1510CommandIndex[name]
	return command, ok
}

// serverCommands 返回服务器向客户端声明的命令（按玩家权限过滤；
// 与原版一致：无权限的命令不出现在命令树中）。
func (s *Server) serverCommands(player *session) []protocol.CommandDef {
	defs := make([]protocol.CommandDef, 0, len(commands))
	for _, command := range commands {
		if !s.canUseCommand(player, command) {
			continue
		}
		args := commandArguments(command.Name)
		if len(args) > 0 {
			// 保留 commandSpec 的 ArgName/ArgParser 作为描述性元数据（编码时
			// Args 优先），供帮助/诊断与旧测试读取。
			defs = append(defs, protocol.CommandDef{
				Name: command.Name, ArgName: command.ArgName, ArgParser: command.ArgParser,
				Args: args, Executable: command.Executable,
			})
			continue
		}
		defs = append(defs, protocol.CommandDef{
			Name:       command.Name,
			ArgName:    command.ArgName,
			ArgParser:  command.ArgParser,
			Executable: command.Executable,
		})
	}
	return defs
}

// canUseCommand 报告玩家是否可以使用该命令（等级或权限节点任一满足）。
func (s *Server) canUseCommand(player *session, command commandSpec) bool {
	if s == nil || player == nil {
		return false
	}
	// 服务器自身的函数执行来源（#minecraft:load / tick 与 /schedule）
	// 与原版控制台一样不受玩家权限限制。
	if player.system {
		if player.systemLevel > 0 {
			return player.systemLevel >= command.Level
		}
		return true
	}
	if s.opLevel(player.name) >= command.Level {
		return true
	}
	return s.hasNode(player.name, command.Node)
}

// hasNode 报告玩家是否拥有权限节点（大小写不敏感；支持 "*"、
// "gmcs.command.*" 前缀通配与 "*" 玩家名（所有玩家））。
func (s *Server) hasNode(name, node string) bool {
	if node == "" {
		return false
	}
	for _, granted := range s.permissionIndex[toLowerIfNeeded(name)] {
		if nodeMatches(granted, node) {
			return true
		}
	}
	for _, granted := range s.permissionIndex["*"] {
		if nodeMatches(granted, node) {
			return true
		}
	}
	return false
}

// nodeMatches 报告授权节点 granted 是否覆盖目标节点 node（大小写不敏感）。
func nodeMatches(granted, node string) bool {
	g := toLowerIfNeeded(granted)
	n := toLowerIfNeeded(node)
	if g == "*" || g == n {
		return true
	}
	if prefix, ok := strings.CutSuffix(g, "*"); ok {
		return strings.HasPrefix(n, prefix)
	}
	return false
}

// buildPermissionIndex 把配置中的权限表转换为小写名索引
// （玩家名统一小写，便于大小写不敏感匹配）。
func buildPermissionIndex(cfg config.Config) map[string][]string {
	index := make(map[string][]string, len(cfg.Permissions)+1)
	for name, nodes := range cfg.Permissions {
		key := toLowerIfNeeded(r1510TrimSpace(name))
		if key == "" {
			continue
		}
		for _, node := range nodes {
			trimmed := r1510TrimSpace(node)
			if trimmed == "" {
				continue
			}
			index[key] = append(index[key], trimmed)
		}
	}
	return index
}

// opLevel 返回玩家在 ops 名单中的权限等级（0 = 非管理员）。
// 名单项支持 "name"（等价 name:4，同原版 /op）与 "name:level"（1–4）。
func (s *Server) opLevel(name string) int {
	s.opsMu.Lock()
	defer s.opsMu.Unlock()
	ops := s.config.Ops
	if len(ops) == 0 {
		return 0
	}
	for _, entry := range ops {
		if strings.IndexByte(entry, ':') < 0 {
			entryName := r1510TrimSpace(entry)
			if entryName != "" && strings.EqualFold(entryName, name) {
				return 4
			}
			continue
		}
		entryName, level := splitOpEntry(entry)
		if entryName != "" && strings.EqualFold(entryName, name) {
			return level
		}
	}
	return 0
}

// splitOpEntry 解析 ops 列表项：返回玩家名与权限等级（缺省/无效等级按 4，
// 超出 1–4 时截断）。
func splitOpEntry(entry string) (string, int) {
	trimmed := r1510TrimSpace(entry)
	if index := strings.LastIndex(trimmed, ":"); index >= 0 {
		if parsed, err := strconv.Atoi(r1510TrimSpace(trimmed[index+1:])); err == nil {
			name := r1510TrimSpace(trimmed[:index])
			if name == "" {
				return "", 0
			}
			return name, min(max(parsed, 1), 4)
		}
	}
	return trimmed, 4
}

// handleCommand 执行玩家发送的命令。客户端提交的命令字符串带前导 "/"
// （与聊天输入一致），如 "/say hello"。
func (s *Server) handleCommand(player *session, commandLine string) {
	s.handleCommandWithSource(player, player, commandSourceForSession(player), commandLine)
}

// rawCommandArgument 返回命令名之后的原始参数字符串，保留 JSON 需要的引号。
func rawCommandArgument(commandLine string) string {
	s := commandLine
	// Fast path: skip leading ASCII spaces/tabs.
	i := 0
	for i < len(s) && (s[i] == ' ' || s[i] == '\t' || s[i] == '\r' || s[i] == '\n') {
		i++
	}
	if i < len(s) && s[i] == '/' {
		i++
		for i < len(s) && (s[i] == ' ' || s[i] == '\t' || s[i] == '\r' || s[i] == '\n') {
			i++
		}
	}
	// If any non-ASCII whitespace might remain, fall back to strings.TrimSpace.
	if i < len(s) && s[i] >= 0x80 {
		line := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(commandLine), "/"))
		if sp := strings.IndexAny(line, " \t"); sp >= 0 {
			return strings.TrimSpace(line[sp+1:])
		}
		return ""
	}
	// Advance past command name.
	for i < len(s) && s[i] != ' ' && s[i] != '\t' && s[i] != '\r' && s[i] != '\n' {
		i++
	}
	if i >= len(s) {
		return ""
	}
	// Skip separator whitespace.
	for i < len(s) && (s[i] == ' ' || s[i] == '\t' || s[i] == '\r' || s[i] == '\n') {
		i++
	}
	if i >= len(s) {
		return ""
	}
	// Trim trailing ASCII whitespace.
	j := len(s)
	for j > i && (s[j-1] == ' ' || s[j-1] == '\t' || s[j-1] == '\r' || s[j-1] == '\n') {
		j--
	}
	if j > i && s[j-1] >= 0x80 {
		return strings.TrimSpace(s[i:j])
	}
	return s[i:j]
}

// splitCommandNameAndArgFast extracts the command name and argument string
// without allocating token slices or joining strings for simple ASCII
// single-space-separated commands with no quotes or escapes.
func splitCommandNameAndArgFast(commandLine string) (rawName, argument string, ok bool) {
	if len(commandLine) > maxCommandLineLen {
		return "", "", false
	}
	s := commandLine
	// Trim leading/trailing ASCII spaces.
	start := 0
	for start < len(s) && s[start] == ' ' {
		start++
	}
	end := len(s)
	for end > start && s[end-1] == ' ' {
		end--
	}
	if start >= end {
		return "", "", true
	}
	s = s[start:end]
	if s[0] == '/' {
		s = s[1:]
		if len(s) == 0 {
			return "", "", true
		}
	}
	firstSpace := -1
	tokenCount := 1
	prevSpace := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 0x80 || c < ' ' || c == '\'' || c == '"' || c == '\\' {
			return "", "", false
		}
		if c == ' ' {
			if prevSpace {
				return "", "", false
			}
			if firstSpace < 0 {
				firstSpace = i
			}
			prevSpace = true
		} else {
			if prevSpace {
				tokenCount++
				if tokenCount > maxCommandTokens {
					return "", "", false
				}
				prevSpace = false
			}
		}
	}
	if firstSpace < 0 {
		return s, "", true
	}
	return s[:firstSpace], s[firstSpace+1:], true
}

// handleCommandWithSource 执行一条命令，允许 /execute 指定不同于执行者的
// 命令来源（位置/朝向/维度）与 actor（默认操作对象）。
// executor 用于权限、审计和命令树过滤；actor 是命令默认作用对象。
func (s *Server) handleCommandWithSource(executor, player *session, source commandSource, commandLine string) {
	if s == nil || executor == nil || player == nil {
		return
	}
	var fields []string
	var rawName, argument string
	if fastName, fastArg, ok := splitCommandNameAndArgFast(commandLine); ok {
		if fastName == "" {
			return
		}
		rawName = fastName
		argument = fastArg
	} else {
		var err error
		fields, err = splitCommandTokens(commandLine)
		if err != nil {
			player.tryWrite(protocol.EncodeSystemChat("命令语法错误：" + err.Error()))
			return
		}
		if len(fields) == 0 {
			return
		}
		rawName = fields[0]
		if len(rawName) > 0 && rawName[0] == '/' {
			rawName = rawName[1:]
		}
		if len(fields) == 2 {
			argument = fields[1]
		} else if len(fields) > 2 {
			argument = strings.Join(fields[1:], " ")
		}
	}
	name := toLowerIfNeeded(rawName)
	if name == "" {
		return
	}
	command, ok := commandByName(name)
	if !ok {
		if hint := s.suggestCommand(executor, name); hint != "" {
			player.tryWrite(protocol.EncodeSystemChat("未知命令：" + name + "（你是不是想输入 /" + hint + "？）"))
		} else {
			player.tryWrite(protocol.EncodeSystemChat("未知命令：" + name + "（输入 /help 查看可用命令）"))
		}
		return
	}
	if !s.canUseCommand(executor, command) {
		player.tryWrite(protocol.EncodeSystemChat(permissionDeniedMessage(command)))
		return
	}
	s.auditLog("command", "player", executor.name, "command", commandLine)
	switch name {
	case "help":
		argument := strings.TrimSpace(argument)
		if argument == "" {
			player.tryWrite(protocol.EncodeSystemChat(s.helpText(executor)))
			return
		}
		rawTarget := argument
		if len(rawTarget) > 0 && rawTarget[0] == '/' {
			rawTarget = rawTarget[1:]
		}
		targetName := toLowerIfNeeded(rawTarget)
		target, ok := commandByName(targetName)
		if !ok || !s.canUseCommand(executor, target) {
			if hint := s.suggestCommand(executor, targetName); hint != "" {
				player.tryWrite(protocol.EncodeSystemChat("未知命令：" + argument + "（你是不是想输入 /" + hint + "？）"))
			} else {
				player.tryWrite(protocol.EncodeSystemChat("未知命令：" + argument + "（输入 /help 查看可用命令）"))
			}
			return
		}
		description := commandDescriptions[target.Name]
		if description == "" {
			description = "/" + target.Name + " — 无说明"
		}
		player.tryWrite(protocol.EncodeSystemChat(description))
	case "list":
		names := s.onlineNames()
		player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf(
			"当前有 %d/%d 名玩家在线：%s", len(names), s.serverMaxPlayers(), strings.Join(names, ", "))))
	case "seed":
		// 原版 /seed 是无参数命令；多写的参数必须在解析阶段拒绝，
		// 不能静默忽略后照常输出种子。
		if len(fields) > 1 || (fields == nil && argument != "") {
			player.tryWrite(protocol.EncodeSystemChat("用法：/seed"))
			return
		}
		player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf("世界种子：%d", s.config.WorldSeed)))
	case "tellraw":
		// tellraw 的 JSON 内含双引号；不能使用已去掉引号的 fields 拼接。
		s.executeTellRawCommand(player, source, rawCommandArgument(commandLine))
	case "title":
		s.handleTitleCommand(player, source, rawCommandArgument(commandLine))
	case "bossbar":
		s.handleBossBarCommand(player, source, rawCommandArgument(commandLine))
	case "particle":
		s.handleParticleCommand(player, source, argument)
	case "say":
		message := argument
		if message == "" {
			player.tryWrite(protocol.EncodeSystemChat("用法：/say <消息>"))
			return
		}
		s.broadcastPacket(protocol.EncodeSystemChat("[Server] " + message))
		slog.Info("server say", "name", player.name, "message", message)
	case "me":
		s.executeMeCommand(player, strings.TrimSpace(argument))
	case "teammsg", "tm":
		s.handleTeamMsgCommand(player, argument)
	case "msg", "tell", "w":
		if fields == nil {
			target, rest, ok := strings.Cut(argument, " ")
			if !ok || target == "" || rest == "" {
				player.tryWrite(protocol.EncodeSystemChat("用法：/msg <玩家> <消息>"))
				return
			}
			s.executeMsgCommand(player, target, rest)
		} else {
			if len(fields) < 3 {
				player.tryWrite(protocol.EncodeSystemChat("用法：/msg <玩家> <消息>"))
				return
			}
			s.executeMsgCommand(player, fields[1], strings.Join(fields[2:], " "))
		}
	case "spawn":
		player.teleportToSpawn()
	case "spawnpoint":
		var args []string
		if fields != nil {
			args = fields[1:]
		} else if argument != "" {
			args = strings.Split(argument, " ")
		}
		s.executeSpawnpointCommand(executor, player, source, args)
	case "setworldspawn":
		var args []string
		if fields != nil {
			args = fields[1:]
		} else if argument != "" {
			args = strings.Split(argument, " ")
		}
		s.executeSetWorldSpawnCommand(player, source, args)
	case "playsound":
		s.handlePlaySoundCommand(player, source, argument)
	case "stopsound":
		s.handleStopSoundCommand(player, source, argument)
	case "gamemode":
		args := strings.Fields(strings.ToLower(argument))
		if len(args) < 1 || len(args) > 2 {
			player.tryWrite(protocol.EncodeSystemChat("用法：/gamemode <survival|creative|adventure|spectator> [玩家]"))
			return
		}
		mode, ok := config.GameModeID(args[0])
		if !ok {
			player.tryWrite(protocol.EncodeSystemChat("未知游戏模式：" + args[0]))
			return
		}
		targets := []*session{player}
		if len(args) == 2 {
			resolved, err := s.resolveCommandTargetsFrom(player, source, args[1])
			if err != nil {
				player.tryWrite(protocol.EncodeSystemChat(err.Error()))
				return
			}
			targets = resolved
		}
		for _, target := range targets {
			s.changeGameMode(player, target, mode, true)
		}
	case "setblock":
		s.handleSetBlockCommand(player, source, argument)
	case "fill":
		s.handleFillCommand(player, source, rawCommandArgument(commandLine))
	case "clone":
		s.handleCloneCommand(player, source, rawCommandArgument(commandLine))
	case "summon":
		// NBT 字符串中的引号可能包含逗号/空格；必须传回原始参数，
		// 不能使用已被 splitCommandTokens 去掉引号的 fields。
		s.handleSummonCommand(player, source, rawCommandArgument(commandLine))
	case "effect":
		s.handleEffectCommand(player, source, argument)
	case "enchant":
		s.handleEnchantCommand(player, source, argument)
	case "tp":
		s.handleTeleportCommand(player, source, argument)
	case "give":
		s.handleGiveCommand(player, source, argument)
	case "item":
		s.handleItemCommand(player, source, rawCommandArgument(commandLine))
	case "loot":
		s.handleLootCommand(player, source, argument)
	case "time":
		s.handleTimeCommand(player, argument)
	case "weather":
		s.handleWeatherCommand(player, argument)
	case "difficulty":
		s.handleDifficultyCommand(player, argument)
	case "worldborder":
		s.handleWorldBorderCommand(player, argument)
	case "gamerule":
		s.handleGameRuleCommand(player, argument)
	case "xp", "experience":
		s.handleXPCommand(player, source, argument)
	case "clear":
		s.handleClearCommand(player, source, argument)
	case "recipe":
		s.handleRecipeCommand(player, source, argument)
	case "fetchprofile":
		s.handleFetchProfileCommand(player, argument)
	case "kill":
		s.handleKillCommand(player, source, argument)
	case "damage":
		s.handleDamageCommand(player, source, argument)
	case "ride":
		s.handleRideCommand(player, source, argument)
	case "tick":
		s.handleTickCommand(player, argument)
	case "random":
		s.handleRandomCommand(player, argument)
	case "spreadplayers":
		s.handleSpreadPlayersCommand(player, source, argument)
	case "forceload":
		s.handleForceloadCommand(player, source, argument)
	case "ban-ip", "pardon-ip":
		s.handleBanIPCommand(player, name, argument)
	case "dimension":
		s.handleDimensionCommand(player, argument)
	case "execute":
		// execute run 需要保留 tellraw JSON 的原始引号，不能传已拼接的
		// fields；handleExecuteCommand 自己按 Brigadier 词法切分。
		s.handleExecuteCommand(executor, player, source, rawCommandArgument(commandLine))
	case "function":
		// 宏参数是 JSON 对象，含引号；必须传原始参数而不是已去掉引号的 fields。
		s.handleFunctionCommand(executor, player, source, rawCommandArgument(commandLine), 0)
	case "schedule":
		s.handleScheduleCommand(player, argument)
	case "stopwatch":
		s.handleStopwatchCommand(player, argument)
	case "waypoint":
		s.handleWaypointCommand(player, source, argument)
	case "datapack":
		s.handleDatapackCommand(player, rawCommandArgument(commandLine))
	case "data":
		s.handleDataCommand(player, source, rawCommandArgument(commandLine))
	case "advancement":
		s.handleAdvancementCommand(player, source, argument)
	case "attribute":
		s.handleAttributeCommand(player, source, argument)
	case "locate":
		s.handleLocateCommand(player, source, argument)
	case "tag":
		s.handleTagCommand(player, source, argument)
	case "scoreboard":
		// 原始参数保留引号：objectives add 的 JSON 文本组件显示名需要完整
		// 的 {"text":"..."}（splitCommandTokens 会去掉引号）。
		s.handleScoreboardCommand(player, source, rawCommandArgument(commandLine))
	case "team":
		s.handleTeamCommand(player, source, argument)
	case "whitelist":
		s.handleWhitelistCommand(player, argument)
	case "ban", "pardon", "banlist":
		s.handleBanCommand(player, name, argument)
	case "op", "deop":
		s.handleOpCommand(player, name, argument)
	case "version":
		s.handleVersionCommand(player)
	case "fillbiome":
		s.handleFillBiomeCommand(player, source, argument)
	case "place":
		s.handlePlaceCommand(player, source, argument)
	case "transfer":
		s.handleTransferCommand(player, argument)
	case "stop":
		s.requestStop()
		player.tryWrite(protocol.EncodeSystemChat("正在关闭服务器..."))
	case "save-off":
		s.savesOff.Store(true)
		player.tryWrite(protocol.EncodeSystemChat("自动保存已关闭（显式 /save-all 仍会保存）"))
	case "save-on":
		s.savesOff.Store(false)
		player.tryWrite(protocol.EncodeSystemChat("自动保存已开启"))
	case "save-all":
		if err := s.saveAllWorlds(); err != nil {
			player.tryWrite(protocol.EncodeSystemChat("保存失败：" + err.Error()))
			return
		}
		player.tryWrite(protocol.EncodeSystemChat("已保存全部世界。"))
		slog.Info("worlds saved", "by", player.name)
	case "reload":
		if err := s.reloadAllDatapacks(); err != nil {
			player.tryWrite(protocol.EncodeSystemChat("重新加载数据包失败：" + err.Error()))
			return
		}
		player.tryWrite(protocol.EncodeSystemChat("Reloaded data packs"))
		slog.Info("data packs reloaded", "by", player.name)
	case "kick":
		fields := strings.Fields(argument)
		if len(fields) == 0 {
			player.tryWrite(protocol.EncodeSystemChat("用法：/kick <玩家名|选择器> [原因]"))
			return
		}
		victims, err := s.resolveCommandTargetsFrom(player, source, fields[0])
		if err != nil {
			player.tryWrite(protocol.EncodeSystemChat(err.Error()))
			return
		}
		reason := strings.Join(fields[1:], " ")
		callerLevel := s.callerOpLevel(executor)
		for _, victim := range victims {
			if s.opLevel(victim.name) > callerLevel {
				player.tryWrite(protocol.EncodeSystemChat("权限不足：不能踢出高于自身等级的管理员 " + victim.name))
				continue
			}
			// 发送断开提示后由异步 writer 写完再关闭（读循环随即退出）。
			message := "Kicked by an operator"
			if reason != "" {
				message += ": " + reason
			}
			victim.kickWithMessage(message)
			broadcast := victim.name + " was kicked by " + executor.name
			if reason != "" {
				broadcast += ": " + reason
			}
			s.broadcastPacket(protocol.EncodeSystemChat(broadcast))
			slog.Info("player kicked", "name", victim.name, "by", executor.name, "reason", reason)
			s.auditLog("kick", "player", victim.name, "by", executor.name, "reason", reason)
		}
	}
}

// handleGameRuleCommand 实现 /gamerule：
//
//	/gamerule                      列出全部已实现规则
//	/gamerule <rule>               查询规则
//	/gamerule <rule> <value>       设置规则并立即写入 level.json
func (s *Server) handleGameRuleCommand(player *session, argument string) {
	fields := strings.Fields(argument)
	if len(fields) == 0 {
		lines := make([]string, 0, len(gameRuleSpecs))
		for _, spec := range gameRuleSpecs {
			value, _ := s.rules.get(spec.name)
			lines = append(lines, spec.name+" = "+value)
		}
		player.tryWrite(protocol.EncodeSystemChat(strings.Join(lines, "\n")))
		return
	}
	if len(fields) > 2 {
		player.tryWrite(protocol.EncodeSystemChat("用法：/gamerule [规则] [值]"))
		return
	}
	name := fields[0]
	canonical, known := normalizeGameRuleName(name)
	if len(fields) == 1 {
		if !known {
			if mig, legacy := legacyGameRuleMigrations[name]; legacy {
				player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf("未知游戏规则：%s（1.21.11 已迁移为 %s）", name, mig.canonical)))
				return
			}
			player.tryWrite(protocol.EncodeSystemChat("未知游戏规则：" + name))
			return
		}
		value, _ := s.rules.get(canonical)
		player.tryWrite(protocol.EncodeSystemChat(canonical + " = " + value))
		return
	}
	if err := s.rules.set(name, fields[1]); err != nil {
		player.tryWrite(protocol.EncodeSystemChat(err.Error()))
		return
	}
	if err := s.saveLevelState(); err != nil {
		player.tryWrite(protocol.EncodeSystemChat("规则已应用，但保存失败：" + err.Error()))
		return
	}
	value, _ := s.rules.get(canonical)
	player.tryWrite(protocol.EncodeSystemChat("已将 " + canonical + " 设为 " + value))
	slog.Info("gamerule changed", "name", player.name, "rule", canonical, "value", value)
}

// handleTeleportCommand 实现原版 /tp 的主要语法：
//
//	/tp <目标玩家>                         传送到目标玩家
//	/tp <目标> <目的地玩家>                 传送到另一名玩家
//	/tp <x> <y> <z>                       传送到坐标
//	/tp <目标> <x> <y> <z>                把目标传送到坐标
//	/tp <目标> <x> <y> <z> <yaw> <pitch>  同时设置朝向
//
// 目标支持玩家名与 @p/@a/@r/@s；坐标支持绝对、~ 相对与 ^ 局部坐标。
func (s *Server) handleTeleportCommand(player *session, source commandSource, argument string) {
	fields := strings.Fields(argument)
	if len(fields) >= 7 && strings.EqualFold(fields[4], "facing") {
		s.handleTeleportFacingCommand(player, source, fields)
		return
	}
	switch len(fields) {
	case 1:
		destination, err := s.findCommandTargetFrom(player, source, fields[0])
		if err != nil {
			player.tryWrite(protocol.EncodeSystemChat(err.Error()))
			return
		}
		dx, dy, dz, yaw, pitch := destination.playerPosition()
		if err := player.teleportTo(destination.dimensionID(), dx, dy, dz, yaw, pitch); err != nil {
			player.tryWrite(protocol.EncodeSystemChat("传送失败。"))
		}
	case 2:
		targets, err := s.resolveCommandEntitiesFrom(player, source, fields[0])
		if err != nil {
			player.tryWrite(protocol.EncodeSystemChat(err.Error()))
			return
		}
		destination, err := s.findCommandTargetFrom(player, source, fields[1])
		if err != nil {
			player.tryWrite(protocol.EncodeSystemChat(err.Error()))
			return
		}
		dx, dy, dz, yaw, pitch := destination.playerPosition()
		for _, target := range targets {
			if err := s.teleportCommandEntity(target, destination.dimensionID(), dx, dy, dz, yaw, pitch); err != nil {
				player.tryWrite(protocol.EncodeSystemChat(err.Error()))
				return
			}
		}
		player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf("已将 %d 个实体传送到 %s", len(targets), destination.name)))
	case 3:
		x, y, z, err := parseCommandPositionFrom(source, fields[0], fields[1], fields[2])
		if err != nil {
			player.tryWrite(protocol.EncodeSystemChat("坐标无效：" + err.Error()))
			return
		}
		x, y, z = s.clampTeleportPosition(x, y, z)
		// 原版 /tp <location>：单目标形式把朝向重置为命令来源的朝向。
		if err := player.teleportTo(source.dim, x, y, z, source.yaw, source.pitch); err != nil {
			player.tryWrite(protocol.EncodeSystemChat("传送失败。"))
		}
	case 4:
		targets, err := s.resolveCommandEntitiesFrom(player, source, fields[0])
		if err != nil {
			player.tryWrite(protocol.EncodeSystemChat(err.Error()))
			return
		}
		x, y, z, err := parseCommandPositionFrom(source, fields[1], fields[2], fields[3])
		if err != nil {
			player.tryWrite(protocol.EncodeSystemChat("坐标无效：" + err.Error()))
			return
		}
		x, y, z = s.clampTeleportPosition(x, y, z)
		for _, target := range targets {
			// 原版 /tp <targets> <location>：不改变每个目标的朝向；目标应传到
			// 命令来源所在维度（/execute in 会改变 source.dim）。
			if err := s.teleportCommandEntity(target, source.dim, x, y, z, target.yaw, target.pitch); err != nil {
				player.tryWrite(protocol.EncodeSystemChat(err.Error()))
				return
			}
		}
		player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf("已将 %d 个实体传送到 (%.2f, %.2f, %.2f)", len(targets), x, y, z)))
	case 6:
		targets, err := s.resolveCommandEntitiesFrom(player, source, fields[0])
		if err != nil {
			player.tryWrite(protocol.EncodeSystemChat(err.Error()))
			return
		}
		x, y, z, err := parseCommandPositionFrom(source, fields[1], fields[2], fields[3])
		if err != nil {
			player.tryWrite(protocol.EncodeSystemChat("坐标无效：" + err.Error()))
			return
		}
		yaw, err := parseCommandRotationFrom(source, fields[4], 0)
		if err != nil {
			player.tryWrite(protocol.EncodeSystemChat("朝向无效：" + err.Error()))
			return
		}
		pitch, err := parseCommandRotationFrom(source, fields[5], 1)
		if err != nil {
			player.tryWrite(protocol.EncodeSystemChat("朝向无效：" + err.Error()))
			return
		}
		x, y, z = s.clampTeleportPosition(x, y, z)
		for _, target := range targets {
			if err := s.teleportCommandEntity(target, source.dim, x, y, z, yaw, pitch); err != nil {
				player.tryWrite(protocol.EncodeSystemChat(err.Error()))
				return
			}
		}
		player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf("已将 %d 个实体传送到 (%.2f, %.2f, %.2f)", len(targets), x, y, z)))
	default:
		player.tryWrite(protocol.EncodeSystemChat("用法：/tp <目标> [<目的地>|<x> <y> <z> [<yaw> <pitch>]]"))
	}
}

// handleTeleportFacingCommand 实现 /tp <目标> <x> <y> <z> facing ...。
// facing <facingLocation> 与 facing entity <实体> [eyes|feet] 都在传送后把
// 目标朝向指定位置；facing entity 的锚点省略时与原版一致默认为 feet。
func (s *Server) handleTeleportFacingCommand(player *session, source commandSource, fields []string) {
	const usage = "用法：/tp <目标> <x> <y> <z> facing <x> <y> <z> | facing entity <实体> [eyes|feet]"
	if len(fields) < 7 || len(fields) > 8 {
		player.tryWrite(protocol.EncodeSystemChat(usage))
		return
	}
	targets, err := s.resolveCommandEntitiesFrom(player, source, fields[0])
	if err != nil {
		player.tryWrite(protocol.EncodeSystemChat(err.Error()))
		return
	}
	x, y, z, err := parseCommandPositionFrom(source, fields[1], fields[2], fields[3])
	if err != nil {
		player.tryWrite(protocol.EncodeSystemChat("坐标无效：" + err.Error()))
		return
	}
	x, y, z = s.clampTeleportPosition(x, y, z)
	var toX, toY, toZ float64
	if strings.EqualFold(fields[5], "entity") {
		entities, resolveErr := s.resolveCommandEntitiesFrom(player, source, fields[6])
		if resolveErr != nil {
			player.tryWrite(protocol.EncodeSystemChat(resolveErr.Error()))
			return
		}
		if len(entities) != 1 {
			player.tryWrite(protocol.EncodeSystemChat("facing entity 必须匹配单个实体。"))
			return
		}
		anchor := executeAnchorFeet
		if len(fields) == 8 {
			parsed, ok := parseExecuteAnchor(fields[7])
			if !ok {
				player.tryWrite(protocol.EncodeSystemChat("facing entity 的锚点必须是 eyes 或 feet：" + fields[7]))
				return
			}
			anchor = parsed
		}
		toX, toY, toZ = executeEntityAnchorPosition(entities[0], anchor)
	} else {
		if len(fields) != 8 {
			player.tryWrite(protocol.EncodeSystemChat(usage))
			return
		}
		toX, toY, toZ, err = parseCommandPositionFrom(source, fields[5], fields[6], fields[7])
		if err != nil {
			player.tryWrite(protocol.EncodeSystemChat("朝向坐标无效：" + err.Error()))
			return
		}
	}
	yaw, pitch := executeFacingRotation(x, y, z, toX, toY, toZ)
	for _, target := range targets {
		if err := s.teleportCommandEntity(target, source.dim, x, y, z, yaw, pitch); err != nil {
			player.tryWrite(protocol.EncodeSystemChat(err.Error()))
			return
		}
	}
	player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf("已将 %d 个实体传送到 (%.2f, %.2f, %.2f)", len(targets), x, y, z)))
}

// parseCommandRotationFrom 使用指定命令来源解析朝向。
func parseCommandRotationFrom(source commandSource, text string, axis int) (float32, error) {
	base := source.yaw
	if axis == 1 {
		base = source.pitch
	}
	text = strings.TrimSpace(text)
	if text == "" {
		return 0, fmt.Errorf("空朝向")
	}
	if strings.HasPrefix(text, "^") {
		return 0, fmt.Errorf("朝向不支持 ^ 局部坐标")
	}
	value := float64(base)
	if strings.HasPrefix(text, "~") {
		delta, err := parseCoordinateNumber(strings.TrimPrefix(text, "~"))
		if err != nil {
			return 0, err
		}
		value += delta
	} else {
		parsed, err := parseCoordinateNumber(text)
		if err != nil {
			return 0, err
		}
		value = parsed
	}
	if math.IsNaN(value) || math.IsInf(value, 0) {
		return 0, fmt.Errorf("朝向必须是有限数")
	}
	return float32(value), nil
}

// clampTeleportPosition 应用世界边界与高度范围限制。
func (s *Server) clampTeleportPosition(x, y, z float64) (float64, float64, float64) {
	x, z = s.clampToWorldBorder(x, z)
	y = math.Max(float64(world.WorldMinY), math.Min(float64(world.WorldMinY+world.WorldHeight-2), y))
	return x, y, z
}

// resolveItemName 解析命令中的物品名：接受带前缀（minecraft:stone）或
// 不带前缀（stone）的写法；返回注册表物品 ID。
func resolveItemName(name string) (int32, string, bool) {
	trimmed := toLowerIfNeeded(r1510TrimSpace(name))
	if trimmed == "" {
		return 0, "", false
	}
	if id, err := registry.ItemID(trimmed); err == nil {
		return id, trimmed, true
	}
	if strings.IndexByte(trimmed, ':') < 0 {
		qualified := "minecraft:" + trimmed
		if id, err := registry.ItemID(qualified); err == nil {
			return id, qualified, true
		}
	}
	return 0, "", false
}

// parsePotionContentsComponent 解析 /give 物品参数中的
// potion_contents={potion:"minecraft:regeneration"} 覆盖，返回 1-based 药水 ID。
// 只支持单个 potion 字段；其他组件（附魔/自定义效果等）返回错误而不是静默丢弃。
func parsePotionContentsComponent(spec string) (int32, error) {
	spec = strings.TrimSpace(strings.ToLower(spec))
	const prefix = "potion_contents={potion:"
	if !strings.HasPrefix(spec, prefix) {
		return 0, fmt.Errorf("仅支持 potion_contents={potion:\"...\"} 组件")
	}
	rest := strings.TrimSpace(strings.TrimPrefix(spec, prefix))
	if len(rest) < 2 || rest[0] != '"' {
		return 0, fmt.Errorf("potion 值必须是带引号的药水名")
	}
	end := strings.IndexByte(rest[1:], '"')
	if end < 0 {
		return 0, fmt.Errorf("药水名缺少结束引号")
	}
	name := rest[1 : 1+end]
	after := strings.TrimSpace(rest[1+end+1:])
	if after != "}" {
		return 0, fmt.Errorf("暂不支持其他 potion_contents 字段")
	}
	id, ok := registry.PotionIDByName(name)
	if !ok {
		return 0, fmt.Errorf("未知药水：%s", name)
	}
	return id + 1, nil
}

// handleGiveCommand 实现原版 /give <目标> <物品> [数量]：把物品放入目标
// 物品栏，放不下的部分掉落在目标脚下；目标支持玩家名与 @p/@a/@r/@s。
//
// 兼容旧版 gmcs 的参数顺序 /give <物品> [数量] [目标]：当第一个参数是物品名
// 且第二个参数不是物品名时按旧顺序解析（旧顺序无法表达“目标名恰好是物品名”
// 的情况，这类输入按原版顺序处理）。
func (s *Server) handleGiveCommand(player *session, source commandSource, argument string) {
	fields := strings.Fields(argument)
	if len(fields) == 0 || len(fields) > 3 {
		player.tryWrite(protocol.EncodeSystemChat("用法：/give <目标> <物品> [数量]"))
		return
	}
	count := int32(1)
	targetText := ""
	itemArg := ""
	countText := ""
	switch len(fields) {
	case 1:
		// 旧版兼容：/give <物品> 给予执行者自己。
		itemArg = fields[0]
	case 2, 3:
		_, _, firstIsItem := resolveItemName(fields[0])
		_, _, secondIsItem := resolveItemName(fields[1])
		if firstIsItem && !secondIsItem {
			// 旧顺序：<物品> [数量] [目标]
			itemArg = fields[0]
			if len(fields) == 3 {
				countText = fields[1]
				targetText = fields[2]
			} else if _, err := strconv.ParseInt(fields[1], 10, 32); err == nil {
				countText = fields[1]
			} else {
				targetText = fields[1]
			}
		} else {
			// 原版顺序：<目标> <物品> [数量]
			targetText = fields[0]
			itemArg = fields[1]
			if len(fields) == 3 {
				countText = fields[2]
			}
		}
	}
	if countText != "" {
		parsed, err := strconv.ParseInt(countText, 10, 32)
		if err != nil || parsed < 1 || parsed > 6400 {
			player.tryWrite(protocol.EncodeSystemChat("数量无效（1–6400）。"))
			return
		}
		count = int32(parsed)
	}
	targets := []*session{player}
	if targetText != "" {
		resolved, err := s.resolveCommandTargetsFrom(player, source, targetText)
		if err != nil {
			player.tryWrite(protocol.EncodeSystemChat(err.Error()))
			return
		}
		targets = resolved
	}
	potionID := int32(0)
	if open := strings.IndexByte(itemArg, '['); open >= 0 {
		if !strings.HasSuffix(itemArg, "]") {
			player.tryWrite(protocol.EncodeSystemChat("物品组件语法无效。"))
			return
		}
		parsed, err := parsePotionContentsComponent(itemArg[open+1 : len(itemArg)-1])
		if err != nil {
			player.tryWrite(protocol.EncodeSystemChat(err.Error()))
			return
		}
		potionID = parsed
		itemArg = itemArg[:open]
	}
	_, name, ok := resolveItemName(itemArg)
	if !ok {
		player.tryWrite(protocol.EncodeSystemChat("未知物品：" + itemArg))
		return
	}
	for _, target := range targets {
		stack, err := item.FromName(name, count)
		if err != nil {
			player.tryWrite(protocol.EncodeSystemChat("无法创建物品：" + err.Error()))
			return
		}
		stack.PotionID = potionID
		remaining, changed := target.inventory.Add(stack)
		for _, slot := range changed {
			target.tryWrite(protocol.EncodeSetPlayerInventory(int32(slot), target.inventory.Get(slot).AppendSlot(nil)))
		}
		if remaining > 0 {
			x, y, z, _, _ := target.playerPosition()
			stack.Count = remaining
			s.spawnItem(target.dimensionID(), stack, x, y+0.5, z, 0, 0, 0, itemPickupDelayPlayer)
		}
		if target != player {
			target.tryWrite(protocol.EncodeSystemChat("你获得了 " + name + " ×" + strconv.FormatInt(int64(count-remaining), 10)))
		}
		// 原版 commands.give.success.single = "Gave %s %s to %s"
		// （物品显示名按原版 getDisplayName 加上方括号）。
		display := name
		if itemDisplay, ok := registry.ItemDisplayName(stack.ItemID); ok {
			display = itemDisplay
		}
		player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf("Gave %d [%s] to %s",
			count-remaining, display, target.name)))
	}
}

// handleTimeCommand 实现 /time set <day|night|noon|midnight|<tick>>、
// /time add <tick> 与 /time query。
func (s *Server) handleTimeCommand(player *session, argument string) {
	fields := strings.Fields(strings.ToLower(argument))
	if len(fields) == 0 {
		player.tryWrite(protocol.EncodeSystemChat("用法：/time set <day|night|noon|midnight|tick> | /time add <tick> | /time query"))
		return
	}
	switch fields[0] {
	case "query":
		if len(fields) > 2 {
			player.tryWrite(protocol.EncodeSystemChat("用法：/time query [daytime|gametime|day]"))
			return
		}
		mode := ""
		if len(fields) == 2 {
			mode = fields[1]
		}
		gametime := s.worldAge.Load()
		dayTime := gametime % worldDayLength
		switch mode {
		case "", "daytime":
			player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf(
				"当前时间：%d tick（%d 天 %02d:%02d）", dayTime, gametime/worldDayLength, dayTime/1000, (dayTime%1000)*60/1000)))
		case "gametime":
			player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf("游戏时间：%d tick", gametime)))
		case "day":
			player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf("世界天数：%d", gametime/worldDayLength)))
		default:
			player.tryWrite(protocol.EncodeSystemChat("用法：/time query [daytime|gametime|day]"))
		}
	case "set":
		if len(fields) != 2 {
			player.tryWrite(protocol.EncodeSystemChat("用法：/time set <day|night|noon|midnight|tick>"))
			return
		}
		var target int64
		switch fields[1] {
		case "day":
			target = 1000
		case "noon":
			target = 6000
		case "night":
			target = 13000
		case "midnight":
			target = 18000
		default:
			parsed, err := parseTimeTicks(fields[1])
			if err != nil || parsed < 0 {
				player.tryWrite(protocol.EncodeSystemChat("时间值无效。"))
				return
			}
			target = parsed % worldDayLength
		}
		s.setWorldTime(target)
		s.broadcastTime()
	case "add":
		if len(fields) != 2 {
			player.tryWrite(protocol.EncodeSystemChat("用法：/time add <tick>"))
			return
		}
		parsed, err := parseTimeTicks(fields[1])
		if err != nil || parsed == 0 {
			player.tryWrite(protocol.EncodeSystemChat("时间值无效。"))
			return
		}
		if !s.addWorldTime(parsed) {
			player.tryWrite(protocol.EncodeSystemChat("时间值无效。"))
			return
		}
		s.broadcastTime()
	default:
		player.tryWrite(protocol.EncodeSystemChat("用法：/time set … | /time add <tick> | /time query"))
	}
}

// parseTimeTicks 解析 /time 参数：裸数字为 tick，支持 t（tick）、
// s（秒）、d（天）后缀与可选负号（/time add -1d）。
// parseTicksArgument 是 /time 与 /weather 共用的时长解析器：
// 裸数字按 bareUnitTicks；支持 t/s/d 后缀；maxTicks > 0 时按单位向下截断。
func parseTicksArgument(text string, bareUnitTicks int64, allowNegative bool, maxTicks int64) (int64, error) {
	text = strings.TrimSpace(strings.ToLower(text))
	if text == "" {
		return 0, fmt.Errorf("空时长")
	}
	sign := int64(1)
	if text[0] == '+' || text[0] == '-' {
		if text[0] == '-' && !allowNegative {
			return 0, fmt.Errorf("时长必须为正整数")
		}
		if text[0] == '-' {
			sign = -1
		}
		text = text[1:]
	}
	if text == "" {
		return 0, fmt.Errorf("缺少时长数值")
	}
	unitTicks := bareUnitTicks
	last := text[len(text)-1]
	if last < '0' || last > '9' {
		text = text[:len(text)-1]
		switch last {
		case 't':
			unitTicks = 1
		case 's':
			unitTicks = 20
		case 'd':
			unitTicks = 20 * 24000
		default:
			return 0, fmt.Errorf("未知时长单位 %q", string(last))
		}
	}
	value, err := strconv.ParseInt(text, 10, 64)
	if err != nil {
		return 0, err
	}
	// 双重负号（如 --5s）会在剥离第一个符号后留下负值，
	// 绝不能把它当成正值接受。
	if value < 0 {
		return 0, fmt.Errorf("时长数值无效")
	}
	if maxTicks > 0 && value > maxTicks/unitTicks {
		value = maxTicks / unitTicks
	}
	// /time 没有 maxTicks 限制，必须先拦截乘法溢出；否则
	// 9223372036854775807d 会回绕成负数并把世界时间倒推。
	if value > math.MaxInt64/unitTicks {
		return 0, fmt.Errorf("时长过大")
	}
	return sign * value * unitTicks, nil
}

// parseTimeTicks 解析 /time 参数：裸数字为 tick，支持 t/s/d 与负号。
func parseTimeTicks(text string) (int64, error) {
	return parseTicksArgument(text, 1, true, 0)
}

// handleWeatherCommand 实现 /weather <clear|rain|thunder> [秒]：
// 与原版 /weather 一致，clear 写入强制放晴时长，rain/thunder 写入雨/雷计时
// （原版参数是 TimeArgument 秒，这里同样按秒 × 20 换算成 tick）。
func (s *Server) handleWeatherCommand(player *session, argument string) {
	fields := strings.Fields(strings.ToLower(argument))
	if len(fields) == 0 || len(fields) > 2 {
		player.tryWrite(protocol.EncodeSystemChat("用法：/weather <clear|rain|thunder> [秒]"))
		return
	}
	// 方言与原版一致：省略时长时按当前状态的不利区间随机取值；
	// 时长支持裸数字（秒）与 t/s/d 后缀（tick/秒/天）。
	// 先校验天气字面量再解析时长：原版 Brigadier 在读取 duration 之前
	// 已经匹配字面量，因此未知类型必须优先报错。
	switch fields[0] {
	case "clear", "rain", "thunder":
	default:
		player.tryWrite(protocol.EncodeSystemChat("未知天气类型：" + fields[0]))
		return
	}
	var ticks int32 = -1
	if len(fields) == 2 {
		parsed, err := parseDurationTicks(fields[1])
		if err != nil || parsed <= 0 {
			player.tryWrite(protocol.EncodeSystemChat("时长无效（如 30s、1d、600t）。"))
			return
		}
		ticks = parsed
	}
	switch fields[0] {
	case "clear":
		if ticks < 0 {
			ticks = int32(s.weatherUniform(weatherRainTimeIdleMin, weatherRainTimeIdleMax))
		}
		s.setWeatherParameters(ticks, 0, false, false)
	case "rain":
		if ticks < 0 {
			ticks = int32(s.weatherUniform(weatherThunderTimeThunderingMin, weatherThunderTimeThunderingMax))
		}
		s.setWeatherParameters(0, ticks, true, false)
	case "thunder":
		if ticks < 0 {
			ticks = int32(s.weatherUniform(weatherThunderTimeThunderingMin, weatherThunderTimeThunderingMax))
		}
		s.setWeatherParameters(0, ticks, true, true)
	}
	slog.Info("weather changed", "name", player.name, "type", fields[0], "ticks", ticks)
	player.tryWrite(protocol.EncodeSystemChat("已将天气设置为 " + fields[0]))
}

// parseDurationTicks 解析命令时长：裸数字按秒；支持 t（tick）、s（秒）、
// d（天）后缀，并按 weatherMaxCommandSeconds 截断（与原版参数上限一致）。
// parseDurationTicks 解析 /weather 参数：裸数字为秒，支持 t/s/d，
// 并按 weatherMaxCommandSeconds 截断。
func parseDurationTicks(text string) (int32, error) {
	ticks, err := parseTicksArgument(text, 20, false, int64(weatherMaxCommandSeconds)*20)
	if err != nil || ticks <= 0 {
		return 0, fmt.Errorf("时长必须为正整数")
	}
	return int32(ticks), nil
}

// handleXPCommand 实现 /xp add|set|query，目标支持玩家名与 @p/@a/@r/@s。
func (s *Server) handleXPCommand(player *session, source commandSource, argument string) {
	fields := strings.Fields(strings.ToLower(argument))
	if len(fields) == 0 || len(fields) > 3 {
		player.tryWrite(protocol.EncodeSystemChat("用法：/xp add <数量> [目标] | /xp set <数量> [目标] | /xp query [目标]"))
		return
	}
	sub := fields[0]
	targetText := ""
	switch sub {
	case "query":
		if len(fields) == 2 {
			targetText = fields[1]
		}
	case "add", "set":
		if len(fields) < 2 {
			player.tryWrite(protocol.EncodeSystemChat("用法：/xp " + sub + " <数量> [目标]"))
			return
		}
		if len(fields) == 3 {
			targetText = fields[2]
		}
	default:
		player.tryWrite(protocol.EncodeSystemChat("用法：/xp add|set|query"))
		return
	}
	targets := []*session{player}
	if targetText != "" {
		resolved, err := s.resolveCommandTargetsFrom(player, source, targetText)
		if err != nil {
			player.tryWrite(protocol.EncodeSystemChat(err.Error()))
			return
		}
		targets = resolved
	}
	switch sub {
	case "query":
		for _, target := range targets {
			_, level, total := target.experienceStatus()
			player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf(
				"%s 的经验：等级 %d，总经验 %d", target.name, level, total)))
		}
	case "add", "set":
		amount, err := strconv.ParseInt(fields[1], 10, 32)
		if err != nil || amount <= 0 || amount > 1000000 {
			player.tryWrite(protocol.EncodeSystemChat("数量无效（1–1000000）。"))
			return
		}
		for _, target := range targets {
			var bar float32
			var level, total int32
			if sub == "add" {
				bar, level, total = target.addExperience(int32(amount))
			} else {
				bar, level, total = target.setExperience(int32(amount))
			}
			target.tryWrite(protocol.EncodeSetExperience(bar, level, total))
			if target != player {
				player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf(
					"已将 %s 的经验设为等级 %d（总量 %d）", target.name, level, total)))
			}
		}
	}
}

// handleClearCommand 实现 /clear [目标] [物品] [最大数量]：
// 不带物品参数时清空整个物品栏；物品参数支持注册名或 *。
func (s *Server) handleClearCommand(player *session, source commandSource, argument string) (out commandResult) {
	fields := strings.Fields(argument)
	targets := []*session{player}
	index := 0
	if len(fields) > 0 && (strings.HasPrefix(fields[0], "@") || !isClearItemToken(fields[0])) {
		resolved, err := s.resolveCommandTargetsFrom(player, source, fields[0])
		if err != nil {
			player.tryWrite(protocol.EncodeSystemChat(err.Error()))
			return
		}
		targets = resolved
		index = 1
	}
	if len(fields)-index > 2 {
		player.tryWrite(protocol.EncodeSystemChat("用法：/clear [目标] [物品|*] [最大数量]"))
		return
	}
	anyItem := true
	itemID := int32(0)
	itemName := ""
	itemTag := ""
	if index < len(fields) {
		anyItem = false
		predicate := fields[index]
		if predicate == "*" {
			anyItem = true
		} else if strings.HasPrefix(predicate, "#") {
			itemTag = qualifyEntityName(strings.TrimPrefix(predicate, "#"))
			if len(registry.SyncTagEntries("minecraft:item", itemTag)) == 0 {
				player.tryWrite(protocol.EncodeSystemChat("未知物品标签：" + predicate))
				return
			}
			itemName = predicate
		} else {
			id, name, ok := resolveItemName(predicate)
			if !ok {
				player.tryWrite(protocol.EncodeSystemChat("未知物品：" + predicate))
				return
			}
			itemID, itemName = id, name
		}
		index++
	}
	limit := int32(-1)
	if index < len(fields) {
		parsed, err := strconv.ParseInt(fields[index], 10, 32)
		if err != nil || parsed < 0 || parsed > 1000000 {
			player.tryWrite(protocol.EncodeSystemChat("数量无效（0–1000000，0 表示不限）。"))
			return
		}
		if parsed > 0 {
			limit = int32(parsed)
		}
	}
	matches := func(stack item.Stack) bool {
		if stack.IsEmpty() {
			return false
		}
		if anyItem {
			return true
		}
		if itemTag != "" {
			return registry.ItemInTag(itemTag, stack.ItemID)
		}
		return stack.ItemID == itemID
	}
	totalRemoved := int32(0)
	for _, target := range targets {
		remaining := limit
		removed := int32(0)
		for slot := 0; slot < item.InventorySlots && remaining != 0; slot++ {
			stack := target.inventory.Get(slot)
			if !matches(stack) {
				continue
			}
			take := stack.Count
			if remaining > 0 && take > remaining {
				take = remaining
			}
			if take >= stack.Count {
				target.inventory.Set(slot, item.Empty())
			} else {
				stack.Count -= take
				target.inventory.Set(slot, stack)
			}
			target.tryWrite(protocol.EncodeSetPlayerInventory(int32(slot), target.inventory.Get(slot).AppendSlot(nil)))
			removed += take
			if remaining > 0 {
				remaining -= take
			}
		}
		cursor := target.getCursor()
		if remaining != 0 && matches(cursor) {
			take := cursor.Count
			if remaining > 0 && take > remaining {
				take = remaining
			}
			if take >= cursor.Count {
				target.clearCursor()
			} else {
				cursor.Count -= take
				target.setCursor(cursor)
				target.tryWrite(protocol.EncodeSetCursorItem(cursor.AppendSlot(nil)))
			}
			removed += take
		}
		if target == player && anyItem && limit < 0 {
			target.tryWrite(protocol.EncodeSystemChat("物品栏已清空。"))
			continue
		}
		totalRemoved += removed
		if removed == 0 {
			player.tryWrite(protocol.EncodeSystemChat("没有可清除的物品。"))
		} else if target == player {
			player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf("已清除 %d 个 %s。", removed, clearItemName(anyItem, itemName))))
		} else {
			player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf("已从 %s 清除 %d 个 %s。", target.name, removed, clearItemName(anyItem, itemName))))
		}
	}
	if totalRemoved > 0 {
		return commandSuccess(int(totalRemoved))
	}
	return commandFailure()
}

func isClearItemToken(text string) bool {
	if text == "*" || strings.HasPrefix(text, "#") {
		return true
	}
	_, _, ok := resolveItemName(text)
	return ok
}

func clearItemName(anyItem bool, name string) string {
	if anyItem || name == "" {
		return "物品"
	}
	return name
}

// handleKillCommand 实现 /kill [目标]：玩家走正常死亡流程，生物/掉落物
// 通过实体选择器清理。目标支持玩家名与 @e 等实体选择器。
func (s *Server) handleKillCommand(player *session, source commandSource, argument string) {
	targets := []commandEntity{snapshotPlayerEntity(player)}
	if strings.TrimSpace(argument) != "" {
		resolved, err := s.resolveCommandEntitiesFrom(player, source, argument)
		if err != nil {
			player.tryWrite(protocol.EncodeSystemChat(err.Error()))
			return
		}
		targets = resolved
	}
	killed := 0
	for _, target := range targets {
		if target.kind == commandEntityPlayer {
			if target.player == nil || target.player.isDead() {
				if target.player != nil {
					player.tryWrite(protocol.EncodeSystemChat(target.player.name + " 已经死亡。"))
				}
				continue
			}
			x, y, z, _, _ := target.player.playerPosition()
			position := [3]float64{x, y, z}
			if s.damagePlayer(target.player, 1e6, "an operator", 0, s.mobAttackDamageTypeID, &position) {
				killed++
				slog.Info("player killed by command", "name", target.player.name, "by", player.name)
			}
			continue
		}
		if s.killCommandEntity(target) {
			killed++
		}
	}
	if len(targets) > 1 && killed > 0 {
		player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf("已击杀 %d 个目标。", killed)))
	}
}

// handleDimensionCommand 实现 /dimension <overworld|the_nether|the_end>：
// 传送到目标维度的出生点（管理员命令；下界传送门见 portals.go）。
func (s *Server) handleDimensionCommand(player *session, argument string) {
	dim, ok := world.ParseDimension(strings.TrimSpace(argument))
	if !ok {
		player.tryWrite(protocol.EncodeSystemChat("未知维度（可用：overworld、the_nether、the_end）"))
		return
	}
	x, y, z := s.spawnPositionFor(dim)
	if err := player.teleportTo(dim, x, y, z, 0, 0); err != nil {
		player.tryWrite(protocol.EncodeSystemChat("传送失败。"))
	}
}

// addWorldTime 原子推进世界时间；加法会越过 int64 边界时返回 false，
// 避免 atomic.Int64 回绕把世界时间倒推。
func (s *Server) addWorldTime(delta int64) bool {
	for {
		age := s.worldAge.Load()
		next := age + delta
		if delta > 0 && next < age {
			return false
		}
		if delta < 0 && next > age {
			return false
		}
		if s.worldAge.CompareAndSwap(age, next) {
			return true
		}
	}
}

// setWorldTime 把世界时间调整为指定时刻（保留天数）。
func (s *Server) setWorldTime(dayTime int64) {
	age := s.worldAge.Load()
	s.worldAge.Store(age - age%worldDayLength + dayTime)
}

// broadcastTime 立即把世界时间同步给主世界玩家（时间命令使用）。
func (s *Server) broadcastTime() {
	packet := s.updateTimePacket()
	for _, other := range s.playerSnapshot() {
		if other.isJoined() && other.dimensionID() == world.DimensionOverworld {
			other.tryWrite(packet)
		}
	}
}

// saveAllWorlds 保存全部已加载维度世界。
func (s *Server) saveAllWorlds() error {
	// 先结算移动活塞，避免存档写入临时 MOVING_PISTON 方块。
	s.finishMovingPistons(true)
	s.worldMu.Lock()
	worlds := make([]*world.World, 0, len(s.worlds))
	for _, gameWorld := range s.worlds {
		worlds = append(worlds, gameWorld)
	}
	s.worldMu.Unlock()
	var firstErr error
	for _, gameWorld := range worlds {
		if err := gameWorld.Flush(); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	if err := s.saveMaps(); err != nil && firstErr == nil {
		firstErr = err
	}
	if err := s.saveCommandState(); err != nil && firstErr == nil {
		firstErr = err
	}
	if err := s.saveLevelState(); err != nil && firstErr == nil {
		firstErr = err
	}
	if err := s.saveAllPlayerData(); err != nil && firstErr == nil {
		firstErr = err
	}
	if s.mobsEnabled || s.itemsEnabled {
		if err := s.saveEntities(); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

// permissionDeniedMessage 返回权限不足的提示（含等级与可选节点信息）。
func permissionDeniedMessage(command commandSpec) string {
	if command.Node != "" {
		return "你没有权限使用该命令（需要权限等级 " + strconv.Itoa(command.Level) + " 或节点 " + command.Node + "）"
	}
	return "你没有权限使用该命令（需要权限等级 " + strconv.Itoa(command.Level) + "）"
}

// commandDescriptions 是 /help 的命令用法/说明（不带权限过滤）。
var commandDescriptions = map[string]string{
	"help":          "/help [命令] — 显示帮助或命令用法",
	"list":          "/list — 列出在线玩家",
	"spawn":         "/spawn — 传送到出生点",
	"seed":          "/seed — 显示世界种子",
	"say":           "/say <消息> — 向所有玩家广播消息",
	"tellraw":       "/tellraw <目标> <JSON 文本组件> — 向目标发送富文本（text/translate/color/格式/extra）",
	"title":         "/title <目标> title|subtitle|actionbar <JSON> | times <淡入> <停留> <淡出> | clear|reset",
	"gamemode":      "/gamemode <模式> [玩家] — 切换游戏模式（survival/creative/adventure/spectator）",
	"setblock":      "/setblock <x> <y> <z> <方块状态> [replace|keep|destroy] — 设置单个方块（支持 ~/^）",
	"fill":          "/fill <x1> <y1> <z1> <x2> <y2> <z2> <方块状态> [keep|replace [过滤方块]|destroy|hollow|outline] [strict] — 填充区域（支持 ~/^）",
	"clone":         "/clone <x1> <y1> <z1> <x2> <y2> <z2> <destX> <destY> <destZ> [replace|masked|filtered <方块>] — 复制区域（支持 ~/^）",
	"summon":        "/summon <实体> [x y z] [NBT] — 生成生物或显示实体（坐标支持 ~/^）",
	"effect":        "/effect give|clear <目标> <效果> [秒] [等级] — 状态效果（目标支持选择器）",
	"enchant":       "/enchant [<目标>] <附魔> [等级] — 给主手物品附加附魔（目标支持选择器）",
	"tp":            "/tp <目标> [<目的地>|<x> <y> <z> [<yaw> <pitch>]] — 传送（支持 ~/^ 与选择器）",
	"give":          "/give <目标> <物品> [数量] — 给予目标物品（支持选择器；兼容旧顺序 /give <物品> [数量] [目标]）",
	"item":          "/item replace entity <目标> <槽位> with <物品> [数量] | /item replace block <x> <y> <z> <槽位> with <物品> [数量] — 替换玩家槽位或容器槽位中的物品",
	"loot":          "/loot give <目标> loot <战利品表> | /loot spawn <x> <y> <z> loot <战利品表> | /loot insert <x> <y> <z> loot <战利品表> | /loot replace block <x> <y> <z> <槽位> loot <战利品表> — 给予、生成、插入容器或替换容器槽位的战利品表掉落",
	"time":          "/time set|add|query [daytime|gametime|day] — 查看/修改世界时间（支持 t/s/d）",
	"weather":       "/weather <clear|rain|thunder> [秒] — 设置天气",
	"difficulty":    "/difficulty [peaceful|easy|normal|hard] — 查看/设置世界难度",
	"worldborder":   "/worldborder get|set|add|center|damage|warning — 查看/修改世界边界",
	"gamerule":      "/gamerule [规则] [值] — 查看/设置游戏规则",
	"xp":            "/xp add|set|query [数量] [目标] — 修改或查询经验值（支持选择器）",
	"experience":    "/experience add|set|query [数量] [目标] — /xp 的别名（支持选择器）",
	"kick":          "/kick <目标> [原因] — 踢出玩家（支持选择器）",
	"kill":          "/kill [目标] — 击杀玩家/实体（支持 @e 选择器）",
	"damage":        "/damage <目标> <伤害> [伤害类型] [at <x y z>|by <实体>] — 造成伤害",
	"ride":          "/ride <目标> mount <载具> | dismount — 强制骑乘/下坐骑",
	"tick":          "/tick freeze|unfreeze|step|rate|query — 控制服务器 Tick",
	"random":        "/random value <最小值> <最大值> | roll <最大值> — 生成随机数",
	"spreadplayers": "/spreadplayers <x> <z> <spreadDistance> <maxRange> <respectTeams> <targets> — 分散玩家（同队共享落点）",
	"forceload":     "/forceload add|remove|query — 强制加载区块",
	"ban-ip":        "/ban-ip <IP|玩家> [原因] — 封禁 IP",
	"pardon-ip":     "/pardon-ip <IP> — 解除 IP 封禁",
	"dimension":     "/dimension <overworld|the_nether|the_end> — 切换维度",
	"execute":       "/execute as|at|positioned|rotated|align|anchored|facing|in|if|unless|store ... run <命令> — 改变命令来源后执行，store 可把结果写入记分板",
	"function":      "/function <命名空间:路径>|#<命名空间:标签> — 执行数据包函数或函数标签",
	"schedule":      "/schedule function <命名空间:路径>|#<命名空间:标签> <时间> | /schedule clear <目标> — 安排/清除延迟执行的函数（时间支持 t/s/d）",
	"advancement":   "/advancement grant|revoke <目标> <进度> [only <条件>] — 授予/清除进度（仅服务端进度，暂不下发进度数据包）",
	"attribute":     "/attribute <目标> <属性> get | base get|set <值> | modifier add|remove|value get ... — 查看/修改玩家属性（修饰符操作名兼容 1.21.11 的 add_value 等写法，修改会通过 Update Attributes 同步给客户端）",
	"data":          "/data get|merge|modify|remove entity|block ... — 读取或修改实体/方块实体数据",
	"locate":        "/locate biome <群系> — 查找附近群系",
	"tag":           "/tag <目标> add|remove|list [标签] — 管理实体标签",
	"scoreboard":    "/scoreboard objectives add|remove|modify|list|setdisplay ... 或 /scoreboard players ... — 管理记分项、显示槽与分数",
	"team":          "/team add|remove|empty|join|leave|list|modify ... — 管理队伍、名字颜色与友伤",
	"clear":         "/clear [目标] [物品|*] [最大数量] — 清空物品栏或指定物品（支持选择器）",
	"recipe":        "/recipe give|take <目标> <配方> — 解锁/移除目标玩家的配方（支持选择器，配方名为注册名）",
	"fetchprofile":  "/fetchprofile <玩家名|UUID> — 通过 Mojang 档案服务查询玩家名与 UUID",
	"save-all":      "/save-all — 立即保存世界、玩家、实体、地图与命令状态",
	"reload":        "/reload — 重新加载数据包中的函数与函数标签",
	"whitelist":     "/whitelist on|off|add|remove|list|reload — 管理白名单",
	"ban":           "/ban <玩家> [原因] — 封禁玩家",
	"pardon":        "/pardon <玩家> — 解除封禁",
	"banlist":       "/banlist — 查看封禁名单",
	"op":            "/op <玩家> [等级] — 授予管理员权限",
	"deop":          "/deop <玩家> — 移除管理员权限",
	"stop":          "/stop — 优雅关闭服务器",
	"save-off":      "/save-off — 关闭自动保存",
	"save-on":       "/save-on — 开启自动保存",
	"version":       "/version — 显示服务端名称、Minecraft 版本与协议号",
	"fillbiome":     "/fillbiome <x1> <y1> <z1> <x2> <y2> <z2> <群系> — 批量设置矩形区域的群系",
	"place":         "/place feature <地物> [x y z] | /place structure <结构> [x y z] | /place jigsaw <起点池> <目标池> [x y z] | /place template <模板> [x y z] [rotation] [mirror] [blocks|entities] — 在指定位置放置地物、结构、jigsaw 起点或结构模板",
	"transfer":      "/transfer <主机> [端口] — 将当前玩家转移到另一台服务器（端口默认 25565）",
}

// helpText 生成 /help 的帮助文本（只列出玩家有权限使用的命令）。
func (s *Server) helpText(player *session) string {
	lines := []string{"可用命令："}
	for _, command := range commands {
		if !s.canUseCommand(player, command) {
			continue
		}
		description := commandDescriptions[command.Name]
		if description == "" {
			description = "/" + command.Name + " — 无说明"
		}
		lines = append(lines, description)
	}
	lines = append(lines, "权限：管理员在 gmcs.json 的 ops 中配置（name 或 name:等级）；",
		"也可在 permissions 中按玩家授予节点（如 \"Alice\": \"gmcs.command.gamemode\"，\"*\" 表示所有玩家）")
	return strings.Join(lines, "\n")
}

// findJoinedPlayer 按玩家名查找已进入世界的会话（大小写不敏感）。
func (s *Server) findJoinedPlayer(name string) *session {
	for _, candidate := range s.playerSnapshot() {
		if candidate.isJoined() && strings.EqualFold(candidate.name, name) {
			return candidate
		}
	}
	return nil
}

// handleTabComplete 处理命令补全请求（Tab 键），返回候选列表。
// 玩家只能看到自己权限内的命令与参数候选。
func (s *Server) handleTabComplete(player *session, transactionID int32, text string) {
	matches, start, length := s.commandSuggestions(player, text)
	player.tryWrite(protocol.EncodeTabCompleteResponse(transactionID, int32(start), int32(length), matches))
}

// gameModeNames 是 /gamemode 参数的补全候选（与 config.GameModeID 一致）。
var gameModeNames = []string{"survival", "creative", "adventure", "spectator"}

func hasPrefixFoldASCII(s, lowerPrefix string) bool {
	if len(lowerPrefix) == 0 {
		return true
	}
	if len(s) < len(lowerPrefix) {
		return false
	}
	for i := 0; i < len(lowerPrefix); i++ {
		sc := s[i]
		pc := lowerPrefix[i]
		if sc >= 'A' && sc <= 'Z' {
			sc += 'a' - 'A'
		}
		if sc != pc {
			if sc >= 0x80 || pc >= 0x80 {
				return strings.HasPrefix(strings.ToLower(s), lowerPrefix)
			}
			return false
		}
	}
	return true
}

// commandSuggestions 为补全请求生成候选，并返回替换区间 [start, start+length)。
// 以 "/" 开头的文本按命令补全（命令名与当前参数）；其他文本按聊天补全。
func (s *Server) commandSuggestions(player *session, text string) (matches []string, start, length int) {
	if !strings.HasPrefix(text, "/") {
		return s.chatSuggestions(text)
	}
	body := text[1:]
	if body == "" {
		serverCmds := s.serverCommands(player)
		matches = make([]string, 0, len(serverCmds))
		for _, command := range serverCmds {
			matches = append(matches, "/"+command.Name)
		}
		return matches, 0, 1
	}
	space := strings.IndexByte(body, ' ')
	if space < 0 {
		prefix := toLowerIfNeeded(body)
		for _, command := range s.serverCommands(player) {
			if strings.HasPrefix(command.Name, prefix) {
				matches = append(matches, "/"+command.Name)
			}
		}
		return matches, 0, len(text)
	}
	commandName := toLowerIfNeeded(body[:space])
	command, ok := commandByName(commandName)
	if !ok || !s.canUseCommand(player, command) {
		return nil, 0, 0
	}
	argText := body[space+1:]
	args := strings.Split(argText, " ")
	// strings.Split 对末尾空格已保留一个空元素，不能再追加一次；否则
	// "<cmd> <word> " 的 current 会多进一位，所有按参数下标区分的补全
	// 分支（如 /loot replace <TAB>、/execute ...）都会错过候选。
	current := len(args) - 1
	prefix := toLowerIfNeeded(args[current])
	candidates := s.argumentSuggestions(player, commandName, args, current)
	if prefix == "" {
		matches = make([]string, len(candidates))
		copy(matches, candidates)
	} else {
		for _, candidate := range candidates {
			if hasPrefixFoldASCII(candidate, prefix) {
				matches = append(matches, candidate)
			}
		}
	}
	sort.Strings(matches)
	start = len(text) - len(args[current])
	return matches, start, len(args[current])
}

// argumentSuggestions 返回指定命令当前参数位置的候选。
// 只做静态/在线数据推导，不执行命令；权限已在 commandSuggestions 校验。
func (s *Server) argumentSuggestions(player *session, command string, args []string, current int) []string {
	playerNames := func() []string { return s.onlineNames() }
	targetNames := func() []string {
		names := append([]string{}, playerNames()...)
		return append(names, "@a", "@e", "@p", "@r", "@s")
	}
	// playerTargetNames 只提供玩家目标：原版 EntityArgument.players()
	// 不接受 @e，@e 会解析到非玩家实体。
	playerTargetNames := func() []string {
		names := append([]string{}, playerNames()...)
		return append(names, "@a", "@p", "@r", "@s")
	}
	strip := func(names []string) []string {
		out := make([]string, 0, len(names))
		for _, name := range names {
			out = append(out, strings.TrimPrefix(name, "minecraft:"))
		}
		sort.Strings(out)
		return out
	}
	word := func(words ...string) []string { return words }
	switch command {
	case "help":
		if current == 0 {
			names := make([]string, 0)
			for _, c := range s.serverCommands(player) {
				names = append(names, c.Name)
			}
			return names
		}
	case "team":
		if current == 0 {
			return word("add", "remove", "empty", "join", "leave", "list", "modify")
		}
		if current == 2 && strings.EqualFold(args[0], "modify") {
			return word("displayName", "color", "friendlyFire", "seeFriendlyInvisibles", "nametagVisibility", "deathMessageVisibility", "collisionRule", "prefix", "suffix")
		}
	case "scoreboard":
		if current == 0 {
			return word("objectives", "players")
		}
		if current == 1 {
			switch strings.ToLower(args[0]) {
			case "objectives":
				return word("add", "remove", "modify", "list", "setdisplay")
			case "players":
				return word("set", "add", "remove", "operation", "get", "reset", "list")
			}
		}
		if current == 2 && strings.EqualFold(args[0], "objectives") && strings.EqualFold(args[1], "modify") {
			return word("displayname", "rendertype")
		}
	case "tag":
		if current == 0 {
			return targetNames()
		}
		if current == 1 {
			return word("add", "remove", "list")
		}
	case "locate":
		if current == 0 {
			return word("biome")
		}
		if current == 1 {
			return strip(registry.SyncEntryNames("minecraft:worldgen/biome"))
		}
	case "data":
		if current == 0 {
			return word("get", "merge", "modify", "remove")
		}
		if current == 1 {
			return word("entity", "block")
		}
		if current == 2 && strings.EqualFold(args[0], "get") && strings.EqualFold(args[1], "entity") {
			return targetNames()
		}
	case "execute":
		if current == 0 {
			return word("as", "at", "positioned", "rotated", "align", "anchored", "facing", "in", "if", "unless", "store", "run")
		}
		if current == 1 {
			if strings.EqualFold(args[0], "as") || strings.EqualFold(args[0], "at") {
				return targetNames()
			}
			if strings.EqualFold(args[0], "if") || strings.EqualFold(args[0], "unless") {
				return word("block", "entity", "score", "data")
			}
			if strings.EqualFold(args[0], "align") {
				return word("x", "xy", "xyz", "xz", "y", "yz", "z")
			}
			if strings.EqualFold(args[0], "anchored") {
				return word("eyes", "feet")
			}
			if strings.EqualFold(args[0], "facing") {
				return word("entity")
			}
			if strings.EqualFold(args[0], "in") {
				return strip(dimensionNames())
			}
		}
		if current == 2 && (strings.EqualFold(args[0], "if") || strings.EqualFold(args[0], "unless")) && strings.EqualFold(args[1], "data") {
			return word("entity", "block")
		}
		if current == 2 && strings.EqualFold(args[0], "facing") && strings.EqualFold(args[1], "entity") {
			return targetNames()
		}
		if current == 3 && strings.EqualFold(args[0], "facing") && strings.EqualFold(args[1], "entity") {
			return word("eyes", "feet")
		}
	case "gamemode":
		if current == 0 {
			return gameModeNames
		}
		// 以空格结尾时 args 会多出一个空项，目标补全落在 current==2；
		// 与 /item 等命令的既有处理保持一致。
		if current == 1 || (current == 2 && args[1] == "") {
			return playerTargetNames()
		}
	case "attribute":
		switch current {
		case 0:
			return targetNames()
		case 1:
			return attributeCommandNames()
		case 2:
			return word("get", "base", "modifier")
		}
		if strings.EqualFold(args[2], "base") && current == 3 {
			return word("get", "set")
		}
		if strings.EqualFold(args[2], "modifier") {
			switch current {
			case 3:
				return word("add", "remove", "value")
			case 4:
				if strings.EqualFold(args[3], "value") {
					return word("get")
				}
			case 7:
				if strings.EqualFold(args[3], "add") {
					return word("add", "add_multiplied_base", "add_multiplied_total", "add_value", "multiply_base", "multiply_total")
				}
			}
		}
	case "kick", "kill":
		if current == 0 {
			return targetNames()
		}
	case "damage":
		if current == 0 {
			return targetNames()
		}
		if current == 2 {
			return append(word("at", "by", "from"), strip(registry.SyncEntryNames("minecraft:damage_type"))...)
		}
	case "clear":
		if current == 0 {
			return targetNames()
		}
		if current == 1 {
			return append([]string{"*"}, strip(registry.ItemNames())...)
		}
	case "tp":
		if current == 0 || current == 1 {
			return targetNames()
		}
	case "dimension":
		if current == 0 {
			names := make([]string, 0, len(dimensionNames()))
			for _, name := range dimensionNames() {
				names = append(names, strings.TrimPrefix(name, "minecraft:"))
			}
			return names
		}
	case "fillbiome":
		// 当前实现让以空格结尾的文本多出一个空参数，因此 biome 位置在
		// 无/有尾随空格时分别落到 6 与 7。
		if current == 6 || current == 7 {
			return strip(registry.SyncEntryNames("minecraft:worldgen/biome"))
		}
	case "place":
		if current == 0 {
			return word("feature", "structure", "jigsaw", "template")
		}
		if current == 1 || current == 2 || (current == 3 && strings.EqualFold(args[0], "jigsaw") && args[2] == "") {
			switch strings.ToLower(args[0]) {
			case "feature":
				names, err := vanilla.FeatureNames()
				if err == nil {
					return strip(names)
				}
			case "structure":
				names, err := vanilla.StructureNames()
				if err == nil {
					return strip(names)
				}
			case "jigsaw":
				names, err := vanilla.TemplatePoolNames()
				if err == nil {
					return strip(names)
				}
			case "template":
				names, err := vanilla.TemplateNames()
				if err == nil {
					return strip(names)
				}
			}
		}
	case "item":
		if current == 0 {
			return word("replace", "modify")
		}
		if current == 1 || (current == 2 && args[1] == "") {
			return word("entity", "block")
		}
		entityArgs := strings.EqualFold(args[1], "entity")
		blockArgs := strings.EqualFold(args[1], "block")
		if strings.EqualFold(args[0], "replace") {
			switch {
			case (current == 2 && entityArgs) || (current == 3 && entityArgs && args[2] == ""):
				return targetNames()
			case (current == 4 && entityArgs) || (current == 5 && entityArgs && args[4] == ""):
				return word("with")
			case (current == 5 && entityArgs) || (current == 6 && entityArgs && args[5] == ""):
				return strip(registry.ItemNames())
			case (current == 6 && blockArgs) || (current == 7 && blockArgs && args[6] == ""):
				return word("with")
			case (current == 7 && blockArgs) || (current == 8 && blockArgs && args[7] == ""):
				return strip(registry.ItemNames())
			}
			return nil
		}
		if strings.EqualFold(args[0], "modify") {
			switch {
			case (current == 2 && entityArgs) || (current == 3 && entityArgs && args[2] == ""):
				return targetNames()
			case (current == 4 && entityArgs) || (current == 5 && entityArgs && args[4] == ""):
				return word("set_count", "set_damage", "set_name")
			case (current == 6 && blockArgs) || (current == 7 && blockArgs && args[6] == ""):
				return word("set_count", "set_damage", "set_name")
			}
			return nil
		}
	case "give":
		if current == 0 {
			return strip(registry.ItemNames())
		}
		if current == 2 {
			return targetNames()
		}
	case "loot":
		if current == 0 {
			return word("give", "spawn", "insert", "replace")
		}
		switch strings.ToLower(args[0]) {
		case "give":
			if current == 1 {
				return targetNames()
			}
			if current == 2 {
				return word("loot")
			}
		case "spawn":
			if current == 4 {
				return word("loot")
			}
		case "insert":
			if current == 4 {
				return word("loot")
			}
		case "replace":
			if current == 1 {
				return word("block", "entity")
			}
			if current == 2 && strings.EqualFold(args[1], "entity") {
				return targetNames()
			}
			if current == 6 && strings.EqualFold(args[1], "block") {
				return word("loot")
			}
			if current == 5 && strings.EqualFold(args[1], "entity") {
				return word("loot")
			}
		}
	case "advancement":
		if current == 0 {
			return word("grant", "revoke")
		}
		if (current == 1 || current == 2) && len(args) > 0 &&
			(strings.EqualFold(args[0], "grant") || strings.EqualFold(args[0], "revoke")) {
			if current == 1 {
				return targetNames()
			}
			return nil
		}
	case "recipe":
		if current == 0 {
			return word("give", "take")
		}
		if current == 1 {
			return targetNames()
		}
	case "summon":
		if current == 0 {
			names := make([]string, 0, mobKindCount+24)
			for i := mobKind(0); i < mobKindCount; i++ {
				names = append(names, strings.TrimPrefix(mobKinds[i].name, "minecraft:"))
			}
			if s.textDisplayTypeID != 0 {
				names = append(names, "text_display")
			}
			if s.itemDisplayTypeID != 0 {
				names = append(names, "item_display")
			}
			if s.blockDisplayTypeID != 0 {
				names = append(names, "block_display")
			}
			if s.markerTypeID != 0 {
				names = append(names, "marker")
			}
			if s.interactionTypeID != 0 {
				names = append(names, "interaction")
			}
			names = append(names,
				"tnt", "item", "experience_orb", "falling_block", "lightning_bolt",
				"item_frame", "glow_item_frame", "end_crystal",
				"arrow", "spectral_arrow", "trident", "snowball", "egg",
				"ender_pearl", "splash_potion", "lingering_potion",
				"experience_bottle", "eye_of_ender", "fireball",
				"dragon_fireball", "wither_skull", "wind_charge", "breeze_wind_charge",
				"minecart", "chest_minecart", "hopper_minecart", "furnace_minecart", "tnt_minecart",
				"oak_boat", "oak_chest_boat")
			return names
		}
	case "setblock":
		if current == 3 {
			return blockNames()
		}
	case "fill":
		switch current {
		case 6:
			return blockNames()
		case 7:
			return word("replace", "keep", "destroy", "hollow", "outline", "strict")
		case 8:
			if len(args) > 7 {
				switch strings.ToLower(args[7]) {
				case "replace":
					return append(blockNames(), "strict")
				case "keep", "destroy", "hollow", "outline":
					return word("strict")
				}
			}
		case 9:
			if len(args) > 7 && strings.ToLower(args[7]) == "replace" {
				return word("strict")
			}
		}
	case "enchant":
		if current == 0 {
			names := append([]string{}, targetNames()...)
			return append(names, strip(registry.EnchantmentNames)...)
		}
		if current == 1 && (strings.HasPrefix(args[0], "@") || s.findJoinedPlayer(args[0]) != nil) {
			return strip(registry.EnchantmentNames)
		}
	case "effect":
		switch current {
		case 0:
			return word("give", "clear")
		case 1:
			return targetNames()
		case 2:
			return strip(registry.SyncEntryNames("minecraft:mob_effect"))
		}
	case "time":
		if current == 0 {
			return word("set", "add", "query")
		}
		// /time set 与 /time query 后跟空格时 current 会多进一位，
		// 两种位置都要给出子参数补全。
		if current == 1 || (current == 2 && args[1] == "") {
			switch strings.ToLower(args[0]) {
			case "set":
				return word("day", "night", "noon", "midnight")
			case "query":
				return word("daytime", "gametime", "day")
			}
		}
	case "weather":
		if current == 0 {
			return word("clear", "rain", "thunder")
		}
	case "difficulty":
		if current == 0 {
			return word("peaceful", "easy", "normal", "hard")
		}
	case "worldborder":
		if current == 0 {
			return word("get", "set", "add", "center", "damage", "warning")
		}
		if current == 1 {
			switch strings.ToLower(args[0]) {
			case "damage":
				return word("amount", "buffer")
			case "warning":
				return word("distance", "time")
			}
		}
	case "xp", "experience":
		if current == 0 {
			return word("add", "set", "query")
		}
		if current == 2 {
			return targetNames()
		}
	case "gamerule":
		if current == 0 {
			names := make([]string, 0, len(gameRuleSpecs))
			for _, spec := range gameRuleSpecs {
				names = append(names, spec.name)
			}
			return names
		}
		if current == 1 {
			if spec, ok := gameRuleSpecByName(args[0]); ok && spec.kind == gameRuleBool {
				return word("true", "false")
			}
		}
	}
	return nil
}

// blockNamesCache 是方块名补全的有序快照（只读共享）。
var blockNamesCache = sync.OnceValue(func() []string {
	names := make([]string, 0, len(registry.BlockStateIDs))
	seen := make(map[string]struct{}, len(registry.BlockStateIDs))
	for name := range registry.BlockStateIDs {
		name = strings.TrimPrefix(name, "minecraft:")
		if _, ok := seen[name]; ok {
			continue
		}
		seen[name] = struct{}{}
		names = append(names, name)
	}
	sort.Strings(names)
	return names
})

func blockNames() []string { return blockNamesCache() }

// chatSuggestions 为聊天文本（不以 "/" 开头）生成玩家名候选。
// 原版在聊天栏提及玩家时补全在线玩家名（取最后一个词作为前缀）。
func (s *Server) chatSuggestions(text string) (matches []string, start, length int) {
	wordStart := strings.LastIndexByte(text, ' ') + 1
	prefix := toLowerIfNeeded(text[wordStart:])
	if prefix == "" {
		return nil, 0, 0
	}
	for _, name := range s.onlineNames() {
		if hasPrefixFoldASCII(name, prefix) {
			matches = append(matches, name)
		}
	}
	return matches, wordStart, len(text) - wordStart
}

// onlineNames 返回排序后的在线玩家名列表。
func (s *Server) onlineNames() []string {
	s.mu.Lock()
	names := make([]string, 0, len(s.players))
	for _, player := range s.players {
		names = append(names, player.name)
	}
	s.mu.Unlock()
	sort.Strings(names)
	return names
}

// teleportToSpawn 把玩家传送回其当前维度的出生点。
// 由会话读循环调用，与读循环共享 teleportID。
func (s *session) teleportToSpawn() {
	x, y, z := s.server.spawnPositionFor(s.dimensionID())
	s.teleportToPosition(x, y, z)
}

// teleportToPosition 把玩家传送到当前维度的指定坐标并同步客户端。
func (s *session) teleportToPosition(x, y, z float64) {
	teleportID := s.teleportID.Add(1)
	s.setPlayerPosition(x, y, z, 0, 0)
	s.resetFallState()
	s.noteTeleport(teleportID)
	packet := protocol.EncodeSynchronizePlayerPosition(teleportID, x, y, z, 0, 0, 0, 0, 0)
	if err := s.writePacket(packet); err != nil {
		_ = s.conn.Close()
	}
}

// suggestCommand 返回与输入最接近且有权限使用的命令名（用于未知命令提示）。
func (s *Server) suggestCommand(player *session, name string) string {
	if len(name) > 64 {
		return ""
	}
	best := ""
	bestDistance := 3 // 只提示距离 1–2 的拼写错误
	for _, command := range commands {
		diff := len(name) - len(command.Name)
		if diff >= bestDistance || diff <= -bestDistance {
			continue
		}
		if !s.canUseCommand(player, command) {
			continue
		}
		distance := commandEditDistance(name, command.Name)
		if distance < bestDistance || (distance == bestDistance && command.Name < best) {
			best = command.Name
			bestDistance = distance
		}
	}
	return best
}

// commandEditDistance 是仅用于短命令名的 Levenshtein 距离。
func commandEditDistance(a, b string) int {
	if a == b {
		return 0
	}
	n := len(b) + 1
	var prev, curr []int
	var stackBuf [64]int
	if n <= 32 {
		prev = stackBuf[:n]
		curr = stackBuf[32 : 32+n]
	} else {
		prev = make([]int, n)
		curr = make([]int, n)
	}
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(a); i++ {
		curr[0] = i
		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			curr[j] = min(prev[j]+1, curr[j-1]+1, prev[j-1]+cost)
		}
		prev, curr = curr, prev
	}
	return prev[len(b)]
}
