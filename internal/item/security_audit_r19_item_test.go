package item

import (
	"testing"
	"unicode/utf8"

	"gmcs/internal/protocol"
)

func TestR19ReadStringAndPlainNBTRejectInvalidUTF8(t *testing.T) {
	invalid := []byte{2, 0xff, 0xfe}
	if _, _, err := readString(invalid, 0); err == nil {
		t.Fatal("expected readString to reject invalid UTF-8")
	}

	invalidNBT := []byte{0x08, 0x00, 0x02, 0xff, 0xfe}
	if _, ok := readPlainNBTString(invalidNBT); ok {
		t.Fatal("expected readPlainNBTString to reject invalid UTF-8")
	}

	validNBT := protocol.AppendNBTString(nil, "你好")
	got, ok := readPlainNBTString(validNBT)
	if !ok || got != "你好" {
		t.Fatalf("readPlainNBTString = (%q, %v), want (\"你好\", true)", got, ok)
	}
}

func TestR19ProfileControlCharsAndUTF8Truncation(t *testing.T) {
	// Multi-byte UTF-8 name must not be cut mid-rune.
	name := "你好世界你好世界" // 8 runes = 24 bytes
	payload := AppendProfilePayload(nil, PlayerProfile{Name: name})
	parsed, ok := ParseProfilePayload(payload)
	if !ok {
		t.Fatal("expected UTF-8 truncated profile payload to parse cleanly")
	}
	if !utf8.ValidString(parsed.Name) || len(parsed.Name) > 16 {
		t.Fatalf("invalid truncated profile name %q (len=%d)", parsed.Name, len(parsed.Name))
	}

	// Control characters / NUL bytes in profile name must be rejected.
	var badName []byte
	badName = protocol.AppendBool(badName, false) // partial
	badName = protocol.AppendBool(badName, true)  // has name
	badName = protocol.AppendString(badName, "Steve\x00")
	badName = protocol.AppendBool(badName, false) // no uuid
	badName = protocol.AppendVarInt(badName, 0)   // 0 props
	badName = append(badName, 0, 0, 0, 0)         // skin patch
	if _, ok := ParseProfilePayload(badName); ok {
		t.Fatal("expected ParseProfilePayload to reject NUL byte in name")
	}

	// Control characters in property value must be rejected.
	var badProp []byte
	badProp = protocol.AppendBool(badProp, false) // partial
	badProp = protocol.AppendBool(badProp, false) // no name
	badProp = protocol.AppendBool(badProp, false) // no uuid
	badProp = protocol.AppendVarInt(badProp, 1)   // 1 prop
	badProp = protocol.AppendString(badProp, "textures")
	badProp = protocol.AppendString(badProp, "abc\ndef")
	badProp = protocol.AppendBool(badProp, false) // unsigned
	badProp = append(badProp, 0, 0, 0, 0)
	if _, ok := ParseProfilePayload(badProp); ok {
		t.Fatal("expected ParseProfilePayload to reject control char in property value")
	}

	// Control characters in PlayerSkin.Patch resource location must be rejected.
	var badPatch []byte
	badPatch = protocol.AppendBool(badPatch, false)
	badPatch = protocol.AppendBool(badPatch, false)
	badPatch = protocol.AppendBool(badPatch, false)
	badPatch = protocol.AppendVarInt(badPatch, 0)
	badPatch = protocol.AppendBool(badPatch, true)
	badPatch = protocol.AppendString(badPatch, "minecraft:skin\x00")
	badPatch = append(badPatch, 0, 0, 0)
	if _, ok := ParseProfilePayload(badPatch); ok {
		t.Fatal("expected ParseProfilePayload to reject control char in skin patch")
	}

	// Truncated property count must fail cleanly before allocating.
	var truncProps []byte
	truncProps = protocol.AppendBool(truncProps, false)
	truncProps = protocol.AppendBool(truncProps, false)
	truncProps = protocol.AppendBool(truncProps, false)
	truncProps = protocol.AppendVarInt(truncProps, 16)
	if _, ok := ParseProfilePayload(truncProps); ok {
		t.Fatal("expected ParseProfilePayload to reject truncated property list")
	}
}

func TestR19TruncatedComponentCountsRejected(t *testing.T) {
	base := Stack{ItemID: 1, Count: 1}

	if _, ok := base.WithComponent(ComponentBannerPatterns, protocol.AppendVarInt(nil, 64)).BannerLayers(); ok {
		t.Fatal("expected truncated BannerLayers to fail")
	}
	if _, ok := base.WithComponent(ComponentWritableBookContent, protocol.AppendVarInt(nil, 100)).WritableBookPages(); ok {
		t.Fatal("expected truncated WritableBookPages to fail")
	}
	if _, ok := base.WithComponent(ComponentSuspiciousStewEffect, protocol.AppendVarInt(nil, 64)).SuspiciousStewEffects(); ok {
		t.Fatal("expected truncated SuspiciousStewEffects to fail")
	}
	fw := append(protocol.AppendVarInt(nil, 1), protocol.AppendVarInt(nil, 256)...)
	if _, ok := base.WithComponent(ComponentFireworks, fw).Fireworks(); ok {
		t.Fatal("expected truncated Fireworks to fail")
	}
	if _, ok := readEnchantmentEntries(protocol.AppendVarInt(nil, 256)); ok {
		t.Fatal("expected truncated readEnchantmentEntries to fail")
	}
	if _, ok := readContainerContents(protocol.AppendVarInt(nil, 256), 0); ok {
		t.Fatal("expected truncated readContainerContents to fail")
	}
	if _, ok := readBundleContents(protocol.AppendVarInt(nil, 64), 0); ok {
		t.Fatal("expected truncated readBundleContents to fail")
	}
}

func TestR19ComponentEncodersEnforceBounds(t *testing.T) {
	base := Stack{ItemID: 1, Count: 1}

	overContainer := make([]Stack, maxContainerSlots+1)
	overContainer[0] = Stack{ItemID: 1, Count: 1}
	if _, exists := base.WithContainerContents(overContainer).Component(ComponentContainer); exists {
		t.Fatal("expected WithContainerContents to reject > maxContainerSlots")
	}
	if _, exists := base.WithChargedProjectiles(overContainer).Component(ComponentChargedProjectiles); exists {
		t.Fatal("expected WithChargedProjectiles to reject > maxContainerSlots")
	}

	overBundle := make([]Stack, maxBundleEntries+1)
	overBundle[0] = Stack{ItemID: 1, Count: 1}
	if _, exists := base.WithBundleContents(overBundle).Component(ComponentBundleContents); exists {
		t.Fatal("expected WithBundleContents to reject > maxBundleEntries")
	}

	if _, exists := base.WithFireworks(FireworkRocket{Flight: -1}).Component(ComponentFireworks); exists {
		t.Fatal("expected WithFireworks to reject negative Flight")
	}

	tooManyColors := make([]int32, 300)
	fwStack := base.WithFireworkExplosion(FireworkExplosion{Shape: 0, Colors: tooManyColors, FadeColors: tooManyColors})
	parsed, ok := fwStack.FireworkExplosionComponent()
	if !ok {
		t.Fatal("expected capped WithFireworkExplosion to parse cleanly")
	}
	if len(parsed.Colors) != 256 || len(parsed.FadeColors) != 256 {
		t.Fatalf("expected colors capped at 256, got %d / %d", len(parsed.Colors), len(parsed.FadeColors))
	}
}
