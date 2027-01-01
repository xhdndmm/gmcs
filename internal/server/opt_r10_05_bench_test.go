//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"io"
	"strconv"
	"testing"
	"time"

	"gmcs/internal/config"
	"gmcs/internal/world"
)

func BenchmarkOptR1005_Version(b *testing.B) {
	cfg := config.Default()
	instance := &Server{config: cfg, players: make(map[[16]byte]*session)}
	player := &session{server: instance, writer: io.Discard, name: "Bench"}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		instance.handleVersionCommand(player)
	}
}

func BenchmarkOptR1005_TickQuery(b *testing.B) {
	instance := &Server{tickInterval: 50 * time.Millisecond, players: make(map[[16]byte]*session)}
	player := &session{server: instance, writer: io.Discard, name: "Bench"}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		instance.handleTickCommand(player, "query")
	}
}

func BenchmarkOptR1005_TickStep(b *testing.B) {
	instance := &Server{tickInterval: 50 * time.Millisecond, players: make(map[[16]byte]*session)}
	player := &session{server: instance, writer: io.Discard, name: "Bench"}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		instance.handleTickCommand(player, "step 10")
	}
}

func BenchmarkOptR1005_Transfer(b *testing.B) {
	instance := &Server{players: make(map[[16]byte]*session)}
	player := &session{server: instance, writer: io.Discard, name: "Bench"}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		instance.handleTransferCommand(player, "play.example.com 25565")
	}
}

func BenchmarkOptR1005_TeamMsg(b *testing.B) {
	instance := &Server{
		commandStateManager: commandStateManager{teams: make(map[string]*scoreboardTeam)},
		players:             make(map[[16]byte]*session),
	}
	team := newScoreboardTeam("red")
	team.display = "Red"
	instance.teams["red"] = team
	var sender *session
	for i := 0; i < 16; i++ {
		name := "Player" + strconv.Itoa(i)
		p := &session{server: instance, name: name, writer: io.Discard}
		p.joined.Store(true)
		var id [16]byte
		id[0] = byte(i + 1)
		instance.players[id] = p
		if i < 8 {
			team.members[name] = struct{}{}
		}
		if i == 0 {
			sender = p
		}
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		instance.handleTeamMsgCommand(sender, "push mid now")
	}
}

func BenchmarkOptR1005_StopSound(b *testing.B) {
	instance := &Server{players: make(map[[16]byte]*session)}
	player := &session{server: instance, name: "Bench", writer: io.Discard}
	player.joined.Store(true)
	instance.players[[16]byte{1}] = player
	src := commandSource{dim: world.DimensionOverworld}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		instance.handleStopSoundCommand(player, src, "@s master minecraft:entity.experience_orb.pickup")
	}
}

func BenchmarkOptR1005_SpawnpointCoords(b *testing.B) {
	instance := &Server{players: make(map[[16]byte]*session)}
	var buf bytes.Buffer
	player := &session{server: instance, name: "Bench", writer: &buf}
	player.joined.Store(true)
	instance.players[[16]byte{1}] = player
	src := commandSource{dim: world.DimensionOverworld}
	args := []string{"10", "64", "-20"}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		buf.Reset()
		instance.executeSpawnpointCommand(player, player, src, args)
	}
}

func BenchmarkOptR1005_LowerASCII(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = r1005LowerASCII("minecraft:sharpness")
	}
}

func BenchmarkOptR1005_EqualFoldASCII(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = r1005EqualFoldASCII("Grant", "grant")
	}
}
