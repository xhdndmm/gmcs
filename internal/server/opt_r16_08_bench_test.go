package server

import (
	"testing"

	"gmcs/internal/item"
	"gmcs/internal/registry"
)

type r1608BenchBacking struct {
	slots int
}

func (b r1608BenchBacking) SlotCount() int                { return b.slots }
func (b r1608BenchBacking) Get(int) item.Stack            { return item.Empty() }
func (b r1608BenchBacking) Set(int, item.Stack)           {}
func (b r1608BenchBacking) Supported(int) bool            { return true }
func (b r1608BenchBacking) CanPlace(int, item.Stack) bool { return true }
func (b r1608BenchBacking) SlotLimit(int) int32           { return 64 }

func BenchmarkR1608EnchantLevelEmpty(b *testing.B) {
	stack := item.Stack{ItemID: 1, Count: 1}
	ids := enchants()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = enchantLevel(stack, ids.sharpness)
	}
}

func BenchmarkR1608MeleeEnchantDamageUnenchanted(b *testing.B) {
	s := &Server{}
	stack := item.Stack{ItemID: 1, Count: 1}
	m := &mob{}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = s.meleeEnchantDamage(stack, m)
	}
}

func BenchmarkR1608AnvilMergeEnchantments(b *testing.B) {
	sharp, _ := registry.EnchantmentID("minecraft:sharpness")
	unb, _ := registry.EnchantmentID("minecraft:unbreaking")
	swordID, _ := registry.ItemID("minecraft:diamond_sword")
	bookID, _ := registry.ItemID("minecraft:enchanted_book")
	input := item.Stack{
		ItemID: swordID,
		Count:  1,
		Enchantments: []item.EnchantmentEntry{
			{ID: sharp, Level: 2},
			{ID: unb, Level: 1},
		},
	}
	add := item.Stack{
		ItemID: bookID,
		Count:  1,
		Enchantments: []item.EnchantmentEntry{
			{ID: sharp, Level: 2},
			{ID: unb, Level: 2},
		},
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = anvilMergeEnchantments(input, add, true, false)
	}
}

func BenchmarkR1608GrindstoneRemoveNonCurses(b *testing.B) {
	sharp, _ := registry.EnchantmentID("minecraft:sharpness")
	unb, _ := registry.EnchantmentID("minecraft:unbreaking")
	swordID, _ := registry.ItemID("minecraft:diamond_sword")
	stack := item.Stack{
		ItemID: swordID,
		Count:  1,
		Enchantments: []item.EnchantmentEntry{
			{ID: sharp, Level: 3},
			{ID: unb, Level: 2},
		},
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = grindstoneRemoveNonCurses(stack)
	}
}

func BenchmarkR1608GrindstoneMergeEnchantments(b *testing.B) {
	sharp, _ := registry.EnchantmentID("minecraft:sharpness")
	unb, _ := registry.EnchantmentID("minecraft:unbreaking")
	base := []item.EnchantmentEntry{{ID: sharp, Level: 3}, {ID: unb, Level: 1}}
	extra := []item.EnchantmentEntry{{ID: sharp, Level: 2}, {ID: unb, Level: 3}}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = grindstoneMergeEnchantments(base, extra)
	}
}

func BenchmarkR1608EnchantingResults(b *testing.B) {
	swordID, _ := registry.ItemID("minecraft:diamond_sword")
	stack := item.Stack{ItemID: swordID, Count: 1}
	var rng javaRandom
	var listBuf [64]enchantmentInstance
	var resultBuf [8]enchantmentInstance
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = r1608EnchantingResultsInto(&rng, 12345, stack, 2, 30, listBuf[:0], resultBuf[:0])
	}
}

func BenchmarkR1608QuickMoveArea(b *testing.B) {
	backing := r1608BenchBacking{slots: 36}
	working := make([]item.Stack, 36)
	stone := item.Stack{ItemID: 1, Count: 16}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		working[20] = item.Empty()
		working[35] = item.Empty()
		_, _ = quickMoveArea(backing, working, stone, 0, 36, true)
	}
}
