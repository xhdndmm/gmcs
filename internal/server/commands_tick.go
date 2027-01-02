//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"strconv"
	"time"

	"gmcs/internal/protocol"
)

const maxQueuedTickSteps = 1000000

// handleTickCommand 实现 /tick freeze|unfreeze|step|rate|query。
func (s *Server) handleTickCommand(player *session, argument string) {
	if s == nil || player == nil {
		return
	}
	var fieldBuf [4]string
	fields := r1910Fields(argument, fieldBuf[:])
	if len(fields) == 0 {
		player.tryWrite(protocol.EncodeSystemChat("用法：/tick freeze|unfreeze|step [次数]|rate <1-10000>|query"))
		return
	}
	switch r1005LowerASCII(fields[0]) {
	case "freeze":
		if len(fields) != 1 {
			player.tryWrite(protocol.EncodeSystemChat("用法：/tick freeze"))
			return
		}
		s.tickFrozen.Store(true)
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
			if err != nil || parsed < 1 || parsed > maxQueuedTickSteps {
				player.tryWrite(protocol.EncodeSystemChat("步数必须是 1–1000000"))
				return
			}
			steps = parsed
		}
		cur := s.tickSteps.Load()
		if cur < 0 {
			cur = 0
		}
		if cur >= maxQueuedTickSteps || steps > int64(maxQueuedTickSteps-cur) {
			player.tryWrite(protocol.EncodeSystemChat("待步进帧数超过上限（1000000）"))
			return
		}
		s.tickFrozen.Store(true)
		s.tickSteps.Add(int32(steps))
		var buf [64]byte
		b := append(buf[:0], "已排队 "...)
		b = strconv.AppendInt(b, steps, 10)
		b = append(b, " 帧；执行完毕后保持冻结"...)
		player.tryWrite(protocol.EncodeSystemChat(string(b)))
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
		var buf [48]byte
		b := append(buf[:0], "Tick rate 已设置为 "...)
		b = strconv.AppendInt(b, int64(rate), 10)
		player.tryWrite(protocol.EncodeSystemChat(string(b)))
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
		var buf [128]byte
		b := append(buf[:0], "Tick 状态："...)
		b = append(b, state...)
		b = append(b, "，rate="...)
		b = strconv.AppendInt(b, rate, 10)
		b = append(b, "，已执行="...)
		b = strconv.AppendInt(b, s.metrics.ticks.Load(), 10)
		b = append(b, "，待步进="...)
		b = strconv.AppendInt(b, int64(s.tickSteps.Load()), 10)
		player.tryWrite(protocol.EncodeSystemChat(string(b)))
	default:
		player.tryWrite(protocol.EncodeSystemChat("用法：/tick freeze|unfreeze|step [次数]|rate <1-10000>|query"))
	}
}
