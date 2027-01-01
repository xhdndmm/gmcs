//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package protocol

import "testing"

var (
	optR701SinkBytes  []byte
	optR701SinkInt    int
	optR701SinkError  error
	optR701TestUUID   = [16]byte{0x01, 0x23, 0x45, 0x67, 0x89, 0xab, 0xcd, 0xef, 0xfe, 0xdc, 0xba, 0x98, 0x76, 0x54, 0x32, 0x10}
	optR701TestSecret = "velocity-test-forwarding-secret"
	optR701TestInfo   = VelocityPlayerInfo{
		Version: 1,
		Address: "127.0.0.1",
		UUID:    optR701TestUUID,
		Name:    "Steve",
		Properties: []GameProfileProperty{
			{Name: "textures", Value: "eyJ0aW1lc3RhbXAiOjEyMzQ1fQ==", Signed: true, Signature: "sig1234567890abcdef"},
		},
	}
	optR701TestSoundSource = int32(2)
	optR701TestEntries     = []EquipmentSlotEntry{
		{Slot: EquipmentMainHand, Data: []byte{0x01, 0xa8, 0x07, 0x00, 0x00}},
		{Slot: EquipmentHead, Data: []byte{0x01, 0xca, 0x07, 0x00, 0x00}},
		{Slot: EquipmentChest, Data: []byte{0x00}},
	}
	optR701TestTeamParams = TeamParameters{
		DisplayName:       "Red Team",
		Options:           TeamOptionFriendlyFire | TeamOptionSeeFriendlyInvisibles,
		NametagVisibility: 0,
		CollisionRule:     0,
		Color:             12,
		Prefix:            "[RED] ",
		Suffix:            " !",
	}
	optR701TestTeamPlayers = []string{"Alice", "Bob", "Charlie", "Dave"}
	optR701TestPistonProps = map[string]string{
		"facing":   "north",
		"extended": "true",
		"type":     "normal",
	}
	optR701TestWaypoint = TrackedWaypoint{
		UUID: optR701TestUUID,
		Icon: WaypointIcon{
			Style:    "minecraft:default",
			HasColor: true,
			Color:    0x33AAFF,
		},
		Type: WaypointTypeVec3i,
		X:    128,
		Y:    64,
		Z:    -256,
	}
)

func BenchmarkOptR701_EncodeLoginPluginRequest(b *testing.B) {
	data := []byte{0x01, 0x02, 0x03, 0x04}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		optR701SinkBytes = EncodeLoginPluginRequest(42, VelocityForwardingChannel, data)
	}
}

func BenchmarkOptR701_MarshalVelocityPlayerInfo(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		optR701SinkBytes = MarshalVelocityPlayerInfo(optR701TestInfo, optR701TestSecret)
	}
}

func BenchmarkOptR701_ParseVelocityPlayerInfo(b *testing.B) {
	payload := MarshalVelocityPlayerInfo(optR701TestInfo, optR701TestSecret)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, optR701SinkError = ParseVelocityPlayerInfo(payload, optR701TestSecret)
	}
}

func BenchmarkOptR701_EncodeSetEquipment(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		optR701SinkBytes = EncodeSetEquipment(1234, optR701TestEntries)
	}
}

func BenchmarkOptR701_EncodeUpdateMobEffect(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		optR701SinkBytes = EncodeUpdateMobEffect(1234, 1, 0, 600, MobEffectFlagVisible|MobEffectFlagShowIcon)
	}
}

func BenchmarkOptR701_EncodeRemoveMobEffect(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		optR701SinkBytes = EncodeRemoveMobEffect(1234, 1)
	}
}

func BenchmarkOptR701_EncodeLevelParticles(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		optR701SinkBytes = EncodeLevelParticles(10.5, 64.0, -20.25, 0.5, 0.5, 0.5, 0.1, 8, 23, false)
	}
}

func BenchmarkOptR701_EncodeStopSound(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		optR701SinkBytes = EncodeStopSound(&optR701TestSoundSource, "minecraft:entity.generic.explode")
	}
}

func BenchmarkOptR701_EncodeBossBarAddString(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		optR701SinkBytes = EncodeBossBarAddString(optR701TestUUID, "Ender Dragon", 0.75, BossBarColorPurple, BossBarOverlayProgress, BossBarFlagPlayBossMusic)
	}
}

func BenchmarkOptR701_EncodeBossBarAddTranslatable(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		optR701SinkBytes = EncodeBossBarAddTranslatable(optR701TestUUID, "entity.minecraft.ender_dragon", 0.75, BossBarColorPurple, BossBarOverlayProgress, BossBarFlagPlayBossMusic)
	}
}

func BenchmarkOptR701_EncodeBossBarHealth(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		optR701SinkBytes = EncodeBossBarHealth(optR701TestUUID, 0.5)
	}
}

func BenchmarkOptR701_EncodeSetPlayerTeam(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		optR701SinkBytes = EncodeSetPlayerTeam("red_team", TeamMethodAdd, optR701TestTeamParams, optR701TestTeamPlayers)
	}
}

func BenchmarkOptR701_EncodeMovingPistonBlockEntity(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		optR701SinkBytes = EncodeMovingPistonBlockEntity(12, 64, -30, "north", "minecraft:piston", optR701TestPistonProps, 0.5, true, false)
	}
}

func BenchmarkOptR701_EncodeOpenSignEditor(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		optR701SinkBytes = EncodeOpenSignEditor(12, 64, -30, true)
	}
}

func BenchmarkOptR701_ParseSignUpdate(b *testing.B) {
	pkt := AppendVarInt(nil, PlayServerboundPacketIDSignUpdate)
	pkt = AppendInt64(pkt, PackPosition(12, 64, -30))
	pkt = AppendBool(pkt, true)
	pkt = AppendString(pkt, "Line 1")
	pkt = AppendString(pkt, "Line 2")
	pkt = AppendString(pkt, "Line 3")
	pkt = AppendString(pkt, "Line 4")
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, optR701SinkError = ParseSignUpdate(pkt)
	}
}

func BenchmarkOptR701_AppendInt64(b *testing.B) {
	buf := make([]byte, 0, 64)
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		dst := buf[:0]
		dst = AppendInt64(dst, 0x0102030405060708)
		dst = AppendInt32(dst, 0x01020304)
		dst = AppendInt16(dst, 0x0102)
		optR701SinkInt = len(dst)
	}
}

func BenchmarkOptR701_EncodePlayerCombatKill(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		optR701SinkBytes = EncodePlayerCombatKill(1234, "Steve was slain by Zombie")
	}
}

func BenchmarkOptR701_EncodeExplosion(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		optR701SinkBytes = EncodeExplosion(10.5, 64.0, -20.25, 4.0, 12, ParticleExplosionEmitter)
	}
}

func BenchmarkOptR701_EncodeEntityVelocity(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		optR701SinkBytes = EncodeEntityVelocity(1234, 0.25, 0.42, -0.15)
	}
}

func BenchmarkOptR701_EncodeTrackedWaypoint(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		optR701SinkBytes = EncodeTrackedWaypoint(WaypointOpTrack, optR701TestWaypoint)
	}
}

func BenchmarkOptR701_DecodeTrackedWaypoint(b *testing.B) {
	pkt := EncodeTrackedWaypoint(WaypointOpTrack, optR701TestWaypoint)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _, optR701SinkError = DecodeTrackedWaypoint(pkt)
	}
}
