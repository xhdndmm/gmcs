package logging

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestOpenAppendNoFollowHardening(t *testing.T) {
	if _, err := openAppendNoFollow("", 0o600); !errors.Is(err, os.ErrInvalid) {
		t.Fatalf("expected os.ErrInvalid for empty path, got %v", err)
	}
	dir := t.TempDir()
	if f, err := openAppendNoFollow(dir, 0o600); err == nil {
		_ = f.Close()
		t.Fatalf("expected error when opening directory %q", dir)
	}
	logPath := filepath.Join(dir, "server.log")
	f, err := openAppendNoFollow(logPath, 0o600)
	if err != nil {
		t.Fatalf("expected creating regular log file to succeed, got %v", err)
	}
	_ = f.Close()

	f2, err := openAppendNoFollow(logPath, 0o600)
	if err != nil {
		t.Fatalf("expected reopening regular log file to succeed, got %v", err)
	}
	_ = f2.Close()

	link := filepath.Join(dir, "link.log")
	if err := os.Symlink(logPath, link); err == nil {
		if lf, err := openAppendNoFollow(link, 0o600); err == nil {
			_ = lf.Close()
			t.Fatalf("expected symlink open to fail")
		}
	}
}
