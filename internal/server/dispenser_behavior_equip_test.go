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

// 发射器盔甲装备与喷溅/滞留药水投掷行为测试。

// TestDispenserEquipsArmorOnArmorStand 验证发射器把盔甲装备到前方方块内的
// 盔甲架对应空槽，并消耗发射器中的 1 件物品。
func TestDispenserEquipsArmorOnArmorStand(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "DispArmorStand")

	baseX, floorY, baseZ := fluidBase(t, instance)
	helmet, err := item.FromName("minecraft:iron_helmet", 2)
	if err != nil {
		t.Fatal(err)
	}
	placeDispenserForTest(t, instance, baseX, floorY, baseZ, dispenserBlockName, "east")
	setDispenserSlot(t, instance, baseX, floorY, baseZ, dispenserBlockName, 0, helmet)
	stand := instance.addMobSized(world.DimensionOverworld, mobArmorStand,
		float64(baseX+1)+0.5, float64(floorY), float64(baseZ)+0.5, 0)
	if stand == nil {
		t.Fatal("生成测试盔甲架失败")
	}

	triggerDispenser(t, instance, baseX, floorY, baseZ)

	instance.entityMu.Lock()
	got := stand.Equipment[protocol.EquipmentHead]
	itemCount := len(instance.items)
	instance.entityMu.Unlock()
	if got.ItemID != helmet.ItemID || got.Count != 1 {
		t.Fatalf("armor stand head = %+v, want one iron helmet", got)
	}
	if remaining := dispenserSlot(t, instance, baseX, floorY, baseZ, 0); remaining.Count != 1 {
		t.Fatalf("dispenser slot after equip = %d, want 1", remaining.Count)
	}
	if itemCount != 0 {
		t.Fatalf("ejected items after equip = %d, want 0", itemCount)
	}
}

// TestDispenserEquipsArmorOnPlayer 验证玩家也属于目标方块内的可装备实体，
// 装备写入对应玩家盔甲槽并消耗 1 件物品。
func TestDispenserEquipsArmorOnPlayer(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "DispArmorPlayer")
	player := findSession(t, instance, "DispArmorPlayer")

	baseX, floorY, baseZ := fluidBase(t, instance)
	chestplate, err := item.FromName("minecraft:iron_chestplate", 1)
	if err != nil {
		t.Fatal(err)
	}
	placeDispenserForTest(t, instance, baseX, floorY, baseZ, dispenserBlockName, "east")
	setDispenserSlot(t, instance, baseX, floorY, baseZ, dispenserBlockName, 0, chestplate)
	player.inventory.Set(item.SlotChest, item.Empty())
	player.setPlayerPosition(float64(baseX+1)+0.5, float64(floorY), float64(baseZ)+0.5, 0, 0)

	triggerDispenser(t, instance, baseX, floorY, baseZ)

	got := player.inventory.Get(item.SlotChest)
	if got.ItemID != chestplate.ItemID || got.Count != 1 {
		t.Fatalf("player chest slot = %+v, want one iron chestplate", got)
	}
	if remaining := dispenserSlot(t, instance, baseX, floorY, baseZ, 0); !remaining.IsEmpty() {
		t.Fatalf("dispenser slot after equip = %+v, want empty", remaining)
	}
}

// TestDispenserEjectsArmorWhenSlotOccupied 验证目标盔甲架的对应槽位已有装备
// 时不再替换，而是按原版 DefaultDispenseItemBehavior 弹出 1 件。
func TestDispenserEjectsArmorWhenSlotOccupied(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "ArmorSlotFull")

	baseX, floorY, baseZ := fluidBase(t, instance)
	helmet, err := item.FromName("minecraft:iron_helmet", 1)
	if err != nil {
		t.Fatal(err)
	}
	existing, err := item.FromName("minecraft:leather_helmet", 1)
	if err != nil {
		t.Fatal(err)
	}
	placeDispenserForTest(t, instance, baseX, floorY, baseZ, dispenserBlockName, "east")
	setDispenserSlot(t, instance, baseX, floorY, baseZ, dispenserBlockName, 0, helmet)
	stand := instance.addMobSized(world.DimensionOverworld, mobArmorStand,
		float64(baseX+1)+0.5, float64(floorY), float64(baseZ)+0.5, 0)
	if stand == nil {
		t.Fatal("生成测试盔甲架失败")
	}
	instance.entityMu.Lock()
	stand.Equipment[protocol.EquipmentHead] = existing
	instance.entityMu.Unlock()

	triggerDispenser(t, instance, baseX, floorY, baseZ)

	instance.entityMu.Lock()
	got := stand.Equipment[protocol.EquipmentHead]
	itemCount := len(instance.items)
	instance.entityMu.Unlock()
	if got.ItemID != existing.ItemID {
		t.Fatalf("armor stand head = %+v, want existing leather helmet", got)
	}
	if remaining := dispenserSlot(t, instance, baseX, floorY, baseZ, 0); !remaining.IsEmpty() {
		t.Fatalf("dispenser slot after eject = %+v, want empty", remaining)
	}
	if itemCount != 1 {
		t.Fatalf("ejected items = %d, want 1", itemCount)
	}
}

// TestDispenserThrowsThrowablePotion 验证喷溅/滞留药水按朝向投出投射物、
// 写入药水内容与物品元数据并消耗 1 件；不会生成掉落物。
func TestDispenserThrowsThrowablePotion(t *testing.T) {
	tests := []struct {
		name      string
		itemName  string
		lingering bool
	}{
		{name: "splash", itemName: "minecraft:splash_potion", lingering: false},
		{name: "lingering", itemName: "minecraft:lingering_potion", lingering: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cfg := config.Default()
			cfg.WorldDir = t.TempDir()
			cfg.SpawnMonsters = false
			instance, _ := joinServer(t, cfg, "Disp"+tc.name)
			if !instance.arrowsEnabled {
				t.Skip("arrows disabled in this build")
			}

			potionID, err := registry.ItemID(tc.itemName)
			if err != nil {
				t.Fatal(err)
			}
			expectedType := instance.splashPotionTypeID
			if tc.lingering {
				expectedType = instance.lingeringPotionTypeID
			}
			if expectedType == 0 {
				t.Fatalf("%s entity type missing", tc.itemName)
			}
			stack := item.Stack{ItemID: potionID, Count: 2, PotionID: registry.PotionHarming + 1}
			baseX, floorY, baseZ := fluidBase(t, instance)
			placeDispenserForTest(t, instance, baseX, floorY, baseZ, dispenserBlockName, "east")
			setDispenserSlot(t, instance, baseX, floorY, baseZ, dispenserBlockName, 0, stack)

			triggerDispenser(t, instance, baseX, floorY, baseZ)

			instance.entityMu.Lock()
			arrowCount := len(instance.arrows)
			var projectile *arrowEntity
			for _, a := range instance.arrows {
				projectile = a
			}
			itemCount := len(instance.items)
			instance.entityMu.Unlock()
			if arrowCount != 1 || projectile == nil {
				t.Fatalf("potion projectiles = %d, want 1", arrowCount)
			}
			if projectile.TypeID != expectedType || !projectile.Splash || projectile.Lingering != tc.lingering {
				t.Fatalf("projectile = %+v, want type %d splash lingering=%v",
					projectile, expectedType, tc.lingering)
			}
			if projectile.PotionID != stack.PotionID || projectile.ItemID != potionID {
				t.Fatalf("projectile potion=%d item=%d, want potion=%d item=%d",
					projectile.PotionID, projectile.ItemID, stack.PotionID, potionID)
			}
			// 原版速度 1.375，散布 3；东向发射时 x 分量应接近 1.375。
			if projectile.VelX < 1.2 || projectile.VelX > 1.55 {
				t.Fatalf("projectile velocity x = %v, want ~1.375", projectile.VelX)
			}
			if remaining := dispenserSlot(t, instance, baseX, floorY, baseZ, 0); remaining.Count != 1 {
				t.Fatalf("dispenser slot after throw = %d, want 1", remaining.Count)
			}
			if itemCount != 0 {
				t.Fatalf("ejected items after throw = %d, want 0", itemCount)
			}
		})
	}
}

// TestDispenserEjectsNormalPotion 验证普通药水没有投掷发射行为，按原版回退
// 为默认弹出（消耗 1 件、生成掉落物、不产生药水投射物）。
func TestDispenserEjectsNormalPotion(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "DispNormalPotion")

	potion, err := item.FromName("minecraft:potion", 1)
	if err != nil {
		t.Fatal(err)
	}
	potion.PotionID = registry.PotionWater + 1
	baseX, floorY, baseZ := fluidBase(t, instance)
	placeDispenserForTest(t, instance, baseX, floorY, baseZ, dispenserBlockName, "east")
	setDispenserSlot(t, instance, baseX, floorY, baseZ, dispenserBlockName, 0, potion)

	triggerDispenser(t, instance, baseX, floorY, baseZ)

	instance.entityMu.Lock()
	arrowCount := len(instance.arrows)
	itemCount := len(instance.items)
	instance.entityMu.Unlock()
	if arrowCount != 0 {
		t.Fatalf("normal potion spawned %d projectiles, want 0", arrowCount)
	}
	if itemCount != 1 {
		t.Fatalf("ejected normal potion items = %d, want 1", itemCount)
	}
	if remaining := dispenserSlot(t, instance, baseX, floorY, baseZ, 0); !remaining.IsEmpty() {
		t.Fatalf("dispenser slot after eject = %+v, want empty", remaining)
	}
}
