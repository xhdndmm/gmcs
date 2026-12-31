//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package item

import (
	"math"
	"testing"

	"gmcs/internal/registry"
)

func TestSecurityRound4DamageAndRepairNoInt32Overflow(t *testing.T) {
	pickID, err := registry.ItemID("minecraft:diamond_pickaxe")
	if err != nil {
		t.Skip("diamond_pickaxe not in registry")
	}
	inv := &Inventory{}
	inv.Set(0, Stack{ItemID: pickID, Count: 1, Damage: 10})

	_, _, damaged := inv.Damage(0, math.MaxInt32)
	if !damaged {
		t.Fatal("expected Damage with MaxInt32 to succeed and break item")
	}
	if !inv.Get(0).IsEmpty() {
		t.Fatalf("expected item to break on MaxInt32 damage, got %+v", inv.Get(0))
	}

	inv.Set(1, Stack{ItemID: pickID, Count: 1, Damage: 10})
	repaired, used, repairedOK := inv.Repair(1, math.MaxInt32)
	if !repairedOK {
		t.Fatal("expected Repair with MaxInt32 points to succeed")
	}
	if repaired.Damage != 0 || used != 5 {
		t.Fatalf("got damage=%d used=%d, want damage=0 used=5", repaired.Damage, used)
	}
}
