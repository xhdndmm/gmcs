//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"strconv"
	"strings"

	"gmcs/internal/protocol"
)

const r1810HexDigits = "0123456789abcdef"

func r1810IsASCIISpace(b byte) bool {
	return b == ' ' || b == '\t' || b == '\n' || b == '\v' || b == '\f' || b == '\r'
}

func r1810TrimSpaceASCII(s string) string {
	start := 0
	for start < len(s) {
		c := s[start]
		if c >= 0x80 {
			return strings.TrimSpace(s[start:])
		}
		if !r1810IsASCIISpace(c) {
			break
		}
		start++
	}
	end := len(s)
	for end > start {
		c := s[end-1]
		if c >= 0x80 {
			return strings.TrimSpace(s[start:end])
		}
		if !r1810IsASCIISpace(c) {
			break
		}
		end--
	}
	return s[start:end]
}

func r1810FieldsASCII(s string, dst []string) []string {
	out := dst[:0]
	n := len(s)
	i := 0
	for i < n {
		for i < n {
			c := s[i]
			if c >= 0x80 {
				return append(dst[:0], strings.Fields(s)...)
			}
			if !r1810IsASCIISpace(c) {
				break
			}
			i++
		}
		if i >= n {
			break
		}
		start := i
		for i < n {
			c := s[i]
			if c >= 0x80 {
				return append(dst[:0], strings.Fields(s)...)
			}
			if r1810IsASCIISpace(c) {
				break
			}
			i++
		}
		out = append(out, s[start:i])
	}
	return out
}

func r1810ToLowerASCII(s string) string {
	hasUpper := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 0x80 {
			return strings.ToLower(s)
		}
		if c >= 'A' && c <= 'Z' {
			hasUpper = true
		}
	}
	if !hasUpper {
		return s
	}
	if len(s) <= 64 {
		var buf [64]byte
		for i := 0; i < len(s); i++ {
			c := s[i]
			if c >= 'A' && c <= 'Z' {
				c += 'a' - 'A'
			}
			buf[i] = c
		}
		return string(buf[:len(s)])
	}
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		b.WriteByte(c)
	}
	return b.String()
}

func r1810EqualFoldASCII(a, lowerB string) bool {
	if len(a) != len(lowerB) {
		return false
	}
	for i := 0; i < len(a); i++ {
		c := a[i]
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		if c != lowerB[i] {
			return false
		}
	}
	return true
}

func r1810ContainsInvalidIDByte(s string) bool {
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case ' ', '\t', '\r', '\n', 0:
			return true
		}
	}
	return false
}

func r1810Hex16(u [16]byte) string {
	var buf [32]byte
	for i, b := range u {
		buf[i*2] = r1810HexDigits[b>>4]
		buf[i*2+1] = r1810HexDigits[b&0x0f]
	}
	return string(buf[:])
}

func r1810FormatUUID(u [16]byte) string {
	var buf [36]byte
	j := 0
	for i, b := range u {
		if i == 4 || i == 6 || i == 8 || i == 10 {
			buf[j] = '-'
			j++
		}
		buf[j] = r1810HexDigits[b>>4]
		buf[j+1] = r1810HexDigits[b&0x0f]
		j += 2
	}
	return string(buf[:])
}

func r1810JoinArgs(fields []string) string {
	switch len(fields) {
	case 0:
		return ""
	case 1:
		return fields[0]
	default:
		return strings.Join(fields, " ")
	}
}

// commandResult 是命令执行后的统一结果：result 对应原版命令返回值
// （/execute store result 写入的整数），success 表示命令是否成功
// （/execute store success 写入 1 或 0）。
type commandResult struct {
	result  int
	success bool
}

func commandSuccess(result int) commandResult {
	return commandResult{result: result, success: true}
}

func commandFailure() commandResult {
	return commandResult{}
}

func (r commandResult) storeResultValue() int {
	if !r.success {
		return 0
	}
	return r.result
}

func (r commandResult) storeSuccessValue() int {
	if r.success {
		return 1
	}
	return 0
}

// executeCommandWithResult 执行一条命令并返回可观测结果。大部分命令沿用
// 既有处理函数（结果按成功 1 计），数值型命令（data get、clear、seed、
// function、execute 等）返回真实数值结果。
func (s *Server) executeCommandWithResult(executor, player *session, source commandSource, commandLine string) commandResult {
	if s == nil || executor == nil || player == nil {
		return commandFailure()
	}
	fields, err := splitCommandTokens(commandLine)
	if err != nil {
		player.tryWrite(protocol.EncodeSystemChat("命令语法错误：" + err.Error()))
		return commandFailure()
	}
	if len(fields) == 0 {
		return commandFailure()
	}
	name := r1810ToLowerASCII(strings.TrimPrefix(fields[0], "/"))
	command, ok := commandByName(name)
	if !ok {
		s.writeUnknownCommand(executor, player, name)
		return commandFailure()
	}
	if !s.canUseCommand(executor, command) {
		player.tryWrite(protocol.EncodeSystemChat(permissionDeniedMessage(command)))
		return commandFailure()
	}
	switch name {
	case "seed":
		return s.executeSeedCommandResult(player, fields)
	case "data":
		return s.executeDataCommandResult(player, source, rawCommandArgument(commandLine))
	case "fill":
		return s.handleFillCommand(player, source, rawCommandArgument(commandLine))
	case "clear":
		return s.handleClearCommand(player, source, r1810JoinArgs(fields[1:]))
	case "function":
		return s.handleFunctionCommand(executor, player, source, rawCommandArgument(commandLine), 0)
	case "execute":
		return s.handleExecuteCommand(executor, player, source, rawCommandArgument(commandLine))
	case "place":
		return s.handlePlaceCommand(player, source, r1810JoinArgs(fields[1:]))
	case "stopwatch":
		return s.handleStopwatchCommand(player, r1810JoinArgs(fields[1:]))
	case "waypoint":
		return s.handleWaypointCommand(player, source, r1810JoinArgs(fields[1:]))
	case "datapack":
		return s.handleDatapackCommand(player, rawCommandArgument(commandLine))
	case "random":
		return s.handleRandomCommand(player, r1810JoinArgs(fields[1:]))
	}
	s.auditLog("command", "player", executor.name, "command", commandLine)
	s.handleCommandWithSource(executor, player, source, commandLine)
	return commandSuccess(1)
}

func (s *Server) writeUnknownCommand(executor, player *session, name string) {
	if s == nil || player == nil {
		return
	}
	if hint := s.suggestCommand(executor, name); hint != "" {
		player.tryWrite(protocol.EncodeSystemChat("未知命令：" + name + "（你是不是想输入 /" + hint + "？）"))
	} else {
		player.tryWrite(protocol.EncodeSystemChat("未知命令：" + name + "（输入 /help 查看可用命令）"))
	}
}

func (s *Server) executeSeedCommandResult(player *session, fields []string) commandResult {
	if s == nil || player == nil {
		return commandFailure()
	}
	if len(fields) > 1 {
		player.tryWrite(protocol.EncodeSystemChat("用法：/seed"))
		return commandFailure()
	}
	s.auditLog("command", "player", player.name, "command", r1810JoinArgs(fields))
	var buf [48]byte
	b := append(buf[:0], "世界种子："...)
	b = strconv.AppendInt(b, s.config.WorldSeed, 10)
	player.tryWrite(protocol.EncodeSystemChat(string(b)))
	// 原版 /seed 的结果就是世界种子；scoreboard 只能存 32 位整数，赋值时
	// 由 setExecuteStoreScore 截断，与 GameCommand 的 int 返回值一致。
	return commandSuccess(int(int32(s.config.WorldSeed)))
}

// executeDataCommandResult 是 /data 的结果感知路径：get 返回数值标签
// （含可选 scale）或 1；写操作成功时返回 1。
func (s *Server) executeDataCommandResult(player *session, source commandSource, argument string) commandResult {
	if s == nil || player == nil {
		return commandFailure()
	}
	fields, parseErr := splitSummonFields(argument)
	if parseErr != nil {
		player.tryWrite(protocol.EncodeSystemChat("命令语法错误：" + parseErr.Error()))
		return commandFailure()
	}
	if len(fields) >= 1 && s.handleDataMutation(player, source, fields) {
		return commandSuccess(1)
	}
	if len(fields) < 2 || !r1810EqualFoldASCII(fields[0], "get") {
		player.tryWrite(protocol.EncodeSystemChat("用法：/data get|merge|modify|remove entity|block ..."))
		return commandFailure()
	}
	switch r1810ToLowerASCII(fields[1]) {
	case "entity":
		if len(fields) < 3 || len(fields) > 5 {
			player.tryWrite(protocol.EncodeSystemChat("用法：/data get entity <目标> [路径] [scale]"))
			return commandFailure()
		}
		scale := 1
		if len(fields) == 5 {
			parsed, err := strconv.Atoi(r1810TrimSpaceASCII(fields[4]))
			if err != nil {
				player.tryWrite(protocol.EncodeSystemChat("scale 必须是整数：" + fields[4]))
				return commandFailure()
			}
			scale = parsed
		}
		entities, err := s.resolveCommandEntitiesFrom(player, source, fields[2])
		if err != nil {
			player.tryWrite(protocol.EncodeSystemChat(err.Error()))
			return commandFailure()
		}
		if len(entities) != 1 {
			player.tryWrite(protocol.EncodeSystemChat("目标选择器必须匹配单个实体。"))
			return commandFailure()
		}
		data := commandEntityData(entities[0])
		path := ""
		if len(fields) >= 4 {
			path = fields[3]
		}
		value, label, err := selectCommandData(data, path)
		if err != nil {
			player.tryWrite(protocol.EncodeSystemChat(err.Error()))
			return commandFailure()
		}
		player.tryWrite(protocol.EncodeSystemChat(entities[0].name + " has the following entity data: " + formatDataResult(label, value)))
		return commandSuccess(commandDataResultValue(value, path, scale))
	case "block":
		if len(fields) < 5 || len(fields) > 7 {
			player.tryWrite(protocol.EncodeSystemChat("用法：/data get block <x> <y> <z> [路径] [scale]"))
			return commandFailure()
		}
		x, y, z, err := commandBlockPositionFrom(source, fields[2], fields[3], fields[4])
		if err != nil {
			player.tryWrite(protocol.EncodeSystemChat("坐标无效：" + err.Error()))
			return commandFailure()
		}
		w := s.worldFor(source.dim)
		if w == nil {
			player.tryWrite(protocol.EncodeSystemChat("目标维度不可用。"))
			return commandFailure()
		}
		entity, err := w.BlockEntityAt(x, y, z)
		if err != nil {
			player.tryWrite(protocol.EncodeSystemChat("读取方块实体失败：" + err.Error()))
			return commandFailure()
		}
		data := blockEntityData(entity)
		path := ""
		scale := 1
		if len(fields) >= 6 {
			path = fields[5]
		}
		if len(fields) == 7 {
			parsed, err := strconv.Atoi(r1810TrimSpaceASCII(fields[6]))
			if err != nil {
				player.tryWrite(protocol.EncodeSystemChat("scale 必须是整数：" + fields[6]))
				return commandFailure()
			}
			scale = parsed
		}
		value, label, err := selectCommandData(data, path)
		if err != nil {
			player.tryWrite(protocol.EncodeSystemChat(err.Error()))
			return commandFailure()
		}
		formatted := formatDataResult(label, value)
		var b strings.Builder
		var numBuf [24]byte
		b.Grow(64 + len(formatted))
		b.WriteString("Block at (")
		b.Write(strconv.AppendInt(numBuf[:0], int64(x), 10))
		b.WriteString(", ")
		b.Write(strconv.AppendInt(numBuf[:0], int64(y), 10))
		b.WriteString(", ")
		b.Write(strconv.AppendInt(numBuf[:0], int64(z), 10))
		b.WriteString(") has the following block data: ")
		b.WriteString(formatted)
		player.tryWrite(protocol.EncodeSystemChat(b.String()))
		return commandSuccess(commandDataResultValue(value, path, scale))
	default:
		player.tryWrite(protocol.EncodeSystemChat("用法：/data get|merge|modify|remove entity|block ..."))
		return commandFailure()
	}
}

// commandDataResultValue 按原版 DataCommands.getData 规则计算命令结果：
// 数值标签返回 floor(value * scale)，非数值/整复合查询返回 1。
func commandDataResultValue(value, path string, scale int) int {
	if r1810TrimSpaceASCII(path) == "" {
		return 1
	}
	number, ok := parseDataNumericValue(value)
	if !ok {
		return 1
	}
	product := number * float64(scale)
	if !isFiniteFloat64(product) {
		if math.IsInf(product, 1) {
			return math.MaxInt32
		}
		if math.IsInf(product, -1) {
			return math.MinInt32
		}
		return 0
	}
	result := math.Floor(product)
	if result > math.MaxInt32 {
		return math.MaxInt32
	}
	if result < math.MinInt32 {
		return math.MinInt32
	}
	return int(result)
}

// parseDataNumericValue 解析命令数据文本中的数值 SNBT 标量（支持类型后缀）。
func parseDataNumericValue(value string) (float64, bool) {
	text := r1810TrimSpaceASCII(value)
	if text == "" {
		return 0, false
	}
	switch text[len(text)-1] {
	case 'b', 'B', 's', 'S', 'L', 'l', 'f', 'F', 'd', 'D':
		// 仅当后缀前是合法数字时才剥离，避免把 "foo" 误判为数值。
		if number, err := strconv.ParseFloat(text[:len(text)-1], 64); err == nil {
			if math.IsNaN(number) || math.IsInf(number, 0) {
				return 0, false
			}
			return number, true
		}
	}
	number, err := strconv.ParseFloat(text, 64)
	if err != nil || math.IsNaN(number) || math.IsInf(number, 0) {
		return 0, false
	}
	return number, true
}
