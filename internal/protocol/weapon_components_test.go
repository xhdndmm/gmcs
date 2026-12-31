//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package protocol

import (
	"encoding/binary"
	"math"
	"testing"
)

func floatBytes(v float32) []byte {
	var b [4]byte
	binary.BigEndian.PutUint32(b[:], math.Float32bits(v))
	return b[:]
}

func TestDecodeWeaponDataComponents(t *testing.T) {
	// 1. minecraft:use_effects (5): bool + bool + float32
	useEffects := append([]byte{0, 0}, floatBytes(1.0)...)
	if end, err := decodeComponentPayload(useEffects, 0, componentUseEffects); err != nil || end != len(useEffects) {
		t.Fatalf("use_effects decode = (%d, %v), want (%d, nil)", end, err, len(useEffects))
	}
	if _, err := decodeComponentPayload([]byte{2, 0, 0, 0, 0, 0}, 0, componentUseEffects); err == nil {
		t.Fatal("use_effects should reject invalid bool")
	}

	// 2. minecraft:minimum_attack_charge (7): float32
	minCharge := floatBytes(1.0)
	if end, err := decodeComponentPayload(minCharge, 0, componentMinimumAttackCharge); err != nil || end != 4 {
		t.Fatalf("minimum_attack_charge decode = (%d, %v), want (4, nil)", end, err)
	}
	if _, err := decodeComponentPayload([]byte{0, 0}, 0, componentMinimumAttackCharge); err == nil {
		t.Fatal("minimum_attack_charge should reject truncated payload")
	}

	// 3. minecraft:damage_type (8): EitherHolder<DamageType>
	dmgHolder := append([]byte{1}, AppendVarInt(nil, 10)...)
	if end, err := decodeComponentPayload(dmgHolder, 0, componentDamageType); err != nil || end != len(dmgHolder) {
		t.Fatalf("damage_type holder decode = (%d, %v), want (%d, nil)", end, err, len(dmgHolder))
	}
	dmgKey := append([]byte{0}, AppendString(nil, "minecraft:spear")...)
	if end, err := decodeComponentPayload(dmgKey, 0, componentDamageType); err != nil || end != len(dmgKey) {
		t.Fatalf("damage_type key decode = (%d, %v), want (%d, nil)", end, err, len(dmgKey))
	}

	// 4. minecraft:attack_range (30): 6 float32s
	var attackRange []byte
	for _, v := range []float32{2.0, 4.5, 2.0, 4.5, 0.125, 0.5} {
		attackRange = append(attackRange, floatBytes(v)...)
	}
	if end, err := decodeComponentPayload(attackRange, 0, componentAttackRange); err != nil || end != 24 {
		t.Fatalf("attack_range decode = (%d, %v), want (24, nil)", end, err)
	}
	if _, err := decodeComponentPayload(attackRange[:20], 0, componentAttackRange); err == nil {
		t.Fatal("attack_range should reject truncated payload")
	}

	// 5. minecraft:piercing_weapon (38): bool + bool + opt sound + opt sound
	piercing := []byte{1, 0, 1}
	piercing = AppendVarInt(piercing, 5)
	piercing = append(piercing, 0)
	if end, err := decodeComponentPayload(piercing, 0, componentPiercingWeapon); err != nil || end != len(piercing) {
		t.Fatalf("piercing_weapon decode = (%d, %v), want (%d, nil)", end, err, len(piercing))
	}

	// 6. minecraft:kinetic_weapon (39)
	kinetic := AppendVarInt(nil, 10)
	kinetic = AppendVarInt(kinetic, 12)
	// dismount condition present
	kinetic = append(kinetic, 1)
	kinetic = AppendVarInt(kinetic, 70)
	kinetic = append(kinetic, floatBytes(8.0)...)
	kinetic = append(kinetic, floatBytes(0.0)...)
	// knockback condition absent
	kinetic = append(kinetic, 0)
	// damage condition present
	kinetic = append(kinetic, 1)
	kinetic = AppendVarInt(kinetic, 185)
	kinetic = append(kinetic, floatBytes(0.0)...)
	kinetic = append(kinetic, floatBytes(4.6)...)
	// forward_movement + damage_multiplier + opt sound + opt hit_sound
	kinetic = append(kinetic, floatBytes(0.38)...)
	kinetic = append(kinetic, floatBytes(0.95)...)
	kinetic = append(kinetic, 0, 0)
	if end, err := decodeComponentPayload(kinetic, 0, componentKineticWeapon); err != nil || end != len(kinetic) {
		t.Fatalf("kinetic_weapon decode = (%d, %v), want (%d, nil)", end, err, len(kinetic))
	}

	// 7. minecraft:swing_animation (40): VarInt type + VarInt duration
	swing := AppendVarInt(nil, 2)
	swing = AppendVarInt(swing, 19)
	if end, err := decodeComponentPayload(swing, 0, componentSwingAnimation); err != nil || end != len(swing) {
		t.Fatalf("swing_animation decode = (%d, %v), want (%d, nil)", end, err, len(swing))
	}
}
