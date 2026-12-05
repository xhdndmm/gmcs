//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package protocol

import "testing"

func TestSetPlayerTeamPacketLayout(t *testing.T) {
	parameters := TeamParameters{
		DisplayName:       "Red Team",
		Options:           TeamOptionFriendlyFire,
		NametagVisibility: 2,
		CollisionRule:     1,
		Color:             12,
		Prefix:            "[R] ",
		Suffix:            "",
	}
	packet := EncodeSetPlayerTeam("red", TeamMethodAdd, parameters, []string{"Alice", "Bob"})
	id, offset, err := DecodeVarInt(packet)
	if err != nil || id != PlayPacketIDSetPlayerTeam {
		t.Fatalf("packet id = %#x, err=%v", id, err)
	}
	name, offset, err := readStringAt(packet, offset)
	if err != nil || name != "red" {
		t.Fatalf("name = %q, err=%v", name, err)
	}
	if packet[offset] != TeamMethodAdd {
		t.Fatalf("method = %d", packet[offset])
	}
	offset++
	if offset, err = SkipNBT(packet, offset); err != nil {
		t.Fatalf("display component: %v", err)
	}
	if packet[offset] != TeamOptionFriendlyFire || packet[offset+1] != 2 || packet[offset+2] != 1 {
		t.Fatalf("parameters = %v", packet[offset:offset+3])
	}
	offset += 3
	color, size, err := DecodeVarInt(packet[offset:])
	if err != nil || color != 12 {
		t.Fatalf("color = %d, err=%v", color, err)
	}
	offset += size
	if offset, err = SkipNBT(packet, offset); err != nil {
		t.Fatalf("prefix component: %v", err)
	}
	if offset, err = SkipNBT(packet, offset); err != nil {
		t.Fatalf("suffix component: %v", err)
	}
	count, size, err := DecodeVarInt(packet[offset:])
	if err != nil || count != 2 {
		t.Fatalf("player count = %d, err=%v", count, err)
	}
	offset += size
	for _, want := range []string{"Alice", "Bob"} {
		got, next, err := readStringAt(packet, offset)
		if err != nil || got != want {
			t.Fatalf("player = %q, want %q, err=%v", got, want, err)
		}
		offset = next
	}
	if offset != len(packet) {
		t.Fatalf("trailing bytes: %d", len(packet)-offset)
	}

	remove := EncodeSetPlayerTeam("red", TeamMethodRemove, TeamParameters{}, nil)
	if remove[len(remove)-1] != TeamMethodRemove {
		t.Fatalf("remove packet = %x", remove)
	}
}
