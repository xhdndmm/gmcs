//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package protocol

import (
	"bytes"
	"testing"
)

// FuzzServerboundParsers 对全部 serverbound 解析器做无断言模糊测试：
// 任意字节输入只能返回错误，绝不能 panic（读循环 panic 会终止整个服务器）。
func FuzzServerboundParsers(f *testing.F) {
	seeds := [][]byte{
		{},
		{0},
		{0, 0},
		{0, 0, 0, 0},
		{0xff, 0xff, 0xff, 0xff, 0x7f},
		{0x08, 0, 'h', 'i', 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0},
	}
	seeds = append(seeds, bytes.Repeat([]byte{0x0a}, 64))
	for _, seed := range seeds {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		defer func() {
			if recovered := recover(); recovered != nil {
				t.Fatalf("panic on %x: %v", data, recovered)
			}
		}()
		DecodeVarInt(data)
		ParseLoginStart(data)
		ParseHandshake(data)
		ParseEncryptionResponse(data)
		ParseKnownPacksResponse(data)
		ParseClientInformation(data)
		ParseFinishConfigurationAck(data)
		ParseConfigurationKeepAlive(data)
		ParseConfigurationPong(data)
		ParseAcceptCodeOfConduct(data)
		ParseCookieResponse(data)
		ParseCustomClickAction(data)
		DecodeCustomClickAction(data)
		ParseChunkBatchReceived(data)
		ParsePlayKeepAlive(data)
		ParseConfirmTeleportation(data)
		ParsePlayClientCommand(data)
		ParsePlayerInput(data)
		ParsePlayerAction(data)
		ParseUseItemOn(data)
		ParseUseItem(data)
		ParseSetCarriedItem(data)
		ParseSetCreativeSlot(data)
		ParseSwingArm(data)
		ParseChatMessage(data)
		ParsePlayerPosition(data)
		ParsePlayerPositionRotation(data)
		ParsePlayerRotation(data)
		ParseChatSessionUpdate(data)
		ParseSignedChatMessage(data)
		ParseInteract(data)
		ParseInteractDetails(data)
		ParseMoveVehicle(data)
		ParsePaddleBoat(data)
		ParseContainerButtonClick(data)
		ParsePlaceRecipe(data)
		ParseRecipeBookChangeSettings(data)
		ParseRecipeBookSeenRecipe(data)
		ParseContainerClick(data)
		ParseContainerClose(data)
		ParseRenameItem(data)
		ParseSetBeaconEffect(data)
		ParseSlotItem(data)
		ParseSelectTrade(data)
		ParseTabCompleteRequest(data)
		ParseChatCommand(data)
		ParseChangeGameMode(data)
		SkipNBT(data, 0)
		ReadPacket(bytes.NewReader(data))
		ReadPacketWithCompression(bytes.NewReader(data), 256)
	})
}

// FuzzCompressedPacketFraming 针对数据包分帧与 zlib 压缩解码做专项模糊测试，
// 验证恶意长度字段、截断流与损坏的压缩负载只能返回错误，绝不 panic 或 OOM。
func FuzzCompressedPacketFraming(f *testing.F) {
	f.Add([]byte{0x02, 0x00, 0x00}, int32(256))
	f.Add([]byte{0x05, 0x01, 0x78, 0x9c, 0x03, 0x00}, int32(1))
	f.Add([]byte{0xff, 0xff, 0xff, 0xff, 0x0f}, int32(64))
	f.Fuzz(func(t *testing.T, data []byte, threshold int32) {
		defer func() {
			if recovered := recover(); recovered != nil {
				t.Fatalf("panic in framing fuzz (threshold=%d): %v", threshold, recovered)
			}
		}()
		_, _ = ReadPacket(bytes.NewReader(data))
		_, _ = ReadPacketWithCompression(bytes.NewReader(data), threshold)
	})
}

// FuzzComponentAndNBTDecoders 针对 1.21.11 物品组件与 NBT 跳过解析器做专项模糊测试。
func FuzzComponentAndNBTDecoders(f *testing.F) {
	f.Add([]byte{0x0a, 0x00}, int32(0))
	f.Add([]byte{0x01, 0x02, 0x03, 0x04, 0x05}, int32(1))
	f.Add(bytes.Repeat([]byte{0x0a}, 32), int32(12))
	f.Fuzz(func(t *testing.T, data []byte, compID int32) {
		defer func() {
			if recovered := recover(); recovered != nil {
				t.Fatalf("panic in component/NBT fuzz (compID=%d): %v", compID, recovered)
			}
		}()
		_, _ = SkipNBT(data, 0)
		_, _ = DecodeComponentPayload(data, 0, compID)
	})
}
