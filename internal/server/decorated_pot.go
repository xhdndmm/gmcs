//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"log/slog"
	"sync"

	"gmcs/internal/item"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

const decoratedPotName = "minecraft:decorated_pot"

type r2007DecoratedPotTypeEntry struct {
	id int32
	ok bool
}

var r2007DecoratedPotTypeID = sync.OnceValue(func() r2007DecoratedPotTypeEntry {
	id, ok := registry.StaticEntryID("minecraft:block_entity_type", decoratedPotName)
	return r2007DecoratedPotTypeEntry{id: id, ok: ok}
})

type r2007DecoratedPotStackEntry struct {
	stack item.Stack
	ok    bool
}

var r2007DecoratedPotBaseStack = sync.OnceValue(func() r2007DecoratedPotStackEntry {
	stack, err := item.FromName(decoratedPotName, 1)
	if err != nil {
		return r2007DecoratedPotStackEntry{}
	}
	return r2007DecoratedPotStackEntry{stack: stack, ok: true}
})

// saveDecoratedPot 在放置装饰罐后把物品的 pot_decorations 组件写入方块实体。
func (s *Server) saveDecoratedPot(w *world.World, dim world.Dimension, x, y, z int, stack item.Stack) {
	if s == nil || w == nil || stack.IsEmpty() {
		return
	}
	if _, valid := world.SectionIndex(y); !valid {
		return
	}
	decorations := stack.PotDecorations()
	for i := range decorations {
		if decorations[i] < 0 {
			decorations[i] = 0
		}
	}
	entry := r2007DecoratedPotTypeID()
	if !entry.ok {
		return
	}
	if err := w.SetBlockEntity(x, y, z, world.BlockEntity{
		TypeID:         entry.id,
		PotDecorations: decorations,
	}); err != nil {
		slog.Error("保存装饰罐图案失败", "dimension", dim, "x", x, "y", y, "z", z, "error", err)
	}
}

// decoratedPotDropStack 从装饰罐方块实体生成带 pot_decorations 的掉落物。
func decoratedPotDropStack(w *world.World, x, y, z int) (item.Stack, bool) {
	if w == nil {
		return item.Stack{}, false
	}
	if _, valid := world.SectionIndex(y); !valid {
		return item.Stack{}, false
	}
	entity, err := w.BlockEntityAt(x, y, z)
	if err != nil || entity.PotDecorations == [4]int32{} {
		return item.Stack{}, false
	}
	decorations := entity.PotDecorations
	for i := range decorations {
		if decorations[i] < 0 {
			decorations[i] = 0
		}
	}
	base := r2007DecoratedPotBaseStack()
	if !base.ok {
		return item.Stack{}, false
	}
	stack := base.stack
	stack.SetPotDecorations(decorations[:])
	return stack, true
}
