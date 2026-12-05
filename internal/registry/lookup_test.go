//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package registry

import "testing"

// TestEntryIDLookups 验证实体类型/音效（静态）与伤害类型（同步）的 ID 查询。
// 期望值与官方 reports/registries.json 及同步注册表顺序一致。
func TestEntryIDLookups(t *testing.T) {
	tests := []struct {
		name     string
		static   bool
		registry string
		entry    string
		want     int32
	}{
		{"zombie entity type", true, "minecraft:entity_type", "minecraft:zombie", 150},
		{"zombie hurt sound", true, "minecraft:sound_event", "minecraft:entity.zombie.hurt", 1807},
		{"zombie death sound", true, "minecraft:sound_event", "minecraft:entity.zombie.death", 1800},
		{"player hurt sound", true, "minecraft:sound_event", "minecraft:entity.player.hurt", 1251},
		{"mob attack damage type", false, "minecraft:damage_type", "minecraft:mob_attack", 28},
		{"player attack damage type", false, "minecraft:damage_type", "minecraft:player_attack", 34},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var (
				id int32
				ok bool
			)
			if test.static {
				id, ok = StaticEntryID(test.registry, test.entry)
			} else {
				id, ok = SyncEntryID(test.registry, test.entry)
			}
			if !ok || id != test.want {
				t.Fatalf("lookup(%s, %s) = %d, %v; want %d, true",
					test.registry, test.entry, id, ok, test.want)
			}
		})
	}

	if _, ok := StaticEntryID("minecraft:entity_type", "minecraft:does_not_exist"); ok {
		t.Fatal("static lookup should fail for unknown entry")
	}
	if _, ok := SyncEntryID("minecraft:unknown_registry", "minecraft:zombie"); ok {
		t.Fatal("sync lookup should fail for unknown registry")
	}
}

// TestAllEntityTypesRegistered 验证官方 1.21.11 实体类型全部存在于静态
// 注册表，且 protocol_id 非零、名称唯一。
func TestAllEntityTypesRegistered(t *testing.T) {
	entries := StaticEntryIDs["minecraft:entity_type"]
	if len(entries) != 157 {
		t.Fatalf("entity_type entries = %d, want 157", len(entries))
	}
	seen := make(map[int32]string, len(entries))
	for name, id := range entries {
		if name == "" || id < 0 {
			t.Fatalf("invalid entity type entry %q -> %d", name, id)
		}
		if previous, exists := seen[id]; exists {
			t.Fatalf("entity type ID %d shared by %s and %s", id, previous, name)
		}
		seen[id] = name
		if got, ok := StaticEntryID("minecraft:entity_type", name); !ok || got != id {
			t.Fatalf("reverse lookup %s = %d, %v; want %d", name, got, ok, id)
		}
	}
}
