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
// 成书内容、地图、染色、烟花、可疑炖菜）。解析失败一律返回 ok=false，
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
