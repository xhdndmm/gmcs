//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package item

import (
	"slices"
	"unicode/utf8"

	"gmcs/internal/protocol"
)

// ComponentProfile 是 minecraft:profile 数据组件（1.21.11 data_component_type ID 68）。
// 负载为 ResolvableProfile.STREAM_CODEC：either(GameProfile, Partial) + PlayerSkin.Patch。
const ComponentProfile = 68

// ProfileProperty 是玩家皮肤属性（GAME_PROFILE_PROPERTIES 的单个条目）。
type ProfileProperty struct {
	Name      string
	Value     string
	Signature string
}

// PlayerProfile 是物品上的可解析玩家档案。完整档案同时带 Name 与 UUID；
// 仅名称/仅 UUID/仅属性时按 Partial 编码。
type PlayerProfile struct {
	Name       string
	UUID       [16]byte
	Properties []ProfileProperty
}

// maxProfileProperties 是原版 ResolvableProfile 的属性列表上限。
const maxProfileProperties = 16

func profileTextValid(s string) bool {
	if !utf8.ValidString(s) {
		return false
	}
	for _, r := range s {
		if r < 0x20 || r == 0x7f {
			return false
		}
	}
	return true
}

func profilePropertyValid(property ProfileProperty) bool {
	return property.Name != "" && property.Value != "" &&
		len(property.Name) <= 64 && len(property.Value) <= 32767 &&
		len(property.Signature) <= 1024 &&
		profileTextValid(property.Name) && profileTextValid(property.Value) && profileTextValid(property.Signature)
}

func varIntSize(v int) int {
	switch {
	case v < 1<<7:
		return 1
	case v < 1<<14:
		return 2
	case v < 1<<21:
		return 3
	case v < 1<<28:
		return 4
	default:
		return 5
	}
}

// AppendProfilePayload 按 ResolvableProfile.STREAM_CODEC 编码档案组件负载。
// 与服务器 Mannequin profile 编码保持一致：name 与 UUID 同时存在时写完整
// GameProfile，否则写 Partial；PlayerSkin.Patch 四个可选字段全部缺失。
func AppendProfilePayload(dst []byte, profile PlayerProfile) []byte {
	name := profile.Name
	if len(name) > 16 {
		cut := 16
		for cut > 0 && !utf8.ValidString(name[:cut]) {
			cut--
		}
		name = name[:cut]
	}
	var validIdx [maxProfileProperties]uint8
	validCount := 0
	limit := len(profile.Properties)
	if limit > maxProfileProperties {
		limit = maxProfileProperties
	}
	// Estimate payload bytes to avoid repeated buffer growth.
	hasUUID := profile.UUID != ([16]byte{})
	full := name != "" && hasUUID
	size := 1 + 4 + 1 // patch(4) + full/partial flag(1) + validCount varint(1, max 16)
	if full {
		size += 16 + 1 + len(name)
	} else {
		size += 2
		if name != "" {
			size += 1 + len(name)
		}
		if hasUUID {
			size += 16
		}
	}
	for i := 0; i < limit; i++ {
		property := profile.Properties[i]
		if !profilePropertyValid(property) {
			continue
		}
		validIdx[validCount] = uint8(i)
		validCount++
		size += varIntSize(len(property.Name)) + len(property.Name) +
			varIntSize(len(property.Value)) + len(property.Value) + 1
		if property.Signature != "" {
			size += varIntSize(len(property.Signature)) + len(property.Signature)
		}
	}
	dst = slices.Grow(dst, size)
	dst = protocol.AppendBool(dst, full)
	if full {
		dst = append(dst, profile.UUID[:]...)
		dst = protocol.AppendString(dst, name)
	} else {
		dst = protocol.AppendBool(dst, name != "")
		if name != "" {
			dst = protocol.AppendString(dst, name)
		}
		dst = protocol.AppendBool(dst, hasUUID)
		if hasUUID {
			dst = append(dst, profile.UUID[:]...)
		}
	}
	dst = protocol.AppendVarInt(dst, int32(validCount))
	for i := 0; i < validCount; i++ {
		property := profile.Properties[validIdx[i]]
		dst = protocol.AppendString(dst, property.Name)
		dst = protocol.AppendString(dst, property.Value)
		signed := property.Signature != ""
		dst = protocol.AppendBool(dst, signed)
		if signed {
			dst = protocol.AppendString(dst, property.Signature)
		}
	}
	// PlayerSkin.Patch body/cape/elytra/model 全部 absent。
	return append(dst, 0, 0, 0, 0)
}

func r1801ReadProfileBool(payload []byte, offset int) (bool, int, bool) {
	if offset >= len(payload) {
		return false, offset, false
	}
	value := payload[offset]
	if value > 1 {
		return false, offset, false
	}
	return value == 1, offset + 1, true
}

func r1801ReadProfileString(payload []byte, offset int) (string, int, bool) {
	value, next, err := readString(payload, offset)
	if err != nil || !profileTextValid(value) {
		return "", offset, false
	}
	return value, next, true
}

func r1801ReadProfileProps(payload []byte, offset int) ([]ProfileProperty, int, bool) {
	count, next, err := readVarInt(payload, offset)
	if err != nil || count < 0 || count > maxProfileProperties {
		return nil, offset, false
	}
	offset = next
	if count == 0 {
		return []ProfileProperty{}, offset, true
	}
	properties := make([]ProfileProperty, count)
	for i := int32(0); i < count; i++ {
		name, ok := "", false
		name, offset, ok = r1801ReadProfileString(payload, offset)
		if !ok || name == "" || len(name) > 64 {
			return nil, offset, false
		}
		var value string
		value, offset, ok = r1801ReadProfileString(payload, offset)
		if !ok || value == "" || len(value) > 32767 {
			return nil, offset, false
		}
		var signed bool
		signed, offset, ok = r1801ReadProfileBool(payload, offset)
		if !ok {
			return nil, offset, false
		}
		signature := ""
		if signed {
			signature, offset, ok = r1801ReadProfileString(payload, offset)
			if !ok || len(signature) > 1024 {
				return nil, offset, false
			}
		}
		properties[i] = ProfileProperty{Name: name, Value: value, Signature: signature}
	}
	return properties, offset, true
}

// ParseProfilePayload 解析 ResolvableProfile 负载；格式非法或尾部有多余字节
// 时返回 ok=false。
func ParseProfilePayload(payload []byte) (PlayerProfile, bool) {
	var profile PlayerProfile
	full, offset, ok := r1801ReadProfileBool(payload, 0)
	if !ok {
		return profile, false
	}
	if full {
		if offset+16 > len(payload) {
			return profile, false
		}
		copy(profile.UUID[:], payload[offset:offset+16])
		offset += 16
		var name string
		name, offset, ok = r1801ReadProfileString(payload, offset)
		if !ok || len(name) > 16 {
			return profile, false
		}
		profile.Name = name
	} else {
		var hasName bool
		hasName, offset, ok = r1801ReadProfileBool(payload, offset)
		if !ok {
			return profile, false
		}
		if hasName {
			var name string
			name, offset, ok = r1801ReadProfileString(payload, offset)
			if !ok || len(name) > 16 {
				return profile, false
			}
			profile.Name = name
		}
		var hasUUID bool
		hasUUID, offset, ok = r1801ReadProfileBool(payload, offset)
		if !ok {
			return profile, false
		}
		if hasUUID {
			if offset+16 > len(payload) {
				return profile, false
			}
			copy(profile.UUID[:], payload[offset:offset+16])
			offset += 16
		}
	}
	var properties []ProfileProperty
	properties, offset, ok = r1801ReadProfileProps(payload, offset)
	if !ok {
		return profile, false
	}
	profile.Properties = properties
	// PlayerSkin.Patch：四个 optional<ResourceLocation>；只接受缺省（false）
	// 或合法且长度受限的字符串，避免损坏负载导致后续解析错位或内存放大。
	const maxSkinPatchResourceLen = 256
	for i := 0; i < 4; i++ {
		var present bool
		present, offset, ok = r1801ReadProfileBool(payload, offset)
		if !ok {
			return profile, false
		}
		if present {
			var res string
			res, offset, ok = r1801ReadProfileString(payload, offset)
			if !ok || len(res) > maxSkinPatchResourceLen {
				return profile, false
			}
		}
	}
	if offset != len(payload) {
		return profile, false
	}
	return profile, true
}

// PlayerProfile 解析 minecraft:profile 组件；组件缺失时返回零值、present=false、
// ok=true；负载损坏时 ok=false。
func (s Stack) PlayerProfile() (profile PlayerProfile, present, ok bool) {
	payload, exists := s.Component(ComponentProfile)
	if !exists {
		return PlayerProfile{}, false, true
	}
	parsed, valid := ParseProfilePayload(payload)
	if !valid {
		return PlayerProfile{}, true, false
	}
	return parsed, true, true
}

// WithPlayerProfile 返回带指定 minecraft:profile 组件的副本。
func (s Stack) WithPlayerProfile(profile PlayerProfile) Stack {
	return s.WithComponent(ComponentProfile, AppendProfilePayload(nil, profile))
}
