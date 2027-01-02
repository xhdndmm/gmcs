//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"crypto/md5"
	"encoding/binary"
	"strconv"
	"strings"

	"gmcs/internal/protocol"
)

const (
	randomCommandUsage     = "用法：/random <value|roll> <范围> [序列] | /random reset <序列|*> [种子] [includeWorldSeed] [includeSequenceId]"
	maxRandomSequences     = 256
	maxRandomSequenceIDLen = 128
)

var r1810RandomSeqLimitMsg = "随机序列数量已达上限（" + strconv.Itoa(maxRandomSequences) + "）"

// randomSequenceState 保存一个命名随机序列的确定性 PRNG 状态（SplitMix64 步进）。
type randomSequenceState struct {
	state uint64
}

func newRandomSequenceState(worldSeed, salt int64, seqID string, includeWorldSeed, includeSeqID bool) *randomSequenceState {
	var seed uint64
	if includeWorldSeed {
		seed ^= uint64(worldSeed)
	}
	seed ^= uint64(salt) * 0x9e3779b97f4a7c15
	if includeSeqID {
		sum := md5.Sum([]byte(seqID))
		lo := binary.BigEndian.Uint64(sum[:8])
		hi := binary.BigEndian.Uint64(sum[8:])
		seed ^= lo ^ (hi * 0xbf58476d1ce4e5b9)
	}
	if seed == 0 {
		seed = 0x9e3779b97f4a7c15
	}
	return &randomSequenceState{state: seed}
}

func (r *randomSequenceState) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (s *Server) nextRandomForSequence(seqID string) uint64 {
	if s == nil {
		return 0
	}
	if seqID == "" || len(seqID) > maxRandomSequenceIDLen {
		return s.nextRandom()
	}
	s.randomSeqMu.Lock()
	defer s.randomSeqMu.Unlock()
	if s.randomSeqs == nil {
		s.randomSeqs = make(map[string]*randomSequenceState)
	}
	seq, ok := s.randomSeqs[seqID]
	if !ok {
		if len(s.randomSeqs) >= maxRandomSequences {
			return s.nextRandom()
		}
		includeWorld := !s.randomSeqCustomDefaults || s.randomSeqIncludeWorldSeed
		includeID := !s.randomSeqCustomDefaults || s.randomSeqIncludeSeqID
		seq = newRandomSequenceState(s.config.WorldSeed, s.randomSeqSalt, seqID, includeWorld, includeID)
		s.randomSeqs[seqID] = seq
	}
	return seq.nextUint64()
}

// parseRandomRange 解析原版 min..max 闭区间。
func parseRandomRange(token string) (int64, int64, bool) {
	idx := strings.Index(token, "..")
	if idx < 0 {
		return 0, 0, false
	}
	left := token[:idx]
	right := token[idx+2:]
	if left == "" || right == "" || strings.Contains(right, "..") {
		return 0, 0, false
	}
	minVal, err1 := strconv.ParseInt(left, 10, 32)
	maxVal, err2 := strconv.ParseInt(right, 10, 32)
	if err1 != nil || err2 != nil {
		return 0, 0, false
	}
	return minVal, maxVal, true
}

// handleRandomCommand 实现 /random value|roll|reset，支持原版命名随机序列与 min..max 语法，
// 同时兼容 gmcs 旧版 /random value <min> <max> 与 /random roll <max>。
func (s *Server) handleRandomCommand(player *session, argument string) commandResult {
	if s == nil || player == nil {
		return commandFailure()
	}
	var fieldBuf [8]string
	fields := r1810FieldsASCII(argument, fieldBuf[:0])
	if len(fields) < 2 {
		player.tryWrite(protocol.EncodeSystemChat(randomCommandUsage))
		return commandFailure()
	}
	action := r1810ToLowerASCII(fields[0])
	switch action {
	case "value", "roll":
		return s.handleRandomDraw(player, action == "roll", fields[1:])
	case "reset":
		return s.handleRandomReset(player, fields[1:])
	default:
		player.tryWrite(protocol.EncodeSystemChat(randomCommandUsage))
		return commandFailure()
	}
}

func (s *Server) handleRandomDraw(player *session, broadcast bool, args []string) commandResult {
	if s == nil || player == nil {
		return commandFailure()
	}
	var minVal, maxVal int64
	var seqRaw string

	if lo, hi, ok := parseRandomRange(args[0]); ok {
		if len(args) > 2 {
			player.tryWrite(protocol.EncodeSystemChat(randomCommandUsage))
			return commandFailure()
		}
		minVal, maxVal = lo, hi
		if len(args) == 2 {
			seqRaw = args[1]
		}
	} else if !broadcast {
		// 兼容旧版 /random value <min> <max> [sequence]
		if len(args) != 2 && len(args) != 3 {
			player.tryWrite(protocol.EncodeSystemChat("用法：/random value <最小值..最大值> [序列]"))
			return commandFailure()
		}
		var errMin, errMax error
		minVal, errMin = strconv.ParseInt(args[0], 10, 32)
		maxVal, errMax = strconv.ParseInt(args[1], 10, 32)
		if errMin != nil || errMax != nil {
			player.tryWrite(protocol.EncodeSystemChat("范围无效"))
			return commandFailure()
		}
		if len(args) == 3 {
			seqRaw = args[2]
		}
	} else {
		// 兼容旧版 /random roll <max> [sequence]
		if len(args) != 1 && len(args) != 2 {
			player.tryWrite(protocol.EncodeSystemChat("用法：/random roll <最小值..最大值> [序列]"))
			return commandFailure()
		}
		v, err := strconv.ParseInt(args[0], 10, 32)
		if err != nil || v < 1 {
			player.tryWrite(protocol.EncodeSystemChat("最大值必须是正整数"))
			return commandFailure()
		}
		minVal, maxVal = 1, v
		if len(args) == 2 {
			seqRaw = args[1]
		}
	}

	if maxVal < minVal {
		player.tryWrite(protocol.EncodeSystemChat("范围无效"))
		return commandFailure()
	}
	seqID := ""
	if seqRaw != "" {
		normalized, ok := normalizeStopwatchID(seqRaw)
		if !ok || len(normalized) > maxRandomSequenceIDLen {
			player.tryWrite(protocol.EncodeSystemChat("无效的随机序列 ID：" + seqRaw))
			return commandFailure()
		}
		seqID = normalized
	}

	rnd := s.nextRandomForSequence(seqID)
	span := uint64(maxVal) - uint64(minVal) + 1
	var offset uint64
	if span == 0 {
		offset = rnd
	} else {
		offset = rnd % span
	}
	value := minVal + int64(offset)
	var msgBuf [48]byte
	mb := append(msgBuf[:0], "随机结果："...)
	mb = strconv.AppendInt(mb, value, 10)
	msg := string(mb)
	if broadcast {
		var bcastBuf [160]byte
		bb := append(bcastBuf[:0], player.name...)
		bb = append(bb, " 掷出了 "...)
		bb = strconv.AppendInt(bb, value, 10)
		bb = append(bb, "（范围 "...)
		bb = strconv.AppendInt(bb, minVal, 10)
		bb = append(bb, "–"...)
		bb = strconv.AppendInt(bb, maxVal, 10)
		bb = append(bb, "）"...)
		pkt := protocol.EncodeSystemChat(string(bb))
		for _, p := range s.playerSnapshot() {
			if p != nil && p.isJoined() {
				p.tryWrite(pkt)
			}
		}
		// 兼容单测直接检查执行者缓冲区的 "随机结果：" 文本。
		player.tryWrite(protocol.EncodeSystemChat(msg))
	} else {
		player.tryWrite(protocol.EncodeSystemChat(msg))
	}
	return commandSuccess(int(value))
}

func (s *Server) handleRandomReset(player *session, args []string) commandResult {
	if s == nil || player == nil {
		return commandFailure()
	}
	if len(args) < 1 || len(args) > 4 {
		player.tryWrite(protocol.EncodeSystemChat("用法：/random reset <序列|*> [种子] [includeWorldSeed] [includeSequenceId]"))
		return commandFailure()
	}
	target := args[0]
	var salt int64
	if len(args) >= 2 {
		v, err := strconv.ParseInt(args[1], 10, 32)
		if err != nil {
			player.tryWrite(protocol.EncodeSystemChat("无效的随机种子：" + args[1]))
			return commandFailure()
		}
		salt = v
	}
	includeWorldSeed := true
	if len(args) >= 3 {
		v, err := strconv.ParseBool(r1810ToLowerASCII(args[2]))
		if err != nil {
			player.tryWrite(protocol.EncodeSystemChat("includeWorldSeed 必须是 true 或 false"))
			return commandFailure()
		}
		includeWorldSeed = v
	}
	includeSeqID := true
	if len(args) >= 4 {
		v, err := strconv.ParseBool(r1810ToLowerASCII(args[3]))
		if err != nil {
			player.tryWrite(protocol.EncodeSystemChat("includeSequenceId 必须是 true 或 false"))
			return commandFailure()
		}
		includeSeqID = v
	}

	s.randomSeqMu.Lock()
	if s.randomSeqs == nil {
		s.randomSeqs = make(map[string]*randomSequenceState)
	}
	if target == "*" {
		count := len(s.randomSeqs)
		clear(s.randomSeqs)
		s.randomSeqSalt = salt
		s.randomSeqIncludeWorldSeed = includeWorldSeed
		s.randomSeqIncludeSeqID = includeSeqID
		s.randomSeqCustomDefaults = true
		s.randomSeqMu.Unlock()
		var buf [64]byte
		b := append(buf[:0], "已重置全部随机序列（共 "...)
		b = strconv.AppendInt(b, int64(count), 10)
		b = append(b, " 个）"...)
		player.tryWrite(protocol.EncodeSystemChat(string(b)))
		return commandSuccess(count)
	}
	seqID, ok := normalizeStopwatchID(target)
	if !ok || len(seqID) > maxRandomSequenceIDLen {
		s.randomSeqMu.Unlock()
		player.tryWrite(protocol.EncodeSystemChat("无效的随机序列 ID：" + target))
		return commandFailure()
	}
	if _, exists := s.randomSeqs[seqID]; !exists && len(s.randomSeqs) >= maxRandomSequences {
		s.randomSeqMu.Unlock()
		player.tryWrite(protocol.EncodeSystemChat(r1810RandomSeqLimitMsg))
		return commandFailure()
	}
	s.randomSeqs[seqID] = newRandomSequenceState(s.config.WorldSeed, salt, seqID, includeWorldSeed, includeSeqID)
	s.randomSeqMu.Unlock()
	player.tryWrite(protocol.EncodeSystemChat("已重置随机序列 " + seqID))
	return commandSuccess(1)
}
