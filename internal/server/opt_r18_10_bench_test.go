package server

import "testing"

func BenchmarkR1810FieldsASCII(b *testing.B) {
	input := "  clone 10 64 10 20 70 20 30 64 30 filtered minecraft:stone force  "
	var buf [16]string
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		out := r1810FieldsASCII(input, buf[:0])
		if len(out) != 13 {
			b.Fatalf("unexpected len: %d", len(out))
		}
	}
}

func BenchmarkR1810TrimAndLowerASCII(b *testing.B) {
	input := "  Minecraft:Movement_Speed  "
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		out := r1810ToLowerASCII(r1810TrimSpaceASCII(input))
		if out != "minecraft:movement_speed" {
			b.Fatalf("unexpected: %q", out)
		}
	}
}

func BenchmarkR1810Hex16AndFormatUUID(b *testing.B) {
	u := [16]byte{0x01, 0x23, 0x45, 0x67, 0x89, 0xab, 0xcd, 0xef, 0x10, 0x32, 0x54, 0x76, 0x98, 0xba, 0xdc, 0xfe}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = r1810Hex16(u)
		_ = r1810FormatUUID(u)
	}
}

func BenchmarkR1810NormalizeStopwatchID(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		id, ok := normalizeStopwatchID("  MyNamespace:Race_Timer  ")
		if !ok || id != "mynamespace:race_timer" {
			b.Fatalf("unexpected: %q %v", id, ok)
		}
	}
}

func BenchmarkR1810ParseStopwatchFloatRange(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		r, err := parseStopwatchFloatRange("1.5..12.25")
		if err != nil || !r.matches(5.0) {
			b.Fatalf("unexpected: %+v %v", r, err)
		}
	}
}

func BenchmarkR1810ParseWaypointHexColor(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		v, ok := parseWaypointHexColor(" #FF55AA ")
		if !ok || v != 0xFF55AA {
			b.Fatalf("unexpected: %x %v", v, ok)
		}
	}
}

func BenchmarkR1810ParseAttributeModifierID(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		id, err := parseAttributeModifierID("0123456789ABCDEF1032547698BADCFE")
		if err != nil || len(id) != 36 {
			b.Fatalf("unexpected: %q %v", id, err)
		}
	}
}

func BenchmarkR1810ParseWorldBorderTimeTicks(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		ticks, ok := parseWorldBorderTimeTicks("12.5s")
		if !ok || ticks != 250 {
			b.Fatalf("unexpected: %d %v", ticks, ok)
		}
	}
}

func BenchmarkR1810CommandDataResultValue(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		v := commandDataResultValue("42.5d", "Pos[0]", 10)
		if v != 425 {
			b.Fatalf("unexpected: %d", v)
		}
	}
}

func BenchmarkR1810ParseRandomRange(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		lo, hi, ok := parseRandomRange("1..100")
		if !ok || lo != 1 || hi != 100 {
			b.Fatalf("unexpected: %d %d %v", lo, hi, ok)
		}
	}
}
