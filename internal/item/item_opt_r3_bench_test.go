//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package item

import "testing"

func BenchmarkStackAppendSlotOptR3(b *testing.B) {
	s := Stack{
		ItemID:       100,
		Count:        1,
		Damage:       12,
		RepairCost:   3,
		CustomName:   "Blade",
		Enchantments: []EnchantmentEntry{{ID: 23, Level: 1}, {ID: 33, Level: 5}},
	}
	buf := make([]byte, 0, 128)
	b.ReportAllocs()
	for b.Loop() {
		buf = s.AppendSlot(buf[:0])
		if len(buf) == 0 {
			b.Fatal("empty")
		}
	}
}
