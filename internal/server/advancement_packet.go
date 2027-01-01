//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"encoding/json"
	"math"
	"sort"
	"strings"
	"time"

	"gmcs/internal/protocol"
	"gmcs/internal/registry"
)

// 1.21.11 客户端进度包（Update Advancements，0x80）与进度公告。
//
// 字段顺序按官方 ClientboundUpdateAdvancementsPacket.write：
// reset(bool)、added(List<AdvancementHolder>)、removed(Set<Identifier>)、
// progress(Map<Identifier, AdvancementProgress>)、showAdvancements(bool)。
// AdvancementHolder 只下发 ID 与 Advancement；Advancement 携带可选的
// parent、可选的 display、requirements 与 sends_telemetry_event（criteria
// 与 rewards 不进入网络格式，客户端由 requirements 构造条件名）。
// AdvancementProgress 是“条件名 -> Optional<Instant>”（epoch 毫秒）。
//
// 本实现近似点：
//   - 原版登录时下发一次完整进度树；gmcs 在玩家首次位置更新、grant 或
//     revoke 前惰性发送一次快照；
//   - 完成时间使用本次下发时刻，未像原版一样持久化首次完成时刻；
//   - removed 集合只在数据包重载删除进度时才有意义，本轮仍不下发；
//   - show_toast/hidden 由客户端读取 display 标志播放 toast/隐藏节点，
//     announce_to_chat 不在网络格式中，由服务端广播聊天公告。
const (
	advancementPacketIDUpdateAdvancements = 0x80

	advancementFramePacketTask      int32 = 0
	advancementFramePacketChallenge int32 = 1
	advancementFramePacketGoal      int32 = 2

	advancementDisplayFlagBackground int32 = 1
	advancementDisplayFlagShowToast  int32 = 2
	advancementDisplayFlagHidden     int32 = 4
)

// advancementPacketEntry 是一条要写入 Update Advancements 的进度定义与
// 玩家在该进度上的条件完成状态。advancement 加载后不再修改，progress
// 是调用方释放 stateMu 后的副本。
type advancementPacketEntry struct {
	advancement *advancement
	progress    map[string]bool
}

// cloneAdvancementProgress 复制条件完成状态，供释放 stateMu 后编码数据包。
func cloneAdvancementProgress(progress map[string]bool) map[string]bool {
	if len(progress) == 0 {
		return nil
	}
	out := make(map[string]bool, len(progress))
	for name, done := range progress {
		out[name] = done
	}
	return out
}

// sendAdvancementPacket 尽力下发进度包；没有写通道的轻量会话（纯逻辑
// 测试或尚未连接 writer 的会话）直接跳过。返回是否实际写入。
func sendAdvancementPacket(player *session, packet []byte) bool {
	if player == nil || len(packet) == 0 || (player.writer == nil && player.output == nil) {
		return false
	}
	player.tryWrite(packet)
	return true
}

// ensureAdvancementSnapshot 在玩家首次需要进度数据时下发完整进度树。
// 原版在登录阶段发送该快照；gmcs 在首次位置更新或首次 grant/revoke 前
// 惰性发送，避免在 Login 包之前写入 Play 包。快照只发送一次，标记保存在
// advancementPosition.snapshotSent 中并在位置快照更新时保留。
func (s *Server) ensureAdvancementSnapshot(player *session) bool {
	if s == nil || player == nil || !player.isJoined() || (player.writer == nil && player.output == nil) {
		return false
	}
	player.stateMu.Lock()
	sent := player.advancementPosition.snapshotSent
	player.stateMu.Unlock()
	if sent {
		return true
	}
	packet := s.encodeAdvancementSnapshot(player)
	if !sendAdvancementPacket(player, packet) {
		return false
	}
	player.stateMu.Lock()
	player.advancementPosition.snapshotSent = true
	player.stateMu.Unlock()
	return true
}

// encodeAdvancementSnapshot 编码完整进度树：全部已加载进度作为 added，
// 玩家已完成的条件作为 progress，reset=true 让客户端先清空旧状态。
func (s *Server) encodeAdvancementSnapshot(player *session) []byte {
	if s == nil || player == nil {
		return nil
	}
	entries := s.advancementSnapshotEntries()
	if len(entries) == 0 {
		return nil
	}
	player.stateMu.Lock()
	var progress map[string]map[string]bool
	if len(player.advancementProgress) > 0 {
		progress = make(map[string]map[string]bool, len(player.advancementProgress))
		for id, completed := range player.advancementProgress {
			if len(completed) == 0 {
				continue
			}
			progress[id] = cloneAdvancementProgress(completed)
		}
	}
	player.stateMu.Unlock()
	packetEntries := make([]advancementPacketEntry, 0, len(entries))
	for _, adv := range entries {
		packetEntries = append(packetEntries, advancementPacketEntry{
			advancement: adv,
			progress:    progress[adv.ID],
		})
	}
	return encodeAdvancementUpdatePacket(true, packetEntries, nil, true, time.Now().UnixMilli())
}

// advancementSnapshotEntries 返回按 ID 排序的全部已加载进度；加载失败
// 或没有进度时返回 nil。
func (s *Server) advancementSnapshotEntries() []*advancement {
	if s == nil {
		return nil
	}
	if err := s.ensureAdvancementsLoaded(); err != nil {
		return nil
	}
	registryState := &s.advancements
	registryState.mu.Lock()
	if len(registryState.entries) == 0 {
		registryState.mu.Unlock()
		return nil
	}
	entries := make([]*advancement, 0, len(registryState.entries))
	for _, adv := range registryState.entries {
		entries = append(entries, adv)
	}
	registryState.mu.Unlock()
	sort.Slice(entries, func(i, j int) bool { return entries[i].ID < entries[j].ID })
	return entries
}

// sendAdvancementProgressUpdate 下发单个进度的全部条件状态增量。调用方
// 必须已通过 ensureAdvancementSnapshot 发送过完整进度树（grant/revoke
// 入口负责），否则客户端可能不认识该进度。
func (s *Server) sendAdvancementProgressUpdate(player *session, adv *advancement, progress map[string]bool) {
	if s == nil || player == nil || adv == nil || !player.isJoined() {
		return
	}
	packet := encodeAdvancementUpdatePacket(false,
		[]advancementPacketEntry{{advancement: adv, progress: progress}},
		nil, true, time.Now().UnixMilli())
	sendAdvancementPacket(player, packet)
}

// encodeAdvancementUpdatePacket 编码 Update Advancements。removed 目前
// 传 nil（revoke 只清空条件，不删除客户端进度定义）。added 中每个进度
// 都会写入一份完整条件状态；未完成条件不写 Instant。
func encodeAdvancementUpdatePacket(reset bool, entries []advancementPacketEntry, removed []string, showAdvancements bool, nowMillis int64) []byte {
	valid := make([]advancementPacketEntry, 0, len(entries))
	for _, entry := range entries {
		if entry.advancement != nil {
			valid = append(valid, entry)
		}
	}
	packet := protocol.AppendVarInt(nil, advancementPacketIDUpdateAdvancements)
	packet = protocol.AppendBool(packet, reset)
	packet = protocol.AppendVarInt(packet, int32(len(valid)))
	for _, entry := range valid {
		packet = appendAdvancementHolder(packet, entry.advancement)
	}
	packet = protocol.AppendVarInt(packet, int32(len(removed)))
	for _, id := range removed {
		packet = protocol.AppendString(packet, id)
	}
	packet = protocol.AppendVarInt(packet, int32(len(valid)))
	for _, entry := range valid {
		packet = appendAdvancementProgress(packet, entry.advancement, entry.progress, nowMillis)
	}
	return protocol.AppendBool(packet, showAdvancements)
}

// appendAdvancementHolder 追加 AdvancementHolder（ID + Advancement）。
// Advancement 的 criteria/rewards 不进入网络格式，客户端由 requirements
// 推导条件名集合。
func appendAdvancementHolder(dst []byte, adv *advancement) []byte {
	if adv == nil {
		return dst
	}
	dst = protocol.AppendString(dst, adv.ID)
	dst = protocol.AppendBool(dst, adv.Parent != "")
	if adv.Parent != "" {
		dst = protocol.AppendString(dst, adv.Parent)
	}
	dst = protocol.AppendBool(dst, adv.Display != nil)
	if adv.Display != nil {
		dst = appendAdvancementDisplay(dst, adv.Display)
	}
	if len(adv.Requirements.Groups) > 0 {
		dst = protocol.AppendVarInt(dst, int32(len(adv.Requirements.Groups)))
		for _, group := range adv.Requirements.Groups {
			dst = protocol.AppendVarInt(dst, int32(len(group)))
			for _, name := range group {
				dst = protocol.AppendString(dst, name)
			}
		}
	} else {
		dst = protocol.AppendVarInt(dst, int32(len(adv.Requirements.All)))
		for _, name := range adv.Requirements.All {
			dst = protocol.AppendVarInt(dst, 1)
			dst = protocol.AppendString(dst, name)
		}
	}
	// sends_telemetry_event：gmcs 没有遥测端点，原版数据包缺省为 false。
	return protocol.AppendBool(dst, false)
}

func finiteFloat32OrZero(v float32) float32 {
	if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
		return 0
	}
	return v
}

// appendAdvancementDisplay 追加 DisplayInfo：标题/描述组件、图标 ItemStack、
// 类型、标志位、可选背景与布局坐标。图标是普通 ItemStack，不携带组件补丁。
func appendAdvancementDisplay(dst []byte, display *advancementDisplay) []byte {
	dst = append(dst, advancementComponentNBT(display.Title)...)
	dst = append(dst, advancementComponentNBT(display.Description)...)
	iconCount := display.Icon.Count
	if iconCount <= 0 {
		iconCount = 1
	}
	dst = protocol.AppendVarInt(dst, iconCount)
	dst = protocol.AppendVarInt(dst, advancementIconItemID(display.Icon.Item))
	dst = protocol.AppendVarInt(dst, 0) // 新增数据组件数
	dst = protocol.AppendVarInt(dst, 0) // 移除数据组件数
	dst = protocol.AppendVarInt(dst, advancementFramePacketID(display.Frame))
	flags := int32(0)
	if display.Background != "" {
		flags |= advancementDisplayFlagBackground
	}
	if display.ShowToast {
		flags |= advancementDisplayFlagShowToast
	}
	if display.Hidden {
		flags |= advancementDisplayFlagHidden
	}
	dst = protocol.AppendVarInt(dst, flags)
	if display.Background != "" {
		dst = protocol.AppendString(dst, display.Background)
	}
	dst = protocol.AppendFloat32(dst, finiteFloat32OrZero(display.X))
	return protocol.AppendFloat32(dst, finiteFloat32OrZero(display.Y))
}

// appendAdvancementProgress 追加 AdvancementProgress：条件名按字典序，
// 已完成的 Optional<Instant> 写入本次下发时刻。
func appendAdvancementProgress(dst []byte, adv *advancement, progress map[string]bool, nowMillis int64) []byte {
	if adv == nil {
		return dst
	}
	dst = protocol.AppendString(dst, adv.ID)
	count := len(adv.Criteria)
	dst = protocol.AppendVarInt(dst, int32(count))
	if count == 0 {
		return dst
	}
	if count == 1 {
		for name := range adv.Criteria {
			dst = protocol.AppendString(dst, name)
			obtained := progress[name]
			dst = protocol.AppendBool(dst, obtained)
			if obtained {
				dst = protocol.AppendInt64(dst, nowMillis)
			}
		}
		return dst
	}
	names := sortedAdvancementCriteria(adv)
	for _, name := range names {
		dst = protocol.AppendString(dst, name)
		obtained := progress[name]
		dst = protocol.AppendBool(dst, obtained)
		if obtained {
			dst = protocol.AppendInt64(dst, nowMillis)
		}
	}
	return dst
}

// sortedAdvancementCriteria 返回按名称排序的条件名，保证编码确定。
func sortedAdvancementCriteria(adv *advancement) []string {
	names := make([]string, 0, len(adv.Criteria))
	for name := range adv.Criteria {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// advancementRequirementGroups 把解析后的完成条件转成网络格式：Groups
// 直接使用；扁平的 All 展开为每个条件一组（组内 AND、组间 OR，等价于
// 全部必需）。
func advancementRequirementGroups(adv *advancement) [][]string {
	if len(adv.Requirements.Groups) > 0 {
		return adv.Requirements.Groups
	}
	groups := make([][]string, 0, len(adv.Requirements.All))
	for _, name := range adv.Requirements.All {
		groups = append(groups, []string{name})
	}
	return groups
}

// advancementFramePacketID 把 JSON frame 映射为 1.21.11 AdvancementType
// 枚举序号：task=0、challenge=1、goal=2。
func advancementFramePacketID(frame string) int32 {
	switch frame {
	case advancementFrameChallenge:
		return advancementFramePacketChallenge
	case advancementFrameGoal:
		return advancementFramePacketGoal
	default:
		return advancementFramePacketTask
	}
}

// appendAdvancementComponentNBT 把进度 JSON 文本组件直接追加编码为网络 NBT，
// 避免失败路径的临时切片分配与成功路径的额外拷贝。
func appendAdvancementComponentNBT(dst []byte, raw json.RawMessage) []byte {
	component, err := encodeTellrawComponent(string(raw))
	if err != nil {
		return protocol.AppendNBTString(dst, "")
	}
	return append(dst, component...)
}

// advancementComponentNBT 把进度 JSON 文本组件编码为网络 NBT。无法编码
// 的形状退化为空文本，保证进度包仍可解析（原版进度数据只使用常见形状）。
func advancementComponentNBT(raw json.RawMessage) []byte {
	return appendAdvancementComponentNBT(nil, raw)
}

// advancementIconItemID 查询图标物品的注册表 ID；未知物品使用 0（air），
// 客户端仍能解析该 ItemStack。
func advancementIconItemID(name string) int32 {
	id, err := registry.ItemID(name)
	if err != nil {
		return 0
	}
	return id
}

// announceAdvancement 按 display.announce_to_chat 广播进度公告。原版由
// 服务端发送 chat.type.advancement.<frame> 翻译组件（不进入 Update
// Advancements 包）；hidden 只影响进度树显示，不抑制公告。没有 display
// 的进度不公告。
func (s *Server) announceAdvancement(player *session, adv *advancement) {
	if s == nil || player == nil || adv == nil || adv.Display == nil || !adv.Display.AnnounceToChat {
		return
	}
	component, ok := advancementAnnouncementComponent(player, adv)
	if !ok {
		return
	}
	s.broadcastPacket(protocol.EncodeSystemChatComponent(component, false))
}

// advancementAnnouncementComponent 构造
// {"translate":"chat.type.advancement.<frame>","with":[玩家名, 标题]}。
// 标题 JSON 无法解析时退化为进度 ID，避免丢失公告；玩家名使用会话名，
// 不包含原版队伍/显示名格式。
func advancementAnnouncementComponent(player *session, adv *advancement) ([]byte, bool) {
	if player == nil || adv == nil || adv.Display == nil {
		return nil, false
	}
	name := strings.TrimSpace(player.name)
	if name == "" {
		return nil, false
	}
	var title any
	if err := json.Unmarshal(adv.Display.Title, &title); err != nil || title == nil {
		title = map[string]any{"text": adv.ID}
	}
	var translateKey string
	switch adv.Display.Frame {
	case advancementFrameTask:
		translateKey = "chat.type.advancement.task"
	case advancementFrameChallenge:
		translateKey = "chat.type.advancement.challenge"
	case advancementFrameGoal:
		translateKey = "chat.type.advancement.goal"
	default:
		translateKey = "chat.type.advancement." + adv.Display.Frame
	}
	component, err := appendTellrawCompound(nil, map[string]any{
		"translate": translateKey,
		"with": []any{
			map[string]any{"text": name},
			title,
		},
	})
	if err != nil {
		return nil, false
	}
	return component, true
}
