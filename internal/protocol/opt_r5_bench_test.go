package protocol

import (
	"bytes"
	"testing"
)

func BenchmarkEncodePongResponse(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = EncodePongResponse(1234567890)
	}
}

func BenchmarkSignedChatCommandRoundTrip(b *testing.B) {
	sig := bytes.Repeat([]byte{0xAB}, MaxChatSignatureLength)
	cmd := SignedChatCommand{
		Command:   "say hello world from benchmark",
		Timestamp: 1700000000000,
		Salt:      987654321,
		ArgumentSignatures: []SignedChatCommandArgument{
			{Name: "message", Signature: sig},
			{Name: "target", Signature: sig},
			{Name: "extra", Signature: sig},
		},
		LastSeenOffset:       3,
		LastSeenAcknowledged: [3]byte{0x07, 0x00, 0x00},
		LastSeenChecksum:     42,
	}
	encoded, err := MarshalSignedChatCommand(cmd)
	if err != nil {
		b.Fatal(err)
	}
	b.Run("Marshal", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			if _, err := MarshalSignedChatCommand(cmd); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("Parse", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			if _, err := ParseSignedChatCommand(encoded); err != nil {
				b.Fatal(err)
			}
		}
	})
}

func BenchmarkContainerEncoders(b *testing.B) {
	slots := make([][]byte, 36)
	for i := range slots {
		if i%3 == 0 {
			slots[i] = []byte{0x00}
		} else {
			slots[i] = []byte{0x01, 0x40, 0x00, 0x00}
		}
	}
	carried := []byte{0x01, 0x01, 0x00, 0x00}
	b.Run("OpenScreen", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			_ = EncodeOpenScreen(1, MenuTypeGeneric9x3, "Chest")
		}
	})
	b.Run("MountScreenOpen", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			_ = EncodeMountScreenOpen(1, 5, 100)
		}
	})
	b.Run("SetContent", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			_ = EncodeContainerSetContent(0, 7, slots, carried)
		}
	})
	b.Run("SetSlot", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			_ = EncodeSetContainerSlot(0, 7, 12, carried)
		}
	})
	b.Run("SetCursorItem", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			_ = EncodeSetCursorItem(carried)
		}
	})
	b.Run("SetProperty", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			_ = EncodeSetContainerProperty(1, 2, 120)
		}
	})
	b.Run("Close", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			_ = EncodeContainerClose(1)
		}
	})
}

func BenchmarkChatEncodersAndHelpers(b *testing.B) {
	var uuid [16]byte
	uuid[0] = 1
	session := ChatSession{
		SessionUUID:  uuid,
		ExpireTime:   1700000000000,
		PublicKey:    bytes.Repeat([]byte{0x11}, 294),
		KeySignature: bytes.Repeat([]byte{0x22}, 256),
	}
	encoded := EncodePlayerInfoChatSession(uuid, session)
	_ = encoded

	var update []byte
	update = AppendVarInt(update, PlayServerboundPacketIDChatSessionUpdate)
	update = append(update, session.SessionUUID[:]...)
	update = AppendInt64(update, session.ExpireTime)
	update = AppendVarInt(update, int32(len(session.PublicKey)))
	update = append(update, session.PublicKey...)
	update = AppendVarInt(update, int32(len(session.KeySignature)))
	update = append(update, session.KeySignature...)

	b.Run("EncodePlayerInfoChatSession", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			_ = EncodePlayerInfoChatSession(uuid, session)
		}
	})
	b.Run("ParseChatSessionUpdate", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			if _, err := ParseChatSessionUpdate(update); err != nil {
				b.Fatal(err)
			}
		}
	})
	msg := SignedChatMessage{Acknowledged: [3]byte{0x55, 0x0A, 0x04}}
	b.Run("AcknowledgedLength", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			_ = msg.AcknowledgedLength()
		}
	})
}

func BenchmarkRecipeEncoders(b *testing.B) {
	propSets := []PropertySetEntry{
		{Name: "minecraft:smithing_base", Items: []int32{1, 2, 3, 4, 5, 6, 7, 8}},
		{Name: "minecraft:smithing_template", Items: []int32{10, 11, 12, 13}},
		{Name: "minecraft:furnace_input", Items: []int32{20, 21, 22, 23, 24, 25, 26, 27, 28, 29}},
	}
	stonecutter := make([]StonecutterRecipeEntry, 16)
	for i := range stonecutter {
		stonecutter[i] = StonecutterRecipeEntry{
			Input:       []int32{1, 2, 3},
			ResultItem:  int32(100 + i),
			ResultCount: 2,
		}
	}
	bookEntries := make([]RecipeBookAddItem, 32)
	for i := range bookEntries {
		bookEntries[i] = RecipeBookAddItem{
			DisplayID:       int32(i + 1),
			Category:        RecipeCategoryCraftingBuildingBlocks,
			HasRequirements: true,
			Requirements:    [][]int32{{1, 2}, {3}},
			Display: RecipeDisplay{
				Type:            RecipeDisplayCraftingShaped,
				Width:           2,
				Height:          2,
				Ingredients:     [][]int32{{1, 2}, {1}, {3}, {3}},
				ResultItem:      int32(200 + i),
				ResultCount:     4,
				CraftingStation: 58,
			},
		}
	}
	removeIDs := make([]int32, 32)
	for i := range removeIDs {
		removeIDs[i] = int32(i + 1)
	}
	b.Run("UpdateRecipes", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			_ = EncodeUpdateRecipes(propSets, stonecutter)
		}
	})
	b.Run("RecipeBookAdd", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			_ = EncodeRecipeBookAdd(bookEntries, true)
		}
	})
	b.Run("RecipeBookSettings", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			_ = EncodeRecipeBookSettings(
				RecipeBookSetting{Open: true, Filtering: false},
				RecipeBookSetting{Open: false, Filtering: true},
				RecipeBookSetting{Open: false, Filtering: false},
				RecipeBookSetting{Open: true, Filtering: true},
			)
		}
	})
	b.Run("RecipeBookRemove", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			_ = EncodeRecipeBookRemove(removeIDs)
		}
	})
	b.Run("PlaceGhostRecipe", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			_ = EncodePlaceGhostRecipe(1, bookEntries[0].Display)
		}
	})
}
