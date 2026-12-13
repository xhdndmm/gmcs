//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"encoding/binary"
	"math"
	"strings"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// f25ArmorStandSetup 在测试玩家旁生成一只默认状态的盔甲架。
func f25ArmorStandSetup(t *testing.T) (*Server, *session, *bytes.Buffer, *mob) {
	t.Helper()
	instance, player, buffer := newExecuteTestServer(t)
	x, y, z := instance.spawnPositionFor(world.DimensionOverworld)
	player.setPlayerPosition(x, y, z, 0, 0)
	clearCorridor(instance, int(math.Floor(x)), int(math.Floor(y)), int(math.Floor(z)), 4, 3)
	stand := instance.addMob(world.DimensionOverworld, mobArmorStand, x+1, y, z)
	if stand == nil {
		t.Fatal("生成盔甲架失败")
	}
	return instance, player, buffer, stand
}

// f25ArmorStandMetadataEntry 从单字段 Set Entity Data 包中取回指定索引的
// 序列化类型与负载（去掉末尾 0xFF 终止符）。
func f25ArmorStandMetadataEntry(t *testing.T, packets [][]byte, index byte) (int32, []byte) {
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
		return metaType, packet[offset:end]
	}
	t.Fatalf("metadata index %d missing", index)
	return 0, nil
}

func f25ArmorStandMetadataPackets(t *testing.T, instance *Server, stand *mob) [][]byte {
	t.Helper()
	instance.entityMu.Lock()
	defer instance.entityMu.Unlock()
	return mobMetadataPackets(stand)
}

func f25ArmorStandPoseFromPayload(payload []byte) ([3]float32, bool) {
	if len(payload) != 12 {
		return [3]float32{}, false
	}
	var rotation [3]float32
	for i := range rotation {
		rotation[i] = math.Float32frombits(binary.BigEndian.Uint32(payload[i*4:]))
	}
	return rotation, true
}

func f25ArmorStandItemCounts(instance *Server) map[string]int {
	instance.entityMu.Lock()
	defer instance.entityMu.Unlock()
	counts := make(map[string]int)
	for _, drop := range instance.items {
		name, ok := registry.ItemName(drop.Stack.ItemID)
		if ok {
			counts[name] += int(drop.Stack.Count)
		}
	}
	return counts
}

// TestF25ArmorStandInteractionEquipment 验证右键装备/取出、盔甲按部位入槽、
// 无手臂时手部不可用，以及 DisabledSlots 的放入禁用位。
func TestF25ArmorStandInteractionEquipment(t *testing.T) {
	instance, player, _, stand := f25ArmorStandSetup(t)
	handSlot := player.selectedHotbarSlot()
	interactAt := func(y float64) {
		t.Helper()
		instance.handleInteract(player, protocol.InteractDetails{
			TargetID: stand.ID,
			Action:   protocol.InteractActionInteractAt,
			TargetX:  float32(stand.X),
			TargetY:  float32(y),
			TargetZ:  float32(stand.Z),
		})
	}

	helmet, err := item.FromName("minecraft:iron_helmet", 1)
	if err != nil {
		t.Fatal(err)
	}
	player.inventory.Set(handSlot, helmet)
	// 点击脚部也应把头盔放入头部（装备槽由物品决定，而不是点击位置）。
	interactAt(stand.Y + 0.2)
	instance.entityMu.Lock()
	head := stand.Equipment[protocol.EquipmentHead]
	instance.entityMu.Unlock()
	if head.ItemID != helmet.ItemID || !player.inventory.Get(handSlot).IsEmpty() {
		t.Fatalf("head=%+v hand=%+v, want helmet equipped", head, player.inventory.Get(handSlot))
	}

	// 空手点击头部应把装备取回手中。
	interactAt(stand.Y + 1.8)
	instance.entityMu.Lock()
	head = stand.Equipment[protocol.EquipmentHead]
	instance.entityMu.Unlock()
	if !head.IsEmpty() || player.inventory.Get(handSlot).ItemID != helmet.ItemID {
		t.Fatalf("after removal head=%+v hand=%+v", head, player.inventory.Get(handSlot))
	}

	// 未显示手臂时，主手物品交互失败且不消耗物品。
	sword, err := item.FromName("minecraft:iron_sword", 1)
	if err != nil {
		t.Fatal(err)
	}
	player.inventory.Set(handSlot, sword)
	interactAt(stand.Y + 0.2)
	instance.entityMu.Lock()
	mainHand := stand.Equipment[protocol.EquipmentMainHand]
	instance.entityMu.Unlock()
	if !mainHand.IsEmpty() || player.inventory.Get(handSlot).ItemID != sword.ItemID {
		t.Fatalf("hidden-arms mainhand=%+v hand=%+v", mainHand, player.inventory.Get(handSlot))
	}

	// 显示手臂后同一操作应把剑放入主手。
	instance.entityMu.Lock()
	stand.ArmorStandFlags |= armorStandFlagShowArms
	instance.entityMu.Unlock()
	interactAt(stand.Y + 0.2)
	instance.entityMu.Lock()
	mainHand = stand.Equipment[protocol.EquipmentMainHand]
	instance.entityMu.Unlock()
	if mainHand.ItemID != sword.ItemID || !player.inventory.Get(handSlot).IsEmpty() {
		t.Fatalf("shown-arms mainhand=%+v hand=%+v", mainHand, player.inventory.Get(handSlot))
	}

	// 放入禁用位（bit16+槽位）阻止头盔替换/放入。
	instance.entityMu.Lock()
	stand.Equipment[protocol.EquipmentHead] = item.Empty()
	stand.ArmorStandDisabledSlots = int32(1) << (protocol.EquipmentHead + 16)
	instance.entityMu.Unlock()
	player.inventory.Set(handSlot, helmet)
	interactAt(stand.Y + 1.8)
	instance.entityMu.Lock()
	head = stand.Equipment[protocol.EquipmentHead]
	instance.entityMu.Unlock()
	if !head.IsEmpty() || player.inventory.Get(handSlot).ItemID != helmet.ItemID {
		t.Fatalf("disabled put head=%+v hand=%+v", head, player.inventory.Get(handSlot))
	}
}

// TestF25ArmorStandFlagsAndPoseMetadata 验证 DATA_CLIENT_FLAGS、六个 Rotations
// 元数据索引/类型与实体共享 flags 的隐身位。
func TestF25ArmorStandFlagsAndPoseMetadata(t *testing.T) {
	instance, _, _, stand := f25ArmorStandSetup(t)
	instance.entityMu.Lock()
	if stand.ArmorStandPose[armorStandPoseLeftArm] != [3]float32{-10, 0, -10} {
		t.Fatalf("default left arm = %v", stand.ArmorStandPose[armorStandPoseLeftArm])
	}
	stand.ArmorStandFlags = armorStandFlagSmall | armorStandFlagShowArms |
		armorStandFlagNoBasePlate | armorStandFlagMarker
	stand.ArmorStandInvisible = true
	stand.ArmorStandPose[armorStandPoseHead] = [3]float32{10, 20, 30}
	instance.entityMu.Unlock()

	packets := f25ArmorStandMetadataPackets(t, instance, stand)
	flagsType, flagsPayload := f25ArmorStandMetadataEntry(t, packets, armorStandMetadataClientFlagsIndex)
	if flagsType != 0 || len(flagsPayload) != 1 ||
		flagsPayload[0] != armorStandFlagSmall|armorStandFlagShowArms|armorStandFlagNoBasePlate|armorStandFlagMarker {
		t.Fatalf("flags type=%d payload=%x", flagsType, flagsPayload)
	}
	poseType, posePayload := f25ArmorStandMetadataEntry(t, packets, armorStandMetadataHeadPoseIndex)
	if poseType != armorStandMetadataRotationsType {
		t.Fatalf("pose metadata type = %d, want %d", poseType, armorStandMetadataRotationsType)
	}
	rotation, ok := f25ArmorStandPoseFromPayload(posePayload)
	if !ok || rotation != [3]float32{10, 20, 30} {
		t.Fatalf("head pose = %v ok=%v payload=%x", rotation, ok, posePayload)
	}
	_, sharedPayload := f25ArmorStandMetadataEntry(t, packets, 0)
	if len(sharedPayload) != 1 || sharedPayload[0]&armorStandSharedInvisibleFlag == 0 {
		t.Fatalf("shared flags payload = %x, want invisible bit", sharedPayload)
	}
}

// TestF25ArmorStandDataCommandFields 验证 /data get|merge|remove 的
// ArmorStand NBT 字段。
func TestF25ArmorStandDataCommandFields(t *testing.T) {
	instance, player, buffer, stand := f25ArmorStandSetup(t)

	instance.handleCommand(player, `/data get entity @e[type=armor_stand,limit=1] Small`)
	if output := sessionOutputText(t, buffer.Bytes()); !strings.Contains(output, "Small = 0b") {
		t.Fatalf("default Small output = %q", output)
	}

	buffer.Reset()
	instance.handleCommand(player,
		`/data merge entity @e[type=armor_stand,limit=1] {Invisible:1b,Small:1b,ShowArms:1b,NoBasePlate:1b,Marker:0b,DisabledSlots:513,Pose:{Head:[10f,20f,30f],Body:[1f,2f,3f]},Equipment:{head:{id:"minecraft:iron_helmet",count:1}}}`)
	instance.entityMu.Lock()
	flags := stand.ArmorStandFlags
	invisible := stand.ArmorStandInvisible
	disabled := stand.ArmorStandDisabledSlots
	head := stand.ArmorStandPose[armorStandPoseHead]
	body := stand.ArmorStandPose[armorStandPoseBody]
	equipment := stand.Equipment[protocol.EquipmentHead]
	instance.entityMu.Unlock()
	wantFlags := armorStandFlagSmall | armorStandFlagShowArms | armorStandFlagNoBasePlate
	if !invisible || flags != wantFlags || disabled != 513 ||
		head != [3]float32{10, 20, 30} || body != [3]float32{1, 2, 3} ||
		equipment.IsEmpty() {
		t.Fatalf("data merge flags=%d invisible=%v disabled=%d head=%v body=%v equipment=%+v",
			flags, invisible, disabled, head, body, equipment)
	}

	buffer.Reset()
	instance.handleCommand(player, `/data get entity @e[type=armor_stand,limit=1] Pose`)
	if output := sessionOutputText(t, buffer.Bytes()); !strings.Contains(output, "Head") {
		t.Fatalf("Pose data output = %q", output)
	}

	buffer.Reset()
	instance.handleCommand(player, `/data remove entity @e[type=armor_stand,limit=1] Small`)
	instance.entityMu.Lock()
	flags = stand.ArmorStandFlags
	instance.entityMu.Unlock()
	if flags&armorStandFlagSmall != 0 {
		t.Fatalf("Small not cleared: flags=%d", flags)
	}
}

// TestF25ArmorStandPersistence 验证 flags/隐身/禁用槽/姿态/装备随
// entities.json 保存并恢复。
func TestF25ArmorStandPersistence(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	first, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	x, y, z := first.spawnPositionFor(world.DimensionOverworld)
	stand := first.addMob(world.DimensionOverworld, mobArmorStand, x+1, y, z+1)
	if stand == nil {
		t.Fatal("生成盔甲架失败")
	}
	helmet, err := item.FromName("minecraft:iron_helmet", 1)
	if err != nil {
		t.Fatal(err)
	}
	first.entityMu.Lock()
	stand.ArmorStandFlags = armorStandFlagSmall | armorStandFlagShowArms | armorStandFlagMarker
	stand.ArmorStandInvisible = true
	stand.ArmorStandDisabledSlots = 7
	stand.ArmorStandPose[armorStandPoseHead] = [3]float32{12, 34, 56}
	stand.Equipment[protocol.EquipmentHead] = helmet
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
	var restored *mob
	for _, candidate := range second.mobs {
		if candidate.Kind == mobArmorStand {
			restored = candidate
		}
	}
	second.entityMu.Unlock()
	if restored == nil {
		t.Fatal("盔甲架未恢复")
	}
	if restored.ArmorStandFlags != stand.ArmorStandFlags || !restored.ArmorStandInvisible ||
		restored.ArmorStandDisabledSlots != 7 ||
		restored.ArmorStandPose[armorStandPoseHead] != [3]float32{12, 34, 56} ||
		restored.ArmorStandPose[armorStandPoseLeftArm] != [3]float32{-10, 0, -10} ||
		restored.Equipment[protocol.EquipmentHead].ItemID != helmet.ItemID {
		t.Fatalf("restored stand flags=%d invisible=%v disabled=%d pose=%v equipment=%+v",
			restored.ArmorStandFlags, restored.ArmorStandInvisible, restored.ArmorStandDisabledSlots,
			restored.ArmorStandPose, restored.Equipment[protocol.EquipmentHead])
	}
}

// TestF25ArmorStandBreakDropsOnPlayerAttack 验证首次近战破坏掉落盔甲架与装备，
// 且创造模式破坏不产生掉落。
func TestF25ArmorStandBreakDropsOnPlayerAttack(t *testing.T) {
	instance, player, _, stand := f25ArmorStandSetup(t)
	instance.worldAge.Store(100)
	helmet, err := item.FromName("minecraft:iron_helmet", 1)
	if err != nil {
		t.Fatal(err)
	}
	instance.entityMu.Lock()
	stand.CustomName = "Dropped Stand"
	stand.Equipment[protocol.EquipmentHead] = helmet
	instance.entityMu.Unlock()

	instance.handleAttack(player, stand.ID)
	instance.entityMu.Lock()
	dead := stand.Dead
	dropStand := stand.ArmorStandDropStandItem
	equipmentDropped := stand.EquipmentDropped
	instance.entityMu.Unlock()
	if !dead || !dropStand || equipmentDropped {
		t.Fatalf("stand dead=%v dropStand=%v equipmentDropped=%v", dead, dropStand, equipmentDropped)
	}

	runTicks(instance, 1)
	counts := f25ArmorStandItemCounts(instance)
	if counts["minecraft:armor_stand"] != 1 || counts["minecraft:iron_helmet"] != 1 {
		t.Fatalf("drops = %v, want one armor_stand and one iron_helmet", counts)
	}

	creativeStand := instance.addMob(world.DimensionOverworld, mobArmorStand, stand.X+1, stand.Y, stand.Z)
	if creativeStand == nil {
		t.Fatal("生成创造模式测试盔甲架失败")
	}
	player.setGameMode(uint8(config.GameModeCreative))
	instance.handleAttack(player, creativeStand.ID)
	instance.entityMu.Lock()
	dead = creativeStand.Dead
	equipmentDropped = creativeStand.EquipmentDropped
	instance.entityMu.Unlock()
	if !dead || !equipmentDropped {
		t.Fatalf("creative stand dead=%v equipmentDropped=%v", dead, equipmentDropped)
	}
}

// TestF25ArmorStandArrowBreaksAndDrops 验证 always_kills_armor_stands 来源
// （箭矢）直接破坏盔甲架并掉落盔甲架物品。
func TestF25ArmorStandArrowBreaksAndDrops(t *testing.T) {
	instance, _, _, stand := f25ArmorStandSetup(t)
	instance.worldAge.Store(100)
	instance.entityMu.Lock()
	env := mobEnvironment{}
	applied := instance.damageMob(stand, 5, instance.arrowDamageTypeID, &env)
	dead := stand.Dead
	dropStand := stand.ArmorStandDropStandItem
	instance.entityMu.Unlock()
	if !applied || !dead || !dropStand {
		t.Fatalf("arrow applied=%v dead=%v dropStand=%v", applied, dead, dropStand)
	}
	runTicks(instance, 1)
	if counts := f25ArmorStandItemCounts(instance); counts["minecraft:armor_stand"] != 1 {
		t.Fatalf("arrow break drops = %v, want one armor_stand", counts)
	}
}

// TestF25ArmorStandWobbleAndDamageImmunity 验证 5 tick 晃动规则与摔落等
// 非破坏来源不改变盔甲架。
func TestF25ArmorStandWobbleAndDamageImmunity(t *testing.T) {
	instance, player, _, stand := f25ArmorStandSetup(t)
	instance.worldAge.Store(100)
	instance.entityMu.Lock()
	stand.ArmorStandLastHit = 98
	instance.entityMu.Unlock()

	instance.handleAttack(player, stand.ID)
	instance.entityMu.Lock()
	dead := stand.Dead
	health := stand.Health
	instance.entityMu.Unlock()
	if dead || health != mobKinds[mobArmorStand].health {
		t.Fatalf("wobble hit dead=%v health=%v", dead, health)
	}

	instance.entityMu.Lock()
	stand.ArmorStandLastHit = 50
	env := mobEnvironment{}
	applied := instance.damageMob(stand, 10, instance.fallDamageTypeID, &env)
	dead = stand.Dead
	health = stand.Health
	instance.entityMu.Unlock()
	if !applied || dead || health != mobKinds[mobArmorStand].health {
		t.Fatalf("fall damage applied=%v dead=%v health=%v, want immune", applied, dead, health)
	}

	instance.handleAttack(player, stand.ID)
	instance.entityMu.Lock()
	dead = stand.Dead
	instance.entityMu.Unlock()
	if !dead {
		t.Fatal("attack after wobble window did not break the stand")
	}
}

// TestF25ArmorStandDispenserOffhandShield 验证发射器把盾牌装到显示手臂的
// 盔甲架副手，并遵守 DisabledSlots 的交互禁用位。
func TestF25ArmorStandDispenserOffhandShield(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "F25ArmorDisp")
	baseX, floorY, baseZ := fluidBase(t, instance)
	shield, err := item.FromName("minecraft:shield", 1)
	if err != nil {
		t.Fatal(err)
	}
	placeDispenserForTest(t, instance, baseX, floorY, baseZ, dispenserBlockName, "east")
	stand := instance.addMobSized(world.DimensionOverworld, mobArmorStand,
		float64(baseX+1)+0.5, float64(floorY), float64(baseZ)+0.5, 0)
	if stand == nil {
		t.Fatal("生成盔甲架失败")
	}
	instance.entityMu.Lock()
	stand.ArmorStandFlags |= armorStandFlagShowArms
	instance.entityMu.Unlock()

	setDispenserSlot(t, instance, baseX, floorY, baseZ, dispenserBlockName, 0, shield)
	triggerDispenser(t, instance, baseX, floorY, baseZ)
	instance.entityMu.Lock()
	offhand := stand.Equipment[protocol.EquipmentOffHand]
	instance.entityMu.Unlock()
	if offhand.ItemID != shield.ItemID || offhand.Count != 1 {
		t.Fatalf("dispensed offhand = %+v, want one shield", offhand)
	}

	instance.entityMu.Lock()
	stand.Equipment[protocol.EquipmentOffHand] = item.Empty()
	stand.ArmorStandDisabledSlots = int32(1) << protocol.EquipmentOffHand
	instance.entityMu.Unlock()
	setDispenserSlot(t, instance, baseX, floorY, baseZ, dispenserBlockName, 0, shield)
	triggerDispenser(t, instance, baseX, floorY, baseZ)
	instance.entityMu.Lock()
	offhand = stand.Equipment[protocol.EquipmentOffHand]
	instance.entityMu.Unlock()
	if !offhand.IsEmpty() {
		t.Fatalf("disabled offhand = %+v, want empty", offhand)
	}
}
