//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/world"
)

// 合成器破坏掉落测试：破坏合成器时把 9 个输入槽与输出槽的内容掉落到世界并
// 清理方块实体（不复制、不丢失），空合成器不掉出内容，掉落与游戏模式无关
// （只有合成器方块本身在创造模式不掉落）。
//
// 客户端是否收到这些掉落物的实体包不做验证（需要真实客户端）。

// crafterDrops 返回世界中全部掉落物的“物品 ID → 总数量”汇总。
func crafterDrops(instance *Server) map[int32]int32 {
	instance.entityMu.Lock()
	defer instance.entityMu.Unlock()
	totals := make(map[int32]int32, len(instance.items))
	for _, entity := range instance.items {
		totals[entity.Stack.ItemID] += entity.Stack.Count
	}
	return totals
}

// assertCrafterDrops 断言掉落汇总与期望完全一致（既不多也不少）。
func assertCrafterDrops(t *testing.T, instance *Server, want map[int32]int32) {
	t.Helper()
	got := crafterDrops(instance)
	if len(got) != len(want) {
		t.Fatalf("掉落汇总 = %v, want %v", got, want)
	}
	for itemID, count := range want {
		if got[itemID] != count {
			t.Fatalf("掉落汇总 = %v, want %v", got, want)
		}
	}
}

// assertCrafterBlockEntityCleared 断言坐标处不再保留方块实体内容。
func assertCrafterBlockEntityCleared(t *testing.T, instance *Server, pos [3]int) {
	t.Helper()
	entity, err := instance.testWorld().BlockEntityAt(pos[0], pos[1], pos[2])
	if err != nil {
		t.Fatalf("读取方块实体失败：%v", err)
	}
	if len(entity.Items) != 0 {
		t.Fatalf("破坏后仍残留方块实体内容：%+v", entity.Items)
	}
}

// crafterRuntimeStateLeft 报告坐标处是否残留合成器运行时状态
// （禁用槽位/上电沿锁存）。
func crafterRuntimeStateLeft(instance *Server, pos [3]int) bool {
	key := containerKey{dim: world.DimensionOverworld, x: pos[0], y: pos[1], z: pos[2]}
	instance.containerMu.Lock()
	defer instance.containerMu.Unlock()
	container := instance.containers[key]
	return container != nil && container.crafter != nil
}

// TestCrafterBreakDropsContents 验证破坏合成器时把 9 个输入槽与输出槽的内容
// 全部掉落到方块中心，且清理方块实体与服务器侧运行时状态（不复制、不丢失）。
func TestCrafterBreakDropsContents(t *testing.T) {
	rig := newCrafterRig(t)
	plank := mustItemID(t, "minecraft:oak_planks")
	diamond := mustItemID(t, "minecraft:diamond")
	stick := mustItemID(t, "minecraft:stick")
	var contents [crafterSlots]item.Stack
	contents[0] = item.Stack{ItemID: plank, Count: 2}
	contents[4] = item.Stack{ItemID: diamond, Count: 1}
	contents[crafterOutputSlot] = item.Stack{ItemID: stick, Count: 4}
	rig.setContents(t, contents)
	// 先建立服务器侧运行时状态（禁用槽位 + 上电沿锁存），破坏后应被清除。
	rig.rise(t)

	player := &session{server: rig.instance}
	w := rig.instance.testWorld()
	state := w.BlockAt(rig.pos[0], rig.pos[1], rig.pos[2])
	if rig.instance.playerBreakHooks(player, world.DimensionOverworld, w, rig.pos[0], rig.pos[1], rig.pos[2], state) {
		t.Fatal("合成器破坏不应由活塞联动处理")
	}

	// 合成结果（4 根木棍在输出槽）与全部输入槽内容都在：各掉落一次，不复制。
	assertCrafterDrops(t, rig.instance, map[int32]int32{plank: 2, diamond: 1, stick: 4})
	assertCrafterBlockEntityCleared(t, rig.instance, rig.pos)
	if crafterRuntimeStateLeft(rig.instance, rig.pos) {
		t.Fatal("破坏后不应残留合成器运行时状态（禁用槽位/上电沿锁存）")
	}
}

// TestCrafterBreakEmptyDropsNothing 验证空合成器破坏时不掉出任何物品
// （没有方块实体），且不留下方块实体。
func TestCrafterBreakEmptyDropsNothing(t *testing.T) {
	rig := newCrafterRig(t)
	player := &session{server: rig.instance}
	w := rig.instance.testWorld()
	state := w.BlockAt(rig.pos[0], rig.pos[1], rig.pos[2])
	if rig.instance.playerBreakHooks(player, world.DimensionOverworld, w, rig.pos[0], rig.pos[1], rig.pos[2], state) {
		t.Fatal("合成器破坏不应由活塞联动处理")
	}
	assertCrafterDrops(t, rig.instance, map[int32]int32{})
	assertCrafterBlockEntityCleared(t, rig.instance, rig.pos)
}

// TestCrafterBreakGameModeSemantics 验证破坏合成器的掉落与游戏模式无关：
// 方块实体内容（9 个输入槽与输出槽）在创造模式同样掉出（原版
// BaseContainerBlockEntity.preRemoveSideEffects 不看游戏模式），只有合成器
// 方块本身按原版规则在创造模式不掉落。
func TestCrafterBreakGameModeSemantics(t *testing.T) {
	crafterID := mustItemID(t, "minecraft:crafter")
	plank := mustItemID(t, "minecraft:oak_planks")
	for _, tc := range []struct {
		name     string
		gameMode uint8
		// wantCrafter 是合成器方块本身的掉落数量（创造模式不掉落方块）。
		wantCrafter int32
	}{
		{name: "生存", gameMode: uint8(config.GameModeSurvival), wantCrafter: 1},
		{name: "创造", gameMode: uint8(config.GameModeCreative), wantCrafter: 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rig := newCrafterRig(t)
			var contents [crafterSlots]item.Stack
			contents[0] = item.Stack{ItemID: plank, Count: 2}
			contents[3] = item.Stack{ItemID: plank, Count: 2}
			rig.setContents(t, contents)

			player := &session{server: rig.instance}
			player.setGameMode(tc.gameMode)
			w := rig.instance.testWorld()
			state := w.BlockAt(rig.pos[0], rig.pos[1], rig.pos[2])
			rig.instance.destroyBlockByPlayer(player, item.Empty(), world.DimensionOverworld,
				rig.pos[0], rig.pos[1], rig.pos[2], state)

			if got := w.BlockAt(rig.pos[0], rig.pos[1], rig.pos[2]); got != world.AirBlock {
				t.Fatalf("破坏后方块状态 = %d, want 空气", got)
			}
			want := map[int32]int32{plank: 4}
			if tc.wantCrafter > 0 {
				want[crafterID] = tc.wantCrafter
			}
			assertCrafterDrops(t, rig.instance, want)
			assertCrafterBlockEntityCleared(t, rig.instance, rig.pos)
		})
	}
}
