//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package protocol

// 1.21.11 客户端进度包（Update Advancements，0x80）。
//
// 字段顺序按官方 ClientboundUpdateAdvancementsPacket.write：
// reset(bool)、added(List<AdvancementHolder>)、removed(Set<Identifier>)、
// progress(Map<Identifier, AdvancementProgress>)、showAdvancements(bool)。
//
// AdvancementHolder 只下发 ID 与 Advancement；Advancement 只携带
// parent、display、requirements、sends_telemetry_event（criteria 与
// rewards 不进入网络格式，客户端由 requirements 构造条件名）。
// AdvancementProgress 是“条件名 -> Optional<Instant>”（Instant 为
// epoch 毫秒 long）。
const (
	// PlayPacketIDUpdateAdvancements 是 Update Advancements（0x80）。
	PlayPacketIDUpdateAdvancements = 0x80

	// 展示框类型（AdvancementType 枚举顺序：task、challenge、goal）。
	AdvancementFrameTask      = 0
	AdvancementFrameChallenge = 1
	AdvancementFrameGoal      = 2

	// DisplayInfo 标志位；announce_to_chat 不在网络格式中。
	advancementDisplayHasBackground  = 1
	advancementDisplayShowToast      = 2
	advancementDisplayHidden         = 4
	advancementDisplayIconComponents = 0
)

// AdvancementDisplay 是 Advancement 的展示信息。TitleNBT/DescriptionNBT
// 必须是完整的网络 NBT 文本组件；Background 为空表示没有背景图。
type AdvancementDisplay struct {
	TitleNBT       []byte
	DescriptionNBT []byte
	IconItemID     int32
	IconCount      int32
	Background     string
	Frame          int32
	ShowToast      bool
	Hidden         bool
	X              float32
	Y              float32
}

// AdvancementHolderEntry 是一条待下发/已下发的进度。Parent 为空表示根
// 进度；Display 为 nil 表示隐藏进度。Requirements 是“组内 AND、组间 OR”
// 的条件组，客户端用它构造条件名集合。
type AdvancementHolderEntry struct {
	ID                  string
	Parent              string
	Display             *AdvancementDisplay
	Requirements        [][]string
	SendsTelemetryEvent bool
}

// AdvancementCriterionProgress 是单个条件的完成状态；Obtained 为 true 时
// ObtainedAtMillis 作为完成时间（epoch 毫秒）下发给客户端。
type AdvancementCriterionProgress struct {
	Name             string
	Obtained         bool
	ObtainedAtMillis int64
}

// AdvancementProgressEntry 是玩家在一个进度上的条件完成状态。
type AdvancementProgressEntry struct {
	AdvancementID string
	Criteria      []AdvancementCriterionProgress
}

// EncodeUpdateAdvancements 编码 Update Advancements。reset 清空客户端已有
// 进度；added 为新增/更新的进度，removed 为移除的进度 ID，progress 为条件
// 完成状态；showAdvancements 控制客户端是否允许打开进度界面。
func EncodeUpdateAdvancements(reset bool, added []AdvancementHolderEntry, removed []string, progress []AdvancementProgressEntry, showAdvancements bool) []byte {
	packet := AppendVarInt(nil, int32(PlayPacketIDUpdateAdvancements))
	packet = AppendBool(packet, reset)
	packet = AppendVarInt(packet, int32(len(added)))
	for _, entry := range added {
		packet = appendAdvancementHolder(packet, entry)
	}
	packet = AppendVarInt(packet, int32(len(removed)))
	for _, id := range removed {
		packet = appendProtocolString(packet, id)
	}
	packet = AppendVarInt(packet, int32(len(progress)))
	for _, entry := range progress {
		packet = appendProtocolString(packet, entry.AdvancementID)
		packet = AppendVarInt(packet, int32(len(entry.Criteria)))
		for _, criterion := range entry.Criteria {
			packet = appendProtocolString(packet, criterion.Name)
			packet = AppendBool(packet, criterion.Obtained)
			if criterion.Obtained {
				packet = AppendInt64(packet, criterion.ObtainedAtMillis)
			}
		}
	}
	return AppendBool(packet, showAdvancements)
}

// appendAdvancementHolder 追加 AdvancementHolder（ID + Advancement）。
func appendAdvancementHolder(dst []byte, entry AdvancementHolderEntry) []byte {
	dst = appendProtocolString(dst, entry.ID)
	dst = AppendBool(dst, entry.Parent != "")
	if entry.Parent != "" {
		dst = appendProtocolString(dst, entry.Parent)
	}
	dst = AppendBool(dst, entry.Display != nil)
	if entry.Display != nil {
		dst = appendAdvancementDisplay(dst, *entry.Display)
	}
	dst = AppendVarInt(dst, int32(len(entry.Requirements)))
	for _, group := range entry.Requirements {
		dst = AppendVarInt(dst, int32(len(group)))
		for _, name := range group {
			dst = appendProtocolString(dst, name)
		}
	}
	return AppendBool(dst, entry.SendsTelemetryEvent)
}

// appendAdvancementDisplay 追加 DisplayInfo：标题/描述组件、图标 ItemStack、
// 类型、标志位、可选背景与坐标。图标是普通 ItemStack（count、itemId、
// 组件增删数均为 0）。
func appendAdvancementDisplay(dst []byte, display AdvancementDisplay) []byte {
	dst = append(dst, display.TitleNBT...)
	dst = append(dst, display.DescriptionNBT...)
	dst = AppendVarInt(dst, display.IconCount)
	dst = AppendVarInt(dst, display.IconItemID)
	dst = AppendVarInt(dst, advancementDisplayIconComponents) // 新增组件数
	dst = AppendVarInt(dst, 0)                                // 移除组件数
	dst = AppendVarInt(dst, display.Frame)
	flags := int32(0)
	if display.Background != "" {
		flags |= advancementDisplayHasBackground
	}
	if display.ShowToast {
		flags |= advancementDisplayShowToast
	}
	if display.Hidden {
		flags |= advancementDisplayHidden
	}
	dst = AppendVarInt(dst, flags)
	if display.Background != "" {
		dst = appendProtocolString(dst, display.Background)
	}
	dst = AppendFloat32(dst, display.X)
	return AppendFloat32(dst, display.Y)
}
