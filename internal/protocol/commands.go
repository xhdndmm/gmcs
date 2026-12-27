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
	text, _, err = readStringAt(packet, offset+n)
	if err != nil {
		return 0, "", err
	}
	return transactionID, text, nil
}

// EncodeTabCompleteResponse 编码 Command Suggestions Response（0x0F）包。
// start 与 length 描述用候选替换请求文本中的哪一段（按字符计）。
func EncodeTabCompleteResponse(transactionID, start, length int32, matches []string) []byte {
	packet := AppendVarInt(nil, int32(PlayPacketIDTabComplete))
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
	nodes := []*commandTreeNode{{}} // 0 = root

	var appendNode func(*commandTreeNode) int32
	appendNode = func(node *commandTreeNode) int32 {
		id := int32(len(nodes))
		nodes = append(nodes, node)
		for _, child := range node.children {
			node.childIDs = append(node.childIDs, appendNode(child))
		}
		return id
	}

	for _, command := range commands {
		literal := &commandTreeNode{flags: commandNodeTypeLiteral, name: command.Name}
		if command.Executable {
			literal.flags |= commandNodeHasCommand
		}
		switch {
		case len(command.Args) > 0:
			for _, arg := range command.Args {
				literal.children = append(literal.children, commandArgNode(arg))
			}
		case command.ArgName != "":
			literal.children = append(literal.children, commandArgNode(CommandArg{
				Name: command.ArgName, Parser: command.ArgParser, Executable: true, Greedy: true,
			}))
		default:
			literal.flags |= commandNodeHasCommand
		}
		nodes[0].childIDs = append(nodes[0].childIDs, appendNode(literal))
	}

	packet := AppendVarInt(nil, int32(PlayPacketIDDeclareCommands))
	packet = AppendVarInt(packet, int32(len(nodes)))
	for _, node := range nodes {
		packet = append(packet, node.flags)
		packet = AppendVarInt(packet, int32(len(node.childIDs)))
		for _, child := range node.childIDs {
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

// commandTreeNode 是编码时使用的内部树节点。
type commandTreeNode struct {
	flags      byte
	name       string
	parser     int32
	greedy     bool
	properties []byte
	children   []*commandTreeNode
	childIDs   []int32
}

func commandArgNode(arg CommandArg) *commandTreeNode {
	node := &commandTreeNode{name: arg.Name, parser: arg.Parser, greedy: arg.Greedy, properties: arg.Properties}
	if arg.Literal {
		node.flags = commandNodeTypeLiteral
	} else {
		node.flags = commandNodeTypeArgument
	}
	if arg.Executable {
		node.flags |= commandNodeHasCommand
	}
	for _, child := range arg.Children {
		node.children = append(node.children, commandArgNode(child))
	}
	return node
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
	command, _, err := readStringAt(packet, offset)
	if err != nil {
		return "", err
	}
	if len(command) == 0 || len(command) > maxChatCommandLength {
		return "", fmt.Errorf("chat command length %d out of range", len(command))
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
	mode, _, err := DecodeVarInt(packet[offset:])
	if err != nil {
		return 0, err
	}
	if mode < 0 || mode > 3 {
		return 0, fmt.Errorf("invalid game mode %d", mode)
	}
	return mode, nil
}
