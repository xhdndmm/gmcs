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
		ParseSelectTrade(data)
		ParseTabCompleteRequest(data)
		ParseChatCommand(data)
		ParseChangeGameMode(data)
		SkipNBT(data, 0)
		ReadPacket(bytes.NewReader(data))
		ReadPacketWithCompression(bytes.NewReader(data), 256)
	})
}
