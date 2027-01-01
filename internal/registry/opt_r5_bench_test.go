package registry

import "testing"

func BenchmarkItemLookups(b *testing.B) {
	stoneID, err := ItemID("minecraft:stone")
	if err != nil {
		b.Fatal(err)
	}
	appleID, err := ItemID("minecraft:apple")
	if err != nil {
		b.Fatal(err)
	}
	pickaxeID, err := ItemID("minecraft:diamond_pickaxe")
	if err != nil {
		b.Fatal(err)
	}
	chestplateID, err := ItemID("minecraft:diamond_chestplate")
	if err != nil {
		b.Fatal(err)
	}
	diamondID, err := ItemID("minecraft:diamond")
	if err != nil {
		b.Fatal(err)
	}
	bookID, err := ItemID("minecraft:enchanted_book")
	if err != nil {
		b.Fatal(err)
	}

	b.Run("ItemName", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			_, _ = ItemName(stoneID)
			_, _ = ItemName(pickaxeID)
		}
	})
	b.Run("Food", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			_, _ = Food(appleID)
			_, _ = Food(stoneID)
		}
	})
	b.Run("PlayerEquippableSlot", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			_ = PlayerEquippableSlot(chestplateID)
			_ = PlayerEquippableSlot(stoneID)
		}
	})
	b.Run("ItemTool", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			_, _ = ItemTool(pickaxeID)
			_, _ = ItemTool(stoneID)
		}
	})
	b.Run("MaxDamage", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			_, _ = MaxDamage(pickaxeID)
			_, _ = MaxDamage(stoneID)
		}
	})
	b.Run("ArmorStats", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			_, _ = ArmorStats(chestplateID)
			_, _ = ArmorStats(stoneID)
		}
	})
	b.Run("IsRepairMaterial", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			_ = IsRepairMaterial(pickaxeID, diamondID)
			_ = IsRepairMaterial(pickaxeID, stoneID)
		}
	})
	b.Run("ItemDisplayName", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			_, _ = ItemDisplayName(pickaxeID)
		}
	})
	b.Run("HasStoredEnchantments", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			_ = HasStoredEnchantments(bookID)
			_ = HasStoredEnchantments(stoneID)
		}
	})
	b.Run("StaticEntryID", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			_, _ = StaticEntryID("minecraft:entity_type", "minecraft:zombie")
			_, _ = StaticEntryID("minecraft:sound_event", "minecraft:entity.zombie.hurt")
		}
	})
}

func BenchmarkStateLookups(b *testing.B) {
	leverState, ok := BlockStateWithProps("minecraft:lever", map[string]string{
		"face":    "wall",
		"facing":  "north",
		"powered": "false",
	})
	if !ok {
		b.Fatal("lever state not found")
	}
	wheatBase, err := BlockStateID("minecraft:wheat")
	if err != nil {
		b.Fatal(err)
	}
	farmlandState, ok := FarmlandStateWithMoisture(3)
	if !ok {
		b.Fatal("farmland state not found")
	}
	anvilState, err := BlockStateID("minecraft:anvil")
	if err != nil {
		b.Fatal(err)
	}
	lecternState, err := BlockStateID("minecraft:lectern")
	if err != nil {
		b.Fatal(err)
	}
	leverProps := map[string]string{"face": "wall", "facing": "north", "powered": "false"}
	emptyProps := map[string]string{}
	singleProp := map[string]string{"moisture": "3"}
	stairProps := map[string]string{"facing": "east", "half": "top", "shape": "straight"}
	doorProps := map[string]string{"facing": "north", "half": "lower", "hinge": "left", "open": "false", "powered": "false"}

	b.Run("StateProps_Hit", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			_, _, _ = StateProps(leverState)
		}
	})
	b.Run("StateProps_Miss", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			_, _, _ = StateProps(1)
		}
	})
	b.Run("BlockStateWithProps_0", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			_, _ = BlockStateWithProps("minecraft:stone", emptyProps)
		}
	})
	b.Run("BlockStateWithProps_1", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			_, _ = BlockStateWithProps("minecraft:farmland", singleProp)
		}
	})
	b.Run("BlockStateWithProps_3", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			_, _ = BlockStateWithProps("minecraft:lever", leverProps)
		}
	})
	b.Run("StateWithProps_Stair", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			_, _ = StateWithProps("minecraft:oak_stairs", stairProps)
		}
	})
	b.Run("StateWithProps_Door", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			_, _ = StateWithProps("minecraft:oak_door", doorProps)
		}
	})
	b.Run("BlockStateRangeOf", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			_, _ = BlockStateRangeOf(wheatBase)
			_, _ = BlockStateRangeOf(leverState)
		}
	})
	b.Run("BlockStateAge", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			_, _ = BlockStateAge(wheatBase + 3)
		}
	})
	b.Run("FarmlandMoisture", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			_, _ = FarmlandMoisture(farmlandState)
		}
	})
	b.Run("AnvilDamageNext", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			_, _ = AnvilDamageNext(anvilState)
		}
	})
	b.Run("LecternStateHasBook", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			_, _ = LecternStateHasBook(lecternState)
		}
	})
}

func BenchmarkPlacementStates(b *testing.B) {
	doorProps := map[string]string{"facing": "south", "half": "lower", "hinge": "right"}
	trapProps := map[string]string{"facing": "west", "half": "top"}
	gateProps := map[string]string{"facing": "east"}
	signProps := map[string]string{"rotation": "12"}

	b.Run("DoorState_ClosedUnpowered", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			_, _ = DoorState("minecraft:oak_door", doorProps)
		}
	})
	b.Run("TrapdoorState_ClosedUnpowered", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			_, _ = TrapdoorState("minecraft:oak_trapdoor", trapProps)
		}
	})
	b.Run("FenceGateState_ClosedUnpowered", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			_, _ = FenceGateState("minecraft:oak_fence_gate", gateProps)
		}
	})
	b.Run("SignState_Standing", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			_, _ = SignState("minecraft:oak_sign", signProps)
		}
	})
}

func BenchmarkRecipes(b *testing.B) {
	planks, _ := ItemID("minecraft:oak_planks")
	stick, _ := ItemID("minecraft:stick")
	diamond, _ := ItemID("minecraft:diamond")
	log, _ := ItemID("minecraft:oak_log")
	ironOre, _ := ItemID("minecraft:iron_ore")
	goldIngot, _ := ItemID("minecraft:gold_ingot")
	netheriteIngot, _ := ItemID("minecraft:netherite_ingot")
	netheriteTemplate, _ := ItemID("minecraft:netherite_upgrade_smithing_template")
	diamondPickaxe, _ := ItemID("minecraft:diamond_pickaxe")
	dirt, _ := ItemID("minecraft:dirt")

	stickGrid := []int32{planks, 0, planks, 0}
	pickGrid := []int32{diamond, diamond, diamond, 0, stick, 0, 0, stick, 0}
	shapelessGrid := []int32{log, 0, 0, 0}
	missGrid := []int32{dirt, stick, 0, 0, dirt, 0, 0, 0, dirt}

	b.Run("MatchCraftingResult_Shaped2x2", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			_, _ = MatchCraftingResult(stickGrid, 2, 2)
		}
	})
	b.Run("MatchCraftingResult_Shaped3x3", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			_, _ = MatchCraftingResult(pickGrid, 3, 3)
		}
	})
	b.Run("MatchCraftingResult_Shapeless", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			_, _ = MatchCraftingResult(shapelessGrid, 2, 2)
		}
	})
	b.Run("MatchCraftingResult_Miss", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			_, _ = MatchCraftingResult(missGrid, 3, 3)
		}
	})
	b.Run("CookingRecipeFor", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			_, _ = CookingRecipeFor(CookingSmelting, ironOre)
		}
	})
	b.Run("MatchSmithing", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			_, _ = MatchSmithing(netheriteTemplate, diamondPickaxe, netheriteIngot)
		}
	})
	b.Run("TrimMaterialForItem", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			_, _ = TrimMaterialForItem(goldIngot)
		}
	})
}

func BenchmarkEnchantLookups(b *testing.B) {
	sharpID, ok := EnchantmentID("minecraft:sharpness")
	if !ok {
		b.Fatal("sharpness not found")
	}
	curseID, ok := EnchantmentID("minecraft:binding_curse")
	if !ok {
		b.Fatal("binding_curse not found")
	}
	pickID, _ := ItemID("minecraft:diamond_pickaxe")

	b.Run("EnchantmentID", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			_, _ = EnchantmentID("minecraft:sharpness")
		}
	})
	b.Run("EnchantmentIsCurse", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			_ = EnchantmentIsCurse(curseID)
			_ = EnchantmentIsCurse(sharpID)
		}
	})
	b.Run("InEnchantingTable", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			_ = InEnchantingTable(sharpID)
			_ = InEnchantingTable(curseID)
		}
	})
	b.Run("EnchantableValue", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			_, _ = EnchantableValue(pickID)
		}
	})
}
