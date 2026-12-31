package protocol

import (
	"crypto/aes"
	"testing"
)

func BenchmarkEncodeLoginPlay(b *testing.B) {
	data := LoginPlayData{
		EntityID:            42,
		Hardcore:            false,
		DimensionNames:      []string{"minecraft:overworld", "minecraft:the_nether", "minecraft:the_end"},
		MaxPlayers:          20,
		ViewDistance:        10,
		SimulationDistance:  10,
		ReducedDebugInfo:    false,
		EnableRespawnScreen: true,
		LimitedCrafting:     false,
		Spawn: SpawnInfo{
			DimensionTypeID:  0,
			DimensionName:    "minecraft:overworld",
			HashedSeed:       123456789,
			GameMode:         0,
			PreviousGameMode: 0xFF,
			HasDeathLocation: true,
			DeathDimension:   "minecraft:overworld",
			DeathPosition:    [3]int{10, 64, -20},
			SeaLevel:         63,
		},
		EnforcesSecureChat: true,
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = EncodeLoginPlay(data)
	}
}

func BenchmarkEncodePlayerAbilities(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = EncodePlayerAbilities(0x0D, 0.05, 0.1)
	}
}

func BenchmarkEncodeSetDefaultSpawnPosition(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = EncodeSetDefaultSpawnPosition("minecraft:overworld", 100, 64, -200, 90, 0)
	}
}

func BenchmarkEncodePlayerInfoAddPlayer(b *testing.B) {
	var uuid [16]byte
	uuid[0] = 1
	props := []GameProfileProperty{
		{Name: "textures", Value: "eyJ0ZXh0dXJlcyI6e319", Signed: true, Signature: "sig1234567890"},
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = EncodePlayerInfoAddPlayer(uuid, "Steve", props)
	}
}

func BenchmarkEncodeSystemChat(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = EncodeSystemChat("Hello, world! Welcome to the server.")
	}
}

func BenchmarkEncodePlayerChatMessage(b *testing.B) {
	var uuid [16]byte
	sig := make([]byte, MaxChatSignatureLength)
	for i := range sig {
		sig[i] = byte(i)
	}
	chat := PlayerChatData{
		GlobalIndex: 7,
		SenderUUID:  uuid,
		SenderIndex: 3,
		Signature:   sig,
		Message:     "Hello everyone in chat!",
		Timestamp:   1700000000000,
		Salt:        987654321,
		LastSeen:    [][]byte{sig},
		DisplayName: "Steve",
		ChatTypeID:  0,
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = EncodePlayerChatMessage(chat)
	}
}

func BenchmarkParsePlayerPositionRotation(b *testing.B) {
	pkt := AppendVarInt(nil, PlayServerboundPacketIDPlayerPositionRotation)
	pkt = AppendFloat64(pkt, 12.5)
	pkt = AppendFloat64(pkt, 64.0)
	pkt = AppendFloat64(pkt, -33.25)
	pkt = AppendFloat32(pkt, 90.0)
	pkt = AppendFloat32(pkt, 15.0)
	pkt = append(pkt, 0x01)
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if _, _, _, _, _, _, err := ParsePlayerPositionRotation(pkt); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkServerHash(b *testing.B) {
	secret := []byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16}
	pub := make([]byte, 162)
	for i := range pub {
		pub[i] = byte(i * 3)
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = ServerHash("", secret, pub)
	}
}

func BenchmarkCFB8XORKeyStream(b *testing.B) {
	key := make([]byte, 16)
	block, err := aes.NewCipher(key)
	if err != nil {
		b.Fatal(err)
	}
	stream := NewCFB8Encrypter(block, key)
	buf := make([]byte, 1024)
	b.SetBytes(int64(len(buf)))
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		stream.XORKeyStream(buf, buf)
	}
}

func BenchmarkDecodeFireworkExplosion(b *testing.B) {
	pkt := AppendVarInt(nil, 1) // shape
	pkt = AppendVarInt(pkt, 16) // 16 colors
	for i := 0; i < 16; i++ {
		pkt = append(pkt, 0, 0xFF, 0x00, byte(i))
	}
	pkt = AppendVarInt(pkt, 16) // 16 fade colors
	for i := 0; i < 16; i++ {
		pkt = append(pkt, 0, 0x00, 0xFF, byte(i))
	}
	pkt = append(pkt, 1, 0)
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if _, err := DecodeComponentPayload(pkt, 0, componentFireworkExplosion); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkEncodeEncryptionRequest(b *testing.B) {
	pub := make([]byte, 162)
	tok := []byte{1, 2, 3, 4}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = EncodeEncryptionRequest("", pub, tok, true)
	}
}
