//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"os"
	"strings"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// TestPaintingPlacementAndAttack 验证画物品放置、消耗和攻击掉落。
func TestPaintingPlacementAndAttack(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "Painter")
	defer conn.Close()
	player := findSession(t, instance, "Painter")
	x, y, z := instance.spawnPositionFor(world.DimensionOverworld)
	w := instance.testWorld()
	for dy := 0; dy < 4; dy++ {
		for dz := 0; dz < 4; dz++ {
			w.SetBlock(int(x)+2, int(y)+dy, int(z)+dz, world.StoneBlock)
			w.SetBlock(int(x)+3, int(y)+dy, int(z)+dz, world.AirBlock)
		}
	}
	painting, err := item.FromName("minecraft:painting", 1)
	if err != nil {
		t.Fatal(err)
	}
	player.inventory.Set(player.selectedHotbarSlot(), painting)
	if !instance.tryPlacePainting(player, w, player.dimensionID(), protocol.UseItemOn{
		X: int(x) + 2, Y: int(y), Z: int(z), Direction: 5,
	}, w.BlockAt(int(x)+2, int(y), int(z))) {
		t.Fatal("画放置失败")
	}
	instance.entityMu.Lock()
	count := len(instance.paintings)
	var placedVariant int32
	for _, p := range instance.paintings {
		placedVariant = p.Variant
	}
	instance.entityMu.Unlock()
	if count != 1 {
		t.Fatalf("paintings = %d, want 1", count)
	}
	variantNames := registry.SyncEntryNames("minecraft:painting_variant")
	if int(placedVariant) >= len(variantNames) {
		t.Fatalf("painting variant = %d", placedVariant)
	}
	size := paintingVariantSizes[strings.TrimPrefix(variantNames[placedVariant], "minecraft:")]
	if size != [2]int{4, 4} {
		t.Fatalf("painting variant size = %v, want 4x4", size)
	}
	if !player.inventory.Get(player.selectedHotbarSlot()).IsEmpty() {
		t.Fatal("画物品未被消耗")
	}
	if err := instance.saveEntities(); err != nil {
		t.Fatal(err)
	}
	content, err := os.ReadFile(instance.entityFilePath(player.dimensionID()))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(content), "paintings") || !strings.Contains(string(content), "minecraft:kebab") {
		t.Fatalf("entities.json 未保存画：%s", content)
	}
	instance.entityMu.Lock()
	var id int32
	for paintingID := range instance.paintings {
		id = paintingID
	}
	instance.entityMu.Unlock()
	if !instance.tryAttackPainting(player, id) {
		t.Fatal("攻击画失败")
	}
	instance.entityMu.Lock()
	count = len(instance.paintings)
	instance.entityMu.Unlock()
	if count != 0 {
		t.Fatalf("攻击后 paintings = %d, want 0", count)
	}
}
