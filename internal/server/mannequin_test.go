//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"strings"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/protocol"
	"gmcs/internal/world"
)

func TestMannequinMetadataDefaultsAndMutations(t *testing.T) {
	instance, player, buffer := newExecuteTestServer(t)
	x, y, z := instance.spawnPositionFor(world.DimensionOverworld)
	player.setPlayerPosition(x, y, z, 0, 0)
	mannequin := instance.addMob(world.DimensionOverworld, mobMannequin, x, y, z)
	if mannequin == nil {
		t.Fatal("mannequin entity type unavailable")
	}
	instance.entityMu.Lock()
	packets := mobMetadataPackets(mannequin)
	instance.entityMu.Unlock()
	indices := make(map[byte]int32)
	for _, packet := range packets {
		for index, metaType := range decodeDisplayMetadataIndices(t, packet) {
			indices[index] = metaType
		}
	}
	want := map[byte]int32{6: 20, 15: 38, 16: 0, 17: 37, 18: 8, 19: 6}
	for index, metaType := range want {
		if got, ok := indices[index]; !ok || got != metaType {
			t.Fatalf("mannequin metadata index %d = %d (present=%v), want type %d",
				index, got, ok, metaType)
		}
	}
	instance.entityMu.Lock()
	if mannequin.MannequinLayers != 0x7F || mannequin.MannequinMainHand != 1 ||
		mannequin.MannequinDescription != "entity.minecraft.mannequin.label" {
		instance.entityMu.Unlock()
		t.Fatalf("mannequin defaults = %+v", mannequin)
	}
	instance.entityMu.Unlock()

	instance.handleCommand(player,
		`/data merge entity @e[type=mannequin,limit=1] `+
			`{hidden_layers:[],main_hand:left,pose:5b,immovable:1b,`+
			`description:"entity.minecraft.mannequin.label",hide_description:true,CustomName:"Test, Dummy",`+
			`profile:{name:"SkinOne",id:[I;1,2,3,4],properties:[{name:"textures",value:"texture-data",signature:"signed-texture"}]}}`)
	instance.entityMu.Lock()
	properties := mannequin.mannequinProfileProperties()
	if mannequin.MannequinLayers != 0x7F || mannequin.MannequinMainHand != 0 ||
		mannequin.MannequinPose != 5 || !mannequin.MannequinImmovable ||
		!mannequin.MannequinHideDesc || mannequin.CustomName != "Test, Dummy" ||
		mannequin.MannequinProfileName != "SkinOne" ||
		mannequin.MannequinProfileUUID != [16]byte{0, 0, 0, 1, 0, 0, 0, 2, 0, 0, 0, 3, 0, 0, 0, 4} ||
		len(properties) != 1 ||
		properties[0] != (profileProperty{
			Name: "textures", Value: "texture-data", Signature: "signed-texture",
		}) {
		instance.entityMu.Unlock()
		t.Fatalf("mannequin after merge = hidden=%d hand=%d pose=%d immovable=%v hide=%v",
			mannequin.MannequinLayers, mannequin.MannequinMainHand,
			mannequin.MannequinPose, mannequin.MannequinImmovable, mannequin.MannequinHideDesc)
	}
	instance.entityMu.Unlock()
	buffer.Reset()
	instance.handleCommand(player, `/data get entity @e[type=mannequin,limit=1] hidden_layers`)
	if output := sessionOutputText(t, buffer.Bytes()); !strings.Contains(output, "hidden_layers = []") {
		t.Fatalf("mannequin data output = %q", output)
	}
	buffer.Reset()
	instance.handleCommand(player, `/data get entity @e[type=mannequin,limit=1] profile`)
	if output := sessionOutputText(t, buffer.Bytes()); !strings.Contains(output, `name:"SkinOne"`) ||
		!strings.Contains(output, `properties:[{name:"textures",value:"texture-data",signature:"signed-texture"}]`) {
		t.Fatalf("mannequin profile output = %q", output)
	}
	buffer.Reset()
	instance.handleCommand(player, `/data get entity @e[type=mannequin,limit=1] profile.properties[0].value`)
	if output := sessionOutputText(t, buffer.Bytes()); !strings.Contains(output, `profile.properties[0].value = "texture-data"`) {
		t.Fatalf("nested mannequin profile output = %q", output)
	}
}

func TestMannequinProfilePayload(t *testing.T) {
	uuid := [16]byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16}
	properties := profileProperties{{Name: "textures", Value: "value", Signature: "sig"}}
	payload := mannequinProfilePayload(&mob{
		MannequinProfileName:       "Alex",
		MannequinProfileUUID:       uuid,
		MannequinProfileProperties: &properties,
	})
	// name 与 id 同时存在时 ResolvableProfile 使用 Either.left(GameProfile)：
	// bool(true) + UUID + name + properties，随后是空 PlayerSkin.Patch 的
	// 四个 optional false。
	want := protocol.AppendBool(nil, true)
	want = append(want, uuid[:]...)
	want = protocol.AppendString(want, "Alex")
	want = protocol.AppendVarInt(want, 1)
	want = protocol.AppendString(want, "textures")
	want = protocol.AppendString(want, "value")
	want = protocol.AppendBool(want, true)
	want = protocol.AppendString(want, "sig")
	want = append(want, 0, 0, 0, 0)
	if !bytes.Equal(payload, want) {
		t.Fatalf("profile payload = %x, want %x", payload, want)
	}
}

func TestMannequinProfilePropertiesValidation(t *testing.T) {
	if _, _, properties, err := parseMannequinProfileWithProperties(
		`{properties:[{name:"textures",value:"value"}]}`,
	); err != nil || len(properties) != 1 {
		t.Fatalf("parse single property = %+v, %v", properties, err)
	}
	if _, _, properties, err := parseMannequinProfileWithProperties(
		`{properties:{textures:["value"]}}`,
	); err != nil || len(properties) != 1 || properties[0] != (profileProperty{
		Name: "textures", Value: "value",
	}) {
		t.Fatalf("parse property map = %+v, %v", properties, err)
	}

	var raw strings.Builder
	raw.WriteString(`{properties:[`)
	for i := 0; i < 17; i++ {
		if i > 0 {
			raw.WriteByte(',')
		}
		raw.WriteString(`{name:"textures",value:"value"}`)
	}
	raw.WriteString(`]}`)
	if _, _, _, err := parseMannequinProfileWithProperties(raw.String()); err == nil {
		t.Fatal("accepted more than 16 profile properties")
	}
	if _, _, _, err := parseMannequinProfileWithProperties(
		`{properties:[{name:"textures"}]}`,
	); err == nil {
		t.Fatal("accepted profile property without value")
	}
}

func TestMannequinPersistence(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	first, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	x, y, z := first.spawnPositionFor(world.DimensionOverworld)
	mannequin := first.addMob(world.DimensionOverworld, mobMannequin, x, y, z)
	if mannequin == nil {
		t.Fatal("mannequin entity type unavailable")
	}
	first.entityMu.Lock()
	mannequin.MannequinLayers = 3
	mannequin.MannequinMainHand = 0
	mannequin.MannequinPose = 5
	mannequin.MannequinImmovable = true
	mannequin.MannequinDescription = "entity.minecraft.mannequin.label"
	mannequin.MannequinHideDesc = true
	mannequin.MannequinProfileName = "Skin"
	mannequin.MannequinProfileUUID = [16]byte{1, 2, 3}
	mannequin.setMannequinProfileProperties([]profileProperty{{Name: "textures", Value: "value"}})
	first.entityMu.Unlock()
	if err := first.saveEntities(); err != nil {
		t.Fatal(err)
	}
	if err := first.testWorld().Close(); err != nil {
		t.Fatal(err)
	}

	second, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer second.testWorld().Close()
	second.entityMu.Lock()
	defer second.entityMu.Unlock()
	var restored *mob
	for _, candidate := range second.mobs {
		if candidate.Kind == mobMannequin {
			restored = candidate
			break
		}
	}
	if restored == nil || restored.MannequinLayers != 3 ||
		restored.MannequinMainHand != 0 || restored.MannequinPose != 5 ||
		!restored.MannequinImmovable || !restored.MannequinHideDesc ||
		restored.MannequinProfileName != "Skin" ||
		restored.MannequinProfileUUID != [16]byte{1, 2, 3} ||
		len(restored.mannequinProfileProperties()) != 1 ||
		restored.mannequinProfileProperties()[0] != (profileProperty{Name: "textures", Value: "value"}) {
		t.Fatalf("restored mannequin = %+v", restored)
	}
}

func TestNoAICommandAndPersistence(t *testing.T) {
	instance, player, _ := newExecuteTestServer(t)
	x, y, z := instance.spawnPositionFor(world.DimensionOverworld)
	player.setPlayerPosition(x, y, z, 0, 0)
	zombie := instance.addMob(world.DimensionOverworld, mobZombie, x+1, y, z)
	if zombie == nil {
		t.Fatal("zombie entity type unavailable")
	}
	instance.handleCommand(player, `/data merge entity @e[type=zombie,limit=1] {NoAI:1b,Glowing:1b}`)
	instance.entityMu.Lock()
	got := zombie.NoAI
	glowing := zombie.Glowing
	instance.entityMu.Unlock()
	if !got {
		t.Fatal("NoAI was not applied")
	}
	if !glowing {
		t.Fatal("Glowing was not applied")
	}
}

func TestF24MannequinAttackDamagesAndKillCommandRemoves(t *testing.T) {
	instance, player, _ := newExecuteTestServer(t)
	x, y, z := instance.spawnPositionFor(world.DimensionOverworld)
	player.setPlayerPosition(x, y, z, 0, 0)
	mannequin := instance.addMob(world.DimensionOverworld, mobMannequin, x, y, z)
	if mannequin == nil {
		t.Fatal("mannequin entity type unavailable")
	}
	instance.handleAttack(player, mannequin.ID)
	instance.entityMu.Lock()
	health := mannequin.Health
	instance.entityMu.Unlock()
	if health >= mobKinds[mobMannequin].health {
		t.Fatalf("mannequin health = %v, want damaged below %v", health, mobKinds[mobMannequin].health)
	}
	instance.handleCommand(player, `/kill @e[type=mannequin,limit=1]`)
	instance.entityMu.Lock()
	_, exists := instance.mobs[mannequin.ID]
	instance.entityMu.Unlock()
	if exists {
		t.Fatal("mannequin remained after /kill")
	}
}

func TestInvulnerableMobIgnoresAttackButKillCommandWorks(t *testing.T) {
	instance, player, _ := newExecuteTestServer(t)
	x, y, z := instance.spawnPositionFor(world.DimensionOverworld)
	player.setPlayerPosition(x, y, z, 0, 0)
	zombie := instance.addMob(world.DimensionOverworld, mobZombie, x+1, y, z)
	if zombie == nil {
		t.Fatal("zombie entity type unavailable")
	}
	instance.handleCommand(player, `/data merge entity @e[type=zombie,limit=1] {Invulnerable:1b}`)
	instance.handleAttack(player, zombie.ID)
	instance.entityMu.Lock()
	health := zombie.Health
	instance.entityMu.Unlock()
	if health != mobKinds[mobZombie].health {
		t.Fatalf("invulnerable zombie health = %v, want %v", health, mobKinds[mobZombie].health)
	}
	instance.handleCommand(player, `/kill @e[type=zombie,limit=1]`)
	instance.entityMu.Lock()
	dead := zombie.Dead
	instance.entityMu.Unlock()
	if !dead {
		t.Fatal("invulnerable zombie was not killed by /kill")
	}
}

func TestMannequinLateTrackingSendsAllMetadata(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "MannequinLate")
	player := findSession(t, instance, "MannequinLate")
	processBarrier(t, conn)
	x, y, z, _, _ := player.playerPosition()
	mannequin := instance.addMob(world.DimensionOverworld, mobMannequin, x+100, y, z)
	if mannequin == nil {
		t.Fatal("mannequin entity type unavailable")
	}
	if _, tracked := trackedEntityIDs(t, instance, player)[mannequin.ID]; tracked {
		t.Fatal("far mannequin was tracked at spawn")
	}
	player.setPlayerPosition(x+97, y, z, 0, 0)
	runTicks(instance, 1)
	if got := parseAddEntityID(t, expectPlayPacket(t, conn, protocol.PlayPacketIDAddEntity)); got != mannequin.ID {
		t.Fatalf("AddEntity id = %d, want mannequin %d", got, mannequin.ID)
	}
	for i := 0; i < 6; i++ {
		expectPlayPacket(t, conn, protocol.PlayPacketIDEntityMetadata)
	}
}
