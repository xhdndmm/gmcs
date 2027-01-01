//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"path/filepath"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/protocol"
)

func BenchmarkOptR1006_DifficultyPacket(b *testing.B) {
	var s Server
	s.difficulty.Store(uint32(config.DifficultyHard))
	s.difficultyLockFlag.Store(true)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = s.difficultyPacket()
	}
}

func BenchmarkOptR1006_SetDifficulty(b *testing.B) {
	var s Server
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = s.setDifficulty(config.Difficulty(i&3), (i&4) != 0)
	}
}

func BenchmarkOptR1006_ServerLinksPacket(b *testing.B) {
	s := Server{
		serverLinks: []protocol.ServerLink{
			{KnownType: protocol.ServerLinkWebsite, URL: "https://example.com"},
			{KnownType: protocol.ServerLinkBugReport, URL: "https://example.com/bugs"},
			{KnownType: protocol.ServerLinkCustomType, Label: "Docs", URL: "https://example.com/docs"},
		},
	}
	_ = s.serverLinksPacket()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = s.serverLinksPacket()
	}
}

func BenchmarkOptR1006_CookieLookupEmpty(b *testing.B) {
	var sess session
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = sess.cookie("gmcs:token")
	}
}

func BenchmarkOptR1006_CookieLookupHit(b *testing.B) {
	sess := session{
		cookies: map[string][]byte{
			"gmcs:token": {0x01, 0x02, 0x03, 0x04},
			"gmcs:empty": {},
		},
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = sess.cookie("gmcs:token")
	}
}

func BenchmarkOptR1006_CookieLookupEmptyPayload(b *testing.B) {
	sess := session{
		cookies: map[string][]byte{
			"gmcs:empty": {},
		},
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = sess.cookie("gmcs:empty")
	}
}

func BenchmarkOptR1006_WriteAtomicFile(b *testing.B) {
	dir := b.TempDir()
	path := filepath.Join(dir, "state.json")
	data := []byte(`{"ok":true,"version":1}`)
	if err := writeAtomicFile(path, data, 0o644); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := writeAtomicFile(path, data, 0o644); err != nil {
			b.Fatal(err)
		}
	}
}
