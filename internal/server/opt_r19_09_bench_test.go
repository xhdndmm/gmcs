//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"gmcs/internal/config"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

func BenchmarkR1909IdleAdvanceNoop(b *testing.B) {
	now := time.Now()
	srv := &Server{
		idleSince:       now,
		idleStage:       0,
		idleStage1Delay: 30 * time.Second,
		idleStage2Delay: 2 * time.Minute,
		idleStage3Delay: 5 * time.Minute,
		idleStage4Delay: 15 * time.Minute,
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		srv.advanceIdleRelease(now.Add(5 * time.Second))
	}
}

func BenchmarkR1909CommandBlockKindLookup(b *testing.B) {
	impulse, _ := registry.BlockStateWithProps("minecraft:command_block", map[string]string{
		"facing":      "north",
		"conditional": "false",
	})
	repeating, _ := registry.BlockStateWithProps("minecraft:repeating_command_block", map[string]string{
		"facing":      "up",
		"conditional": "false",
	})
	chain, _ := registry.BlockStateWithProps("minecraft:chain_command_block", map[string]string{
		"facing":      "south",
		"conditional": "true",
	})
	states := [4]uint16{impulse, repeating, chain, 0}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = commandBlockKind(states[i&3])
	}
}

func BenchmarkR1909CodeOfConductNormalizeAndSelect(b *testing.B) {
	store := codeOfConductStore{
		byLocale: map[string]string{
			"zh_cn": "zh rules",
			"fr_fr": "fr rules",
			"de_de": "de rules",
			"ja_jp": "ja rules",
		},
	}
	locales := [4]string{"en-US", "zh_cn", "ES-ES", "  de-DE  "}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, ok := store.Select(locales[i&3]); !ok {
			b.Fatal("expected code of conduct fallback")
		}
	}
}

func BenchmarkR1909ReadRegularFileBounded(b *testing.B) {
	dir := b.TempDir()
	path := filepath.Join(dir, "sample.json")
	payload := make([]byte, 64<<10)
	for i := range payload {
		payload[i] = 'a'
	}
	if err := os.WriteFile(path, payload, 0o644); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		data, err := readRegularFileBounded(path, maxJSONBackupFileSize)
		if err != nil || len(data) != len(payload) {
			b.Fatalf("readRegularFileBounded: len=%d err=%v", len(data), err)
		}
	}
}

func BenchmarkR1909ConsoleSeedAndHelp(b *testing.B) {
	srv := &Server{
		config: config.Config{WorldSeed: 123456789},
	}
	cmds := [2]string{"seed", "help"}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		out, stop := srv.ExecuteConsoleCommand(cmds[i&1])
		if stop || out == "" {
			b.Fatalf("unexpected console result: out=%q stop=%v", out, stop)
		}
	}
}

func BenchmarkR1909IsHibernating(b *testing.B) {
	srv := &Server{}
	srv.hibernating.Store(true)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if !srv.IsHibernating() {
			b.Fatal("expected hibernating")
		}
	}
}

func BenchmarkR1909ForgetRareScanEmpty(b *testing.B) {
	srv := &Server{}
	pos := world.ChunkPos{X: 0, Z: 0}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		srv.forgetRareScan(world.DimensionOverworld, pos)
	}
}
