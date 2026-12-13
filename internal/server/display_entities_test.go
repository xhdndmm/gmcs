//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

func decodeDisplayMetadataIndices(t *testing.T, packet []byte) map[byte]int32 {
	t.Helper()
	packetID, offset, err := protocol.DecodeVarInt(packet)
	if err != nil || packetID != protocol.PlayPacketIDEntityMetadata {
		t.Fatalf("packet id = %#x (err=%v)", packetID, err)
	}
	_, n, err := protocol.DecodeVarInt(packet[offset:])
	if err != nil {
		t.Fatal(err)
	}
	offset += n
	indices := make(map[byte]int32)
	for offset < len(packet) && packet[offset] != 0xFF {
		index := packet[offset]
		offset++
		metaType, size, err := protocol.DecodeVarInt(packet[offset:])
		if err != nil {
			t.Fatal(err)
		}
		offset += size
		indices[index] = metaType
		switch metaType {
		case 0:
			offset++
		case 8:
			offset++
		case 12, 30:
			_, size, err = protocol.DecodeVarInt(packet[offset:])
			if err != nil {
				t.Fatal(err)
			}
			offset += size
		case 37:
			// ResolvableProfile.STREAM_CODEC: either(GAME_PROFILE,
			// Partial.STREAM_CODEC) + PlayerSkin.Patch.STREAM_CODEC.
			if offset >= len(packet) {
				t.Fatal("profile discriminator missing")
			}
			fullProfile := packet[offset] != 0
			offset++
			if fullProfile {
				offset += 16
				nameLength, size, err := protocol.DecodeVarInt(packet[offset:])
				if err != nil || nameLength < 0 {
					t.Fatalf("profile name length = %d (err=%v)", nameLength, err)
				}
				offset += size + int(nameLength)
			} else {
				if offset >= len(packet) {
					t.Fatal("profile name presence missing")
				}
				if packet[offset] != 0 {
					offset++
					nameLength, size, err := protocol.DecodeVarInt(packet[offset:])
					if err != nil || nameLength < 0 {
						t.Fatalf("profile name length = %d (err=%v)", nameLength, err)
					}
					offset += size + int(nameLength)
				} else {
					offset++
				}
				if offset >= len(packet) {
					t.Fatal("profile UUID presence missing")
				}
				if packet[offset] != 0 {
					offset += 17
				} else {
					offset++
				}
			}
			properties, size, err := protocol.DecodeVarInt(packet[offset:])
			if err != nil || properties < 0 {
				t.Fatalf("profile properties = %d (err=%v)", properties, err)
			}
			offset += size
			for i := int32(0); i < properties; i++ {
				for field := 0; field < 2; field++ { // name, value
					length, size, err := protocol.DecodeVarInt(packet[offset:])
					if err != nil || length < 0 {
						t.Fatalf("profile property string length = %d (err=%v)", length, err)
					}
					offset += size + int(length)
				}
				if offset >= len(packet) {
					t.Fatal("profile property signature presence missing")
				}
				if packet[offset] != 0 {
					offset++
					signatureLength, size, err := protocol.DecodeVarInt(packet[offset:])
					if err != nil || signatureLength < 0 {
						t.Fatalf("profile signature length = %d (err=%v)", signatureLength, err)
					}
					offset += size + int(signatureLength)
				} else {
					offset++
				}
			}
			// body/cape/elytra/model patch optionals.
			for i := 0; i < 4; i++ {
				if offset >= len(packet) || packet[offset] != 0 {
					t.Fatal("test profile unexpectedly has a skin patch")
				}
				offset++
			}
		case 1:
			_, size, err = protocol.DecodeVarInt(packet[offset:])
			if err != nil {
				t.Fatal(err)
			}
			offset += size
		case 3:
			offset += 4
		case 5:
			offset, err = protocol.SkipNBT(packet, offset)
			if err != nil {
				t.Fatal(err)
			}
		case 6:
			if offset >= len(packet) {
				t.Fatal("optional component flag missing")
			}
			present := packet[offset]
			offset++
			if present != 0 {
				offset, err = protocol.SkipNBT(packet, offset)
				if err != nil {
					t.Fatal(err)
				}
			}
		case 7:
			count, size, err := protocol.DecodeVarInt(packet[offset:])
			if err != nil {
				t.Fatal(err)
			}
			offset += size
			if count == 0 {
				break
			}
			_, size, err = protocol.DecodeVarInt(packet[offset:])
			if err != nil {
				t.Fatal(err)
			}
			offset += size
			for i := 0; i < 2; i++ {
				components, size, err := protocol.DecodeVarInt(packet[offset:])
				if err != nil {
					t.Fatal(err)
				}
				offset += size
				if components != 0 {
					t.Fatalf("test slot uses %d components; extend parser", components)
				}
			}
		case 14:
			_, size, err = protocol.DecodeVarInt(packet[offset:])
			if err != nil {
				t.Fatal(err)
			}
			offset += size
		case 20:
			_, size, err = protocol.DecodeVarInt(packet[offset:])
			if err != nil {
				t.Fatal(err)
			}
			offset += size
		case 38:
			_, size, err = protocol.DecodeVarInt(packet[offset:])
			if err != nil {
				t.Fatal(err)
			}
			offset += size
		case 35:
			offset += 12
		case 36:
			offset += 16
		default:
			t.Fatalf("unexpected metadata type %d at index %d", metaType, index)
		}
		if offset > len(packet) {
			t.Fatal("metadata payload truncated")
		}
	}
	if offset >= len(packet) || packet[offset] != 0xFF {
		t.Fatal("metadata terminator missing")
	}
	return indices
}

func TestDisplayMetadataLayout(t *testing.T) {
	s := &Server{textDisplayTypeID: 1}
	d := newDisplayEntity(7, [16]byte{1}, world.DimensionOverworld, displayText, 1, 2, 3)
	d.TextJSON = `{"text":"Hello"}`
	d.TextLineWidth = 123
	d.TextSeeThrough = 1
	indices := decodeDisplayMetadataIndices(t, s.displayMetadataPacket(d))
	want := map[byte]int32{
		8: 1, 9: 1, 10: 1,
		11: 35, 12: 35, 13: 36, 14: 36,
		15: 0, 16: 1, 17: 3, 18: 3, 19: 3, 20: 3, 21: 3, 22: 1,
		23: 5, 24: 1, 25: 1, 26: 0, 27: 0,
	}
	for index, metaType := range want {
		if got, ok := indices[index]; !ok || got != metaType {
			t.Fatalf("metadata index %d = %d (present=%v), want type %d", index, got, ok, metaType)
		}
	}

	stone, err := item.FromName("minecraft:stone", 1)
	if err != nil {
		t.Fatal(err)
	}
	itemDisplay := newDisplayEntity(8, [16]byte{2}, world.DimensionOverworld, displayItem, 1, 2, 3)
	itemDisplay.Item = stone
	indices = decodeDisplayMetadataIndices(t, s.displayMetadataPacket(itemDisplay))
	if indices[23] != 7 || indices[24] != 0 {
		t.Fatalf("item display content indices = %v", indices)
	}

	blockDisplay := newDisplayEntity(9, [16]byte{3}, world.DimensionOverworld, displayBlock, 1, 2, 3)
	indices = decodeDisplayMetadataIndices(t, s.displayMetadataPacket(blockDisplay))
	if indices[23] != 14 {
		t.Fatalf("block display content type = %d, want 14", indices[23])
	}
}

func TestDisplaySummonDataAndPersistence(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	first, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	x, y, z := first.spawnPositionFor(world.DimensionOverworld)
	text := first.spawnDisplay(world.DimensionOverworld, displayText, x, y, z)
	itemDisplay := first.spawnDisplay(world.DimensionOverworld, displayItem, x+2, y, z)
	blockDisplay := first.spawnDisplay(world.DimensionOverworld, displayBlock, x+4, y, z)
	marker := first.spawnDisplay(world.DimensionOverworld, displayMarker, x+6, y, z)
	if text == nil || itemDisplay == nil || blockDisplay == nil || marker == nil {
		t.Fatal("display entity type IDs unavailable")
	}
	stone, err := item.FromName("minecraft:stone", 3)
	if err != nil {
		t.Fatal(err)
	}
	first.entityMu.Lock()
	text.TextJSON = `{"text":"Persistent"}`
	text.TextLineWidth = 321
	text.Translation = [3]float32{1, 2, 3}
	text.Scale = [3]float32{0, 0, 0}
	text.LeftRotation = [4]float32{0, 0, 0, 1}
	text.TextBackground = 0
	text.TextOpacity = 0
	itemDisplay.Item = stone
	itemDisplay.ItemDisplay = 2
	stairs := registry.PlacementStairsShape["minecraft:oak_stairs"]
	if len(stairs) == 0 || len(stairs[0]) == 0 || len(stairs[0][0]) == 0 {
		first.entityMu.Unlock()
		t.Fatal("oak stairs state unavailable")
	}
	blockState := stairs[0][0][0]
	blockDisplay.BlockState = blockState
	first.entityMu.Unlock()
	if err := first.saveEntities(); err != nil {
		t.Fatal(err)
	}
	if err := first.worldFor(world.DimensionOverworld).Close(); err != nil {
		t.Fatal(err)
	}

	second, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer second.worldFor(world.DimensionOverworld).Close()
	second.entityMu.Lock()
	defer second.entityMu.Unlock()
	if len(second.displays) != 4 {
		t.Fatalf("restored displays = %d, want 4", len(second.displays))
	}
	for _, d := range second.displays {
		switch d.Kind {
		case displayText:
			if d.TextJSON != `{"text":"Persistent"}` || d.TextLineWidth != 321 ||
				d.Translation != [3]float32{1, 2, 3} ||
				d.Scale != [3]float32{0, 0, 0} || d.TextBackground != 0 || d.TextOpacity != 0 {
				t.Fatalf("text display restore = %+v", d)
			}
		case displayItem:
			if d.Item.ItemID != stone.ItemID || d.Item.Count != 3 || d.ItemDisplay != 2 {
				t.Fatalf("item display restore = %+v", d)
			}
		case displayBlock:
			if d.BlockState != blockState {
				t.Fatalf("block display state = %d, want %d", d.BlockState, blockState)
			}
		case displayMarker:
			// marker 没有 Display 元数据；只需验证类型和坐标持久化。
		}
	}
}

func TestLegacyDisplayPersistencePreservesDefaultsAndExplicitZeros(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	content := []byte(`{
		"displays": [
			{
				"type": "minecraft:text_display",
				"uuid": "00000000000000000000000000000001",
				"x": 1, "y": 64, "z": 2
			},
			{
				"type": "minecraft:text_display",
				"uuid": "00000000000000000000000000000002",
				"x": 3, "y": 64, "z": 4,
				"scale": [0, 0, 0],
				"brightness": 0,
				"view_range": 0.5,
				"shadow_strength": 0,
				"background": 0,
				"text_opacity": 0,
				"see_through": 1
			}
		]
	}`)
	if err := os.WriteFile(filepath.Join(cfg.WorldDir, entityFileName), content, 0o644); err != nil {
		t.Fatal(err)
	}
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer instance.testWorld().Close()

	instance.entityMu.Lock()
	defer instance.entityMu.Unlock()
	if len(instance.displays) != 2 {
		t.Fatalf("restored displays = %d, want 2", len(instance.displays))
	}
	for _, d := range instance.displays {
		switch d.X {
		case 1:
			if d.Scale != [3]float32{1, 1, 1} ||
				d.Brightness != -1 ||
				d.ViewRange != 1 ||
				d.ShadowStrength != 1 ||
				d.GlowColorOverride != -1 ||
				d.TextLineWidth != 200 ||
				d.TextBackground != 0x40000000 ||
				d.TextOpacity != 0xFF ||
				d.TextSeeThrough != 0 {
				t.Fatalf("legacy defaults were overwritten: %+v", d)
			}
		case 3:
			if d.Scale != [3]float32{} ||
				d.Brightness != 0 ||
				d.ViewRange != 0.5 ||
				d.ShadowStrength != 0 ||
				d.TextBackground != 0 ||
				d.TextOpacity != 0 ||
				d.TextSeeThrough != 1 {
				t.Fatalf("explicit legacy zero values were not restored: %+v", d)
			}
		default:
			t.Fatalf("unexpected display position x=%v", d.X)
		}
	}
}

func TestMarkerHasNoDisplayMetadata(t *testing.T) {
	s := &Server{markerTypeID: 1}
	marker := newDisplayEntity(1, [16]byte{1}, world.DimensionOverworld, displayMarker, 1, 2, 3)
	if packet := s.displayMetadataPacket(marker); packet != nil {
		t.Fatalf("marker metadata packet = %x, want nil", packet)
	}
	if packets := s.displayPackets(marker); len(packets) != 1 {
		t.Fatalf("marker packets = %d, want add-entity only", len(packets))
	}
}

func TestInteractionMetadataLayout(t *testing.T) {
	s := &Server{interactionTypeID: 1}
	d := newDisplayEntity(7, [16]byte{7}, world.DimensionOverworld, displayInteraction, 1, 2, 3)
	d.Width = 2.25
	d.Height = 3.5
	d.InteractionResponse = true
	indices := decodeDisplayMetadataIndices(t, s.displayMetadataPacket(d))
	want := map[byte]int32{
		8:  3,
		9:  3,
		10: 8,
	}
	if len(indices) != len(want) {
		t.Fatalf("interaction metadata indices = %v, want %v", indices, want)
	}
	for index, metaType := range want {
		if got, ok := indices[index]; !ok || got != metaType {
			t.Fatalf("interaction metadata index %d = %d (present=%v), want type %d",
				index, got, ok, metaType)
		}
	}
	if packets := s.displayPackets(d); len(packets) != 2 {
		t.Fatalf("interaction packets = %d, want add-entity + metadata", len(packets))
	}
}

func TestInteractionActionsAndPersistence(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	first, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	x, y, z := first.spawnPositionFor(world.DimensionOverworld)
	interaction := first.spawnDisplay(world.DimensionOverworld, displayInteraction, x, y, z)
	if interaction == nil {
		t.Fatal("interaction entity type unavailable")
	}
	playerUUID := [16]byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16}
	first.entityMu.Lock()
	interaction.Width = 0.75
	interaction.Height = 2.5
	interaction.InteractionResponse = true
	interaction.Attack = &interactionAction{PlayerUUID: playerUUID, Timestamp: 123}
	interaction.Interaction = &interactionAction{PlayerUUID: playerUUID, Timestamp: 456}
	first.entityMu.Unlock()
	if err := first.saveEntities(); err != nil {
		t.Fatal(err)
	}
	if err := first.worldFor(world.DimensionOverworld).Close(); err != nil {
		t.Fatal(err)
	}

	second, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer second.worldFor(world.DimensionOverworld).Close()
	second.entityMu.Lock()
	if len(second.displays) != 1 {
		second.entityMu.Unlock()
		t.Fatalf("restored displays = %d, want 1", len(second.displays))
	}
	var restored *displayEntity
	for _, d := range second.displays {
		restored = d
	}
	second.entityMu.Unlock()
	if restored == nil || restored.Kind != displayInteraction ||
		restored.Width != 0.75 || restored.Height != 2.5 || !restored.InteractionResponse ||
		restored.Attack == nil || restored.Attack.PlayerUUID != playerUUID || restored.Attack.Timestamp != 123 ||
		restored.Interaction == nil || restored.Interaction.Timestamp != 456 {
		t.Fatalf("restored interaction = %+v", restored)
	}
}

func TestInteractionAttackAndUseRecordings(t *testing.T) {
	instance, player, _ := newExecuteTestServer(t)
	x, y, z := instance.spawnPositionFor(world.DimensionOverworld)
	player.setPlayerPosition(x, y, z, 0, 0)
	interaction := instance.spawnDisplay(world.DimensionOverworld, displayInteraction, x, y, z)
	if interaction == nil {
		t.Fatal("interaction entity type unavailable")
	}
	instance.worldAge.Store(321)
	instance.handleAttack(player, interaction.ID)
	instance.entityMu.Lock()
	attack := interaction.Attack
	instance.entityMu.Unlock()
	if attack == nil || attack.PlayerUUID != player.uuid || attack.Timestamp != 321 {
		t.Fatalf("attack action = %+v, want player %x at tick 321", attack, player.uuid)
	}
	instance.worldAge.Store(654)
	instance.handleInteract(player, protocol.InteractDetails{
		TargetID: interaction.ID,
		Action:   protocol.InteractActionInteract,
		Hand:     0,
	})
	instance.entityMu.Lock()
	use := interaction.Interaction
	instance.entityMu.Unlock()
	if use == nil || use.PlayerUUID != player.uuid || use.Timestamp != 654 {
		t.Fatalf("interaction action = %+v, want player %x at tick 654", use, player.uuid)
	}
}

func TestInteractionDataCommandPaths(t *testing.T) {
	instance, player, buffer := newExecuteTestServer(t)
	x, y, z := instance.spawnPositionFor(world.DimensionOverworld)
	player.setPlayerPosition(x, y, z, 0, 0)
	interaction := instance.spawnDisplay(world.DimensionOverworld, displayInteraction, x, y, z)
	if interaction == nil {
		t.Fatal("interaction entity type unavailable")
	}
	instance.handleCommand(player,
		`/data merge entity @e[type=interaction,distance=..+4,limit=1] `+
			`{width:2f,height:3f,response:1b,attack:{player:[I;1,2,3,4],timestamp:55L}}`)
	instance.entityMu.Lock()
	if interaction.Width != 2 || interaction.Height != 3 || !interaction.InteractionResponse ||
		interaction.Attack == nil || interaction.Attack.PlayerUUID != [16]byte{0, 0, 0, 1, 0, 0, 0, 2, 0, 0, 0, 3, 0, 0, 0, 4} ||
		interaction.Attack.Timestamp != 55 {
		instance.entityMu.Unlock()
		t.Fatalf("interaction after data merge = %+v", interaction)
	}
	instance.entityMu.Unlock()
	buffer.Reset()
	instance.handleCommand(player, `/data get entity @e[type=interaction,limit=1] attack.timestamp`)
	if output := sessionOutputText(t, buffer.Bytes()); !strings.Contains(output, "attack.timestamp = 55L") {
		t.Fatalf("nested interaction data = %q", output)
	}
	instance.handleCommand(player, `/data modify entity @e[type=interaction,limit=1] attack.timestamp set 77L`)
	instance.entityMu.Lock()
	if interaction.Attack == nil || interaction.Attack.Timestamp != 77 {
		instance.entityMu.Unlock()
		t.Fatalf("nested interaction timestamp = %+v", interaction.Attack)
	}
	instance.entityMu.Unlock()
	instance.handleCommand(player, `/data remove entity @e[type=interaction,limit=1] response`)
	instance.handleCommand(player, `/data remove entity @e[type=interaction,limit=1] attack`)
	instance.entityMu.Lock()
	if interaction.InteractionResponse || interaction.Attack != nil {
		instance.entityMu.Unlock()
		t.Fatalf("interaction remove result = %+v", interaction)
	}
	instance.entityMu.Unlock()
	instance.handleCommand(player, `/kill @e[type=interaction,limit=1]`)
	instance.entityMu.Lock()
	remaining := len(instance.displays)
	instance.entityMu.Unlock()
	if remaining != 0 {
		t.Fatalf("interaction after kill = %d, want 0", remaining)
	}
}

func TestDisplayEntitySummonDataGetAndKill(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.Ops = append(cfg.Ops, "DisplayCommands")
	instance, conn := joinServer(t, cfg, "DisplayCommands")
	defer conn.Close()
	player := findSession(t, instance, "DisplayCommands")
	if instance.textDisplayTypeID == 0 {
		t.Fatal("text_display entity type unavailable")
	}
	x, y, z, _, _ := player.playerPosition()
	number := func(value float64) string { return strconv.FormatFloat(value, 'f', 3, 64) }
	instance.handleCommand(player,
		"/summon text_display "+number(x+1)+" "+number(y)+" "+number(z))
	instance.handleCommand(player,
		"/summon item_display "+number(x+2)+" "+number(y)+" "+number(z))
	instance.handleCommand(player,
		"/summon block_display "+number(x+3)+" "+number(y)+" "+number(z))
	instance.handleCommand(player,
		`/data merge entity @e[type=text_display,distance=..+8,limit=1] {text:'{"text":"Hello"}',line_width:123b,see_through:1b}`)
	instance.handleCommand(player,
		`/data merge entity @e[type=item_display,distance=..+8,limit=1] {item:{id:"minecraft:diamond",count:2b},item_display:2b}`)
	instance.handleCommand(player,
		`/data merge entity @e[type=block_display,distance=..+8,limit=1] {block_state:"minecraft:oak_stairs",block_state_properties:{facing:"east"}}`)
	instance.handleCommand(player, `/data get entity @e[type=text_display,distance=..+8,limit=1] text`)

	instance.entityMu.Lock()
	if len(instance.displays) != 3 {
		instance.entityMu.Unlock()
		t.Fatalf("displays = %d, want 3", len(instance.displays))
	}
	var textDisplay, itemDisplay, blockDisplay *displayEntity
	for _, candidate := range instance.displays {
		switch candidate.Kind {
		case displayText:
			textDisplay = candidate
		case displayItem:
			itemDisplay = candidate
		case displayBlock:
			blockDisplay = candidate
		}
	}
	if textDisplay == nil || textDisplay.TextJSON != `{"text":"Hello"}` ||
		textDisplay.TextLineWidth != 123 || textDisplay.TextSeeThrough != 1 {
		instance.entityMu.Unlock()
		t.Fatalf("text display data = %+v", textDisplay)
	}
	if itemDisplay == nil || itemDisplay.Item.Count != 2 || itemDisplay.ItemDisplay != 2 {
		instance.entityMu.Unlock()
		t.Fatalf("item display data = %+v", itemDisplay)
	}
	if blockDisplay == nil {
		instance.entityMu.Unlock()
		t.Fatal("block display missing")
	}
	wantBlockState, ok := registry.StateWithProps("minecraft:oak_stairs", map[string]string{"facing": "east"})
	if !ok || blockDisplay.BlockState != wantBlockState {
		instance.entityMu.Unlock()
		t.Fatalf("block display data = %+v", blockDisplay)
	}
	instance.entityMu.Unlock()

	instance.handleCommand(player, `/kill @e[type=text_display,distance=..+8]`)
	instance.handleCommand(player, `/kill @e[type=item_display,distance=..+8]`)
	instance.handleCommand(player, `/kill @e[type=block_display,distance=..+8]`)
	instance.entityMu.Lock()
	remaining := len(instance.displays)
	instance.entityMu.Unlock()
	if remaining != 0 {
		t.Fatalf("displays after kill = %d, want 0", remaining)
	}
}

func TestDisplayEntityTrackingLifecycle(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.ViewDistance = 2
	instance, conn := joinServer(t, cfg, "DisplayTracking")
	defer conn.Close()
	player := findSession(t, instance, "DisplayTracking")
	processBarrier(t, conn)

	x, y, z, _, _ := player.playerPosition()
	display := instance.spawnDisplay(world.DimensionOverworld, displayBlock, x+100, y, z)
	if display == nil {
		t.Fatal("spawnDisplay returned nil")
	}
	if _, ok := trackedEntityIDs(t, instance, player)[display.ID]; ok {
		t.Fatal("far display was tracked at spawn")
	}

	player.setPlayerPosition(x+97, y, z, 0, 0)
	runTicks(instance, 1)
	if got := parseAddEntityID(t, expectPlayPacket(t, conn, protocol.PlayPacketIDAddEntity)); got != display.ID {
		t.Fatalf("AddEntity id = %d, want display %d", got, display.ID)
	}
	expectPlayPacket(t, conn, protocol.PlayPacketIDEntityMetadata)

	player.setPlayerPosition(x+200, y, z, 0, 0)
	runTicks(instance, 1)
	removed := parseRemovedEntityIDs(t, expectPlayPacket(t, conn, protocol.PlayPacketIDRemoveEntities))
	if _, ok := removed[display.ID]; !ok {
		t.Fatalf("RemoveEntities does not contain display %d", display.ID)
	}
}

func TestIdleReleaseClearsAndReloadsDisplays(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer instance.worldFor(world.DimensionOverworld).Close()
	x, y, z := instance.spawnPositionFor(world.DimensionOverworld)
	display := instance.spawnDisplay(world.DimensionOverworld, displayText, x, y, z)
	if display == nil {
		t.Fatal("spawnDisplay returned nil")
	}
	if err := instance.releaseIdleEntities(); err != nil {
		t.Fatal(err)
	}
	instance.entityMu.Lock()
	if len(instance.displays) != 0 {
		instance.entityMu.Unlock()
		t.Fatal("idle release retained displays")
	}
	instance.entityMu.Unlock()
	instance.ensureEntitiesLoaded(world.DimensionOverworld)
	instance.entityMu.Lock()
	restored := len(instance.displays)
	instance.entityMu.Unlock()
	if restored != 1 {
		t.Fatalf("restored displays after idle release = %d, want 1", restored)
	}
}

func TestParseCommandInt32Bounds(t *testing.T) {
	for _, text := range []string{"2147483648", "-2147483649", "1.5", ""} {
		if _, err := parseCommandInt32(text); err == nil {
			t.Fatalf("parseCommandInt32(%q) 应拒绝溢出/非整数", text)
		}
	}
	for text, want := range map[string]int32{
		"2147483647":  2147483647,
		"-2147483648": -2147483648,
		"12s":         12,
		"7b":          7,
	} {
		got, err := parseCommandInt32(text)
		if err != nil || got != want {
			t.Fatalf("parseCommandInt32(%q) = %d, %v; want %d", text, got, err, want)
		}
	}
}

func TestParseCommandUint8Bounds(t *testing.T) {
	for text, want := range map[string]uint8{"0": 0, "5b": 5, "255s": 255} {
		got, err := parseCommandUint8(text)
		if err != nil || got != want {
			t.Fatalf("parseCommandUint8(%q) = %d, %v; want %d", text, got, err, want)
		}
	}
	for _, text := range []string{"-1", "256", "300b", "1.5"} {
		if _, err := parseCommandUint8(text); err == nil {
			t.Fatalf("parseCommandUint8(%q) 应拒绝超出 uint8/非整数", text)
		}
	}
}
