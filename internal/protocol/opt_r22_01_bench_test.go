//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package protocol

import "testing"

func BenchmarkR2201EncodeUpdateRecipes(b *testing.B) {
	sets := []PropertySetEntry{
		{Name: "minecraft:smithing_base", Items: []int32{1, 2, 3, 4, 5, 6, 7, 8, 9, 10}},
		{Name: "minecraft:smithing_template", Items: []int32{11, 12, 13, 14}},
		{Name: "minecraft:smithing_addition", Items: []int32{15, 16, 17, 18, 19, 20}},
		{Name: "minecraft:furnace_input", Items: []int32{100, 101, 102, 103, 104, 105, 106, 107}},
		{Name: "minecraft:blast_furnace_input", Items: []int32{200, 201, 202, 203}},
	}
	stonecutter := []StonecutterRecipeEntry{
		{Input: []int32{1}, ResultItem: 2, ResultCount: 2},
		{Input: []int32{3, 4}, ResultItem: 5, ResultCount: 1},
		{Input: []int32{10}, ResultItem: 11, ResultCount: 4},
		{Input: []int32{20, 21, 22}, ResultItem: 23, ResultCount: 1},
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = EncodeUpdateRecipes(sets, stonecutter)
	}
}

func BenchmarkR2201EncodeRecipeBookAdd(b *testing.B) {
	entries := []RecipeBookAddItem{
		{
			DisplayID:       1,
			Category:        RecipeCategoryCraftingBuildingBlocks,
			HasRequirements: true,
			Requirements:    [][]int32{{1, 2, 3}, {4}},
			Display: RecipeDisplay{
				Type:            RecipeDisplayCraftingShaped,
				Width:           2,
				Height:          2,
				Ingredients:     [][]int32{{1, 2}, {3}, {4}, {5}},
				ResultItem:      10,
				ResultCount:     4,
				CraftingStation: 50,
			},
		},
		{
			DisplayID:       2,
			Category:        RecipeCategoryFurnaceBlocks,
			HasRequirements: true,
			Requirements:    [][]int32{{12}},
			Display: RecipeDisplay{
				Type:            RecipeDisplayFurnace,
				Ingredients:     [][]int32{{12}},
				ResultItem:      13,
				ResultCount:     1,
				CraftingStation: 60,
				Duration:        200,
				Experience:      0.7,
			},
		},
		{
			DisplayID:       3,
			Category:        RecipeCategoryStonecutter,
			HasRequirements: false,
			Display: RecipeDisplay{
				Type:            RecipeDisplayStonecutter,
				Ingredients:     [][]int32{{20}},
				ResultItem:      21,
				ResultCount:     2,
				CraftingStation: 70,
			},
		},
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = EncodeRecipeBookAdd(entries, true)
	}
}

func BenchmarkR2201EncodePlaceGhostRecipe(b *testing.B) {
	display := RecipeDisplay{
		Type:            RecipeDisplayCraftingShaped,
		Width:           3,
		Height:          3,
		Ingredients:     [][]int32{{1}, {2}, {3}, {4, 5}, {6}, {}, {7}, {8}, {9}},
		ResultItem:      42,
		ResultCount:     1,
		CraftingStation: 50,
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = EncodePlaceGhostRecipe(1, display)
	}
}

func BenchmarkR2201ParsePlaceRecipe(b *testing.B) {
	pkt := []byte{PlayServerboundPacketIDPlaceRecipe, 1, 42, 1}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, _, _, err := ParsePlaceRecipe(pkt)
		if err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkR2201ParseContainerButtonClick(b *testing.B) {
	pkt := []byte{PlayServerboundPacketIDContainerButtonClick, 2, 5}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, _, err := ParseContainerButtonClick(pkt)
		if err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkR2201ParseSlotItem(b *testing.B) {
	pkt := []byte{64, 1, 0, 0}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, _, err := ParseSlotItem(pkt)
		if err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkR2201ChatSignaturePayload(b *testing.B) {
	var sender, session [16]byte
	lastSeen := [][]byte{make([]byte, 256), make([]byte, 256)}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = ChatSignaturePayload(sender, session, 7, 123456, 1700000000000, "hello world!", lastSeen)
	}
}

func BenchmarkR2201EncodePlayerInfoChatSession(b *testing.B) {
	var uuid, sessUUID [16]byte
	sess := ChatSession{
		SessionUUID:  sessUUID,
		ExpireTime:   1700000000000,
		PublicKey:    make([]byte, 162),
		KeySignature: make([]byte, 256),
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = EncodePlayerInfoChatSession(uuid, sess)
	}
}

func BenchmarkR2201MarshalSignedChatCommand(b *testing.B) {
	cmd := SignedChatCommand{
		Command:   "/msg Steve hello there",
		Timestamp: 1700000000000,
		Salt:      987654321,
		ArgumentSignatures: []SignedChatCommandArgument{
			{Name: "message", Signature: make([]byte, MaxChatSignatureLength)},
		},
		LastSeenOffset:       3,
		LastSeenAcknowledged: [3]byte{0x07, 0x00, 0x00},
		LastSeenChecksum:     42,
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, err := MarshalSignedChatCommand(cmd)
		if err != nil {
			b.Fatal(err)
		}
	}
}
