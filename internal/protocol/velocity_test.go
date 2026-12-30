//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package protocol

import (
	"bytes"
	"testing"
)

func TestLoginPluginRequestAndResponseRoundTrip(t *testing.T) {
	req := EncodeLoginPluginRequest(42, VelocityForwardingChannel, []byte{VelocityForwardingMaxVersion})
	id, off, err := DecodeVarInt(req)
	if err != nil || id != LoginPacketIDCustomQuery {
		t.Fatalf("unexpected request packet id=%d err=%v", id, err)
	}
	msgID, size, err := DecodeVarInt(req[off:])
	if err != nil || msgID != 42 {
		t.Fatalf("unexpected message id=%d err=%v", msgID, err)
	}
	off += size
	channel, off, err := readStringAt(req, off)
	if err != nil || channel != VelocityForwardingChannel {
		t.Fatalf("unexpected channel=%q err=%v", channel, err)
	}
	if !bytes.Equal(req[off:], []byte{VelocityForwardingMaxVersion}) {
		t.Fatalf("unexpected data=%x", req[off:])
	}

	rawResp := AppendVarInt(nil, LoginServerboundPacketIDCustomQueryAnswer)
	rawResp = AppendVarInt(rawResp, 42)
	rawResp = append(rawResp, 0x01, 0xDE, 0xAD)
	resp, err := ParseLoginPluginResponse(rawResp)
	if err != nil {
		t.Fatalf("ParseLoginPluginResponse failed: %v", err)
	}
	if resp.MessageID != 42 || !resp.Successful || !bytes.Equal(resp.Data, []byte{0xDE, 0xAD}) {
		t.Fatalf("unexpected response: %+v", resp)
	}

	rawFail := AppendVarInt(nil, LoginServerboundPacketIDCustomQueryAnswer)
	rawFail = AppendVarInt(rawFail, 7)
	rawFail = append(rawFail, 0x00)
	failResp, err := ParseLoginPluginResponse(rawFail)
	if err != nil || failResp.MessageID != 7 || failResp.Successful || len(failResp.Data) != 0 {
		t.Fatalf("unexpected unsuccessful response: %+v err=%v", failResp, err)
	}
}

func TestVelocityPlayerInfoRoundTripAndHMACVerification(t *testing.T) {
	want := VelocityPlayerInfo{
		Version: 4,
		Address: "203.0.113.42",
		UUID:    [16]byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16},
		Name:    "Alex",
		Properties: []GameProfileProperty{
			{Name: "textures", Value: "base64skin", Signed: true, Signature: "mojangsig"},
			{Name: "custom", Value: "val", Signed: false},
		},
	}
	const secret = "super-secret-velocity-key"
	payload := MarshalVelocityPlayerInfo(want, secret)

	got, err := ParseVelocityPlayerInfo(payload, secret)
	if err != nil {
		t.Fatalf("ParseVelocityPlayerInfo failed: %v", err)
	}
	if got.Version != want.Version || got.Address != want.Address || got.UUID != want.UUID || got.Name != want.Name {
		t.Fatalf("decoded mismatch: got=%+v want=%+v", got, want)
	}
	if len(got.Properties) != 2 || got.Properties[0] != want.Properties[0] || got.Properties[1] != want.Properties[1] {
		t.Fatalf("properties mismatch: got=%+v want=%+v", got.Properties, want.Properties)
	}

	// Wrong secret must fail
	if _, err := ParseVelocityPlayerInfo(payload, "wrong-secret"); err == nil {
		t.Fatal("expected error for wrong secret")
	}

	// Tampered payload byte must fail
	tampered := append([]byte(nil), payload...)
	tampered[len(tampered)-1] ^= 0xFF
	if _, err := ParseVelocityPlayerInfo(tampered, secret); err == nil {
		t.Fatal("expected error for tampered payload")
	}

	// Unsupported version must fail
	badVer := want
	badVer.Version = 99
	if _, err := ParseVelocityPlayerInfo(MarshalVelocityPlayerInfo(badVer, secret), secret); err == nil {
		t.Fatal("expected error for unsupported version")
	}
}
