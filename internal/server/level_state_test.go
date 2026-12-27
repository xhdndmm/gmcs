//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWorldSeedMismatchRejected(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "level.json"), []byte(`{"world_seed": 1234}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := checkWorldSeed(dir, 5678); err == nil {
		t.Fatal("changed world seed was accepted")
	}
	if err := checkWorldSeed(dir, 1234); err != nil {
		t.Fatalf("same seed rejected: %v", err)
	}
}
