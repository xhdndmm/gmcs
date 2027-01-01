//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"gmcs/internal/protocol"
)

const (
	stopwatchUsage    = "用法：/stopwatch <create|query|restart|remove> <id> [scale]"
	maxStopwatches    = 256
	maxStopwatchIDLen = 128
)

// stopwatchNowTime 返回当前秒表时钟；测试可通过 s.stopwatchNow 注入确定性时钟。
func (s *Server) stopwatchNowTime() time.Time {
	if s.stopwatchNow != nil {
		return s.stopwatchNow()
	}
	return time.Now()
}

// normalizeStopwatchID 规范化秒表资源定位符（缺省命名空间补 minecraft:）。
func normalizeStopwatchID(raw string) (string, bool) {
	id := strings.TrimSpace(raw)
	if id == "" || strings.ContainsAny(id, " \t\r\n\x00") {
		return "", false
	}
	if !strings.Contains(id, ":") {
		id = "minecraft:" + id
	}
	if len(id) > maxStopwatchIDLen {
		return "", false
	}
	parts := strings.SplitN(id, ":", 2)
	if parts[0] == "" || parts[1] == "" {
		return "", false
	}
	return strings.ToLower(id), true
}

// handleStopwatchCommand 处理 /stopwatch create|query|restart|remove。
func (s *Server) handleStopwatchCommand(player *session, argument string) commandResult {
	if s == nil || player == nil {
		return commandFailure()
	}
	fields := strings.Fields(argument)
	if len(fields) < 2 {
		player.tryWrite(protocol.EncodeSystemChat(stopwatchUsage))
		return commandFailure()
	}
	action := strings.ToLower(fields[0])
	id, ok := normalizeStopwatchID(fields[1])
	if !ok {
		player.tryWrite(protocol.EncodeSystemChat("无效的秒表 ID：" + fields[1]))
		return commandFailure()
	}

	now := s.stopwatchNowTime()
	s.stopwatchMu.Lock()
	if s.stopwatches == nil {
		s.stopwatches = make(map[string]time.Time)
	}
	switch action {
	case "create":
		if len(fields) != 2 {
			s.stopwatchMu.Unlock()
			player.tryWrite(protocol.EncodeSystemChat("用法：/stopwatch create <id>"))
			return commandFailure()
		}
		if _, exists := s.stopwatches[id]; exists {
			s.stopwatchMu.Unlock()
			player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf("秒表 %s 已存在", id)))
			return commandFailure()
		}
		if len(s.stopwatches) >= maxStopwatches {
			s.stopwatchMu.Unlock()
			player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf("秒表数量已达上限（%d）", maxStopwatches)))
			return commandFailure()
		}
		s.stopwatches[id] = now
		s.stopwatchMu.Unlock()
		player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf("已创建秒表 %s", id)))
		return commandSuccess(1)

	case "query":
		if len(fields) != 2 && len(fields) != 3 {
			s.stopwatchMu.Unlock()
			player.tryWrite(protocol.EncodeSystemChat("用法：/stopwatch query <id> [scale]"))
			return commandFailure()
		}
		scale := 1.0
		if len(fields) == 3 {
			parsed, err := strconv.ParseFloat(fields[2], 64)
			if err != nil || math.IsNaN(parsed) || math.IsInf(parsed, 0) {
				s.stopwatchMu.Unlock()
				player.tryWrite(protocol.EncodeSystemChat("无效的缩放系数：" + fields[2]))
				return commandFailure()
			}
			scale = parsed
		}
		started, exists := s.stopwatches[id]
		s.stopwatchMu.Unlock()
		if !exists {
			player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf("秒表 %s 不存在", id)))
			return commandFailure()
		}
		elapsed := now.Sub(started).Seconds()
		if !isFiniteFloat64(elapsed) || elapsed < 0 {
			elapsed = 0
		}
		scaled := elapsed * scale
		if !isFiniteFloat64(scaled) {
			player.tryWrite(protocol.EncodeSystemChat("秒表缩放结果溢出"))
			return commandFailure()
		}
		floored := math.Floor(scaled)
		if floored > math.MaxInt32 {
			floored = math.MaxInt32
		} else if floored < math.MinInt32 {
			floored = math.MinInt32
		}
		player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf("秒表 %s 已计时 %.3f 秒（缩放后 %.3f）", id, elapsed, scaled)))
		return commandSuccess(int(floored))

	case "restart":
		if len(fields) != 2 {
			s.stopwatchMu.Unlock()
			player.tryWrite(protocol.EncodeSystemChat("用法：/stopwatch restart <id>"))
			return commandFailure()
		}
		if _, exists := s.stopwatches[id]; !exists {
			s.stopwatchMu.Unlock()
			player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf("秒表 %s 不存在", id)))
			return commandFailure()
		}
		s.stopwatches[id] = now
		s.stopwatchMu.Unlock()
		player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf("已重置秒表 %s", id)))
		return commandSuccess(1)

	case "remove":
		if len(fields) != 2 {
			s.stopwatchMu.Unlock()
			player.tryWrite(protocol.EncodeSystemChat("用法：/stopwatch remove <id>"))
			return commandFailure()
		}
		if _, exists := s.stopwatches[id]; !exists {
			s.stopwatchMu.Unlock()
			player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf("秒表 %s 不存在", id)))
			return commandFailure()
		}
		delete(s.stopwatches, id)
		s.stopwatchMu.Unlock()
		player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf("已移除秒表 %s", id)))
		return commandSuccess(1)

	default:
		s.stopwatchMu.Unlock()
		player.tryWrite(protocol.EncodeSystemChat(stopwatchUsage))
		return commandFailure()
	}
}

// stopwatchFloatRange 表示浮点闭区间（支持 a、a..b、a..、..b）。
type stopwatchFloatRange struct {
	hasMin bool
	min    float64
	hasMax bool
	max    float64
}

func parseStopwatchFloatRange(raw string) (stopwatchFloatRange, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return stopwatchFloatRange{}, fmt.Errorf("范围不能为空")
	}
	if idx := strings.Index(raw, ".."); idx >= 0 {
		left := raw[:idx]
		right := raw[idx+2:]
		if strings.Contains(right, "..") {
			return stopwatchFloatRange{}, fmt.Errorf("无效的范围：%s", raw)
		}
		if left == "" && right == "" {
			return stopwatchFloatRange{}, fmt.Errorf("范围至少需要一侧边界：%s", raw)
		}
		var r stopwatchFloatRange
		if left != "" {
			v, err := strconv.ParseFloat(left, 64)
			if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
				return stopwatchFloatRange{}, fmt.Errorf("无效的下限：%s", left)
			}
			r.hasMin = true
			r.min = v
		}
		if right != "" {
			v, err := strconv.ParseFloat(right, 64)
			if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
				return stopwatchFloatRange{}, fmt.Errorf("无效的上限：%s", right)
			}
			r.hasMax = true
			r.max = v
		}
		if r.hasMin && r.hasMax && r.min > r.max {
			return stopwatchFloatRange{}, fmt.Errorf("范围下限 %g 大于上限 %g", r.min, r.max)
		}
		return r, nil
	}
	v, err := strconv.ParseFloat(raw, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return stopwatchFloatRange{}, fmt.Errorf("无效的浮点范围值：%s", raw)
	}
	return stopwatchFloatRange{hasMin: true, min: v, hasMax: true, max: v}, nil
}

func (r stopwatchFloatRange) matches(v float64) bool {
	if r.hasMin && v < r.min {
		return false
	}
	if r.hasMax && v > r.max {
		return false
	}
	return true
}

// evaluateExecuteStopwatch 评估 execute if|unless stopwatch <id> <range>。
// 秒表不存在时视为未命中（if 返回 false，unless 返回 true）。
func (s *Server) evaluateExecuteStopwatch(rawID, rawRange string) (bool, error) {
	if s == nil {
		return false, nil
	}
	id, ok := normalizeStopwatchID(rawID)
	if !ok {
		return false, fmt.Errorf("无效的秒表 ID：%s", rawID)
	}
	rng, err := parseStopwatchFloatRange(rawRange)
	if err != nil {
		return false, err
	}
	s.stopwatchMu.Lock()
	started, exists := s.stopwatches[id]
	s.stopwatchMu.Unlock()
	if !exists {
		return false, nil
	}
	elapsed := s.stopwatchNowTime().Sub(started).Seconds()
	if elapsed < 0 {
		elapsed = 0
	}
	return rng.matches(elapsed), nil
}
