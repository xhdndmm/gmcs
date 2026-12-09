//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/config"
)

func selectorTestServer(t *testing.T) (*Server, *session, *session, *session) {
	t.Helper()
	instance := &Server{config: config.Default(), players: map[[16]byte]*session{}}
	makePlayer := func(uuidByte byte, name string, x float64) *session {
		player := newTestSession([16]byte{uuidByte}, false)
		player.server = instance
		player.name = name
		player.setPlayerPosition(x, 64, 0, 0, 0)
		player.markJoined()
		instance.players[player.uuid] = player
		return player
	}
	source := makePlayer(1, "Alice", 0)
	near := makePlayer(2, "Bob", 1)
	far := makePlayer(3, "Carol", 10)
	return instance, source, near, far
}

func TestResolveCommandTargetsSelectors(t *testing.T) {
	instance, source, near, far := selectorTestServer(t)

	targets, err := instance.resolveCommandTargets(source, "@a")
	if err != nil || len(targets) != 3 {
		t.Fatalf("@a = %v, %v; want 3 players", targets, err)
	}
	targets, err = instance.resolveCommandTargets(source, "@p")
	if err != nil || len(targets) != 1 || targets[0] != source {
		t.Fatalf("@p = %v, %v; want source", targets, err)
	}
	targets, err = instance.resolveCommandTargets(source, "@p[distance=1..2]")
	if err != nil || len(targets) != 1 || targets[0] != near {
		t.Fatalf("@p[distance=1..2] = %v, %v; want Bob", targets, err)
	}
	targets, err = instance.resolveCommandTargets(source, "@a[sort=furthest,limit=1]")
	if err != nil || len(targets) != 1 || targets[0] != far {
		t.Fatalf("@a[sort=furthest,limit=1] = %v, %v; want Carol", targets, err)
	}
	targets, err = instance.resolveCommandTargets(source, "@s")
	if err != nil || len(targets) != 1 || targets[0] != source {
		t.Fatalf("@s = %v, %v; want source", targets, err)
	}
	if _, err := instance.resolveCommandTargets(source, "@e"); err == nil {
		t.Fatal("@e should return an explicit unsupported error")
	}
}

func TestCommandNBTNestedFilter(t *testing.T) {
	data := commandData{fields: []commandDataField{
		{key: "SelectedItem", value: `{id:"minecraft:stone",count:1,components:{"minecraft:custom_name":"Rock"}}`},
		{key: "Health", value: "20.0f"},
	}}
	filter, err := parseCommandNBTFilter(`{SelectedItem:{id:"minecraft:stone",components:{"minecraft:custom_name":"Rock"}}}`)
	if err != nil {
		t.Fatal(err)
	}
	if !commandNBTMatches(data, filter) {
		t.Fatal("nested NBT subset should match")
	}
	missing, err := parseCommandNBTFilter(`{SelectedItem:{id:"minecraft:dirt"}}`)
	if err != nil {
		t.Fatal(err)
	}
	if commandNBTMatches(data, missing) {
		t.Fatal("wrong nested NBT value should not match")
	}
}
