//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"crypto/rand"
	"encoding/binary"
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"gmcs/internal/protocol"
)

// customBossBar 是 /bossbar 创建的服务端 Boss 条。字段由 Server.customBossMu
// 保护；players 为 nil 表示没有玩家可见。titleNBT/players 在更新时整体替换，
// 因此快照可以在锁外安全读取旧值。
const (
	maxBossBarTitleBytes = 4096
	r1710MaxCustomBars   = 256
	r1710MaxBossBarIDLen = 128
)

var (
	r1710BossBarIDLenMsg    = "Boss 条 ID 长度不能超过 " + strconv.Itoa(r1710MaxBossBarIDLen) + " 字节"
	r1710BossBarCompLongMsg = "Boss 条名称组件过长（最多 " + strconv.Itoa(maxBossBarTitleBytes) + " 字节）"
	r1710BossBarNameLongMsg = "Boss 条名称过长（最多 " + strconv.Itoa(maxBossBarTitleBytes) + " 字节）"
	r1710BossBarMaxCountMsg = "自定义 Boss 条数量已达上限（" + strconv.Itoa(r1710MaxCustomBars) + "）"
)

type customBossBar struct {
	id       string
	protoID  int32
	uuid     [16]byte
	titleNBT []byte
	title    string
	value    int32
	max      int32
	color    int32
	overlay  int32
	visible  bool
	// players 是 UUID -> 玩家名，与官方 CustomBossEvent 的 UUID 集合一致；
	// 断线时只停止当前显示，UUID 保留，重连后若仍在集合中会恢复显示。
	players map[[16]byte]string
}

var bossBarFallbackSeq atomic.Uint64

// newBossBarUUID 生成 Boss 条的 UUID；crypto/rand 失败时使用时间与序号回退，
// 不把错误暴露为命令失败（UUID 只要求会话内唯一）。
func newBossBarUUID() [16]byte {
	var uuid [16]byte
	if _, err := rand.Read(uuid[:]); err != nil {
		n := bossBarFallbackSeq.Add(1)
		binary.BigEndian.PutUint64(uuid[:8], uint64(time.Now().UnixNano()))
		binary.BigEndian.PutUint64(uuid[8:], n)
	}
	uuid[6] = uuid[6]&0x0f | 0x40
	uuid[8] = uuid[8]&0x3f | 0x80
	return uuid
}

func normalizeBossBarID(id string) string {
	id = toLowerIfNeeded(r1710TrimSpaceASCII(id))
	if id == "" {
		return ""
	}
	if strings.IndexByte(id, ':') < 0 {
		id = "minecraft:" + id
	}
	return id
}

// customBossBarSnapshot 把可见自定义条转换为统一 bossBarView 快照。
func (s *Server) customBossBarSnapshot() []bossBarView {
	s.customBossMu.Lock()
	defer s.customBossMu.Unlock()
	if len(s.customBossBars) == 0 {
		return nil
	}
	bars := make([]bossBarView, 0, len(s.customBossBars))
	for _, bar := range s.customBossBars {
		if !bar.visible {
			continue
		}
		health := float32(0)
		if bar.max > 0 {
			health = float32(bar.value) / float32(bar.max)
			if health < 0 {
				health = 0
			} else if health > 1 {
				health = 1
			}
		}
		bars = append(bars, bossBarView{
			id: bar.protoID, uuid: bar.uuid, health: health,
			titleNBT: bar.titleNBT, title: bar.title, players: bar.players, allDims: true,
			color: bar.color, overlay: bar.overlay,
		})
	}
	return bars
}

func (s *Server) syncCustomBossBars() {
	s.syncBossBars(s.playerSnapshot())
}

// handleBossBarCommand 实现 /bossbar add|remove|list|get|set。
func (s *Server) handleBossBarCommand(player *session, source commandSource, argument string) {
	spans, err := splitCommandTokensWithOffsets(argument)
	if err != nil || len(spans) == 0 {
		player.tryWrite(protocol.EncodeSystemChat("用法：/bossbar add|remove|list|get|set ..."))
		return
	}
	action := toLowerIfNeeded(spans[0].text)
	switch action {
	case "add":
		s.bossBarAdd(player, argument, spans)
	case "remove":
		s.bossBarRemove(player, spans)
	case "list":
		s.bossBarList(player)
	case "get":
		s.bossBarGet(player, argument, spans)
	case "set":
		s.bossBarSet(player, source, argument, spans)
	default:
		player.tryWrite(protocol.EncodeSystemChat("未知 bossbar 操作：" + action))
	}
}

func (s *Server) bossBarAdd(player *session, argument string, spans []commandTokenSpan) {
	if len(spans) < 3 {
		player.tryWrite(protocol.EncodeSystemChat("用法：/bossbar add <id> <名称组件>"))
		return
	}
	id := normalizeBossBarID(spans[1].text)
	if id == "" {
		player.tryWrite(protocol.EncodeSystemChat("Boss 条 id 不能为空"))
		return
	}
	if len(id) > r1710MaxBossBarIDLen {
		player.tryWrite(protocol.EncodeSystemChat(r1710BossBarIDLenMsg))
		return
	}
	nameJSON := bossBarComponentArgument(argument, spans, 1)
	if len(nameJSON) > maxBossBarTitleBytes {
		player.tryWrite(protocol.EncodeSystemChat(r1710BossBarCompLongMsg))
		return
	}
	titleNBT, err := encodeBossBarTitle(nameJSON)
	if err != nil {
		player.tryWrite(protocol.EncodeSystemChat("名称组件无效：" + err.Error()))
		return
	}
	if len(titleNBT) > maxBossBarTitleBytes {
		player.tryWrite(protocol.EncodeSystemChat(r1710BossBarNameLongMsg))
		return
	}
	s.customBossMu.Lock()
	if _, exists := s.customBossBars[id]; exists {
		s.customBossMu.Unlock()
		player.tryWrite(protocol.EncodeSystemChat("Boss 条已存在：" + id))
		return
	}
	if len(s.customBossBars) >= r1710MaxCustomBars {
		s.customBossMu.Unlock()
		player.tryWrite(protocol.EncodeSystemChat(r1710BossBarMaxCountMsg))
		return
	}
	if s.customBossBars == nil {
		s.customBossBars = make(map[string]*customBossBar)
	}
	bar := &customBossBar{
		id: id, protoID: s.customBossSeq.Add(-1), uuid: newBossBarUUID(),
		titleNBT: titleNBT, title: string(titleNBT), value: 0, max: 100,
		color: protocol.BossBarColorWhite, overlay: protocol.BossBarOverlayProgress,
		visible: true, players: make(map[[16]byte]string),
	}
	s.customBossBars[id] = bar
	s.customBossMu.Unlock()
	s.syncCustomBossBars()
	player.tryWrite(protocol.EncodeSystemChat("已创建 Boss 条 " + id))
}

func (s *Server) bossBarRemove(player *session, spans []commandTokenSpan) {
	if len(spans) < 2 {
		player.tryWrite(protocol.EncodeSystemChat("用法：/bossbar remove <id>"))
		return
	}
	id := normalizeBossBarID(spans[1].text)
	s.customBossMu.Lock()
	_, ok := s.customBossBars[id]
	if ok {
		delete(s.customBossBars, id)
	}
	s.customBossMu.Unlock()
	if !ok {
		player.tryWrite(protocol.EncodeSystemChat("Boss 条不存在：" + id))
		return
	}
	s.syncCustomBossBars()
	player.tryWrite(protocol.EncodeSystemChat("已移除 Boss 条 " + id))
}

func (s *Server) bossBarList(player *session) {
	s.customBossMu.Lock()
	ids := make([]string, 0, len(s.customBossBars))
	for id := range s.customBossBars {
		ids = append(ids, id)
	}
	s.customBossMu.Unlock()
	if len(ids) == 0 {
		player.tryWrite(protocol.EncodeSystemChat("当前没有 Boss 条"))
		return
	}
	slices.Sort(ids)
	player.tryWrite(protocol.EncodeSystemChat("Boss 条：" + strings.Join(ids, ", ")))
}

func (s *Server) bossBarGet(player *session, argument string, spans []commandTokenSpan) {
	if len(spans) < 3 {
		player.tryWrite(protocol.EncodeSystemChat("用法：/bossbar get <id> <value|max|players|visible>"))
		return
	}
	id := normalizeBossBarID(spans[1].text)
	field := toLowerIfNeeded(spans[2].text)
	s.customBossMu.Lock()
	bar, ok := s.customBossBars[id]
	if !ok {
		s.customBossMu.Unlock()
		player.tryWrite(protocol.EncodeSystemChat("Boss 条不存在：" + id))
		return
	}
	value, maximum, visible := bar.value, bar.max, bar.visible
	var players []string
	if field == "players" && len(bar.players) > 0 {
		players = make([]string, 0, len(bar.players))
		for _, name := range bar.players {
			players = append(players, name)
		}
	}
	s.customBossMu.Unlock()
	var buf [192]byte
	switch field {
	case "value":
		b := append(buf[:0], "Boss 条 "...)
		b = append(b, id...)
		b = append(b, " 的值为 "...)
		b = strconv.AppendInt(b, int64(value), 10)
		player.tryWrite(protocol.EncodeSystemChat(string(b)))
	case "max":
		b := append(buf[:0], "Boss 条 "...)
		b = append(b, id...)
		b = append(b, " 的最大值为 "...)
		b = strconv.AppendInt(b, int64(maximum), 10)
		player.tryWrite(protocol.EncodeSystemChat(string(b)))
	case "players":
		if len(players) == 0 {
			player.tryWrite(protocol.EncodeSystemChat("Boss 条 " + id + " 没有玩家"))
		} else {
			slices.Sort(players)
			player.tryWrite(protocol.EncodeSystemChat("Boss 条 " + id + " 的玩家：" + strings.Join(players, ", ")))
		}
	case "visible":
		b := append(buf[:0], "Boss 条 "...)
		b = append(b, id...)
		b = append(b, " 可见性："...)
		b = strconv.AppendBool(b, visible)
		player.tryWrite(protocol.EncodeSystemChat(string(b)))
	default:
		player.tryWrite(protocol.EncodeSystemChat("未知查询字段：" + field))
	}
}

func (s *Server) bossBarSet(player *session, source commandSource, argument string, spans []commandTokenSpan) {
	if len(spans) < 4 {
		player.tryWrite(protocol.EncodeSystemChat("用法：/bossbar set <id> name|color|style|value|max|visible|players ..."))
		return
	}
	id := normalizeBossBarID(spans[1].text)
	field := toLowerIfNeeded(spans[2].text)
	value := r1710TrimSpaceASCII(argument[spans[3].start:])
	switch field {
	case "name":
		// 名称组件可能包含空格；从 name 字面量之后取原始子串。
		value = bossBarComponentArgument(argument, spans, 2)
	case "players":
		value = r1710TrimSpaceASCII(argument[spans[2].end:])
	}
	if value == "" {
		player.tryWrite(protocol.EncodeSystemChat("缺少 " + field + " 的值"))
		return
	}

	s.customBossMu.Lock()
	bar, ok := s.customBossBars[id]
	if !ok {
		s.customBossMu.Unlock()
		player.tryWrite(protocol.EncodeSystemChat("Boss 条不存在：" + id))
		return
	}
	var message string
	switch field {
	case "name":
		if len(value) > maxBossBarTitleBytes {
			s.customBossMu.Unlock()
			player.tryWrite(protocol.EncodeSystemChat(r1710BossBarCompLongMsg))
			return
		}
		titleNBT, err := encodeBossBarTitle(value)
		if err != nil {
			s.customBossMu.Unlock()
			player.tryWrite(protocol.EncodeSystemChat("名称组件无效：" + err.Error()))
			return
		}
		if len(titleNBT) > maxBossBarTitleBytes {
			s.customBossMu.Unlock()
			player.tryWrite(protocol.EncodeSystemChat(r1710BossBarNameLongMsg))
			return
		}
		bar.titleNBT = titleNBT
		bar.title = string(titleNBT)
		message = "已更新名称"
	case "color":
		color, ok := parseBossBarColor(value)
		if !ok {
			s.customBossMu.Unlock()
			player.tryWrite(protocol.EncodeSystemChat("颜色无效：" + value))
			return
		}
		bar.color = color
		message = "已更新颜色"
	case "style":
		overlay, ok := parseBossBarOverlay(value)
		if !ok {
			s.customBossMu.Unlock()
			player.tryWrite(protocol.EncodeSystemChat("样式无效：" + value))
			return
		}
		bar.overlay = overlay
		message = "已更新样式"
	case "value":
		number, err := strconv.ParseInt(value, 10, 32)
		if err != nil || number < 0 {
			s.customBossMu.Unlock()
			player.tryWrite(protocol.EncodeSystemChat("value 必须是非负整数"))
			return
		}
		bar.value = int32(number)
		var buf [48]byte
		message = string(strconv.AppendInt(append(buf[:0], "已更新值为 "...), number, 10))
	case "max":
		number, err := strconv.ParseInt(value, 10, 32)
		if err != nil || number < 1 {
			s.customBossMu.Unlock()
			player.tryWrite(protocol.EncodeSystemChat("max 必须是正整数"))
			return
		}
		bar.max = int32(number)
		var buf [48]byte
		message = string(strconv.AppendInt(append(buf[:0], "已更新最大值为 "...), number, 10))
	case "visible":
		visible, ok := parseBool(value)
		if !ok {
			s.customBossMu.Unlock()
			player.tryWrite(protocol.EncodeSystemChat("visible 必须是 true/false"))
			return
		}
		bar.visible = visible
		if visible {
			message = "已设置可见性：true"
		} else {
			message = "已设置可见性：false"
		}
	case "players":
		// 目标解析需要读在线玩家，放在锁外会破坏 bar 状态一致性；
		// 先解析再重新加锁更清晰。这里只解析选择器语法。
		s.customBossMu.Unlock()
		targets, err := s.resolveCommandTargetsFrom(player, source, value)
		if err != nil {
			player.tryWrite(protocol.EncodeSystemChat("目标无效：" + err.Error()))
			return
		}
		if len(targets) == 0 {
			player.tryWrite(protocol.EncodeSystemChat("没有匹配的玩家"))
			return
		}
		players := make(map[[16]byte]string, len(targets))
		for _, target := range targets {
			players[target.uuid] = target.name
		}
		s.customBossMu.Lock()
		bar, ok = s.customBossBars[id]
		if !ok {
			s.customBossMu.Unlock()
			player.tryWrite(protocol.EncodeSystemChat("Boss 条不存在：" + id))
			return
		}
		bar.players = players
		s.customBossMu.Unlock()
		s.syncCustomBossBars()
		player.tryWrite(protocol.EncodeSystemChat("已更新玩家列表"))
		return
	default:
		s.customBossMu.Unlock()
		player.tryWrite(protocol.EncodeSystemChat("未知设置字段：" + field))
		return
	}
	s.customBossMu.Unlock()
	s.syncCustomBossBars()
	player.tryWrite(protocol.EncodeSystemChat("Boss 条 " + id + "：" + message))
}

// bossBarComponentArgument 取第 index 个 token 之后的原始组件子串，
// 处理 JSON 内部引号被通用词法去掉的情况。
func bossBarComponentArgument(argument string, spans []commandTokenSpan, index int) string {
	if index >= len(spans) {
		return ""
	}
	raw := r1710TrimSpaceASCII(argument[spans[index].end:])
	if raw == "" {
		return ""
	}
	if raw[0] == '\'' && index+1 < len(spans) {
		return spans[index+1].text
	}
	if raw[0] == '"' && index+1 < len(spans) && !json.Valid([]byte(raw)) {
		return spans[index+1].text
	}
	return raw
}

// encodeBossBarTitle 兼容原版 ComponentArgument 的宽松行为：先按 JSON
// 组件解析，失败时把裸文本当作 text 组件（例如 /bossbar add foo Hello）。
func encodeBossBarTitle(raw string) ([]byte, error) {
	title, err := encodeTellrawComponent(raw)
	if err == nil {
		return title, nil
	}
	raw = r1710TrimSpaceASCII(raw)
	if raw == "" || raw[0] == '{' || raw[0] == '[' {
		return nil, err
	}
	quoted, marshalErr := json.Marshal(raw)
	if marshalErr != nil {
		return nil, err
	}
	var buf strings.Builder
	buf.Grow(len(`{"text":`) + len(quoted) + 1)
	buf.WriteString(`{"text":`)
	buf.Write(quoted)
	buf.WriteByte('}')
	return encodeTellrawComponent(buf.String())
}

func parseBool(value string) (bool, bool) {
	switch toLowerIfNeeded(value) {
	case "true":
		return true, true
	case "false":
		return false, true
	default:
		return false, false
	}
}

func parseBossBarColor(value string) (int32, bool) {
	switch toLowerIfNeeded(value) {
	case "pink":
		return protocol.BossBarColorPink, true
	case "blue":
		return protocol.BossBarColorBlue, true
	case "red":
		return protocol.BossBarColorRed, true
	case "green":
		return protocol.BossBarColorGreen, true
	case "yellow":
		return protocol.BossBarColorYellow, true
	case "purple":
		return protocol.BossBarColorPurple, true
	case "white":
		return protocol.BossBarColorWhite, true
	default:
		return 0, false
	}
}

func parseBossBarOverlay(value string) (int32, bool) {
	switch toLowerIfNeeded(value) {
	case "progress":
		return protocol.BossBarOverlayProgress, true
	case "notched_6":
		return protocol.BossBarOverlayNotched6, true
	case "notched_10":
		return protocol.BossBarOverlayNotched10, true
	case "notched_12":
		return protocol.BossBarOverlayNotched12, true
	case "notched_20":
		return protocol.BossBarOverlayNotched20, true
	default:
		return 0, false
	}
}
