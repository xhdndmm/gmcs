//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package world

import (
	"encoding/binary"
	"hash/crc32"
	"math"
	"testing"
)

func TestSecurityRound4RegionJournalOffsetOverflow(t *testing.T) {
	buf := make([]byte, 0, 4+regionHeaderSize+12+12+sectorSize+4)
	buf = append(buf, regionJournalMagic...)
	buf = append(buf, make([]byte, regionHeaderSize)...)
	buf = binary.BigEndian.AppendUint64(buf, uint64(regionHeaderSize+sectorSize))
	buf = binary.BigEndian.AppendUint32(buf, 1)
	badOffset := int64(math.MaxInt64) - int64(math.MaxInt64%sectorSize)
	buf = binary.BigEndian.AppendUint64(buf, uint64(badOffset))
	buf = binary.BigEndian.AppendUint32(buf, sectorSize)
	buf = append(buf, make([]byte, sectorSize)...)
	sum := crc32.ChecksumIEEE(buf)
	buf = binary.BigEndian.AppendUint32(buf, sum)

	if _, _, _, err := decodeRegionJournal(buf); err == nil {
		t.Fatal("expected decodeRegionJournal to reject int64-overflowing writeOffset")
	}
}

func TestSecurityRound4MemorySnapshotDeepCopyAndDimensionCheck(t *testing.T) {
	w, err := OpenDimension(t.TempDir(), FlatGenerator{}, DimensionOverworld)
	if err != nil {
		t.Fatalf("OpenDimension overworld: %v", err)
	}
	defer func() { _ = w.Close() }()

	w.SetBlock(1, 64, 1, 1)
	c, ok := w.ChunkAt(ChunkPos{X: 0, Z: 0})
	if !ok || c == nil {
		t.Fatal("chunk (0,0) not loaded")
	}
	c.SetBlockEntity(1, 64, 1, BlockEntity{
		TypeID: 1,
		Items:  []ContainerItem{{ItemID: 1, Count: 5}},
		Bees:   []BeeEntry{{TicksInHive: 10, MinTicksInHive: 20}},
	})
	snap := w.CaptureMemorySnapshot()

	c.SetBlockEntity(1, 64, 1, BlockEntity{
		TypeID: 1,
		Items:  []ContainerItem{{ItemID: 2, Count: 99}},
	})
	if _, err := w.RestoreMemorySnapshot(snap); err != nil {
		t.Fatalf("RestoreMemorySnapshot failed: %v", err)
	}
	c2, _ := w.ChunkAt(ChunkPos{X: 0, Z: 0})
	restored, ok := c2.BlockEntityAt(1, 64, 1)
	if !ok || len(restored.Items) != 1 || restored.Items[0].Count != 5 {
		t.Fatalf("snapshot did not isolate BlockEntity.Items: %+v", restored)
	}

	nether, err := OpenDimension(t.TempDir(), FlatGenerator{}, DimensionNether)
	if err != nil {
		t.Fatalf("OpenDimension nether: %v", err)
	}
	defer func() { _ = nether.Close() }()
	if _, err := nether.RestoreMemorySnapshot(snap); err == nil {
		t.Fatal("expected RestoreMemorySnapshot to reject cross-dimension snapshot")
	}
}
