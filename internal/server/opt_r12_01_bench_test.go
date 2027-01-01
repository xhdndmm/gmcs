//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
)

func BenchmarkOptR1201_ValidateStrictJSON_SmallObject(b *testing.B) {
	payload := []byte(`{"text":"hello","color":"gold","bold":true,"italic":false}`)
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if err := ValidateStrictJSON(payload); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkOptR1201_ValidateStrictJSON_Nested(b *testing.B) {
	payload := []byte(`{"pack":{"pack_format":75,"description":"test"},"extra":[{"text":"a","bold":true},{"text":"b","color":"red"}]}`)
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if err := ValidateStrictJSON(payload); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkOptR1201_ParseUndashedUUID(b *testing.B) {
	const raw = "550e8400e29b41d4a716446655440000"
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if _, err := parseUndashedUUID(raw); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkOptR1201_ScoreboardSlotID(b *testing.B) {
	slots := []string{"list", "sidebar", "below_name", "sidebar.team.red", "SIDEBAR", " sidebar.team.blue "}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if _, ok := scoreboardSlotID(slots[i%len(slots)]); !ok {
			b.Fatal("expected valid slot")
		}
	}
}

func BenchmarkOptR1201_ScoreboardDisplayComponent(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = scoreboardDisplayComponent("Kills")
	}
}

func BenchmarkOptR1201_MobBodyEquipmentAllowed_NonBodyMob(b *testing.B) {
	id, ok := registry.ItemIDs["minecraft:wheat"]
	if !ok {
		b.Skip("minecraft:wheat not in registry")
	}
	stack := item.Stack{ItemID: id, Count: 1}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if mobBodyEquipmentAllowed(mobCow, stack) {
			b.Fatal("cow should not accept wheat as body equipment")
		}
	}
}

func BenchmarkOptR1201_MobBodyEquipmentAllowed_Wolf(b *testing.B) {
	id, ok := registry.ItemIDs["minecraft:wheat"]
	if !ok {
		b.Skip("minecraft:wheat not in registry")
	}
	stack := item.Stack{ItemID: id, Count: 1}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if mobBodyEquipmentAllowed(mobWolf, stack) {
			b.Fatal("wolf should not accept wheat as body equipment")
		}
	}
}

func BenchmarkOptR1201_HashServerLinks(b *testing.B) {
	links := []protocol.ServerLink{
		{KnownType: protocol.ServerLinkWebsite, URL: "https://example.com"},
		{KnownType: protocol.ServerLinkBugReport, URL: "https://example.com/bugs"},
		{KnownType: protocol.ServerLinkCustomType, Label: "Discord", URL: "https://discord.example.com"},
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = r1006HashServerLinks(links)
	}
}

func BenchmarkOptR1201_NormalizeCodeOfConductLocale(b *testing.B) {
	locales := []string{"en_us", "ZH-CN", " fr-fr ", "de_de"}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = normalizeCodeOfConductLocale(locales[i%len(locales)])
	}
}

func BenchmarkOptR1201_UUIDString(b *testing.B) {
	var u [16]byte
	for i := range u {
		u[i] = byte(i * 17)
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = uuidString(u)
	}
}

func BenchmarkOptR1201_ParseResourcePackResponse(b *testing.B) {
	var uuid [16]byte
	uuid[0] = 0x12
	uuid[15] = 0x34
	pkt := make([]byte, 0, 18)
	pkt = protocol.AppendVarInt(pkt, configServerboundPacketIDResourcePackResponse)
	pkt = append(pkt, uuid[:]...)
	pkt = protocol.AppendVarInt(pkt, int32(resourcePackStatusSuccessfullyLoaded))
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if _, err := parseResourcePackResponse(pkt); err != nil {
			b.Fatal(err)
		}
	}
}
