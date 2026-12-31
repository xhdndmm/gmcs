package world

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSecurityR3ReadRegionJournalRejectsSymlink(t *testing.T) {
	dir := t.TempDir()
	regionPath := filepath.Join(dir, "r.0.0.mca")
	target := filepath.Join(dir, "target.bin")
	if err := os.WriteFile(target, []byte("not-a-journal"), 0o600); err != nil {
		t.Fatalf("write target: %v", err)
	}
	if err := os.Symlink(target, regionJournalPath(regionPath)); err != nil {
		t.Fatalf("create symlink: %v", err)
	}
	if _, _, _, err := readRegionJournal(regionPath); err == nil {
		t.Fatal("expected readRegionJournal to reject symlinked journal file")
	}
}
