package protocol

import (
	"crypto/rand"
	"testing"
)

func BenchmarkR1801EncodeBrand(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = EncodeBrand("gmcs")
	}
}

func BenchmarkR1801EncodeUpdateTags(b *testing.B) {
	registries := []TagRegistry{
		{
			Registry: "minecraft:block",
			Tags: []TagEntry{
				{Name: "minecraft:planks", Entries: []int32{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12}},
				{Name: "minecraft:logs", Entries: []int32{100, 101, 102, 103, 104, 105, 106, 107}},
				{Name: "minecraft:mineable/pickaxe", Entries: []int32{200, 201, 202, 203, 204, 205, 206, 207, 208, 209, 210, 211, 212, 213, 214, 215}},
			},
		},
		{
			Registry: "minecraft:item",
			Tags: []TagEntry{
				{Name: "minecraft:swords", Entries: []int32{50, 51, 52, 53, 54, 55}},
				{Name: "minecraft:wool", Entries: []int32{300, 301, 302, 303, 304, 305, 306, 307, 308, 309, 310, 311, 312, 313, 314, 315}},
			},
		},
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = EncodeUpdateTags(registries)
	}
}

func BenchmarkR1801EncodeRegistryData(b *testing.B) {
	entries := make([]RegistryEntry, 64)
	for i := range entries {
		entries[i] = RegistryEntry{Name: "minecraft:biome_" + string(rune('a'+i%26))}
	}
	entries[0].Data = []byte{0x0a, 0x00, 0x00}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = EncodeRegistryData("minecraft:worldgen/biome", entries)
	}
}

func BenchmarkR1801ParseKnownPacksResponse(b *testing.B) {
	pkt := EncodeKnownPacks([]KnownPack{
		{Namespace: "minecraft", ID: "core", Version: "1.21.11"},
		{Namespace: "minecraft", ID: "vanilla", Version: "1.21.11"},
	})
	pkt[0] = ConfigServerboundPacketIDKnownPacks
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := ParseKnownPacksResponse(pkt); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkR1801ChatLastSeenChecksum(b *testing.B) {
	entries := make([][]byte, 8)
	for i := range entries {
		sig := make([]byte, MaxChatSignatureLength)
		_, _ = rand.Read(sig)
		entries[i] = sig
	}
	b.ReportAllocs()
	b.ResetTimer()
	var sink uint8
	for i := 0; i < b.N; i++ {
		sink ^= ChatLastSeenChecksum(entries)
	}
	_ = sink
}

func BenchmarkR1801ChatSignaturePayload(b *testing.B) {
	var sender, session [16]byte
	sender[0] = 1
	session[0] = 2
	lastSeen := make([][]byte, 4)
	for i := range lastSeen {
		lastSeen[i] = make([]byte, MaxChatSignatureLength)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = ChatSignaturePayload(sender, session, 42, 123456789, 1700000000000, "hello world!", lastSeen)
	}
}

func BenchmarkR1801MarshalVelocityPlayerInfo(b *testing.B) {
	var uid [16]byte
	uid[0] = 0x12
	info := VelocityPlayerInfo{
		Version: VelocityForwardingMinVersion,
		Address: "127.0.0.1",
		UUID:    uid,
		Name:    "Steve",
		Properties: []GameProfileProperty{
			{Name: "textures", Value: "e30=", Signed: true, Signature: "c2ln"},
		},
	}
	const secret = "super-secret-velocity-key"
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = MarshalVelocityPlayerInfo(info, secret)
	}
}

func BenchmarkR1801ParseVelocityPlayerInfo(b *testing.B) {
	var uid [16]byte
	uid[0] = 0x12
	info := VelocityPlayerInfo{
		Version: VelocityForwardingMinVersion,
		Address: "127.0.0.1",
		UUID:    uid,
		Name:    "Steve",
		Properties: []GameProfileProperty{
			{Name: "textures", Value: "e30=", Signed: true, Signature: "c2ln"},
		},
	}
	const secret = "super-secret-velocity-key"
	payload := MarshalVelocityPlayerInfo(info, secret)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := ParseVelocityPlayerInfo(payload, secret); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkR1801EncodeDecodeWaypoint(b *testing.B) {
	var uid [16]byte
	uid[0] = 0xab
	wp := TrackedWaypoint{
		UUID: uid,
		Icon: WaypointIcon{Style: "minecraft:default", HasColor: true, Color: 0x3366FF},
		Type: WaypointTypeVec3i,
		X:    128,
		Y:    64,
		Z:    -256,
	}
	encoded := EncodeTrackedWaypoint(WaypointOpTrack, wp)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = EncodeTrackedWaypoint(WaypointOpTrack, wp)
		if _, _, err := DecodeTrackedWaypoint(encoded); err != nil {
			b.Fatal(err)
		}
	}
}
