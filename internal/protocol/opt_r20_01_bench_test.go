package protocol

import (
	"crypto/aes"
	"testing"
)

func BenchmarkR2001EncodeEncryptionRequest(b *testing.B) {
	pubKey := make([]byte, 162)
	token := []byte{1, 2, 3, 4}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = EncodeEncryptionRequest("", pubKey, token, true)
	}
}

func BenchmarkR2001ServerHash(b *testing.B) {
	secret := make([]byte, 16)
	pubKey := make([]byte, 162)
	for i := range secret {
		secret[i] = byte(i + 1)
	}
	for i := range pubKey {
		pubKey[i] = byte(i*3 + 7)
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = ServerHash("", secret, pubKey)
	}
}

func BenchmarkR2001CFB8Encrypt1(b *testing.B) {
	key := make([]byte, 16)
	block, _ := aes.NewCipher(key)
	stream := NewCFB8Encrypter(block, key)
	src := []byte{0x42}
	dst := make([]byte, 1)
	b.SetBytes(1)
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		stream.XORKeyStream(dst, src)
	}
}

func BenchmarkR2001CFB8Encrypt128(b *testing.B) {
	key := make([]byte, 16)
	block, _ := aes.NewCipher(key)
	stream := NewCFB8Encrypter(block, key)
	src := make([]byte, 128)
	dst := make([]byte, 128)
	b.SetBytes(128)
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		stream.XORKeyStream(dst, src)
	}
}

func BenchmarkR2001ParseHandshake(b *testing.B) {
	pkt := make([]byte, 0, 32)
	pkt = append(pkt, 0x00)
	pkt = AppendVarInt(pkt, 774)
	pkt = appendString(pkt, "play.example.com")
	pkt = append(pkt, 0x63, 0xDD)
	pkt = append(pkt, 0x02)
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if _, err := ParseHandshake(pkt); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkR2001EncodeServerLinks(b *testing.B) {
	links := []ServerLink{
		{KnownType: ServerLinkWebsite, URL: "https://example.com"},
		{KnownType: ServerLinkSupport, URL: "https://support.example.com"},
		{KnownType: ServerLinkCustomType, Label: "Discord", URL: "https://discord.gg/example"},
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = EncodeServerLinks(links)
	}
}

func BenchmarkR2001EncodeExplosion(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = EncodeExplosion(12.5, 64.0, -34.25, 4.0, 12, ParticleExplosion)
	}
}

func BenchmarkR2001EncodeEntityVelocityZero(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = EncodeEntityVelocity(42, 0, 0, 0)
	}
}

func BenchmarkR2001EncodeSetEquipment(b *testing.B) {
	entries := []EquipmentSlotEntry{
		{Slot: EquipmentMainHand, Data: []byte{0x01, 0xA8, 0x07, 0x00, 0x00}},
		{Slot: EquipmentHead, Data: []byte{0x01, 0xCA, 0x07, 0x00, 0x00}},
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = EncodeSetEquipment(86, entries)
	}
}

func BenchmarkR2001EncodeSetTitleText(b *testing.B) {
	nbt := []byte{0x08, 0x00, 0x05, 'H', 'e', 'l', 'l', 'o'}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = EncodeSetTitleText(nbt)
	}
}

func BenchmarkR2001EncodeSetTitlesAnimation(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = EncodeSetTitlesAnimation(10, 70, 20)
	}
}

func BenchmarkR2001EncodeMerchantOffers(b *testing.B) {
	offers := [][]byte{
		{0x01, 0x01, 0x00, 0x00},
		{0x01, 0x02, 0x00, 0x00},
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = EncodeMerchantOffers(3, offers, 2, 15, true, false)
	}
}

func BenchmarkR2001ParseSelectTrade(b *testing.B) {
	pkt := []byte{PlayServerboundPacketIDSelectTrade, 0x02}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if _, err := ParseSelectTrade(pkt); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkR2001EncodeTagQueryResponse(b *testing.B) {
	nbt := []byte{0x0A, 0x00, 0x00}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = EncodeTagQueryResponse(17, nbt)
	}
}

func BenchmarkR2001ParseTagQueryResponse(b *testing.B) {
	pkt := []byte{PlayPacketIDTagQuery, 0x11, 0x0A, 0x00, 0x00}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if _, _, err := ParseTagQueryResponse(pkt); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkR2001EncodeUpdateMobEffect(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = EncodeUpdateMobEffect(42, 1, 0, 200, MobEffectFlagVisible|MobEffectFlagShowIcon)
	}
}

func BenchmarkR2001EncodeStopSound(b *testing.B) {
	src := int32(0)
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = EncodeStopSound(&src, "minecraft:music.game")
	}
}
