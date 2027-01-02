package server

import (
	"testing"

	"gmcs/internal/world"
)

func BenchmarkR1710FieldsASCII(b *testing.B) {
	var buf [12]string
	input := "template minecraft:village/plains/houses/plains_small_house_1 10 64 -20 clockwise_90 none 0.8 42 strict blocks"
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		fields := r1710FieldsASCII(input, buf[:0])
		if len(fields) != 11 {
			b.Fatalf("len=%d", len(fields))
		}
	}
}

func BenchmarkR1710IsSafePlaceResourceName(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if !isSafePlaceResourceName("minecraft:village/plains/houses/plains_small_house_1") {
			b.Fatal("expected safe")
		}
	}
}

func BenchmarkR1710ItemReplaceEntitySlot(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if slot, ok := itemReplaceEntitySlot(nil, "hotbar.3"); !ok || slot != 3 {
			b.Fatalf("slot=%d ok=%v", slot, ok)
		}
		if slot, ok := itemReplaceEntitySlot(nil, "inventory.12"); !ok || slot != 21 {
			b.Fatalf("slot=%d ok=%v", slot, ok)
		}
	}
}

func BenchmarkR1710NormalizeBossBarID(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if got := normalizeBossBarID("  custom_boss  "); got != "minecraft:custom_boss" {
			b.Fatalf("got=%q", got)
		}
	}
}

func BenchmarkR1710ParseBossBarEnums(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, _ = parseBool("true")
		_, _ = parseBossBarColor("purple")
		_, _ = parseBossBarOverlay("notched_10")
	}
}

func BenchmarkR1710BuildCommandArguments(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if args := buildCommandArguments("execute"); len(args) == 0 {
			b.Fatal("expected args")
		}
	}
}

func BenchmarkR1710ParseExecuteStoreDataValue(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if _, err := parseExecuteStoreDataValue(42.5, "float"); err != nil {
			b.Fatal(err)
		}
		if _, err := parseExecuteStoreDataValue(123, "long"); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkR1710ParseAndMutateSNBT(b *testing.B) {
	raw := `{head:{id:"minecraft:diamond_helmet",count:1},chest:{id:"minecraft:iron_chestplate",count:1}}`
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		out, err := mutateSNBTValue(raw, -1, "head.count", "2", "set", -1)
		if err != nil || out == "" {
			b.Fatalf("err=%v out=%q", err, out)
		}
	}
}

func BenchmarkR1710BlockEntityToNBT(b *testing.B) {
	entity := world.BlockEntity{
		TypeID:               1,
		CampfireCookProgress: [4]int32{10, 20, 30, 40},
		CampfireCookTotal:    [4]int32{600, 600, 600, 600},
		FrontText:            [4]string{"line1", "line2", "", ""},
		HasSignStyle:         true,
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if root := blockEntityToNBT(10, 64, -5, entity); len(root) == 0 {
			b.Fatal("expected non-empty compound")
		}
	}
}

func BenchmarkR1710NormalizeSNBTValueForMacro(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if got := normalizeSNBTValueForMacro(`"hello world"`); got != "hello world" {
			b.Fatalf("got=%q", got)
		}
		if got := normalizeSNBTValueForMacro("42.5f"); got != "42.5" {
			b.Fatalf("got=%q", got)
		}
		if got := normalizeSNBTValueForMacro("NaNf"); got != "0" {
			b.Fatalf("got=%q", got)
		}
	}
}

func BenchmarkR1710WithinPickReach(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if !r1310WithinPickReach(0, 65.62, 0, 2.5, 64.5, 1.5) {
			b.Fatal("expected within reach")
		}
	}
}
