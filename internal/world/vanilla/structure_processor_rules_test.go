package vanilla

import "testing"

type staticTemplateWorld map[[3]int]SurfaceBlock

func (w staticTemplateWorld) BlockAt(x, y, z int) SurfaceBlock {
	if block, ok := w[[3]int{x, y, z}]; ok {
		return block
	}
	return SurfaceBlock{Name: "minecraft:air"}
}

func TestStreetProcessorUsesLocationPredicate(t *testing.T) {
	data, err := LoadStructureData()
	if err != nil {
		t.Fatal(err)
	}
	template, err := data.ParsedTemplate("minecraft:village/plains/streets/crossroad_04")
	if err != nil {
		t.Fatal(err)
	}
	runtime, err := loadStructureRuntime()
	if err != nil {
		t.Fatal(err)
	}
	template = runtime.applyProcessorList(template, "minecraft:street_plains", newLegacyRandom(1))

	var pathPos [3]int
	found := false
	for _, block := range template.Blocks {
		if block.State >= 0 && block.State < len(template.Palette) &&
			template.Palette[block.State].Name == "minecraft:dirt_path" {
			pathPos = transformTemplatePos(block.Pos, template.Size, rotateNone, false)
			found = true
			break
		}
	}
	if !found {
		t.Fatal("crossroad_04 has no dirt_path block")
	}

	dryChunk := NewGeneratedChunk(0, 0, -64, 384)
	placeTemplate(dryChunk, template, 0, 0, 0, rotateNone, false, newLegacyRandom(2))
	if got := dryChunk.BlockAt(pathPos[0], pathPos[1], pathPos[2]).Name; got == "minecraft:oak_planks" {
		t.Fatal("street rule produced planks without the water location predicate")
	}

	wetWorld := staticTemplateWorld{
		pathPos: {Name: "minecraft:water", Properties: map[string]string{"level": "0"}},
	}
	wetChunk := NewGeneratedChunk(0, 0, -64, 384)
	placeTemplateWithWorld(wetChunk, wetWorld, template, 0, 0, 0, rotateNone, false, newLegacyRandom(2))
	if got := wetChunk.BlockAt(pathPos[0], pathPos[1], pathPos[2]).Name; got != "minecraft:oak_planks" {
		t.Fatalf("water location predicate produced %s, want minecraft:oak_planks", got)
	}
}
