//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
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

func TestP5SummonRemainingSimpleEntities(t *testing.T) {
	instance, player, buffer := newExecuteTestServer(t)
	w := instance.testWorld()
	// 1×1 painting（kebab）朝向 EAST(5)：锚点 (8,64,8)，支撑墙 (7,64,8)。
	w.SetBlock(7, 64, 8, world.StoneBlock)
	w.SetBlock(8, 64, 8, world.AirBlock)
	instance.handleCommand(player, `/summon minecraft:painting 8 64 8 {Variant:"minecraft:kebab",Facing:5b}`)
	instance.entityMu.Lock()
	paintings := len(instance.paintings)
	instance.entityMu.Unlock()
	if paintings != 1 {
		t.Fatalf("painting summon count = %d output=%q", paintings, sessionOutputText(t, buffer.Bytes()))
	}
	instance.handleCommand(player, `/summon minecraft:painting 8 64 8 {Variant:"minecraft:not_a_variant",Facing:5b}`)
	instance.handleCommand(player, `/summon minecraft:painting 8 64 8 {Variant:"minecraft:kebab",Facing:0b}`)
	instance.handleCommand(player, `/summon minecraft:painting 20 64 20 {Variant:"minecraft:kebab",Facing:5b}`)
	instance.entityMu.Lock()
	paintings = len(instance.paintings)
	instance.entityMu.Unlock()
	if paintings != 1 {
		t.Fatalf("invalid painting summons changed count to %d", paintings)
	}

	buffer.Reset()
	instance.handleCommand(player, `/summon minecraft:firework_rocket 6 70 6 {LifeTime:42,Motion:[0.1,0.2,0.3],Fireworks:{Flight:2,Explosions:[{shape:"star",colors:[16711680],fade_colors:[255],has_trail:1b,has_twinkle:1b}]}}`)
	instance.entityMu.Lock()
	var rocket *arrowEntity
	for _, arrow := range instance.arrows {
		if arrow.Firework {
			rocket = arrow
		}
	}
	instance.entityMu.Unlock()
	if rocket == nil || rocket.FireworkLife != 42 || rocket.VelX != 0.1 || rocket.VelY != 0.2 || rocket.VelZ != 0.3 {
		t.Fatalf("summoned firework rocket = %+v output=%q", rocket, sessionOutputText(t, buffer.Bytes()))
	}
	fireworks, ok := rocket.ItemStack.Fireworks()
	if !ok || fireworks.Flight != 2 || len(fireworks.Explosions) != 1 ||
		fireworks.Explosions[0].Shape != 2 || len(fireworks.Explosions[0].Colors) != 1 ||
		fireworks.Explosions[0].Colors[0] != 16711680 || !fireworks.Explosions[0].Trail || !fireworks.Explosions[0].Twinkle {
		t.Fatalf("firework components = %+v ok=%v", fireworks, ok)
	}

	instance.handleCommand(player, `/summon minecraft:fishing_bobber 5 70 5 {Motion:[0.5,0.1,0]}`)
	instance.entityMu.Lock()
	var bobber *arrowEntity
	for _, arrow := range instance.arrows {
		if arrow.Fishing {
			bobber = arrow
		}
	}
	instance.entityMu.Unlock()
	if bobber == nil || bobber.OwnerID != player.entityID || bobber.VelX != 0.5 || bobber.VelY != 0.1 {
		t.Fatalf("summoned fishing bobber = %+v", bobber)
	}

	instance.handleCommand(player, `/summon minecraft:area_effect_cloud 9 70 9 {Radius:4.5f,Duration:200,WaitTime:10,ReapplicationDelay:5,RadiusPerTick:0.01f}`)
	instance.entityMu.Lock()
	if len(instance.areaEffectClouds) != 1 {
		instance.entityMu.Unlock()
		t.Fatalf("area effect cloud count = %d", len(instance.areaEffectClouds))
	}
	cloud := instance.areaEffectClouds[0]
	instance.entityMu.Unlock()
	if cloud.radius != 4.5 || cloud.remaining != 210 || cloud.waitTicks != 10 || cloud.reapplyTicks != 5 || cloud.radiusPerTick != 0.01 || !cloud.harmless {
		t.Fatalf("summoned area effect cloud = %+v", cloud)
	}
}

func TestP5SummonFireworkLifeAndErrors(t *testing.T) {
	instance, player, buffer := newExecuteTestServer(t)
	instance.handleCommand(player, `/summon minecraft:firework_rocket 6 70 6 {Life:15,Fireworks:{Flight:0}}`)
	instance.entityMu.Lock()
	var rocket *arrowEntity
	for _, arrow := range instance.arrows {
		if arrow.Firework {
			rocket = arrow
		}
	}
	instance.entityMu.Unlock()
	if rocket == nil || rocket.FireworkLife != 15 {
		t.Fatalf("firework Life = %+v output=%q", rocket, sessionOutputText(t, buffer.Bytes()))
	}
	instance.handleCommand(player, `/summon minecraft:firework_rocket 6 70 6 {LifeTime:0}`)
	instance.handleCommand(player, `/summon minecraft:firework_rocket 6 70 6 {Item:{id:"minecraft:stone",count:1}}`)
	instance.handleCommand(player, `/summon minecraft:area_effect_cloud 6 70 6 {Radius:-1}`)
}

func TestP5ItemFrameFullStackDataAndPersistence(t *testing.T) {
	instance, player, buffer := newExecuteTestServer(t)
	instance.handleCommand(player, `/summon minecraft:item_frame 4 70 4 {Facing:"west",Rotation:3b,Item:{id:"minecraft:diamond_sword",count:1,components:{"minecraft:damage":7,"minecraft:custom_name":"Blade"}}}`)
	instance.entityMu.Lock()
	var frame *frameEntity
	for _, candidate := range instance.frames {
		if candidate != nil && !candidate.Glow {
			frame = candidate
		}
	}
	instance.entityMu.Unlock()
	if frame == nil || frame.Item.Damage != 7 || frame.Item.CustomName != "Blade" || frame.Item.ItemID != frame.ItemID {
		t.Fatalf("frame full stack = %+v", frame.Item)
	}
	packets := instance.framePackets(frame)
	if len(packets) != 4 || !bytes.Contains(packets[2], []byte("Blade")) {
		t.Fatalf("frame item metadata packet did not carry custom_name component")
	}
	buffer.Reset()
	instance.handleCommand(player, `/data get entity @e[type=item_frame,limit=1] Item`)
	if out := sessionOutputText(t, buffer.Bytes()); !strings.Contains(out, "diamond_sword") || !strings.Contains(out, "Blade") || !strings.Contains(out, "damage") {
		t.Fatalf("frame /data get Item = %q", out)
	}
	instance.handleCommand(player, `/data modify entity @e[type=item_frame,limit=1] Item set {id:"minecraft:stick",count:1,components:{"minecraft:custom_name":"Rod"}}`)
	instance.entityMu.Lock()
	frame = nil
	for _, candidate := range instance.frames {
		frame = candidate
	}
	instance.entityMu.Unlock()
	if frame == nil || frame.Item.CustomName != "Rod" {
		t.Fatalf("frame modified stack = %+v", frame.Item)
	}

	// 持久化保留完整组件。
	saved := frame.Item
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	first := &Server{
		config: cfg, itemFrameTypeID: 1, glowItemFrameTypeID: 2,
		frames: map[int32]*frameEntity{},
	}
	persistFrame := &frameEntity{ID: 9, Dim: world.DimensionOverworld, X: 1, Y: 2, Z: 3, Direction: 5}
	persistFrame.Item = saved
	persistFrame.ItemID = saved.ItemID
	first.frames[9] = persistFrame
	first.entityIDs.Add(9)
	if err := first.saveEntities(); err != nil {
		t.Fatal(err)
	}
	second := &Server{config: cfg, itemFrameTypeID: 1, glowItemFrameTypeID: 2}
	if err := second.loadEntitiesFor(world.DimensionOverworld); err != nil {
		t.Fatal(err)
	}
	if len(second.frames) != 1 {
		t.Fatalf("restored frames = %d", len(second.frames))
	}
	for _, restored := range second.frames {
		if restored.Item.CustomName != "Rod" || restored.ItemID != restored.Item.ItemID {
			t.Fatalf("restored frame stack = %+v", restored.Item)
		}
	}
}

func TestP5SummonFrameFieldPaths(t *testing.T) {
	instance, player, buffer := newExecuteTestServer(t)
	instance.handleCommand(player, `/summon minecraft:item_frame 4 70 4 {Facing:"south",Item:{id:"minecraft:stone",count:1}}`)
	instance.handleCommand(player, `/data modify entity @e[type=item_frame,limit=1] Pos set [7.5,71.0,8.5]`)
	instance.handleCommand(player, `/data modify entity @e[type=item_frame,limit=1] Tags set ["a"]`)
	instance.entityMu.Lock()
	var frame *frameEntity
	for _, candidate := range instance.frames {
		frame = candidate
	}
	instance.entityMu.Unlock()
	if frame == nil || frame.X != 7.5 || frame.Y != 71 || frame.Z != 8.5 {
		t.Fatalf("frame Pos update = %+v output=%q", frame, sessionOutputText(t, buffer.Bytes()))
	}
	if tags := instance.entityTagsOf(frame.UUID); len(tags) != 1 || tags[0] != "a" {
		t.Fatalf("frame Tags update = %v", tags)
	}
	for _, command := range []string{
		`/data modify entity @e[type=item_frame,limit=1] Motion set [0.1,0.0,0.0]`,
		`/data modify entity @e[type=item_frame,limit=1] Invulnerable set 1b`,
		`/data modify entity @e[type=item_frame,limit=1] Passengers set [{id:"minecraft:zombie"}]`,
	} {
		instance.handleCommand(player, command)
	}
}

func TestP5SignStylesAndBeesDataCommands(t *testing.T) {
	instance, player, buffer := newExecuteTestServer(t)
	w := instance.testWorld()
	const bx, by, bz = 8, 64, 8
	signTypeID, ok := registry.StaticEntryID("minecraft:block_entity_type", "minecraft:sign")
	if !ok {
		t.Fatal("sign block entity type missing")
	}
	w.SetBlock(bx, by, bz, registry.BlockStateIDs["minecraft:oak_sign"])
	if err := w.SetBlockEntity(bx, by, bz, world.BlockEntity{TypeID: signTypeID, FrontText: [4]string{"init", "", "", ""}}); err != nil {
		t.Fatal(err)
	}
	instance.handleCommand(player, `/data merge block 8 64 8 {front_text:{messages:["hello","","",""],color:"red",has_glowing_text:1b}}`)
	entity, err := w.BlockEntityAt(bx, by, bz)
	if err != nil || entity.FrontText[0] != "hello" {
		t.Fatalf("sign merge text = %+v err=%v output=%q", entity, err, sessionOutputText(t, buffer.Bytes()))
	}
	state := signEditTableFor(instance).get(signEditKey{dim: world.DimensionOverworld, pos: [3]int{bx, by, bz}})
	if state.front.color != 14 || !state.front.glowing {
		t.Fatalf("sign merge style = %+v", state.front)
	}
	buffer.Reset()
	instance.handleCommand(player, `/data get block 8 64 8 front_text.color`)
	if out := sessionOutputText(t, buffer.Bytes()); !strings.Contains(out, "red") {
		t.Fatalf("sign get color = %q", out)
	}
	buffer.Reset()
	instance.handleCommand(player, `/data modify block 8 64 8 front_text.color set "blue"`)
	instance.handleCommand(player, `/data modify block 8 64 8 front_text.glowing set 0b`)
	state = signEditTableFor(instance).get(signEditKey{dim: world.DimensionOverworld, pos: [3]int{bx, by, bz}})
	if state.front.color != 11 || state.front.glowing {
		t.Fatalf("sign nested modify = %+v output=%q", state.front, sessionOutputText(t, buffer.Bytes()))
	}
	instance.handleCommand(player, `/data remove block 8 64 8 front_text.color`)
	state = signEditTableFor(instance).get(signEditKey{dim: world.DimensionOverworld, pos: [3]int{bx, by, bz}})
	if state.front.color != signDefaultColor {
		t.Fatalf("sign color remove = %d", state.front.color)
	}
	instance.handleCommand(player, `/data modify block 8 64 8 back_text set {messages:["back"],color:"green",has_glowing_text:1b}`)
	entity, _ = w.BlockEntityAt(bx, by, bz)
	state = signEditTableFor(instance).get(signEditKey{dim: world.DimensionOverworld, pos: [3]int{bx, by, bz}})
	if entity.BackText[0] != "back" || state.back.color != 13 || !state.back.glowing {
		t.Fatalf("sign back_text = %+v style=%+v", entity.BackText, state.back)
	}

	beeTypeID, ok := registry.StaticEntryID("minecraft:block_entity_type", "minecraft:beehive")
	if !ok {
		t.Fatal("beehive block entity type missing")
	}
	w.SetBlock(9, 64, 8, registry.BlockStateIDs["minecraft:bee_nest"])
	if err := w.SetBlockEntity(9, 64, 8, world.BlockEntity{TypeID: beeTypeID, Bees: []world.BeeEntry{{TicksInHive: 1}}}); err != nil {
		t.Fatal(err)
	}
	buffer.Reset()
	instance.handleCommand(player, `/data modify block 9 64 8 bees set [{entity_data:{id:"minecraft:bee"},ticks_in_hive:5,min_ticks_in_hive:600},{entity_data:{id:"minecraft:bee"},ticks_in_hive:7,min_ticks_in_hive:500}]`)
	beeEntity, err := w.BlockEntityAt(9, 64, 8)
	if err != nil || len(beeEntity.Bees) != 2 || beeEntity.Bees[0].TicksInHive != 5 || beeEntity.Bees[1].MinTicksInHive != 500 {
		t.Fatalf("bees set = %+v err=%v output=%q", beeEntity.Bees, err, sessionOutputText(t, buffer.Bytes()))
	}
	buffer.Reset()
	instance.handleCommand(player, `/data get block 9 64 8 bees`)
	if out := sessionOutputText(t, buffer.Bytes()); !strings.Contains(out, "ticks_in_hive:5") {
		t.Fatalf("bees get = %q", out)
	}
	instance.handleCommand(player, `/data modify block 9 64 8 bees[0].ticks_in_hive set 9`)
	instance.handleCommand(player, `/data remove block 9 64 8 bees[1]`)
	beeEntity, _ = w.BlockEntityAt(9, 64, 8)
	if len(beeEntity.Bees) != 1 || beeEntity.Bees[0].TicksInHive != 9 {
		t.Fatalf("bees nested/remove = %+v", beeEntity.Bees)
	}
	instance.handleCommand(player, `/data remove block 9 64 8 bees`)
	beeEntity, _ = w.BlockEntityAt(9, 64, 8)
	if len(beeEntity.Bees) != 0 {
		t.Fatalf("bees remove = %+v", beeEntity.Bees)
	}
}

func TestP5BlockEntityDataMergeBoundaries(t *testing.T) {
	potID, _ := registry.ItemID("minecraft:stone")
	breadID, _ := registry.ItemID("minecraft:bread")
	bookID, _ := registry.ItemID("minecraft:written_book")
	discID, _ := registry.ItemID("minecraft:music_disc_cat")
	entity := world.BlockEntity{}
	applyBlockEntityNBTFields(&entity, mcnbt.Compound{
		"Items":           []any{mcnbt.Compound{"Slot": int8(1), "id": "minecraft:stone", "count": int32(2)}},
		"Book":            mcnbt.Compound{"id": "minecraft:written_book", "count": int32(1)},
		"RecordItem":      mcnbt.Compound{"id": "minecraft:music_disc_cat", "count": int32(1)},
		"pot_decorations": []any{"minecraft:stone", "minecraft:air", "", "minecraft:stone"},
		"front_text":      mcnbt.Compound{"messages": []any{"hello", "", "", ""}},
		"bees":            []any{mcnbt.Compound{"ticks_in_hive": int32(3), "min_ticks_in_hive": int32(600)}},
	})
	if len(entity.Items) < 2 || entity.Items[1].ItemID != potID || entity.Items[1].Count != 2 {
		t.Fatalf("merged Items = %+v", entity.Items)
	}
	if len(entity.Items) == 0 || entity.Items[0].ItemID != discID {
		t.Fatalf("merged RecordItem = %+v", entity.Items)
	}
	if entity.PotDecorations[0] != potID || entity.PotDecorations[3] != potID {
		t.Fatalf("merged pot_decorations = %v", entity.PotDecorations)
	}
	if entity.FrontText[0] != "hello" {
		t.Fatalf("merged front_text = %v", entity.FrontText)
	}
	if len(entity.Bees) != 1 || entity.Bees[0].TicksInHive != 3 || entity.Bees[0].MinTicksInHive != 600 {
		t.Fatalf("merged bees = %+v", entity.Bees)
	}
	_ = breadID
	_ = bookID

	// 类型不匹配时 block_entity_data 不得覆盖已有方块实体。
	instance, _ := joinP1Server(t, "P5BEDBoundary")
	w := instance.testWorld()
	const bx, by, bz = 8, 64, 8
	w.SetBlock(bx, by, bz, registry.BlockStateIDs["minecraft:lectern"])
	lecternID, _ := registry.StaticEntryID("minecraft:block_entity_type", "minecraft:lectern")
	if err := w.SetBlockEntity(bx, by, bz, world.BlockEntity{TypeID: lecternID, LecternPage: 4}); err != nil {
		t.Fatal(err)
	}
	chestID, _ := registry.StaticEntryID("minecraft:block_entity_type", "minecraft:chest")
	root := mcnbt.Compound{"Page": int32(99)}
	named, err := mcnbt.EncodeRaw(root)
	if err != nil {
		t.Fatal(err)
	}
	anonymous := append([]byte{named[0]}, named[3:]...)
	payload := protocol.AppendVarInt(nil, chestID)
	payload = append(payload, anonymous...)
	stack, _ := item.FromName("minecraft:chest", 1)
	stack = stack.WithComponent(item.ComponentBlockEntityData, payload)
	instance.applyPlacedBlockEntityData(w, world.DimensionOverworld, [3]int{bx, by, bz}, stack)
	stored, err := w.BlockEntityAt(bx, by, bz)
	if err != nil || stored.TypeID != lecternID || stored.LecternPage != 4 {
		t.Fatalf("mismatched block_entity_data overwrote entity: %+v err=%v", stored, err)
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

func TestP5AreaEffectCloudEffectsAndPersistence(t *testing.T) {
	instance, player, buffer := newExecuteTestServer(t)
	player.uuid = [16]byte{0xAE, 0xC1}
	player.setPlayerPosition(4, 70, 4, 0, 0)
	player.markJoined()
	instance.players[player.uuid] = player
	px, py, pz, _, _ := player.playerPosition()
	instance.handleCommand(player, fmt.Sprintf(`/summon minecraft:area_effect_cloud %.1f %.1f %.1f {Radius:4,Duration:200,WaitTime:0,ReapplicationDelay:5,effects:[{id:"minecraft:speed",amplifier:1,duration:100}]}`, px, py, pz))
	instance.entityMu.Lock()
	if len(instance.areaEffectClouds) != 1 {
		instance.entityMu.Unlock()
		t.Fatalf("area effect cloud not spawned output=%q", sessionOutputText(t, buffer.Bytes()))
	}
	cloud := instance.areaEffectClouds[0]
	instance.entityMu.Unlock()
	if len(cloud.effects) != 1 || cloud.effects[0].ID != registry.MobEffectSpeed || cloud.effects[0].Amplifier != 1 {
		t.Fatalf("cloud effects = %+v", cloud.effects)
	}
	healthBefore, _, _ := player.healthStatus()
	for i := 0; i < 5; i++ {
		instance.tickDragonBreath([]*session{player})
	}
	if got := player.effectLevel(registry.MobEffectSpeed); got != 2 {
		t.Fatalf("cloud speed level = %d, want 2 (amplifier 1)", got)
	}
	if health, _, _ := player.healthStatus(); health != healthBefore {
		t.Fatalf("summoned AEC should not deal dragon breath damage: %v -> %v", healthBefore, health)
	}

	dir := t.TempDir()
	cfg := config.Default()
	cfg.WorldDir = dir
	cfg.SpawnMonsters = false
	first, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	cloudCopy := *cloud
	cloudCopy.UUID = newEntityUUID()
	cloudCopy.ID = 50
	cloudCopy.dim = world.DimensionOverworld
	first.entityMu.Lock()
	first.areaEffectClouds = []*dragonBreathCloud{&cloudCopy}
	first.entityMu.Unlock()
	if err := first.saveEntities(); err != nil {
		t.Fatal(err)
	}
	secondCfg := cfg
	secondCfg.WorldDir = dir
	second, err := newServer(secondCfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	second.entityMu.Lock()
	var restored *dragonBreathCloud
	if len(second.areaEffectClouds) == 1 {
		restored = second.areaEffectClouds[0]
	}
	second.entityMu.Unlock()
	if restored == nil || restored.radius != cloudCopy.radius || restored.remaining != cloudCopy.remaining ||
		len(restored.effects) != 1 || restored.effects[0].ID != registry.MobEffectSpeed || restored.effects[0].Amplifier != 1 {
		t.Fatalf("restored area effect cloud = %+v", restored)
	}
	_ = first.closeWorlds()
	_ = second.closeWorlds()
}

func TestP5SignStylePersistsToBlockEntityAndChunk(t *testing.T) {
	instance, player, buffer := newExecuteTestServer(t)
	w := instance.testWorld()
	const bx, by, bz = 8, 64, 8
	signTypeID, ok := registry.StaticEntryID("minecraft:block_entity_type", "minecraft:sign")
	if !ok {
		t.Fatal("sign type missing")
	}
	w.SetBlock(bx, by, bz, registry.BlockStateIDs["minecraft:oak_sign"])
	if err := w.SetBlockEntity(bx, by, bz, world.BlockEntity{TypeID: signTypeID, FrontText: [4]string{"hi", "", "", ""}}); err != nil {
		t.Fatal(err)
	}
	instance.handleCommand(player, `/data modify block 8 64 8 front_text.color set red`)
	instance.handleCommand(player, `/data modify block 8 64 8 front_text.glowing set 1b`)
	instance.handleCommand(player, `/data modify block 8 64 8 back_text set {messages:["back"],color:"blue",has_glowing_text:1b}`)
	entity, err := w.BlockEntityAt(bx, by, bz)
	if err != nil || !entity.HasSignStyle || entity.SignFrontColor != 14 || !entity.SignFrontGlowing || entity.SignBackColor != 11 || !entity.SignBackGlowing {
		t.Fatalf("sign style block entity = %+v err=%v output=%q", entity, err, sessionOutputText(t, buffer.Bytes()))
	}
	// 模拟重启：清除运行时表，/data get 应从方块实体样式恢复。
	dropSignEditTable(instance)
	buffer.Reset()
	instance.handleCommand(player, `/data get block 8 64 8 front_text.color`)
	if out := sessionOutputText(t, buffer.Bytes()); !strings.Contains(out, "red") {
		t.Fatalf("sign color after table reset = %q", out)
	}
	// 区块存储往返保留样式字段。
	dir := t.TempDir()
	gameWorld, err := world.Open(dir, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	if !gameWorld.SetBlock(bx, by, bz, registry.BlockStateIDs["minecraft:oak_sign"]) {
		t.Fatal("set sign block")
	}
	if err := gameWorld.SetBlockEntity(bx, by, bz, entity); err != nil {
		t.Fatal(err)
	}
	if err := gameWorld.Flush(); err != nil {
		t.Fatal(err)
	}
	if err := gameWorld.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := world.Open(dir, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	restored, err := reopened.BlockEntityAt(bx, by, bz)
	if err != nil || !restored.HasSignStyle || restored.SignFrontColor != 14 || !restored.SignFrontGlowing || restored.SignBackColor != 11 || !restored.SignBackGlowing {
		t.Fatalf("restored sign block entity = %+v err=%v", restored, err)
	}
}

func TestP5PaintingCommandSelectorAndPassengers(t *testing.T) {
	instance, player, buffer := newExecuteTestServer(t)
	w := instance.testWorld()
	w.SetBlock(7, 64, 8, world.StoneBlock)
	w.SetBlock(8, 64, 8, world.AirBlock)
	instance.handleCommand(player, `/summon minecraft:painting 8 64 8 {Variant:"minecraft:kebab",Facing:5b}`)
	buffer.Reset()
	instance.handleCommand(player, `/data get entity @e[type=painting,limit=1] Variant`)
	if out := sessionOutputText(t, buffer.Bytes()); !strings.Contains(out, "kebab") {
		t.Fatalf("painting variant data = %q", out)
	}
	instance.handleCommand(player, `/data modify entity @e[type=painting,limit=1] Passengers set [{id:"minecraft:zombie"}]`)
	instance.entityMu.Lock()
	var painting *paintingEntity
	for _, p := range instance.paintings {
		painting = p
	}
	attached := 0
	if painting != nil {
		attached = len(instance.entityPassengers[painting.ID])
	}
	instance.entityMu.Unlock()
	if painting == nil || attached != 1 {
		t.Fatalf("painting passengers = %d painting=%+v output=%q", attached, painting, sessionOutputText(t, buffer.Bytes()))
	}
	// 子生物位置随父画 tick 同步。
	instance.tickMobs(nil)
	instance.entityMu.Lock()
	child := instance.entityPassengers[painting.ID][0]
	cx, _, cz := paintingCenter(painting)
	childX, childZ := child.X, child.Z
	instance.entityMu.Unlock()
	if childX != cx || childZ != cz {
		t.Fatalf("passenger pos = (%v,%v), painting center = (%v,%v)", childX, childZ, cx, cz)
	}
	instance.handleCommand(player, `/kill @e[type=painting]`)
	instance.entityMu.Lock()
	remaining := len(instance.paintings)
	instance.entityMu.Unlock()
	if remaining != 0 {
		t.Fatalf("painting kill remaining = %d", remaining)
	}
}

func TestP5MapVanillaNBTMissingOptionalFieldsDefaults(t *testing.T) {
	dir := t.TempDir()
	dataDir := filepath.Join(dir, "data")
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		t.Fatal(err)
	}
	data := mcnbt.Compound{
		"scale": int8(2), "dimension": "minecraft:the_nether", "locked": int8(0),
		"xCenter": int32(15), "zCenter": int32(-16), "colors": make([]byte, mapFilePixels*mapFilePixels),
	}
	raw, err := mcnbt.Encode(mcnbt.Compound{"DataVersion": vanillaDataVersion, "data": data})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dataDir, "map_12.dat"), raw, 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := config.Default()
	cfg.WorldDir = dir
	cfg.SpawnMonsters = false
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer instance.closeWorlds()
	state := instance.maps[12]
	if state == nil {
		t.Fatal("missing map_12.dat import")
	}
	if state.Scale != 2 || state.Dimension != int(world.DimensionNether) || state.CenterX != 15 || state.CenterZ != -16 {
		t.Fatalf("minimal map fields = %+v", state)
	}
	if state.TrackingPosition || state.UnlimitedTracking || len(state.Banners) != 0 || len(state.Frames) != 0 {
		t.Fatalf("missing optional map fields should default zero: %+v", state)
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
