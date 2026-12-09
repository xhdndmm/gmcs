//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"gmcs/internal/protocol"
)

// handleTickCommand 实现 /tick freeze|unfreeze|step|rate|query。
func (s *Server) handleTickCommand(player *session, argument string) {
	fields := strings.Fields(argument)
	if len(fields) == 0 {
		player.tryWrite(protocol.EncodeSystemChat("用法：/tick freeze|unfreeze|step [次数]|rate <1-10000>|query"))
		return
	}
	switch strings.ToLower(fields[0]) {
	case "freeze":
		if len(fields) != 1 {
			player.tryWrite(protocol.EncodeSystemChat("用法：/tick freeze"))
			return
		}
		s.tickFrozen.Store(true)
		s.tickSteps.Store(0)
		player.tryWrite(protocol.EncodeSystemChat("服务器 Tick 已冻结"))
	case "unfreeze":
		if len(fields) != 1 {
			player.tryWrite(protocol.EncodeSystemChat("用法：/tick unfreeze"))
			return
		}
		s.tickFrozen.Store(false)
		s.tickSteps.Store(0)
		player.tryWrite(protocol.EncodeSystemChat("服务器 Tick 已恢复"))
	case "step":
		if len(fields) > 2 {
			player.tryWrite(protocol.EncodeSystemChat("用法：/tick step [次数]"))
			return
		}
		steps := int64(1)
		if len(fields) == 2 {
			parsed, err := strconv.ParseInt(fields[1], 10, 32)
			if err != nil || parsed < 1 || parsed > 1000000 {
				player.tryWrite(protocol.EncodeSystemChat("步数必须是 1–1000000"))
				return
			}
			steps = parsed
		}
		s.tickFrozen.Store(true)
		s.tickSteps.Add(int32(steps))
		player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf("已排队 %d 帧；执行完毕后保持冻结", steps)))
	case "rate":
		if len(fields) != 2 {
			player.tryWrite(protocol.EncodeSystemChat("用法：/tick rate <1-10000>"))
			return
		}
		rate, err := strconv.Atoi(fields[1])
		if err != nil || rate < 1 || rate > 10000 {
			player.tryWrite(protocol.EncodeSystemChat("tick rate 必须是 1–10000"))
			return
		}
		s.tickRateNanos.Store(int64(time.Second) / int64(rate))
		player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf("Tick rate 已设置为 %d", rate)))
	case "query":
		rate := int64(0)
		interval := s.currentTickInterval()
		if interval > 0 {
			rate = int64(time.Second) / int64(interval)
		}
		state := "运行中"
		if s.tickFrozen.Load() {
			state = "已冻结"
		}
		player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf(
			"Tick 状态：%s，rate=%d，已执行=%d，待步进=%d", state, rate,
			s.metrics.ticks.Load(), s.tickSteps.Load())))
	default:
		player.tryWrite(protocol.EncodeSystemChat("用法：/tick freeze|unfreeze|step [次数]|rate <1-10000>|query"))
	}
}
