//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"os"
	"path/filepath"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/mcnbt"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

func TestP5SummonSimpleEntitiesComplexNBT(t *testing.T) {
	instance, player, buffer := newExecuteTestServer(t)

	instance.handleCommand(player, `/summon minecraft:tnt 4 70 4 {Fuse:40,Motion:[0.1,0.2,0.3],Rotation:[90f,15f]}`)
	if out := sessionOutputText(t, buffer.Bytes()); out == "" {
		t.Fatal("summon tnt should produce output")
	}
	instance.entityMu.Lock()
	var tnt *primedTnt
	for _, candidate := range instance.tnts {
		tnt = candidate
	}
	instance.entityMu.Unlock()
	if tnt == nil || tnt.Fuse != 40 || tnt.VelX != 0.1 || tnt.VelY != 0.2 || tnt.VelZ != 0.3 {
		t.Fatalf("summoned tnt = %+v", tnt)
	}

	buffer.Reset()
	instance.handleCommand(player, `/summon minecraft:item 5 70 5 {Item:{id:"minecraft:diamond_sword",count:1,components:{"minecraft:damage":7,"minecraft:custom_name":"Blade"}},Motion:[0.2,0,0],Age:30,PickupDelay:7}`)
	instance.entityMu.Lock()
	var gotItem *itemEntity
	for _, candidate := range instance.items {
		if name, _ := registry.ItemName(candidate.Stack.ItemID); name == "minecraft:diamond_sword" {
			gotItem = candidate
		}
	}
	instance.entityMu.Unlock()
	if gotItem == nil || gotItem.Stack.Damage != 7 || gotItem.Stack.CustomName != "Blade" ||
		gotItem.VelX != 0.2 || gotItem.AgeTicks != 30 || gotItem.PickupDelayTicks != 7 {
		t.Fatalf("summoned complex item = %+v stack=%+v", gotItem, gotItem.Stack)
	}

	buffer.Reset()
	instance.handleCommand(player, `/summon minecraft:experience_orb 6 70 6 {Value:17,Motion:[0.1,0.2,0.3],Age:12}`)
	instance.entityMu.Lock()
	var orb *xpOrb
	for _, candidate := range instance.xpOrbs {
		orb = candidate
	}
	instance.entityMu.Unlock()
	if orb == nil || orb.Value != 17 || orb.VelX != 0.1 || orb.AgeTicks != 12 {
		t.Fatalf("summoned xp orb = %+v", orb)
	}

	buffer.Reset()
	instance.handleCommand(player, `/summon minecraft:oak_boat 9 70 9 {Motion:[0.1,0.2,0.3],Rotation:[45f,0f]}`)
	instance.entityMu.Lock()
	var vehicle *vehicle
	for _, candidate := range instance.vehicles {
		vehicle = candidate
	}
	instance.entityMu.Unlock()
	if vehicle == nil || vehicle.VelX != 0.1 || vehicle.Yaw != 45 {
		t.Fatalf("summoned vehicle = %+v", vehicle)
	}
}

func TestP5MapVanillaNBTInterop(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Default()
	cfg.WorldDir = dir
	cfg.SpawnMonsters = false
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer instance.closeWorlds()
	state := &mapState{
		ID: 3, Scale: 2, Locked: true, Dimension: int(world.DimensionNether),
		CenterX: 123, CenterZ: -456, Colors: make([]byte, mapFilePixels*mapFilePixels),
	}
	for i := range state.Colors {
		state.Colors[i] = byte(i * 7)
	}
	instance.mapMu.Lock()
	instance.maps = map[int32]*mapState{3: state}
	instance.nextMapID = 4
	instance.mapMu.Unlock()
	if err := instance.saveMaps(); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "data", "map_3.dat")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("vanilla map_3.dat not written: %v", err)
	}
	root, err := mcnbt.Decode(raw)
	if err != nil {
		t.Fatal(err)
	}
	data, ok := root["data"].(mcnbt.Compound)
	if !ok {
		t.Fatalf("map NBT missing data compound: %+v", root)
	}
	if data["dimension"] != "minecraft:the_nether" || data["xCenter"] != int32(123) || data["zCenter"] != int32(-456) {
		t.Fatalf("map NBT fields = %+v", data)
	}
	if err := os.Remove(filepath.Join(dir, mapFileName)); err != nil {
		t.Fatal(err)
	}
	instance.mapMu.Lock()
	instance.maps = nil
	instance.nextMapID = 0
	instance.mapMu.Unlock()
	if err := instance.loadMaps(); err != nil {
		t.Fatal(err)
	}
	instance.mapMu.Lock()
	loaded := instance.maps[3]
	instance.mapMu.Unlock()
	if loaded == nil || loaded.Scale != 2 || !loaded.Locked || loaded.Dimension != int(world.DimensionNether) ||
		loaded.CenterX != 123 || loaded.CenterZ != -456 || loaded.Colors[10] != byte(70) {
		t.Fatalf("reloaded vanilla map = %+v", loaded)
	}
}

func TestP5BlockStateComponentSafeValidation(t *testing.T) {
	payload := protocol.AppendVarInt(nil, 2)
	payload = append(payload, protocol.AppendString(nil, "facing")...)
	payload = append(payload, protocol.AppendString(nil, "east")...)
	payload = append(payload, protocol.AppendString(nil, "half")...)
	payload = append(payload, protocol.AppendString(nil, "top")...)
	stack, err := item.FromName("minecraft:stone", 1)
	if err != nil {
		t.Fatal(err)
	}
	stack = stack.WithRawComponents([]item.RawComponent{{ID: item.ComponentBlockState, Data: payload}})
	props, ok := stack.BlockStateProperties()
	if !ok || props["facing"] != "east" || props["half"] != "top" {
		t.Fatalf("valid block_state component = %+v ok=%v", props, ok)
	}
	fresh, _ := item.FromName("minecraft:stone", 1)
	bad := fresh.WithRawComponents([]item.RawComponent{{ID: item.ComponentBlockState, Data: []byte{2, 0}}})
	if _, present := bad.Component(item.ComponentBlockState); present {
		t.Fatal("malformed block_state component should be rejected")
	}
}
