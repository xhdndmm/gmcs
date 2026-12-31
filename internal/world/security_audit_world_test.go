package world

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestSecurityOpenRegionRejectsSymlinkAndDirectory(t *testing.T) {
	dir := t.TempDir()
	if _, err := openRegion(dir); err == nil {
		t.Fatal("expected openRegion to reject directory")
	}
	if runtime.GOOS != "windows" {
		target := filepath.Join(dir, "real.gmr")
		if err := os.WriteFile(target, []byte("region"), 0o600); err != nil {
			t.Fatal(err)
		}
		link := filepath.Join(dir, "link.gmr")
		if err := os.Symlink(target, link); err != nil {
			t.Fatal(err)
		}
		if _, err := openRegion(link); err == nil {
			t.Fatal("expected openRegion to reject symlink")
		}
	}
}

func TestSecurityDecodeBlockEntitiesCommandLengthCap(t *testing.T) {
	chunk := NewChunk(0, 0)
	chunk.SetBlockEntity(0, 64, 0, BlockEntity{
		TypeID:  1,
		Command: strings.Repeat("a", 32768),
	})
	payload := encodeChunkPayload(chunk)
	if _, err := decodeChunkPayload(payload); err == nil {
		t.Fatal("expected decodeChunkPayload to reject command longer than 32767 bytes")
	}

	// Verify exact boundary (32767) still succeeds.
	chunk.SetBlockEntity(0, 64, 0, BlockEntity{
		TypeID:  1,
		Command: strings.Repeat("b", 32767),
	})
	okPayload := encodeChunkPayload(chunk)
	decoded, err := decodeChunkPayload(okPayload)
	if err != nil {
		t.Fatalf("decodeChunkPayload(32767) failed: %v", err)
	}
	be, ok := decoded.BlockEntityAt(0, 64, 0)
	if !ok || len(be.Command) != 32767 {
		t.Fatalf("unexpected decoded command length: ok=%v len=%d", ok, len(be.Command))
	}
}

func TestSecuritySetBlockInChunkMarksDirtyBeforeMutation(t *testing.T) {
	dir := t.TempDir()
	w, err := Open(dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()

	chunk := NewChunk(0, 0)
	w.mu.Lock()
	w.chunks[ChunkPos{X: 0, Z: 0}] = chunk
	w.mu.Unlock()
	w.setBlockInChunk(chunk, 1, 64, 1, 1)

	w.mu.RLock()
	_, dirty := w.dirty[ChunkPos{X: 0, Z: 0}]
	w.mu.RUnlock()
	if !dirty {
		t.Fatal("expected chunk to be marked dirty after setBlockInChunk")
	}
}
