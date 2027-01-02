package protocol

import "testing"

func BenchmarkR1901ParseLoginStart(b *testing.B) {
	var pkt []byte
	pkt = AppendVarInt(pkt, LoginPacketIDStart)
	pkt = AppendString(pkt, "StevePlayer")
	var uuid [16]byte
	for i := range uuid {
		uuid[i] = byte(i + 1)
	}
	pkt = append(pkt, uuid[:]...)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := ParseLoginStart(pkt); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkR1901EncodeLoginSuccessWithProperties(b *testing.B) {
	var uuid [16]byte
	for i := range uuid {
		uuid[i] = byte(i + 1)
	}
	props := []GameProfileProperty{
		{Name: "textures", Value: "eyJ0ZXh0dXJlcyI6eyJTS0lOIjp7InVybCI6Imh0dHA6Ly90ZXh0dXJlcy5taW5lY3JhZnQubmV0L3RleHR1cmUvYWJjIn19fQ==", Signature: "sig1234567890abcdef", Signed: true},
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = EncodeLoginSuccessWithProperties(uuid, "StevePlayer", props)
	}
}

func BenchmarkR1901EncodeSetCompression(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = EncodeSetCompression(256)
	}
}

func BenchmarkR1901EncodeLoginDisconnect(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = EncodeLoginDisconnect("Server is shutting down")
	}
}

func BenchmarkR1901OfflineUUID(b *testing.B) {
	b.ReportAllocs()
	var sink [16]byte
	for i := 0; i < b.N; i++ {
		sink = OfflineUUID("StevePlayer")
	}
	_ = sink
}

func BenchmarkR1901EncodeBossBarAdd(b *testing.B) {
	var uuid [16]byte
	titleNBT := AppendNBTString(nil, "Ender Dragon")
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = EncodeBossBarAdd(uuid, titleNBT, 0.75, BossBarColorPurple, BossBarOverlayProgress, BossBarFlagDarkenSky)
	}
}

func BenchmarkR1901EncodeBossBarAddString(b *testing.B) {
	var uuid [16]byte
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = EncodeBossBarAddString(uuid, "Ender Dragon", 0.75, BossBarColorPurple, BossBarOverlayProgress, BossBarFlagDarkenSky)
	}
}

func BenchmarkR1901EncodeBossBarAddTranslatable(b *testing.B) {
	var uuid [16]byte
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = EncodeBossBarAddTranslatable(uuid, "entity.minecraft.ender_dragon", 0.75, BossBarColorPurple, BossBarOverlayProgress, BossBarFlagDarkenSky)
	}
}

func BenchmarkR1901EncodeBossBarHealth(b *testing.B) {
	var uuid [16]byte
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = EncodeBossBarHealth(uuid, 0.5)
	}
}

func BenchmarkR1901EncodeBossBarStyle(b *testing.B) {
	var uuid [16]byte
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = EncodeBossBarStyle(uuid, BossBarColorRed, BossBarOverlayNotched10)
	}
}

func BenchmarkR1901CustomStatLookup(b *testing.B) {
	b.ReportAllocs()
	var sink int32
	for i := 0; i < b.N; i++ {
		id, _ := CustomStatID("minecraft:raid_win")
		name, _ := CustomStatName(CustomStatRaidWin)
		sink += id + int32(len(name))
	}
	_ = sink
}

func BenchmarkR1901EncodeAwardStatistics(b *testing.B) {
	entries := make([]StatisticEntry, 32)
	for i := range entries {
		entries[i] = StatisticEntry{Category: StatTypeCustom, Stat: int32(i), Value: int32(i * 100)}
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = EncodeAwardStatistics(entries)
	}
}

func BenchmarkR1901ValidIdentifier(b *testing.B) {
	b.ReportAllocs()
	var sink bool
	for i := 0; i < b.N; i++ {
		sink = ValidIdentifier("minecraft:textures/entity/player/wide/steve")
	}
	_ = sink
}

func BenchmarkR1901EncodeCookieRequest(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = EncodeCookieRequest("minecraft:session_token")
	}
}

func BenchmarkR1901ParseCookieResponse(b *testing.B) {
	var pkt []byte
	pkt = AppendVarInt(pkt, PlayServerboundPacketIDCookieResponse)
	pkt = AppendString(pkt, "minecraft:session_token")
	pkt = append(pkt, 1)
	payload := make([]byte, 32)
	pkt = AppendVarInt(pkt, int32(len(payload)))
	pkt = append(pkt, payload...)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := ParseCookieResponse(pkt); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkR1901EncodeClientboundState(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = EncodeSetBorderCenter(10.5, -20.5)
		_ = EncodeSetBorderLerpSize(100, 200, 5000)
		_ = EncodeSetBorderSize(150)
		_ = EncodePing(42)
		_ = EncodeOpenBook(0)
		_ = EncodeSetCamera(123)
		_ = EncodeSetChunkCacheRadius(10)
		_ = EncodeSetSimulationDistance(8)
	}
}

func BenchmarkR1901EncodePlayShowDialog(b *testing.B) {
	inline := []byte{0x0a, 0x00}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = EncodePlayShowDialog(5, nil)
		_ = EncodePlayShowDialog(-1, inline)
		_ = EncodeConfigShowDialog(inline)
	}
}

func BenchmarkR1901ParseCustomClickAction(b *testing.B) {
	var pkt []byte
	pkt = AppendVarInt(pkt, PlayServerboundPacketIDCustomClickAction)
	pkt = AppendString(pkt, "minecraft:confirm_button")
	pkt = append(pkt, 1, 0x0a, 0x00)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := ParseCustomClickAction(pkt); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkR1901EncodeMoveVehicle(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = EncodeMoveVehicle(12.5, 64.0, -33.25, 90.0, 0.0)
	}
}

func BenchmarkR1901ParseMoveVehicle(b *testing.B) {
	var pkt []byte
	pkt = AppendVarInt(pkt, PlayServerboundPacketIDMoveVehicle)
	pkt = AppendFloat64(pkt, 12.5)
	pkt = AppendFloat64(pkt, 64.0)
	pkt = AppendFloat64(pkt, -33.25)
	pkt = AppendFloat32(pkt, 90.0)
	pkt = AppendFloat32(pkt, 0.0)
	pkt = AppendBool(pkt, true)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := ParseMoveVehicle(pkt); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkR1901EncodeSetPassengers(b *testing.B) {
	passengers := []int32{10, 11, 12, 13}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = EncodeSetPassengers(100, passengers)
	}
}

func BenchmarkR1901EncodeMovingPistonBlockEntity(b *testing.B) {
	props := map[string]string{
		"facing": "north",
		"lit":    "false",
		"half":   "bottom",
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = EncodeMovingPistonBlockEntity(10, 64, -20, "north", "minecraft:oak_stairs", props, 0.5, true, false)
	}
}

func BenchmarkR1901EncodeUpdateAttributes(b *testing.B) {
	attrs := []AttributeSnapshot{
		{
			AttributeID: AttributeRegistryMaxHealth,
			Base:        20.0,
			Modifiers: []AttributeModifierSnapshot{
				{ID: "minecraft:effect.health_boost", Amount: 4.0, Operation: AttributeOperationAddValue},
			},
		},
		{
			AttributeID: AttributeRegistryMovementSpeed,
			Base:        0.1,
			Modifiers: []AttributeModifierSnapshot{
				{ID: "minecraft:sprinting", Amount: 0.3, Operation: AttributeOperationAddMultipliedTotal},
			},
		},
		{
			AttributeID: AttributeRegistryAttackDamage,
			Base:        1.0,
			Modifiers: []AttributeModifierSnapshot{
				{ID: "minecraft:base_attack_damage", Amount: 6.0, Operation: AttributeOperationAddValue},
			},
		},
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = EncodeUpdateAttributes(1, attrs)
	}
}

func BenchmarkR1901ParseSignUpdate(b *testing.B) {
	var pkt []byte
	pkt = AppendVarInt(pkt, PlayServerboundPacketIDSignUpdate)
	pkt = AppendInt64(pkt, PackPosition(10, 64, -20))
	pkt = AppendBool(pkt, true)
	pkt = AppendString(pkt, "Line one text")
	pkt = AppendString(pkt, "Line two text")
	pkt = AppendString(pkt, "Line three text")
	pkt = AppendString(pkt, "Line four text")
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := ParseSignUpdate(pkt); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkR1901EncodeOpenSignEditor(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = EncodeOpenSignEditor(10, 64, -20, true)
	}
}
