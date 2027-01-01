package item

import (
	"encoding/binary"
	"math"
	"strings"
	"testing"

	"gmcs/internal/protocol"
)

func TestSecurityR8WithEnchantmentBounds(t *testing.T) {
	s := Stack{ItemID: 1, Count: 1}
	// Negative enchantment ID must be ignored.
	if got := s.WithEnchantment(-5, 3); len(got.Enchantments) != 0 {
		t.Fatalf("expected negative enchantment ID to be ignored, got %+v", got.Enchantments)
	}
	// Cap total distinct enchantments at maxEnchantments.
	for i := int32(0); i < maxEnchantments+10; i++ {
		s = s.WithEnchantment(i, 1)
	}
	if len(s.Enchantments) != maxEnchantments {
		t.Fatalf("expected %d enchantments cap, got %d", maxEnchantments, len(s.Enchantments))
	}
	// Updating an existing enchantment at cap must still work.
	s = s.WithEnchantment(0, 5)
	if lvl := s.EnchantmentLevel(0); lvl != 5 {
		t.Fatalf("expected updated enchantment level 5, got %d", lvl)
	}
}

func TestSecurityR8AdventureNBTLimits(t *testing.T) {
	// Deeply nested TAG_Compound must terminate cleanly within depth limit.
	var deep []byte
	deep = append(deep, 0x0A)
	for i := 0; i < 100; i++ {
		deep = append(deep, 0x0A, 0x00, 0x01, 'a')
	}
	deep = append(deep, 0x01, 0x00, 0x01, 'v', 0x01)
	for i := 0; i < 101; i++ {
		deep = append(deep, 0x00)
	}
	got := parseNetworkNBTFlat(deep)
	if len(got) != 0 {
		t.Fatalf("expected deeply nested leaf beyond depth limit to be ignored, got %v", got)
	}

	// Many flat entries must be capped at maxAdventureNBTEntries.
	var many []byte
	many = append(many, 0x0A)
	for i := 0; i < maxAdventureNBTEntries+50; i++ {
		name := "k" + string(rune('a'+(i%26))) + string(rune('0'+((i/26)%10))) + string(rune('A'+((i/260)%26)))
		many = append(many, 0x01)
		many = binary.BigEndian.AppendUint16(many, uint16(len(name)))
		many = append(many, name...)
		many = append(many, 0x01)
	}
	many = append(many, 0x00)
	flat := parseNetworkNBTFlat(many)
	if len(flat) > maxAdventureNBTEntries {
		t.Fatalf("expected at most %d NBT entries, got %d", maxAdventureNBTEntries, len(flat))
	}
}

func TestSecurityR8AdventureStringLimits(t *testing.T) {
	oversized := strings.Repeat("x", maxAdventureStringLen+1)

	// BlockStateProperties payload with oversized key.
	var payload []byte
	payload = protocol.AppendVarInt(payload, 1)
	payload = protocol.AppendString(payload, oversized)
	payload = protocol.AppendString(payload, "true")
	if _, ok := parseBlockStatePropertiesPayload(payload); ok {
		t.Fatal("expected oversized block_state key to be rejected")
	}

	// BlockStateProperties payload with oversized value.
	payload = nil
	payload = protocol.AppendVarInt(payload, 1)
	payload = protocol.AppendString(payload, "lit")
	payload = protocol.AppendString(payload, oversized)
	if _, ok := parseBlockStatePropertiesPayload(payload); ok {
		t.Fatal("expected oversized block_state value to be rejected")
	}

	// HolderSet tag with oversized name.
	payload = nil
	payload = protocol.AppendVarInt(payload, 0) // tag mode
	payload = protocol.AppendString(payload, oversized)
	if _, _, _, _, ok := parseHolderSet(payload, 0); ok {
		t.Fatal("expected oversized HolderSet tag to be rejected")
	}
}

func TestSecurityR8WeaponComponentValidation(t *testing.T) {
	base := Stack{ItemID: 1, Count: 1}
	// Inverted AttackRange must be rejected by WithAttackRange.
	s := base.WithAttackRange(AttackRange{
		MinRange:         5,
		MaxRange:         2,
		MinCreativeRange: 1,
		MaxCreativeRange: 4,
		HitboxMargin:     0.2,
		MobFactor:        1,
	})
	if _, present, _ := s.AttackRange(); present {
		t.Fatal("expected inverted AttackRange to be rejected by WithAttackRange")
	}

	// Inverted AttackRange in raw payload must fail decoding.
	var raw []byte
	raw = appendFloat32BE(raw, 4) // min > max
	raw = appendFloat32BE(raw, 2)
	raw = appendFloat32BE(raw, 1)
	raw = appendFloat32BE(raw, 4)
	raw = appendFloat32BE(raw, 0.2)
	raw = appendFloat32BE(raw, 1)
	s = base.WithComponent(ComponentAttackRange, raw)
	if _, present, ok := s.AttackRange(); !present || ok {
		t.Fatalf("expected inverted raw AttackRange to fail parsing, present=%v ok=%v", present, ok)
	}

	// Inline sound event with oversized name must fail.
	var soundBuf []byte
	soundBuf = append(soundBuf, 1) // present
	soundBuf = protocol.AppendVarInt(soundBuf, 0)
	soundBuf = protocol.AppendString(soundBuf, strings.Repeat("a", maxSoundEventNameLen+1))
	soundBuf = append(soundBuf, 0)
	if _, _, ok := readOptionalSoundEvent(soundBuf, 0); ok {
		t.Fatal("expected oversized inline sound event name to be rejected")
	}

	// Inline sound event with negative fixed_range must fail.
	soundBuf = nil
	soundBuf = append(soundBuf, 1)
	soundBuf = protocol.AppendVarInt(soundBuf, 0)
	soundBuf = protocol.AppendString(soundBuf, "minecraft:test")
	soundBuf = append(soundBuf, 1)
	soundBuf = appendFloat32BE(soundBuf, -1.0)
	if _, _, ok := readOptionalSoundEvent(soundBuf, 0); ok {
		t.Fatal("expected negative fixed_range to be rejected")
	}

	// NaN fixed_range must fail.
	soundBuf = nil
	soundBuf = append(soundBuf, 1)
	soundBuf = protocol.AppendVarInt(soundBuf, 0)
	soundBuf = protocol.AppendString(soundBuf, "minecraft:test")
	soundBuf = append(soundBuf, 1)
	soundBuf = appendFloat32BE(soundBuf, float32(math.NaN()))
	if _, _, ok := readOptionalSoundEvent(soundBuf, 0); ok {
		t.Fatal("expected NaN fixed_range to be rejected")
	}
}

func TestSecurityR8ProfileSkinPatchLimit(t *testing.T) {
	var payload []byte
	payload = protocol.AppendBool(payload, false) // partial profile
	payload = protocol.AppendBool(payload, false) // no name
	payload = protocol.AppendBool(payload, false) // no uuid
	payload = protocol.AppendVarInt(payload, 0)   // 0 properties
	// PlayerSkin.Patch: first optional present with oversized string.
	payload = protocol.AppendBool(payload, true)
	payload = protocol.AppendString(payload, strings.Repeat("s", 300))
	payload = append(payload, 0, 0, 0)
	if _, ok := ParseProfilePayload(payload); ok {
		t.Fatal("expected oversized PlayerSkin.Patch ResourceLocation to be rejected")
	}
}
