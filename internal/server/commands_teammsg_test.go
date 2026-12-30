//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"testing"
)

func TestTeamMsgOnlyTeamMembers(t *testing.T) {
	instance := &Server{commandStateManager: commandStateManager{teams: make(map[string]*scoreboardTeam)}, players: make(map[[16]byte]*session)}
	team := newScoreboardTeam("red")
	team.display = "Red"
	team.members["Alice"] = struct{}{}
	team.members["Bob"] = struct{}{}
	instance.teams["red"] = team
	var aliceBuf, bobBuf, guestBuf bytes.Buffer
	alice := &session{server: instance, name: "Alice", writer: &aliceBuf}
	bob := &session{server: instance, name: "Bob", writer: &bobBuf}
	guest := &session{server: instance, name: "Guest", writer: &guestBuf}
	for _, player := range []*session{alice, bob, guest} {
		player.joined.Store(true)
	}
	instance.players[[16]byte{1}] = alice
	instance.players[[16]byte{2}] = bob
	instance.players[[16]byte{3}] = guest
	instance.handleTeamMsgCommand(alice, "hello")
	for _, buffer := range []*bytes.Buffer{&aliceBuf, &bobBuf} {
		if !bytes.Contains(buffer.Bytes(), []byte("Red Alice: hello")) {
			t.Fatalf("team message missing: %q", buffer.Bytes())
		}
	}
	if bytes.Contains(guestBuf.Bytes(), []byte("hello")) {
		t.Fatal("team message leaked to non-member")
	}
}
