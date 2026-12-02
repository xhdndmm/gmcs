//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// TestCauldronBottleFill 验证玻璃瓶从水炼药锅取水：水位递减，最后一格变为空锅。
func TestCauldronBottleFill(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer instance.testWorld().Close()
	w := instance.testWorld()
	spawnX, spawnY, spawnZ := instance.spawnPositionFor(world.DimensionOverworld)
	x, y, z := int(spawnX), int(spawnY), int(spawnZ)
	level2, ok := cauldronWaterState(2)
	if !ok || !w.SetBlock(x, y, z, level2) {
		t.Fatal("无法放置 water_cauldron level=2")
	}
	var buffer bytes.Buffer
	player := &session{server: instance, writer: &buffer, name: "Bottler"}
	glass, err := item.FromName("minecraft:glass_bottle", 1)
	if err != nil {
		t.Fatal(err)
	}
	player.inventory.Set(item.SlotHotbarStart, glass)
	use := protocol.UseItemOn{X: x, Y: y, Z: z, Direction: 1}
	if !instance.tryUseCauldronBottle(player, w, use) {
		t.Fatal("玻璃瓶取水失败")
	}
	if got, ok := cauldronLevel(w.BlockAt(x, y, z)); !ok || got != 1 {
		t.Fatalf("取水后水位 = %d ok=%v, want 1", got, ok)
	}
	bottle := player.inventory.Get(item.SlotHotbarStart)
	if name, _ := registry.ItemName(bottle.ItemID); name != "minecraft:potion" {
		t.Fatalf("取水后物品 = %q, want potion", name)
	}
	waterPotion, _ := registry.PotionIDByName("minecraft:water")
	if bottle.PotionID != waterPotion+1 {
		t.Fatalf("水瓶 PotionID = %d, want %d", bottle.PotionID, waterPotion+1)
	}

	// 第二瓶：消耗最后一格，炼药锅变空锅。
	player.inventory.Set(item.SlotHotbarStart, glass)
	if !instance.tryUseCauldronBottle(player, w, use) {
		t.Fatal("最后一格取水失败")
	}
	if got, ok := cauldronLevel(w.BlockAt(x, y, z)); !ok || got != 0 {
		t.Fatalf("最后一格取水后水位 = %d ok=%v, want 0", got, ok)
	}
	if name, _ := registry.BlockNameByState(w.BlockAt(x, y, z)); name != "minecraft:cauldron" {
		t.Fatalf("空锅状态 = %q", name)
	}
}
