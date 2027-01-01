//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package protocol

import (
	"bytes"
	"crypto/aes"
	"math"
	"strings"
	"testing"
)

func TestSecurityR10ClientBrandLength(t *testing.T) {
	okPayload := AppendString(nil, "vanilla")
	brand, err := ParseClientBrand(okPayload)
	if err != nil || brand != "vanilla" {
		t.Fatalf("expected vanilla, got %q (err=%v)", brand, err)
	}
	tooLong := AppendString(nil, strings.Repeat("a", MaxCustomPayloadSize+1))
	if _, err := ParseClientBrand(tooLong); err == nil {
		t.Fatal("expected oversized client brand to be rejected")
	}
}

func TestSecurityR10EncryptionResponseAndHelpers(t *testing.T) {
	secret := bytes.Repeat([]byte{0x42}, 16)
	token := []byte{1, 2, 3, 4}

	// Trailing bytes rejected.
	withTrailing := AppendVarInt(nil, LoginServerboundPacketIDEncryptionResponse)
	withTrailing = appendByteArray(withTrailing, secret)
	withTrailing = appendByteArray(withTrailing, token)
	withTrailing = append(withTrailing, 0x00)
	if _, _, err := ParseEncryptionResponse(withTrailing); err == nil {
		t.Fatal("expected trailing bytes to be rejected")
	}

	// Empty secret rejected.
	emptySecret := AppendVarInt(nil, LoginServerboundPacketIDEncryptionResponse)
	emptySecret = appendByteArray(emptySecret, nil)
	emptySecret = appendByteArray(emptySecret, token)
	if _, _, err := ParseEncryptionResponse(emptySecret); err == nil {
		t.Fatal("expected empty shared secret to be rejected")
	}

	// Oversized secret rejected.
	bigSecret := AppendVarInt(nil, LoginServerboundPacketIDEncryptionResponse)
	bigSecret = appendByteArray(bigSecret, bytes.Repeat([]byte{0xAA}, maxEncryptedFieldSize+1))
	bigSecret = appendByteArray(bigSecret, token)
	if _, _, err := ParseEncryptionResponse(bigSecret); err == nil {
		t.Fatal("expected oversized shared secret to be rejected")
	}

	// Empty verify token rejected.
	emptyToken := AppendVarInt(nil, LoginServerboundPacketIDEncryptionResponse)
	emptyToken = appendByteArray(emptyToken, secret)
	emptyToken = appendByteArray(emptyToken, nil)
	if _, _, err := ParseEncryptionResponse(emptyToken); err == nil {
		t.Fatal("expected empty verify token to be rejected")
	}

	// VerifyTokenEqual constant-time helper.
	if VerifyTokenEqual(nil, nil) {
		t.Fatal("expected empty tokens to be rejected")
	}
	if !VerifyTokenEqual(token, []byte{1, 2, 3, 4}) {
		t.Fatal("expected matching tokens to be accepted")
	}
	if VerifyTokenEqual(token, []byte{1, 2, 3, 5}) {
		t.Fatal("expected mismatched tokens to be rejected")
	}

	// readByteArrayAt negative/OOB offset must not panic.
	if _, _, err := readByteArrayAt([]byte{0}, -1); err == nil {
		t.Fatal("expected negative offset error")
	}
	if _, _, err := readByteArrayAt([]byte{0}, 2); err == nil {
		t.Fatal("expected out-of-range offset error")
	}
}

func TestSecurityR10EncryptionNilGuards(t *testing.T) {
	var nilReader *StreamReader
	if _, err := nilReader.Read(make([]byte, 8)); err == nil {
		t.Fatal("expected nil StreamReader.Read error")
	}
	if _, err := NewStreamReader(nil, nil).Read(make([]byte, 8)); err == nil {
		t.Fatal("expected uninitialized StreamReader.Read error")
	}

	var nilWriter *StreamWriter
	if _, err := nilWriter.Write([]byte("hi")); err == nil {
		t.Fatal("expected nil StreamWriter.Write error")
	}
	if _, err := NewStreamWriter(nil, nil).Write([]byte("hi")); err == nil {
		t.Fatal("expected uninitialized StreamWriter.Write error")
	}

	// Empty write on valid writer returns 0, nil.
	block, err := aes.NewCipher(bytes.Repeat([]byte{0x11}, 16))
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	w := NewStreamWriter(&buf, NewCFB8Encrypter(block, bytes.Repeat([]byte{0x22}, aes.BlockSize)))
	if n, err := w.Write(nil); err != nil || n != 0 {
		t.Fatalf("empty write: got (%d, %v)", n, err)
	}

	// Nil block panics with explicit message instead of nil deref.
	defer func() {
		r := recover()
		if r == nil {
			t.Fatal("expected panic for nil CFB8 block")
		}
	}()
	_ = NewCFB8Encrypter(nil, make([]byte, 16))
}

func TestSecurityR10LoginStartUsernameValidation(t *testing.T) {
	uuid := [16]byte{1, 2, 3, 4}
	makePkt := func(name string) []byte {
		p := AppendVarInt(nil, LoginPacketIDStart)
		p = AppendString(p, name)
		return append(p, uuid[:]...)
	}

	if _, err := ParseLoginStart(makePkt("")); err == nil {
		t.Fatal("expected empty username to be rejected")
	}
	if _, err := ParseLoginStart(makePkt(strings.Repeat("a", 65))); err == nil {
		t.Fatal("expected oversized username to be rejected")
	}
	if _, err := ParseLoginStart(makePkt("bad\x00name")); err == nil {
		t.Fatal("expected NUL in username to be rejected")
	}
	if _, err := ParseLoginStart(makePkt("bad\nname")); err == nil {
		t.Fatal("expected newline in username to be rejected")
	}
	got, err := ParseLoginStart(makePkt("Steve"))
	if err != nil || got.Name != "Steve" {
		t.Fatalf("expected valid username, got %+v (err=%v)", got, err)
	}
}

func TestSecurityR10HandshakeControlChars(t *testing.T) {
	makePkt := func(addr string) []byte {
		p := AppendVarInt(nil, 0)
		p = AppendVarInt(p, 774)
		p = AppendString(p, addr)
		p = append(p, 0x63, 0xDD)
		return AppendVarInt(p, 1)
	}
	if _, err := ParseHandshake(makePkt("localhost\x00evil")); err == nil {
		t.Fatal("expected NUL in server address to be rejected")
	}
	if _, err := ParseHandshake(makePkt("localhost\r\n")); err == nil {
		t.Fatal("expected CRLF in server address to be rejected")
	}
}

func TestSecurityR10CommandsHardening(t *testing.T) {
	// ParseTabCompleteRequest trailing bytes & length cap.
	tab := AppendVarInt(nil, PlayServerboundPacketIDTabComplete)
	tab = AppendVarInt(tab, 1)
	tab = AppendString(tab, "/help")
	if _, _, err := ParseTabCompleteRequest(append(append([]byte(nil), tab...), 0x00)); err == nil {
		t.Fatal("expected trailing bytes in tab complete to be rejected")
	}
	tabLong := AppendVarInt(nil, PlayServerboundPacketIDTabComplete)
	tabLong = AppendVarInt(tabLong, 1)
	tabLong = AppendString(tabLong, strings.Repeat("x", maxChatCommandLength+1))
	if _, _, err := ParseTabCompleteRequest(tabLong); err == nil {
		t.Fatal("expected oversized tab complete text to be rejected")
	}

	// ParseChatCommand trailing bytes rejected for unsigned packet.
	cmd := AppendVarInt(nil, PlayServerboundPacketIDChatCommand)
	cmd = AppendString(cmd, "help")
	if _, err := ParseChatCommand(append(cmd, 0x00)); err == nil {
		t.Fatal("expected trailing bytes in unsigned chat command to be rejected")
	}

	// ParseChangeGameMode trailing bytes rejected.
	gm := AppendVarInt(nil, PlayServerboundPacketIDChangeGameMode)
	gm = AppendVarInt(gm, 1)
	if _, err := ParseChangeGameMode(append(gm, 0x00)); err == nil {
		t.Fatal("expected trailing bytes in change game mode to be rejected")
	}

	// EncodeDeclareCommands handles deeply nested command trees without stack overflow.
	deep := CommandArg{Name: "leaf", Literal: true, Executable: true}
	for i := 0; i < 128; i++ {
		deep = CommandArg{Name: "n", Literal: true, Children: []CommandArg{deep}}
	}
	encoded := EncodeDeclareCommands([]CommandDef{{Name: "deep", Args: []CommandArg{deep}}})
	if len(encoded) == 0 {
		t.Fatal("expected non-empty encoded commands")
	}
}

func TestSecurityR10DialogTrailingBytes(t *testing.T) {
	payload := AppendString(nil, "minecraft:test")
	payload = append(payload, 0x00, 0xFF) // has_payload=false + trailing byte
	if _, err := DecodeCustomClickAction(payload); err == nil {
		t.Fatal("expected trailing bytes when has_payload=false to be rejected")
	}
}

func TestSecurityR10MovementTrailingAndNonFinite(t *testing.T) {
	// Position with trailing byte.
	pos := AppendVarInt(nil, PlayServerboundPacketIDPlayerPosition)
	pos = AppendFloat64(pos, 1)
	pos = AppendFloat64(pos, 64)
	pos = AppendFloat64(pos, 1)
	pos = append(pos, 0x01, 0x00)
	if _, _, _, _, err := ParsePlayerPosition(pos); err == nil {
		t.Fatal("expected trailing byte in position packet to be rejected")
	}

	// PositionRotation with NaN.
	posRot := AppendVarInt(nil, PlayServerboundPacketIDPlayerPositionRotation)
	posRot = AppendFloat64(posRot, math.NaN())
	posRot = AppendFloat64(posRot, 64)
	posRot = AppendFloat64(posRot, 1)
	posRot = AppendFloat32(posRot, 0)
	posRot = AppendFloat32(posRot, 0)
	posRot = append(posRot, 0x01)
	if _, _, _, _, _, _, err := ParsePlayerPositionRotation(posRot); err == nil {
		t.Fatal("expected NaN position to be rejected")
	}

	// Rotation with trailing byte.
	rot := AppendVarInt(nil, PlayServerboundPacketIDPlayerRotation)
	rot = AppendFloat32(rot, 0)
	rot = AppendFloat32(rot, 0)
	rot = append(rot, 0x01, 0x00)
	if _, _, _, err := ParsePlayerRotation(rot); err == nil {
		t.Fatal("expected trailing byte in rotation packet to be rejected")
	}
}

func TestSecurityR10SignControlChars(t *testing.T) {
	p := AppendVarInt(nil, PlayServerboundPacketIDSignUpdate)
	p = AppendInt64(p, PackPosition(0, 64, 0))
	p = AppendBool(p, true)
	p = AppendString(p, "line1\x00bad")
	p = AppendString(p, "ok")
	p = AppendString(p, "ok")
	p = AppendString(p, "ok")
	if _, err := ParseSignUpdate(p); err == nil {
		t.Fatal("expected control character in sign line to be rejected")
	}
}

func TestSecurityR10NBTInvalidListElementAndBounds(t *testing.T) {
	// List tag with unknown element type 0x7F and length 0 must be rejected.
	invalidList := []byte{9, 0x7F, 0, 0, 0, 0}
	if _, err := SkipNBT(invalidList, 0); err == nil {
		t.Fatal("expected unknown list element type to be rejected")
	}

	// skipNBTValue rejects negative/out-of-range offset without panicking.
	budget := maxNBTSkipNodes
	if _, err := skipNBTValue([]byte{1, 2}, -1, 1, 0, &budget); err == nil {
		t.Fatal("expected negative offset error in skipNBTValue")
	}
	if _, err := skipNBTValue([]byte{1, 2}, 5, 1, 0, &budget); err == nil {
		t.Fatal("expected out-of-range offset error in skipNBTValue")
	}
}
