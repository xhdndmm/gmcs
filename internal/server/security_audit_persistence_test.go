package server

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"gmcs/internal/world"
)

func TestSecurityStoredMobPassengersCycleAndDepth(t *testing.T) {
	// Direct cycle: a -> b -> a
	a := &mob{Kind: mobZombie, Health: 20}
	b := &mob{Kind: mobSkeleton, Health: 20}
	a.MobPassengers = []*mob{b}
	b.MobPassengers = []*mob{a}

	recs := storedMobPassengers([]*mob{a})
	if len(recs) != 1 {
		t.Fatalf("expected 1 top-level passenger, got %d", len(recs))
	}
	if len(recs[0].Passengers) != 1 {
		t.Fatalf("expected 1 nested passenger, got %d", len(recs[0].Passengers))
	}
	if len(recs[0].Passengers[0].Passengers) != 0 {
		t.Fatalf("cycle was not broken: got %d grandchildren", len(recs[0].Passengers[0].Passengers))
	}

	// Deep chain exceeding maxPassengerDepth
	root := &mob{Kind: mobZombie, Health: 20}
	cur := root
	for i := 0; i < maxPassengerDepth+10; i++ {
		next := &mob{Kind: mobZombie, Health: 20}
		cur.MobPassengers = []*mob{next}
		cur = next
	}
	deepRecs := storedMobPassengers([]*mob{root})
	depth := 0
	for p := deepRecs; len(p) > 0; p = p[0].Passengers {
		depth++
	}
	if depth != maxPassengerDepth {
		t.Fatalf("serialized depth = %d, want %d", depth, maxPassengerDepth)
	}
}

func TestSecurityRestoreMobPassengerDepthLimit(t *testing.T) {
	s := &Server{
		mobs:       make(map[int32]*mob),
		mobTypeIDs: map[mobKind]int32{mobZombie: 1},
	}
	kindByName := map[string]mobKind{mobKinds[mobZombie].name: mobZombie}

	// Build record chain deeper than maxPassengerDepth
	root := &mobPassengerRecord{Type: mobKinds[mobZombie].name, Health: 20}
	cur := root
	for i := 0; i < maxPassengerDepth+10; i++ {
		child := mobPassengerRecord{Type: mobKinds[mobZombie].name, Health: 20}
		cur.Passengers = []mobPassengerRecord{child}
		cur = &cur.Passengers[0]
	}

	restored := s.restoreMobPassengerLocked(root, world.DimensionOverworld, kindByName)
	if restored == nil {
		t.Fatal("expected root mob to be restored")
	}
	depth := 0
	for m := restored; m != nil; {
		depth++
		if len(m.MobPassengers) == 0 {
			break
		}
		m = m.MobPassengers[0]
	}
	if depth != maxPassengerDepth {
		t.Fatalf("restored depth = %d, want %d", depth, maxPassengerDepth)
	}
}

func TestSecurityReadRegularFileBoundedRejectsSymlinkAndOversize(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "target.json")
	if err := os.WriteFile(target, []byte(`{"ok":true}`), 0o600); err != nil {
		t.Fatal(err)
	}

	data, err := readRegularFileBounded(target, 64)
	if err != nil {
		t.Fatalf("regular file read failed: %v", err)
	}
	if string(data) != `{"ok":true}` {
		t.Fatalf("got %q", data)
	}

	if _, err := readRegularFileBounded(target, 4); err == nil {
		t.Fatal("expected oversize error")
	}

	if runtime.GOOS != "windows" {
		link := filepath.Join(dir, "link.json")
		if err := os.Symlink(target, link); err != nil {
			t.Fatal(err)
		}
		if _, err := readRegularFileBounded(link, 64); err == nil {
			t.Fatal("expected symlink rejection")
		}
		if _, err := readVanillaPlayerDatCompound(link); err == nil {
			t.Fatal("expected readVanillaPlayerDatCompound symlink rejection")
		}
		var out map[string]any
		if _, err := loadJSONWithBackup(link, &out); err == nil {
			t.Fatal("expected loadJSONWithBackup symlink rejection")
		}
	}
}

func TestSecurityReadRegularFileBoundedRejectsDirectory(t *testing.T) {
	dir := t.TempDir()
	if _, err := readRegularFileBounded(dir, 64); err == nil {
		t.Fatal("expected directory rejection")
	}
	if _, err := readVanillaPlayerDatCompound(dir); err == nil {
		t.Fatal("expected readVanillaPlayerDatCompound directory rejection")
	}
}

func TestSecurityPlayerDataSnapshotDeepCopy(t *testing.T) {
	var uuid [16]byte
	uuid[0] = 0x42
	abs := float32(4)
	air := int32(150)
	s := &Server{
		playerData: map[[16]byte]playerRecord{
			uuid: {
				UUID:       "42000000-0000-0000-0000-000000000000",
				Absorption: &abs,
				Air:        &air,
				Spawn:      &spawnRecord{Dimension: "overworld", X: 1, Y: 2, Z: 3},
				Inventory: []playerItem{
					{
						Slot:         0,
						Item:         "minecraft:stone",
						Count:        1,
						Enchantments: []storedEnchantment{{ID: 1, Level: 2}},
						Components:   []storedComponent{{ID: 3, Data: []byte("abc")}},
					},
				},
				EnderItems: []playerItem{
					{Slot: 0, Item: "minecraft:diamond", Count: 1},
				},
				Effects: []effectRecord{{ID: 1, Duration: 100}},
				Attributes: []storedAttribute{
					{ID: "max_health", Base: 20, Modifiers: []storedAttributeModifier{{ID: "m1", Amount: 2, Operation: "add"}}},
				},
				Advancements: []advancementProgressRecord{
					{ID: "minecraft:story/root", Criteria: []string{"tick"}},
				},
				Recipes: []recipeOverrideRecord{{Name: "minecraft:stick", Unlocked: true}},
				Stats:   []storedStat{{Category: "custom", Stat: "minecraft:jumps", Value: 5}},
				ShoulderParrotLeft: &shoulderParrotRecord{
					CustomName: "Polly",
					Equipment:  []playerItem{{Slot: 0, Item: "minecraft:feather", Count: 1}},
				},
			},
		},
	}

	snap, ok := s.playerDataSnapshot(uuid)
	if !ok {
		t.Fatal("expected snapshot to exist")
	}

	// Mutate every mutable field in snapshot.
	*snap.Absorption = 99
	*snap.Air = 0
	snap.Spawn.X = 999
	snap.Inventory[0].Item = "minecraft:air"
	snap.Inventory[0].Enchantments[0].Level = 99
	snap.Inventory[0].Components[0].Data[0] = 'Z'
	snap.EnderItems[0].Count = 64
	snap.Effects[0].Duration = 9999
	snap.Attributes[0].Modifiers[0].Amount = 999
	snap.Advancements[0].Criteria[0] = "hacked"
	snap.Recipes[0].Unlocked = false
	snap.Stats[0].Value = 999
	snap.ShoulderParrotLeft.CustomName = "Mutated"
	snap.ShoulderParrotLeft.Equipment[0].Count = 99

	orig := s.playerData[uuid]
	if *orig.Absorption != 4 || *orig.Air != 150 || orig.Spawn.X != 1 {
		t.Fatalf("pointer field mutated through snapshot: abs=%v air=%v spawn=%+v", *orig.Absorption, *orig.Air, orig.Spawn)
	}
	if orig.Inventory[0].Item != "minecraft:stone" || orig.Inventory[0].Enchantments[0].Level != 2 || string(orig.Inventory[0].Components[0].Data) != "abc" {
		t.Fatalf("inventory mutated through snapshot: %+v", orig.Inventory[0])
	}
	if orig.EnderItems[0].Count != 1 || orig.Effects[0].Duration != 100 {
		t.Fatalf("ender/effects mutated through snapshot")
	}
	if orig.Attributes[0].Modifiers[0].Amount != 2 || orig.Advancements[0].Criteria[0] != "tick" {
		t.Fatalf("attributes/advancements mutated through snapshot")
	}
	if !orig.Recipes[0].Unlocked || orig.Stats[0].Value != 5 {
		t.Fatalf("recipes/stats mutated through snapshot")
	}
	if orig.ShoulderParrotLeft.CustomName != "Polly" || orig.ShoulderParrotLeft.Equipment[0].Count != 1 {
		t.Fatalf("shoulder parrot mutated through snapshot: %+v", orig.ShoulderParrotLeft)
	}
	if !strings.Contains(orig.UUID, "42000000") {
		t.Fatalf("unexpected uuid: %q", orig.UUID)
	}
}
