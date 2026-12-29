//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package protocol

import (
	"bytes"
	"io"
	"testing"
)

func TestDialogPacketsEncodeAndDecode(t *testing.T) {
	if raw := EncodePlayClearDialog(); !bytes.Equal(raw, AppendVarInt(nil, PlayPacketIDClearDialog)) {
		t.Fatalf("EncodePlayClearDialog = %x", raw)
	}
	if raw := EncodeConfigClearDialog(); !bytes.Equal(raw, AppendVarInt(nil, ConfigPacketIDClearDialog)) {
		t.Fatalf("EncodeConfigClearDialog = %x", raw)
	}

	// Play ShowDialog by registry ID (Holder = id + 1)
	byID := EncodePlayShowDialog(2, nil)
	r := bytes.NewReader(byID)
	pid, err := ReadVarInt(r)
	if err != nil || pid != PlayPacketIDShowDialog {
		t.Fatalf("PlayShowDialog pid = (%#x, %v)", pid, err)
	}
	holder, err := ReadVarInt(r)
	if err != nil || holder != 3 || r.Len() != 0 {
		t.Fatalf("PlayShowDialog holder = (%d, rem=%d, err=%v), want (3, 0, nil)", holder, r.Len(), err)
	}

	// Play ShowDialog inline NBT (Holder = 0 + NBT)
	inlineNBT := []byte{0x0a, 0x00}
	byInline := EncodePlayShowDialog(-1, inlineNBT)
	r = bytes.NewReader(byInline)
	pid, err = ReadVarInt(r)
	if err != nil || pid != PlayPacketIDShowDialog {
		t.Fatalf("PlayShowDialog inline pid = (%#x, %v)", pid, err)
	}
	holder, err = ReadVarInt(r)
	rem, _ := io.ReadAll(r)
	if err != nil || holder != 0 || !bytes.Equal(rem, inlineNBT) {
		t.Fatalf("PlayShowDialog inline = (holder=%d, nbt=%x, err=%v)", holder, rem, err)
	}

	// Config ShowDialog inline NBT
	cfgShow := EncodeConfigShowDialog(inlineNBT)
	r = bytes.NewReader(cfgShow)
	pid, err = ReadVarInt(r)
	rem, _ = io.ReadAll(r)
	if err != nil || pid != ConfigPacketIDShowDialog || !bytes.Equal(rem, inlineNBT) {
		t.Fatalf("ConfigShowDialog = (pid=%#x, nbt=%x, err=%v)", pid, rem, err)
	}

	// DecodeCustomClickAction with optional NBT payload
	var payload []byte
	payload = AppendString(payload, "custom:confirm")
	payload = append(payload, 1) // hasPayload = true
	payload = append(payload, 0x0a, 0x00)
	act, err := DecodeCustomClickAction(payload)
	if err != nil {
		t.Fatalf("DecodeCustomClickAction: %v", err)
	}
	if act.ID != "custom:confirm" || !act.HasPayload || !bytes.Equal(act.PayloadNBT, inlineNBT) {
		t.Fatalf("decoded action = %+v", act)
	}
}
