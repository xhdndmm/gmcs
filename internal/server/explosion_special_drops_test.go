//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// TestExplosionDropsSpecialBlockEntityContents 验证爆炸破坏玩家头、装饰罐
// 与营火时会保留 profile / pot_decorations / 食物内容物。
func TestExplosionDropsSpecialBlockEntityContents(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	w := instance.testWorld()
	defer w.Close()
	const bx, by, bz = 8, 64, 8
	for dx := -2; dx <= 2; dx++ {
		for dy := -1; dy <= 1; dy++ {
			for dz := -2; dz <= 2; dz++ {
				w.SetBlock(bx+dx, by+dy, bz+dz, world.AirBlock)
			}
		}
	}
	headState, ok := registry.BlockStateIDs["minecraft:player_head"]
	if !ok {
		t.Fatal("missing player_head state")
	}
	potState, ok := registry.BlockStateIDs["minecraft:decorated_pot"]
	if !ok {
		t.Fatal("missing decorated_pot state")
	}
	campfireState, ok := registry.BlockStateIDs["minecraft:campfire"]
	if !ok {
		t.Fatal("missing campfire state")
	}
	w.SetBlock(bx-1, by, bz, headState)
	w.SetBlock(bx, by, bz, potState)
	w.SetBlock(bx+1, by, bz, campfireState)
	var uuid [16]byte
	uuid[0] = 0x7A
	if err := w.SetBlockEntity(bx-1, by, bz, world.BlockEntity{
		TypeID: 16, ProfileName: "ExplosionHead", ProfileUUID: uuid,
		ProfileProperties: []world.BlockEntityProfileProperty{{Name: "textures", Value: "skin"}},
	}); err != nil {
		t.Fatal(err)
	}
	bread, err := item.FromName("minecraft:bread", 1)
	if err != nil {
		t.Fatal(err)
	}
	if err := w.SetBlockEntity(bx, by, bz, world.BlockEntity{
		TypeID:         16, // 类型仅用于保留记录；装饰罐读取 PotDecorations
		PotDecorations: [4]int32{bread.ItemID, bread.ItemID, bread.ItemID, bread.ItemID},
	}); err != nil {
		t.Fatal(err)
	}
	if err := w.SetBlockEntity(bx+1, by, bz, world.BlockEntity{
		TypeID: 16, Items: []world.ContainerItem{containerItemFromStack(bread)},
	}); err != nil {
		t.Fatal(err)
	}
	instance.explode(world.DimensionOverworld, float64(bx)+0.5, float64(by)+0.5, float64(bz)+0.5, 2, 1, "TNT", false)
	instance.entityMu.Lock()
	defer instance.entityMu.Unlock()
	var gotHead, gotPot, gotBread bool
	for _, drop := range instance.items {
		name, _ := registry.ItemName(drop.Stack.ItemID)
		switch name {
		case "minecraft:player_head":
			profile, present, valid := drop.Stack.PlayerProfile()
			if present && valid && profile.Name == "ExplosionHead" && profile.UUID == uuid {
				gotHead = true
			}
		case "minecraft:decorated_pot":
			if drop.Stack.PotDecorations() == [4]int32{bread.ItemID, bread.ItemID, bread.ItemID, bread.ItemID} {
				gotPot = true
			}
		case "minecraft:bread":
			gotBread = true
		}
	}
	if !gotHead || !gotPot || !gotBread {
		t.Fatalf("explosion drops head=%v pot=%v bread=%v", gotHead, gotPot, gotBread)
	}
}
