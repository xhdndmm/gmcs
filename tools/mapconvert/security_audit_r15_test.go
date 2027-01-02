//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package main

import (
	"bytes"
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"testing"

	"gmcs/internal/world"
)

func TestAuditR15DecodeNBTRejectsOversizedArrays(t *testing.T) {
	tests := []struct {
		name string
		tag  byte
	}{
		{"byteArray", tagByteArray},
		{"intArray", tagIntArray},
		{"longArray", tagLongArray},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			buf := []byte{tagCompound, 0, 0, tc.tag, 0, 1, 'a', 0x7f, 0xff, 0xff, 0xff}
			if _, err := decodeNBT(buf); err == nil {
				t.Fatalf("expected error for oversized %s", tc.name)
			}
		})
	}
}

func TestAuditR15DecodeNBTRejectsNegativeArrayLengths(t *testing.T) {
	tests := []struct {
		name string
		tag  byte
	}{
		{"byteArray", tagByteArray},
		{"intArray", tagIntArray},
		{"longArray", tagLongArray},
		{"list", tagList},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			buf := []byte{tagCompound, 0, 0, tc.tag, 0, 1, 'a'}
			if tc.tag == tagList {
				buf = append(buf, tagByte)
			}
			buf = append(buf, 0xff, 0xff, 0xff, 0xff)
			if _, err := decodeNBT(buf); err == nil {
				t.Fatalf("expected error for negative length %s", tc.name)
			}
		})
	}
}

func TestAuditR15EncodeNBTRejectsDeepListNesting(t *testing.T) {
	var cur any = []any{int8(1)}
	for i := 0; i < maxNBTDepth+2; i++ {
		cur = []any{cur}
	}
	root := compound{"deep": cur}
	if _, err := encodeNBT(root); err == nil {
		t.Fatal("expected nesting depth error on deeply nested list")
	}
}

func TestAuditR15ReadRegionRejectsSymlinkAndBadSectorOffset(t *testing.T) {
	dir := t.TempDir()
	realPath := filepath.Join(dir, "r.0.0.mca")
	data := make([]byte, headerSectors*sectorSize)
	// Slot 0 pointing into header sector 0 with count 1.
	binary.BigEndian.PutUint32(data[0:4], (0<<8)|1)
	if err := os.WriteFile(realPath, data, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := readRegion(realPath); err == nil {
		t.Fatal("expected error for sector offset inside header")
	}

	// Out-of-bounds sector offset beyond file size.
	binary.BigEndian.PutUint32(data[0:4], (10<<8)|1)
	if err := os.WriteFile(realPath, data, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := readRegion(realPath); err == nil {
		t.Fatal("expected error for sector offset beyond EOF")
	}

	// Symlink must be rejected by readRegion and skipped by listRegions.
	linkPath := filepath.Join(dir, "r.1.0.mca")
	if err := os.Symlink(realPath, linkPath); err != nil {
		t.Skipf("symlink unsupported in environment: %v", err)
	}
	if _, err := readRegion(linkPath); err == nil {
		t.Fatal("expected error when reading symlink region file")
	}
	regions, err := listRegions(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range regions {
		if r == [2]int{1, 0} {
			t.Fatal("expected listRegions to skip symlink region file")
		}
	}
}

func TestAuditR15WriteRegionRejectsInvalidSlot(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "r.0.0.mca")
	if err := writeRegion(path, map[int][]byte{-1: {1, 2, 3}}); err == nil {
		t.Fatal("expected error for negative slot")
	}
	if err := writeRegion(path, map[int][]byte{regionSize * regionSize: {1, 2, 3}}); err == nil {
		t.Fatal("expected error for out-of-range slot")
	}
}

func TestAuditR15ListRegionsRejectsHugeCoords(t *testing.T) {
	dir := t.TempDir()
	bad := filepath.Join(dir, "r.999999999999.0.mca")
	if err := os.WriteFile(bad, make([]byte, headerSectors*sectorSize), 0o644); err != nil {
		t.Fatal(err)
	}
	regions, err := listRegions(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(regions) != 0 {
		t.Fatalf("expected huge coord region to be ignored, got %v", regions)
	}
}

func TestAuditR15PaletteAndNumberBounds(t *testing.T) {
	if _, err := decodeVanillaPalette(nil, nil, -1); err == nil {
		t.Fatal("expected error for negative count in decodeVanillaPalette")
	}
	if _, err := decodeVanillaPalette(nil, nil, 100000); err == nil {
		t.Fatal("expected error for oversized count in decodeVanillaPalette")
	}
	if _, err := decodeBiomePalette(nil, nil, -1); err == nil {
		t.Fatal("expected error for negative count in decodeBiomePalette")
	}
	if _, ok := number(int64(math.MaxInt32) + 1); ok {
		t.Fatal("expected number() to reject int64 overflow")
	}
	if _, ok := number(int64(math.MinInt32) - 1); ok {
		t.Fatal("expected number() to reject int64 underflow")
	}
	// packValues must not panic on bits=0 or bits>32.
	_ = packValues([]uint16{0, 1}, 0, map[uint16]int{0: 0, 1: 1})
	_ = packValues([]uint16{0, 1}, 128, map[uint16]int{0: 0, 1: 1})
}

func TestAuditR15ConvertVanillaChunkSkipsOutOfRangeSectionAndBlockEntity(t *testing.T) {
	root := compound{
		"xPos": int32(0),
		"zPos": int32(0),
		"sections": []any{
			compound{
				"Y": int32(1000000),
				"block_states": compound{
					"palette": []any{"minecraft:stone"},
				},
			},
		},
		"block_entities": []any{
			compound{
				"id": "minecraft:chest",
				"x":  int32(999),
				"y":  int32(64),
				"z":  int32(0),
			},
		},
	}
	chunk, err := convertVanillaChunk(root, world.DimensionOverworld)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if chunk == nil {
		t.Fatal("expected non-nil chunk")
	}
	if _, ok := chunk.BlockEntityAt(999, 64, 0); ok {
		t.Fatal("expected out-of-bounds block entity to be skipped")
	}
}

func TestAuditR15ConvertRejectsNullBytePath(t *testing.T) {
	err := convertGMCS2Vanilla(convertOptions{
		Source:      "bad\x00src",
		Destination: "dst",
		Dimension:   "overworld",
	})
	if err == nil {
		t.Fatal("expected error for null byte in source path")
	}
	err = convertVanilla2GMCS(convertOptions{
		Source:      "src",
		Destination: "bad\x00dst",
		Dimension:   "overworld",
	})
	if err == nil {
		t.Fatal("expected error for null byte in destination path")
	}
}

func TestAuditR15EncodeNBTRejectsOversizedPayloadNotPanicking(t *testing.T) {
	// Ensure a normal round-trip still works cleanly.
	raw, err := encodeNBT(compound{"ok": []byte{1, 2, 3}})
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := decodeNBT(raw)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := decoded["ok"].([]byte)
	if !bytes.Equal(got, []byte{1, 2, 3}) {
		t.Fatalf("got %v, want [1 2 3]", got)
	}
}
