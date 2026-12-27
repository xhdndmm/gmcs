//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package protocol

import "testing"

func TestScoreboardPackets(t *testing.T) {
	packet := EncodeSetObjective("points", "Points", ObjectiveMethodAdd)
	if id, _, _ := DecodeVarInt(packet); id != PlayPacketIDSetObjective {
		t.Fatalf("objective packet id = %#x", id)
	}
	display := EncodeSetDisplayObjective(ScoreboardSlotSidebar, "points")
	if id, _, _ := DecodeVarInt(display); id != PlayPacketIDSetDisplayObjective {
		t.Fatalf("display packet id = %#x", id)
	}
	score := EncodeSetScore("Alice", "points", 7)
	if id, _, _ := DecodeVarInt(score); id != PlayPacketIDSetScore {
		t.Fatalf("score packet id = %#x", id)
	}
	reset := EncodeResetScore("Alice", "points", true)
	if id, _, _ := DecodeVarInt(reset); id != PlayPacketIDResetScore {
		t.Fatalf("reset packet id = %#x", id)
	}
}

func TestSetObjectiveRenderType(t *testing.T) {
	packet := EncodeSetObjectiveWithRenderType("points", "Points", ObjectiveMethodAdd, 1)
	_, offset, err := DecodeVarInt(packet)
	if err != nil {
		t.Fatal(err)
	}
	if _, next, err := readStringAt(packet, offset); err != nil {
		t.Fatal(err)
	} else {
		offset = next
	}
	if packet[offset] != ObjectiveMethodAdd {
		t.Fatalf("method = %d", packet[offset])
	}
	offset++
	offset, err = SkipNBT(packet, offset)
	if err != nil {
		t.Fatal(err)
	}
	renderType, _, err := DecodeVarInt(packet[offset:])
	if err != nil || renderType != 1 {
		t.Fatalf("render type = %d, err=%v", renderType, err)
	}
}
