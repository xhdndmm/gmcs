//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package protocol

import "testing"

func BenchmarkOptR601_AppendNBTString(b *testing.B) {
	b.ReportAllocs()
	for b.Loop() {
		_ = AppendNBTString(nil, "Hello, Minecraft world!")
	}
}

func BenchmarkOptR601_AppendNBTTranslatable(b *testing.B) {
	b.ReportAllocs()
	for b.Loop() {
		_ = AppendNBTTranslatable(nil, "chat.disabled.chain_broken")
	}
}

func BenchmarkOptR601_SkipNBT(b *testing.B) {
	payload := AppendNBTTranslatable(nil, "multiplayer.disconnect.server_shutdown")
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		if _, err := SkipNBT(payload, 0); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkOptR601_EncodeTabCompleteResponse(b *testing.B) {
	matches := []string{
		"adventure", "creative", "spectator", "survival",
		"minecraft:stone", "minecraft:dirt", "minecraft:oak_planks", "minecraft:cobblestone",
	}
	b.ReportAllocs()
	for b.Loop() {
		_ = EncodeTabCompleteResponse(42, 10, 4, matches)
	}
}

func BenchmarkOptR601_EncodeDeclareCommands(b *testing.B) {
	cmds := []CommandDef{
		{Name: "help", ArgName: "command", Executable: true},
		{Name: "say", ArgName: "message"},
		{Name: "list", Executable: true},
		{Name: "gamemode", Args: []CommandArg{
			{Name: "gamemode", Parser: GameModeParser, Executable: true, Children: []CommandArg{
				{Name: "target", Parser: EntityParser, Properties: []byte{0x02}, Executable: true},
			}},
		}},
		{Name: "tp", Args: []CommandArg{
			{Name: "location", Parser: Vec3Parser, Executable: true},
			{Name: "targets", Parser: EntityParser, Properties: []byte{0x02}, Children: []CommandArg{
				{Name: "destination", Parser: EntityParser, Properties: []byte{0x03}, Executable: true},
				{Name: "location", Parser: Vec3Parser, Executable: true},
			}},
		}},
		{Name: "give", Args: []CommandArg{
			{Name: "targets", Parser: EntityParser, Properties: []byte{0x02}, Children: []CommandArg{
				{Name: "item", Parser: ItemStackParser, Executable: true, Children: []CommandArg{
					{Name: "count", Parser: BrigadierIntegerParser, Properties: []byte{0x01, 0, 0, 0, 1}, Executable: true},
				}},
			}},
		}},
		{Name: "time", Args: []CommandArg{
			{Name: "set", Literal: true, Children: []CommandArg{
				{Name: "day", Literal: true, Executable: true},
				{Name: "night", Literal: true, Executable: true},
				{Name: "time", Parser: TimeParser, Executable: true},
			}},
			{Name: "add", Literal: true, Children: []CommandArg{
				{Name: "time", Parser: TimeParser, Executable: true},
			}},
		}},
	}
	b.ReportAllocs()
	for b.Loop() {
		_ = EncodeDeclareCommands(cmds)
	}
}

func BenchmarkOptR601_EncodeUpdateAttributes(b *testing.B) {
	attrs := []AttributeSnapshot{
		{AttributeID: AttributeRegistryMaxHealth, Base: 20.0},
		{AttributeID: AttributeRegistryMovementSpeed, Base: 0.1, Modifiers: []AttributeModifierSnapshot{
			{ID: "minecraft:effect.speed", Amount: 0.2, Operation: AttributeOperationAddMultipliedTotal},
		}},
		{AttributeID: AttributeRegistryAttackDamage, Base: 1.0, Modifiers: []AttributeModifierSnapshot{
			{ID: "minecraft:base_attack_damage", Amount: 6.0, Operation: AttributeOperationAddValue},
		}},
		{AttributeID: AttributeRegistryArmor, Base: 8.0, Modifiers: []AttributeModifierSnapshot{
			{ID: "minecraft:armor.chestplate", Amount: 8.0, Operation: AttributeOperationAddValue},
			{ID: "minecraft:armor.boots", Amount: 3.0, Operation: AttributeOperationAddValue},
		}},
	}
	b.ReportAllocs()
	for b.Loop() {
		_ = EncodeUpdateAttributes(300, attrs)
	}
}

func BenchmarkOptR601_EncodeSetObjective(b *testing.B) {
	b.ReportAllocs()
	for b.Loop() {
		_ = EncodeSetObjective("kills", "Player Kills", ObjectiveMethodAdd)
	}
}

func BenchmarkOptR601_EncodeSetScore(b *testing.B) {
	b.ReportAllocs()
	for b.Loop() {
		_ = EncodeSetScore("Steve", "kills", 42)
	}
}

func BenchmarkOptR601_EncodeResetScore(b *testing.B) {
	b.ReportAllocs()
	for b.Loop() {
		_ = EncodeResetScore("Steve", "kills", true)
	}
}

func BenchmarkOptR601_EncodeMoveVehicle(b *testing.B) {
	b.ReportAllocs()
	for b.Loop() {
		_ = EncodeMoveVehicle(128.5, 64.0, -256.25, 90.0, 0.0)
	}
}

func BenchmarkOptR601_EncodeSetPassengers(b *testing.B) {
	passengers := []int32{101, 202, 303, 404}
	b.ReportAllocs()
	for b.Loop() {
		_ = EncodeSetPassengers(50, passengers)
	}
}

func BenchmarkOptR601_EncodeClientboundState(b *testing.B) {
	b.ReportAllocs()
	for b.Loop() {
		_ = EncodeOpenBook(0)
		_ = EncodePing(123456)
		_ = EncodeSetBorderCenter(0.0, 0.0)
		_ = EncodeSetBorderLerpSize(100.0, 200.0, 5000)
		_ = EncodeSetBorderSize(200.0)
		_ = EncodeSetBorderWarningDelay(15)
		_ = EncodeSetBorderWarningDistance(5)
		_ = EncodeSetCamera(300)
		_ = EncodeSetChunkCacheRadius(10)
		_ = EncodeSetSimulationDistance(8)
	}
}
