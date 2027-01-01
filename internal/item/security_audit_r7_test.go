//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package item

import "testing"

func TestSecurityR7InventorySetAndSetIfEmptyNormalizeEmptyStacks(t *testing.T) {
	var inv Inventory
	inv.Set(0, Stack{ItemID: 1, Count: -5})
	if got := inv.Get(0); got.ItemID != 0 || got.Count != 0 {
		t.Fatalf("expected Set to normalize negative count stack to Empty, got %+v", got)
	}
	inv.Set(1, Stack{ItemID: 42, Count: 0})
	if got := inv.Get(1); got.ItemID != 0 || got.Count != 0 {
		t.Fatalf("expected Set to normalize zero count stack to Empty, got %+v", got)
	}
	if !inv.SetIfEmpty(2, Stack{ItemID: 99, Count: -3}) {
		t.Fatal("expected SetIfEmpty on empty slot to return true")
	}
	if got := inv.Get(2); got.ItemID != 0 || got.Count != 0 {
		t.Fatalf("expected SetIfEmpty to normalize negative count stack to Empty, got %+v", got)
	}
}
