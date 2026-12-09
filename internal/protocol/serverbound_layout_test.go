//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package protocol

import (
	"strings"
	"testing"
)

// 本文件为缺少布局/边界测试的 serverbound 解析函数补测试：正常包逐字段断言、
// 截断包返回错误、官方布局已无剩余字段时尾部多余字节返回错误、
// 以及超长字符串/数组/计数的分配炸弹防护。只测 protocol 层，不启动服务器。
// 覆盖矩阵见 docs/SERVERBOUND_COVERAGE.md。

// appendServerboundPacket 追加 serverbound 包 ID。
func appendServerboundPacket(id int) []byte {
	return AppendVarInt(nil, int32(id))
}

// TestServerboundLayoutPlayerInput 覆盖 Player Input（0x2A）：单个位标志字节。
func TestServerboundLayoutPlayerInput(t *testing.T) {
	packet := appendServerboundPacket(PlayServerboundPacketIDPlayerInput)
	packet = append(packet, 0x7F)
	flags, err := ParsePlayerInput(packet)
	if err != nil || flags != 0x7F {
		t.Fatalf("flags = %#x (err=%v), want 0x7f", flags, err)
	}
	if flags&PlayerInputJump == 0 || flags&PlayerInputShift == 0 || flags&PlayerInputSprint == 0 {
		t.Fatalf("位标志常量与原始字节不一致：%#x", flags)
	}

	if _, err := ParsePlayerInput(appendServerboundPacket(PlayServerboundPacketIDPlayerInput)); err == nil {
		t.Fatal("缺少输入标志字节应返回错误")
	}
	if _, err := ParsePlayerInput(appendServerboundPacket(PlayServerboundPacketIDSetCarriedItem)); err == nil {
		t.Fatal("错误包 ID 应返回错误")
	}
}

// TestServerboundLayoutContainerClick 覆盖 Container Click（0x11）。
// 客户端在点击类型之后还会发送 changed_slots 与光标物品提示；服务器以自身
// 权威状态为准，因此解析只取前面的定长字段并忽略尾部（见覆盖文档）。
func TestServerboundLayoutContainerClick(t *testing.T) {
	packet := appendServerboundPacket(PlayServerboundPacketIDContainerClick)
	packet = AppendVarInt(packet, 3)  // window id
	packet = AppendVarInt(packet, 17) // state id
	packet = AppendInt16(packet, 36)  // slot
	packet = append(packet, 2)        // mouse button（byte）
	packet = AppendVarInt(packet, ClickModeSwapHotbar)
	click, err := ParseContainerClick(packet)
	if err != nil {
		t.Fatal(err)
	}
	want := ContainerClick{WindowID: 3, StateID: 17, Slot: 36, MouseButton: 2, Mode: ClickModeSwapHotbar}
	if click != want {
		t.Fatalf("click = %+v, want %+v", click, want)
	}

	// 真实客户端会在点击类型后附加 changedSlots 与光标物品提示。
	withHints := append(packet[:len(packet):len(packet)], AppendVarInt(nil, 0)...)
	withHints = AppendBool(withHints, false)
	if hintClick, err := ParseContainerClick(withHints); err != nil || hintClick != want {
		t.Fatalf("带 changedSlots/光标提示的包应解析出相同字段：%+v (err=%v)", hintClick, err)
	}

	// 缺少鼠标按键字节。
	missingButton := appendServerboundPacket(PlayServerboundPacketIDContainerClick)
	missingButton = AppendVarInt(missingButton, 1)
	missingButton = AppendVarInt(missingButton, 2)
	missingButton = AppendInt16(missingButton, 0)
	if _, err := ParseContainerClick(missingButton); err == nil {
		t.Fatal("缺少鼠标按键应返回错误")
	}
	// 缺少点击类型。
	missingMode := append(packet[:6:6], nil...)
	if _, err := ParseContainerClick(missingMode); err == nil {
		t.Fatal("缺少点击类型应返回错误")
	}
	if _, err := ParseContainerClick(appendServerboundPacket(PlayServerboundPacketIDContainerClose)); err == nil {
		t.Fatal("错误包 ID 应返回错误")
	}
}

// TestServerboundLayoutContainerClose 覆盖 Container Close（0x12）。
func TestServerboundLayoutContainerClose(t *testing.T) {
	packet := appendServerboundPacket(PlayServerboundPacketIDContainerClose)
	packet = AppendVarInt(packet, 5)
	windowID, err := ParseContainerClose(packet)
	if err != nil || windowID != 5 {
		t.Fatalf("window id = %d (err=%v), want 5", windowID, err)
	}
	if _, err := ParseContainerClose(append(packet, 0x00)); err == nil {
		t.Fatal("尾部多余字节应返回错误")
	}
	if _, err := ParseContainerClose(appendServerboundPacket(PlayServerboundPacketIDContainerClose)); err == nil {
		t.Fatal("缺少窗口 ID 应返回错误")
	}
	if _, err := ParseContainerClose(appendServerboundPacket(PlayServerboundPacketIDContainerClick)); err == nil {
		t.Fatal("错误包 ID 应返回错误")
	}
}

// TestServerboundLayoutContainerButtonClick 覆盖 Container Button Click（0x10）：
// 窗口 ID + 按钮编号，两个字段之后不应再有字节。
func TestServerboundLayoutContainerButtonClick(t *testing.T) {
	packet := appendServerboundPacket(PlayServerboundPacketIDContainerButtonClick)
	packet = AppendVarInt(packet, 2)
	packet = AppendVarInt(packet, 7)
	windowID, buttonID, err := ParseContainerButtonClick(packet)
	if err != nil || windowID != 2 || buttonID != 7 {
		t.Fatalf("(window, button) = (%d, %d) (err=%v), want (2, 7)", windowID, buttonID, err)
	}
	if _, _, err := ParseContainerButtonClick(append(packet, 0x00)); err == nil {
		t.Fatal("尾部多余字节应返回错误")
	}
	if _, _, err := ParseContainerButtonClick(appendServerboundPacket(PlayServerboundPacketIDContainerButtonClick)); err == nil {
		t.Fatal("缺少字段应返回错误")
	}
	// 旧实现不校验包 ID；这里确保错误 ID 被拒绝。
	wrongID := appendServerboundPacket(PlayServerboundPacketIDContainerClick)
	wrongID = AppendVarInt(wrongID, 2)
	wrongID = AppendVarInt(wrongID, 7)
	if _, _, err := ParseContainerButtonClick(wrongID); err == nil {
		t.Fatal("错误包 ID 应返回错误")
	}
}

// TestServerboundLayoutPlaceRecipe 覆盖 Place Recipe（0x26）。
func TestServerboundLayoutPlaceRecipe(t *testing.T) {
	packet := appendServerboundPacket(PlayServerboundPacketIDPlaceRecipe)
	packet = AppendVarInt(packet, 4)  // window id
	packet = AppendVarInt(packet, 12) // recipe display id
	packet = AppendBool(packet, true)
	windowID, displayID, makeAll, err := ParsePlaceRecipe(packet)
	if err != nil || windowID != 4 || displayID != 12 || !makeAll {
		t.Fatalf("place recipe = (%d, %d, %v) (err=%v)", windowID, displayID, makeAll, err)
	}

	if _, _, _, err := ParsePlaceRecipe(append(packet, 0x00)); err == nil {
		t.Fatal("尾部多余字节应返回错误")
	}
	missingBool := appendServerboundPacket(PlayServerboundPacketIDPlaceRecipe)
	missingBool = AppendVarInt(missingBool, 0)
	missingBool = AppendVarInt(missingBool, 1)
	if _, _, _, err := ParsePlaceRecipe(missingBool); err == nil {
		t.Fatal("缺少 makeAll 应返回错误")
	}
	invalidBool := append(missingBool, 0x02)
	if _, _, _, err := ParsePlaceRecipe(invalidBool); err == nil {
		t.Fatal("makeAll 非 0/1 应返回错误")
	}
	wrongID := appendServerboundPacket(PlayServerboundPacketIDRecipeBookSeenRecipe)
	wrongID = AppendVarInt(wrongID, 0)
	wrongID = AppendVarInt(wrongID, 1)
	wrongID = AppendBool(wrongID, false)
	if _, _, _, err := ParsePlaceRecipe(wrongID); err == nil {
		t.Fatal("错误包 ID 应返回错误")
	}
}

// TestServerboundLayoutRecipeBookSettings 覆盖配方书设置（0x2D）与
// 查看记录（0x2E）。
func TestServerboundLayoutRecipeBookSettings(t *testing.T) {
	settings := appendServerboundPacket(PlayServerboundPacketIDRecipeBookChangeSettings)
	settings = AppendVarInt(settings, 1) // crafting 配方书
	settings = AppendBool(settings, true)
	settings = AppendBool(settings, true)
	bookID, open, filtering, err := ParseRecipeBookChangeSettings(settings)
	if err != nil || bookID != 1 || !open || !filtering {
		t.Fatalf("settings = (%d, %v, %v) (err=%v)", bookID, open, filtering, err)
	}
	if _, _, _, err := ParseRecipeBookChangeSettings(append(settings, 0x00)); err == nil {
		t.Fatal("尾部多余字节应返回错误")
	}
	if _, _, _, err := ParseRecipeBookChangeSettings(settings[:len(settings)-1]); err == nil {
		t.Fatal("缺少过滤字段应返回错误")
	}
	wrongID := appendServerboundPacket(PlayServerboundPacketIDRecipeBookSeenRecipe)
	wrongID = AppendVarInt(wrongID, 0)
	wrongID = AppendBool(wrongID, false)
	wrongID = AppendBool(wrongID, false)
	if _, _, _, err := ParseRecipeBookChangeSettings(wrongID); err == nil {
		t.Fatal("错误包 ID 应返回错误")
	}

	seen := appendServerboundPacket(PlayServerboundPacketIDRecipeBookSeenRecipe)
	seen = AppendVarInt(seen, 99)
	displayID, err := ParseRecipeBookSeenRecipe(seen)
	if err != nil || displayID != 99 {
		t.Fatalf("display id = %d (err=%v), want 99", displayID, err)
	}
	if _, err := ParseRecipeBookSeenRecipe(append(seen, 0x00)); err == nil {
		t.Fatal("尾部多余字节应返回错误")
	}
	if _, err := ParseRecipeBookSeenRecipe(appendServerboundPacket(PlayServerboundPacketIDRecipeBookSeenRecipe)); err == nil {
		t.Fatal("缺少配方显示编号应返回错误")
	}
	wrongSeenID := appendServerboundPacket(PlayServerboundPacketIDRecipeBookChangeSettings)
	wrongSeenID = AppendVarInt(wrongSeenID, 3)
	if _, err := ParseRecipeBookSeenRecipe(wrongSeenID); err == nil {
		t.Fatal("错误包 ID 应返回错误")
	}
}

// TestServerboundLayoutSelectTrade 覆盖 Select Trade（0x32）。
func TestServerboundLayoutSelectTrade(t *testing.T) {
	packet := appendServerboundPacket(PlayServerboundPacketIDSelectTrade)
	packet = AppendVarInt(packet, 3)
	index, err := ParseSelectTrade(packet)
	if err != nil || index != 3 {
		t.Fatalf("index = %d (err=%v), want 3", index, err)
	}
	if _, err := ParseSelectTrade(append(packet, 0x00)); err == nil {
		t.Fatal("尾部多余字节应返回错误")
	}
	if _, err := ParseSelectTrade(appendServerboundPacket(PlayServerboundPacketIDSelectTrade)); err == nil {
		t.Fatal("缺少报价下标应返回错误")
	}
	if _, err := ParseSelectTrade(appendServerboundPacket(PlayServerboundPacketIDContainerClick)); err == nil {
		t.Fatal("错误包 ID 应返回错误")
	}
}

// TestServerboundLayoutConfirmTeleportation 覆盖 Confirm Teleportation（0x00）。
func TestServerboundLayoutConfirmTeleportation(t *testing.T) {
	packet := appendServerboundPacket(PlayServerboundPacketIDConfirmTeleportation)
	packet = AppendVarInt(packet, 300)
	id, err := ParseConfirmTeleportation(packet)
	if err != nil || id != 300 {
		t.Fatalf("teleport id = %d (err=%v), want 300", id, err)
	}
	if _, err := ParseConfirmTeleportation(append(packet, 0x00)); err == nil {
		t.Fatal("尾部多余字节应返回错误")
	}
	if _, err := ParseConfirmTeleportation(appendServerboundPacket(PlayServerboundPacketIDConfirmTeleportation)); err == nil {
		t.Fatal("缺少 teleport id 应返回错误")
	}
}

// TestServerboundLayoutRenameItem 覆盖 Rename Item（0x2F，协议层）：
// 单个字符串字段，尾部多余字节返回错误。
func TestServerboundLayoutRenameItem(t *testing.T) {
	packet := appendServerboundPacket(PlayServerboundPacketIDRenameItem)
	packet = appendTestString(t, packet, "钻石剑")
	name, err := ParseRenameItem(packet)
	if err != nil || name != "钻石剑" {
		t.Fatalf("name = %q (err=%v)", name, err)
	}
	if _, err := ParseRenameItem(append(packet, 0x00)); err == nil {
		t.Fatal("尾部多余字节应返回错误")
	}
	// 长度前缀声明超过剩余字节。
	truncated := appendServerboundPacket(PlayServerboundPacketIDRenameItem)
	truncated = AppendVarInt(truncated, 64)
	truncated = append(truncated, "abc"...)
	if _, err := ParseRenameItem(truncated); err == nil {
		t.Fatal("截断的字符串应返回错误")
	}
}

// TestServerboundLayoutSwingArmHand 覆盖 Swing Arm（0x3C）的手字段校验：
// InteractionHand 只有 0（主手）与 1（副手）。
func TestServerboundLayoutSwingArmHand(t *testing.T) {
	for _, hand := range []int32{0, 1} {
		packet := appendServerboundPacket(PlayServerboundPacketIDSwingArm)
		packet = AppendVarInt(packet, hand)
		parsed, err := ParseSwingArm(packet)
		if err != nil {
			t.Fatalf("hand %d 应被接受：%v", hand, err)
		}
		if parsed != int(hand) {
			t.Fatalf("hand = %d, want %d", parsed, hand)
		}
	}
	invalid := appendServerboundPacket(PlayServerboundPacketIDSwingArm)
	invalid = AppendVarInt(invalid, 2)
	if _, err := ParseSwingArm(invalid); err == nil {
		t.Fatal("越界的手枚举应返回错误")
	}
	if _, err := ParseSwingArm(appendServerboundPacket(PlayServerboundPacketIDSwingArm)); err == nil {
		t.Fatal("缺少手字段应返回错误")
	}
}

// TestServerboundLayoutConfigurationPackets 覆盖配置阶段收到的
// Keep Alive（0x04）与 Pong（0x05）。
func TestServerboundLayoutConfigurationPackets(t *testing.T) {
	keepAlive := AppendVarInt(nil, ConfigPacketIDKeepAlive)
	keepAlive = AppendInt64(keepAlive, 1<<40)
	id, err := ParseConfigurationKeepAlive(keepAlive)
	if err != nil || id != 1<<40 {
		t.Fatalf("keep alive id = %d (err=%v)", id, err)
	}
	if _, err := ParseConfigurationKeepAlive(keepAlive[:len(keepAlive)-1]); err == nil {
		t.Fatal("截断的 keep alive 应返回错误")
	}
	if _, err := ParseConfigurationKeepAlive(AppendVarInt(nil, ConfigPacketIDPong)); err == nil {
		t.Fatal("错误包 ID 应返回错误")
	}

	pong := AppendVarInt(nil, ConfigPacketIDPong)
	pong = AppendInt32(pong, 4242)
	value, err := ParseConfigurationPong(pong)
	if err != nil || value != 4242 {
		t.Fatalf("pong value = %d (err=%v)", value, err)
	}
	if _, err := ParseConfigurationPong(pong[:len(pong)-1]); err == nil {
		t.Fatal("截断的 pong 应返回错误")
	}
	if _, err := ParseConfigurationPong(AppendVarInt(nil, ConfigPacketIDKeepAlive)); err == nil {
		t.Fatal("错误包 ID 应返回错误")
	}
}

// TestServerboundLayoutVehiclePackets 覆盖 Move Vehicle（0x21）与
// Paddle Boat（0x22）的字段顺序与尾部校验。
func TestServerboundLayoutVehiclePackets(t *testing.T) {
	move := appendServerboundPacket(PlayServerboundPacketIDMoveVehicle)
	move = AppendFloat64(move, 1.5)
	move = AppendFloat64(move, 64)
	move = AppendFloat64(move, -2.5)
	move = AppendFloat32(move, 45)
	move = AppendFloat32(move, -15)
	move = AppendBool(move, true)
	vehicle, err := ParseMoveVehicle(move)
	if err != nil {
		t.Fatal(err)
	}
	if vehicle.X != 1.5 || vehicle.Y != 64 || vehicle.Z != -2.5 || vehicle.Yaw != 45 || vehicle.Pitch != -15 || !vehicle.OnGround {
		t.Fatalf("move vehicle = %+v", vehicle)
	}
	if _, err := ParseMoveVehicle(append(move, 0x00)); err == nil {
		t.Fatal("move vehicle 尾部多余字节应返回错误")
	}
	if _, err := ParseMoveVehicle(move[:len(move)-1]); err == nil {
		t.Fatal("截断的 move vehicle 应返回错误")
	}

	paddle := appendServerboundPacket(PlayServerboundPacketIDPaddleBoat)
	paddle = AppendVarInt(paddle, 8)
	paddle = AppendBool(paddle, true)
	paddle = AppendBool(paddle, true)
	entityID, left, right, err := ParsePaddleBoat(paddle)
	if err != nil || entityID != 8 || !left || !right {
		t.Fatalf("paddle boat = (%d, %v, %v) (err=%v)", entityID, left, right, err)
	}
	if _, _, _, err := ParsePaddleBoat(append(paddle, 0x00)); err == nil {
		t.Fatal("paddle boat 尾部多余字节应返回错误")
	}
	if _, _, _, err := ParsePaddleBoat(paddle[:len(paddle)-1]); err == nil {
		t.Fatal("截断的 paddle boat 应返回错误")
	}
}

// TestServerboundLayoutAllocationLimits 校验计数/长度上限，防止恶意包触发
// 与声明长度成正比的分配或长时间循环。
func TestServerboundLayoutAllocationLimits(t *testing.T) {
	// Known Packs：数量上限 64，且超限时不应按声明数量分配。
	for _, count := range []int32{65, 1000, 1 << 20} {
		packet := AppendVarInt(nil, ConfigServerboundPacketIDKnownPacks)
		packet = AppendVarInt(packet, count)
		if _, err := ParseKnownPacksResponse(packet); err == nil {
			t.Fatalf("known packs 数量 %d 应被拒绝", count)
		}
	}
	negative := AppendVarInt(nil, ConfigServerboundPacketIDKnownPacks)
	negative = AppendVarInt(negative, -1)
	if _, err := ParseKnownPacksResponse(negative); err == nil {
		t.Fatal("负数 known packs 数量应被拒绝")
	}

	// 创造模式槽位：组件数量 > 剩余字节时立即报错（不做大分配）。
	slot := AppendVarInt(nil, PlayServerboundPacketIDSetCreativeSlot)
	slot = AppendInt16(slot, 36)
	slot = AppendVarInt(slot, 1)     // count
	slot = AppendVarInt(slot, 1)     // item id
	slot = AppendVarInt(slot, 1<<24) // added components
	if _, err := ParseSetCreativeSlot(slot); err == nil {
		t.Fatal("组件声明数量超过剩余字节应返回错误")
	}

	// 聊天消息与命令文本上限。
	message := AppendVarInt(nil, PlayServerboundPacketIDChatMessage)
	message = appendTestString(t, message, strings.Repeat("a", MaxChatMessageLength+1))
	if _, err := ParseChatMessage(message); err == nil {
		t.Fatal("超长聊天消息应返回错误")
	}
	command := AppendVarInt(nil, PlayServerboundPacketIDChatCommand)
	command = appendTestString(t, command, strings.Repeat("a", maxChatCommandLength+1))
	if _, err := ParseChatCommand(command); err == nil {
		t.Fatal("超长命令文本应返回错误")
	}
}
