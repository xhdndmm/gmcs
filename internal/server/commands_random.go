//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"fmt"
	"strconv"
	"strings"

	"gmcs/internal/protocol"
)

// handleRandomCommand 实现 /random value <min> <max> 与 /random roll <max>。
// 当前不支持命名随机序列；结果使用服务器的确定性随机源。
func (s *Server) handleRandomCommand(player *session, argument string) {
	fields := strings.Fields(argument)
	if len(fields) < 3 && !(len(fields) == 2 && strings.EqualFold(fields[0], "roll")) {
		player.tryWrite(protocol.EncodeSystemChat("用法：/random value <最小值> <最大值> | /random roll <最大值>"))
		return
	}
	switch strings.ToLower(fields[0]) {
	case "value":
		if len(fields) != 3 {
			player.tryWrite(protocol.EncodeSystemChat("用法：/random value <最小值> <最大值>"))
			return
		}
		minValue, errMin := strconv.ParseInt(fields[1], 10, 32)
		maxValue, errMax := strconv.ParseInt(fields[2], 10, 32)
		if errMin != nil || errMax != nil || maxValue < minValue {
			player.tryWrite(protocol.EncodeSystemChat("范围无效"))
			return
		}
		value := minValue + int64(s.nextRandom()%uint64(maxValue-minValue+1))
		player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf("随机结果：%d", value)))
	case "roll":
		if len(fields) != 2 {
			player.tryWrite(protocol.EncodeSystemChat("用法：/random roll <最大值>"))
			return
		}
		maxValue, err := strconv.ParseInt(fields[1], 10, 32)
		if err != nil || maxValue < 1 {
			player.tryWrite(protocol.EncodeSystemChat("最大值必须是正整数"))
			return
		}
		value := int64(s.nextRandom()%uint64(maxValue)) + 1
		player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf("随机结果：%d", value)))
	default:
		player.tryWrite(protocol.EncodeSystemChat("用法：/random value <最小值> <最大值> | /random roll <最大值>"))
	}
}
