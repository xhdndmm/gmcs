package logging

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"
)

func BenchmarkOptR802_TeeHandlerBothEnabled(b *testing.B) {
	opts := &slog.HandlerOptions{Level: slog.LevelInfo}
	console := slog.NewTextHandler(io.Discard, opts)
	file := slog.NewTextHandler(io.Discard, opts)
	h := NewTeeHandler(console, file)
	ctx := context.Background()
	now := time.Unix(1700000000, 0)
	rec := slog.NewRecord(now, slog.LevelInfo, "player joined", 0)
	rec.AddAttrs(slog.String("player", "Steve"), slog.Int("entity_id", 42))

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := h.Handle(ctx, rec); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkOptR802_TeeHandlerSingleEnabled(b *testing.B) {
	console := slog.NewTextHandler(io.Discard, &slog.HandlerOptions{Level: slog.LevelInfo})
	file := slog.NewTextHandler(io.Discard, &slog.HandlerOptions{Level: slog.LevelError})
	h := NewTeeHandler(console, file)
	ctx := context.Background()
	now := time.Unix(1700000000, 0)
	rec := slog.NewRecord(now, slog.LevelInfo, "tick complete", 0)
	rec.AddAttrs(slog.Int64("tick", 1000))

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := h.Handle(ctx, rec); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkOptR802_TeeHandlerFilteredOut(b *testing.B) {
	opts := &slog.HandlerOptions{Level: slog.LevelWarn}
	h := NewTeeHandler(
		slog.NewTextHandler(io.Discard, opts),
		slog.NewTextHandler(io.Discard, opts),
	)
	ctx := context.Background()
	rec := slog.NewRecord(time.Unix(1700000000, 0), slog.LevelDebug, "verbose trace", 0)

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := h.Handle(ctx, rec); err != nil {
			b.Fatal(err)
		}
	}
}
