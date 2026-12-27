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
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// f24MannequinSetup 生成一只位于玩家脚下、可直接用 @e[type=mannequin]
// 选中的 Mannequin。
func f24MannequinSetup(t *testing.T) (*Server, *session, *bytes.Buffer, *mob) {
	t.Helper()
	instance, player, buffer := newExecuteTestServer(t)
	x, y, z := instance.spawnPositionFor(world.DimensionOverworld)
	player.setPlayerPosition(x, y, z, 0, 0)
	mannequin := instance.addMob(world.DimensionOverworld, mobMannequin, x, y, z)
	if mannequin == nil {
		t.Fatal("mannequin entity type unavailable")
	}
	return instance, player, buffer, mannequin
}

// f24MannequinMetadataEntry 从 mannequin 的单字段元数据包中取回指定索引的
// 序列化类型与负载。mobMetadataPackets 为每个字段生成独立包。
func f24MannequinMetadataEntry(t *testing.T, packets [][]byte, index byte) (int32, []byte) {
	t.Helper()
	for _, packet := range packets {
		packetID, offset, err := protocol.DecodeVarInt(packet)
		if err != nil || packetID != protocol.PlayPacketIDEntityMetadata {
			t.Fatalf("packet id = %#x (err=%v)", packetID, err)
		}
		_, n, err := protocol.DecodeVarInt(packet[offset:])
		if err != nil {
			t.Fatal(err)
		}
		offset += n
		entryIndex := packet[offset]
		offset++
		metaType, n, err := protocol.DecodeVarInt(packet[offset:])
		if err != nil {
			t.Fatal(err)
		}
		offset += n
		if entryIndex != index {
			continue
		}
		end := len(packet)
		if end > 0 && packet[end-1] == 0xFF {
			end--
		}
		if offset > end {
			t.Fatalf("metadata index %d payload out of range", index)
		}
		return metaType, packet[offset:end]
	}
	t.Fatalf("metadata index %d missing", index)
	return 0, nil
}

func f24MannequinMetadataPackets(t *testing.T, instance *Server, mannequin *mob) [][]byte {
	t.Helper()
	instance.entityMu.Lock()
	defer instance.entityMu.Unlock()
	return mobMetadataPackets(mannequin)
}

func TestF24MannequinProfileStreamCodecLayout(t *testing.T) {
	uuid := [16]byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16}
	properties := profileProperties{{Name: "textures", Value: "value", Signature: "sig"}}

	// name+id → Either.left(GameProfile): true + UUID + name + properties。
	full := &mob{
		MannequinProfileName:       "Alex",
		MannequinProfileUUID:       uuid,
		MannequinProfileProperties: &properties,
	}
	want := protocol.AppendBool(nil, true)
	want = append(want, uuid[:]...)
	want = protocol.AppendString(want, "Alex")
	want = protocol.AppendVarInt(want, 1)
	want = protocol.AppendString(want, "textures")
	want = protocol.AppendString(want, "value")
	want = protocol.AppendBool(want, true)
	want = protocol.AppendString(want, "sig")
	want = append(want, 0, 0, 0, 0)
	if got := mannequinProfilePayload(full); !bytes.Equal(got, want) {
		t.Fatalf("full profile payload = %x, want %x", got, want)
	}

	// 只有 name → Either.right(Partial): false + optional name + optional UUID。
	nameOnly := &mob{MannequinProfileName: "Alex"}
	want = protocol.AppendBool(nil, false)
	want = protocol.AppendBool(want, true)
	want = protocol.AppendString(want, "Alex")
	want = protocol.AppendBool(want, false)
	want = protocol.AppendVarInt(want, 0)
	want = append(want, 0, 0, 0, 0)
	if got := mannequinProfilePayload(nameOnly); !bytes.Equal(got, want) {
		t.Fatalf("name-only profile payload = %x, want %x", got, want)
	}

	// 默认 profile 是 ResolvableProfile.Static.EMPTY：两个 optional 都 absent，
	// 属性 0 项，皮肤 patch 四个 optional 都 absent。
	want = make([]byte, 8)
	if got := mannequinProfilePayload(&mob{}); !bytes.Equal(got, want) {
		t.Fatalf("empty profile payload = %x, want %x", got, want)
	}
}

func TestF24MannequinHiddenLayerMaskSemantics(t *testing.T) {
	instance, player, buffer, mannequin := f24MannequinSetup(t)

	instance.entityMu.Lock()
	layers := mannequin.MannequinLayers
	instance.entityMu.Unlock()
	if layers != 0x7F {
		t.Fatalf("default visible layers = %#x, want 0x7F", layers)
	}
	metaType, payload := f24MannequinMetadataEntry(t, f24MannequinMetadataPackets(t, instance, mannequin), 16)
	if metaType != 0 || len(payload) != 1 || payload[0] != 0x7F {
		t.Fatalf("default layer metadata type=%d payload=%x, want byte 0x7F", metaType, payload)
	}
	instance.handleCommand(player, `/data get entity @e[type=mannequin,limit=1] hidden_layers`)
	if output := sessionOutputText(t, buffer.Bytes()); !strings.Contains(output, "hidden_layers = []") {
		t.Fatalf("default hidden_layers output = %q", output)
	}

	buffer.Reset()
	instance.handleCommand(player, `/data merge entity @e[type=mannequin,limit=1] {hidden_layers:["hat"]}`)
	instance.entityMu.Lock()
	layers = mannequin.MannequinLayers
	instance.entityMu.Unlock()
	if layers != 0x3F {
		t.Fatalf("visible layers after hiding hat = %#x, want 0x3F", layers)
	}
	_, payload = f24MannequinMetadataEntry(t, f24MannequinMetadataPackets(t, instance, mannequin), 16)
	if len(payload) != 1 || payload[0] != 0x3F {
		t.Fatalf("metadata after hiding hat = %x, want 0x3F", payload)
	}
	instance.handleCommand(player, `/data get entity @e[type=mannequin,limit=1] hidden_layers`)
	if output := sessionOutputText(t, buffer.Bytes()); !strings.Contains(output, `hidden_layers = ["hat"]`) {
		t.Fatalf("hidden_layers output after hiding hat = %q", output)
	}

	buffer.Reset()
	instance.handleCommand(player, `/data merge entity @e[type=mannequin,limit=1] {hidden_layers:[]}`)
	instance.entityMu.Lock()
	layers = mannequin.MannequinLayers
	instance.entityMu.Unlock()
	if layers != 0x7F {
		t.Fatalf("visible layers after clearing hidden_layers = %#x, want 0x7F", layers)
	}
}

func TestF24MannequinDescriptionComponentAndVisibility(t *testing.T) {
	instance, player, buffer, mannequin := f24MannequinSetup(t)

	metaType, payload := f24MannequinMetadataEntry(t, f24MannequinMetadataPackets(t, instance, mannequin), 19)
	if metaType != 6 || len(payload) < 2 || payload[0] != 1 ||
		!bytes.Contains(payload[1:], []byte("entity.minecraft.mannequin.label")) {
		t.Fatalf("default description metadata type=%d payload=%x", metaType, payload)
	}

	instance.handleCommand(player,
		`/data merge entity @e[type=mannequin,limit=1] {description:'[{"text":"Line1"},{"text":"Line2"}]'}`)
	_, payload = f24MannequinMetadataEntry(t, f24MannequinMetadataPackets(t, instance, mannequin), 19)
	if len(payload) < 2 || payload[0] != 1 || !bytes.Contains(payload[1:], []byte("Line1")) ||
		!bytes.Contains(payload[1:], []byte("Line2")) {
		t.Fatalf("array description metadata = %x", payload)
	}

	buffer.Reset()
	instance.handleCommand(player,
		`/data merge entity @e[type=mannequin,limit=1] {description:"Hidden line",hide_description:1b}`)
	_, payload = f24MannequinMetadataEntry(t, f24MannequinMetadataPackets(t, instance, mannequin), 19)
	if len(payload) != 1 || payload[0] != 0 {
		t.Fatalf("hidden description metadata = %x, want absent", payload)
	}
	instance.handleCommand(player, `/data get entity @e[type=mannequin,limit=1] description`)
	if output := sessionOutputText(t, buffer.Bytes()); !strings.Contains(output, `description = "Hidden line"`) {
		t.Fatalf("hidden description data output = %q", output)
	}

	buffer.Reset()
	instance.handleCommand(player, `/data merge entity @e[type=mannequin,limit=1] {hide_description:0b}`)
	_, payload = f24MannequinMetadataEntry(t, f24MannequinMetadataPackets(t, instance, mannequin), 19)
	if len(payload) < 2 || payload[0] != 1 || !bytes.Contains(payload[1:], []byte("Hidden line")) {
		t.Fatalf("unhidden description metadata = %x", payload)
	}
}

func TestF24MannequinEquipmentDataMergeAndClear(t *testing.T) {
	instance, player, buffer, mannequin := f24MannequinSetup(t)
	swordID, err := registry.ItemID("minecraft:diamond_sword")
	if err != nil {
		t.Fatal(err)
	}
	pumpkinID, err := registry.ItemID("minecraft:carved_pumpkin")
	if err != nil {
		t.Fatal(err)
	}

	instance.handleCommand(player,
		`/data merge entity @e[type=mannequin,limit=1] {equipment:{mainhand:{id:"minecraft:diamond_sword",count:1},head:{id:"minecraft:carved_pumpkin",count:1}}}`)
	instance.entityMu.Lock()
	mainHand, head := mannequin.Equipment[protocol.EquipmentMainHand], mannequin.Equipment[protocol.EquipmentHead]
	packet := mobEquipmentPacket(mannequin)
	instance.entityMu.Unlock()
	if mainHand.ItemID != swordID || mainHand.Count != 1 || head.ItemID != pumpkinID || head.Count != 1 {
		t.Fatalf("equipment mainhand=%+v head=%+v", mainHand, head)
	}
	if packet == nil {
		t.Fatal("equipment change did not produce Set Equipment packet")
	}

	buffer.Reset()
	instance.handleCommand(player, `/data get entity @e[type=mannequin,limit=1] equipment`)
	if output := sessionOutputText(t, buffer.Bytes()); !strings.Contains(output, "mainhand") ||
		!strings.Contains(output, "minecraft:diamond_sword") ||
		!strings.Contains(output, "minecraft:carved_pumpkin") {
		t.Fatalf("equipment data output = %q", output)
	}
	buffer.Reset()
	instance.handleCommand(player, `/data get entity @e[type=mannequin,limit=1] equipment.head.id`)
	if output := sessionOutputText(t, buffer.Bytes()); !strings.Contains(output, `equipment.head.id = "minecraft:carved_pumpkin"`) {
		t.Fatalf("nested equipment data output = %q", output)
	}

	// 合并只覆盖显式槽位，主手必须保留。
	instance.handleCommand(player,
		`/data merge entity @e[type=mannequin,limit=1] {equipment:{head:{id:"minecraft:carved_pumpkin",count:1}}}`)
	instance.entityMu.Lock()
	mainHand = mannequin.Equipment[protocol.EquipmentMainHand]
	instance.entityMu.Unlock()
	if mainHand.ItemID != swordID {
		t.Fatalf("mainhand after merge = %+v, want retained sword", mainHand)
	}

	instance.handleCommand(player, `/data remove entity @e[type=mannequin,limit=1] equipment.head`)
	instance.entityMu.Lock()
	head = mannequin.Equipment[protocol.EquipmentHead]
	mainHand = mannequin.Equipment[protocol.EquipmentMainHand]
	instance.entityMu.Unlock()
	if !head.IsEmpty() || mainHand.ItemID != swordID {
		t.Fatalf("equipment after remove head=%+v mainhand=%+v", head, mainHand)
	}
}

func TestF24MannequinEquipmentPersistence(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.Ops = []string{"Builder"}
	first, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	var buffer bytes.Buffer
	player := &session{server: first, writer: &buffer, name: "Builder"}
	x, y, z := first.spawnPositionFor(world.DimensionOverworld)
	player.setPlayerPosition(x, y, z, 0, 0)
	mannequin := first.addMob(world.DimensionOverworld, mobMannequin, x, y, z)
	if mannequin == nil {
		t.Fatal("mannequin entity type unavailable")
	}
	first.handleCommand(player,
		`/data merge entity @e[type=mannequin,limit=1] {equipment:{offhand:{id:"minecraft:shield",count:1},chest:{id:"minecraft:diamond_chestplate",count:1}}}`)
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
	var restored *mob
	for _, candidate := range second.mobs {
		if candidate.Kind == mobMannequin {
			restored = candidate
			break
		}
	}
	var offhand, chest int32
	if restored != nil {
		offhand = restored.Equipment[protocol.EquipmentOffHand].ItemID
		chest = restored.Equipment[protocol.EquipmentChest].ItemID
	}
	second.entityMu.Unlock()
	shieldID, _ := registry.ItemID("minecraft:shield")
	chestplateID, _ := registry.ItemID("minecraft:diamond_chestplate")
	if restored == nil || offhand != shieldID || chest != chestplateID {
		t.Fatalf("restored mannequin equipment offhand=%d chest=%d", offhand, chest)
	}
}

func TestF24MannequinTakesDamageDiesAndDropsNothing(t *testing.T) {
	instance, player, buffer, mannequin := f24MannequinSetup(t)
	wantHurt, ok := registry.StaticEntryID("minecraft:sound_event", "minecraft:entity.generic.hurt")
	if !ok {
		t.Fatal("generic hurt sound missing")
	}
	if got := instance.mobHurtSound(mobMannequin); got != wantHurt {
		t.Fatalf("mannequin hurt sound = %d, want generic %d", got, wantHurt)
	}

	instance.handleAttack(player, mannequin.ID)
	instance.entityMu.Lock()
	health := mannequin.Health
	instance.entityMu.Unlock()
	if health >= mobKinds[mobMannequin].health {
		t.Fatalf("mannequin health after attack = %v, want damaged", health)
	}
	buffer.Reset()
	instance.handleCommand(player, `/data get entity @e[type=mannequin,limit=1] Health`)
	if output := sessionOutputText(t, buffer.Bytes()); !strings.Contains(output, "Health =") {
		t.Fatalf("mannequin Health data output = %q", output)
	}

	// Mannequin 不是 Mob，LivingEntity.dropEquipment 默认为空实现：死亡时
	// 不应把装备掉到地上。先装备主手再击杀来锁定这一点。
	instance.handleCommand(player,
		`/data merge entity @e[type=mannequin,limit=1] {equipment:{mainhand:{id:"minecraft:diamond_sword",count:1}}}`)
	instance.handleCommand(player, `/data merge entity @e[type=mannequin,limit=1] {Health:0.01}`)
	instance.entityMu.Lock()
	mannequin.HurtCooldown = 0
	instance.entityMu.Unlock()
	instance.handleAttack(player, mannequin.ID)
	instance.entityMu.Lock()
	dead, health := mannequin.Dead, mannequin.Health
	itemDrops, xpOrbs := len(instance.items), len(instance.xpOrbs)
	instance.entityMu.Unlock()
	if !dead || health != 0 {
		t.Fatalf("mannequin death dead=%v health=%v", dead, health)
	}
	if itemDrops != 0 || xpOrbs != 0 {
		t.Fatalf("mannequin dropped items=%d xp=%d, want none", itemDrops, xpOrbs)
	}

	runTicks(instance, mobDeathTicks+1)
	instance.entityMu.Lock()
	_, exists := instance.mobs[mannequin.ID]
	instance.entityMu.Unlock()
	if exists {
		t.Fatal("dead mannequin was not removed after death animation")
	}
}

func TestF24MannequinPoseAndImmovableMetadata(t *testing.T) {
	instance, player, buffer, mannequin := f24MannequinSetup(t)

	_, posePayload := f24MannequinMetadataEntry(t, f24MannequinMetadataPackets(t, instance, mannequin), 6)
	pose, _, err := protocol.DecodeVarInt(posePayload)
	if err != nil || pose != 0 {
		t.Fatalf("default pose = %d (err=%v), want standing", pose, err)
	}
	_, immovablePayload := f24MannequinMetadataEntry(t, f24MannequinMetadataPackets(t, instance, mannequin), 18)
	if len(immovablePayload) != 1 || immovablePayload[0] != 0 {
		t.Fatalf("default immovable payload = %x, want false", immovablePayload)
	}

	instance.handleCommand(player, `/data merge entity @e[type=mannequin,limit=1] {pose:5b,immovable:1b}`)
	_, posePayload = f24MannequinMetadataEntry(t, f24MannequinMetadataPackets(t, instance, mannequin), 6)
	pose, _, err = protocol.DecodeVarInt(posePayload)
	if err != nil || pose != 5 {
		t.Fatalf("crouching pose = %d (err=%v), want 5", pose, err)
	}
	_, immovablePayload = f24MannequinMetadataEntry(t, f24MannequinMetadataPackets(t, instance, mannequin), 18)
	if len(immovablePayload) != 1 || immovablePayload[0] != 1 {
		t.Fatalf("immovable payload = %x, want true", immovablePayload)
	}

	buffer.Reset()
	instance.handleCommand(player, `/data merge entity @e[type=mannequin,limit=1] {pose:4b}`)
	if output := sessionOutputText(t, buffer.Bytes()); !strings.Contains(output, "pose 只支持") {
		t.Fatalf("invalid pose output = %q", output)
	}
}
