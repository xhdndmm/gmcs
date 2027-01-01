//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package protocol

import "fmt"

// Play 阶段的命令包 ID。
const (
	// PlayPacketIDDeclareCommands 是 Commands（clientbound）。
	PlayPacketIDDeclareCommands = 0x10
	// PlayPacketIDTabComplete 是 Command Suggestions Response（clientbound）。
	PlayPacketIDTabComplete = 0x0F
	// PlayServerboundPacketIDChatCommand 是 Chat Command（无签名）。
	PlayServerboundPacketIDChatCommand = 0x06
	// PlayServerboundPacketIDChatCommandSigned 是 Chat Command（带签名）。
	PlayServerboundPacketIDChatCommandSigned = 0x07
	// PlayServerboundPacketIDTabComplete 是 Command Suggestion Request。
	PlayServerboundPacketIDTabComplete = 0x0E
)

// maxChatCommandLength 是命令文本的最大字节数（与 1.21.11 一致）。
const maxChatCommandLength = 32500

// command_node.flags 的位定义（1.21.11：高位到低位为
// unused(2) | allows_restricted | has_custom_suggestions | has_redirect_node |
// has_command | type(2)）。
const (
	commandNodeTypeLiteral  = 0x01
	commandNodeTypeArgument = 0x02
	commandNodeHasCommand   = 0x04
)

// BrigadierStringParser 是 brigadier:string 的 parser ID（1.21.11）。
const BrigadierStringParser = 5

// 1.21.11 的 ArgumentTypeInfos 注册顺序（即网络 parser ID）。
// EntityParser 需要额外的 flags 字节（2=多玩家，3=单玩家），
// BrigadierIntegerParser 需要 flags + min/max；均通过 CommandArg.Properties
// 写入。其余类型是无需额外属性的单例参数。
const (
	BrigadierBoolParser    = 0
	BrigadierFloatParser   = 1
	BrigadierDoubleParser  = 2
	BrigadierIntegerParser = 3
	BrigadierLongParser    = 4
	EntityParser           = 6
	BlockPosParser         = 8
	Vec3Parser             = 10
	BlockStateParser       = 12
	BlockPredicateParser   = 13
	ItemStackParser        = 14
	RotationParser         = 29
	DimensionParser        = 41
	GameModeParser         = 42
	TimeParser             = 43
)

// StringGreedyPhrase 是 brigadier:string 的 greedy 属性（读入整行剩余内容）。
const StringGreedyPhrase = 2

// ParseTabCompleteRequest 解析 Command Suggestion Request（0x0E）包。
func ParseTabCompleteRequest(packet []byte) (transactionID int32, text string, err error) {
	packetID, offset, err := DecodeVarInt(packet)
	if err != nil || packetID != PlayServerboundPacketIDTabComplete {
		return 0, "", fmt.Errorf("invalid tab complete packet")
	}
	transactionID, n, err := DecodeVarInt(packet[offset:])
	if err != nil {
		return 0, "", err
	}
	text, end, err := readStringAt(packet, offset+n)
	if err != nil {
		return 0, "", err
	}
	if end != len(packet) {
		return 0, "", fmt.Errorf("tab complete packet has %d trailing bytes", len(packet)-end)
	}
	if len(text) > maxChatCommandLength {
		return 0, "", fmt.Errorf("tab complete text length %d exceeds limit", len(text))
	}
	return transactionID, text, nil
}

// EncodeTabCompleteResponse 编码 Command Suggestions Response（0x0F）包。
// start 与 length 描述用候选替换请求文本中的哪一段（按字符计）。
func EncodeTabCompleteResponse(transactionID, start, length int32, matches []string) []byte {
	size := 1 + varIntLen(transactionID) + varIntLen(start) + varIntLen(length) + varIntLen(int32(len(matches)))
	for _, match := range matches {
		size += varIntLen(int32(len(match))) + len(match) + 1
	}
	packet := make([]byte, 0, size)
	packet = AppendVarInt(packet, int32(PlayPacketIDTabComplete))
	packet = AppendVarInt(packet, transactionID)
	packet = AppendVarInt(packet, start)
	packet = AppendVarInt(packet, length)
	packet = AppendVarInt(packet, int32(len(matches)))
	for _, match := range matches {
		packet = appendString(packet, match)
		packet = append(packet, 0x00) // 无 tooltip。
	}
	return packet
}

// CommandDef 定义服务器向客户端声明的一个命令。
type CommandDef struct {
	// Name 是命令名（不含前导斜杠）。
	Name string
	// ArgName 非空时该命令带一个参数（如 /say <message>）。
	// 需要多级参数/子命令时改用 Args。
	ArgName string
	// ArgParser 是参数的 parser ID；0 表示默认的 greedy 字符串
	// （brigadier:string + GREEDY_PHRASE）。
	ArgParser int32
	// Args 是命令的可选参数/子命令树；非空时优先于 ArgName。
	Args []CommandArg
	// Executable 表示命令本身（无参数时）也可执行；用于 /help [command]。
	Executable bool
}

// CommandArg 是命令树中的一个参数或 literal 子命令。
// Literal 为 true 时 Name 是子命令文本；否则 Name 是参数名。
// Executable 表示在该节点结束也能执行命令（用于可选参数/中间节点）。
type CommandArg struct {
	Name       string
	Parser     int32
	Literal    bool
	Executable bool
	// Greedy 仅对 brigadier:string 生效；true = 读取整行剩余内容。
	Greedy bool
	// Properties 是 parser 的额外序列化属性（例如 entity 的
	// single/players 标志）。string parser 仍使用 Greedy。
	Properties []byte
	Children   []CommandArg
}

// EncodeDeclareCommands 编码 Commands 包：root + 每个命令的 literal 节点，
// 命令可带单参数（ArgName）或递归参数/子命令树（Args）。
// 节点编号从 0 开始，0 号固定为 root。
func EncodeDeclareCommands(commands []CommandDef) []byte {
	nodeCount, childCount := countCommandTree(commands)
	nodes := make([]commandTreeNode, 1, nodeCount)
	allChildIDs := make([]int32, len(commands), childCount)
	nodes[0].childStart = 0
	nodes[0].childCount = len(commands)

	for i, command := range commands {
		flags := byte(commandNodeTypeLiteral)
		if command.Executable {
			flags |= commandNodeHasCommand
		}
		var id int32
		switch {
		case len(command.Args) > 0:
			id = int32(len(nodes))
			nodes = append(nodes, commandTreeNode{flags: flags, name: command.Name})
			childStart := len(allChildIDs)
			allChildIDs = append(allChildIDs, make([]int32, len(command.Args))...)
			nodes[id].childStart = childStart
			nodes[id].childCount = len(command.Args)
			for j, arg := range command.Args {
				var childID int32
				childID, nodes, allChildIDs = appendCommandArgNode(nodes, allChildIDs, arg)
				allChildIDs[childStart+j] = childID
			}
		case command.ArgName != "":
			id = int32(len(nodes))
			nodes = append(nodes, commandTreeNode{flags: flags, name: command.Name})
			childStart := len(allChildIDs)
			allChildIDs = append(allChildIDs, 0)
			nodes[id].childStart = childStart
			nodes[id].childCount = 1
			var childID int32
			childID, nodes, allChildIDs = appendCommandArgNode(nodes, allChildIDs, CommandArg{
				Name: command.ArgName, Parser: command.ArgParser, Executable: true, Greedy: true,
			})
			allChildIDs[childStart] = childID
		default:
			id = int32(len(nodes))
			nodes = append(nodes, commandTreeNode{flags: flags | commandNodeHasCommand, name: command.Name})
		}
		allChildIDs[i] = id
	}

	size := 1 + varIntLen(int32(len(nodes))) + 1
	for i := range nodes {
		node := &nodes[i]
		size += 1 + varIntLen(int32(node.childCount))
		for _, child := range allChildIDs[node.childStart : node.childStart+node.childCount] {
			size += varIntLen(child)
		}
		if node.flags&commandNodeTypeLiteral != 0 || node.flags&commandNodeTypeArgument != 0 {
			size += varIntLen(int32(len(node.name))) + len(node.name)
		}
		if node.flags&commandNodeTypeArgument != 0 {
			parser := node.parser
			if parser == 0 {
				parser = BrigadierStringParser
			}
			size += varIntLen(parser)
			if parser == BrigadierStringParser {
				size++ // 0 or StringGreedyPhrase (2) are both 1-byte VarInts
			} else {
				size += len(node.properties)
			}
		}
	}

	packet := make([]byte, 0, size)
	packet = AppendVarInt(packet, int32(PlayPacketIDDeclareCommands))
	packet = AppendVarInt(packet, int32(len(nodes)))
	for i := range nodes {
		node := &nodes[i]
		packet = append(packet, node.flags)
		packet = AppendVarInt(packet, int32(node.childCount))
		for _, child := range allChildIDs[node.childStart : node.childStart+node.childCount] {
			packet = AppendVarInt(packet, child)
		}
		if node.flags&commandNodeTypeLiteral != 0 || node.flags&commandNodeTypeArgument != 0 {
			packet = appendString(packet, node.name)
		}
		if node.flags&commandNodeTypeArgument != 0 {
			parser := node.parser
			if parser == 0 {
				parser = BrigadierStringParser
			}
			packet = AppendVarInt(packet, parser)
			if parser == BrigadierStringParser {
				if node.greedy {
					packet = AppendVarInt(packet, StringGreedyPhrase)
				} else {
					packet = AppendVarInt(packet, 0)
				}
			} else {
				packet = append(packet, node.properties...)
			}
		}
	}
	return AppendVarInt(packet, 0)
}

// commandTreeNode 是编码时使用的内部扁平树节点。
type commandTreeNode struct {
	flags      byte
	greedy     bool
	name       string
	parser     int32
	properties []byte
	childStart int
	childCount int
}

func countCommandTree(commands []CommandDef) (nodes, children int) {
	nodes = 1 + len(commands)
	children = len(commands)
	for i := range commands {
		cmd := &commands[i]
		switch {
		case len(cmd.Args) > 0:
			children += len(cmd.Args)
			for j := range cmd.Args {
				n, c := countCommandArg(&cmd.Args[j])
				nodes += n
				children += c
			}
		case cmd.ArgName != "":
			nodes++
			children++
		}
	}
	return nodes, children
}

func countCommandArg(arg *CommandArg) (nodes, children int) {
	nodes = 1
	children = len(arg.Children)
	for i := range arg.Children {
		n, c := countCommandArg(&arg.Children[i])
		nodes += n
		children += c
	}
	return nodes, children
}

func appendCommandArgNode(nodes []commandTreeNode, allChildIDs []int32, arg CommandArg) (int32, []commandTreeNode, []int32) {
	flags := byte(commandNodeTypeArgument)
	if arg.Literal {
		flags = commandNodeTypeLiteral
	}
	if arg.Executable {
		flags |= commandNodeHasCommand
	}
	id := int32(len(nodes))
	childStart := len(allChildIDs)
	childCount := len(arg.Children)
	nodes = append(nodes, commandTreeNode{
		flags:      flags,
		greedy:     arg.Greedy,
		name:       arg.Name,
		parser:     arg.Parser,
		properties: arg.Properties,
		childStart: childStart,
		childCount: childCount,
	})
	if childCount > 0 {
		allChildIDs = append(allChildIDs, make([]int32, childCount)...)
		for i := range arg.Children {
			var childID int32
			childID, nodes, allChildIDs = appendCommandArgNode(nodes, allChildIDs, arg.Children[i])
			allChildIDs[childStart+i] = childID
		}
	}
	return id, nodes, allChildIDs
}

// ParseChatCommand 解析 Chat Command（0x06 无签名与 0x07 带签名）包的
// 第一个字段：命令文本（不含前导 "/"）。
func ParseChatCommand(packet []byte) (string, error) {
	packetID, offset, err := DecodeVarInt(packet)
	if err != nil {
		return "", fmt.Errorf("invalid chat command packet")
	}
	if packetID != PlayServerboundPacketIDChatCommand && packetID != PlayServerboundPacketIDChatCommandSigned {
		return "", fmt.Errorf("invalid chat command packet ID %#x", packetID)
	}
	command, end, err := readStringAt(packet, offset)
	if err != nil {
		return "", err
	}
	if len(command) == 0 || len(command) > maxChatCommandLength {
		return "", fmt.Errorf("chat command length %d out of range", len(command))
	}
	if packetID == PlayServerboundPacketIDChatCommand && end != len(packet) {
		return "", fmt.Errorf("chat command packet has %d trailing bytes", len(packet)-end)
	}
	return command, nil
}

// PlayServerboundPacketIDChangeGameMode 是 Change Game Mode（0x04）。
// F3+F4 调试界面的游戏模式切换器发送该包，字段是 GameType 序号。
const PlayServerboundPacketIDChangeGameMode = 0x04

// ParseChangeGameMode 解析 Change Game Mode 包。
func ParseChangeGameMode(packet []byte) (int32, error) {
	packetID, offset, err := DecodeVarInt(packet)
	if err != nil || packetID != PlayServerboundPacketIDChangeGameMode {
		return 0, fmt.Errorf("invalid change game mode packet")
	}
	mode, size, err := DecodeVarInt(packet[offset:])
	if err != nil {
		return 0, err
	}
	if offset+size != len(packet) {
		return 0, fmt.Errorf("change game mode packet has %d trailing bytes", len(packet)-offset-size)
	}
	if mode < 0 || mode > 3 {
		return 0, fmt.Errorf("invalid game mode %d", mode)
	}
	return mode, nil
}
