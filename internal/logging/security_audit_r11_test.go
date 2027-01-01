package logging

import (
	"bytes"
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestR11RotatingWriterPathValidation(t *testing.T) {
	dir := t.TempDir()
	for _, bad := range []string{"", ".", "..", "a\x00b", dir + string(os.PathSeparator)} {
		if _, err := NewRotatingWriter(bad, 1024); err == nil {
			t.Fatalf("expected NewRotatingWriter to reject invalid path %q", bad)
		}
	}
}

func TestR11SanitizeLogInjection(t *testing.T) {
	var buf bytes.Buffer
	h := sanitizingHandler{next: slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelInfo})}
	logger := slog.New(h)
	logger.Info("hello\r\nFAKE=1\x1b[31mRED\x1b[0m\x1b]0;title\x07\x00", "key\n", "val\r\n\x1b[2Jend")
	out := buf.String()
	for _, forbidden := range []string{"\x1b", "\x00", "\x07", "\r"} {
		if strings.Contains(out, forbidden) {
			t.Fatalf("log output still contains forbidden control byte %q: %q", forbidden, out)
		}
	}
	if strings.Count(out, "\n") != 1 {
		t.Fatalf("expected single log line, got %d lines: %q", strings.Count(out, "\n"), out)
	}
	if !strings.Contains(out, "RED") || !strings.Contains(out, "end") {
		t.Fatalf("expected non-escape message content to remain, got %q", out)
	}
}

func TestR11TeeHandlerNilGuards(t *testing.T) {
	var nilTee *TeeHandler
	if nilTee.Enabled(context.Background(), slog.LevelInfo) {
		t.Fatal("expected nil TeeHandler to be disabled")
	}
	if err := nilTee.Handle(context.Background(), slog.Record{}); err != nil {
		t.Fatalf("expected nil TeeHandler.Handle to return nil, got %v", err)
	}
	if nilTee.WithAttrs(nil) != nil || nilTee.WithGroup("g") != nil {
		t.Fatal("expected nil TeeHandler WithAttrs/WithGroup to return nil")
	}

	var buf bytes.Buffer
	partial := NewTeeHandler(slog.NewTextHandler(&buf, nil), nil)
	slog.New(partial).Info("partial-ok")
	if !strings.Contains(buf.String(), "partial-ok") {
		t.Fatalf("expected partial TeeHandler to write to non-nil handler, got %q", buf.String())
	}

	auditPath := filepath.Join(t.TempDir(), "audit.jsonl")
	auditLogger, closer, err := NewAuditLogger(auditPath, 1024)
	if err != nil {
		t.Fatal(err)
	}
	defer closer.Close()
	auditLogger.Info("evt\r\n\x1b[32mgreen\x1b[0m", "actor", "a\x1b[1mb")
	raw, err := os.ReadFile(auditPath)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), `\u001b`) || strings.Contains(string(raw), "\x1b") {
		t.Fatalf("expected ANSI escapes stripped from audit JSONL, got %q", string(raw))
	}
}
