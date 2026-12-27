//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"encoding/json"
	"reflect"
	"testing"
)

// The reference was placed by the official 1.21.11 server with
// /place feature minecraft:end_gateway_return 1007 150 687 in the End.
func TestEndGatewayVanillaFeature(t *testing.T) {
	const x, y, z = 1007, 150, 687
	data, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	router, err := NewRouter(data, "minecraft:end", 4321)
	if err != nil {
		t.Fatal(err)
	}
	chunk := NewGeneratedChunk(x>>4, z>>4, 0, 256)
	defer chunk.Release()
	world := router.newFeatureWorld(chunk)
	for dz := -1; dz <= 1; dz++ {
		for dx := -1; dx <= 1; dx++ {
			for dy := -2; dy <= 2; dy++ {
				world.SetBlock(x+dx, y+dy, z+dz, SurfaceBlock{Name: "minecraft:end_stone"})
			}
		}
	}
	config := json.RawMessage("{\"exact\":true,\"exit\":[100,50,0]}")
	router.placeEndGateway(chunk, world, config, x, y, z)
	official := [5][3]string{
		{"...", ".#.", "..."},
		{".#.", "###", ".#."},
		{"...", ".G.", "..."},
		{".#.", "###", ".#."},
		{"...", ".#.", "..."},
	}
	names := map[byte]string{'.': "minecraft:air", '#': "minecraft:bedrock", 'G': "minecraft:end_gateway"}
	for dy, layer := range official {
		for dz, row := range layer {
			for dx := range row {
				if got, want := world.BlockAt(x+dx-1, y+dy-2, z+dz-1).Name, names[row[dx]]; got != want {
					t.Errorf("offset (%d,%d,%d): got %s, want %s", dx-1, dy-2, dz-1, got, want)
				}
			}
		}
	}
	entity, ok := chunk.BlockEntityAt(x, y, z)
	if !ok || entity.Type != "minecraft:end_gateway" || entity.Data["exact"] != true ||
		!reflect.DeepEqual(entity.Data["exit"], []any{int32(100), int32(50), int32(0)}) {
		t.Errorf("gateway block entity = %+v, want exact exit (100,50,0)", entity)
	}
}
