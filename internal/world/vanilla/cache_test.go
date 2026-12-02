//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import "testing"

// coordinateSum 构造 x + y + z 的密度函数图，用来观察缓存是否按原版坐标语义求值。
func coordinateSum() *Node {
	return &Node{Type: "add", Children: []*Node{
		{Type: "coordinate", RefName: "minecraft:x"},
		{Type: "add", Children: []*Node{
			{Type: "coordinate", RefName: "minecraft:y"},
			{Type: "coordinate", RefName: "minecraft:z"},
		}},
	}}
}

// TestFlatCacheMatchesQuartGrid 校验 FlatCache（euu$g）的两条原版语义：
// x/z 向下对齐到 4 的倍数，且子节点固定以 y=0 求值。
func TestFlatCacheMatchesQuartGrid(t *testing.T) {
	evaluator := NewEvaluator(nil)
	child := coordinateSum()
	node := &Node{Type: "flat_cache", Children: []*Node{child}}

	points := []Context{
		{X: 0, Y: 0, Z: 0},
		{X: 1, Y: 7, Z: 2},
		{X: 3, Y: -40, Z: 3},
		{X: 4, Y: 100, Z: 4},
		{X: -1, Y: 5, Z: -1},
		{X: -4, Y: -64, Z: -5},
		{X: 1023, Y: 319, Z: -2047},
	}
	for _, ctx := range points {
		snappedX := floorDiv(ctx.X, flatCacheCell) * flatCacheCell
		snappedZ := floorDiv(ctx.Z, flatCacheCell) * flatCacheCell
		want := float64(snappedX + snappedZ) // y 固定为 0
		if got := evaluator.Evaluate(node, ctx); got != want {
			t.Fatalf("%v 处 flat_cache = %v, want %v（4 格对齐且 y=0）", ctx, got, want)
		}
	}

	// 同一石英列的不同高度必须命中同一缓存值。
	first := evaluator.Evaluate(node, Context{X: 5, Y: -64, Z: 6})
	for _, y := range []int{-63, 0, 64, 319} {
		if got := evaluator.Evaluate(node, Context{X: 5, Y: y, Z: 6}); got != first {
			t.Fatalf("flat_cache 同一列 y=%d 取值 %v, want %v", y, got, first)
		}
	}
}

// TestCacheOnceRevalidatesOnCoordinateChange 校验 CacheOnce（euu$f）只缓存当前
// 格点：同一坐标重复引用不再求值，坐标变化后必须重新求值。
func TestCacheOnceRevalidatesOnCoordinateChange(t *testing.T) {
	evaluator := NewEvaluator(nil)
	child := coordinateSum()
	node := &Node{Type: "cache_once", Children: []*Node{child}}

	ctx := Context{X: 1, Y: 2, Z: 3}
	if got, want := evaluator.Evaluate(node, ctx), 6.0; got != want {
		t.Fatalf("首次求值 = %v, want %v", got, want)
	}
	// 把 y 坐标换成常量 100 后，同一坐标仍应返回缓存值
	// （等价于原版同一 F 内只算一次）。
	child.Children[1].Children[0] = &Node{Type: "constant", Value: 100}
	if got, want := evaluator.Evaluate(node, ctx), 6.0; got != want {
		t.Fatalf("同一坐标复用了错误的值：%v, want %v", got, want)
	}
	// 坐标变化必须重新求值：现在表达式为 x+100+z。
	if got, want := evaluator.Evaluate(node, Context{X: 2, Y: 2, Z: 3}), 105.0; got != want {
		t.Fatalf("坐标变化后 = %v, want %v", got, want)
	}
	if got, want := evaluator.Evaluate(node, Context{X: 1, Y: 2, Z: 3}), 104.0; got != want {
		t.Fatalf("切回旧坐标后 = %v, want %v（旧缓存已失效）", got, want)
	}
}

// TestCacheAllInCellMatchesPointwise 校验 CacheAllInCell（euu$e）逐方块结果与
// 直接求值一致，并确认同一格只建立一份数组、相邻格各自建立。
func TestCacheAllInCellMatchesPointwise(t *testing.T) {
	evaluator := NewEvaluatorWithCells(nil, 4, 8)
	child := coordinateSum()
	node := &Node{Type: "cache_all_in_cell", Children: []*Node{child}}

	checkCell := func(originX, originY, originZ int) {
		for localY := 0; localY < evaluator.cellHeight; localY++ {
			for localX := 0; localX < evaluator.cellWidth; localX++ {
				for localZ := 0; localZ < evaluator.cellWidth; localZ++ {
					ctx := Context{
						X: originX + localX,
						Y: originY + localY,
						Z: originZ + localZ,
					}
					want := evaluator.Evaluate(child, ctx)
					if got := evaluator.Evaluate(node, ctx); got != want {
						t.Fatalf("%v 处 cache_all_in_cell = %v, want %v", ctx, got, want)
					}
				}
			}
		}
	}

	checkCell(0, -8, 0)
	if len(evaluator.allCells) != 1 {
		t.Fatalf("同一格建立了 %d 份数组，want 1", len(evaluator.allCells))
	}
	// 负坐标按 floorDiv 落到 (-4, -8, -4) 这一格。
	checkCell(-4, -8, -4)
	if len(evaluator.allCells) != 2 {
		t.Fatalf("相邻格数组数 = %d, want 2", len(evaluator.allCells))
	}

	evaluator.ResetInterpolationCache()
	if len(evaluator.allCells) != 0 || len(evaluator.once) != 0 || len(evaluator.flatColumns) != 0 {
		t.Fatal("ResetInterpolationCache 未清空 cache_all_in_cell/cache_once/flat_cache")
	}
}
