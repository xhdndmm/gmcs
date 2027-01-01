//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"encoding/hex"
	"testing"
)

func BenchmarkOptR808_CommandArguments(b *testing.B) {
	names := []string{"execute", "scoreboard", "fill", "setblock", "summon", "item", "bossbar", "clone"}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = commandArguments(names[i%len(names)])
	}
}

func BenchmarkOptR808_SplitFillArgs(b *testing.B) {
	const raw = `0 64 0 15 70 15 minecraft:oak_log[axis=y] replace #minecraft:logs[axis=x] strict`
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if _, err := splitFillArgs(raw); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkOptR808_SplitSummonFields(b *testing.B) {
	const raw = `minecraft:zombie ~ ~1 ~ {CustomName:"Test Boss",Health:40.0f,Tags:["a","b"]}`
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if _, err := splitSummonFields(raw); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkOptR808_ParseBlockStateProps(b *testing.B) {
	const raw = `facing=north,half=bottom,shape=straight,waterlogged=false`
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if _, err := parseBlockStateProps(raw); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkOptR808_ParseSelectorFloatRange(b *testing.B) {
	const raw = `-45.5..90.25`
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if _, _, err := parseSelectorFloatRange(raw); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkOptR808_CommandEditDistance(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = commandEditDistance("scroeboard", "scoreboard")
	}
}

func BenchmarkOptR808_HasPrefixFoldASCII(b *testing.B) {
	candidates := blockNames()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		matched := 0
		for _, c := range candidates {
			if hasPrefixFoldASCII(c, "oak_") {
				matched++
			}
		}
		if matched == 0 {
			b.Fatal("expected matches")
		}
	}
}

func BenchmarkOptR808_UUIDHexRoundTrip(b *testing.B) {
	uuid := [16]byte{0x01, 0x23, 0x45, 0x67, 0x89, 0xab, 0xcd, 0xef, 0xfe, 0xdc, 0xba, 0x98, 0x76, 0x54, 0x32, 0x10}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		encoded := hex.EncodeToString(uuid[:])
		raw, err := hex.DecodeString(encoded)
		if err != nil || len(raw) != len(uuid) || string(raw) != string(uuid[:]) {
			b.Fatal("round trip mismatch")
		}
	}
}
