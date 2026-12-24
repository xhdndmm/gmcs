//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

func TestPlayerHeadPlacementPersistsProfileAndDropsIt(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "HeadPlacer")
	defer instance.testWorld().Close()
	player := findSession(t, instance, "HeadPlacer")
	w := instance.testWorld()
	const bx, by, bz = 8, 64, 8
	if !w.SetBlock(bx, by, bz, world.StoneBlock) {
		t.Fatal("place support block failed")
	}
	stack, err := item.FromName("minecraft:player_head", 1)
	if err != nil {
		t.Fatal(err)
	}
	var uuid [16]byte
	uuid[0], uuid[15] = 0x12, 0x34
	stack = stack.WithPlayerProfile(item.PlayerProfile{
		Name: "HeadOwner", UUID: uuid,
		Properties: []item.ProfileProperty{{Name: "textures", Value: "skin", Signature: "sig"}},
	})
	player.inventory.Set(player.selectedHotbarSlot(), stack)
	player.setPlayerPosition(float64(bx)+0.5, float64(by)+1, float64(bz)+1.5, 0, 0)
	instance.handleUseItemOn(player, protocol.UseItemOn{
		Hand: 0, X: bx, Y: by, Z: bz, Direction: 1,
		CursorX: 0.5, CursorY: 1, CursorZ: 0.5, Sequence: 1,
	})
	name, ok := registry.BlockNameByState(w.BlockAtNoLoad(bx, by+1, bz))
	if !ok || name != "minecraft:player_head" {
		t.Fatalf("placed block = %q ok=%v, want player_head", name, ok)
	}
	entity, err := w.BlockEntityAt(bx, by+1, bz)
	if err != nil {
		t.Fatal(err)
	}
	if entity.ProfileName != "HeadOwner" || entity.ProfileUUID != uuid || len(entity.ProfileProperties) != 1 ||
		entity.ProfileProperties[0].Signature != "sig" {
		t.Fatalf("head block entity profile = %+v", entity)
	}
	data := blockEntityData(entity)
	value, label, err := selectCommandData(data, "profile.properties[0].value")
	if err != nil || label == "" || value != `"skin"` {
		t.Fatalf("profile path = %q label=%q err=%v, want \"skin\"", value, label, err)
	}
	// 破坏掉落应把方块实体 profile 写回物品组件。
	instance.dropBlockItem(world.DimensionOverworld, w.BlockAtNoLoad(bx, by+1, bz), bx, by+1, bz, item.Empty())
	instance.entityMu.Lock()
	defer instance.entityMu.Unlock()
	for _, drop := range instance.items {
		profile, present, valid := drop.Stack.PlayerProfile()
		if !present || !valid {
			continue
		}
		if profile.Name != "HeadOwner" || profile.UUID != uuid || len(profile.Properties) != 1 ||
			profile.Properties[0].Value != "skin" {
			t.Fatalf("dropped head profile = %+v", profile)
		}
		return
	}
	t.Fatal("dropped player head did not carry profile component")
}
