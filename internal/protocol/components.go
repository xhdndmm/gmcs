//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package protocol

import (
	"fmt"
	"unicode/utf8"
)

// 数据组件网络编解码（仅覆盖服务器需要理解或原样转发的组件）。
//
// 未列出的组件一律返回错误：协议层宁可拒绝带未知组件的创造模式物品，
// 也不静默丢弃（否则物品会降级成默认组件，例如附魔丢失）。
// 组件负载格式均对照 1.21.11 反编译的 StreamCodec 定义。

// data component ID（reports/registries.json 的 minecraft:data_component_type）。
const (
	// 1.21.11 武器与使用行为数据组件 ID（minecraft:data_component_type）。
	componentUseEffects           = 5
	componentMinimumAttackCharge  = 7
	componentDamageType           = 8
	componentAttackRange          = 30
	componentPiercingWeapon       = 38
	componentKineticWeapon        = 39
	componentSwingAnimation       = 40
	componentIntangibleProjectile = 22
	// componentCustomModelData 是 minecraft:custom_model_data（四个列表）。
	componentCustomModelData      = 17
	componentDyedColor            = 42
	componentMapID                = 44
	componentMapPostProcessing    = 46
	componentSuspiciousStewEffect = 51
	componentWrittenBookContent   = 53
	componentFireworkExplosion    = 66
	componentFireworks            = 67
	componentProfile              = 68
	componentPotDecorations       = 72
	componentBannerPatterns       = 70
	componentBaseColor            = 71
	componentContainer            = 73
	// componentBundleContents 是收纳袋内容组件（BundleContents）。
	// 注意：收纳袋不使用 minecraft:container（73），两者负载结构相同但语义不同。
	componentBundleContents = 48
	// componentChargedProjectiles 是弩已装填弹射物组件（ID 47）。
	componentChargedProjectiles = 47
	// componentInstrument 是山羊角的 instrument 组件（Holder<Instrument>）。
	componentInstrument = 59
	// componentLodestoneTracker 是指南针目标组件（可选 GlobalPos + tracked），
	// 回溯指南针（minecraft:recovery_compass）靠它指向死亡点。
	componentLodestoneTracker = 65
)

// RawComponent 是一个数据组件的原始网络负载（不含组件 ID）。
type RawComponent struct {
	ID   int32
	Data []byte
}

// maxComponentListSize 限制组件内集合长度，避免恶意长度造成超大分配。
const (
	maxComponentListSize     = 1 << 16
	maxComponentNestingDepth = 8
	maxComponentTotalNodes   = 4096
)

// skipStringAtUTF8 validates VarInt length + UTF-8 without allocating a Go string.
func skipStringAtUTF8(data []byte, offset int) (int, error) {
	if offset < 0 || offset > len(data) {
		return offset, fmt.Errorf("string offset out of range")
	}
	var length int32
	var size int
	if offset < len(data) && data[offset] < 0x80 {
		length = int32(data[offset])
		size = 1
	} else {
		var err error
		length, size, err = DecodeVarInt(data[offset:])
		if err != nil {
			return offset, err
		}
	}
	if length < 0 || int(length) > len(data)-offset-size {
		return offset, fmt.Errorf("string length out of range")
	}
	start := offset + size
	end := start + int(length)
	if !utf8.Valid(data[start:end]) {
		return offset, fmt.Errorf("string is not valid UTF-8")
	}
	return end, nil
}

func r2301ReadVarIntAt(packet []byte, offset int) (int32, int, error) {
	if offset >= 0 && offset < len(packet) && packet[offset] < 0x80 {
		return int32(packet[offset]), offset + 1, nil
	}
	return decodeVarIntAt(packet, offset)
}

// decodeComponentPayload 解析一个组件负载并返回结束偏移。当前只解析
// 能够安全跳过的组件；其他组件返回 errorUnsupportedComponent。
func decodeComponentPayload(packet []byte, offset int, id int32) (int, error) {
	switch id {
	case 3, 19, componentMapID, componentMapPostProcessing, componentBaseColor:
		_, next, err := r2301ReadVarIntAt(packet, offset)
		return next, err
	case 54: // trim：material Holder + pattern Holder
		_, next, err := r2301ReadVarIntAt(packet, offset)
		if err != nil {
			return offset, err
		}
		_, end, err := r2301ReadVarIntAt(packet, next)
		return end, err
	case componentDyedColor, componentMinimumAttackCharge:
		if offset+4 > len(packet) {
			return offset, fmt.Errorf("truncated component %d", id)
		}
		return offset + 4, nil
	case componentAttackRange:
		if offset+24 > len(packet) {
			return offset, fmt.Errorf("truncated attack_range")
		}
		return offset + 24, nil
	case componentIntangibleProjectile:
		return offset, nil
	case potionContentsComponentID:
		_, next, err := decodePotionContents(packet, offset)
		return next, err
	case 74: // block_state：map<String, String>
		count, next, err := r2301ReadVarIntAt(packet, offset)
		if err != nil {
			return next, err
		}
		if count < 0 || count > 128 {
			return next, fmt.Errorf("invalid block state property count %d", count)
		}
		offset = next
		for i := int32(0); i < count; i++ {
			if offset, err = skipStringAtUTF8(packet, offset); err != nil {
				return offset, err
			}
			if offset, err = skipStringAtUTF8(packet, offset); err != nil {
				return offset, err
			}
		}
		return offset, nil
	case componentLodestoneTracker:
		if offset >= len(packet) || packet[offset] > 1 {
			return offset, fmt.Errorf("invalid lodestone tracker target flag")
		}
		if packet[offset] == 1 {
			offset++
			next, err := skipStringAtUTF8(packet, offset)
			if err != nil {
				return offset, err
			}
			offset = next
			if offset+8 > len(packet) {
				return offset, fmt.Errorf("truncated lodestone tracker position")
			}
			offset += 8
		} else {
			offset++
		}
		if offset >= len(packet) || packet[offset] > 1 {
			return offset, fmt.Errorf("invalid lodestone tracker tracked flag")
		}
		return offset + 1, nil
	case componentCustomModelData:
		return decodeCustomModelData(packet, offset)
	}
	nodes := 0
	nbtBudget := maxNBTSkipNodes
	return decodeComponentPayloadDepth(packet, offset, id, 0, &nodes, &nbtBudget)
}

func decodeComponentPayloadDepth(packet []byte, offset int, id int32, depth int, nodes *int, nbtBudget *int) (int, error) {
	if depth > maxComponentNestingDepth {
		return offset, fmt.Errorf("component nesting depth %d exceeds limit %d", depth, maxComponentNestingDepth)
	}
	*nodes++
	if *nodes > maxComponentTotalNodes {
		return offset, fmt.Errorf("component node count exceeds limit %d", maxComponentTotalNodes)
	}
	switch id {
	case 3, 19: // damage / repair_cost：单个 VarInt
		_, next, err := r2301ReadVarIntAt(packet, offset)
		return next, err
	case 6: // custom_name：网络 NBT 文本组件
		return skipNBTWithBudget(packet, offset, nbtBudget)
	case 13, 41: // enchantments / stored_enchantments：map<Holder, VarInt>
		count, offset, err := r2301ReadVarIntAt(packet, offset)
		if err != nil {
			return offset, err
		}
		if count < 0 || count > maxComponentListSize {
			return offset, fmt.Errorf("invalid enchantment count %d", count)
		}
		for i := int32(0); i < count; i++ {
			if _, offset, err = r2301ReadVarIntAt(packet, offset); err != nil {
				return offset, err
			}
			if _, offset, err = r2301ReadVarIntAt(packet, offset); err != nil {
				return offset, err
			}
		}
		return offset, nil
	case 54: // trim：material Holder + pattern Holder
		_, next, err := r2301ReadVarIntAt(packet, offset)
		if err != nil {
			return offset, err
		}
		_, end, err := r2301ReadVarIntAt(packet, next)
		return end, err
	case potionContentsComponentID:
		_, next, err := decodePotionContents(packet, offset)
		return next, err
	case componentCustomModelData:
		return decodeCustomModelData(packet, offset)
	case componentDyedColor:
		if offset+4 > len(packet) {
			return offset, fmt.Errorf("truncated dyed_color")
		}
		return offset + 4, nil
	case componentMapID, componentMapPostProcessing, componentBaseColor:
		_, next, err := r2301ReadVarIntAt(packet, offset)
		return next, err
	case componentBannerPatterns:
		count, offset, err := r2301ReadVarIntAt(packet, offset)
		if err != nil {
			return offset, err
		}
		if count < 0 || count > maxComponentListSize {
			return offset, fmt.Errorf("invalid banner pattern count %d", count)
		}
		for i := int32(0); i < count; i++ {
			holder, next, err := r2301ReadVarIntAt(packet, offset)
			if err != nil {
				return offset, err
			}
			offset = next
			// Holder<BannerPattern> 为 inline holder：0 表示内联值，服务器不支持
			// 内联注册表（客户端不会在内联模式发送已知图案），拒绝而不是误解析。
			if holder <= 0 {
				return offset, errUnsupportedComponents
			}
			if _, next, err := r2301ReadVarIntAt(packet, offset); err != nil {
				return offset, err
			} else {
				offset = next
			}
		}
		return offset, nil
	case componentSuspiciousStewEffect:
		count, offset, err := r2301ReadVarIntAt(packet, offset)
		if err != nil {
			return offset, err
		}
		if count < 0 || count > maxComponentListSize {
			return offset, fmt.Errorf("invalid stew effect count %d", count)
		}
		for i := int32(0); i < count; i++ {
			if _, next, err := r2301ReadVarIntAt(packet, offset); err != nil {
				return offset, err
			} else {
				offset = next
			}
			if _, next, err := r2301ReadVarIntAt(packet, offset); err != nil {
				return offset, err
			} else {
				offset = next
			}
		}
		return offset, nil
	case componentWrittenBookContent:
		return decodeWrittenBookContent(packet, offset, nbtBudget)
	case componentPotDecorations:
		count, offset, err := r2301ReadVarIntAt(packet, offset)
		if err != nil {
			return offset, err
		}
		if count < 0 || count > 4 {
			return offset, fmt.Errorf("invalid pot decorations count %d", count)
		}
		for i := int32(0); i < count; i++ {
			if _, offset, err = r2301ReadVarIntAt(packet, offset); err != nil {
				return offset, err
			}
		}
		return offset, nil
	case componentFireworkExplosion:
		return decodeFireworkExplosion(packet, offset)
	case componentFireworks:
		flight, offset, err := r2301ReadVarIntAt(packet, offset)
		if err != nil {
			return offset, err
		}
		_ = flight
		count, offset, err := r2301ReadVarIntAt(packet, offset)
		if err != nil {
			return offset, err
		}
		if count < 0 || count > 256 {
			return offset, fmt.Errorf("invalid firework explosion count %d", count)
		}
		for i := int32(0); i < count; i++ {
			offset, err = decodeFireworkExplosion(packet, offset)
			if err != nil {
				return offset, err
			}
		}
		return offset, nil
	case componentChargedProjectiles, componentContainer:
		count, offset, err := r2301ReadVarIntAt(packet, offset)
		if err != nil {
			return offset, err
		}
		if count < 0 || count > 256 {
			return offset, fmt.Errorf("invalid container item count %d", count)
		}
		for i := int32(0); i < count; i++ {
			offset, err = skipItemStackPayloadDepth(packet, offset, depth+1, nodes, nbtBudget)
			if err != nil {
				return offset, err
			}
		}
		return offset, nil
	case 74: // block_state：map<String, String>
		count, offset, err := r2301ReadVarIntAt(packet, offset)
		if err != nil {
			return offset, err
		}
		if count < 0 || count > 128 {
			return offset, fmt.Errorf("invalid block state property count %d", count)
		}
		for i := int32(0); i < count; i++ {
			if offset, err = skipStringAtUTF8(packet, offset); err != nil {
				return offset, err
			}
			if offset, err = skipStringAtUTF8(packet, offset); err != nil {
				return offset, err
			}
		}
		return offset, nil
	case componentBundleContents:
		// 收纳袋内容（BundleContents 的 list codec）：VarInt 条目数 + 该数量个
		// 嵌套 ItemStack，与 container 组件的嵌套结构相同。条目上限 64 来自原版
		// 权重上限（最轻的单件权重为 1/64）。
		count, offset, err := r2301ReadVarIntAt(packet, offset)
		if err != nil {
			return offset, err
		}
		if count < 0 || count > 64 {
			return offset, fmt.Errorf("invalid bundle item count %d", count)
		}
		for i := int32(0); i < count; i++ {
			offset, err = skipItemStackPayloadDepth(packet, offset, depth+1, nodes, nbtBudget)
			if err != nil {
				return offset, err
			}
		}
		return offset, nil
	case componentInstrument:
		// Holder<Instrument>：VarInt 1（引用）+ VarInt（同步注册表 ID + 1）。
		// 首值 0 表示内联值（客户端不会发送内联 instrument），与
		// banner_patterns 的处理一致：拒绝而不是误解析。
		kind, offset, err := r2301ReadVarIntAt(packet, offset)
		if err != nil {
			return offset, err
		}
		if kind != 1 {
			return offset, errUnsupportedComponents
		}
		_, next, err := r2301ReadVarIntAt(packet, offset)
		return next, err
	case componentProfile:
		return decodeResolvableProfile(packet, offset)
	case 58: // block_entity_data：block_entity_type registry id + 网络 NBT compound
		_, next, err := r2301ReadVarIntAt(packet, offset)
		if err != nil {
			return offset, err
		}
		return skipNBTWithBudget(packet, next, nbtBudget)
	case componentLodestoneTracker:
		// LodestoneTracker.STREAM_CODEC：optional(GlobalPos) + bool tracked；
		// GlobalPos 为维度标识字符串 + 打包方块坐标 long。
		if offset >= len(packet) || packet[offset] > 1 {
			return offset, fmt.Errorf("invalid lodestone tracker target flag")
		}
		if packet[offset] == 1 {
			offset++
			next, err := skipStringAtUTF8(packet, offset)
			if err != nil {
				return offset, err
			}
			offset = next
			if offset+8 > len(packet) {
				return offset, fmt.Errorf("truncated lodestone tracker position")
			}
			offset += 8
		} else {
			offset++
		}
		if offset >= len(packet) || packet[offset] > 1 {
			return offset, fmt.Errorf("invalid lodestone tracker tracked flag")
		}
		return offset + 1, nil
	case componentUseEffects:
		// UseEffects.STREAM_CODEC: bool can_sprint + bool interact_vibrations + float32 speed_multiplier
		if offset+6 > len(packet) || packet[offset] > 1 || packet[offset+1] > 1 {
			return offset, fmt.Errorf("invalid use_effects payload")
		}
		return offset + 6, nil
	case componentIntangibleProjectile:
		// Unit.STREAM_CODEC：空负载（0 字节），标记多射弩次要弹射物不可拾取且不重复提示行。
		return offset, nil
	case componentMinimumAttackCharge:
		if offset+4 > len(packet) {
			return offset, fmt.Errorf("truncated minimum_attack_charge")
		}
		return offset + 4, nil
	case componentDamageType:
		// EitherHolder<DamageType>: bool(true=Holder VarInt, false=ResourceKey string)
		if offset >= len(packet) || packet[offset] > 1 {
			return offset, fmt.Errorf("invalid damage_type holder flag")
		}
		isHolder := packet[offset] == 1
		offset++
		if isHolder {
			_, next, err := r2301ReadVarIntAt(packet, offset)
			return next, err
		}
		return skipStringAtUTF8(packet, offset)
	case componentAttackRange:
		// AttackRange.STREAM_CODEC: 6 * float32 (24 bytes)
		if offset+24 > len(packet) {
			return offset, fmt.Errorf("truncated attack_range")
		}
		return offset + 24, nil
	case componentPiercingWeapon:
		return decodePiercingWeapon(packet, offset)
	case componentKineticWeapon:
		return decodeKineticWeapon(packet, offset)
	case componentSwingAnimation:
		// SwingAnimation.STREAM_CODEC: VarInt type + VarInt duration
		_, next, err := r2301ReadVarIntAt(packet, offset)
		if err != nil {
			return offset, err
		}
		_, end, err := r2301ReadVarIntAt(packet, next)
		return end, err
	}
	return offset, errUnsupportedComponents
}

func decodeOptionalSoundEvent(packet []byte, offset int) (int, error) {
	if offset >= len(packet) || packet[offset] > 1 {
		return offset, fmt.Errorf("invalid optional sound_event flag")
	}
	present := packet[offset] == 1
	offset++
	if !present {
		return offset, nil
	}
	holder, next, err := r2301ReadVarIntAt(packet, offset)
	if err != nil {
		return offset, err
	}
	offset = next
	if holder == 0 {
		if offset, err = skipStringAtUTF8(packet, offset); err != nil {
			return offset, err
		}
		if offset >= len(packet) || packet[offset] > 1 {
			return offset, fmt.Errorf("invalid inline sound_event range flag")
		}
		hasRange := packet[offset] == 1
		offset++
		if hasRange {
			if offset+4 > len(packet) {
				return offset, fmt.Errorf("truncated inline sound_event range")
			}
			offset += 4
		}
	}
	return offset, nil
}

func decodePiercingWeapon(packet []byte, offset int) (int, error) {
	if offset+2 > len(packet) || packet[offset] > 1 || packet[offset+1] > 1 {
		return offset, fmt.Errorf("invalid piercing_weapon flags")
	}
	offset += 2
	var err error
	if offset, err = decodeOptionalSoundEvent(packet, offset); err != nil {
		return offset, err
	}
	return decodeOptionalSoundEvent(packet, offset)
}

func decodeOptionalKineticCondition(packet []byte, offset int) (int, error) {
	if offset >= len(packet) || packet[offset] > 1 {
		return offset, fmt.Errorf("invalid kinetic condition flag")
	}
	present := packet[offset] == 1
	offset++
	if !present {
		return offset, nil
	}
	var err error
	if _, offset, err = r2301ReadVarIntAt(packet, offset); err != nil {
		return offset, err
	}
	if offset+8 > len(packet) {
		return offset, fmt.Errorf("truncated kinetic condition speeds")
	}
	return offset + 8, nil
}

func decodeKineticWeapon(packet []byte, offset int) (int, error) {
	var err error
	if _, offset, err = r2301ReadVarIntAt(packet, offset); err != nil {
		return offset, err
	}
	if _, offset, err = r2301ReadVarIntAt(packet, offset); err != nil {
		return offset, err
	}
	for i := 0; i < 3; i++ {
		if offset, err = decodeOptionalKineticCondition(packet, offset); err != nil {
			return offset, err
		}
	}
	if offset+8 > len(packet) {
		return offset, fmt.Errorf("truncated kinetic_weapon floats")
	}
	offset += 8
	if offset, err = decodeOptionalSoundEvent(packet, offset); err != nil {
		return offset, err
	}
	return decodeOptionalSoundEvent(packet, offset)
}

// decodeResolvableProfile 解析 ResolvableProfile.STREAM_CODEC：
// either(GAME_PROFILE, Partial) 后跟 PlayerSkin.Patch。只做边界校验与跳过，
// 语义校验由 item.ParseProfilePayload 在保存组件时执行。
func decodeResolvableProfile(packet []byte, offset int) (int, error) {
	full, offset, err := r1501ReadProfileBool(packet, offset)
	if err != nil {
		return offset, err
	}
	if full {
		if offset+16 > len(packet) {
			return offset, fmt.Errorf("truncated profile uuid")
		}
		offset += 16
		_, offset, err = r1501SkipStringAt(packet, offset)
		if err != nil {
			return offset, err
		}
	} else {
		hasName, next, err := r1501ReadProfileBool(packet, offset)
		if err != nil {
			return next, err
		}
		offset = next
		if hasName {
			if _, offset, err = r1501SkipStringAt(packet, offset); err != nil {
				return offset, err
			}
		}
		hasUUID, next, err := r1501ReadProfileBool(packet, offset)
		if err != nil {
			return next, err
		}
		offset = next
		if hasUUID {
			if offset+16 > len(packet) {
				return offset, fmt.Errorf("truncated partial profile uuid")
			}
			offset += 16
		}
	}
	count, offset, err := r2301ReadVarIntAt(packet, offset)
	if err != nil {
		return offset, err
	}
	if count < 0 || count > 16 {
		return offset, fmt.Errorf("invalid profile property count %d", count)
	}
	for i := int32(0); i < count; i++ {
		if _, offset, err = r1501SkipStringAt(packet, offset); err != nil {
			return offset, err
		}
		if _, offset, err = r1501SkipStringAt(packet, offset); err != nil {
			return offset, err
		}
		signed, next, err := r1501ReadProfileBool(packet, offset)
		if err != nil {
			return next, err
		}
		offset = next
		if signed {
			if _, offset, err = r1501SkipStringAt(packet, offset); err != nil {
				return offset, err
			}
		}
	}
	// PlayerSkin.Patch：body/cape/elytra/model 四个 optional<ResourceLocation>。
	for i := 0; i < 4; i++ {
		present, next, err := r1501ReadProfileBool(packet, offset)
		if err != nil {
			return next, err
		}
		offset = next
		if present {
			if _, offset, err = r1501SkipStringAt(packet, offset); err != nil {
				return offset, err
			}
		}
	}
	return offset, nil
}

func r1501SkipStringAt(packet []byte, offset int) (int, int, error) {
	length, next, err := r2301ReadVarIntAt(packet, offset)
	if err != nil {
		return 0, offset, err
	}
	if length < 0 || int(length) > len(packet)-next {
		return 0, offset, fmt.Errorf("string length %d out of range", length)
	}
	return int(length), next + int(length), nil
}

func r1501ReadProfileBool(packet []byte, offset int) (bool, int, error) {
	if offset >= len(packet) || packet[offset] > 1 {
		return false, offset, fmt.Errorf("invalid profile boolean")
	}
	return packet[offset] == 1, offset + 1, nil
}

// decodeCustomModelData 跳过 CustomModelData.STREAM_CODEC 负载：
// list<Float>、list<Bool>、list<String>、list<Int>，每个列表是 VarInt 条目数
// 加对应元素（float 4 字节、bool 1 字节、string 带 VarInt 长度、int 为 VarInt）。
func decodeCustomModelData(packet []byte, offset int) (int, error) {
	count, offset, err := r2301ReadVarIntAt(packet, offset)
	if err != nil {
		return offset, err
	}
	if count < 0 || count > maxComponentListSize {
		return offset, fmt.Errorf("invalid custom model data float count %d", count)
	}
	if int(count) > (len(packet)-offset)/4 {
		return offset, fmt.Errorf("truncated custom model data floats")
	}
	offset += int(count) * 4

	count, offset, err = r2301ReadVarIntAt(packet, offset)
	if err != nil {
		return offset, err
	}
	if count < 0 || count > maxComponentListSize || int(count) > len(packet)-offset {
		return offset, fmt.Errorf("invalid custom model data flag count %d", count)
	}
	offset += int(count)

	count, offset, err = r2301ReadVarIntAt(packet, offset)
	if err != nil {
		return offset, err
	}
	if count < 0 || count > maxComponentListSize {
		return offset, fmt.Errorf("invalid custom model data string count %d", count)
	}
	for i := int32(0); i < count; i++ {
		if offset, err = skipStringAtUTF8(packet, offset); err != nil {
			return offset, err
		}
	}

	count, offset, err = r2301ReadVarIntAt(packet, offset)
	if err != nil {
		return offset, err
	}
	if count < 0 || count > maxComponentListSize {
		return offset, fmt.Errorf("invalid custom model data color count %d", count)
	}
	for i := int32(0); i < count; i++ {
		if _, offset, err = r2301ReadVarIntAt(packet, offset); err != nil {
			return offset, err
		}
	}
	return offset, nil
}

// DecodeComponentPayload 解析一个组件负载并返回结束偏移（负载不含组件 ID）。
//
// 组件负载没有长度前缀，解析位置只能由本包按组件 ID 的规则决定；因此需要
// 解析嵌套 ItemStack（minecraft:container 组件）的其他包必须复用这里，不得
// 复制一份组件长度表。行为与内部 decodeComponentPayload 完全一致：不支持的
// 组件返回错误，调用方不得把错误当成空组件。
func DecodeComponentPayload(packet []byte, offset int, id int32) (int, error) {
	return decodeComponentPayload(packet, offset, id)
}

// skipItemStackPayload 解析一个 ItemStack 网络结构（不含外层 Slot 的 count
// 之外的额外包装），用于 container 组件中的嵌套物品栈。这里的结构是：
// count、itemId、added components、removed component IDs。
func skipItemStackPayload(packet []byte, offset int) (int, error) {
	nodes := 0
	nbtBudget := maxNBTSkipNodes
	return skipItemStackPayloadDepth(packet, offset, 0, &nodes, &nbtBudget)
}

func skipItemStackPayloadDepth(packet []byte, offset int, depth int, nodes *int, nbtBudget *int) (int, error) {
	if depth > maxComponentNestingDepth {
		return offset, fmt.Errorf("nested item stack depth %d exceeds limit %d", depth, maxComponentNestingDepth)
	}
	*nodes++
	if *nodes > maxComponentTotalNodes {
		return offset, fmt.Errorf("nested item stack node count exceeds limit %d", maxComponentTotalNodes)
	}
	count, offset, err := decodeVarIntAt(packet, offset)
	if err != nil {
		return offset, err
	}
	if count < 0 {
		return offset, fmt.Errorf("invalid negative nested item count %d", count)
	}
	if count == 0 {
		return offset, nil
	}
	if _, offset, err = decodeVarIntAt(packet, offset); err != nil {
		return offset, err
	}
	added, offset, err := decodeVarIntAt(packet, offset)
	if err != nil {
		return offset, err
	}
	if added < 0 || added > maxComponentListSize {
		return offset, fmt.Errorf("invalid nested component count %d", added)
	}
	removed, offset, err := decodeVarIntAt(packet, offset)
	if err != nil {
		return offset, err
	}
	if removed < 0 || removed > maxComponentListSize {
		return offset, fmt.Errorf("invalid removed component count %d", removed)
	}
	for i := int32(0); i < added; i++ {
		id, next, err := decodeVarIntAt(packet, offset)
		if err != nil {
			return offset, err
		}
		offset = next
		offset, err = decodeComponentPayloadDepth(packet, offset, id, depth+1, nodes, nbtBudget)
		if err != nil {
			return offset, err
		}
	}
	for i := int32(0); i < removed; i++ {
		if _, offset, err = decodeVarIntAt(packet, offset); err != nil {
			return offset, err
		}
	}
	return offset, nil
}

// skipNBTWithBudget 跳过一个网络 NBT 标签并共享调用方的节点预算。
func skipNBTWithBudget(data []byte, offset int, budget *int) (int, error) {
	if budget == nil {
		b := maxNBTSkipNodes
		budget = &b
	}
	return skipNBT(data, offset, 0, budget)
}

// decodeFilterableString 解析 Filterable<String>：
// 原始字符串 + bool +（为 true 时）过滤后字符串。
func decodeFilterableString(packet []byte, offset int) (int, error) {
	next, err := skipStringAtUTF8(packet, offset)
	if err != nil {
		return offset, err
	}
	offset = next
	if offset >= len(packet) {
		return offset, fmt.Errorf("truncated filterable flag")
	}
	filtered := packet[offset]
	offset++
	if filtered > 1 {
		return offset, fmt.Errorf("invalid filterable flag")
	}
	if filtered == 1 {
		next, err := skipStringAtUTF8(packet, offset)
		if err != nil {
			return offset, err
		}
		offset = next
	}
	return offset, nil
}

// decodeFilterableComponent 解析 Filterable<Component>（网络 NBT 文本组件）。
func decodeFilterableComponent(packet []byte, offset int, nbtBudget *int) (int, error) {
	next, err := skipNBTWithBudget(packet, offset, nbtBudget)
	if err != nil {
		return offset, err
	}
	offset = next
	if offset >= len(packet) {
		return offset, fmt.Errorf("truncated filterable component flag")
	}
	filtered := packet[offset]
	offset++
	if filtered > 1 {
		return offset, fmt.Errorf("invalid filterable component flag")
	}
	if filtered == 1 {
		next, err := skipNBTWithBudget(packet, offset, nbtBudget)
		if err != nil {
			return offset, err
		}
		offset = next
	}
	return offset, nil
}

// decodeWrittenBookContent 解析 WrittenBookContent.STREAM_CODEC：
// Filterable<String> title | String author | VarInt generation |
// VarInt pages + pages × Filterable<Component> | bool resolved。
func decodeWrittenBookContent(packet []byte, offset int, nbtBudget *int) (int, error) {
	var err error
	offset, err = decodeFilterableString(packet, offset)
	if err != nil {
		return offset, err
	}
	offset, err = skipStringAtUTF8(packet, offset)
	if err != nil {
		return offset, err
	}
	if _, next, err := r2301ReadVarIntAt(packet, offset); err != nil {
		return offset, err
	} else {
		offset = next
	}
	pages, offset, err := r2301ReadVarIntAt(packet, offset)
	if err != nil {
		return offset, err
	}
	if pages < 0 || pages > 100 {
		return offset, fmt.Errorf("invalid book page count %d", pages)
	}
	for i := int32(0); i < pages; i++ {
		offset, err = decodeFilterableComponent(packet, offset, nbtBudget)
		if err != nil {
			return offset, err
		}
	}
	if offset >= len(packet) {
		return offset, fmt.Errorf("truncated book resolved flag")
	}
	if packet[offset] > 1 {
		return offset, fmt.Errorf("invalid book resolved flag")
	}
	return offset + 1, nil
}

// decodeFireworkExplosion 解析 FireworkExplosion.STREAM_CODEC：
// VarInt shape | int list colors | int list fade_colors | bool trail | bool twinkle。
func decodeFireworkExplosion(packet []byte, offset int) (int, error) {
	if _, next, err := decodeVarIntAt(packet, offset); err != nil {
		return offset, err
	} else {
		offset = next
	}
	for list := 0; list < 2; list++ {
		count, next, err := decodeVarIntAt(packet, offset)
		if err != nil {
			return offset, err
		}
		if count < 0 || count > maxComponentListSize {
			return offset, fmt.Errorf("invalid firework color count %d", count)
		}
		offset = next
		if int(count) > (len(packet)-offset)/4 {
			return offset, fmt.Errorf("truncated firework color")
		}
		offset += int(count) * 4
	}
	if len(packet)-offset < 2 {
		return offset, fmt.Errorf("truncated firework flags")
	}
	if packet[offset] > 1 || packet[offset+1] > 1 {
		return offset, fmt.Errorf("invalid firework flag")
	}
	return offset + 2, nil
}
