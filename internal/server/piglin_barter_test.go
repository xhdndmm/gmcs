//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// TestPiglinBarterTableValid 验证权重和、区间与全部物品/药水可解析。
func TestPiglinBarterTableValid(t *testing.T) {
	total := 0
	for _, entry := range piglinBarterTable {
		total += entry.weight
		if entry.min < 1 || entry.max < entry.min {
			t.Fatalf("invalid count range %+v", entry)
		}
		if _, err := item.FromName(entry.name, 1); err != nil {
			t.Fatalf("invalid item %q: %v", entry.name, err)
		}
		if entry.potion != "" {
			if _, ok := registryPotionID(entry.potion); !ok {
				t.Fatalf("invalid potion %q", entry.potion)
			}
		}
	}
	if total != piglinBarterTotalWeight {
		t.Fatalf("total weight = %d, want %d", total, piglinBarterTotalWeight)
	}
	if _, ok := piglinBarterEntryForRoll(-1); ok {
		t.Fatal("negative roll should fail")
	}
	if _, ok := piglinBarterEntryForRoll(piglinBarterTotalWeight); ok {
		t.Fatal("out-of-range roll should fail")
	}
}

// TestPiglinBarterInteraction 验证金锭被消耗且生成一个掉落物。
func TestPiglinBarterInteraction(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "Barterer")
	player := findSession(t, instance, "Barterer")
	gold, err := item.FromName("minecraft:gold_ingot", 1)
	if err != nil {
		t.Fatal(err)
	}
	slot := player.selectedHotbarSlot()
	player.inventory.Set(slot, gold)

	px, py, pz := instance.spawnPositionFor(world.DimensionOverworld)
	baseX, baseZ := int(math.Floor(px)), int(math.Floor(pz))
	clearCorridor(instance, baseX, int(math.Floor(py))-1, baseZ, 1, 5)
	piglin := instance.addMob(world.DimensionOverworld, mobPiglin, px+2, py, pz)
	piglin.Baby = false
	piglin.AgeTicks = 0
	instance.handleInteract(player, protocol.InteractDetails{
		TargetID: piglin.ID, Action: protocol.InteractActionInteract, Hand: 0,
	})
	if got := player.inventory.Get(slot); !got.IsEmpty() {
		t.Fatalf("gold not consumed: %+v", got)
	}
	instance.entityMu.Lock()
	count := len(instance.items)
	instance.entityMu.Unlock()
	if count != 0 {
		t.Fatalf("barter drops before admire delay = %d, want 0", count)
	}
	for i := 0; i < piglinBarterAdmireTicks; i++ {
		instance.tickMobs(nil)
	}
	instance.entityMu.Lock()
	count = len(instance.items)
	instance.entityMu.Unlock()
	if count != 1 {
		t.Fatalf("barter drops after admire delay = %d, want 1", count)
	}
}

func registryPotionID(name string) (int32, bool) {
	return registry.PotionIDByName(name)
}
