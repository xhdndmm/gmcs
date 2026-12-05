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
