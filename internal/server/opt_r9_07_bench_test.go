package server

import (
	"testing"
)

func BenchmarkOptR907_SplitCommandTokens(b *testing.B) {
	b.ReportAllocs()
	const line = `/data modify entity @s Pos set value [1.5d, 64.0d, -12.25d]`
	for i := 0; i < b.N; i++ {
		if _, err := splitCommandTokens(line); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkOptR907_SplitCommandTokensQuoted(b *testing.B) {
	b.ReportAllocs()
	const line = `/tellraw @a {"text":"hello world","color":"gold"}`
	for i := 0; i < b.N; i++ {
		if _, err := splitCommandTokens(line); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkOptR907_ParseCommandPositionRelative(b *testing.B) {
	src := commandSource{x: 100.5, y: 64.0, z: -200.25, yaw: 45, pitch: -15}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if _, _, _, err := parseCommandPositionFrom(src, "~1.5", "~", "~-3.25"); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkOptR907_ParseCommandPositionLocal(b *testing.B) {
	src := commandSource{x: 100.5, y: 64.0, z: -200.25, yaw: 45, pitch: -15}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if _, _, _, err := parseCommandPositionFrom(src, "^1", "^0.5", "^5"); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkOptR907_ParseDataNumericValue(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if v, ok := parseDataNumericValue("123.45d"); !ok || v == 0 {
			b.Fatal("unexpected parse result")
		}
	}
}

func BenchmarkOptR907_ParsePackMeta(b *testing.B) {
	data := []byte(`{"pack":{"min_format":[94,0],"max_format":[94,1],"description":"Test Pack"}}`)
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if _, err := ParsePackMeta(data); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkOptR907_SplitDatapackResourcePath(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if _, _, _, ok := splitDatapackResourcePath("data/minecraft/function/subdir/tick.mcfunction"); !ok {
			b.Fatal("expected match")
		}
	}
}

func BenchmarkOptR907_IsValidDatapackID(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if !isValidDatapackID("my_awesome_datapack-1.21.11") {
			b.Fatal("expected valid")
		}
	}
}

func BenchmarkOptR907_ParseSimpleSNBT(b *testing.B) {
	b.ReportAllocs()
	const raw = `{id:"minecraft:diamond_sword",Count:1b,Pos:[1.0d,64.0d,2.0d],CustomName:'{"text":"Blade"}',Damage:0}`
	for i := 0; i < b.N; i++ {
		if _, err := parseSimpleSNBT(raw); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkOptR907_SpecialBookDisplays(b *testing.B) {
	itemID := func(name string) int32 {
		return 1
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = specialBookDisplays(itemID)
	}
}
