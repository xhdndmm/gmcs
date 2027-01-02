package world

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

func TestR19WriteRegionJournalRejectsSymlinkTemp(t *testing.T) {
	dir := t.TempDir()
	regionPath := filepath.Join(dir, "r.0.0.mca")
	target := filepath.Join(dir, "target.txt")
	if err := os.WriteFile(target, []byte("keep"), 0o644); err != nil {
		t.Fatalf("write target: %v", err)
	}
	tempPath := regionJournalPath(regionPath) + ".tmp"
	if err := os.Symlink(target, tempPath); err != nil {
		t.Fatalf("symlink: %v", err)
	}
	header := make([]byte, regionHeaderSize)
	err := writeRegionJournal(regionPath, header, regionHeaderSize, nil)
	if err == nil {
		t.Fatal("expected writeRegionJournal to reject symlink temp file")
	}
	got, readErr := os.ReadFile(target)
	if readErr != nil {
		t.Fatalf("read target: %v", readErr)
	}
	if string(got) != "keep" {
		t.Fatalf("target file was modified: %q", string(got))
	}
}

func TestR19ReadRegionJournalRejectsSymlink(t *testing.T) {
	dir := t.TempDir()
	regionPath := filepath.Join(dir, "r.0.0.mca")
	target := filepath.Join(dir, "target.journal")
	if err := os.WriteFile(target, []byte("dummy"), 0o644); err != nil {
		t.Fatalf("write target: %v", err)
	}
	if err := os.Symlink(target, regionJournalPath(regionPath)); err != nil {
		t.Fatalf("symlink: %v", err)
	}
	if _, _, _, err := readRegionJournal(regionPath); err == nil {
		t.Fatal("expected readRegionJournal to reject symlink journal")
	}
}

func TestR19ApplyRegionJournalRejectsSymlinkRegionFile(t *testing.T) {
	dir := t.TempDir()
	regionPath := filepath.Join(dir, "r.0.0.mca")
	target := filepath.Join(dir, "target.mca")
	if err := os.WriteFile(target, []byte("keep"), 0o644); err != nil {
		t.Fatalf("write target: %v", err)
	}
	if err := os.Symlink(target, regionPath); err != nil {
		t.Fatalf("symlink: %v", err)
	}
	header := make([]byte, regionHeaderSize)
	err := applyRegionJournal(regionPath, header, regionHeaderSize, nil)
	if err == nil {
		t.Fatal("expected applyRegionJournal to reject symlink region file")
	}
	got, readErr := os.ReadFile(target)
	if readErr != nil {
		t.Fatalf("read target: %v", readErr)
	}
	if string(got) != "keep" {
		t.Fatalf("target file was modified: %q", string(got))
	}
}

func TestR19DecodeBlockEntitiesRejectsOutOfRangeIndex(t *testing.T) {
	buf := make([]byte, 0, 32)
	buf = binary.AppendUvarint(buf, 1)                      // count = 1
	buf = binary.AppendUvarint(buf, uint64(WorldHeight<<8)) // out-of-range index
	buf = append(buf, 0, 0, 0)                              // padding so count check passes
	chunk := NewChunk(0, 0)
	if _, err := decodeBlockEntities(buf, 0, chunk, 3); err == nil {
		t.Fatal("expected decodeBlockEntities to reject out-of-range v3 index")
	}
}

func TestR19SaveRegionRejectsOversizedBatch(t *testing.T) {
	// Confirm maxRegionJournalSize guard triggers before allocating sectorBuf.
	// Use a small shared backing slice referenced across many slots to stay memory-safe in the test.
	dir := t.TempDir()
	regionPath := filepath.Join(dir, "r.0.0.mca")
	sharedPayload := make([]byte, 1<<20-6) // just under 1 MiB, pads to 256 sectors = 1 MiB
	payloads := make(map[int][]byte, 260)
	for slot := 0; slot < 260; slot++ {
		payloads[slot] = sharedPayload
	}
	if err := saveRegion(regionPath, payloads); err == nil {
		t.Fatal("expected saveRegion to reject batch exceeding maxRegionJournalSize")
	}
}
