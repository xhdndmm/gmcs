//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package protocol

import (
	"encoding/binary"
	"fmt"
)

// 1.21.11（协议 774）容器相关的包 ID。
const (
	// PlayPacketIDCloseContainer 是 Close Container（clientbound，关闭客户端窗口）。
	PlayPacketIDCloseContainer = 0x11 // clientbound
	// PlayPacketIDSetContainerSlot 是 Set Container Slot（clientbound，单槽位更新）。
	PlayPacketIDSetContainerSlot = 0x14 // clientbound
	// PlayPacketIDSetCursorItem 是 Set Cursor Item（clientbound，鼠标持有物品）。
	PlayPacketIDSetCursorItem = 0x5E // clientbound
	// PlayPacketIDSetContainerProperty 是 Set Container Property（clientbound，
	// 窗口属性更新：熔炉燃烧/烹饪进度条等）。
	PlayPacketIDSetContainerProperty = 0x13 // clientbound
	// PlayPacketIDContainerSetContent 是 Container Set Content（clientbound，全量内容）。
	PlayPacketIDContainerSetContent = 0x12 // clientbound
	// PlayPacketIDOpenScreen 是 Open Screen（clientbound，打开窗口）。
	PlayPacketIDOpenScreen = 0x39 // clientbound
	// PlayPacketIDMountScreenOpen 是 Mount Screen Open（clientbound，
	// 1.21.11 的骑乘生物容器窗口；船/矿车仍使用 Open Screen）。
	PlayPacketIDMountScreenOpen = 0x28 // clientbound

	// PlayServerboundPacketIDContainerClick 是 Container Click（serverbound）。
	PlayServerboundPacketIDContainerClick = 0x11
	// PlayServerboundPacketIDContainerClose 是 Container Close（serverbound）。
	PlayServerboundPacketIDContainerClose = 0x12
	// PlayServerboundPacketIDRenameItem 是 Rename Item（serverbound，铁砧窗口的重命名输入）。
	PlayServerboundPacketIDRenameItem = 0x2F
	// PlayServerboundPacketIDSetBeacon 是 Set Beacon Effect（serverbound，
	// 信标 GUI 确认时提交主/副效果；1.21.11 客户端不再发送 Container Button Click）。
	PlayServerboundPacketIDSetBeacon = 0x33
)

// ParseRenameItem 解析 Rename Item 包：单个字符串（窗口内输入的新名称）。
// 名称的长度与空白处理由菜单层按原版规则进行（AnvilMenu.setItemName）。
// 该包只有一个字段，因此尾部出现多余字节即视为格式错误。
func ParseRenameItem(packet []byte) (string, error) {
	packetID, offset, err := DecodeVarInt(packet)
	if err != nil || packetID != PlayServerboundPacketIDRenameItem {
		return "", fmt.Errorf("invalid rename item packet")
	}
	name, offset, err := readStringAt(packet, offset)
	if err != nil {
		return "", fmt.Errorf("rename item name: %w", err)
	}
	if offset != len(packet) {
		return "", fmt.Errorf("rename item packet has %d trailing bytes", len(packet)-offset)
	}
	return name, nil
}

// ParseSetBeaconEffect 解析 Set Beacon Effect 包：主效果与副效果都是
// Prefixed Optional VarInt（布尔存在标志 + mob effect 注册表 ID）。
// 未选择的效果返回 present=false。尾部出现多余字节即视为格式错误。
func ParseSetBeaconEffect(packet []byte) (primary int32, hasPrimary bool, secondary int32, hasSecondary bool, err error) {
	packetID, offset, err := DecodeVarInt(packet)
	if err != nil || packetID != PlayServerboundPacketIDSetBeacon {
		return 0, false, 0, false, fmt.Errorf("invalid set beacon effect packet")
	}
	primary, hasPrimary, offset, err = readOptionalEffectAt(packet, offset)
	if err != nil {
		return 0, false, 0, false, fmt.Errorf("set beacon primary effect: %w", err)
	}
	secondary, hasSecondary, offset, err = readOptionalEffectAt(packet, offset)
	if err != nil {
		return 0, false, 0, false, fmt.Errorf("set beacon secondary effect: %w", err)
	}
	if offset != len(packet) {
		return 0, false, 0, false, fmt.Errorf("set beacon packet has %d trailing bytes", len(packet)-offset)
	}
	return primary, hasPrimary, secondary, hasSecondary, nil
}

// readOptionalEffectAt 读取 Prefixed Optional VarInt：0 表示不存在，1 表示
// 后跟一个 VarInt；其它布尔编码按格式错误拒绝。
func readOptionalEffectAt(packet []byte, offset int) (int32, bool, int, error) {
	if offset >= len(packet) {
		return 0, false, 0, fmt.Errorf("missing optional presence flag")
	}
	switch packet[offset] {
	case 0:
		return 0, false, offset + 1, nil
	case 1:
		value, next, err := decodeVarIntAt(packet, offset+1)
		if err != nil {
			return 0, false, 0, err
		}
		return value, true, next, nil
	default:
		return 0, false, 0, fmt.Errorf("invalid optional presence flag %#x", packet[offset])
	}
}

func varIntSize(value int32) int {
	u := uint32(value)
	switch {
	case u < 1<<7:
		return 1
	case u < 1<<14:
		return 2
	case u < 1<<21:
		return 3
	case u < 1<<28:
		return 4
	default:
		return 5
	}
}

// 原版菜单类型 ID（静态注册表 minecraft:menu 的 protocol_id；
// 客户端用它决定窗口布局）。
const (
	// MenuTypeGeneric9x3 是 27 槽通用容器（箱子、陷阱箱、木桶）。
	MenuTypeGeneric9x3 = 2
	// MenuTypeGeneric9x1 是 9 槽通用容器（发射器等）。
	MenuTypeGeneric9x1 = 0
)

// 玩家物品栏窗口 ID：客户端内置的常驻窗口，不通过 Open Screen 打开。
const PlayerInventoryWindowID = 0

// EncodeOpenScreen 编码 Open Screen 包：打开一个容器窗口。
// menuType 是原版菜单类型 ID（如 MenuTypeGeneric9x3）。
func EncodeOpenScreen(windowID, menuType int32, title string) []byte {
	if len(title) > 0xFFFF {
		title = truncateUTF8(title, 0xFFFF)
	}
	size := 1 + varIntSize(windowID) + varIntSize(menuType) + 3 + len(title)
	packet := make([]byte, size)
	packet[0] = PlayPacketIDOpenScreen
	off := r1501PutVarInt(packet, 1, windowID)
	off = r1501PutVarInt(packet, off, menuType)
	r1501PutNBTString(packet, off, title)
	return packet
}

// EncodeMountScreenOpen 编码 Mount Screen Open 包（clientbound 0x28）：
// 打开箱子驴/骡/羊驼的骑乘生物容器窗口。字段依次为 VarInt 窗口 ID、
// VarInt 库存列数（1–5，客户端据此创建 3 × columns 格库存）与 int32 实体 ID
// （反编译 ClientboundMountScreenOpenPacket：writeContainerId、writeVarInt、
// writeInt）。
func EncodeMountScreenOpen(windowID, inventoryColumns, entityID int32) []byte {
	size := 1 + varIntSize(windowID) + varIntSize(inventoryColumns) + 4
	packet := make([]byte, size)
	packet[0] = PlayPacketIDMountScreenOpen
	off := r1501PutVarInt(packet, 1, windowID)
	off = r1501PutVarInt(packet, off, inventoryColumns)
	packet[off] = byte(uint32(entityID) >> 24)
	packet[off+1] = byte(uint32(entityID) >> 16)
	packet[off+2] = byte(uint32(entityID) >> 8)
	packet[off+3] = byte(entityID)
	return packet
}

// EncodeContainerSetContent 编码 Container Set Content 包：窗口内全部槽位的内容。
// slots 是已编码的 Slot 数据列表（顺序即槽位顺序）；carried 是鼠标持有的物品。
func EncodeContainerSetContent(windowID, stateID int32, slots [][]byte, carried []byte) []byte {
	size := 1 + varIntSize(windowID) + varIntSize(stateID) + varIntSize(int32(len(slots))) + len(carried)
	for _, slot := range slots {
		size += len(slot)
	}
	packet := make([]byte, size)
	packet[0] = PlayPacketIDContainerSetContent
	off := r1501PutVarInt(packet, 1, windowID)
	off = r1501PutVarInt(packet, off, stateID)
	off = r1501PutVarInt(packet, off, int32(len(slots)))
	for _, slot := range slots {
		off += copy(packet[off:], slot)
	}
	copy(packet[off:], carried)
	return packet
}

// EncodeSetContainerSlot 编码 Set Container Slot 包：更新窗口内的单个槽位。
func EncodeSetContainerSlot(windowID, stateID int32, slot int16, slotData []byte) []byte {
	size := 1 + varIntSize(windowID) + varIntSize(stateID) + 2 + len(slotData)
	packet := make([]byte, size)
	packet[0] = PlayPacketIDSetContainerSlot
	off := r1501PutVarInt(packet, 1, windowID)
	off = r1501PutVarInt(packet, off, stateID)
	binary.BigEndian.PutUint16(packet[off:], uint16(slot))
	copy(packet[off+2:], slotData)
	return packet
}

// 同步鼠标持有的物品
func EncodeSetCursorItem(slotData []byte) []byte {
	packet := make([]byte, 1+len(slotData))
	packet[0] = PlayPacketIDSetCursorItem
	copy(packet[1:], slotData)
	return packet
}

// EncodeSetContainerProperty 编码 Set Container Property 包：更新窗口属性
// （熔炉：0 燃烧剩余、1 燃料总时长、2 烹饪进度、3 烹饪总时长）。
func EncodeSetContainerProperty(windowID int32, property int16, value int16) []byte {
	packet := make([]byte, 1+varIntSize(windowID)+4)
	packet[0] = PlayPacketIDSetContainerProperty
	off := r1501PutVarInt(packet, 1, windowID)
	binary.BigEndian.PutUint16(packet[off:], uint16(property))
	binary.BigEndian.PutUint16(packet[off+2:], uint16(value))
	return packet
}

// EncodeContainerClose 编码 Close Container 包（clientbound）：要求客户端关闭窗口。
func EncodeContainerClose(windowID int32) []byte {
	if windowID >= 0 && windowID < 0x80 {
		return []byte{PlayPacketIDCloseContainer, byte(windowID)}
	}
	packet := make([]byte, 1+varIntSize(windowID))
	packet[0] = PlayPacketIDCloseContainer
	r1501PutVarInt(packet, 1, windowID)
	return packet
}

// ContainerClick 是 Container Click（serverbound）包的解析结果。
//
// changedSlots 与 cursorItem 是客户端为反同步提供的提示，服务器以自身
// 权威状态为准重算结果，因此这里不再解析它们。
type ContainerClick struct {
	WindowID    int32
	StateID     int32
	Slot        int16
	MouseButton int8
	Mode        int32
}

// 容器点击模式（与原版 AbstractContainerMenu 的 ClickType 一致）。
const (
	ClickModePickup      = 0 // 左/右键取放（button 0 = 左键，1 = 右键）
	ClickModeQuickMove   = 1 // Shift 点击（快速移动）
	ClickModeSwapHotbar  = 2 // 数字键（与快捷栏交换）
	ClickModeClone       = 3 // 创造模式中键复制
	ClickModeThrow       = 4 // Q 丢弃（button 0 = 丢 1 个，1 = 丢整组）
	ClickModeQuickCraft  = 5 // 拖拽分发
	ClickModePickupAll   = 6 // 双击收集同类
	ClickButtonSecondary = 1
)

// ParseContainerClick 解析 Container Click 包。
func ParseContainerClick(packet []byte) (ContainerClick, error) {
	var click ContainerClick
	if len(packet) >= 7 && packet[0] == PlayServerboundPacketIDContainerClick && packet[1] < 0x80 && packet[2] < 0x80 && packet[6] < 0x80 {
		click.WindowID = int32(packet[1])
		click.StateID = int32(packet[2])
		click.Slot = int16(uint16(packet[3])<<8 | uint16(packet[4]))
		click.MouseButton = int8(packet[5])
		click.Mode = int32(packet[6])
		return click, nil
	}
	packetID, offset, err := DecodeVarInt(packet)
	if err != nil || packetID != PlayServerboundPacketIDContainerClick {
		return click, fmt.Errorf("invalid container click packet")
	}
	if click.WindowID, offset, err = decodeVarIntAt(packet, offset); err != nil {
		return click, err
	}
	if click.StateID, offset, err = decodeVarIntAt(packet, offset); err != nil {
		return click, err
	}
	rawSlot, offset, err := DecodeInt16(packet, offset)
	if err != nil {
		return click, err
	}
	click.Slot = rawSlot
	if len(packet) <= offset {
		return click, fmt.Errorf("container click packet missing mouse button")
	}
	click.MouseButton = int8(packet[offset])
	offset++
	if click.Mode, _, err = decodeVarIntAt(packet, offset); err != nil {
		return click, err
	}
	return click, nil
}

// ParseContainerClose 解析 Container Close（serverbound）包，返回窗口 ID。
func ParseContainerClose(packet []byte) (int32, error) {
	if len(packet) == 2 && packet[0] == PlayServerboundPacketIDContainerClose && packet[1] < 0x80 {
		return int32(packet[1]), nil
	}
	packetID, offset, err := DecodeVarInt(packet)
	if err != nil || packetID != PlayServerboundPacketIDContainerClose {
		return 0, fmt.Errorf("invalid container close packet")
	}
	windowID, offset, err := decodeVarIntAt(packet, offset)
	if err != nil {
		return 0, err
	}
	if offset != len(packet) {
		return 0, fmt.Errorf("container close packet has %d trailing bytes", len(packet)-offset)
	}
	return windowID, nil
}

// ParseSlotItem 解析 Slot 结构的头部，返回物品 ID、数量与剩余的可选组件数据长度。
// 空槽位（count == 0）返回 (0, 0, 0, nil)；未实现的组件编码返回错误。
//
// 说明：本服务器只处理不带数据组件的堆栈（与原版默认物品行为一致），
// 带组件的槽位会被拒绝而不是静默丢弃，避免物品凭空消失。
func ParseSlotItem(data []byte) (itemID, count int32, err error) {
	if len(data) >= 1 && data[0] == 0 {
		return 0, 0, nil
	}
	if len(data) >= 4 && data[0] < 0x80 && data[1] < 0x80 && data[2] < 0x80 && data[3] < 0x80 {
		if data[2] != 0 || data[3] != 0 {
			return 0, 0, fmt.Errorf("slot carries data components, which are not supported")
		}
		return int32(data[1]), int32(data[0]), nil
	}
	count, offset, err := DecodeVarInt(data)
	if err != nil {
		return 0, 0, err
	}
	if count < 0 {
		return 0, 0, fmt.Errorf("invalid negative slot item count %d", count)
	}
	if count == 0 {
		return 0, 0, nil
	}
	itemID, offset, err = decodeVarIntAt(data, offset)
	if err != nil {
		return 0, 0, err
	}
	if itemID < 0 {
		return 0, 0, fmt.Errorf("invalid negative slot item id %d", itemID)
	}
	added, offset, err := decodeVarIntAt(data, offset)
	if err != nil {
		return 0, 0, err
	}
	removed, _, err := decodeVarIntAt(data, offset)
	if err != nil {
		return 0, 0, err
	}
	if added != 0 || removed != 0 {
		return 0, 0, fmt.Errorf("slot carries data components, which are not supported")
	}
	return itemID, count, nil
}
