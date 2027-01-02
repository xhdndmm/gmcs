package protocol

import (
	"math"
	"strings"
	"testing"
)

func TestR15UpdateAttributesSanitizesFloats(t *testing.T) {
	pkt := EncodeUpdateAttributes(1, []AttributeSnapshot{
		{
			AttributeID: AttributeRegistryMaxHealth,
			Base:        math.NaN(),
			Modifiers: []AttributeModifierSnapshot{
				{ID: "minecraft:test", Amount: math.Inf(1), Operation: AttributeOperationAddValue},
				{ID: "minecraft:neg", Amount: math.Inf(-1), Operation: AttributeOperationAddValue},
			},
		},
	})
	pid, off, err := DecodeVarInt(pkt)
	if err != nil || pid != PlayPacketIDUpdateAttributes {
		t.Fatalf("unexpected header: pid=%d err=%v", pid, err)
	}
	if _, off, err = decodeVarIntAt(pkt, off); err != nil {
		t.Fatalf("decode entityID: %v", err)
	}
	if _, off, err = decodeVarIntAt(pkt, off); err != nil {
		t.Fatalf("decode attr count: %v", err)
	}
	if _, off, err = decodeVarIntAt(pkt, off); err != nil {
		t.Fatalf("decode attr id: %v", err)
	}
	base, off, err := DecodeFloat64(pkt, off)
	if err != nil || base != 0 {
		t.Fatalf("expected sanitized base 0, got %v err=%v", base, err)
	}
	modCount, off, err := decodeVarIntAt(pkt, off)
	if err != nil || modCount != 2 {
		t.Fatalf("expected 2 modifiers, got %d err=%v", modCount, err)
	}
	for i := 0; i < 2; i++ {
		if _, off, err = readStringAt(pkt, off); err != nil {
			t.Fatalf("decode mod id[%d]: %v", i, err)
		}
		amt, next, err := DecodeFloat64(pkt, off)
		if err != nil || amt != 0 {
			t.Fatalf("expected sanitized mod amount[%d] 0, got %v err=%v", i, amt, err)
		}
		if _, off, err = decodeVarIntAt(pkt, next); err != nil {
			t.Fatalf("decode mod op[%d]: %v", i, err)
		}
	}
}

func TestR15BossBarClampNaN(t *testing.T) {
	if got := clampBossBarHealth(float32(math.NaN())); got != 0 {
		t.Fatalf("expected NaN clamped to 0, got %v", got)
	}
	if got := clampBossBarHealth(float32(math.Inf(-1))); got != 0 {
		t.Fatalf("expected -Inf clamped to 0, got %v", got)
	}
	if got := clampBossBarHealth(float32(math.Inf(1))); got != 1 {
		t.Fatalf("expected +Inf clamped to 1, got %v", got)
	}
	if got := clampBossBarHealth(0.5); got != 0.5 {
		t.Fatalf("expected 0.5 unchanged, got %v", got)
	}
}

func TestR15WorldBorderSanitizesFloatsAndLerpTime(t *testing.T) {
	center := EncodeSetBorderCenter(math.NaN(), math.Inf(1))
	pid, off, err := DecodeVarInt(center)
	if err != nil || pid != PlayPacketIDSetBorderCenter {
		t.Fatalf("unexpected border center pid=%d err=%v", pid, err)
	}
	for i := 0; i < 2; i++ {
		v, next, err := DecodeFloat64(center, off)
		if err != nil || v != 0 {
			t.Fatalf("expected sanitized center[%d]=0, got %v err=%v", i, v, err)
		}
		off = next
	}

	lerp := EncodeSetBorderLerpSize(math.Inf(-1), math.NaN(), 500)
	pid, off, err = DecodeVarInt(lerp)
	if err != nil || pid != PlayPacketIDSetBorderLerpSize {
		t.Fatalf("unexpected border lerp pid=%d err=%v", pid, err)
	}
	for i := 0; i < 2; i++ {
		v, next, err := DecodeFloat64(lerp, off)
		if err != nil || v != 0 {
			t.Fatalf("expected sanitized lerp size[%d]=0, got %v err=%v", i, v, err)
		}
		off = next
	}

	size := EncodeSetBorderSize(math.Inf(1))
	pid, off, err = DecodeVarInt(size)
	if err != nil || pid != PlayPacketIDSetBorderSize {
		t.Fatalf("unexpected border size pid=%d err=%v", pid, err)
	}
	if v, _, err := DecodeFloat64(size, off); err != nil || v != 0 {
		t.Fatalf("expected sanitized size=0, got %v err=%v", v, err)
	}
}

func TestR15ExplosionAndParticlesSanitization(t *testing.T) {
	exp := EncodeExplosion(math.NaN(), math.Inf(1), math.Inf(-1), float32(math.NaN()), -5, ParticleExplosion)
	_, off, err := DecodeVarInt(exp)
	if err != nil {
		t.Fatalf("decode explosion pid: %v", err)
	}
	for i := 0; i < 3; i++ {
		v, next, err := DecodeFloat64(exp, off)
		if err != nil || v != 0 {
			t.Fatalf("expected sanitized explosion coord[%d]=0, got %v err=%v", i, v, err)
		}
		off = next
	}
	radius, off, err := DecodeFloat32(exp, off)
	if err != nil || radius != 0 {
		t.Fatalf("expected sanitized radius=0, got %v err=%v", radius, err)
	}
	blocks, _, err := DecodeInt32(exp, off)
	if err != nil || blocks != 0 {
		t.Fatalf("expected clamped blockCount=0, got %d err=%v", blocks, err)
	}

	pt := EncodeLevelParticles(math.NaN(), math.Inf(1), 0, float32(math.NaN()), float32(math.Inf(1)), float32(math.Inf(-1)), float32(math.NaN()), -3, 1, false)
	_, off, err = DecodeVarInt(pt)
	if err != nil {
		t.Fatalf("decode particle pid: %v", err)
	}
	off += 2 // force, alwaysShow
	for i := 0; i < 3; i++ {
		v, next, err := DecodeFloat64(pt, off)
		if err != nil || v != 0 {
			t.Fatalf("expected sanitized particle coord[%d]=0, got %v err=%v", i, v, err)
		}
		off = next
	}
	for i := 0; i < 4; i++ {
		v, next, err := DecodeFloat32(pt, off)
		if err != nil || v != 0 {
			t.Fatalf("expected sanitized particle float[%d]=0, got %v err=%v", i, v, err)
		}
		off = next
	}
	count, _, err := DecodeInt32(pt, off)
	if err != nil || count != 0 {
		t.Fatalf("expected clamped particle count=0, got %d err=%v", count, err)
	}
}

func TestR15SetEquipmentFiltersOutOfRangeSlots(t *testing.T) {
	entries := []EquipmentSlotEntry{
		{Slot: EquipmentMainHand, Data: []byte{0x00}},
		{Slot: 0x80 | EquipmentHead, Data: []byte{0x00}},
		{Slot: EquipmentSlotCount + 1, Data: []byte{0x00}},
	}
	pkt := EncodeSetEquipment(7, entries)
	if entries[1].Slot != (0x80 | EquipmentHead) {
		t.Fatal("EncodeSetEquipment mutated caller slice")
	}
	_, off, err := DecodeVarInt(pkt)
	if err != nil {
		t.Fatalf("decode pid: %v", err)
	}
	_, off, err = decodeVarIntAt(pkt, off)
	if err != nil {
		t.Fatalf("decode entityID: %v", err)
	}
	// Only EquipmentMainHand should remain, without 0x80 continuation bit.
	if pkt[off] != EquipmentMainHand {
		t.Fatalf("expected single valid slot %d without continuation bit, got %#x", EquipmentMainHand, pkt[off])
	}
}

func TestR15MapItemDataInvalidPatchEmitsNoPatch(t *testing.T) {
	badPatch := &MapPatch{Columns: 2, Rows: 2, X: 0, Z: 0, Colors: []byte{1, 2, 3}}
	pkt := EncodeMapItemData(1, 0, false, nil, badPatch)
	if pkt[len(pkt)-1] != 0 {
		t.Fatalf("expected no-patch sentinel 0 for mismatched colors length, got %#x", pkt[len(pkt)-1])
	}
	zeroPatch := &MapPatch{Columns: 0, Rows: 2, X: 0, Z: 0, Colors: nil}
	pkt = EncodeMapItemData(1, 0, false, nil, zeroPatch)
	if pkt[len(pkt)-1] != 0 {
		t.Fatalf("expected no-patch sentinel 0 for zero columns, got %#x", pkt[len(pkt)-1])
	}
}

func TestR15PistonProgressSanitizeAndStringCap(t *testing.T) {
	pkt := EncodeMovingPistonBlockEntity(0, 64, 0, "up", "minecraft:stone", nil, float32(math.NaN()), true, false)
	needle := append([]byte{0x05, 0x00, byte(len("progress"))}, []byte("progress")...)
	idx := strings.Index(string(pkt), string(needle))
	if idx < 0 {
		t.Fatal("progress tag not found in piston packet")
	}
	val, _, err := DecodeFloat32(pkt, idx+len(needle))
	if err != nil || val != 0 {
		t.Fatalf("expected sanitized piston progress=0, got %v err=%v", val, err)
	}

	huge := strings.Repeat("a", math.MaxUint16+10)
	out := appendNamedString(nil, "k", huge)
	// tag(1) + nameLen(2) + name(1) + valLen(2) + MaxUint16
	if len(out) != 1+2+1+2+math.MaxUint16 {
		t.Fatalf("expected capped NBT string length %d, got %d", 1+2+1+2+math.MaxUint16, len(out))
	}
}

func TestR15ServerboundNegativeIDsRejected(t *testing.T) {
	build := func(id int32, payload []byte) []byte {
		return append(AppendVarInt(nil, id), payload...)
	}

	qbn := build(PlayServerboundPacketIDQueryBlockNBT, AppendInt64(AppendVarInt(nil, -1), PackPosition(0, 64, 0)))
	if _, _, _, _, err := ParseQueryBlockNBT(qbn); err == nil {
		t.Fatal("expected negative transactionID to fail ParseQueryBlockNBT")
	}

	sssSlot := build(PlayServerboundPacketIDSetSlotState, AppendBool(AppendVarInt(AppendVarInt(nil, -1), 0), true))
	if _, _, _, err := ParseSetSlotState(sssSlot); err == nil {
		t.Fatal("expected negative slotID to fail ParseSetSlotState")
	}
	sssWin := build(PlayServerboundPacketIDSetSlotState, AppendBool(AppendVarInt(AppendVarInt(nil, 0), -1), true))
	if _, _, _, err := ParseSetSlotState(sssWin); err == nil {
		t.Fatal("expected negative windowID to fail ParseSetSlotState")
	}

	qenTx := build(PlayServerboundPacketIDQueryEntityNBT, AppendVarInt(AppendVarInt(nil, -1), 1))
	if _, _, err := ParseQueryEntityNBT(qenTx); err == nil {
		t.Fatal("expected negative transactionID to fail ParseQueryEntityNBT")
	}
	qenID := build(PlayServerboundPacketIDQueryEntityNBT, AppendVarInt(AppendVarInt(nil, 1), -1))
	if _, _, err := ParseQueryEntityNBT(qenID); err == nil {
		t.Fatal("expected negative entityID to fail ParseQueryEntityNBT")
	}

	pie := build(PlayServerboundPacketIDPickItemFromEntity, AppendBool(AppendVarInt(nil, -1), false))
	if _, _, err := ParsePickItemFromEntity(pie); err == nil {
		t.Fatal("expected negative entityID to fail ParsePickItemFromEntity")
	}

	st := build(PlayServerboundPacketIDSelectTrade, AppendVarInt(nil, -1))
	if _, err := ParseSelectTrade(st); err == nil {
		t.Fatal("expected negative trade index to fail ParseSelectTrade")
	}
}

func TestR15WaypointSanitizeAndStrictDecode(t *testing.T) {
	wp := TrackedWaypoint{
		Type:    WaypointTypeAzimuth,
		Azimuth: float32(math.NaN()),
	}
	encoded := EncodeTrackedWaypoint(WaypointOpTrack, wp)
	op, decoded, err := DecodeTrackedWaypoint(encoded)
	if err != nil {
		t.Fatalf("DecodeTrackedWaypoint valid sanitized packet failed: %v", err)
	}
	if op != WaypointOpTrack || decoded.Azimuth != 0 {
		t.Fatalf("expected op=%d azimuth=0, got op=%d azimuth=%v", WaypointOpTrack, op, decoded.Azimuth)
	}

	// Trailing byte rejected.
	if _, _, err := DecodeTrackedWaypoint(append(append([]byte(nil), encoded...), 0x00)); err == nil {
		t.Fatal("expected trailing byte to be rejected")
	}

	// Non-finite azimuth rejected on decode.
	badAz := append([]byte(nil), encoded...)
	copy(badAz[len(badAz)-4:], AppendFloat32(nil, float32(math.Inf(1))))
	if _, _, err := DecodeTrackedWaypoint(badAz); err == nil {
		t.Fatal("expected Inf azimuth to be rejected")
	}

	// Unknown operation rejected.
	badOp := AppendVarInt(nil, int32(PlayPacketIDTrackedWaypoint))
	badOp = AppendVarInt(badOp, 99)
	badOp = append(badOp, encoded[2:]...)
	if _, _, err := DecodeTrackedWaypoint(badOp); err == nil {
		t.Fatal("expected unknown waypoint operation to be rejected")
	}

	// Non-canonical bool byte rejected.
	_, idLen, _ := DecodeVarInt(encoded)
	_, opLen, _ := DecodeVarInt(encoded[idLen:])
	badBool := append([]byte(nil), encoded...)
	badBool[idLen+opLen] = 0x02
	if _, _, err := DecodeTrackedWaypoint(badBool); err == nil {
		t.Fatal("expected non-0/1 bool byte to be rejected")
	}
}
