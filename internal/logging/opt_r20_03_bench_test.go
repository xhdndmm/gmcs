package logging

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"
)

func BenchmarkR2003SanitizeLogStringClean(b *testing.B) {
	s := "player Steve joined the server from 127.0.0.1:25565"
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = sanitizeLogString(s)
	}
}

func BenchmarkR2003SanitizeLogStringDirty(b *testing.B) {
	s := "player \x1b[31mSteve\x1b[0m joined\r\nfake line"
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = sanitizeLogString(s)
	}
}

func BenchmarkR2003SanitizingHandlerClean(b *testing.B) {
	h := sanitizingHandler{next: slog.NewTextHandler(io.Discard, &slog.HandlerOptions{Level: slog.LevelInfo})}
	ctx := context.Background()
	now := time.Now()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		rec := slog.NewRecord(now, slog.LevelInfo, "chunk saved", 0)
		rec.AddAttrs(slog.String("world", "overworld"), slog.Int("x", 12), slog.Int("z", -4))
		if err := h.Handle(ctx, rec); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkR2003TeeHandlerDiscard(b *testing.B) {
	c := slog.NewTextHandler(io.Discard, &slog.HandlerOptions{Level: slog.LevelInfo})
	f := slog.NewTextHandler(io.Discard, &slog.HandlerOptions{Level: slog.LevelInfo})
	h := NewTeeHandler(c, f)
	ctx := context.Background()
	now := time.Now()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		rec := slog.NewRecord(now, slog.LevelInfo, "tick ok", 0)
		rec.AddAttrs(slog.Int("tick", i))
		if err := h.Handle(ctx, rec); err != nil {
			b.Fatal(err)
		}
	}
}
