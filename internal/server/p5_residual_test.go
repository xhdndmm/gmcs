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

func TestP5ShelfCapacityAndPotDecorationsNBT(t *testing.T) {
	shelfID, ok := registry.StaticEntryID("minecraft:block_entity_type", "minecraft:shelf")
	if !ok {
		t.Fatal("shelf block entity type missing")
	}
	if got := containerSlotsForBlockEntityType(shelfID); got != 3 {
		t.Fatalf("shelf slot capacity = %d, want 3", got)
	}
	entity := world.BlockEntity{TypeID: shelfID}
	if err := applyBlockEntityFieldAt(&entity, "Items", `[{Slot:2b,id:"minecraft:stone",count:1}]`, "set", -1); err != nil {
		t.Fatalf("shelf Items slot 2 rejected: %v", err)
	}
	if err := applyBlockEntityFieldAt(&entity, "Items", `[{Slot:3b,id:"minecraft:stone",count:1}]`, "set", -1); err != nil {
		t.Fatalf("shelf out-of-range slot should be ignored without error: %v", err)
	} else if len(entity.Items) > 3 {
		t.Fatalf("shelf Items length = %d, want <= 3", len(entity.Items))
	}
	stoneID, err := registry.ItemID("minecraft:stone")
	if err != nil {
		t.Fatal(err)
	}
	pot := world.BlockEntity{}
	applyBlockEntityNBTFields(&pot, mcnbt.Compound{
		"pot_decorations": []any{"minecraft:stone", "minecraft:air", "", "minecraft:stone"},
	})
	if pot.PotDecorations[0] != stoneID || pot.PotDecorations[1] != 0 || pot.PotDecorations[2] != 0 || pot.PotDecorations[3] != stoneID {
		t.Fatalf("pot_decorations merged = %v, want stone id %d", pot.PotDecorations, stoneID)
	}
}

func TestP5SummonItemFrameAndEndCrystalNBT(t *testing.T) {
	instance, player, buffer := newExecuteTestServer(t)
	instance.handleCommand(player, `/summon minecraft:item_frame 4 70 4 {Facing:"west",Rotation:3b,Item:{id:"minecraft:stone",count:1}}`)
	instance.entityMu.Lock()
	var frame *frameEntity
	for _, candidate := range instance.frames {
		if candidate != nil && !candidate.Glow {
			frame = candidate
		}
	}
	instance.entityMu.Unlock()
	if frame == nil || frame.Direction != 4 || frame.Rotation != 3 || frame.Facing != "west" || frame.ItemID == 0 {
		t.Fatalf("summoned item frame = %+v output=%q", frame, sessionOutputText(t, buffer.Bytes()))
	}
	buffer.Reset()
	instance.handleCommand(player, `/summon minecraft:glow_item_frame 5 70 5 {Facing:2b,Rotation:7b}`)
	instance.entityMu.Lock()
	var glow *frameEntity
	for _, candidate := range instance.frames {
		if candidate != nil && candidate.Glow {
			glow = candidate
		}
	}
	instance.entityMu.Unlock()
	if glow == nil || glow.Direction != 2 || glow.Rotation != 7 || glow.ItemID != 0 {
		t.Fatalf("summoned glow item frame = %+v", glow)
	}
	buffer.Reset()
	instance.handleCommand(player, `/summon minecraft:item_frame 6 70 6 {Facing:9}`)
	if out := sessionOutputText(t, buffer.Bytes()); out == "" {
		t.Fatal("invalid Facing should report an error")
	}
	buffer.Reset()
	instance.handleCommand(player, `/summon minecraft:end_crystal 7 70 7`)
	instance.entityMu.Lock()
	crystals := len(instance.dragonCrystals)
	instance.entityMu.Unlock()
	if crystals != 1 {
		t.Fatalf("summon end_crystal count = %d output=%q", crystals, sessionOutputText(t, buffer.Bytes()))
	}
}

func TestP5MapVanillaNBTExtraFieldsRoundTrip(t *testing.T) {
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
		ID: 7, Scale: 1, Locked: true, Dimension: int(world.DimensionOverworld),
		CenterX: 10, CenterZ: 20, Colors: make([]byte, mapFilePixels*mapFilePixels),
		TrackingPosition: true, UnlimitedTracking: true,
		Banners: []mapBanner{{Pos: [3]int32{1, 64, 2}, Color: 14, Name: "base"}},
		Frames:  []mapFrame{{Pos: [3]int32{3, 65, 4}, Rotation: 2, EntityID: 99}},
	}
	instance.mapMu.Lock()
	instance.maps = map[int32]*mapState{7: state}
	instance.nextMapID = 8
	instance.mapMu.Unlock()
	if err := instance.saveMaps(); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "data", "map_7.dat"))
	if err != nil {
		t.Fatal(err)
	}
	root, err := mcnbt.Decode(raw)
	if err != nil {
		t.Fatal(err)
	}
	data, ok := root["data"].(mcnbt.Compound)
	if !ok {
		t.Fatalf("map NBT missing data compound: %+v", root)
	}
	if data["trackingPosition"] != int8(1) || data["unlimitedTracking"] != int8(1) {
		t.Fatalf("map tracking flags = %+v", data)
	}
	if banners, ok := data["banners"].([]any); !ok || len(banners) != 1 {
		t.Fatalf("map banners NBT = %#v", data["banners"])
	} else if entry, ok := banners[0].(mcnbt.Compound); !ok || entry["Name"] != "base" {
		t.Fatalf("map banner entry = %#v", banners[0])
	}
	if frames, ok := data["frames"].([]any); !ok || len(frames) != 1 {
		t.Fatalf("map frames NBT = %#v", data["frames"])
	} else if entry, ok := frames[0].(mcnbt.Compound); !ok || entry["EntityId"] != int32(99) {
		t.Fatalf("map frame entry = %#v", frames[0])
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
	loaded := instance.maps[7]
	instance.mapMu.Unlock()
	if loaded == nil || !loaded.TrackingPosition || !loaded.UnlimitedTracking ||
		len(loaded.Banners) != 1 || loaded.Banners[0].Color != 14 || loaded.Banners[0].Name != "base" ||
		len(loaded.Frames) != 1 || loaded.Frames[0].Rotation != 2 || loaded.Frames[0].EntityID != 99 {
		t.Fatalf("reloaded map extra fields = %+v", loaded)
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
