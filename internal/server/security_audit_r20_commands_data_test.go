//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"os"
	"path/filepath"
	"testing"

	"gmcs/internal/item"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

func TestR20ExecuteStoreDataValueClampAndFloatOverflow(t *testing.T) {
	cases := []struct {
		name     string
		value    float64
		dataType string
		want     string
		wantErr  bool
	}{
		{"byte high clamp", 500, "byte", "127b", false},
		{"byte low clamp", -500, "byte", "-128b", false},
		{"short high clamp", 99999, "short", "32767s", false},
		{"short low clamp", -99999, "short", "-32768s", false},
		{"int high clamp", 1e20, "int", "2147483647", false},
		{"int low clamp", -1e20, "int", "-2147483648", false},
		{"float overflow pos", 1e308, "float", "", true},
		{"float overflow neg", -1e308, "float", "", true},
		{"float finite", 1.5, "float", "1.5f", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := parseExecuteStoreDataValue(tc.value, tc.dataType)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error for (%g, %s), got %q", tc.value, tc.dataType, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error for (%g, %s): %v", tc.value, tc.dataType, err)
			}
			if got != tc.want {
				t.Fatalf("parseExecuteStoreDataValue(%g, %s) = %q, want %q", tc.value, tc.dataType, got, tc.want)
			}
		})
	}
}

func TestR20DataUnloadedChunkGuards(t *testing.T) {
	srv, player, _ := newBossBarCommandTest(t)
	w := srv.worldFor(0)
	if w.ChunkLoaded(500, 500) {
		t.Fatal("precondition: chunk (500,500) should not be loaded")
	}
	src := commandSourceForSession(player)

	matched, ok, err := srv.executeConditionWithExecutor(player, player, src, []string{"if", "block", "8000", "64", "8000", "minecraft:stone"}, false)
	if err != nil || !ok || matched {
		t.Fatalf("if block on unloaded chunk: matched=%v ok=%v err=%v", matched, ok, err)
	}
	if w.ChunkLoaded(500, 500) {
		t.Fatal("if block loaded unloaded chunk (500,500)")
	}

	matched, ok, err = srv.executeConditionWithExecutor(player, player, src, []string{"if", "items", "block", "8000", "64", "8000", "0", "minecraft:stone"}, false)
	if err != nil || !ok || matched {
		t.Fatalf("if items block on unloaded chunk: matched=%v ok=%v err=%v", matched, ok, err)
	}
	if w.ChunkLoaded(500, 500) {
		t.Fatal("if items block loaded unloaded chunk (500,500)")
	}

	srv.handleDataCommand(player, src, "get block 8000 64 8000 Items")
	if w.ChunkLoaded(500, 500) {
		t.Fatal("/data get block loaded unloaded chunk (500,500)")
	}

	srv.handleDataCommand(player, src, "merge block 8000 64 8000 {LootTable:\"minecraft:chests/simple_dungeon\"}")
	if w.ChunkLoaded(500, 500) {
		t.Fatal("/data merge block loaded unloaded chunk (500,500)")
	}

	srv.handleItemCommand(player, src, "replace block 8000 64 8000 0 with minecraft:diamond 1")
	if w.ChunkLoaded(500, 500) {
		t.Fatal("/item replace block loaded unloaded chunk (500,500)")
	}

	srv.handleItemCommand(player, src, "modify block 8000 64 8000 0 set_count 1")
	if w.ChunkLoaded(500, 500) {
		t.Fatal("/item modify block loaded unloaded chunk (500,500)")
	}
}

func TestR20DataItemStackCountClamp(t *testing.T) {
	// parseMobEquipmentStack must clamp Count even with capital 'C'.
	stack, err := parseMobEquipmentStack(`{id:"minecraft:diamond_sword",Count:9999}`)
	if err != nil {
		t.Fatalf("parseMobEquipmentStack failed: %v", err)
	}
	if stack.Count > 1 {
		t.Fatalf("diamond_sword Count = %d, want <= 1", stack.Count)
	}

	// parseCommandContainerItems must clamp oversized counts.
	items, err := parseCommandContainerItems(`[{Slot:0b,id:"minecraft:diamond_sword",count:9999}]`)
	if err != nil {
		t.Fatalf("parseCommandContainerItems failed: %v", err)
	}
	if len(items) != 1 || items[0].Item.Count > 1 {
		t.Fatalf("parsed container item Count = %+v, want <= 1", items)
	}

	// setBlockEntityItemField must clamp count and reject slot >= container capacity.
	swordID, err := registry.ItemID("minecraft:diamond_sword")
	if err != nil {
		t.Fatalf("ItemID(diamond_sword) failed: %v", err)
	}
	hopperTypeID, ok := registry.StaticEntryID("minecraft:block_entity_type", "minecraft:hopper")
	if !ok {
		t.Skip("hopper block entity type unavailable")
	}
	be := world.BlockEntity{
		TypeID: hopperTypeID,
		Items:  []world.ContainerItem{{ItemID: swordID, Count: 1}},
	}
	if err := setBlockEntityItemField(&be, 0, "count", "9999", "set"); err != nil {
		t.Fatalf("setBlockEntityItemField count failed: %v", err)
	}
	if be.Items[0].Count > 1 {
		t.Fatalf("block entity diamond_sword count = %d, want <= 1", be.Items[0].Count)
	}
	if err := setBlockEntityItemField(&be, 0, "slot", "20", "set"); err == nil {
		t.Fatal("expected hopper slot 20 to be rejected")
	}

	// setCommandPlayerInventoryField changing id must re-clamp stack count.
	srv, player, _ := newBossBarCommandTest(t)
	cobble, err := item.FromName("minecraft:cobblestone", 64)
	if err != nil {
		t.Fatalf("item.FromName cobblestone failed: %v", err)
	}
	player.inventory.Set(0, cobble)
	if err := srv.setCommandPlayerInventoryField(player, 0, "id", `"minecraft:diamond_sword"`, "set"); err != nil {
		t.Fatalf("setCommandPlayerInventoryField id failed: %v", err)
	}
	if got := player.inventory.Get(0).Count; got > 1 {
		t.Fatalf("re-typed diamond_sword count = %d, want <= 1", got)
	}
}

func TestR20DataFloat32OverflowGuards(t *testing.T) {
	srv, player, _ := newBossBarCommandTest(t)
	entity := snapshotPlayerEntity(player)

	if err := srv.setCommandEntityFieldAt(entity, "Saturation", "1e308", "set", -1); err == nil {
		t.Fatal("expected Saturation=1e308 to be rejected")
	}
	_, _, sat := player.healthStatus()
	if math.IsNaN(float64(sat)) || math.IsInf(float64(sat), 0) {
		t.Fatalf("player saturation became non-finite: %v", sat)
	}

	if err := srv.setCommandEntityFieldAt(entity, "FoodLevel", "1e20", "set", -1); err != nil {
		t.Fatalf("unexpected FoodLevel=1e20 error: %v", err)
	}
	_, food, _ := player.healthStatus()
	if food != maxPlayerFood {
		t.Fatalf("FoodLevel(1e20) = %d, want %d", food, maxPlayerFood)
	}

	if err := srv.setCommandEntityFieldAt(entity, "Rotation", "[1e308,0]", "set", -1); err == nil {
		t.Fatal("expected Rotation=[1e308,0] to be rejected")
	}
	if err := srv.setCommandEntityIndexedField(entity, "Rotation[0]", "1e308", "set", -1); err == nil {
		t.Fatal("expected Rotation[0]=1e308 to be rejected")
	}
	if _, err := parseArmorStandPoseRotation("[1e308,0,0]"); err == nil {
		t.Fatal("expected parseArmorStandPoseRotation([1e308,0,0]) to be rejected")
	}
}

func TestR20ExecuteIfFunctionPreservesExecutor(t *testing.T) {
	srv, admin, _ := newBossBarCommandTest(t)
	funcDir := filepath.Join(srv.config.WorldDir, "datapacks", "r20test", "data", "r20", "function")
	if err := os.MkdirAll(funcDir, 0o755); err != nil {
		t.Fatalf("mkdir function dir: %v", err)
	}
	funcFile := filepath.Join(funcDir, "grant.mcfunction")
	if err := os.WriteFile(funcFile, []byte("op R20Victim 4\n"), 0o644); err != nil {
		t.Fatalf("write function file: %v", err)
	}

	// Low-privilege caller targeting an op-4 actor via executeConditionWithExecutor.
	lowPriv, _ := newAuditTestSession(srv, "R20LowPriv", 9)
	src := commandSourceForSession(admin)
	_, _, _ = srv.executeConditionWithExecutor(lowPriv, admin, src, []string{"if", "function", "r20:grant"}, false)
	if got := srv.opLevel("R20Victim"); got != 0 {
		t.Fatalf("privilege escalation: R20Victim op level = %d, want 0", got)
	}
}
