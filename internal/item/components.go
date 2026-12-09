//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package item

import (
	"fmt"

	"gmcs/internal/protocol"
	"gmcs/internal/registry"
)

// 常用数据组件的语义访问器。
//
// 这些组件不设专用 Stack 字段，而是以原始网络负载保存在 Stack.Components 中；
// 本文件按 1.21.11 的 StreamCodec 定义解析/重建需要修改的字段（旗帜图案、
// 成书内容、地图、染色、烟花、可疑炖菜、容器内容）。解析失败一律返回 ok=false，
// 调用方不得把损坏组件当成空组件覆盖。

// 数据组件类型 ID（reports/registries.json，1.21.11）。
const (
	ComponentDyedColor            = 42
	ComponentMapID                = 44
	ComponentMapPostProcessing    = 46
	ComponentSuspiciousStewEffect = 51
	ComponentWrittenBookContent   = 53
	ComponentFireworkExplosion    = 66
	ComponentFireworks            = 67
	ComponentBannerPatterns       = 70
	ComponentBaseColor            = 71
	// ComponentContainer 是容器类物品（潜影盒/收纳袋）的嵌套物品列表。
	ComponentContainer = 73
	// ComponentLodestoneTracker 是指南针的目标（minecraft:lodestone_tracker：
	// 可选 GlobalPos + tracked），回溯指南针靠它指向死亡点。
	ComponentLodestoneTracker = 65
)

// BannerLayer 是一层旗帜图案（图案注册名 + 染料颜色 ID 0–15）。
type BannerLayer struct {
	Pattern string
	Color   int32
}

// bannerLayerCount 返回旗帜图案层数；组件缺失时为 0，损坏时 ok=false。
func (s Stack) BannerLayerCount() (count int32, ok bool) {
	payload, present := s.Component(ComponentBannerPatterns)
	if !present {
		return 0, true
	}
	n, offset, err := readVarInt(payload, 0)
	if err != nil || n < 0 {
		return 0, false
	}
	for i := int32(0); i < n; i++ {
		if _, offset, err = readVarInt(payload, offset); err != nil {
			return 0, false
		}
		if _, offset, err = readVarInt(payload, offset); err != nil {
			return 0, false
		}
	}
	if offset != len(payload) {
		return 0, false
	}
	return n, true
}

// BannerLayers 解析旗帜图案组件；组件缺失时返回空切片与 ok=true。
func (s Stack) BannerLayers() ([]BannerLayer, bool) {
	payload, present := s.Component(ComponentBannerPatterns)
	if !present {
		return nil, true
	}
	count, offset, err := readVarInt(payload, 0)
	if err != nil || count < 0 || count > 64 {
		return nil, false
	}
	names := registry.SyncEntryNames("minecraft:banner_pattern")
	layers := make([]BannerLayer, 0, count)
	for i := int32(0); i < count; i++ {
		holder, next, err := readVarInt(payload, offset)
		if err != nil || holder <= 0 {
			return nil, false
		}
		offset = next
		color, next, err := readVarInt(payload, offset)
		if err != nil || color < 0 || color > 15 {
			return nil, false
		}
		offset = next
		id := holder - 1
		if int(id) >= len(names) {
			return nil, false
		}
		layers = append(layers, BannerLayer{Pattern: names[id], Color: color})
	}
	if offset != len(payload) {
		return nil, false
	}
	return layers, true
}

// WithBannerLayers 返回带有指定旗帜图案的副本（空切片移除组件）。
func (s Stack) WithBannerLayers(layers []BannerLayer) Stack {
	if len(layers) == 0 {
		return s.WithoutComponent(ComponentBannerPatterns)
	}
	dst := protocol.AppendVarInt(nil, int32(len(layers)))
	for _, layer := range layers {
		id, ok := registry.SyncEntryID("minecraft:banner_pattern", layer.Pattern)
		if !ok || layer.Color < 0 || layer.Color > 15 {
			return s.WithComponent(ComponentBannerPatterns, dst)
		}
		dst = protocol.AppendVarInt(dst, id+1) // inline Holder：注册表 ID + 1
		dst = protocol.AppendVarInt(dst, layer.Color)
	}
	return s.WithComponent(ComponentBannerPatterns, dst)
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
func (s Stack) WithBaseColor(color int32) Stack {
	if color < 0 || color > 15 {
		return s.WithoutComponent(ComponentBaseColor)
	}
	return s.WithComponent(ComponentBaseColor, protocol.AppendVarInt(nil, color))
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
	if err != nil || pages < 0 || pages > 100 {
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
	if _, _, err := writtenBookPrefix(payload); err != nil {
		return s, false
	}
	genStart, err := writtenBookGenerationOffset(payload)
	if err != nil {
		return s, false
	}
	_, genEnd, err := readVarInt(payload, genStart)
	if err != nil {
		return s, false
	}
	rebuilt := make([]byte, 0, len(payload)+2)
	rebuilt = append(rebuilt, payload[:genStart]...)
	rebuilt = protocol.AppendVarInt(rebuilt, gen)
	rebuilt = append(rebuilt, payload[genEnd:]...)
	return s.WithComponent(ComponentWrittenBookContent, rebuilt), true
}

// writtenBookGenerationOffset 返回代数 varint 的起始偏移。
func writtenBookGenerationOffset(payload []byte) (int, error) {
	_, offset, err := readFilterableString(payload, 0)
	if err != nil {
		return 0, err
	}
	if _, offset, err = readString(payload, offset); err != nil {
		return 0, err
	}
	return offset, nil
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
	return s.WithComponent(ComponentMapID, protocol.AppendVarInt(nil, id))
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
	return s.WithComponent(ComponentMapPostProcessing, protocol.AppendVarInt(nil, flag))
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
	dst := protocol.AppendBool(nil, tracker.HasTarget)
	if tracker.HasTarget {
		dst = protocol.AppendString(dst, tracker.Target.Dimension)
		dst = appendPackedBlockPos(dst, tracker.Target.X, tracker.Target.Y, tracker.Target.Z)
	}
	dst = protocol.AppendBool(dst, tracker.Tracked)
	return s.WithComponent(ComponentLodestoneTracker, dst)
}

// appendPackedBlockPos 追加原版 BlockPos.STREAM_CODEC 的打包坐标：
// x 26 位 | z 26 位 | y 12 位（BlockPos.asLong）。
func appendPackedBlockPos(dst []byte, x, y, z int32) []byte {
	packed := (uint64(x)&0x3FFFFFF)<<38 | (uint64(z)&0x3FFFFFF)<<12 | (uint64(y) & 0xFFF)
	return protocol.AppendInt64(dst, int64(packed))
}

// readPackedBlockPos 解析打包方块坐标，按原版 BlockPos.getX/getY/getZ 展开。
func readPackedBlockPos(data []byte, offset int) (x, y, z int32, next int, ok bool) {
	packed, next, err := protocol.DecodeInt64(data, offset)
	if err != nil {
		return 0, 0, 0, offset, false
	}
	x = int32(packed >> 38)
	y = int32(packed << 52 >> 52)
	z = int32(packed << 26 >> 38)
	return x, y, z, next, true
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
	return s.WithComponent(ComponentDyedColor, payload)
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
	dst := protocol.AppendVarInt(nil, int32(len(effects)))
	for _, effect := range effects {
		dst = protocol.AppendVarInt(dst, effect.Effect)
		dst = protocol.AppendVarInt(dst, effect.Duration)
	}
	return s.WithComponent(ComponentSuspiciousStewEffect, dst)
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

// fireworksPayload 追加一个爆炸的负载。
func appendFireworkExplosion(dst []byte, explosion FireworkExplosion) []byte {
	dst = protocol.AppendVarInt(dst, explosion.Shape)
	for _, colors := range [][]int32{explosion.Colors, explosion.FadeColors} {
		dst = protocol.AppendVarInt(dst, int32(len(colors)))
		for _, color := range colors {
			dst = append(dst, byte(uint32(color)>>24), byte(uint32(color)>>16), byte(uint32(color)>>8), byte(uint32(color)))
		}
	}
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

// WithFireworkExplosion 设置烟花之星的爆炸组件。
func (s Stack) WithFireworkExplosion(explosion FireworkExplosion) Stack {
	return s.WithComponent(ComponentFireworkExplosion, appendFireworkExplosion(nil, explosion))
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
	dst := protocol.AppendVarInt(nil, rocket.Flight)
	dst = protocol.AppendVarInt(dst, int32(len(rocket.Explosions)))
	for _, explosion := range rocket.Explosions {
		dst = appendFireworkExplosion(dst, explosion)
	}
	return s.WithComponent(ComponentFireworks, dst)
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
		colors := make([]int32, 0, count)
		for i := int32(0); i < count; i++ {
			if offset+4 > len(payload) {
				return explosion, offset, fmt.Errorf("truncated firework color")
			}
			colors = append(colors, int32(uint32(payload[offset])<<24|uint32(payload[offset+1])<<16|uint32(payload[offset+2])<<8|uint32(payload[offset+3])))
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
	value, size, err := protocol.DecodeVarInt(data[offset:])
	if err != nil {
		return 0, offset, err
	}
	if offset+size > len(data) {
		return 0, offset, fmt.Errorf("truncated varint")
	}
	return value, offset + size, nil
}

// readString 读取一个 UTF-8 字符串（VarInt 长度前缀）。
func readString(data []byte, offset int) (string, int, error) {
	length, offset, err := readVarInt(data, offset)
	if err != nil {
		return "", offset, err
	}
	if length < 0 || int(length) > len(data)-offset {
		return "", offset, fmt.Errorf("string length out of range")
	}
	return string(data[offset : offset+int(length)]), offset + int(length), nil
}

// readFilterableString 读取 Filterable<String>，返回原始字符串。
func readFilterableString(data []byte, offset int) (string, int, error) {
	raw, offset, err := readString(data, offset)
	if err != nil {
		return "", offset, err
	}
	if offset >= len(data) {
		return "", offset, fmt.Errorf("truncated filterable flag")
	}
	filtered := data[offset]
	offset++
	if filtered > 1 {
		return "", offset, fmt.Errorf("invalid filterable flag")
	}
	if filtered == 1 {
		if _, offset, err = readString(data, offset); err != nil {
			return "", offset, err
		}
	}
	return raw, offset, nil
}

// maxContainerSlots 是 container 组件的槽位上限（原版 ItemContainerContents.MAX_SIZE）。
const maxContainerSlots = 256

// maxContainerDepth 限制嵌套 container（潜影盒里放潜影盒）的解析深度，
// 避免恶意负载造成无界递归。
const maxContainerDepth = 8

// ContainerContents 解析 container 组件（潜影盒/收纳袋的嵌套物品列表）。
// 列表位置即容器槽位（空槽为 count=0 的空堆栈）；组件缺失时返回 nil 与
// ok=true，负载损坏或超出上限时 ok=false（调用方不得当成空容器覆盖）。
func (s Stack) ContainerContents() ([]Stack, bool) {
	payload, present := s.Component(ComponentContainer)
	if !present {
		return nil, true
	}
	return readContainerContents(payload, 0)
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
	filled := false
	for _, slot := range slots {
		if !slot.IsEmpty() {
			filled = true
			break
		}
	}
	if !filled {
		return s.WithoutComponent(ComponentContainer)
	}
	dst := protocol.AppendVarInt(nil, int32(len(slots)))
	for _, slot := range slots {
		dst = appendNestedStack(dst, slot.normalizeTypedComponents())
	}
	return s.WithComponent(ComponentContainer, dst)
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
	ids := s.componentIDs()
	dst = protocol.AppendVarInt(dst, int32(len(ids)))
	for _, id := range ids {
		dst = s.appendComponent(dst, id)
	}
	// 本服务器不写移除列表（与 AppendSlot 一致）。
	return protocol.AppendVarInt(dst, 0)
}

// normalizeTypedComponents 返回把原始负载形式、但能用专用字段表达的组件
// （damage/repair_cost/enchantments/potion_contents/trim/custom_name）
// 转成专用字段的副本。无法转换的负载（如复合文本组件的 custom_name）
// 保留原始负载不变，不静默丢弃。
func (s Stack) normalizeTypedComponents() Stack {
	if len(s.Components) == 0 {
		return s
	}
	clone := s
	kept := make([]RawComponent, 0, len(s.Components))
	for _, entry := range s.Components {
		converted, ok := clone.withTypedComponent(entry.ID, entry.Data)
		if ok {
			clone = converted
			continue
		}
		kept = append(kept, entry)
	}
	if len(kept) == len(s.Components) {
		return clone
	}
	clone.Components = normalizeComponents(kept)
	return clone
}

// withTypedComponent 把 id 的负载写入 stack 的专用字段。专用字段已有值时保持
// 不变（item.go 的写出规则以专用字段为准），无法表达时 ok=false（调用方保留
// 原始负载）。
func (s Stack) withTypedComponent(id int32, payload []byte) (Stack, bool) {
	switch id {
	case damageComponentID:
		value, ok := readNonNegativeVarInt(payload)
		if !ok {
			return s, false
		}
		if s.Damage == 0 {
			s.Damage = value
		}
		return s, true
	case repairCostComponentID:
		value, ok := readNonNegativeVarInt(payload)
		if !ok {
			return s, false
		}
		if s.RepairCost == 0 {
			s.RepairCost = value
		}
		return s, true
	case enchantmentsComponentID, storedEnchantmentsComponentID:
		entries, ok := readEnchantmentEntries(payload)
		if !ok {
			return s, false
		}
		if len(s.Enchantments) == 0 {
			s.Enchantments = entries
		}
		return s, true
	case trimComponentID:
		material, pattern, ok := readTrimHolders(payload)
		if !ok {
			return s, false
		}
		if s.TrimMaterial == "" && s.TrimPattern == "" {
			s.TrimMaterial, s.TrimPattern = material, pattern
		}
		return s, true
	case potionContentsComponentID:
		potionID, ok := readPotionContentsID(payload)
		if !ok {
			return s, false
		}
		if s.PotionID == 0 && potionID >= 0 {
			s.PotionID = potionID + 1
		}
		return s, true
	case customNameComponentID:
		name, ok := readPlainNBTString(payload)
		if !ok {
			return s, false
		}
		if s.CustomName == "" {
			s.CustomName = name
		}
		return s, true
	}
	return s, false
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
	if 3+length != len(payload) {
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
func readNestedStack(payload []byte, offset, depth int) (Stack, int, error) {
	count, offset, err := readVarInt(payload, offset)
	if err != nil {
		return Stack{}, offset, err
	}
	if count <= 0 {
		return Stack{}, offset, nil // 空槽
	}
	itemID, offset, err := readVarInt(payload, offset)
	if err != nil {
		return Stack{}, offset, err
	}
	added, offset, err := readVarInt(payload, offset)
	if err != nil || added < 0 || added > maxContainerSlots {
		return Stack{}, offset, fmt.Errorf("invalid nested component count")
	}
	stack := Stack{ItemID: itemID, Count: count}
	for i := int32(0); i < added; i++ {
		id, next, err := readVarInt(payload, offset)
		if err != nil {
			return Stack{}, offset, err
		}
		offset = next
		start := offset
		end, err := protocol.DecodeComponentPayload(payload, offset, id)
		if err != nil || end <= start || end > len(payload) {
			return Stack{}, offset, fmt.Errorf("invalid nested component %d", id)
		}
		offset = end
		if id == ComponentContainer {
			if _, ok := readContainerContents(payload[start:end], depth+1); !ok {
				return Stack{}, offset, fmt.Errorf("invalid nested container")
			}
		}
		if converted, ok := stack.withTypedComponent(id, payload[start:end]); ok {
			stack = converted
			continue
		}
		stack = stack.WithComponent(id, payload[start:end])
	}
	removed, offset, err := readVarInt(payload, offset)
	if err != nil {
		return Stack{}, offset, err
	}
	// 本服务器从不写出移除列表；出现时拒绝而不是忽略（否则组件语义会悄悄改变）。
	if removed != 0 {
		return Stack{}, offset, fmt.Errorf("unsupported nested removed components")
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
