//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import "testing"

func BenchmarkR1910FieldsASCII(b *testing.B) {
	const input = "  ~10 ~64 ~-20 ~30 ~80 ~10 minecraft:plains  "
	var buf [8]string
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		fields := r1910Fields(input, buf[:])
		if len(fields) != 7 {
			b.Fatalf("unexpected field count: %d", len(fields))
		}
	}
}

func BenchmarkR1910SplitCommandTokensPlain(b *testing.B) {
	const line = "/fill ~-10 ~-1 ~-10 ~10 ~4 ~10 minecraft:stone_bricks replace minecraft:dirt"
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		spans, err := splitCommandTokensWithOffsets(line)
		if err != nil || len(spans) != 10 {
			b.Fatalf("unexpected result: len=%d err=%v", len(spans), err)
		}
	}
}

func BenchmarkR1910SplitCommandTokensQuoted(b *testing.B) {
	const line = `/title @a title {"text":"hello world"}`
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		spans, err := splitCommandTokensWithOffsets(line)
		if err != nil || len(spans) != 4 {
			b.Fatalf("unexpected result: len=%d err=%v", len(spans), err)
		}
	}
}

func BenchmarkR1910ParseCommandPositionRelative(b *testing.B) {
	src := commandSource{x: 12.5, y: 64.0, z: -30.25, yaw: 45, pitch: -15}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, _, _, err := parseCommandPositionFrom(src, "~5", "~-2", "~10.5")
		if err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkR1910ParseCommandPositionLocal(b *testing.B) {
	src := commandSource{x: 12.5, y: 64.0, z: -30.25, yaw: 45, pitch: -15}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, _, _, err := parseCommandPositionFrom(src, "^1", "^0", "^5")
		if err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkR1910SanitizeChatCommandTextClean(b *testing.B) {
	const msg = "Hello everyone! Welcome to the server, enjoy your stay."
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if got := sanitizeChatCommandText(msg); len(got) != len(msg) {
			b.Fatalf("unexpected len: %d", len(got))
		}
	}
}

func BenchmarkR1910SanitizeChatCommandTextDirty(b *testing.B) {
	const msg = "Hello\x00 world\x1b[31m!\x7f"
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if got := sanitizeChatCommandText(msg); got != "Hello world[31m!" {
			b.Fatalf("unexpected output: %q", got)
		}
	}
}

func BenchmarkR1910CommandTagMatches(b *testing.B) {
	tags := []string{"alpha", "beta", "gamma", "builder", "vip"}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if !commandTagMatches(tags, " builder ") || commandTagMatches(tags, "!beta") {
			b.Fatal("unexpected match result")
		}
	}
}

func BenchmarkR1910IsValidDatapackID(b *testing.B) {
	const id = "custom_pack_v1.2-release"
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if !isValidDatapackID(id) {
			b.Fatal("expected valid id")
		}
	}
}

func BenchmarkR1910FormatDamageApplied(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if got := r1910FormatDamageApplied(4.5, "Steve"); got != "Applied 4.5 damage to Steve" {
			b.Fatalf("unexpected output: %q", got)
		}
	}
}
