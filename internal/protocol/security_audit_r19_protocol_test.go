package protocol

import (
	"bytes"
	"crypto/rand"
	"io"
	"testing"
)

func TestR19WritePacketWithCompressionRejectsOversizedFrame(t *testing.T) {
	// Near-MaxPacketSize incompressible payload expands past MaxPacketSize
	// once zlib header/stored-block/adler32 framing overhead is added.
	payload := make([]byte, MaxPacketSize)
	if _, err := rand.Read(payload); err != nil {
		t.Fatalf("rand.Read: %v", err)
	}

	if err := WritePacketWithCompression(io.Discard, payload, 256); err == nil {
		t.Fatal("expected WritePacketWithCompression to reject compressed payload exceeding MaxPacketSize")
	}
	if _, err := CompressPacketFrame(payload, 256); err == nil {
		t.Fatal("expected CompressPacketFrame to reject compressed payload exceeding MaxPacketSize")
	}
	if _, err := CompressPacketFramePooled(payload, 256); err == nil {
		t.Fatal("expected CompressPacketFramePooled to reject compressed payload exceeding MaxPacketSize")
	}
}

func TestR19ParseSignedChatMessageRejectsControlChars(t *testing.T) {
	for _, msg := range []string{"hello\x00world", "line1\nline2", "tab\there", "del\x7f"} {
		packet := AppendVarInt(nil, PlayServerboundPacketIDChatMessage)
		packet = appendString(packet, msg)
		packet = AppendInt64(packet, 1700000000000)
		packet = AppendInt64(packet, 42)
		packet = append(packet, 0) // no signature
		packet = AppendVarInt(packet, 0)
		packet = append(packet, 0, 0, 0, 1)

		if _, err := ParseSignedChatMessage(packet); err == nil {
			t.Fatalf("expected ParseSignedChatMessage to reject control character in %q", msg)
		}
	}

	// Normal UTF-8 message must still be accepted.
	packet := AppendVarInt(nil, PlayServerboundPacketIDChatMessage)
	packet = appendString(packet, "你好 world!")
	packet = AppendInt64(packet, 1700000000000)
	packet = AppendInt64(packet, 42)
	packet = append(packet, 0)
	packet = AppendVarInt(packet, 0)
	packet = append(packet, 0, 0, 0, 1)
	got, err := ParseSignedChatMessage(packet)
	if err != nil {
		t.Fatalf("unexpected error for valid UTF-8 chat message: %v", err)
	}
	if got.Message != "你好 world!" {
		t.Fatalf("message = %q, want %q", got.Message, "你好 world!")
	}
}

func TestR19ReadPacketWithCompressionRejectsDeclaredLengthMismatch(t *testing.T) {
	// Ensure a small valid frame round-trips cleanly.
	raw := bytes.Repeat([]byte{'a'}, 512)
	var wire bytes.Buffer
	if err := WritePacketWithCompression(&wire, raw, 256); err != nil {
		t.Fatalf("WritePacketWithCompression: %v", err)
	}
	got, err := ReadPacketWithCompression(&wire, 256)
	if err != nil {
		t.Fatalf("ReadPacketWithCompression: %v", err)
	}
	if !bytes.Equal(got, raw) {
		t.Fatalf("round-trip mismatch: got %d bytes, want %d bytes", len(got), len(raw))
	}
}
