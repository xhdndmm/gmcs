//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"encoding/json"
	"testing"

	"gmcs/internal/item"
	"gmcs/internal/registry"
)

func BenchmarkOptR809_DataFormatAndLookup(b *testing.B) {
	var uid [16]byte
	for i := range uid {
		uid[i] = byte(i + 1)
	}
	m := &mob{
		ID:                42,
		UUID:              uid,
		Kind:              mobArmorStand,
		Health:            20,
		CustomName:        "Guard",
		CustomNameVisible: true,
		FireTicks:         10,
		AirTicks:          300,
		ArmorStandFlags:   armorStandFlagShowArms | armorStandFlagSmall,
		ArmorStandPose:    [6][3]float32{{1, 2, 3}, {4, 5, 6}},
	}
	entity := commandEntity{
		kind:     commandEntityMob,
		id:       m.ID,
		uuid:     uid,
		typeName: "minecraft:armor_stand",
		x:        10.5,
		y:        64.0,
		z:        -20.25,
		mob:      m,
	}
	diamondID, _ := registry.ItemID("minecraft:diamond_sword")
	stack := item.Stack{
		ItemID:       diamondID,
		Count:        1,
		Damage:       5,
		RepairCost:   2,
		CustomName:   "Excalibur",
		TrimPattern:  "minecraft:coast",
		TrimMaterial: "minecraft:gold",
	}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		data := commandEntityDataBase(entity)
		_ = data.full()
		_, _, _ = commandDataLookupPath(data, "Pose.Head[0]")
		_ = formatCommandItemStack(stack)
	}
}

func BenchmarkOptR809_NestedSNBT(b *testing.B) {
	raw := `{profile:{name:"Alex",properties:[{name:"textures",value:"abc"}]},meta:{a:1,b:2,c:3}}`
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := mutateSNBTValue(raw, -1, "profile.properties[0].value", `"xyz"`, "set", 0); err != nil {
			b.Fatal(err)
		}
		if _, err := mutateSNBTValue(raw, -1, "meta", `{b:20,d:4}`, "merge", 0); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkOptR809_MacroWithStorage(b *testing.B) {
	s := &Server{
		dataStorage: map[string]map[string]any{
			"minecraft:bench": {
				"nested": map[string]any{
					"name":   "steve",
					"count":  int64(42),
					"ratio":  float64(1.5),
					"flag":   true,
					"extra":  map[string]any{"x": int64(1), "y": int64(2), "z": int64(3)},
					"values": []any{int64(1), int64(2), int64(3), int64(4)},
				},
			},
		},
	}
	args := []string{"storage", "minecraft:bench", "nested"}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, _, _, err := s.resolveFunctionWithSource(nil, commandSource{}, "minecraft:test", args); err != nil {
			b.Fatal(err)
		}
		_ = normalizeSNBTValueForMacro(`"hello world"`)
		_ = normalizeSNBTValueForMacro("minecraft:stone")
		_ = normalizeSNBTValueForMacro("123b")
	}
}

func BenchmarkOptR809_AdvancementPacket(b *testing.B) {
	entries := make([]advancementPacketEntry, 0, 12)
	for i := 0; i < 12; i++ {
		adv := &advancement{
			ID:     "minecraft:story/bench_" + string(rune('a'+i)),
			Parent: "minecraft:story/root",
			Display: &advancementDisplay{
				Title:       json.RawMessage(`{"text":"Bench Title"}`),
				Description: json.RawMessage(`{"text":"Bench Description"}`),
				Icon:        advancementIcon{Item: "minecraft:diamond", Count: 1},
				Frame:       advancementFrameTask,
				ShowToast:   true,
			},
			Criteria: map[string]advancementCriterion{
				"first": {Trigger: "minecraft:tick"},
			},
			Requirements: advancementRequirements{
				All: []string{"first"},
			},
		}
		entries = append(entries, advancementPacketEntry{
			advancement: adv,
			progress:    map[string]bool{"first": i%2 == 0},
		})
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = encodeAdvancementUpdatePacket(true, entries, nil, true, 1700000000000)
	}
}

func BenchmarkOptR809_AdvancementTriggers(b *testing.B) {
	entityItemCond := json.RawMessage(`{"entity":[{"condition":"minecraft:entity_properties","entity":"this","predicate":{"flags":{"is_baby":false},"type":"minecraft:piglin"}}],"item":{"items":"minecraft:gold_ingot"}}`)
	hurtCond := json.RawMessage(`{"damage":{"type":{"direct_entity":{"type":"minecraft:trident"},"tags":[{"expected":true,"id":"minecraft:is_projectile"}]}}}`)
	distCond := json.RawMessage(`{"distance":{"y":{"min":100}}}`)
	allayCond := json.RawMessage(`{"location":[{"condition":"minecraft:location_check","predicate":{"block":{"blocks":"minecraft:note_block"}}},{"condition":"minecraft:match_tool","predicate":{"items":"minecraft:cake"}}]}`)
	goldID, _ := registry.ItemID("minecraft:gold_ingot")
	goldStack := item.Stack{ItemID: goldID, Count: 1}
	cakeID, _ := registry.ItemID("minecraft:cake")
	cakeStack := item.Stack{ItemID: cakeID, Count: 1}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = advancementEntityItemConditionsMatch(entityItemCond, "minecraft:piglin", false, goldStack)
		_ = advancementPlayerHurtEntityConditionsMatch(hurtCond, "minecraft:zombie", "minecraft:trident", true)
		_ = advancementDistanceTriggerConditionsMatch(distCond, 0, 200, 0, 0, 50, 0)
		_ = advancementAllayDropConditionsMatch(allayCond, "minecraft:note_block", cakeStack)
	}
}
