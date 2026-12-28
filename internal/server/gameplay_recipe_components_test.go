//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"encoding/json"
	"testing"

	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
)

// TestRecipeResultComponentsApplyAndRoundTrip 验证解析后的常见配方结果组件
// 能正确合并/写入产物堆栈，并通过网络槽位编码与解码往返保持一致。
func TestRecipeResultComponentsApplyAndRoundTrip(t *testing.T) {
	raw := json.RawMessage(`{
		"minecraft:custom_name": {"text": "Forged Blade"},
		"minecraft:damage": 5,
		"minecraft:repair_cost": 2,
		"minecraft:potion_contents": {"potion": "minecraft:healing"},
		"minecraft:dyed_color": {"rgb": 11141120},
		"minecraft:ominous_bottle_amplifier": 3,
		"minecraft:trim": {"material": "minecraft:gold", "pattern": "minecraft:sentry"},
		"minecraft:enchantments": {"minecraft:sharpness": 4, "minecraft:unbreaking": 3},
		"minecraft:suspicious_stew_effects": [{"id": "minecraft:night_vision", "duration": 120}]
	}`)
	comp, err := registry.ParseRecipeResultComponents(raw)
	if err != nil {
		t.Fatalf("ParseRecipeResultComponents: %v", err)
	}

	swordID, ok := registry.ItemIDs["minecraft:diamond_sword"]
	if !ok {
		t.Fatal("missing diamond_sword item id")
	}
	base := item.Stack{ItemID: swordID, Count: 1}
	got := applyRecipeResultComponents(base, comp)

	if got.CustomName != "Forged Blade" || got.Damage != 5 || got.RepairCost != 2 {
		t.Fatalf("basic fields mismatch: %+v", got)
	}
	wantPotion, _ := registry.PotionIDByName("minecraft:healing")
	if got.PotionID != wantPotion+1 {
		t.Fatalf("PotionID = %d, want %d", got.PotionID, wantPotion+1)
	}
	if color, ok := got.DyedColor(); !ok || color != 11141120 {
		t.Fatalf("DyedColor = (%d, %v), want (11141120, true)", color, ok)
	}
	if amp, ok := got.OminousBottleAmplifier(); !ok || amp != 3 {
		t.Fatalf("OminousBottleAmplifier = (%d, %v), want (3, true)", amp, ok)
	}
	if got.TrimMaterial != "minecraft:gold" || got.TrimPattern != "minecraft:sentry" {
		t.Fatalf("Trim = %s/%s", got.TrimMaterial, got.TrimPattern)
	}
	if len(got.Enchantments) != 2 {
		t.Fatalf("Enchantments count = %d, want 2", len(got.Enchantments))
	}
	stew, ok := got.SuspiciousStewEffects()
	if !ok || len(stew) != 1 || stew[0].Duration != 120 {
		t.Fatalf("SuspiciousStewEffects = (%+v, %v)", stew, ok)
	}

	// 网络槽位编码：确认 count、itemID 与 9 个新增组件全部写入且能被协议层解析。
	encoded := got.AppendSlot(nil)
	count, off, err := protocol.DecodeVarInt(encoded)
	if err != nil || count != 1 {
		t.Fatalf("slot count = %d (err=%v)", count, err)
	}
	id, sz, err := protocol.DecodeVarInt(encoded[off:])
	if err != nil || id != swordID {
		t.Fatalf("slot itemID = %d (err=%v)", id, err)
	}
	off += sz
	addedCount, _, err := protocol.DecodeVarInt(encoded[off:])
	if err != nil || addedCount != 9 {
		t.Fatalf("slot added component count = %d, want 9 (err=%v)", addedCount, err)
	}

	// 合并语义：保留源物品已有但未被配方结果组件覆盖的字段（兼容 transmute）。
	inherited := item.Stack{ItemID: swordID, Count: 1, CustomName: "Kept Name"}
	partialComp, err := registry.ParseRecipeResultComponents(json.RawMessage(`{"minecraft:damage": 9}`))
	if err != nil {
		t.Fatal(err)
	}
	merged := applyRecipeResultComponents(inherited, partialComp)
	if merged.CustomName != "Kept Name" || merged.Damage != 9 {
		t.Fatalf("merge failed: got %+v", merged)
	}
}
