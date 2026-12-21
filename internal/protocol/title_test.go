//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package protocol

import (
	"encoding/binary"
	"testing"
)

func TestEncodeTitlePackets(t *testing.T) {
	component := AppendNBTString(nil, "Hi")
	cases := []struct {
		name string
		id   int32
		pkt  []byte
	}{
		{"clear", PlayPacketIDClearTitles, EncodeClearTitles(false)},
		{"title", PlayPacketIDSetTitleText, EncodeSetTitleText(component)},
		{"subtitle", PlayPacketIDSetSubtitleText, EncodeSetSubtitleText(component)},
		{"actionbar", PlayPacketIDSetActionBarText, EncodeSetActionBarText(component)},
	}
	for _, c := range cases {
		id, offset, err := DecodeVarInt(c.pkt)
		if err != nil || id != c.id {
			t.Fatalf("%s 包 ID = %d, %v; want %d", c.name, id, err, c.id)
		}
		if c.name == "clear" && (len(c.pkt) != offset+1 || c.pkt[offset] != 0) {
			t.Fatalf("clear 包应携带 resetTimes=false，实际 %x", c.pkt)
		}
		if c.name != "clear" && string(c.pkt[offset:]) != string(component) {
			t.Fatalf("%s 组件负载不匹配", c.name)
		}
	}
	anim := EncodeSetTitlesAnimation(10, 70, 20)
	id, offset, err := DecodeVarInt(anim)
	if err != nil || id != PlayPacketIDSetTitlesAnimation {
		t.Fatalf("animation 包 ID = %d, %v", id, err)
	}
	for _, want := range []int32{10, 70, 20} {
		if offset+4 > len(anim) {
			t.Fatalf("animation 负载不足: offset=%d len=%d", offset, len(anim))
		}
		got := int32(binary.BigEndian.Uint32(anim[offset : offset+4]))
		if got != want {
			t.Fatalf("animation 值 = %d; want %d", got, want)
		}
		offset += 4
	}
}
