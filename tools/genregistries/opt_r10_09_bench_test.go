//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func r1009MakeShapeBlocks() map[string]blockShapeData {
	blocks := make(map[string]blockShapeData, 160)
	var nextID uint16

	// Full blocks
	for i := 0; i < 40; i++ {
		name := fmt.Sprintf("minecraft:stone_var_%02d", i)
		blocks[name] = blockShapeData{
			defType: "minecraft:block",
			states:  []stateShapeData{{id: nextID}},
		}
		nextID++
	}

	// Empty blocks
	for i := 0; i < 20; i++ {
		name := fmt.Sprintf("minecraft:flower_var_%02d", i)
		blocks[name] = blockShapeData{
			defType: "minecraft:flower",
			states:  []stateShapeData{{id: nextID}},
		}
		nextID++
	}

	// Slabs
	slabTypes := []string{"bottom", "top", "double"}
	for i := 0; i < 12; i++ {
		name := fmt.Sprintf("minecraft:oak_%02d_slab", i)
		var states []stateShapeData
		for _, typ := range slabTypes {
			for _, wl := range []string{"true", "false"} {
				states = append(states, stateShapeData{
					id:    nextID,
					props: map[string]string{"type": typ, "waterlogged": wl},
				})
				nextID++
			}
		}
		blocks[name] = blockShapeData{defType: "minecraft:slab", states: states}
	}

	// Stairs (half x facing x shape x waterlogged = 80 states each)
	halves := []string{"bottom", "top"}
	facings := []string{"north", "south", "west", "east"}
	shapes := []string{"straight", "inner_left", "inner_right", "outer_left", "outer_right"}
	for i := 0; i < 6; i++ {
		name := fmt.Sprintf("minecraft:oak_%02d_stairs", i)
		var states []stateShapeData
		for _, h := range halves {
			for _, f := range facings {
				for _, s := range shapes {
					for _, wl := range []string{"true", "false"} {
						states = append(states, stateShapeData{
							id: nextID,
							props: map[string]string{
								"half": h, "facing": f, "shape": s, "waterlogged": wl,
							},
						})
						nextID++
					}
				}
			}
		}
		blocks[name] = blockShapeData{defType: "minecraft:stair", states: states}
	}

	// Doors (half x facing x hinge x open x powered = 32 states each)
	for i := 0; i < 4; i++ {
		name := fmt.Sprintf("minecraft:oak_%02d_door", i)
		var states []stateShapeData
		for _, h := range []string{"lower", "upper"} {
			for _, f := range facings {
				for _, hi := range []string{"left", "right"} {
					for _, op := range []string{"false", "true"} {
						for _, pw := range []string{"false", "true"} {
							states = append(states, stateShapeData{
								id: nextID,
								props: map[string]string{
									"half": h, "facing": f, "hinge": hi, "open": op, "powered": pw,
								},
							})
							nextID++
						}
					}
				}
			}
		}
		blocks[name] = blockShapeData{defType: "minecraft:door", states: states}
	}

	// Trapdoors (half x facing x open x powered x waterlogged = 32 states each)
	for i := 0; i < 4; i++ {
		name := fmt.Sprintf("minecraft:oak_%02d_trapdoor", i)
		var states []stateShapeData
		for _, h := range halves {
			for _, f := range facings {
				for _, op := range []string{"false", "true"} {
					for _, pw := range []string{"false", "true"} {
						states = append(states, stateShapeData{
							id: nextID,
							props: map[string]string{
								"half": h, "facing": f, "open": op, "powered": pw, "waterlogged": "false",
							},
						})
						nextID++
					}
				}
			}
		}
		blocks[name] = blockShapeData{defType: "minecraft:trapdoor", states: states}
	}

	// Fence gates
	for i := 0; i < 4; i++ {
		name := fmt.Sprintf("minecraft:oak_%02d_fence_gate", i)
		var states []stateShapeData
		for _, iw := range []string{"false", "true"} {
			for _, f := range facings {
				for _, op := range []string{"false", "true"} {
					for _, pw := range []string{"false", "true"} {
						states = append(states, stateShapeData{
							id: nextID,
							props: map[string]string{
								"in_wall": iw, "facing": f, "open": op, "powered": pw,
							},
						})
						nextID++
					}
				}
			}
		}
		blocks[name] = blockShapeData{defType: "minecraft:fence_gate", states: states}
	}

	// Fences
	for i := 0; i < 4; i++ {
		name := fmt.Sprintf("minecraft:oak_%02d_fence", i)
		var states []stateShapeData
		for mask := 0; mask < 16; mask++ {
			states = append(states, stateShapeData{
				id: nextID,
				props: map[string]string{
					"north":       boolString(mask&1 != 0),
					"east":        boolString(mask&2 != 0),
					"south":       boolString(mask&4 != 0),
					"west":        boolString(mask&8 != 0),
					"waterlogged": "false",
				},
			})
			nextID++
		}
		blocks[name] = blockShapeData{defType: "minecraft:fence", states: states}
	}

	// Walls (up x 3^4 = 162 states each)
	sides := []string{"none", "low", "tall"}
	for i := 0; i < 3; i++ {
		name := fmt.Sprintf("minecraft:cobble_%02d_wall", i)
		var states []stateShapeData
		for _, up := range []string{"false", "true"} {
			for _, n := range sides {
				for _, e := range sides {
					for _, s := range sides {
						for _, w := range sides {
							states = append(states, stateShapeData{
								id: nextID,
								props: map[string]string{
									"up": up, "north": n, "east": e, "south": s, "west": w, "waterlogged": "false",
								},
							})
							nextID++
						}
					}
				}
			}
		}
		blocks[name] = blockShapeData{defType: "minecraft:wall", states: states}
	}

	// Panes
	blocks["minecraft:iron_bars"] = blockShapeData{
		defType: "minecraft:iron_bars",
		states: func() []stateShapeData {
			var states []stateShapeData
			for mask := 0; mask < 16; mask++ {
				states = append(states, stateShapeData{
					id: nextID,
					props: map[string]string{
						"north":       boolString(mask&1 != 0),
						"east":        boolString(mask&2 != 0),
						"south":       boolString(mask&4 != 0),
						"west":        boolString(mask&8 != 0),
						"waterlogged": "false",
					},
				})
				nextID++
			}
			return states
		}(),
	}

	// Axis pillar
	for i := 0; i < 4; i++ {
		name := fmt.Sprintf("minecraft:oak_%02d_log", i)
		var states []stateShapeData
		for _, ax := range []string{"x", "y", "z"} {
			states = append(states, stateShapeData{id: nextID, props: map[string]string{"axis": ax}})
			nextID++
		}
		blocks[name] = blockShapeData{defType: "minecraft:rotated_pillar", states: states}
	}

	// Leaves
	blocks["minecraft:oak_leaves"] = blockShapeData{
		defType: "minecraft:tinted_particle_leaves",
		states: []stateShapeData{
			{id: nextID, props: map[string]string{"persistent": "false", "distance": "1", "waterlogged": "false"}},
			{id: nextID + 1, props: map[string]string{"persistent": "true", "distance": "7", "waterlogged": "false"}},
		},
	}
	nextID += 2

	// Bed
	var bedStates []stateShapeData
	for _, f := range facings {
		for _, p := range []string{"foot", "head"} {
			bedStates = append(bedStates, stateShapeData{
				id:    nextID,
				props: map[string]string{"facing": f, "part": p, "occupied": "false"},
			})
			nextID++
		}
	}
	blocks["minecraft:red_bed"] = blockShapeData{defType: "minecraft:bed", states: bedStates}

	// Standing sign & wall sign
	var signStates []stateShapeData
	for r := 0; r < 16; r++ {
		signStates = append(signStates, stateShapeData{
			id:    nextID,
			props: map[string]string{"rotation": fmt.Sprintf("%d", r), "waterlogged": "false"},
		})
		nextID++
	}
	blocks["minecraft:oak_sign"] = blockShapeData{defType: "minecraft:standing_sign", states: signStates}

	var wallSignStates []stateShapeData
	for _, f := range facings {
		wallSignStates = append(wallSignStates, stateShapeData{
			id:    nextID,
			props: map[string]string{"facing": f, "waterlogged": "false"},
		})
		nextID++
	}
	blocks["minecraft:oak_wall_sign"] = blockShapeData{defType: "minecraft:wall_sign", states: wallSignStates}

	// Lever
	var leverStates []stateShapeData
	for _, face := range []string{"floor", "wall", "ceiling"} {
		for _, f := range facings {
			leverStates = append(leverStates, stateShapeData{
				id:    nextID,
				props: map[string]string{"face": face, "facing": f, "powered": "false"},
			})
			nextID++
		}
	}
	blocks["minecraft:lever"] = blockShapeData{defType: "minecraft:lever", states: leverStates}

	// Horizontal facing (furnace)
	var furnaceStates []stateShapeData
	for _, f := range facings {
		furnaceStates = append(furnaceStates, stateShapeData{
			id:    nextID,
			props: map[string]string{"facing": f, "lit": "false"},
		})
		nextID++
	}
	blocks["minecraft:furnace"] = blockShapeData{defType: "minecraft:furnace", states: furnaceStates}

	// Vertical facing (barrel)
	var barrelStates []stateShapeData
	for _, f := range placementFacingValues {
		barrelStates = append(barrelStates, stateShapeData{
			id:    nextID,
			props: map[string]string{"facing": f, "open": "false"},
		})
		nextID++
	}
	blocks["minecraft:barrel"] = blockShapeData{defType: "minecraft:barrel", states: barrelStates}

	// Ladder & wall torch
	var ladderStates []stateShapeData
	var wtStates []stateShapeData
	for _, f := range facings {
		ladderStates = append(ladderStates, stateShapeData{id: nextID, props: map[string]string{"facing": f, "waterlogged": "false"}})
		nextID++
		wtStates = append(wtStates, stateShapeData{id: nextID, props: map[string]string{"facing": f}})
		nextID++
	}
	blocks["minecraft:ladder"] = blockShapeData{defType: "minecraft:ladder", states: ladderStates}
	blocks["minecraft:wall_torch"] = blockShapeData{defType: "minecraft:wall_torch", states: wtStates}

	return blocks
}

func r1009MakeGenerated() *generated {
	entries := map[string][]string{
		"minecraft:dimension_type": {"minecraft:overworld", "minecraft:the_nether", "minecraft:the_end"},
		"minecraft:worldgen/biome": {"minecraft:plains", "minecraft:forest", "minecraft:desert", "minecraft:ocean"},
		"minecraft:chat_type":      {"minecraft:chat", "minecraft:say_command"},
	}
	tags := make(map[string][]resolvedTag, 4)
	for _, reg := range []string{"minecraft:block", "minecraft:item", "minecraft:worldgen/biome"} {
		list := make([]resolvedTag, 0, 30)
		for i := 0; i < 30; i++ {
			ids := make([]int32, 0, 40)
			for j := 0; j < 40; j++ {
				ids = append(ids, int32(i*40+j))
			}
			list = append(list, resolvedTag{name: fmt.Sprintf("minecraft:tag_%02d", i), entries: ids})
		}
		tags[reg] = list
	}
	staticSizes := map[string]int32{
		"minecraft:block":  2000,
		"minecraft:item":   1500,
		"minecraft:entity": 150,
	}
	staticIDs := make(map[string]map[string]int32, 3)
	for _, reg := range []string{"minecraft:block", "minecraft:entity_type", "minecraft:sound_event"} {
		m := make(map[string]int32, 120)
		for i := 0; i < 120; i++ {
			m[fmt.Sprintf("minecraft:entry_%03d", i)] = int32(i)
		}
		staticIDs[reg] = m
	}
	return &generated{
		entries:     entries,
		tags:        tags,
		staticSizes: staticSizes,
		staticIDs:   staticIDs,
	}
}

func r1009MakeItemComponents() (
	map[string]foodValue, map[string]int32, map[string]int32, map[string][]string,
	map[string]int32, map[string]armorValue, map[string]combatValue, map[string]string,
	map[string]bool, map[string]string, map[string]string, map[string]toolComponent,
	map[string]int32, map[string][]int32,
) {
	n := 100
	foods := make(map[string]foodValue, n)
	stacks := make(map[string]int32, n)
	damages := make(map[string]int32, n)
	repairs := make(map[string][]string, n/2)
	ench := make(map[string]int32, n/2)
	armor := make(map[string]armorValue, n/4)
	combat := make(map[string]combatValue, n/4)
	display := make(map[string]string, n)
	stored := map[string]bool{"minecraft:enchanted_book": true}
	trims := make(map[string]string, 10)
	equip := make(map[string]string, n/4)
	tools := make(map[string]toolComponent, 20)
	itemIDs := make(map[string]int32, n+20)
	itemTags := map[string][]int32{"minecraft:planks": {1, 2, 3, 4, 5}}

	for i := 0; i < n; i++ {
		name := fmt.Sprintf("minecraft:item_%03d", i)
		itemIDs[name] = int32(i)
		display[name] = fmt.Sprintf("Item %03d", i)
		stacks[name] = 64
		if i%2 == 0 {
			foods[name] = foodValue{Nutrition: int32(i % 10), Saturation: float32(i)*0.25 + 0.5}
			damages[name] = int32(100 + i*5)
			repairs[name] = []string{"#minecraft:planks", "minecraft:item_000"}
			ench[name] = int32(10 + i%15)
		}
		if i%4 == 0 {
			armor[name] = armorValue{Armor: float32(i%8 + 1), Toughness: 2.0}
			combat[name] = combatValue{AttackDamage: float32(i%7 + 1), AttackSpeed: -2.4}
			equip[name] = "chest"
		}
		if i < 10 {
			trims[name] = fmt.Sprintf("minecraft:mat_%02d", i)
		}
		if i < 20 {
			tools[name] = toolComponent{
				DefaultSpeed:         1.0,
				DamagePerBlock:       1,
				CanDestroyInCreative: i%2 == 0,
				Rules: []toolRule{
					{BlocksTag: "minecraft:mineable/pickaxe", Speed: 6.0, Correct: true},
					{BlocksTag: "minecraft:incorrect_for_iron_tool", Speed: 1.0, Correct: false},
				},
			}
		}
	}
	return foods, stacks, damages, repairs, ench, armor, combat, display, stored, trims, equip, tools, itemIDs, itemTags
}

func TestOptR1009_GenerateGoldenOrCompare(t *testing.T) {
	dir := os.Getenv("R1009_GOLDEN_DIR")
	mode := os.Getenv("R1009_GOLDEN_MODE") // "write" or "compare"
	if dir == "" || mode == "" {
		t.Skip("set R1009_GOLDEN_DIR and R1009_GOLDEN_MODE to write/compare golden files")
	}
	tmp := t.TempDir()
	gen := r1009MakeGenerated()
	blocks := r1009MakeShapeBlocks()
	foods, stacks, damages, repairs, ench, armor, combat, display, stored, trims, equip, tools, itemIDs, itemTags := r1009MakeItemComponents()

	if err := writeBlockFlags(tmp, "1.21.11"); err != nil {
		t.Fatal(err)
	}
	if err := writeOutput(filepath.Join(tmp, "data_generated.go"), "1.21.11", gen); err != nil {
		t.Fatal(err)
	}
	if err := writeStaticIDs(tmp, "1.21.11", gen.staticIDs); err != nil {
		t.Fatal(err)
	}
	if err := writeIDTable(filepath.Join(tmp, "items_generated.go"), "1.21.11", "reports/registries.json",
		"int32", "ItemIDs", "保存每个物品的注册表 ID（客户端内置 ID）。", "ItemID", "物品", itemIDs); err != nil {
		t.Fatal(err)
	}
	if err := writeItemComponents(tmp, "1.21.11", foods, stacks, damages, repairs, ench, armor, combat, display, stored, trims, equip, tools, itemIDs, itemTags); err != nil {
		t.Fatal(err)
	}
	if err := writeBlockShapes(tmp, "1.21.11", blocks); err != nil {
		t.Fatal(err)
	}
	if err := writePlacementStates(tmp, "1.21.11", blocks); err != nil {
		t.Fatal(err)
	}

	files := []string{
		"block_flags_generated.go",
		"data_generated.go",
		"static_ids_generated.go",
		"items_generated.go",
		"item_components_generated.go",
		"block_shapes_generated.go",
		"block_placement_generated.go",
	}
	if mode == "write" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		for _, f := range files {
			b, err := os.ReadFile(filepath.Join(tmp, f))
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, f), b, 0o644); err != nil {
				t.Fatal(err)
			}
		}
		return
	}
	for _, f := range files {
		want, err := os.ReadFile(filepath.Join(dir, f))
		if err != nil {
			t.Fatal(err)
		}
		got, err := os.ReadFile(filepath.Join(tmp, f))
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != string(want) {
			t.Fatalf("output mismatch for %s: got %d bytes, want %d bytes", f, len(got), len(want))
		}
	}
}

func TestOptR1009_TagResolverAndHelpers(t *testing.T) {
	r := &tagResolver{
		registryName: "minecraft:enchantment",
		raw: map[string]rawTag{
			"minecraft:base": {values: []rawValue{{id: "minecraft:c", required: true}, {id: "minecraft:a", required: true}}},
			"minecraft:top":  {values: []rawValue{{id: "#minecraft:base", required: true}, {id: "minecraft:b", required: true}, {id: "minecraft:a", required: true}}},
		},
		index:         map[string]int32{"minecraft:a": 0, "minecraft:b": 1, "minecraft:c": 2},
		memo:          make(map[string][]int32),
		visiting:      make(map[string]bool),
		preserveOrder: true,
	}
	got, err := r.resolve("minecraft:top")
	if err != nil {
		t.Fatal(err)
	}
	want := []int32{2, 0, 1}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v, want %v", got, want)
		}
	}
}

func BenchmarkOptR1009_WriteBlockFlags(b *testing.B) {
	dir := b.TempDir()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := writeBlockFlags(dir, "1.21.11"); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkOptR1009_WriteOutput(b *testing.B) {
	dir := b.TempDir()
	out := filepath.Join(dir, "data_generated.go")
	gen := r1009MakeGenerated()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := writeOutput(out, "1.21.11", gen); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkOptR1009_WriteStaticIDs(b *testing.B) {
	dir := b.TempDir()
	gen := r1009MakeGenerated()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := writeStaticIDs(dir, "1.21.11", gen.staticIDs); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkOptR1009_WriteItemComponents(b *testing.B) {
	dir := b.TempDir()
	foods, stacks, damages, repairs, ench, armor, combat, display, stored, trims, equip, tools, itemIDs, itemTags := r1009MakeItemComponents()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := writeItemComponents(dir, "1.21.11", foods, stacks, damages, repairs, ench, armor, combat, display, stored, trims, equip, tools, itemIDs, itemTags); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkOptR1009_WriteBlockShapes(b *testing.B) {
	dir := b.TempDir()
	blocks := r1009MakeShapeBlocks()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := writeBlockShapes(dir, "1.21.11", blocks); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkOptR1009_WritePlacementStates(b *testing.B) {
	dir := b.TempDir()
	blocks := r1009MakeShapeBlocks()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := writePlacementStates(dir, "1.21.11", blocks); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkOptR1009_ShapeKey(b *testing.B) {
	shape := []shapeBox{{0, 0, 0, 16, 8, 16}, {0, 8, 0, 16, 16, 8}, {0, 8, 0, 8, 16, 16}}
	var sink string
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		sink = shapeKey(shape)
	}
	_ = sink
}

func BenchmarkOptR1009_MatchRegistryPrefix(b *testing.B) {
	paths := []string{"minecraft:zombie_nautilus_variant", "worldgen/biome", "dimension_type", "enchantment", "painting_variant"}
	var sink string
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		sink = matchRegistryPrefix("worldgen/biome/plains.json", paths)
	}
	_ = sink
}
