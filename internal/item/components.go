//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package item

import (
	"encoding/binary"
	"fmt"
	"math"
	"slices"
	"strings"
	"unicode/utf8"

	"gmcs/internal/protocol"
	"gmcs/internal/registry"
)

// 常用数据组件的语义访问器。
//
// 这些组件不设专用 Stack 字段，而是以原始网络负载保存在 Stack.Components 中；
// 本文件按 1.21.11 的 StreamCodec 定义解析/重建需要修改的字段（旗帜图案、
// 书与笔/成书内容、地图、染色、烟花、可疑炖菜、容器内容、收纳袋内容）。解析失败一律
// 返回 ok=false，调用方不得把损坏组件当成空组件覆盖。

// 数据组件类型 ID（reports/registries.json，1.21.11）。
const (
	ComponentDyedColor            = 42
	ComponentMapID                = 44
	ComponentMapPostProcessing    = 46
	ComponentSuspiciousStewEffect = 51
	// ComponentWritableBookContent 是书与笔的页列表
	// （minecraft:writable_book_content：Filterable<String> 列表）。
	ComponentWritableBookContent = 52
	ComponentWrittenBookContent  = 53
	ComponentFireworkExplosion   = 66
	ComponentFireworks           = 67
	ComponentBannerPatterns      = 70
	ComponentBaseColor           = 71
	// ComponentContainer 是容器类物品（潜影盒）的嵌套物品列表。
	ComponentContainer = 73
	// ComponentLodestoneTracker 是指南针的目标（minecraft:lodestone_tracker：
	// 可选 GlobalPos + tracked），回溯指南针靠它指向死亡点。
	ComponentLodestoneTracker = 65
	// ComponentBundleContents 是收纳袋的嵌套物品列表（原版 BundleContents）。
	// 收纳袋不使用 ComponentContainer：两者负载结构相同，但是不同的组件。
	ComponentBundleContents = 48
	// ComponentChargedProjectiles 是已装填弩的弹射物列表
	// （minecraft:charged_projectiles，1.21.11 data_component_type ID 47）。
	// 负载为 PrefixedArray<Slot>，与 container 相同但不使用槽位语义。
	ComponentChargedProjectiles = 47
	// ComponentOminousBottleAmplifier 是不祥之瓶饮用后不祥之兆的等级
	// （minecraft:ominous_bottle_amplifier，VarInt 0–4）。
	ComponentOminousBottleAmplifier = 61
	// ComponentInstrument 是山羊角的乐器组件（Holder<Instrument>）。
	ComponentInstrument = 59
	// ComponentPotDecorations 是装饰罐四个面的图案物品列表。
	ComponentPotDecorations = 72
	// ComponentCustomModelData 是自定义模型数据（四组列表）。
	ComponentCustomModelData = 17
)

// BannerLayer 是一层旗帜图案（图案注册名 + 染料颜色 ID 0–15）。
type BannerLayer struct {
	Pattern string
	Color   int32
}

// maxBannerPatternLayers 是 banner_patterns 组件的层数上限。
//
// 近似：原版 BannerPatternLayers 的 codec 不限制层数，合法路径最多也只能
// 通过织布机得到 6 层；服务端需要一个固定上限来拒绝恶意/损坏负载造成的
// 超大切片分配（协议层只按 65536 限制长度，这里要求更严）。
const maxBannerPatternLayers = 64

// bannerLayerColorMax 是 DyeColor 的最大 ID（16 种颜色，0–15）。
const bannerLayerColorMax = 15

// scanBannerLayers 校验 banner_patterns 负载并返回层数；visit 非空时按顺序
// 回调节省一次解析。BannerLayerCount 与 BannerLayers 共用这一套校验，保证
// 两个访问器对同一负载给出相同结论（层数上限、Holder 与颜色范围、尾部多余
// 字节）。负载格式对照 1.21.11：VarInt 层数 + 每层（Holder<BannerPattern>
// 的 inline 形式 = 注册表 ID + 1，DyeColor 的 VarInt ID）。
func scanBannerLayers(payload []byte, visit func(pattern string, color int32)) (int32, bool) {
	count, offset, err := readVarInt(payload, 0)
	if err != nil || count < 0 || count > maxBannerPatternLayers {
		return 0, false
	}
	names := registry.SyncEntryNames("minecraft:banner_pattern")
	for i := int32(0); i < count; i++ {
		holder, next, err := readVarInt(payload, offset)
		if err != nil || holder <= 0 || int(holder-1) >= len(names) {
			return 0, false
		}
		color, next, err := readVarInt(payload, next)
		if err != nil || color < 0 || color > bannerLayerColorMax {
			return 0, false
		}
		offset = next
		if visit != nil {
			visit(names[holder-1], color)
		}
	}
	if offset != len(payload) {
		return 0, false
	}
	return count, true
}

// BannerLayerCount 返回旗帜图案层数；组件缺失时为 0，损坏时 ok=false。
func (s Stack) BannerLayerCount() (count int32, ok bool) {
	payload, present := s.Component(ComponentBannerPatterns)
	if !present {
		return 0, true
	}
	return scanBannerLayers(payload, nil)
}

func r2101VarIntLen(value int32) int {
	switch encoded := uint32(value); {
	case encoded < 1<<7:
		return 1
	case encoded < 1<<14:
		return 2
	case encoded < 1<<21:
		return 3
	case encoded < 1<<28:
		return 4
	default:
		return 5
	}
}

// BannerLayers 解析旗帜图案组件；组件缺失时返回空切片与 ok=true。
func (s Stack) BannerLayers() ([]BannerLayer, bool) {
	payload, present := s.Component(ComponentBannerPatterns)
	if !present {
		return nil, true
	}
	count, offset, err := readVarInt(payload, 0)
	if err != nil || count < 0 || count > maxBannerPatternLayers {
		return nil, false
	}
	if count == 0 {
		if offset != len(payload) {
			return nil, false
		}
		return []BannerLayer{}, true
	}
	names := registry.SyncEntryNames("minecraft:banner_pattern")
	layers := make([]BannerLayer, count)
	for i := int32(0); i < count; i++ {
		holder, next, err := readVarInt(payload, offset)
		if err != nil || holder <= 0 || int(holder-1) >= len(names) {
			return nil, false
		}
		color, next, err := readVarInt(payload, next)
		if err != nil || color < 0 || color > bannerLayerColorMax {
			return nil, false
		}
		offset = next
		layers[i] = BannerLayer{Pattern: names[holder-1], Color: color}
	}
	if offset != len(payload) {
		return nil, false
	}
	return layers, true
}

// WithBannerLayers 返回带有指定旗帜图案的副本（空切片移除组件）。
//
// 写回前先完整校验：图案名必须存在于 banner_pattern 同步注册表、颜色必须在
// 0–15、层数不超过 maxBannerPatternLayers。任一层非法时返回原堆栈不变——
// 绝不写出“层数大于实际条目数”的截断负载：那样的组件无法再被解析，物品在
// 保存/转发后会永久损坏。原版 banner_patterns 由注册表条目构造，不存在非法
// 层，因此本校验不改变原版可观察行为（防御性校验）。
func (s Stack) WithBannerLayers(layers []BannerLayer) Stack {
	if len(layers) == 0 {
		return s.WithoutComponent(ComponentBannerPatterns)
	}
	if len(layers) > maxBannerPatternLayers {
		return s
	}
	var idsBuf [maxBannerPatternLayers]int32
	ids := idsBuf[:len(layers)]
	size := r2101VarIntLen(int32(len(layers)))
	for i, layer := range layers {
		id, ok := registry.SyncEntryID("minecraft:banner_pattern", layer.Pattern)
		if !ok || layer.Color < 0 || layer.Color > bannerLayerColorMax {
			return s
		}
		ids[i] = id
		size += r2101VarIntLen(id+1) + r2101VarIntLen(layer.Color)
	}
	dst := make([]byte, 0, size)
	dst = protocol.AppendVarInt(dst, int32(len(layers)))
	for i, layer := range layers {
		dst = protocol.AppendVarInt(dst, ids[i]+1) // inline Holder：注册表 ID + 1
		dst = protocol.AppendVarInt(dst, layer.Color)
	}
	return s.withOwnedComponent(ComponentBannerPatterns, dst)
}

// withOwnedComponent 把调用方新分配的 payload 直接写入组件列表，避免 WithComponent 的二次拷贝。
// 调用方在传入后不得再修改 payload。
func (s Stack) withOwnedComponent(id int32, payload []byte) Stack {
	if componentsNormalized(s.Components) {
		clone := s
		validNew := id > 0 && len(payload) <= maxRawComponentSize
		insertAt := len(s.Components)
		replaced := false
		for i, entry := range s.Components {
			if entry.ID == id {
				insertAt = i
				replaced = true
				break
			}
			if entry.ID > id {
				insertAt = i
				break
			}
		}
		if !validNew {
			if !replaced {
				return s
			}
			out := make([]RawComponent, len(s.Components)-1)
			copy(out, s.Components[:insertAt])
			copy(out[insertAt:], s.Components[insertAt+1:])
			if len(out) == 0 {
				out = nil
			}
			clone.Components = out
			return clone
		}
		if !replaced && len(s.Components) >= 64 {
			return s
		}
		if replaced {
			out := make([]RawComponent, len(s.Components))
			copy(out, s.Components)
			out[insertAt] = RawComponent{ID: id, Data: payload}
			clone.Components = out
			return clone
		}
		out := make([]RawComponent, len(s.Components)+1)
		copy(out, s.Components[:insertAt])
		out[insertAt] = RawComponent{ID: id, Data: payload}
		copy(out[insertAt+1:], s.Components[insertAt:])
		clone.Components = out
		return clone
	}
	return s.WithComponent(id, payload)
}

// BaseColor 返回旗帜底色组件；组件缺失时 ok=false。
func (s Stack) BaseColor() (int32, bool) {
	payload, present := s.Component(ComponentBaseColor)
	if !present {
		return 0, false
	}
	value, offset, err := readVarInt(payload, 0)
	if err != nil || offset != len(payload) || value < 0 || value > 15 {
		return 0, false
	}
	return value, true
}

// WithBaseColor 设置旗帜底色。
// 颜色越界时返回原堆栈不变（不写出解码阶段会被拒绝的负载，也不删除已有的
// 合法底色）：原版 DyeColor 的取值由 codec 限定在 0–15。
func (s Stack) WithBaseColor(color int32) Stack {
	if color < 0 || color > bannerLayerColorMax {
		return s
	}
	return s.withOwnedComponent(ComponentBaseColor, []byte{byte(color)})
}

// WrittenBook 是成书内容中服务器关心的字段（标题/作者/代数/页数/是否已解析）。
type WrittenBook struct {
	Title      string
	Author     string
	Generation int32
	Pages      int32
	Resolved   bool
}

// writtenBookPrefix 解析标题、作者与代数，返回代数结束偏移。
func writtenBookPrefix(payload []byte) (book WrittenBook, offset int, err error) {
	title, offset, err := readFilterableString(payload, 0)
	if err != nil {
		return book, 0, err
	}
	author, offset, err := readString(payload, offset)
	if err != nil {
		return book, 0, err
	}
	generation, offset, err := readVarInt(payload, offset)
	if err != nil || generation < 0 || generation > 3 {
		return book, 0, fmt.Errorf("invalid book generation")
	}
	return WrittenBook{Title: title, Author: author, Generation: generation}, offset, nil
}

// WrittenBookContent 解析成书组件；组件缺失或损坏时 ok=false。
func (s Stack) WrittenBookContent() (WrittenBook, bool) {
	payload, present := s.Component(ComponentWrittenBookContent)
	if !present {
		return WrittenBook{}, false
	}
	book, offset, err := writtenBookPrefix(payload)
	if err != nil {
		return WrittenBook{}, false
	}
	pages, offset, err := readVarInt(payload, offset)
	if err != nil || pages < 0 || pages > MaxBookPages {
		return WrittenBook{}, false
	}
	for i := int32(0); i < pages; i++ {
		offset, err = skipFilterableComponent(payload, offset)
		if err != nil {
			return WrittenBook{}, false
		}
	}
	if offset >= len(payload) || payload[offset] > 1 {
		return WrittenBook{}, false
	}
	book.Pages = pages
	book.Resolved = payload[offset] == 1
	if offset+1 != len(payload) {
		return WrittenBook{}, false
	}
	return book, true
}

// WithWrittenBookGeneration 返回指定代数的副本（原版 tryCraftCopy 语义：
// 调用方在代数 ≥ 2 时不得复制）。
func (s Stack) WithWrittenBookGeneration(gen int32) (Stack, bool) {
	if gen < 0 || gen > 3 {
		return s, false
	}
	payload, present := s.Component(ComponentWrittenBookContent)
	if !present {
		return s, false
	}
	_, offset, err := skipFilterableString(payload, 0)
	if err != nil {
		return s, false
	}
	_, _, genStart, err := skipString(payload, offset)
	if err != nil {
		return s, false
	}
	oldGen, genEnd, err := readVarInt(payload, genStart)
	if err != nil || oldGen < 0 || oldGen > 3 {
		return s, false
	}
	rebuilt := make([]byte, 0, len(payload)+2)
	rebuilt = append(rebuilt, payload[:genStart]...)
	rebuilt = protocol.AppendVarInt(rebuilt, gen)
	rebuilt = append(rebuilt, payload[genEnd:]...)
	return s.withOwnedComponent(ComponentWrittenBookContent, rebuilt), true
}

// 书页与标题上限（原版 1.21.11 ServerboundEditBookPacket：
// MAX_PAGES = 100、MAX_PAGE_LENGTH = 1024、MAX_TITLE_LENGTH = 32）。
// 组件负载本身不携带这些限制，因此在编辑/签名入口按原版拒绝越界值。
const (
	MaxBookPages       = 100
	MaxBookPageLength  = 1024
	MaxBookTitleLength = 32
)

// WritableBookPages 解析书与笔组件（Filterable<String> 列表）；组件缺失或
// 损坏时 ok=false。原版依据：1.21.11 WritableBookContent.STREAM_CODEC。
func (s Stack) WritableBookPages() ([]string, bool) {
	payload, present := s.Component(ComponentWritableBookContent)
	if !present {
		return nil, false
	}
	count, offset, err := readVarInt(payload, 0)
	if err != nil || count < 0 || count > MaxBookPages {
		return nil, false
	}
	pages := make([]string, 0, count)
	for i := int32(0); i < count; i++ {
		page, next, err := readFilterableString(payload, offset)
		if err != nil || utf8.RuneCountInString(page) > MaxBookPageLength {
			return nil, false
		}
		pages = append(pages, page)
		offset = next
	}
	if offset != len(payload) {
		return nil, false
	}
	return pages, true
}

// WithWritableBookPages 返回带书与笔页列表的副本（空列表移除组件）。
// 每页写为 Filterable<String> 的原始文本 + 无过滤标记。
func (s Stack) WithWritableBookPages(pages []string) Stack {
	if len(pages) == 0 {
		return s.WithoutComponent(ComponentWritableBookContent)
	}
	if len(pages) > MaxBookPages {
		return s.WithoutComponent(ComponentWritableBookContent)
	}
	totalBytes := r2101VarIntLen(int32(len(pages)))
	for _, page := range pages {
		if utf8.RuneCountInString(page) > MaxBookPageLength {
			return s.WithoutComponent(ComponentWritableBookContent)
		}
		totalBytes += r2101VarIntLen(int32(len(page))) + len(page) + 1
	}
	dst := make([]byte, 0, totalBytes)
	dst = protocol.AppendVarInt(dst, int32(len(pages)))
	for _, page := range pages {
		dst = appendFilterableString(dst, page)
	}
	return s.withOwnedComponent(ComponentWritableBookContent, dst)
}

// appendFilterableString 追加一个 Filterable<String>：原始字符串 + 过滤标记
// （0 = 无过滤文本）。
func appendFilterableString(dst []byte, value string) []byte {
	dst = protocol.AppendVarInt(dst, int32(len(value)))
	dst = append(dst, value...)
	return append(dst, 0)
}

// BookPageCount 返回讲台等界面使用的页数：成书取 written_book_content，
// 书与笔取 writable_book_content（原版 LecternBlockEntity.getPageCount 先查
// 成书、再查书与笔）。组件缺失时返回 0 与 ok=true；存在但损坏时 ok=false。
func (s Stack) BookPageCount() (int32, bool) {
	if payload, present := s.Component(ComponentWrittenBookContent); present {
		_, offset, err := writtenBookPrefix(payload)
		if err != nil {
			return 0, false
		}
		pages, offset, err := readVarInt(payload, offset)
		if err != nil || pages < 0 || pages > MaxBookPages {
			return 0, false
		}
		for i := int32(0); i < pages; i++ {
			offset, err = skipFilterableComponent(payload, offset)
			if err != nil {
				return 0, false
			}
		}
		if offset >= len(payload) || payload[offset] > 1 || offset+1 != len(payload) {
			return 0, false
		}
		return pages, true
	}
	if payload, present := s.Component(ComponentWritableBookContent); present {
		count, offset, err := readVarInt(payload, 0)
		if err != nil || count < 0 || count > MaxBookPages {
			return 0, false
		}
		for i := int32(0); i < count; i++ {
			rawBytes, next, err := skipFilterableString(payload, offset)
			if err != nil || utf8.RuneCount(rawBytes) > MaxBookPageLength {
				return 0, false
			}
			offset = next
		}
		if offset != len(payload) {
			return 0, false
		}
		return count, true
	}
	return 0, true
}

// SignWritableBook 用书与笔当前的 writable_book_content 页列表签名。
// 没有可解析的页组件时 ok=false；服务器编辑路径应使用 SignWritableBookPages，
// 因为签名包同时携带最终页列表（客户端可能从未发送过中间编辑包）。
func (s Stack) SignWritableBook(title, author string) (Stack, bool) {
	pages, ok := s.WritableBookPages()
	if !ok {
		return s, false
	}
	return s.SignWritableBookPages(title, author, pages)
}

// SignWritableBookPages 把书与笔与给定页列表签名为成书（原版
// ServerGamePacketListenerImpl.handleEditBook 的 title 分支）：作者取玩家名、
// 代数 0、resolved=false。非书与笔、标题/单页超长时 ok=false。标题与页长按
// 字符数近似原版 UTF-16 String.length 限制。
func (s Stack) SignWritableBookPages(title, author string, pages []string) (Stack, bool) {
	name, known := registry.ItemName(s.ItemID)
	if !known || name != "minecraft:writable_book" || s.IsEmpty() {
		return s, false
	}
	if utf8.RuneCountInString(title) > MaxBookTitleLength {
		return s, false
	}
	if len(pages) > MaxBookPages {
		return s, false
	}
	for _, page := range pages {
		if utf8.RuneCountInString(page) > MaxBookPageLength {
			return s, false
		}
	}
	writtenID, err := registry.ItemID("minecraft:written_book")
	if err != nil {
		return s, false
	}
	payload := appendWrittenBookContent(title, author, 0, pages, false)
	return Stack{ItemID: writtenID, Count: 1}.withOwnedComponent(ComponentWrittenBookContent, payload), true
}

// appendWrittenBookContent 按 WrittenBookContent.STREAM_CODEC 追加负载：
// Filterable<String> 标题、作者、代数、Filterable<Component> 页列表、resolved。
// 页文本写成纯字符串 NBT 组件（与原版客户端发送的普通书页一致）。
func appendWrittenBookContent(title, author string, generation int32, pages []string, resolved bool) []byte {
	totalBytes := r2101VarIntLen(int32(len(title))) + len(title) + 1 +
		r2101VarIntLen(int32(len(author))) + len(author) +
		r2101VarIntLen(generation) + r2101VarIntLen(int32(len(pages))) + 1
	for _, page := range pages {
		totalBytes += 4 + len(page)
	}
	dst := make([]byte, 0, totalBytes)
	dst = appendFilterableString(dst, title)
	dst = protocol.AppendVarInt(dst, int32(len(author)))
	dst = append(dst, author...)
	dst = protocol.AppendVarInt(dst, generation)
	dst = protocol.AppendVarInt(dst, int32(len(pages)))
	for _, page := range pages {
		dst = protocol.AppendNBTString(dst, page)
		dst = append(dst, 0) // 无过滤文本
	}
	return protocol.AppendBool(dst, resolved)
}

// MapID 返回地图 ID 组件。
func (s Stack) MapID() (int32, bool) {
	payload, present := s.Component(ComponentMapID)
	if !present {
		return 0, false
	}
	value, offset, err := readVarInt(payload, 0)
	if err != nil || offset != len(payload) {
		return 0, false
	}
	return value, true
}

// WithMapID 设置地图 ID。
func (s Stack) WithMapID(id int32) Stack {
	if id < 0 {
		return s.WithoutComponent(ComponentMapID)
	}
	if id < 128 {
		return s.withOwnedComponent(ComponentMapID, []byte{byte(id)})
	}
	return s.withOwnedComponent(ComponentMapID, protocol.AppendVarInt(make([]byte, 0, r2101VarIntLen(id)), id))
}

// MapPostProcessing 返回地图后处理标记（0 = 无，1 = 缩放）。
func (s Stack) MapPostProcessing() (int32, bool) {
	payload, present := s.Component(ComponentMapPostProcessing)
	if !present {
		return 0, false
	}
	value, offset, err := readVarInt(payload, 0)
	if err != nil || offset != len(payload) {
		return 0, false
	}
	return value, true
}

// WithMapPostProcessing 设置地图后处理标记（0 = LOCK、1 = SCALE；
// 负数移除组件）。注意 0 是有效值，不能按“零值即无组件”处理。
func (s Stack) WithMapPostProcessing(flag int32) Stack {
	if flag < 0 {
		return s.WithoutComponent(ComponentMapPostProcessing)
	}
	if flag < 128 {
		return s.withOwnedComponent(ComponentMapPostProcessing, []byte{byte(flag)})
	}
	return s.withOwnedComponent(ComponentMapPostProcessing, protocol.AppendVarInt(make([]byte, 0, r2101VarIntLen(flag)), flag))
}

// LodestoneTarget 是指南针指向的目标（原版 GlobalPos）：维度标识 + 方块坐标。
type LodestoneTarget struct {
	// Dimension 是维度标识，如 "minecraft:overworld"。
	Dimension string
	X, Y, Z   int32
}

// LodestoneTracker 是 lodestone_tracker 组件的语义值。HasTarget=false 对应
// 原版 Optional.empty（指南针不指向任何位置，仍可 tracked）。
type LodestoneTracker struct {
	Target    LodestoneTarget
	HasTarget bool
	Tracked   bool
}

// LodestoneTracker 解析 lodestone_tracker 组件
// （LodestoneTracker.STREAM_CODEC：optional(GlobalPos) + bool tracked；
// GlobalPos 为维度标识字符串 + 打包方块坐标 long）。组件缺失或负载损坏时
// ok=false。
func (s Stack) LodestoneTracker() (LodestoneTracker, bool) {
	payload, present := s.Component(ComponentLodestoneTracker)
	if !present || len(payload) < 2 || payload[0] > 1 {
		return LodestoneTracker{}, false
	}
	offset := 1
	var tracker LodestoneTracker
	if payload[0] == 1 {
		dimension, next, err := readString(payload, offset)
		if err != nil {
			return LodestoneTracker{}, false
		}
		x, y, z, next, ok := readPackedBlockPos(payload, next)
		if !ok {
			return LodestoneTracker{}, false
		}
		tracker.Target = LodestoneTarget{Dimension: dimension, X: x, Y: y, Z: z}
		tracker.HasTarget = true
		offset = next
	}
	if offset >= len(payload) || payload[offset] > 1 || offset+1 != len(payload) {
		return LodestoneTracker{}, false
	}
	tracker.Tracked = payload[offset] == 1
	return tracker, true
}

// WithLodestoneTracker 返回带 lodestone_tracker 组件的副本。
func (s Stack) WithLodestoneTracker(tracker LodestoneTracker) Stack {
	size := 2
	if tracker.HasTarget {
		size += r2101VarIntLen(int32(len(tracker.Target.Dimension))) + len(tracker.Target.Dimension) + 8
	}
	dst := make([]byte, 0, size)
	dst = protocol.AppendBool(dst, tracker.HasTarget)
	if tracker.HasTarget {
		dst = protocol.AppendString(dst, tracker.Target.Dimension)
		dst = appendPackedBlockPos(dst, tracker.Target.X, tracker.Target.Y, tracker.Target.Z)
	}
	dst = protocol.AppendBool(dst, tracker.Tracked)
	return s.withOwnedComponent(ComponentLodestoneTracker, dst)
}

// appendPackedBlockPos 追加原版 BlockPos.STREAM_CODEC 的打包坐标：
// x 26 位 | z 26 位 | y 12 位（BlockPos.asLong）。
func appendPackedBlockPos(dst []byte, x, y, z int32) []byte {
	packed := (uint64(x)&0x3FFFFFF)<<38 | (uint64(z)&0x3FFFFFF)<<12 | (uint64(y) & 0xFFF)
	return binary.BigEndian.AppendUint64(dst, packed)
}

// readPackedBlockPos 解析打包方块坐标，按原版 BlockPos.getX/getY/getZ 展开。
func readPackedBlockPos(data []byte, offset int) (x, y, z int32, next int, ok bool) {
	if offset < 0 || offset+8 > len(data) {
		return 0, 0, 0, offset, false
	}
	packed := int64(binary.BigEndian.Uint64(data[offset:]))
	x = int32(packed >> 38)
	y = int32(packed << 52 >> 52)
	z = int32(packed << 26 >> 38)
	return x, y, z, offset + 8, true
}

// DyedColor 返回皮革护甲染色（RGB）。
func (s Stack) DyedColor() (int32, bool) {
	payload, present := s.Component(ComponentDyedColor)
	if !present || len(payload) != 4 {
		return 0, false
	}
	return int32(uint32(payload[0])<<24 | uint32(payload[1])<<16 | uint32(payload[2])<<8 | uint32(payload[3])), true
}

// WithDyedColor 设置皮革护甲染色（0xRRGGBB）。
func (s Stack) WithDyedColor(rgb int32) Stack {
	payload := make([]byte, 4)
	payload[0] = byte(uint32(rgb) >> 24)
	payload[1] = byte(uint32(rgb) >> 16)
	payload[2] = byte(uint32(rgb) >> 8)
	payload[3] = byte(uint32(rgb))
	return s.withOwnedComponent(ComponentDyedColor, payload)
}

// StewEffect 是可疑炖菜的一条状态效果（效果同步注册表 ID 与持续时间 tick）。
type StewEffect struct {
	Effect   int32
	Duration int32
}

// SuspiciousStewEffects 解析可疑炖菜效果列表；组件缺失时返回空与 ok=true。
func (s Stack) SuspiciousStewEffects() ([]StewEffect, bool) {
	payload, present := s.Component(ComponentSuspiciousStewEffect)
	if !present {
		return nil, true
	}
	count, offset, err := readVarInt(payload, 0)
	if err != nil || count < 0 || count > 64 {
		return nil, false
	}
	effects := make([]StewEffect, 0, count)
	for i := int32(0); i < count; i++ {
		id, next, err := readVarInt(payload, offset)
		if err != nil || id < 0 || int(id) >= registry.StaticEntryCount("minecraft:mob_effect") {
			return nil, false
		}
		offset = next
		duration, next, err := readVarInt(payload, offset)
		if err != nil {
			return nil, false
		}
		offset = next
		effects = append(effects, StewEffect{Effect: id, Duration: duration})
	}
	if offset != len(payload) {
		return nil, false
	}
	return effects, true
}

// WithSuspiciousStewEffects 设置可疑炖菜效果列表。
func (s Stack) WithSuspiciousStewEffects(effects []StewEffect) Stack {
	if len(effects) == 0 {
		return s.WithoutComponent(ComponentSuspiciousStewEffect)
	}
	if len(effects) > 64 {
		effects = effects[:64]
	}
	size := r2101VarIntLen(int32(len(effects)))
	for _, effect := range effects {
		size += r2101VarIntLen(effect.Effect) + r2101VarIntLen(effect.Duration)
	}
	dst := make([]byte, 0, size)
	dst = protocol.AppendVarInt(dst, int32(len(effects)))
	for _, effect := range effects {
		dst = protocol.AppendVarInt(dst, effect.Effect)
		dst = protocol.AppendVarInt(dst, effect.Duration)
	}
	return s.withOwnedComponent(ComponentSuspiciousStewEffect, dst)
}

// FireworkExplosion 是一次烟花爆炸的形状、颜色与尾迹/闪烁标记。
type FireworkExplosion struct {
	Shape      int32
	Colors     []int32
	FadeColors []int32
	Trail      bool
	Twinkle    bool
}

// FireworkRocket 是烟花火箭的飞行时长与爆炸列表。
type FireworkRocket struct {
	Flight     int32
	Explosions []FireworkExplosion
}

func appendFireworkColors(dst []byte, colors []int32) []byte {
	dst = protocol.AppendVarInt(dst, int32(len(colors)))
	for _, color := range colors {
		encodedColor := int32(0)
		if color >= 0 && color <= 0xFFFFFF {
			encodedColor = color
		}
		u := uint32(encodedColor)
		dst = append(dst, byte(u>>24), byte(u>>16), byte(u>>8), byte(u))
	}
	return dst
}

// fireworksPayload 追加一个爆炸的负载。
func appendFireworkExplosion(dst []byte, explosion FireworkExplosion) []byte {
	if len(explosion.Colors) > 256 {
		explosion.Colors = explosion.Colors[:256]
	}
	if len(explosion.FadeColors) > 256 {
		explosion.FadeColors = explosion.FadeColors[:256]
	}
	dst = protocol.AppendVarInt(dst, explosion.Shape)
	dst = appendFireworkColors(dst, explosion.Colors)
	dst = appendFireworkColors(dst, explosion.FadeColors)
	if explosion.Trail {
		dst = append(dst, 1)
	} else {
		dst = append(dst, 0)
	}
	if explosion.Twinkle {
		dst = append(dst, 1)
	} else {
		dst = append(dst, 0)
	}
	return dst
}

// FireworkExplosionComponent 解析烟花之星的单次爆炸组件（缺失时 ok=false）。
func (s Stack) FireworkExplosionComponent() (FireworkExplosion, bool) {
	payload, present := s.Component(ComponentFireworkExplosion)
	if !present {
		return FireworkExplosion{}, false
	}
	explosion, offset, err := readFireworkExplosion(payload, 0)
	if err != nil || offset != len(payload) {
		return FireworkExplosion{}, false
	}
	return explosion, true
}

func r2101FireworkExplosionSize(explosion FireworkExplosion) int {
	colors, fades := len(explosion.Colors), len(explosion.FadeColors)
	if colors > 256 {
		colors = 256
	}
	if fades > 256 {
		fades = 256
	}
	return r2101VarIntLen(explosion.Shape) +
		r2101VarIntLen(int32(colors)) + colors*4 +
		r2101VarIntLen(int32(fades)) + fades*4 + 2
}

// WithFireworkExplosion 设置烟花之星的爆炸组件。
func (s Stack) WithFireworkExplosion(explosion FireworkExplosion) Stack {
	capHint := r2101FireworkExplosionSize(explosion)
	return s.withOwnedComponent(ComponentFireworkExplosion, appendFireworkExplosion(make([]byte, 0, capHint), explosion))
}

// Fireworks 解析烟花火箭的 fireworks 组件。
func (s Stack) Fireworks() (FireworkRocket, bool) {
	payload, present := s.Component(ComponentFireworks)
	if !present {
		return FireworkRocket{}, false
	}
	flight, offset, err := readVarInt(payload, 0)
	if err != nil || flight < 0 {
		return FireworkRocket{}, false
	}
	count, offset, err := readVarInt(payload, offset)
	if err != nil || count < 0 || count > 256 {
		return FireworkRocket{}, false
	}
	rocket := FireworkRocket{Flight: flight, Explosions: make([]FireworkExplosion, 0, count)}
	for i := int32(0); i < count; i++ {
		explosion, next, err := readFireworkExplosion(payload, offset)
		if err != nil {
			return FireworkRocket{}, false
		}
		offset = next
		rocket.Explosions = append(rocket.Explosions, explosion)
	}
	if offset != len(payload) {
		return FireworkRocket{}, false
	}
	return rocket, true
}

// WithFireworks 设置烟花火箭的 fireworks 组件。
func (s Stack) WithFireworks(rocket FireworkRocket) Stack {
	if rocket.Flight < 0 {
		return s
	}
	explosions := rocket.Explosions
	if len(explosions) > 256 {
		explosions = explosions[:256]
	}
	capHint := r2101VarIntLen(rocket.Flight) + r2101VarIntLen(int32(len(explosions)))
	for _, explosion := range explosions {
		capHint += r2101FireworkExplosionSize(explosion)
	}
	dst := make([]byte, 0, capHint)
	dst = protocol.AppendVarInt(dst, rocket.Flight)
	dst = protocol.AppendVarInt(dst, int32(len(explosions)))
	for _, explosion := range explosions {
		dst = appendFireworkExplosion(dst, explosion)
	}
	return s.withOwnedComponent(ComponentFireworks, dst)
}

// readFireworkExplosion 解析一次爆炸负载。
func readFireworkExplosion(payload []byte, offset int) (FireworkExplosion, int, error) {
	var explosion FireworkExplosion
	shape, offset, err := readVarInt(payload, offset)
	if err != nil || shape < 0 || shape > 4 {
		return explosion, offset, fmt.Errorf("invalid firework shape")
	}
	explosion.Shape = shape
	for list := 0; list < 2; list++ {
		count, next, err := readVarInt(payload, offset)
		if err != nil || count < 0 || count > 256 {
			return explosion, offset, fmt.Errorf("invalid firework color count")
		}
		offset = next
		colors := make([]int32, count)
		for i := int32(0); i < count; i++ {
			if offset+4 > len(payload) {
				return explosion, offset, fmt.Errorf("truncated firework color")
			}
			colors[i] = int32(uint32(payload[offset])<<24 | uint32(payload[offset+1])<<16 | uint32(payload[offset+2])<<8 | uint32(payload[offset+3]))
			offset += 4
		}
		if list == 0 {
			explosion.Colors = colors
		} else {
			explosion.FadeColors = colors
		}
	}
	if offset+2 > len(payload) {
		return explosion, offset, fmt.Errorf("truncated firework flags")
	}
	if payload[offset] > 1 || payload[offset+1] > 1 {
		return explosion, offset, fmt.Errorf("invalid firework flag")
	}
	explosion.Trail = payload[offset] == 1
	explosion.Twinkle = payload[offset+1] == 1
	return explosion, offset + 2, nil
}

// readVarInt 读取一个 VarInt（最多 5 字节）。
func readVarInt(data []byte, offset int) (int32, int, error) {
	if offset < 0 || offset > len(data) {
		return 0, offset, fmt.Errorf("varint offset out of range")
	}
	if offset < len(data) && data[offset] < 0x80 {
		return int32(data[offset]), offset + 1, nil
	}
	value, size, err := protocol.DecodeVarInt(data[offset:])
	if err != nil {
		return 0, offset, err
	}
	if offset+size > len(data) {
		return 0, offset, fmt.Errorf("truncated varint")
	}
	return value, offset + size, nil
}

// skipString validates a UTF-8 VarInt-prefixed string without allocating a Go string.
func skipString(data []byte, offset int) (start, end, next int, err error) {
	length, offset, err := readVarInt(data, offset)
	if err != nil {
		return 0, 0, offset, err
	}
	if length < 0 || int(length) > len(data)-offset {
		return 0, 0, offset, fmt.Errorf("string length out of range")
	}
	end = offset + int(length)
	if !utf8.Valid(data[offset:end]) {
		return 0, 0, offset, fmt.Errorf("invalid utf-8 string")
	}
	return offset, end, end, nil
}

// readString 读取一个 UTF-8 字符串（VarInt 长度前缀）。
func readString(data []byte, offset int) (string, int, error) {
	start, end, next, err := skipString(data, offset)
	if err != nil {
		return "", next, err
	}
	return string(data[start:end]), next, nil
}

// skipFilterableString validates a Filterable<String> without allocating and returns the raw bytes.
func skipFilterableString(data []byte, offset int) ([]byte, int, error) {
	start, end, offset, err := skipString(data, offset)
	if err != nil {
		return nil, offset, err
	}
	if offset >= len(data) {
		return nil, offset, fmt.Errorf("truncated filterable flag")
	}
	filtered := data[offset]
	offset++
	if filtered > 1 {
		return nil, offset, fmt.Errorf("invalid filterable flag")
	}
	if filtered == 1 {
		if _, _, offset, err = skipString(data, offset); err != nil {
			return nil, offset, err
		}
	}
	return data[start:end], offset, nil
}

// readFilterableString 读取 Filterable<String>，返回原始字符串。
func readFilterableString(data []byte, offset int) (string, int, error) {
	raw, next, err := skipFilterableString(data, offset)
	if err != nil {
		return "", next, err
	}
	return string(raw), next, nil
}

// maxContainerSlots 是 container 组件的槽位上限（原版 ItemContainerContents.MAX_SIZE）。
const maxContainerSlots = 256

// maxBundleEntries 是收纳袋内容的条目上限：原版权重上限为 1，最轻的单件
// （可堆叠 64 的物品）权重为 1/64，因此最多 64 条。
const maxBundleEntries = 64

// maxContainerDepth 限制嵌套 container（潜影盒里放潜影盒）的解析深度，
// 避免恶意负载造成无界递归。
const maxContainerDepth = 8

// ContainerContents 解析 container 组件（潜影盒的嵌套物品列表）。
// 列表位置即容器槽位（空槽为 count=0 的空堆栈）；组件缺失时返回 nil 与
// ok=true，负载损坏或超出上限时 ok=false（调用方不得当成空容器覆盖）。
func (s Stack) ContainerContents() ([]Stack, bool) {
	payload, present := s.Component(ComponentContainer)
	if !present {
		return nil, true
	}
	return readContainerContents(payload, 0)
}

func r2101NestedStacksCapHint(slots []Stack) (capHint int, filled bool) {
	capHint = r2101VarIntLen(int32(len(slots)))
	for _, slot := range slots {
		if slot.IsEmpty() {
			capHint++
			continue
		}
		filled = true
		capHint += r2101VarIntLen(slot.Count) + r2101VarIntLen(slot.ItemID) + 2
		if slot.Damage != 0 {
			capHint += 2 + r2101VarIntLen(slot.Damage)
		}
		if slot.RepairCost != 0 {
			capHint += 2 + r2101VarIntLen(slot.RepairCost)
		}
		if slot.CustomName != "" {
			capHint += 4 + len(slot.CustomName)
		}
		if len(slot.Enchantments) > 0 {
			capHint += 2 + len(slot.Enchantments)*4
		}
		if slot.PotionID != 0 {
			capHint += 5 + r2101VarIntLen(slot.PotionID-1)
		}
		if slot.TrimMaterial != "" && slot.TrimPattern != "" {
			capHint += 5
		}
		for _, c := range slot.Components {
			capHint += r2101VarIntLen(c.ID) + len(c.Data)
		}
	}
	return capHint, filled
}

// WithContainerContents 返回带 container 组件的副本：槽位按参数顺序写出
// （空槽写 count=0，保留槽位位置）。没有非空槽时移除组件（空盒不写组件）。
//
// 嵌套物品不使用 Stack.AppendSlot：container 组件里的嵌套 ItemStack 必须与
// protocol.skipItemStackPayload（本仓库解析 container 负载的唯一路径）的字段
// 顺序一致（added 组件数据在前、removed 组件 ID 在后），而 AppendSlot 写的是
// “added 数、removed 数、added 数据”。两者存在仓库既有的顺序差异，
// 本函数只对 container 组件使用与 protocol 一致的顺序。
// 组件负载本身仍由 AppendSlot 的同一套逻辑生成（componentIDs +
// appendComponent），不另写一份编码。
func (s Stack) WithContainerContents(slots []Stack) Stack {
	if len(slots) > maxContainerSlots {
		return s
	}
	capHint, filled := r2101NestedStacksCapHint(slots)
	if !filled {
		return s.WithoutComponent(ComponentContainer)
	}
	dst := make([]byte, 0, capHint)
	dst = protocol.AppendVarInt(dst, int32(len(slots)))
	for _, slot := range slots {
		dst = appendNestedStack(dst, slot.normalizeTypedComponents())
	}
	return s.withOwnedComponent(ComponentContainer, dst)
}

// ChargedProjectiles 解析弩的 charged_projectiles 组件。组件缺失时返回
// nil 与 ok=true；负载损坏或超出上限时 ok=false（不得当作空列表覆盖）。
func (s Stack) ChargedProjectiles() ([]Stack, bool) {
	payload, present := s.Component(ComponentChargedProjectiles)
	if !present {
		return nil, true
	}
	return readContainerContents(payload, 0)
}

// WithChargedProjectiles 返回带 charged_projectiles 组件的副本；空列表移除
// 组件（原版未装填的弩不保留空组件）。
func (s Stack) WithChargedProjectiles(projectiles []Stack) Stack {
	if len(projectiles) > maxContainerSlots {
		return s
	}
	capHint, filled := r2101NestedStacksCapHint(projectiles)
	if !filled {
		return s.WithoutComponent(ComponentChargedProjectiles)
	}
	dst := make([]byte, 0, capHint)
	dst = protocol.AppendVarInt(dst, int32(len(projectiles)))
	for _, projectile := range projectiles {
		dst = appendNestedStack(dst, projectile.normalizeTypedComponents())
	}
	return s.withOwnedComponent(ComponentChargedProjectiles, dst)
}

// appendNestedStack 按 protocol.skipItemStackPayload 的结构追加一个嵌套
// ItemStack：count；count > 0 时依次为 itemId、添加的组件数、组件数据、
// 移除的组件 ID 数。空堆栈只写 count = 0（OPTIONAL 编码）。
func appendNestedStack(dst []byte, s Stack) []byte {
	if s.IsEmpty() {
		return protocol.AppendVarInt(dst, 0)
	}
	dst = protocol.AppendVarInt(dst, s.Count)
	dst = protocol.AppendVarInt(dst, s.ItemID)
	if !s.hasAnyComponent() {
		dst = protocol.AppendVarInt(dst, 0)  // 添加的组件数
		return protocol.AppendVarInt(dst, 0) // 移除的组件数
	}
	if len(s.Components) == 0 {
		return s.appendTypedComponents(dst)
	}
	var idsBuf [16]int32
	ids := s.appendComponentIDs(idsBuf[:0])
	dst = protocol.AppendVarInt(dst, int32(len(ids)))
	dst = protocol.AppendVarInt(dst, 0) // 移除的组件数
	for _, id := range ids {
		dst = s.appendComponent(dst, id)
	}
	return dst
}

// WithRawComponents 返回应用一组原始组件补丁的副本。能用专用字段表达的
// 组件会被提升到专用字段（见 normalizeTypedComponents），其余组件
// （含无法用专用字段精确表达的负载，如复合文本的 custom_name）保存在
// Stack.Components 中，由 AppendSlot 按原始字节回发。
//
// 服务器会解析的旗帜组件（banner_patterns / base_color）先经
// rawComponentSafe 校验：无法解码的负载直接丢弃，不落地到物品（原因见
// rawComponentSafe）。
func (s Stack) WithRawComponents(entries []RawComponent) Stack {
	if len(entries) == 0 {
		return s
	}
	if len(entries) == 1 {
		if !rawComponentSafe(entries[0]) {
			return s.normalizeTypedComponents()
		}
		return s.WithComponent(entries[0].ID, entries[0].Data).normalizeTypedComponents()
	}
	baseNormalized := componentsNormalized(s.Components)
	var merged []RawComponent
	if baseNormalized {
		merged = make([]RawComponent, len(s.Components), min(len(s.Components)+len(entries), 64))
		copy(merged, s.Components)
	} else {
		merged = make([]RawComponent, 0, min(len(s.Components)+len(entries), 64))
		merged = append(merged, s.Components...)
	}
	baseLen := len(s.Components)
	totalNewBytes := 0
	var newIdxStack [16]int
	var newIdx []int
	if len(entries) <= len(newIdxStack) {
		newIdx = newIdxStack[:len(entries)]
	} else {
		newIdx = make([]int, len(entries))
	}
	for i := range newIdx {
		newIdx[i] = -1
	}
	for i, entry := range entries {
		if !rawComponentSafe(entry) {
			continue
		}
		if entry.ID <= 0 || len(entry.Data) > maxRawComponentSize {
			// Preserve WithComponent behavior for invalid IDs / oversized payloads.
			for j := range merged {
				if merged[j].ID == entry.ID {
					if j < baseLen {
						baseLen--
					}
					merged = slices.Delete(merged, j, j+1)
					for k := 0; k < i; k++ {
						if newIdx[k] == j {
							newIdx[k] = -1
						} else if newIdx[k] > j {
							newIdx[k]--
						}
					}
					break
				}
			}
			continue
		}
		idx := -1
		for j := range merged {
			if merged[j].ID == entry.ID {
				idx = j
				break
			}
		}
		if idx >= 0 {
			merged[idx] = RawComponent{ID: entry.ID, Data: entry.Data}
			newIdx[i] = idx
			totalNewBytes += len(entry.Data)
			continue
		}
		if len(merged) >= 64 {
			continue
		}
		idx = len(merged)
		merged = append(merged, RawComponent{ID: entry.ID, Data: entry.Data})
		newIdx[i] = idx
		totalNewBytes += len(entry.Data)
	}
	if totalNewBytes > 0 {
		backing := make([]byte, totalNewBytes)
		pos := 0
		for i, entry := range entries {
			dst := newIdx[i]
			if dst < 0 {
				continue
			}
			if len(entry.Data) == 0 {
				merged[dst].Data = nil
				continue
			}
			n := len(entry.Data)
			data := backing[pos : pos+n : pos+n]
			copy(data, entry.Data)
			pos += n
			merged[dst].Data = data
		}
	} else {
		for i, entry := range entries {
			dst := newIdx[i]
			if dst >= 0 && len(entry.Data) == 0 {
				merged[dst].Data = nil
			}
		}
	}
	clone := s
	if baseNormalized {
		if len(merged) == 0 {
			clone.Components = nil
		} else {
			sorted := true
			for i := 1; i < len(merged); i++ {
				if merged[i-1].ID >= merged[i].ID {
					sorted = false
					break
				}
			}
			if !sorted {
				slices.SortFunc(merged, func(a, b RawComponent) int {
					switch {
					case a.ID < b.ID:
						return -1
					case a.ID > b.ID:
						return 1
					}
					return 0
				})
			}
			clone.Components = merged
		}
	} else {
		slices.SortStableFunc(merged, func(a, b RawComponent) int {
			switch {
			case a.ID < b.ID:
				return -1
			case a.ID > b.ID:
				return 1
			}
			return 0
		})
		dedup := merged[:0]
		for _, entry := range merged {
			if n := len(dedup); n > 0 && dedup[n-1].ID == entry.ID {
				continue
			}
			dedup = append(dedup, entry)
		}
		if len(dedup) == 0 {
			dedup = nil
		}
		clone.Components = normalizeComponents(dedup)
	}
	return clone.normalizeTypedComponents()
}

// validLodestoneTrackerPayload validates LodestoneTracker without allocating the dimension string.
func validLodestoneTrackerPayload(payload []byte) bool {
	if len(payload) < 2 || payload[0] > 1 {
		return false
	}
	offset := 1
	if payload[0] == 1 {
		start, end, next, err := skipString(payload, offset)
		if err != nil || start == end {
			return false
		}
		if next+8 > len(payload) {
			return false
		}
		offset = next + 8
	}
	return offset < len(payload) && payload[offset] <= 1 && offset+1 == len(payload)
}

// rawComponentSafe 报告一个由客户端提交的组件负载是否可以安全保存与转发。
//
// 目前只校验服务器会解析的旗帜组件：banner_patterns 必须能被
// scanBannerLayers 完整解析（层数 ≤ maxBannerPatternLayers、图案 Holder 在
// 同步注册表内、颜色 0–15），base_color 必须是 0–15。
//
// 原版依据：这些值在原版由组件 codec 在收包阶段校验（DyeColor.byId 对越界
// ID 返回 null，解码失败），服务端不会保存无法重新编码的组件。近似：服务端
// 在这里丢弃非法负载，而不是拒绝整个物品（物品本身仍可用，不静默降级其他
// 组件）。
func rawComponentSafe(entry RawComponent) bool {
	switch entry.ID {
	case ComponentBannerPatterns:
		_, ok := scanBannerLayers(entry.Data, nil)
		return ok
	case ComponentBaseColor:
		value, offset, err := readVarInt(entry.Data, 0)
		return err == nil && offset == len(entry.Data) && value >= 0 && value <= bannerLayerColorMax
	case ComponentProfile:
		_, ok := ParseProfilePayload(entry.Data)
		return ok
	case ComponentBlockState:
		_, ok := parseBlockStatePropertiesPayload(entry.Data)
		return ok
	case ComponentPotDecorations:
		_, ok := parsePotDecorationsPayload(entry.Data)
		return ok
	case ComponentInstrument:
		_, ok := parseInstrumentPayload(entry.Data)
		return ok
	case ComponentLodestoneTracker:
		return validLodestoneTrackerPayload(entry.Data)
	}
	return true
}

func isTypedComponentID(id int32) bool {
	switch id {
	case damageComponentID, repairCostComponentID, enchantmentsComponentID,
		storedEnchantmentsComponentID, trimComponentID, potionContentsComponentID,
		customNameComponentID:
		return true
	}
	return false
}

// normalizeTypedComponents 返回把原始负载形式、但能用专用字段表达的组件
// （damage/repair_cost/enchantments/potion_contents/trim/custom_name）
// 转成专用字段的副本。无法转换的负载（如复合文本组件的 custom_name）
// 保留原始负载不变，不静默丢弃。默认值（0/空字符串/空列表）不提升，
// 否则组件会被专用字段的“默认值不写出”规则吞掉。
func (s Stack) normalizeTypedComponents() Stack {
	if len(s.Components) == 0 {
		return s
	}
	hasCandidate := false
	for _, entry := range s.Components {
		if isTypedComponentID(entry.ID) {
			hasCandidate = true
			break
		}
	}
	if !hasCandidate {
		return s
	}
	clone := s
	var kept []RawComponent
	for i, entry := range s.Components {
		if converted, ok := clone.withTypedComponent(entry.ID, entry.Data); ok {
			if kept == nil {
				kept = make([]RawComponent, i, len(s.Components)-1)
				copy(kept, s.Components[:i])
			}
			clone = converted
			continue
		}
		if kept != nil {
			kept = append(kept, entry)
		}
	}
	if kept == nil {
		return clone
	}
	if len(kept) == 0 {
		clone.Components = nil
		return clone
	}
	if componentsNormalized(s.Components) {
		clone.Components = kept
	} else {
		clone.Components = normalizeComponents(kept)
	}
	return clone
}

// withTypedComponent 把 id 的负载写入 stack 的专用字段。专用字段已有值时保持
// 不变（item.go 的写出规则以专用字段为准），无法表达时 ok=false（调用方保留
// 原始负载）。
func (s Stack) withTypedComponent(id int32, payload []byte) (Stack, bool) {
	switch id {
	case damageComponentID:
		value, ok := readNonNegativeVarInt(payload)
		if !ok || value == 0 || s.Damage != 0 {
			return s, false
		}
		s.Damage = value
		return s, true
	case repairCostComponentID:
		value, ok := readNonNegativeVarInt(payload)
		if !ok || value == 0 || s.RepairCost != 0 {
			return s, false
		}
		s.RepairCost = value
		return s, true
	case enchantmentsComponentID, storedEnchantmentsComponentID:
		entries, ok := readEnchantmentEntries(payload)
		if !ok || len(entries) == 0 || len(s.Enchantments) != 0 {
			return s, false
		}
		s.Enchantments = entries
		return s, true
	case trimComponentID:
		material, pattern, ok := readTrimHolders(payload)
		if !ok || s.TrimMaterial != "" || s.TrimPattern != "" {
			return s, false
		}
		s.TrimMaterial, s.TrimPattern = material, pattern
		return s, true
	case potionContentsComponentID:
		potionID, ok := readPotionContentsID(payload)
		if !ok || potionID < 0 || s.PotionID != 0 {
			return s, false
		}
		s.PotionID = potionID + 1
		return s, true
	case customNameComponentID:
		name, ok := readPlainNBTString(payload)
		if !ok || name == "" || s.CustomName != "" {
			return s, false
		}
		s.CustomName = name
		return s, true
	}
	return s, false
}

// parsePotDecorationsPayload 校验 pot_decorations 负载：VarInt 数量（0..4）
// 后跟数量 × 物品注册表 ID（0 表示空槽，非 0 必须是已注册物品），且不能有
// 尾部多余字节。
func parsePotDecorationsPayload(payload []byte) ([4]int32, bool) {
	var result [4]int32
	count, offset, err := readVarInt(payload, 0)
	if err != nil || count < 0 || count > potDecorationsLimit {
		return result, false
	}
	for i := int32(0); i < count; i++ {
		id, next, err := readVarInt(payload, offset)
		if err != nil || id < 0 {
			return result, false
		}
		if id != 0 {
			if _, ok := registry.ItemName(id); !ok {
				return result, false
			}
		}
		result[i] = id
		offset = next
	}
	if offset != len(payload) {
		return result, false
	}
	return result, true
}

// parseInstrumentPayload 解析 Holder<Instrument>：当前只接受同步注册表引用
// （kind=1，后跟 id+1）；内联 holder（kind=0）与越界 ID 均视为非法。
func parseInstrumentPayload(payload []byte) (int32, bool) {
	kind, offset, err := readVarInt(payload, 0)
	if err != nil || kind != 1 {
		return 0, false
	}
	raw, offset, err := readVarInt(payload, offset)
	if err != nil || raw < 1 || offset != len(payload) {
		return 0, false
	}
	id := raw - 1
	names := registry.SyncEntryNames("minecraft:instrument")
	if int(id) >= len(names) {
		return 0, false
	}
	return id, true
}

// InstrumentID 返回 mcfunction 可选的山羊角乐器注册表 ID；组件缺失时
// present=false、ok=true；损坏时 ok=false。
func (s Stack) InstrumentID() (id int32, present, ok bool) {
	payload, exists := s.Component(ComponentInstrument)
	if !exists {
		return 0, false, true
	}
	id, ok = parseInstrumentPayload(payload)
	return id, true, ok
}

// InstrumentName 返回山羊角乐器注册名；组件缺失或损坏时 ok=false。
func (s Stack) InstrumentName() (string, bool) {
	id, present, ok := s.InstrumentID()
	if !present || !ok {
		return "", false
	}
	names := registry.SyncEntryNames("minecraft:instrument")
	if int(id) < 0 || int(id) >= len(names) {
		return "", false
	}
	return names[id], true
}

// parseLodestoneTrackerPayload 校验 LodestoneTracker 负载：optional GlobalPos
// （true 时为维度字符串 + 8 字节打包 BlockPos）加 1 字节 tracked 布尔。
func parseLodestoneTrackerPayload(payload []byte) (LodestoneTracker, bool) {
	var tracker LodestoneTracker
	if len(payload) < 2 || payload[0] > 1 {
		return tracker, false
	}
	offset := 1
	if payload[0] == 1 {
		dimension, next, err := readString(payload, offset)
		if err != nil || dimension == "" {
			return tracker, false
		}
		x, y, z, next, ok := readPackedBlockPos(payload, next)
		if !ok {
			return tracker, false
		}
		tracker.Target = LodestoneTarget{Dimension: dimension, X: x, Y: y, Z: z}
		tracker.HasTarget = true
		offset = next
	}
	if offset >= len(payload) || payload[offset] > 1 || offset+1 != len(payload) {
		return tracker, false
	}
	tracker.Tracked = payload[offset] == 1
	return tracker, true
}

// readNonNegativeVarInt 读取一个非负 VarInt（占满整个负载）。
func readNonNegativeVarInt(payload []byte) (int32, bool) {
	value, offset, err := readVarInt(payload, 0)
	if err != nil || value < 0 || offset != len(payload) {
		return 0, false
	}
	return value, true
}

// readEnchantmentEntries 解析 ItemEnchantments：VarInt 条目数 + 条目数 ×
// 单个条目（Holder 裸注册表 ID、等级 VarInt）。
func readEnchantmentEntries(payload []byte) ([]EnchantmentEntry, bool) {
	count, offset, err := readVarInt(payload, 0)
	if err != nil || count < 0 || count > maxContainerSlots {
		return nil, false
	}
	entries := make([]EnchantmentEntry, 0, count)
	for i := int32(0); i < count; i++ {
		id, next, err := readVarInt(payload, offset)
		if err != nil {
			return nil, false
		}
		level, next, err := readVarInt(payload, next)
		if err != nil {
			return nil, false
		}
		offset = next
		entries = append(entries, EnchantmentEntry{ID: id, Level: level})
	}
	if offset != len(payload) {
		return nil, false
	}
	return entries, true
}

// readTrimHolders 解析 trim 组件（Holder 对：材质、图案，编码为注册表 ID + 1）
// 并返回注册名。
func readTrimHolders(payload []byte) (material, pattern string, ok bool) {
	materialID, offset, err := readVarInt(payload, 0)
	if err != nil || materialID <= 0 {
		return "", "", false
	}
	patternID, offset, err := readVarInt(payload, offset)
	if err != nil || patternID <= 0 || offset != len(payload) {
		return "", "", false
	}
	materials := registry.SyncEntryNames("minecraft:trim_material")
	patterns := registry.SyncEntryNames("minecraft:trim_pattern")
	if int(materialID-1) >= len(materials) || int(patternID-1) >= len(patterns) {
		return "", "", false
	}
	return materials[materialID-1], patterns[patternID-1], true
}

// readPotionContentsID 解析 potion_contents 负载中只含药水种类的情形（与
// appendPotionContents 写出的形状一致），返回裸注册表 ID（无药水时 -1）。
// 含 customColor/customEffects/customName 时 ok=false：Stack 没有这些字段，
// 不能静默降级成普通药水。
func readPotionContentsID(payload []byte) (int32, bool) {
	if len(payload) < 1 || payload[0] > 1 {
		return 0, false
	}
	potionID := int32(-1)
	offset := 1
	if payload[0] == 1 {
		id, next, err := readVarInt(payload, offset)
		if err != nil {
			return 0, false
		}
		potionID = id
		offset = next
	}
	// optional(customColor)：bool，必须为空。
	if offset >= len(payload) || payload[offset] != 0 {
		return 0, false
	}
	offset++
	// customEffects：VarInt 列表长度，必须为空。
	effects, next, err := readVarInt(payload, offset)
	if err != nil || effects != 0 {
		return 0, false
	}
	offset = next
	// optional(customName)：bool，必须为空。
	if offset >= len(payload) || payload[offset] != 0 || offset+1 != len(payload) {
		return 0, false
	}
	return potionID, true
}

// readPlainNBTString 解析“纯字符串根标签”的网络 NBT（protocol.AppendNBTString 的
// 形状：TAG_String 0x08 + 2 字节长度 + UTF-8）。复合文本组件（如 {"text":…}）
// 没有对应的 Stack.CustomName 字符串表示，返回 false 由调用方保留原始负载。
func readPlainNBTString(payload []byte) (string, bool) {
	const nbtTagString = 8
	if len(payload) < 3 || payload[0] != nbtTagString {
		return "", false
	}
	length := int(payload[1])<<8 | int(payload[2])
	if 3+length != len(payload) || !utf8.Valid(payload[3:]) {
		return "", false
	}
	return string(payload[3:]), true
}

// readContainerContents 解析 container 负载：VarInt 槽位数 + 该数量个嵌套
// ItemStack（OPTIONAL 编码：空槽为 count=0）。
func readContainerContents(payload []byte, depth int) ([]Stack, bool) {
	if depth >= maxContainerDepth {
		return nil, false
	}
	count, offset, err := readVarInt(payload, 0)
	if err != nil || count < 0 || count > maxContainerSlots {
		return nil, false
	}
	slots := make([]Stack, count)
	for i := range slots {
		stack, next, err := readNestedStack(payload, offset, depth)
		if err != nil {
			return nil, false
		}
		offset = next
		slots[i] = stack
	}
	if offset != len(payload) {
		return nil, false
	}
	return slots, true
}

// readNestedStack 解析一个嵌套 ItemStack：count、itemId、添加的组件（ID + 负载）
// 与移除的组件 ID 数量。组件负载长度复用 protocol 的同一份规则（组件负载没有
// 长度前缀，不能在这里另写一份）。能用专用字段表达的组件写入专用字段
// （与 WithContainerContents 的写出规则互逆），其余按原始负载保存；
// 嵌套 container 递归校验以限制深度。
func r2101FinalizeRawComponents(raw []RawComponent, totalBytes int) []RawComponent {
	if len(raw) == 0 {
		return nil
	}
	out := make([]RawComponent, len(raw))
	var backing []byte
	if totalBytes > 0 {
		backing = make([]byte, totalBytes)
	}
	pos := 0
	for i, c := range raw {
		var data []byte
		if n := len(c.Data); n > 0 {
			data = backing[pos : pos+n : pos+n]
			copy(data, c.Data)
			pos += n
		}
		out[i] = RawComponent{ID: c.ID, Data: data}
	}
	sorted := true
	for i := 1; i < len(out); i++ {
		if out[i-1].ID >= out[i].ID {
			sorted = false
			break
		}
	}
	if !sorted {
		slices.SortFunc(out, func(a, b RawComponent) int {
			switch {
			case a.ID < b.ID:
				return -1
			case a.ID > b.ID:
				return 1
			}
			return 0
		})
	}
	return out
}

func r2101AppendPendingRaw(raw []RawComponent, id int32, data []byte) []RawComponent {
	if id <= 0 || len(data) > maxRawComponentSize {
		for j := range raw {
			if raw[j].ID == id {
				return slices.Delete(raw, j, j+1)
			}
		}
		return raw
	}
	for j := range raw {
		if raw[j].ID == id {
			raw[j].Data = data
			return raw
		}
	}
	if len(raw) >= 64 {
		return raw
	}
	return append(raw, RawComponent{ID: id, Data: data})
}

func readNestedStack(payload []byte, offset, depth int) (Stack, int, error) {
	count, offset, err := readVarInt(payload, offset)
	if err != nil {
		return Stack{}, offset, err
	}
	if count < 0 {
		return Stack{}, offset, fmt.Errorf("invalid nested item count %d", count)
	}
	if count == 0 {
		return Stack{}, offset, nil // 空槽
	}
	itemID, offset, err := readVarInt(payload, offset)
	if err != nil || itemID < 0 {
		return Stack{}, offset, fmt.Errorf("invalid nested item id")
	}
	added, offset, err := readVarInt(payload, offset)
	if err != nil || added < 0 || added > maxContainerSlots {
		return Stack{}, offset, fmt.Errorf("invalid nested component count")
	}
	removed, offset, err := readVarInt(payload, offset)
	if err != nil || removed < 0 || removed > maxContainerSlots {
		return Stack{}, offset, fmt.Errorf("invalid nested removed component count")
	}
	// 本服务器从不写出移除列表；出现时拒绝而不是忽略（否则组件语义会悄悄改变）。
	if removed != 0 {
		return Stack{}, offset, fmt.Errorf("unsupported nested removed components")
	}
	stack := Stack{ItemID: itemID, Count: count}
	var rawBuf [8]RawComponent
	raw := rawBuf[:0]
	for i := int32(0); i < added; i++ {
		id, next, err := readVarInt(payload, offset)
		if err != nil {
			return Stack{}, offset, err
		}
		offset = next
		start := offset
		end, err := protocol.DecodeComponentPayload(payload, offset, id)
		if err != nil || end < start || end > len(payload) {
			return Stack{}, offset, fmt.Errorf("invalid nested component %d", id)
		}
		offset = end
		if id == ComponentContainer || id == ComponentChargedProjectiles {
			if _, ok := readContainerContents(payload[start:end], depth+1); !ok {
				return Stack{}, offset, fmt.Errorf("invalid nested container")
			}
		} else if id == ComponentBundleContents {
			if _, ok := readBundleContents(payload[start:end], depth+1); !ok {
				return Stack{}, offset, fmt.Errorf("invalid nested bundle")
			}
		}
		if converted, ok := stack.withTypedComponent(id, payload[start:end]); ok {
			stack = converted
			continue
		}
		raw = r2101AppendPendingRaw(raw, id, payload[start:end])
	}
	if len(raw) > 0 {
		totalBytes := 0
		for _, c := range raw {
			totalBytes += len(c.Data)
		}
		stack.Components = r2101FinalizeRawComponents(raw, totalBytes)
	}
	return stack, offset, nil
}

// skipFilterableComponent 跳过一个 Filterable<Component>（网络 NBT）。
func skipFilterableComponent(data []byte, offset int) (int, error) {
	next, err := protocol.SkipNBT(data, offset)
	if err != nil {
		return offset, err
	}
	offset = next
	if offset >= len(data) {
		return offset, fmt.Errorf("truncated filterable component flag")
	}
	filtered := data[offset]
	offset++
	if filtered > 1 {
		return offset, fmt.Errorf("invalid filterable component flag")
	}
	if filtered == 1 {
		return protocol.SkipNBT(data, offset)
	}
	return offset, nil
}

// 收纳袋（minecraft:bundle_contents，组件 ID 48）。
//
// 与原版 1.21.11（反编译 BundleContents/BundleItem）的对应关系：
//   - 网络负载 = VarInt 条目数 + 该数量个嵌套 ItemStack，与 minecraft:container
//     共用嵌套结构；重量与“选中条目”不参与网络传输；
//   - 内容列表首项是最后存入的条目（原版 Mutable.add 把新条目插到列表首项）；
//   - 容量按“权重和 ≤ 1”计，单件权重 = 1 / max_stack_size：64 个可堆叠 64 的
//     物品刚好装满，不可堆叠物品只能放 1 件；
//   - 与原版差异：原版允许收纳袋嵌套收纳袋（权重 = 1/16 + 内容权重），本实现
//     按功能规格拒绝嵌套。
//
// 音效、物品冷却、选中条目（ServerboundSelectBundleItemPacket）与客户端界面
// 不在本实现的范围内；本包只提供“按内容列表下标取出”的语义（见
// BundleTakeAt），选中状态的保存与音效由服务器交互路径负责。

// IsBundleName 报告物品注册名是否为收纳袋（minecraft:bundle 与 16 种染色变体）。
func IsBundleName(name string) bool {
	return name == "minecraft:bundle" || strings.HasSuffix(name, "_bundle")
}

// IsBundle 报告堆栈是否为收纳袋物品（空堆栈返回 false）。
func (s Stack) IsBundle() bool {
	if s.IsEmpty() {
		return false
	}
	name, ok := registry.ItemName(s.ItemID)
	return ok && IsBundleName(name)
}

// BundleContents 解析收纳袋内容组件；组件缺失时返回 nil 与 ok=true，
// 负载损坏或超出条目上限时 ok=false（调用方不得当成空收纳袋覆盖）。
func (s Stack) BundleContents() ([]Stack, bool) {
	payload, present := s.Component(ComponentBundleContents)
	if !present {
		return nil, true
	}
	return readBundleContents(payload, 0)
}

// WithBundleContents 返回带收纳袋内容组件的副本：条目按参数顺序写出
// （首项即“最后存入”的条目）；没有非空条目时移除组件（空收纳袋不写组件）。
// 嵌套物品用 Stack.AppendSlot 的原版字段顺序写出（见 readBundleItemStack）。
func (s Stack) WithBundleContents(items []Stack) Stack {
	if len(items) > maxBundleEntries {
		return s
	}
	capHint, filled := r2101NestedStacksCapHint(items)
	if !filled {
		return s.WithoutComponent(ComponentBundleContents)
	}
	dst := make([]byte, 0, capHint)
	dst = protocol.AppendVarInt(dst, int32(len(items)))
	for _, stack := range items {
		dst = stack.normalizeTypedComponents().AppendSlot(dst)
	}
	return s.withOwnedComponent(ComponentBundleContents, dst)
}

// readBundleContents 解析 bundle_contents 负载：VarInt 条目数 + 该数量个嵌套
// ItemStack（空条目为 count=0）。
func readBundleContents(payload []byte, depth int) ([]Stack, bool) {
	if depth >= maxContainerDepth {
		return nil, false
	}
	count, offset, err := readVarInt(payload, 0)
	if err != nil || count < 0 || count > maxBundleEntries {
		return nil, false
	}
	items := make([]Stack, count)
	for i := range items {
		stack, next, ok := readBundleItemStack(payload, offset, depth)
		if !ok {
			return nil, false
		}
		items[i] = stack
		offset = next
	}
	if offset != len(payload) {
		return nil, false
	}
	return items, true
}

// readBundleItemStack 解析一个嵌套 ItemStack，字段顺序与原版
// ItemStack.STREAM_CODEC 一致：count、itemId、DataComponentPatch（added
// 数量、removed 数量、added 组件数据、removed 组件 ID）。
//
// 不能复用 readNestedStack：minecraft:container 的嵌套编码在本仓库沿用
// “added 数量、added 数据、removed 数量”的顺序（见 WithContainerContents），
// 与客户端使用的组件补丁顺序不同；bundle_contents 必须与客户端一致。
func readBundleItemStack(payload []byte, offset, depth int) (Stack, int, bool) {
	count, offset, err := readVarInt(payload, offset)
	if err != nil || count < 0 {
		return Stack{}, offset, false
	}
	if count == 0 {
		return Stack{}, offset, true // 空条目
	}
	itemID, offset, err := readVarInt(payload, offset)
	if err != nil || itemID < 0 {
		return Stack{}, offset, false
	}
	added, offset, err := readVarInt(payload, offset)
	if err != nil || added < 0 || added > maxContainerSlots {
		return Stack{}, offset, false
	}
	removed, offset, err := readVarInt(payload, offset)
	if err != nil || removed < 0 || removed > maxContainerSlots {
		return Stack{}, offset, false
	}
	// 本服务器从不写出移除列表；出现时拒绝而不是忽略（否则组件语义会悄悄改变）。
	if removed != 0 {
		return Stack{}, offset, false
	}
	stack := Stack{ItemID: itemID, Count: count}
	var rawBuf [8]RawComponent
	raw := rawBuf[:0]
	for i := int32(0); i < added; i++ {
		id, next, err := readVarInt(payload, offset)
		if err != nil {
			return Stack{}, offset, false
		}
		offset = next
		start := offset
		end, err := protocol.DecodeComponentPayload(payload, offset, id)
		if err != nil || end < start || end > len(payload) {
			return Stack{}, offset, false
		}
		offset = end
		if id == ComponentBundleContents {
			// 本服务器拒绝嵌套收纳袋，但客户端负载仍可能携带：递归校验限制深度。
			if _, ok := readBundleContents(payload[start:end], depth+1); !ok {
				return Stack{}, offset, false
			}
		} else if id == ComponentContainer || id == ComponentChargedProjectiles {
			if _, ok := readContainerContents(payload[start:end], depth+1); !ok {
				return Stack{}, offset, false
			}
		}
		if converted, ok := stack.withTypedComponent(id, payload[start:end]); ok {
			stack = converted
			continue
		}
		raw = r2101AppendPendingRaw(raw, id, payload[start:end])
	}
	if len(raw) > 0 {
		totalBytes := 0
		for _, c := range raw {
			totalBytes += len(c.Data)
		}
		stack.Components = r2101FinalizeRawComponents(raw, totalBytes)
	}
	return stack, offset, true
}

// bundleWeight 是收纳袋内容的累计权重（原版 BundleContents 的 Fraction）。
type bundleWeight struct {
	num int64 // 分子（>= 0）
	den int64 // 分母（> 0）
}

// newBundleWeight 返回约分后的权重分数；非法分母按“满”（1/1）处理。
func newBundleWeight(num, den int64) bundleWeight {
	if den <= 0 || num < 0 {
		return bundleWeight{num: 1, den: 1}
	}
	g := gcd64(num, den)
	return bundleWeight{num: num / g, den: den / g}
}

// gcd64 返回 a、b 的最大公因数（a、b >= 0）。
func gcd64(a, b int64) int64 {
	for b != 0 {
		a, b = b, a%b
	}
	return a
}

// add 返回两个权重之和（约分后）。
func (w bundleWeight) add(other bundleWeight) bundleWeight {
	return newBundleWeight(w.num*other.den+other.num*w.den, w.den*other.den)
}

// roomFor 返回在剩余空间里还能放入多少件权重为 unit 的物品：
// floor((1 - w) / unit)。已满、越界或单位权重非法时返回 0。
//
// 单件权重为 1/max_stack_size（max_stack_size 取值 1/16/64），因此分子分母
// 始终很小，int64 足够精确表示（不会溢出）。
func (w bundleWeight) roomFor(unit bundleWeight) int32 {
	if unit.num <= 0 || unit.den <= 0 || w.num >= w.den {
		return 0
	}
	room := (w.den - w.num) * unit.den / (w.den * unit.num)
	if room <= 0 {
		return 0
	}
	if room > math.MaxInt32 {
		return math.MaxInt32
	}
	return int32(room)
}

// bundleItemWeight 返回单件物品在收纳袋中的权重（= 1 / max_stack_size）。
func bundleItemWeight(stack Stack) bundleWeight {
	return newBundleWeight(1, int64(stack.MaxStack()))
}

// bundleContentsWeight 返回内容列表的累计权重。
func bundleContentsWeight(items []Stack) bundleWeight {
	weight := bundleWeight{den: 1}
	for _, stack := range items {
		if stack.IsEmpty() {
			continue
		}
		weight = weight.add(newBundleWeight(int64(stack.Count), int64(stack.MaxStack())))
	}
	return weight
}

// BundleInsert 把 source 中尽量多的物品存入收纳袋：与同类条目合并后放到内容
// 列表首项（原版 Mutable.add 的语义），返回更新后的收纳袋、剩余的 source 与
// 存入数量。
//
// source 为空、是收纳袋（拒绝嵌套）或收纳袋内容负载损坏时 ok=false 且不做修改。
// 容量已满时返回 moved=0 与 ok=true（调用方据此区分“放不下”与“无法存放”）。
func (s Stack) BundleInsert(source Stack) (bundle, rest Stack, moved int32, ok bool) {
	if source.IsEmpty() || source.IsBundle() {
		return s, source, 0, false
	}
	items, valid := s.BundleContents()
	if !valid {
		return s, source, 0, false
	}
	count := min(bundleContentsWeight(items).roomFor(bundleItemWeight(source)), source.Count)
	if count <= 0 {
		return s, source, 0, true
	}
	rest = source
	rest.Count -= count
	if rest.Count <= 0 {
		rest = Empty()
	}
	stored := source
	stored.Count = count
	for i, existing := range items {
		if !existing.SameKind(stored) {
			continue
		}
		stored.Count += existing.Count
		items = slices.Delete(items, i, i+1)
		break
	}
	items = append(items, Stack{})
	copy(items[1:], items)
	items[0] = stored
	return s.WithBundleContents(items), rest, count, true
}

// BundleTakeAt 取出收纳袋内容列表第 index 条（选中条目）的一件物品。
// 下标 0 是“最后存入”的条目（原版 Mutable.add 把新条目插到列表首位）。
// 越界、空条目或内容负载损坏时 ok=false 且不做修改。
//
// 原版选中条目由 ServerboundSelectBundleItemPacket 驱动；本函数只提供下标
// 语义，选中状态由服务器保存（见 Server.handleSelectBundleItem）。
func (s Stack) BundleTakeAt(index int) (bundle, taken Stack, ok bool) {
	items, valid := s.BundleContents()
	if !valid || index < 0 || index >= len(items) {
		return s, Empty(), false
	}
	last := items[index]
	if last.IsEmpty() {
		return s, Empty(), false
	}
	taken = last
	taken.Count = 1
	if last.Count > 1 {
		last.Count--
		items[index] = last
	} else {
		items = slices.Delete(items, index, index+1)
	}
	return s.WithBundleContents(items), taken, true
}

// BundleTake 取出收纳袋中“最后存入”的一件物品（内容列表首项的一件）。
// 收纳袋为空或内容负载损坏时 ok=false 且不做修改。
func (s Stack) BundleTake() (bundle, taken Stack, ok bool) {
	return s.BundleTakeAt(0)
}

// OminousBottleAmplifier 返回不祥之瓶的不祥之兆等级。组件缺失时按 0 处理
// （对应不祥之兆 I）；组件负载损坏时返回 ok=false，调用方应回退到 0，而不是
// 把任意字节当成有效等级。
// WithOminousBottleAmplifier 设置不祥之瓶的等级（0..4）；越界时移除组件。
func (s Stack) WithOminousBottleAmplifier(amplifier int32) Stack {
	if amplifier < 0 || amplifier > 4 {
		return s.WithoutComponent(ComponentOminousBottleAmplifier)
	}
	return s.withOwnedComponent(ComponentOminousBottleAmplifier, []byte{byte(amplifier)})
}

func (s Stack) OminousBottleAmplifier() (int32, bool) {
	payload, present := s.Component(ComponentOminousBottleAmplifier)
	if !present {
		return 0, true
	}
	if len(payload) == 1 && payload[0] <= 4 {
		return int32(payload[0]), true
	}
	value, n, err := protocol.DecodeVarInt(payload)
	if err != nil || n != len(payload) || value < 0 || value > 4 {
		return 0, false
	}
	return value, true
}
