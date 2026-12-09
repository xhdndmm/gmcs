//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package protocol

import "testing"

func TestEncodeStopSound(t *testing.T) {
	all := EncodeStopSound(nil, "")
	id, offset, err := DecodeVarInt(all)
	if err != nil || id != PlayPacketIDStopSound || len(all) != offset+1 || all[offset] != 0 {
		t.Fatalf("stop all = %x, id=%d off=%d err=%v", all, id, offset, err)
	}
	source := int32(SoundCategoryWeather)
	weather := EncodeStopSound(&source, "")
	id, offset, err = DecodeVarInt(weather)
	if err != nil || id != PlayPacketIDStopSound || weather[offset] != 1 {
		t.Fatalf("stop source = %x", weather)
	}
	gotSource, n, err := DecodeVarInt(weather[offset+1:])
	if err != nil || gotSource != source || len(weather) != offset+1+n {
		t.Fatalf("source = %d, n=%d, err=%v", gotSource, n, err)
	}
	named := EncodeStopSound(&source, "minecraft:weather.rain")
	id, offset, err = DecodeVarInt(named)
	if err != nil || id != PlayPacketIDStopSound || named[offset] != 3 {
		t.Fatalf("stop named = %x", named)
	}
}
