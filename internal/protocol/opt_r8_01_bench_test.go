package protocol

import (
	"bytes"
	"testing"
)

func BenchmarkOptR801_EncodeBrand(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = EncodeBrand("vanilla")
	}
}

func BenchmarkOptR801_EncodeFeatureFlags(b *testing.B) {
	flags := []string{"minecraft:vanilla", "minecraft:bundle", "minecraft:trade_rebalance"}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = EncodeFeatureFlags(flags)
	}
}

func BenchmarkOptR801_EncodeKnownPacks(b *testing.B) {
	packs := []KnownPack{
		{Namespace: "minecraft", ID: "core", Version: "1.21.11"},
		{Namespace: "gmcs", ID: "custom_content", Version: "0.9.0"},
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = EncodeKnownPacks(packs)
	}
}

func BenchmarkOptR801_EncodeRegistryData(b *testing.B) {
	payload := bytes.Repeat([]byte{0x0a, 0x00}, 16)
	entries := make([]RegistryEntry, 16)
	for i := range entries {
		entries[i] = RegistryEntry{Name: "minecraft:biome_example_entry", Data: payload}
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = EncodeRegistryData("minecraft:worldgen/biome", entries)
	}
}

func BenchmarkOptR801_EncodeUpdateTags(b *testing.B) {
	registries := []TagRegistry{
		{
			Registry: "minecraft:block",
			Tags: []TagEntry{
				{Name: "minecraft:mineable/pickaxe", Entries: []int32{1, 2, 3, 4, 5, 100, 200, 300, 400, 500}},
				{Name: "minecraft:logs", Entries: []int32{10, 11, 12, 13, 14, 15, 16, 17}},
			},
		},
		{
			Registry: "minecraft:item",
			Tags: []TagEntry{
				{Name: "minecraft:planks", Entries: []int32{20, 21, 22, 23, 24, 25}},
			},
		},
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = EncodeUpdateTags(registries)
	}
}

func BenchmarkOptR801_EncodeCodeOfConduct(b *testing.B) {
	text := "Be respectful to other players. No griefing, cheating, or spamming in chat."
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = EncodeCodeOfConduct(text)
	}
}

func BenchmarkOptR801_EncodeAwardStatistics(b *testing.B) {
	entries := make([]StatisticEntry, 32)
	for i := range entries {
		entries[i] = StatisticEntry{
			Category: StatTypeCustom,
			Stat:     int32(i),
			Value:    int32(i * 12345),
		}
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = EncodeAwardStatistics(entries)
	}
}

func BenchmarkOptR801_EncodeCookieRequest(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = EncodeCookieRequest("minecraft:session_token")
	}
}

func BenchmarkOptR801_EncodeSetCompression(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = EncodeSetCompression(256)
	}
}

func BenchmarkOptR801_EncodeLoginSuccessWithProperties(b *testing.B) {
	var uuid [16]byte
	for i := range uuid {
		uuid[i] = byte(i + 1)
	}
	props := []GameProfileProperty{
		{
			Name:      "textures",
			Value:     "ewogICJ0aW1lc3RhbXAiIDogMTcwMDAwMDAwMDAwMCwKICAicHJvZmlsZUlkIiA6ICIwMTIzNDU2Nzg5YWJjZGVmIgp9",
			Signature: "c2lnbmF0dXJlX2RhdGFfZXhhbXBsZV8xMjM0NTY3ODkw",
			Signed:    true,
		},
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = EncodeLoginSuccessWithProperties(uuid, "AlexPlayer", props)
	}
}

func BenchmarkOptR801_OfflineUUID(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = OfflineUUID("AlexPlayer")
	}
}

func BenchmarkOptR801_EncodePlayShowDialog(b *testing.B) {
	inline := bytes.Repeat([]byte{0x0a, 0x01, 0x00, 0x01, 'a', 0x01, 0x00}, 8)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = EncodePlayShowDialog(-1, inline)
	}
}

func BenchmarkOptR801_DecodeCustomClickAction(b *testing.B) {
	var pkt []byte
	pkt = AppendString(pkt, "gmcs:menu/confirm")
	pkt = append(pkt, 0x01)
	pkt = append(pkt, 0x0a, 0x03, 0x00, 0x02, 'i', 'd', 0x00, 0x00, 0x00, 0x2a, 0x00)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := DecodeCustomClickAction(pkt); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkOptR801_EncodeMapItemData(b *testing.B) {
	icons := []MapIcon{
		{Type: 0, X: 10, Z: -20, Direction: 4, DisplayName: nil},
		{Type: 1, X: 50, Z: 60, Direction: 8, DisplayName: []byte{0x08, 0x00, 0x04, 'h', 'o', 'm', 'e'}},
	}
	patch := &MapPatch{
		Columns: 64,
		Rows:    64,
		X:       0,
		Z:       0,
		Colors:  bytes.Repeat([]byte{0x04, 0x08, 0x0c, 0x10}, 1024),
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = EncodeMapItemData(42, 2, false, icons, patch)
	}
}

func BenchmarkOptR801_EncodeServerLinks(b *testing.B) {
	links := []ServerLink{
		{KnownType: ServerLinkWebsite, URL: "https://example.com"},
		{KnownType: ServerLinkCustomType, Label: "Discord Server", URL: "https://discord.example.com/invite"},
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = EncodeServerLinks(links)
	}
}

func BenchmarkOptR801_EncodeSetTitlesAnimation(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = EncodeSetTitlesAnimation(10, 70, 20)
	}
}

func BenchmarkOptR801_EncodeSetTitleText(b *testing.B) {
	comp := AppendNBTString(nil, "Welcome to GMCS")
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = EncodeSetTitleText(comp)
	}
}

func BenchmarkOptR801_EncodeMerchantOffers(b *testing.B) {
	offer := bytes.Repeat([]byte{0x01, 0x02, 0x03, 0x04}, 16)
	offers := [][]byte{offer, offer, offer, offer}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = EncodeMerchantOffers(3, offers, 2, 150, true, false)
	}
}

func BenchmarkOptR801_EncodeTagQueryResponse(b *testing.B) {
	nbt := bytes.Repeat([]byte{0x0a, 0x00}, 16)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = EncodeTagQueryResponse(17, nbt)
	}
}
