//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package item

import (
	"slices"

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

func profilePropertyValid(property ProfileProperty) bool {
	return property.Name != "" && property.Value != "" &&
		len(property.Name) <= 64 && len(property.Value) <= 32767 &&
		len(property.Signature) <= 1024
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
		name = name[:16]
	}
	var validIdx [maxProfileProperties]uint8
	validCount := 0
	limit := len(profile.Properties)
	if limit > maxProfileProperties {
		limit = maxProfileProperties
	}
	// Estimate payload bytes to avoid repeated buffer growth.
	size := 1 + 4 + varIntSize(limit)
	full := name != "" && profile.UUID != ([16]byte{})
	if full {
		size += 16 + 1 + len(name)
	} else {
		size += 2
		if name != "" {
			size += 1 + len(name)
		}
		if profile.UUID != ([16]byte{}) {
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
		hasUUID := profile.UUID != ([16]byte{})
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

// ParseProfilePayload 解析 ResolvableProfile 负载；格式非法或尾部有多余字节
// 时返回 ok=false。
func ParseProfilePayload(payload []byte) (PlayerProfile, bool) {
	var profile PlayerProfile
	offset := 0
	readBool := func() (bool, bool) {
		if offset >= len(payload) {
			return false, false
		}
		value := payload[offset]
		if value > 1 {
			return false, false
		}
		offset++
		return value == 1, true
	}
	readString := func() (string, bool) {
		value, next, err := readString(payload, offset)
		if err != nil {
			return "", false
		}
		offset = next
		return value, true
	}
	readProps := func() ([]ProfileProperty, bool) {
		count, next, err := readVarInt(payload, offset)
		if err != nil || count < 0 || count > maxProfileProperties {
			return nil, false
		}
		offset = next
		properties := make([]ProfileProperty, 0, count)
		for i := int32(0); i < count; i++ {
			name, ok := readString()
			if !ok || name == "" || len(name) > 64 {
				return nil, false
			}
			value, ok := readString()
			if !ok || value == "" || len(value) > 32767 {
				return nil, false
			}
			signed, ok := readBool()
			if !ok {
				return nil, false
			}
			signature := ""
			if signed {
				signature, ok = readString()
				if !ok || len(signature) > 1024 {
					return nil, false
				}
			}
			properties = append(properties, ProfileProperty{Name: name, Value: value, Signature: signature})
		}
		return properties, true
	}
	full, ok := readBool()
	if !ok {
		return profile, false
	}
	if full {
		if offset+16 > len(payload) {
			return profile, false
		}
		copy(profile.UUID[:], payload[offset:offset+16])
		offset += 16
		name, ok := readString()
		if !ok || len(name) > 16 {
			return profile, false
		}
		profile.Name = name
	} else {
		hasName, ok := readBool()
		if !ok {
			return profile, false
		}
		if hasName {
			name, ok := readString()
			if !ok || len(name) > 16 {
				return profile, false
			}
			profile.Name = name
		}
		hasUUID, ok := readBool()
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
	properties, ok := readProps()
	if !ok {
		return profile, false
	}
	profile.Properties = properties
	// PlayerSkin.Patch：四个 optional<ResourceLocation>；只接受缺省（false）
	// 或合法且长度受限的字符串，避免损坏负载导致后续解析错位或内存放大。
	const maxSkinPatchResourceLen = 256
	for i := 0; i < 4; i++ {
		present, ok := readBool()
		if !ok {
			return profile, false
		}
		if present {
			res, ok := readString()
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
