package server

import (
	"testing"
)

func BenchmarkR2007SeaPickleInfo(b *testing.B) {
	state, ok := seaPickleState(2, true)
	if !ok {
		b.Fatal("sea pickle state unavailable")
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _, _ = seaPickleInfo(state)
	}
}

func BenchmarkR2007SeaPickleState(b *testing.B) {
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = seaPickleState((i&3)+1, i&4 == 0)
	}
}

func BenchmarkR2007DecoratedPotTypeID(b *testing.B) {
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = r2007DecoratedPotTypeID()
	}
}

func BenchmarkR2007DragonEggState(b *testing.B) {
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = r2007DragonEggState()
	}
}

func BenchmarkR2007FieldsASCII(b *testing.B) {
	var buf [4]string
	input := "  @p   minecraft:sharpness   5  "
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = r2007FieldsASCII(input, buf[:])
	}
}

func BenchmarkR2007LowerASCII(b *testing.B) {
	input := "minecraft:sharpness"
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = r2007LowerASCII(input)
	}
}

func BenchmarkR2007LowerASCIIUpper(b *testing.B) {
	input := "Minecraft:Sharpness"
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = r2007LowerASCII(input)
	}
}

func BenchmarkR2007SoundSourceID(b *testing.B) {
	sources := [...]string{"master", "music", "record", "weather", "block", "hostile", "neutral", "player", "ambient", "voice", "ui"}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = r2007SoundSourceID(sources[i%len(sources)])
	}
}

func BenchmarkR2007ParsePort(b *testing.B) {
	ports := [...]string{"25565", "8080", "443", "1", "65535"}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = r2007ParsePort(ports[i%len(ports)])
	}
}

func BenchmarkR2007TrimSpaceASCII(b *testing.B) {
	input := "  hello team message  "
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = r2007TrimSpaceASCII(input)
	}
}
