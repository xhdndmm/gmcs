//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package protocol

import (
	"bytes"
	"encoding/binary"
	"math"
	"testing"
)

// readLpVec3 按 1.21.2+ 的 LpVec3 格式读取低精度向量。
// 参考实现：node-minecraft-protocol src/datatypes/lpVec3.js。
func readLpVec3(t *testing.T, data []byte, offset int) ([3]float64, int) {
	t.Helper()
	a := data[offset]
	if a == 0 {
		return [3]float64{}, offset + 1
	}
	b := data[offset+1]
	c := binary.BigEndian.Uint32(data[offset+2:])
	packed := uint64(c)*65536 + uint64(b)<<8 + uint64(a)
	scale := float64(a & 3)
	size := 6
	if a&4 == 4 {
		varInt, varSize, err := DecodeVarInt(data[offset+6:])
		if err != nil {
			t.Fatalf("decode lpVec3 continuation: %v", err)
		}
		scale = float64(varInt)*4 + float64(a&3)
		size = 6 + varSize
	}
	unpack := func(shift uint) float64 {
		quantized := math.Min(float64((packed>>shift)&0x7FFF), 32766)
		return (quantized*2)/32766 - 1
	}
	return [3]float64{unpack(3) * scale, unpack(18) * scale, unpack(33) * scale}, offset + size
}

func TestEncodeAddEntity(t *testing.T) {
	uuid := [16]byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16}
	packet := EncodeAddEntity(42, uuid, 150, 1.5, 64, -2.25, 0.01, -0.02, 0.03, 90, -30)
	packetID, offset, err := DecodeVarInt(packet)
	if err != nil || packetID != PlayPacketIDAddEntity {
		t.Fatalf("unexpected packet ID %#x (err=%v)", packetID, err)
	}
	entityID, tail, err := DecodeVarInt(packet[offset:])
	if err != nil || entityID != 42 {
		t.Fatalf("entity ID = %d (err=%v)", entityID, err)
	}
	offset += tail
	if string(packet[offset:offset+16]) != string(uuid[:]) {
		t.Fatalf("uuid mismatch: % x", packet[offset:offset+16])
	}
	offset += 16
	typeID, tail, err := DecodeVarInt(packet[offset:])
	if err != nil || typeID != 150 {
		t.Fatalf("type ID = %d (err=%v)", typeID, err)
	}
	offset += tail
	for i, want := range []float64{1.5, 64, -2.25} {
		value, next, err := DecodeFloat64(packet, offset)
		if err != nil || value != want {
			t.Fatalf("coordinate %d = %v (err=%v)", i, value, err)
		}
		offset = next
	}
	velocity, offset := readLpVec3(t, packet, offset)
	for i, want := range []float64{0.01, -0.02, 0.03} {
		if diff := math.Abs(velocity[i] - want); diff > 1e-4 {
			t.Fatalf("velocity %d = %v, want %v", i, velocity[i], want)
		}
	}
	// pitch -30° → 角度字节 round(-30 * 256 / 360) = -21
	if got := int8(packet[offset]); got != -21 {
		t.Fatalf("pitch byte = %d, want -21", got)
	}
	// yaw 90° → 64
	if got := int8(packet[offset+1]); got != 64 {
		t.Fatalf("yaw byte = %d, want 64", got)
	}
	// head yaw 与 yaw 相同
	if packet[offset+2] != packet[offset+1] {
		t.Fatalf("head yaw byte mismatch: %d", packet[offset+2])
	}
	offset += 3
	data, tail, err := DecodeVarInt(packet[offset:])
	if err != nil || data != 0 {
		t.Fatalf("object data = %d (err=%v)", data, err)
	}
	offset += tail
	if offset != len(packet) {
		t.Fatalf("trailing bytes: %d", len(packet)-offset)
	}
}

// TestEncodeAddEntityWithData 验证落方块通过 Add Entity 的 object data
// 字段携带方块状态 ID（1.21.11 FallingBlockEntity.getAddEntityData）。
func TestEncodeAddEntityWithData(t *testing.T) {
	uuid := [16]byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16}
	const state = 0x1234
	packet := EncodeAddEntityWithData(42, uuid, 150, 1.5, 64, -2.25, 0, 0, 0, 0, 0, state)
	if packetID, _, err := DecodeVarInt(packet); err != nil || packetID != PlayPacketIDAddEntity {
		t.Fatalf("unexpected packet ID %#x (err=%v)", packetID, err)
	}
	// 布局：包 ID、实体 ID、UUID、类型、3×float64、LpVec3（全零=1 字节）、
	// 3 个角度字节、object data。
	offset := 0
	_, tail, err := DecodeVarInt(packet)
	if err != nil {
		t.Fatal(err)
	}
	offset += tail
	_, tail, err = DecodeVarInt(packet[offset:])
	if err != nil {
		t.Fatal(err)
	}
	offset += tail
	offset += 16
	_, tail, err = DecodeVarInt(packet[offset:])
	if err != nil {
		t.Fatal(err)
	}
	offset += tail
	offset += 24
	if offset >= len(packet) || packet[offset] != 0x00 {
		t.Fatalf("zero velocity LpVec3 = % x", packet[offset])
	}
	offset++
	offset += 3
	data, tail, err := DecodeVarInt(packet[offset:])
	if err != nil || data != state {
		t.Fatalf("object data = %d (err=%v), want %d", data, err, state)
	}
	offset += tail
	if offset != len(packet) {
		t.Fatalf("trailing bytes: %d", len(packet)-offset)
	}
}

func TestEncodeEntityPositionSync(t *testing.T) {
	packet := EncodeEntityPositionSync(7, 1, 64, 2, 0.1, 0, -0.1, 45, -10, true)
	packetID, offset, err := DecodeVarInt(packet)
	if err != nil || packetID != PlayPacketIDEntityPositionSync {
		t.Fatalf("unexpected packet ID %#x (err=%v)", packetID, err)
	}
	entityID, tail, err := DecodeVarInt(packet[offset:])
	if err != nil || entityID != 7 {
		t.Fatalf("entity ID = %d (err=%v)", entityID, err)
	}
	offset += tail
	wantValues := []float64{1, 64, 2, 0.1, 0, -0.1}
	for i, want := range wantValues {
		value, next, err := DecodeFloat64(packet, offset)
		if err != nil || value != want {
			t.Fatalf("value %d = %v (err=%v)", i, value, err)
		}
		offset = next
	}
	yaw, offset, err := DecodeFloat32(packet, offset)
	if err != nil || yaw != 45 {
		t.Fatalf("yaw = %v (err=%v)", yaw, err)
	}
	pitch, offset, err := DecodeFloat32(packet, offset)
	if err != nil || pitch != -10 {
		t.Fatalf("pitch = %v (err=%v)", pitch, err)
	}
	onGround, offset, err := DecodeBool(packet, offset)
	if err != nil || !onGround || offset != len(packet) {
		t.Fatalf("onGround = %v (err=%v, trailing=%d)", onGround, err, len(packet)-offset)
	}
}

func TestEncodeEntityDestroy(t *testing.T) {
	packet := EncodeEntityDestroy([]int32{3, 200, 1})
	packetID, offset, err := DecodeVarInt(packet)
	if err != nil || packetID != PlayPacketIDEntityDestroy {
		t.Fatalf("unexpected packet ID %#x (err=%v)", packetID, err)
	}
	count, tail, err := DecodeVarInt(packet[offset:])
	if err != nil || count != 3 {
		t.Fatalf("count = %d (err=%v)", count, err)
	}
	offset += tail
	for _, want := range []int32{3, 200, 1} {
		id, tail, err := DecodeVarInt(packet[offset:])
		if err != nil || id != want {
			t.Fatalf("id = %d, want %d (err=%v)", id, want, err)
		}
		offset += tail
	}
	if offset != len(packet) {
		t.Fatalf("trailing bytes: %d", len(packet)-offset)
	}
}

func TestEncodeEntityEventAndHurtAnimation(t *testing.T) {
	event := EncodeEntityEvent(9, EntityEventDeath)
	packetID, offset, err := DecodeVarInt(event)
	if err != nil || packetID != PlayPacketIDEntityEvent {
		t.Fatalf("unexpected packet ID %#x (err=%v)", packetID, err)
	}
	entityID, offset, err := DecodeInt32(event, offset)
	if err != nil || entityID != 9 || event[offset] != EntityEventDeath {
		t.Fatalf("entity event payload: id=%d status=%d err=%v", entityID, event[offset], err)
	}
	if len(event)-offset != 1 {
		t.Fatalf("unexpected trailing bytes: %d", len(event)-offset-1)
	}

	hurt := EncodeHurtAnimation(9, -90)
	packetID, offset, err = DecodeVarInt(hurt)
	if err != nil || packetID != PlayPacketIDHurtAnimation {
		t.Fatalf("unexpected packet ID %#x (err=%v)", packetID, err)
	}
	if id, tail, err := DecodeVarInt(hurt[offset:]); err != nil || id != 9 {
		t.Fatalf("hurt entity ID = %d (err=%v)", id, err)
	} else {
		offset += tail
	}
	yaw, offset, err := DecodeFloat32(hurt, offset)
	if err != nil || yaw != -90 || offset != len(hurt) {
		t.Fatalf("hurt yaw = %v (err=%v, trailing=%d)", yaw, err, len(hurt)-offset)
	}
}

func TestEncodeDamageEvent(t *testing.T) {
	packet := EncodeDamageEvent(5, 28, 3, 3, nil)
	packetID, offset, err := DecodeVarInt(packet)
	if err != nil || packetID != PlayPacketIDDamageEvent {
		t.Fatalf("unexpected packet ID %#x (err=%v)", packetID, err)
	}
	values := []int32{5, 28, 4, 4} // 进攻者 ID + 1
	for i, want := range values {
		value, tail, err := DecodeVarInt(packet[offset:])
		if err != nil || value != want {
			t.Fatalf("field %d = %d, want %d (err=%v)", i, value, want, err)
		}
		offset += tail
	}
	hasPosition, offset, err := DecodeBool(packet, offset)
	if err != nil || hasPosition || offset != len(packet) {
		t.Fatalf("hasPosition = %v (err=%v)", hasPosition, err)
	}

	position := [3]float64{1, 2, 3}
	packet = EncodeDamageEvent(5, 28, -1, -1, &position)
	_, offset, _ = DecodeVarInt(packet)
	for i := 0; i < 4; i++ {
		_, tail, err := DecodeVarInt(packet[offset:])
		if err != nil {
			t.Fatal(err)
		}
		offset += tail
	}
	hasPosition, offset, err = DecodeBool(packet, offset)
	if err != nil || !hasPosition {
		t.Fatalf("expected source position")
	}
	for i, want := range position {
		value, next, err := DecodeFloat64(packet, offset)
		if err != nil || value != want {
			t.Fatalf("position %d = %v, want %v (err=%v)", i, value, want, err)
		}
		offset = next
	}
	if offset != len(packet) {
		t.Fatalf("trailing bytes: %d", len(packet)-offset)
	}
}

func TestEncodeUpdateHealth(t *testing.T) {
	packet := EncodeUpdateHealth(18.5, 20, 5)
	packetID, offset, err := DecodeVarInt(packet)
	if err != nil || packetID != PlayPacketIDUpdateHealth {
		t.Fatalf("unexpected packet ID %#x (err=%v)", packetID, err)
	}
	health, offset, err := DecodeFloat32(packet, offset)
	if err != nil || health != 18.5 {
		t.Fatalf("health = %v (err=%v)", health, err)
	}
	food, tail, err := DecodeVarInt(packet[offset:])
	if err != nil || food != 20 {
		t.Fatalf("food = %d (err=%v)", food, err)
	}
	offset += tail
	saturation, offset, err := DecodeFloat32(packet, offset)
	if err != nil || saturation != 5 || offset != len(packet) {
		t.Fatalf("saturation = %v (err=%v, trailing=%d)", saturation, err, len(packet)-offset)
	}
}

func TestEncodeRespawn(t *testing.T) {
	spawn := SpawnInfo{
		DimensionTypeID:  0,
		DimensionName:    "minecraft:overworld",
		HashedSeed:       -12345,
		GameMode:         1,
		PreviousGameMode: 0xFF,
		SeaLevel:         62,
	}
	packet := EncodeRespawn(spawn, 0)
	packetID, offset, err := DecodeVarInt(packet)
	if err != nil || packetID != PlayPacketIDRespawn {
		t.Fatalf("unexpected packet ID %#x (err=%v)", packetID, err)
	}
	dimensionID, tail, err := DecodeVarInt(packet[offset:])
	if err != nil || dimensionID != 0 {
		t.Fatalf("dimension ID = %d (err=%v)", dimensionID, err)
	}
	offset += tail
	name, offset, err := readStringAt(packet, offset)
	if err != nil || name != "minecraft:overworld" {
		t.Fatalf("dimension name = %q (err=%v)", name, err)
	}
	seed, offset, err := DecodeInt64(packet, offset)
	if err != nil || seed != -12345 {
		t.Fatalf("seed = %d (err=%v)", seed, err)
	}
	if packet[offset] != 1 || packet[offset+1] != 0xFF {
		t.Fatalf("game modes = %d,%d", packet[offset], packet[offset+1])
	}
	offset += 2
	debug, offset, err := DecodeBool(packet, offset)
	if err != nil || debug {
		t.Fatal("expected debug=false")
	}
	flat, offset, err := DecodeBool(packet, offset)
	if err != nil || flat {
		t.Fatal("expected flat=false")
	}
	hasDeath, offset, err := DecodeBool(packet, offset)
	if err != nil || hasDeath {
		t.Fatal("expected death location=false")
	}
	cooldown, tail, err := DecodeVarInt(packet[offset:])
	if err != nil || cooldown != 0 {
		t.Fatalf("portal cooldown = %d (err=%v)", cooldown, err)
	}
	offset += tail
	seaLevel, tail, err := DecodeVarInt(packet[offset:])
	if err != nil || seaLevel != 62 {
		t.Fatalf("sea level = %d (err=%v)", seaLevel, err)
	}
	offset += tail
	if offset != len(packet)-1 || packet[offset] != 0 {
		t.Fatalf("copy metadata/flags mismatch: trailing=%d", len(packet)-offset)
	}
}

func TestEncodeSoundPackets(t *testing.T) {
	entity := EncodeEntitySoundEffect(1807, SoundCategoryHostile, 9, 1.5, 0.8, 42)
	packetID, offset, err := DecodeVarInt(entity)
	if err != nil || packetID != PlayPacketIDEntitySoundEffect {
		t.Fatalf("unexpected packet ID %#x (err=%v)", packetID, err)
	}
	sound, tail, err := DecodeVarInt(entity[offset:])
	if err != nil || sound != 1807+1 { // Holder：ID+1
		t.Fatalf("sound holder = %d (err=%v)", sound, err)
	}
	offset += tail
	category, tail, err := DecodeVarInt(entity[offset:])
	if err != nil || category != SoundCategoryHostile {
		t.Fatalf("category = %d (err=%v)", category, err)
	}
	offset += tail
	entityID, tail, err := DecodeVarInt(entity[offset:])
	if err != nil || entityID != 9 {
		t.Fatalf("entity ID = %d (err=%v)", entityID, err)
	}
	offset += tail
	volume, offset, err := DecodeFloat32(entity, offset)
	if err != nil || volume != 1.5 {
		t.Fatalf("volume = %v (err=%v)", volume, err)
	}
	pitch, offset, err := DecodeFloat32(entity, offset)
	if err != nil || pitch != 0.8 {
		t.Fatalf("pitch = %v (err=%v)", pitch, err)
	}
	seed, offset, err := DecodeInt64(entity, offset)
	if err != nil || seed != 42 || offset != len(entity) {
		t.Fatalf("seed = %d (err=%v)", seed, err)
	}

	soundPacket := EncodeSoundEffect(1251, SoundCategoryPlayer, 1.5, 64, -2.5, 1, 1, 0)
	packetID, offset, err = DecodeVarInt(soundPacket)
	if err != nil || packetID != PlayPacketIDSoundEffect {
		t.Fatalf("unexpected packet ID %#x (err=%v)", packetID, err)
	}
	holder, tail, err := DecodeVarInt(soundPacket[offset:])
	if err != nil || holder != 1251+1 {
		t.Fatalf("sound holder = %d (err=%v)", holder, err)
	}
	offset += tail
	category2, tail, err := DecodeVarInt(soundPacket[offset:])
	if err != nil || category2 != SoundCategoryPlayer {
		t.Fatalf("sound category = %d (err=%v)", category2, err)
	}
	offset += tail
	for i, want := range []int32{12, 512, -20} { // 坐标 ×8
		value, offset2, err := DecodeInt32(soundPacket, offset)
		if err != nil || value != want {
			t.Fatalf("coordinate %d = %d, want %d (err=%v)", i, value, want, err)
		}
		offset = offset2
	}
}

// TestEncodeInitializeWorldBorder 验证世界边界包的字段编码。
func TestEncodeInitializeWorldBorder(t *testing.T) {
	packet := EncodeInitializeWorldBorder(0, 0, 128, 128, 0, 29999984, 5, 15)
	packetID, offset, err := DecodeVarInt(packet)
	if err != nil || packetID != PlayPacketIDInitializeWorldBorder {
		t.Fatalf("unexpected packet ID %#x (err=%v)", packetID, err)
	}
	for i, want := range []float64{0, 0, 128, 128} {
		value, next, err := DecodeFloat64(packet, offset)
		if err != nil || value != want {
			t.Fatalf("field %d = %v, want %v (err=%v)", i, value, want, err)
		}
		offset = next
	}
	for i, want := range []int32{0, 29999984, 5, 15} {
		value, tail, err := DecodeVarInt(packet[offset:])
		if err != nil || value != want {
			t.Fatalf("varint %d = %d, want %d (err=%v)", i, value, want, err)
		}
		offset += tail
	}
	if offset != len(packet) {
		t.Fatalf("trailing bytes: %d", len(packet)-offset)
	}
}

// TestAppendLpVec3 验证低精度向量的零值、常规值与 continuation 编码。
func TestAppendLpVec3(t *testing.T) {
	if packet := appendLpVec3(nil, 0, 0, 0); len(packet) != 1 || packet[0] != 0 {
		t.Fatalf("zero vector = % x", packet)
	}
	packet := appendLpVec3(nil, 10, -2, 0.5)
	if len(packet) != 7 || packet[0]&4 != 4 {
		t.Fatalf("large vector = % x", packet)
	}
	velocity, size := readLpVec3(t, packet, 0)
	if size != len(packet) {
		t.Fatalf("decoded size = %d, want %d", size, len(packet))
	}
	for i, want := range []float64{10, -2, 0.5} {
		if diff := math.Abs(velocity[i] - want); diff > 0.01 {
			t.Fatalf("component %d = %v, want %v", i, velocity[i], want)
		}
	}
}

func TestParseInteract(t *testing.T) {
	packet := AppendVarInt(nil, PlayServerboundPacketIDInteract)
	packet = AppendVarInt(packet, 17)
	packet = AppendVarInt(packet, InteractActionAttack)
	packet = AppendVarInt(packet, 0) // hand（attack 时客户端可能省略，解析器只读前两个字段）
	targetID, action, err := ParseInteract(packet)
	if err != nil || targetID != 17 || action != InteractActionAttack {
		t.Fatalf("interact = (%d, %d), err=%v", targetID, action, err)
	}
	if _, _, err := ParseInteract(AppendVarInt(nil, 0x77)); err == nil {
		t.Fatal("expected error for wrong packet ID")
	}
}

func TestParsePlayerMovement(t *testing.T) {
	position := AppendVarInt(nil, PlayServerboundPacketIDPlayerPosition)
	position = AppendFloat64(position, 1.5)
	position = AppendFloat64(position, 64)
	position = AppendFloat64(position, -2.5)
	position = append(position, 0x01)
	x, y, z, onGround, err := ParsePlayerPosition(position)
	if err != nil || x != 1.5 || y != 64 || z != -2.5 || !onGround {
		t.Fatalf("position = (%v, %v, %v, %v), err=%v", x, y, z, onGround, err)
	}

	rotation := AppendVarInt(nil, PlayServerboundPacketIDPlayerRotation)
	rotation = AppendFloat32(rotation, 90)
	rotation = AppendFloat32(rotation, -45)
	rotation = append(rotation, 0x00)
	yaw, pitch, onGround, err := ParsePlayerRotation(rotation)
	if err != nil || yaw != 90 || pitch != -45 || onGround {
		t.Fatalf("rotation = (%v, %v, %v), err=%v", yaw, pitch, onGround, err)
	}

	// flags bit0 = 着地：rotation-only 包同样必须更新着地状态。
	groundRotation := AppendVarInt(nil, PlayServerboundPacketIDPlayerRotation)
	groundRotation = AppendFloat32(groundRotation, 90)
	groundRotation = AppendFloat32(groundRotation, -45)
	groundRotation = append(groundRotation, 0x01)
	yaw, pitch, onGround, err = ParsePlayerRotation(groundRotation)
	if err != nil || yaw != 90 || pitch != -45 || !onGround {
		t.Fatalf("ground rotation = (%v, %v, %v), err=%v", yaw, pitch, onGround, err)
	}

	// 缺少 flags 字节的 rotation 包必须被拒绝。
	truncatedRotation := AppendVarInt(nil, PlayServerboundPacketIDPlayerRotation)
	truncatedRotation = AppendFloat32(truncatedRotation, 90)
	truncatedRotation = AppendFloat32(truncatedRotation, -45)
	if _, _, _, err := ParsePlayerRotation(truncatedRotation); err == nil {
		t.Fatal("expected error for truncated rotation packet")
	}

	look := AppendVarInt(nil, PlayServerboundPacketIDPlayerPositionRotation)
	look = AppendFloat64(look, 0.5)
	look = AppendFloat64(look, 65)
	look = AppendFloat64(look, 0.5)
	look = AppendFloat32(look, 180)
	look = AppendFloat32(look, 10)
	look = append(look, 0x00)
	x, y, z, yaw, pitch, onGround, err = ParsePlayerPositionRotation(look)
	if err != nil || x != 0.5 || y != 65 || z != 0.5 || yaw != 180 || pitch != 10 || onGround {
		t.Fatalf("position rotation = (%v,%v,%v,%v,%v,%v), err=%v", x, y, z, yaw, pitch, onGround, err)
	}

	// 缺少 flags 字节的截断包必须被拒绝。
	truncated := AppendVarInt(nil, PlayServerboundPacketIDPlayerPosition)
	truncated = AppendFloat64(truncated, 1)
	truncated = AppendFloat64(truncated, 64)
	truncated = AppendFloat64(truncated, 0)
	if _, _, _, _, err := ParsePlayerPosition(truncated); err == nil {
		t.Fatal("expected error for truncated position packet")
	}

	// NaN/Inf 朝向同样必须被拒绝：它们会污染玩家姿态并让后续 JSON 保存失败。
	for _, value := range []float32{float32(math.NaN()), float32(math.Inf(1)), float32(math.Inf(-1))} {
		badRotation := AppendVarInt(nil, PlayServerboundPacketIDPlayerRotation)
		badRotation = AppendFloat32(badRotation, value)
		badRotation = AppendFloat32(badRotation, 0)
		badRotation = append(badRotation, 0x00)
		if _, _, _, err := ParsePlayerRotation(badRotation); err == nil {
			t.Fatalf("expected error for non-finite yaw %v", value)
		}
		badLook := AppendVarInt(nil, PlayServerboundPacketIDPlayerPositionRotation)
		badLook = AppendFloat64(badLook, 0)
		badLook = AppendFloat64(badLook, 64)
		badLook = AppendFloat64(badLook, 0)
		badLook = AppendFloat32(badLook, 0)
		badLook = AppendFloat32(badLook, value)
		badLook = append(badLook, 0)
		if _, _, _, _, _, _, err := ParsePlayerPositionRotation(badLook); err == nil {
			t.Fatalf("expected error for non-finite pitch %v", value)
		}
	}

	// NaN 坐标必须被拒绝。
	invalid := AppendVarInt(nil, PlayServerboundPacketIDPlayerPosition)
	invalid = AppendFloat64(invalid, math.NaN())
	invalid = AppendFloat64(invalid, 64)
	invalid = AppendFloat64(invalid, 0)
	invalid = append(invalid, 0x00)
	if _, _, _, _, err := ParsePlayerPosition(invalid); err == nil {
		t.Fatal("expected error for NaN coordinate")
	}
}

// TestEncodeEntityMetadataItem 验证物品实体 Item 元数据包
// （索引 8、类型 7 item_stack、以 0xFF 结束）。
func TestEncodeEntityMetadataItem(t *testing.T) {
	slot := AppendVarInt(nil, 5) // count
	slot = AppendVarInt(slot, 1) // item id
	slot = AppendVarInt(slot, 0) // added components
	slot = AppendVarInt(slot, 0) // removed components
	packet := EncodeEntityMetadataItem(9, slot)
	id, offset, err := DecodeVarInt(packet)
	if err != nil || id != PlayPacketIDEntityMetadata {
		t.Fatalf("metadata id = %#x (err=%v)", id, err)
	}
	entityID, offset, err := decodeVarIntAt(packet, offset)
	if err != nil || entityID != 9 {
		t.Fatalf("entity id = %d (err=%v)", entityID, err)
	}
	if packet[offset] != EntityMetadataItemStackIndex {
		t.Fatalf("metadata index = %d, want %d", packet[offset], EntityMetadataItemStackIndex)
	}
	offset++
	metaType, offset, err := decodeVarIntAt(packet, offset)
	if err != nil || metaType != 7 {
		t.Fatalf("metadata type = %d (err=%v)", metaType, err)
	}
	count, offset, err := decodeVarIntAt(packet, offset)
	if err != nil || count != 5 {
		t.Fatalf("slot count = %d (err=%v)", count, err)
	}
	if _, offset, err = decodeVarIntAt(packet, offset); err != nil { // item id
		t.Fatal(err)
	}
	if _, offset, err = decodeVarIntAt(packet, offset); err != nil { // added components
		t.Fatal(err)
	}
	if _, offset, err = decodeVarIntAt(packet, offset); err != nil { // removed components
		t.Fatal(err)
	}
	if offset >= len(packet) || packet[offset] != 0xFF {
		t.Fatalf("metadata terminator missing at %d", offset)
	}
	if offset+1 != len(packet) {
		t.Fatalf("metadata trailing bytes: %d", len(packet)-offset-1)
	}
}

func TestDisplayEntityMetadataIndices(t *testing.T) {
	component := AppendNBTString(nil, "hello")
	packet := EncodeEntityMetadataComponent(42, 23, component)
	packetID, offset, err := DecodeVarInt(packet)
	if err != nil || packetID != PlayPacketIDEntityMetadata {
		t.Fatalf("component packet id = %#x (err=%v)", packetID, err)
	}
	entityID, offset, err := decodeVarIntAt(packet, offset)
	if err != nil || entityID != 42 {
		t.Fatalf("component entity id = %d (err=%v)", entityID, err)
	}
	if packet[offset] != 23 {
		t.Fatalf("component metadata index = %d, want 23", packet[offset])
	}
	offset++
	metaType, offset, err := decodeVarIntAt(packet, offset)
	if err != nil || metaType != EntityMetadataComponentType {
		t.Fatalf("component metadata type = %d (err=%v)", metaType, err)
	}
	if !bytes.Equal(packet[offset:len(packet)-1], component) || packet[len(packet)-1] != 0xFF {
		t.Fatal("component payload/terminator mismatch")
	}

	slot := AppendVarInt(nil, 1)
	slot = AppendVarInt(slot, 1)
	slot = AppendVarInt(slot, 0)
	slot = AppendVarInt(slot, 0)
	packet = EncodeEntityMetadataItemAt(42, 23, slot)
	_, offset, err = DecodeVarInt(packet)
	if err != nil {
		t.Fatal(err)
	}
	_, offset, err = decodeVarIntAt(packet, offset)
	if err != nil || packet[offset] != 23 {
		t.Fatalf("item-display metadata index = %d (err=%v), want 23", packet[offset], err)
	}
}

func TestEncodeEntityMetadataSkinParts(t *testing.T) {
	packet := EncodeEntityMetadataSkinParts(7, 0x7F)
	// 解析：包 ID、实体 ID、元数据索引、类型、值、终止符。
	packetID, n, err := DecodeVarInt(packet)
	if err != nil || packetID != PlayPacketIDEntityMetadata {
		t.Fatalf("unexpected packet ID %#x (err=%v)", packetID, err)
	}
	entityID, n2, err := DecodeVarInt(packet[n:])
	if err != nil || entityID != 7 {
		t.Fatalf("entity ID = %d (err=%v)", entityID, err)
	}
	pos := n + n2
	if packet[pos] != EntityMetadataSkinPartsIndex {
		t.Fatalf("metadata index = %d, want %d", packet[pos], EntityMetadataSkinPartsIndex)
	}
	pos++
	typeID, n3, err := DecodeVarInt(packet[pos:])
	if err != nil || typeID != 0 {
		t.Fatalf("metadata type = %d (err=%v)", typeID, err)
	}
	pos += n3
	if packet[pos] != 0x7F {
		t.Fatalf("skin parts value = %#x, want 0x7f", packet[pos])
	}
	pos++
	if packet[pos] != 0xFF {
		t.Fatalf("missing metadata terminator")
	}
	pos++
	if pos != len(packet) {
		t.Fatalf("unexpected trailing bytes: %d", len(packet)-pos)
	}
}

// TestBoatPaddleMetadataIndices 校验船左右桨元数据索引与类型。1.21.11
// AbstractBoat 继承 VehicleEntity：8/9 是 DATA_ID_HURT/HURTDIR（VarInt）、
// 10 是 DATA_ID_DAMAGE（Float），只有 11/12 是 Boolean 类型的
// DATA_ID_PADDLE_LEFT/RIGHT；用 8/9 发送 Boolean 会让客户端解码失败。
func TestBoatPaddleMetadataIndices(t *testing.T) {
	if EntityMetadataBoatPaddleLeftIndex != 11 || EntityMetadataBoatPaddleRightIndex != 12 {
		t.Fatalf("船桨元数据索引 = %d/%d, want 11/12",
			EntityMetadataBoatPaddleLeftIndex, EntityMetadataBoatPaddleRightIndex)
	}
	for _, tc := range []struct {
		name  string
		index uint8
		value bool
	}{
		{"left", EntityMetadataBoatPaddleLeftIndex, true},
		{"right", EntityMetadataBoatPaddleRightIndex, false},
	} {
		packet := EncodeEntityMetadataBool(34567, tc.index, tc.value)
		packetID, n, err := DecodeVarInt(packet)
		if err != nil || packetID != PlayPacketIDEntityMetadata {
			t.Fatalf("%s: 包 ID = %#x (err=%v)", tc.name, packetID, err)
		}
		entityID, n2, err := DecodeVarInt(packet[n:])
		if err != nil || entityID != 34567 {
			t.Fatalf("%s: 实体 ID = %d (err=%v)", tc.name, entityID, err)
		}
		pos := n + n2
		if packet[pos] != tc.index {
			t.Fatalf("%s: 元数据索引 = %d, want %d", tc.name, packet[pos], tc.index)
		}
		pos++
		typeID, n3, err := DecodeVarInt(packet[pos:])
		if err != nil || typeID != 8 {
			t.Fatalf("%s: 元数据类型 = %d (err=%v), want 8（boolean）", tc.name, typeID, err)
		}
		pos += n3
		want := byte(0)
		if tc.value {
			want = 1
		}
		if packet[pos] != want {
			t.Fatalf("%s: 值 = %d, want %d", tc.name, packet[pos], want)
		}
		pos += 2 // 值 + 0xFF 结束标记
		if pos != len(packet) {
			t.Fatalf("%s: 尾部多余字节 %d", tc.name, len(packet)-pos)
		}
	}
}

// TestF35MetaEncodeEntityMetadataByteFlags 校验共享 flags（索引 0）与
// living flags（索引 8）的 byte 元数据编码：类型 0、单字节值、0xFF 终止符。
func TestF35MetaEncodeEntityMetadataByteFlags(t *testing.T) {
	cases := []struct {
		name  string
		index uint8
		value byte
	}{
		{name: "shared-flags", index: EntityMetadataSharedFlagsIndex, value: 0x2B},
		{name: "living-flags", index: EntityMetadataLivingFlagsIndex, value: 0x03},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			packet := EncodeEntityMetadataByte(7, tc.index, tc.value)
			packetID, offset, err := DecodeVarInt(packet)
			if err != nil || packetID != PlayPacketIDEntityMetadata {
				t.Fatalf("unexpected packet ID %#x (err=%v)", packetID, err)
			}
			entityID, used, err := DecodeVarInt(packet[offset:])
			if err != nil || entityID != 7 {
				t.Fatalf("entity ID = %d (err=%v)", entityID, err)
			}
			offset += used
			if packet[offset] != tc.index {
				t.Fatalf("metadata index = %d, want %d", packet[offset], tc.index)
			}
			offset++
			dataType, used, err := DecodeVarInt(packet[offset:])
			if err != nil || dataType != 0 {
				t.Fatalf("metadata type = %d (err=%v), want 0", dataType, err)
			}
			offset += used
			if packet[offset] != tc.value {
				t.Fatalf("metadata value = %#x, want %#x", packet[offset], tc.value)
			}
			offset++
			if packet[offset] != 0xFF {
				t.Fatal("missing metadata terminator")
			}
			offset++
			if offset != len(packet) {
				t.Fatalf("unexpected trailing bytes: %d", len(packet)-offset)
			}
		})
	}
}

func TestParseInteractDetails(t *testing.T) {
	packet := AppendVarInt(nil, PlayServerboundPacketIDInteract)
	packet = AppendVarInt(packet, 42)
	packet = AppendVarInt(packet, InteractActionInteractAt)
	packet = AppendFloat32(packet, 0.5)
	packet = AppendFloat32(packet, 1.5)
	packet = AppendFloat32(packet, -2.5)
	packet = AppendVarInt(packet, 1)
	packet = AppendBool(packet, true)
	details, err := ParseInteractDetails(packet)
	if err != nil {
		t.Fatal(err)
	}
	if details.TargetID != 42 || details.Action != InteractActionInteractAt ||
		details.TargetX != 0.5 || details.TargetY != 1.5 || details.TargetZ != -2.5 ||
		details.Hand != 1 || !details.Sneaking {
		t.Fatalf("details = %+v", details)
	}

	attack := AppendVarInt(nil, PlayServerboundPacketIDInteract)
	attack = AppendVarInt(attack, 7)
	attack = AppendVarInt(attack, InteractActionAttack)
	details, err = ParseInteractDetails(attack)
	if err != nil || details.TargetID != 7 || details.Action != InteractActionAttack {
		t.Fatalf("attack = %+v err=%v", details, err)
	}
}

// TestEncodeSetCooldown 验证 Set Cooldown 使用 cooldown group 标识符与 tick 时长。
func TestEncodeSetCooldown(t *testing.T) {
	packet := EncodeSetCooldown("minecraft:shield", 100)
	id, offset, err := DecodeVarInt(packet)
	if err != nil || id != PlayPacketIDCooldown {
		t.Fatalf("packet id = %#x err=%v", id, err)
	}
	group, offset, err := readStringAt(packet, offset)
	if err != nil || group != "minecraft:shield" {
		t.Fatalf("cooldown group = %q err=%v", group, err)
	}
	ticks, _, err := DecodeVarInt(packet[offset:])
	if err != nil || ticks != 100 {
		t.Fatalf("cooldown ticks = %d err=%v", ticks, err)
	}
}

// TestEncodeEntityMetadataBlockState 验证 TNT 的 block_state 使用 type 14，
// 而不是 VarInt 的 type 1（后者会被客户端当作 Integer 而断开）。
func TestEncodeEntityMetadataBlockState(t *testing.T) {
	packet := EncodeEntityMetadataBlockState(7, 9, 2141)
	if len(packet) == 0 {
		t.Fatal("empty packet")
	}
	offset := 0
	id, n, err := DecodeVarInt(packet[offset:])
	if err != nil || id != PlayPacketIDEntityMetadata {
		t.Fatalf("packet id=%d err=%v", id, err)
	}
	offset += n
	entityID, n, err := DecodeVarInt(packet[offset:])
	if err != nil || entityID != 7 {
		t.Fatalf("entity id=%d err=%v", entityID, err)
	}
	offset += n
	if packet[offset] != 9 {
		t.Fatalf("index = %d, want 9", packet[offset])
	}
	offset++
	metaType, n, err := DecodeVarInt(packet[offset:])
	if err != nil || metaType != 14 {
		t.Fatalf("metadata type = %d, err=%v; want block_state 14", metaType, err)
	}
	offset += n
	state, _, err := DecodeVarInt(packet[offset:])
	if err != nil || state != 2141 {
		t.Fatalf("state = %d, err=%v", state, err)
	}
}

func TestEncodeEntityMetadataHumanoidArm(t *testing.T) {
	packet := EncodeEntityMetadataHumanoidArm(7, EntityMetadataPlayerMainHandIndex, 1)
	offset := 0
	packetID, offset, err := DecodeVarInt(packet)
	if err != nil || packetID != PlayPacketIDEntityMetadata {
		t.Fatalf("metadata id = %#x (err=%v)", packetID, err)
	}
	_, offset, err = decodeVarIntAt(packet, offset)
	if err != nil {
		t.Fatal(err)
	}
	if packet[offset] != EntityMetadataPlayerMainHandIndex {
		t.Fatalf("metadata index = %d", packet[offset])
	}
	offset++
	metaType, offset, err := decodeVarIntAt(packet, offset)
	if err != nil || metaType != EntityMetadataHumanoidArmType {
		t.Fatalf("metadata type = %d (err=%v), want %d", metaType, err, EntityMetadataHumanoidArmType)
	}
	arm, offset, err := decodeVarIntAt(packet, offset)
	if err != nil || arm != 1 {
		t.Fatalf("arm = %d (err=%v)", arm, err)
	}
	if offset >= len(packet) || packet[offset] != 0xFF {
		t.Fatalf("terminator missing")
	}
}

func TestEncodeEntityMetadataFrogVariant(t *testing.T) {
	packet := EncodeEntityMetadataFrogVariant(7, EntityMetadataFrogVariantIndex, 2)
	packetID, offset, err := DecodeVarInt(packet)
	if err != nil || packetID != PlayPacketIDEntityMetadata {
		t.Fatalf("metadata id = %#x (err=%v)", packetID, err)
	}
	_, offset, err = decodeVarIntAt(packet, offset)
	if err != nil {
		t.Fatal(err)
	}
	if packet[offset] != EntityMetadataFrogVariantIndex {
		t.Fatalf("metadata index = %d, want %d", packet[offset], EntityMetadataFrogVariantIndex)
	}
	offset++
	metaType, offset, err := decodeVarIntAt(packet, offset)
	if err != nil || metaType != EntityMetadataFrogVariantType {
		t.Fatalf("metadata type = %d (err=%v), want %d", metaType, err, EntityMetadataFrogVariantType)
	}
	value, offset, err := decodeVarIntAt(packet, offset)
	if err != nil || value != 2 {
		t.Fatalf("frog variant = %d (err=%v), want 2", value, err)
	}
	if offset >= len(packet) || packet[offset] != 0xFF {
		t.Fatalf("terminator missing")
	}
}

func TestEncodeEntityMetadataWeatheringCopperState(t *testing.T) {
	packet := EncodeEntityMetadataWeatheringCopperState(7, 3)
	packetID, offset, err := DecodeVarInt(packet)
	if err != nil || packetID != PlayPacketIDEntityMetadata {
		t.Fatalf("metadata id = %#x (err=%v)", packetID, err)
	}
	entityID, offset, err := decodeVarIntAt(packet, offset)
	if err != nil || entityID != 7 {
		t.Fatalf("metadata entity id = %d (err=%v), want 7", entityID, err)
	}
	if offset >= len(packet) || packet[offset] != EntityMetadataCopperGolemWeatherStateIndex {
		t.Fatalf("metadata index = %d, want %d", packet[offset], EntityMetadataCopperGolemWeatherStateIndex)
	}
	offset++
	metaType, offset, err := decodeVarIntAt(packet, offset)
	if err != nil || metaType != EntityMetadataWeatheringCopperStateType {
		t.Fatalf("metadata type = %d (err=%v), want %d", metaType, err, EntityMetadataWeatheringCopperStateType)
	}
	state, offset, err := decodeVarIntAt(packet, offset)
	if err != nil || state != 3 {
		t.Fatalf("weather state = %d (err=%v), want 3", state, err)
	}
	if offset >= len(packet) || packet[offset] != 0xFF {
		t.Fatal("terminator missing")
	}
}

func TestEncodeEntityMetadataVillagerData(t *testing.T) {
	packet := EncodeEntityMetadataVillagerData(7, EntityMetadataVillagerDataIndex, 2, 5, 3)
	packetID, offset, err := DecodeVarInt(packet)
	if err != nil || packetID != PlayPacketIDEntityMetadata {
		t.Fatalf("metadata id = %#x (err=%v)", packetID, err)
	}
	entityID, offset, err := decodeVarIntAt(packet, offset)
	if err != nil || entityID != 7 {
		t.Fatalf("metadata entity id = %d (err=%v), want 7", entityID, err)
	}
	if offset >= len(packet) || packet[offset] != EntityMetadataVillagerDataIndex {
		t.Fatalf("metadata index = %d, want %d", packet[offset], EntityMetadataVillagerDataIndex)
	}
	offset++
	metaType, offset, err := decodeVarIntAt(packet, offset)
	if err != nil || metaType != EntityMetadataVillagerDataType {
		t.Fatalf("metadata type = %d (err=%v), want %d", metaType, err, EntityMetadataVillagerDataType)
	}
	villagerType, offset, err := decodeVarIntAt(packet, offset)
	if err != nil || villagerType != 2 {
		t.Fatalf("villager type wire value = %d (err=%v), want registry ID 2", villagerType, err)
	}
	profession, offset, err := decodeVarIntAt(packet, offset)
	if err != nil || profession != 5 {
		t.Fatalf("profession wire value = %d (err=%v), want registry ID 5", profession, err)
	}
	level, offset, err := decodeVarIntAt(packet, offset)
	if err != nil || level != 3 {
		t.Fatalf("villager level = %d (err=%v), want 3", level, err)
	}
	if offset >= len(packet) || packet[offset] != 0xFF {
		t.Fatalf("terminator missing")
	}
}

func TestEncodeEntityMetadataArmadilloState(t *testing.T) {
	packet := EncodeEntityMetadataArmadilloState(7, 2)
	packetID, offset, err := DecodeVarInt(packet)
	if err != nil || packetID != PlayPacketIDEntityMetadata {
		t.Fatalf("metadata id = %#x (err=%v)", packetID, err)
	}
	_, offset, err = decodeVarIntAt(packet, offset)
	if err != nil {
		t.Fatal(err)
	}
	if packet[offset] != EntityMetadataArmadilloStateIndex {
		t.Fatalf("metadata index = %d, want %d", packet[offset], EntityMetadataArmadilloStateIndex)
	}
	offset++
	metaType, offset, err := decodeVarIntAt(packet, offset)
	if err != nil || metaType != EntityMetadataArmadilloStateType {
		t.Fatalf("metadata type = %d (err=%v), want %d", metaType, err, EntityMetadataArmadilloStateType)
	}
	state, offset, err := decodeVarIntAt(packet, offset)
	if err != nil || state != 2 {
		t.Fatalf("armadillo state = %d (err=%v), want 2", state, err)
	}
	if offset >= len(packet) || packet[offset] != 0xFF {
		t.Fatal("terminator missing")
	}
}

func TestEncodeEntityMetadataOptionalBlockState(t *testing.T) {
	packet := EncodeEntityMetadataOptionalBlockState(7, 16, 1234)
	packetID, offset, err := DecodeVarInt(packet)
	if err != nil || packetID != PlayPacketIDEntityMetadata {
		t.Fatalf("metadata id = %#x (err=%v)", packetID, err)
	}
	_, offset, err = decodeVarIntAt(packet, offset)
	if err != nil {
		t.Fatal(err)
	}
	if packet[offset] != 16 {
		t.Fatalf("metadata index = %d, want 16", packet[offset])
	}
	offset++
	metaType, offset, err := decodeVarIntAt(packet, offset)
	if err != nil || metaType != EntityMetadataOptionalBlockStateType {
		t.Fatalf("metadata type = %d (err=%v), want %d", metaType, err, EntityMetadataOptionalBlockStateType)
	}
	state, offset, err := decodeVarIntAt(packet, offset)
	if err != nil || state != 1234 {
		t.Fatalf("carried block state = %d (err=%v), want 1234", state, err)
	}
	if offset >= len(packet) || packet[offset] != 0xFF {
		t.Fatal("terminator missing")
	}
}

func TestEncodeEntityMetadataOptionalInt(t *testing.T) {
	absent := EncodeEntityMetadataOptionalInt(7, 19, nil)
	value := int32(7)
	present := EncodeEntityMetadataOptionalInt(7, 19, &value)
	for name, packet := range map[string][]byte{"absent": absent, "present": present} {
		packetID, offset, err := DecodeVarInt(packet)
		if err != nil || packetID != PlayPacketIDEntityMetadata {
			t.Fatalf("%s: metadata id = %#x (err=%v)", name, packetID, err)
		}
		_, offset, err = decodeVarIntAt(packet, offset)
		if err != nil {
			t.Fatal(err)
		}
		if packet[offset] != 19 {
			t.Fatalf("%s: metadata index = %d, want 19", name, packet[offset])
		}
		offset++
		metaType, offset, err := decodeVarIntAt(packet, offset)
		if err != nil || metaType != EntityMetadataOptionalIntType {
			t.Fatalf("%s: metadata type = %d (err=%v), want %d", name, metaType, err, EntityMetadataOptionalIntType)
		}
		got, offset, err := decodeVarIntAt(packet, offset)
		if err != nil {
			t.Fatalf("%s: decode value: %v", name, err)
		}
		want := int32(0)
		if name == "present" {
			want = 8
		}
		if got != want {
			t.Fatalf("%s: optional value = %d, want %d", name, got, want)
		}
		if offset >= len(packet) || packet[offset] != 0xFF {
			t.Fatalf("%s: terminator missing", name)
		}
	}
}

func TestEncodeEntityMetadataPose(t *testing.T) {
	packet := EncodeEntityMetadataPose(7, EntityMetadataPoseIndex, 5)
	packetID, offset, err := DecodeVarInt(packet)
	if err != nil || packetID != PlayPacketIDEntityMetadata {
		t.Fatalf("metadata id = %#x (err=%v)", packetID, err)
	}
	_, offset, err = decodeVarIntAt(packet, offset)
	if err != nil {
		t.Fatal(err)
	}
	if packet[offset] != EntityMetadataPoseIndex {
		t.Fatalf("metadata index = %d, want %d", packet[offset], EntityMetadataPoseIndex)
	}
	offset++
	metaType, offset, err := decodeVarIntAt(packet, offset)
	if err != nil || metaType != EntityMetadataPoseType {
		t.Fatalf("metadata type = %d (err=%v), want %d", metaType, err, EntityMetadataPoseType)
	}
	pose, offset, err := decodeVarIntAt(packet, offset)
	if err != nil || pose != 5 {
		t.Fatalf("pose = %d (err=%v), want 5", pose, err)
	}
	if offset >= len(packet) || packet[offset] != 0xFF {
		t.Fatal("terminator missing")
	}
}

func TestEncodeEntityMetadataDirectionAndPaintingVariant(t *testing.T) {
	tests := []struct {
		name     string
		packet   []byte
		index    uint8
		dataType int32
		value    int32
	}{
		{
			name:     "direction",
			packet:   EncodeEntityMetadataDirection(7, EntityMetadataHangingDirectionIndex, 5),
			index:    EntityMetadataHangingDirectionIndex,
			dataType: EntityMetadataDirectionType,
			value:    5,
		},
		{
			name:     "painting variant",
			packet:   EncodeEntityMetadataPaintingVariant(7, EntityMetadataPaintingVariantIndex, 42),
			index:    EntityMetadataPaintingVariantIndex,
			dataType: EntityMetadataPaintingVariantType,
			value:    43,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			packetID, offset, err := DecodeVarInt(test.packet)
			if err != nil || packetID != PlayPacketIDEntityMetadata {
				t.Fatalf("packet id = %#x (err=%v)", packetID, err)
			}
			_, offset, err = decodeVarIntAt(test.packet, offset)
			if err != nil {
				t.Fatal(err)
			}
			if test.packet[offset] != test.index {
				t.Fatalf("index = %d, want %d", test.packet[offset], test.index)
			}
			offset++
			dataType, offset, err := decodeVarIntAt(test.packet, offset)
			if err != nil || dataType != test.dataType {
				t.Fatalf("data type = %d (err=%v), want %d", dataType, err, test.dataType)
			}
			value, offset, err := decodeVarIntAt(test.packet, offset)
			if err != nil || value != test.value {
				t.Fatalf("value = %d (err=%v), want %d", value, err, test.value)
			}
			if offset >= len(test.packet) || test.packet[offset] != 0xFF {
				t.Fatal("terminator missing")
			}
		})
	}
}

// TestItemFrameMetadataIndices 验证 1.21.11 ItemFrame 的元数据索引：继承
// HangingEntity 之后 8 = DATA_DIRECTION、ItemFrame 自己的
// 9 = DATA_ITEM（item_stack）、10 = DATA_ROTATION（VarInt）。旧版把 Item 放在
// 8、旋转放在 9，客户端会按 Direction 解析 Item 而断线。
func TestItemFrameMetadataIndices(t *testing.T) {
	if EntityMetadataHangingDirectionIndex != 8 || EntityMetadataItemFrameItemIndex != 9 ||
		EntityMetadataItemFrameRotationIndex != 10 {
		t.Fatalf("展示框元数据索引 = %d/%d/%d，want 8/9/10",
			EntityMetadataHangingDirectionIndex, EntityMetadataItemFrameItemIndex,
			EntityMetadataItemFrameRotationIndex)
	}
	if EntityMetadataItemFrameItemIndex == EntityMetadataItemStackIndex {
		t.Fatalf("展示框物品索引 = %d，不能沿用物品实体（minecraft:item）的索引",
			EntityMetadataItemFrameItemIndex)
	}

	slot := AppendVarInt(nil, 5) // count
	slot = AppendVarInt(slot, 1) // item id
	slot = AppendVarInt(slot, 0) // added components
	slot = AppendVarInt(slot, 0) // removed components
	itemPacket := EncodeEntityMetadataItemAt(7, EntityMetadataItemFrameItemIndex, slot)
	packetID, offset, err := DecodeVarInt(itemPacket)
	if err != nil || packetID != PlayPacketIDEntityMetadata {
		t.Fatalf("packet id = %#x (err=%v)", packetID, err)
	}
	if _, offset, err = decodeVarIntAt(itemPacket, offset); err != nil {
		t.Fatal(err)
	}
	if itemPacket[offset] != EntityMetadataItemFrameItemIndex {
		t.Fatalf("物品元数据索引 = %d，want %d", itemPacket[offset], EntityMetadataItemFrameItemIndex)
	}
	if itemPacket[offset] == EntityMetadataHangingDirectionIndex {
		t.Fatal("物品元数据占用了朝向索引 8")
	}
	offset++
	if dataType, next, err := decodeVarIntAt(itemPacket, offset); err != nil || dataType != 7 {
		t.Fatalf("物品元数据类型 = %d (err=%v)，want 7（item_stack）", dataType, err)
	} else {
		offset = next
	}
	if count, next, err := decodeVarIntAt(itemPacket, offset); err != nil || count != 5 {
		t.Fatalf("槽位数量 = %d (err=%v)，want 5", count, err)
	} else {
		offset = next
	}
	for i := 0; i < 3; i++ { // item id、added/removed components
		if _, next, err := decodeVarIntAt(itemPacket, offset); err != nil {
			t.Fatal(err)
		} else {
			offset = next
		}
	}
	if offset != len(itemPacket)-1 || itemPacket[offset] != 0xFF {
		t.Fatalf("物品元数据结束标记位置 = %d（长度 %d）", offset, len(itemPacket))
	}

	rotationPacket := EncodeEntityMetadataVarInt(7, EntityMetadataItemFrameRotationIndex, 3)
	packetID, offset, err = DecodeVarInt(rotationPacket)
	if err != nil || packetID != PlayPacketIDEntityMetadata {
		t.Fatalf("packet id = %#x (err=%v)", packetID, err)
	}
	if _, offset, err = decodeVarIntAt(rotationPacket, offset); err != nil {
		t.Fatal(err)
	}
	if rotationPacket[offset] != EntityMetadataItemFrameRotationIndex {
		t.Fatalf("旋转元数据索引 = %d，want %d", rotationPacket[offset],
			EntityMetadataItemFrameRotationIndex)
	}
	offset++
	if dataType, next, err := decodeVarIntAt(rotationPacket, offset); err != nil || dataType != 1 {
		t.Fatalf("旋转元数据类型 = %d (err=%v)，want 1（varint）", dataType, err)
	} else {
		offset = next
	}
	if value, next, err := decodeVarIntAt(rotationPacket, offset); err != nil || value != 3 {
		t.Fatalf("旋转值 = %d (err=%v)，want 3", value, err)
	} else {
		offset = next
	}
	if offset != len(rotationPacket)-1 || rotationPacket[offset] != 0xFF {
		t.Fatalf("旋转元数据结束标记位置 = %d（长度 %d）", offset, len(rotationPacket))
	}
}

func TestEncodeEntityMetadataProfile(t *testing.T) {
	profile := []byte{0, 0, 0}
	packet := EncodeEntityMetadataProfile(7, 17, profile)
	packetID, offset, err := DecodeVarInt(packet)
	if err != nil || packetID != PlayPacketIDEntityMetadata {
		t.Fatalf("packet id = %#x (err=%v)", packetID, err)
	}
	_, offset, err = decodeVarIntAt(packet, offset)
	if err != nil {
		t.Fatal(err)
	}
	if packet[offset] != 17 {
		t.Fatalf("metadata index = %d, want 17", packet[offset])
	}
	offset++
	dataType, offset, err := decodeVarIntAt(packet, offset)
	if err != nil || dataType != EntityMetadataProfileType {
		t.Fatalf("metadata type = %d (err=%v), want %d", dataType, err, EntityMetadataProfileType)
	}
	if string(packet[offset:offset+len(profile)]) != string(profile) {
		t.Fatalf("profile payload = %x, want %x", packet[offset:], profile)
	}
}

func TestEncodeEntityMetadataOptionalBlockPos(t *testing.T) {
	pos := [3]int{-12, 70, 34}
	packet := EncodeEntityMetadataOptionalBlockPos(7, EntityMetadataEndCrystalBeamTargetIndex, &pos)
	_, offset, err := DecodeVarInt(packet)
	if err != nil {
		t.Fatal(err)
	}
	entityID, n, err := DecodeVarInt(packet[offset:])
	if err != nil || entityID != 7 {
		t.Fatalf("entity id = %d, err=%v", entityID, err)
	}
	offset += n
	if packet[offset] != EntityMetadataEndCrystalBeamTargetIndex {
		t.Fatalf("index = %d", packet[offset])
	}
	offset++
	typeID, n, err := DecodeVarInt(packet[offset:])
	if err != nil || typeID != 11 {
		t.Fatalf("type = %d, err=%v", typeID, err)
	}
	offset += n
	if packet[offset] != 1 {
		t.Fatal("optional block pos missing present flag")
	}
}

// TestEncodeEntityMetadataOptionalText 验证自定义名称的 optional component
// 布局：index、类型 6、present 字节、网络 NBT 组件。
func TestEncodeEntityMetadataOptionalText(t *testing.T) {
	component := AppendNBTString(nil, "Bessie")
	packet := EncodeEntityMetadataOptionalText(7, EntityMetadataCustomNameIndex, component)
	offset := 0
	id, n, err := DecodeVarInt(packet)
	if err != nil || id != PlayPacketIDEntityMetadata {
		t.Fatalf("packet id = %d, err=%v", id, err)
	}
	offset += n
	entity, n, err := DecodeVarInt(packet[offset:])
	if err != nil || entity != 7 {
		t.Fatalf("entity id = %d, err=%v", entity, err)
	}
	offset += n
	if packet[offset] != EntityMetadataCustomNameIndex {
		t.Fatalf("index = %d", packet[offset])
	}
	offset++
	typ, n, err := DecodeVarInt(packet[offset:])
	if err != nil || typ != EntityMetadataOptionalComponentType {
		t.Fatalf("type = %d, err=%v", typ, err)
	}
	offset += n
	if packet[offset] != 1 {
		t.Fatal("present = false")
	}
	offset++
	if _, err := SkipNBT(packet, offset); err != nil {
		t.Fatalf("component NBT: %v", err)
	}
	if packet[len(packet)-1] != 0xFF {
		t.Fatal("metadata terminator missing")
	}
}

func TestEncodeSetEntityLink(t *testing.T) {
	packet := EncodeSetEntityLink(12, 34)
	offset := 0
	id, n, err := DecodeVarInt(packet)
	if err != nil || id != PlayPacketIDSetEntityLink {
		t.Fatalf("packet id = %d, err=%v", id, err)
	}
	offset += n
	if len(packet)-offset != 8 {
		t.Fatalf("SetEntityLink payload size = %d, want 8（两个定长 int32）", len(packet)-offset)
	}
	source := int32(binary.BigEndian.Uint32(packet[offset : offset+4]))
	if source != 12 {
		t.Fatalf("source = %d, err=%v", source, err)
	}
	offset += 4
	dest := int32(binary.BigEndian.Uint32(packet[offset : offset+4]))
	if dest != 34 {
		t.Fatalf("dest = %d, err=%v", dest, err)
	}
}

// TestEncodeEntityMetadataRegistryHolder 验证注册表 Holder 元数据编码：
// 索引、序列化器类型 ID 与线上值 registryID。
func TestEncodeEntityMetadataRegistryHolder(t *testing.T) {
	packet := EncodeEntityMetadataRegistryHolder(7, EntityMetadataCowVariantIndex, EntityMetadataCowVariantType, 2)
	packetID, offset, err := DecodeVarInt(packet)
	if err != nil || packetID != PlayPacketIDEntityMetadata {
		t.Fatalf("packet id = %d (%v)", packetID, err)
	}
	if entityID, next, err := decodeVarIntAt(packet, offset); err != nil || entityID != 7 {
		t.Fatalf("entity id = %d (%v)", entityID, err)
	} else {
		offset = next
	}
	if packet[offset] != EntityMetadataCowVariantIndex {
		t.Fatalf("index = %d, want %d", packet[offset], EntityMetadataCowVariantIndex)
	}
	offset++
	if dataType, next, err := decodeVarIntAt(packet, offset); err != nil || dataType != EntityMetadataCowVariantType {
		t.Fatalf("type = %d (%v), want %d", dataType, err, EntityMetadataCowVariantType)
	} else {
		offset = next
	}
	if value, next, err := decodeVarIntAt(packet, offset); err != nil || value != 2 {
		t.Fatalf("value = %d (%v), want registryID=2", value, err)
	} else {
		offset = next
	}
	if offset != len(packet)-1 || packet[offset] != 0xFF {
		t.Fatalf("metadata terminator = %v", packet[offset:])
	}
}

func TestEncodeEntityMetadataEffectParticles(t *testing.T) {
	pkt := EncodeEntityMetadataEffectParticles(7, []int32{int32(-16711936), int32(0x26FF0000)}, true)
	if len(pkt) < 15 || pkt[len(pkt)-1] != 0xFF {
		t.Fatalf("unexpected effect particles packet len=%d tail=%#x", len(pkt), pkt[len(pkt)-1])
	}
	emptyPkt := EncodeEntityMetadataEffectParticles(7, nil, false)
	if len(emptyPkt) < 8 || emptyPkt[len(emptyPkt)-1] != 0xFF {
		t.Fatalf("unexpected empty effect particles packet len=%d", len(emptyPkt))
	}
}
