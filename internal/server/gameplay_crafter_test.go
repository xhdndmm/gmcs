//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"testing"

	"gmcs/internal/item"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 合成器（minecraft:crafter）测试：3×3 配方合成、非配方不触发、红石上升沿
// 只触发一次、禁用槽位、输出槽满不合成与槽位内容持久化。
//
// 合成器的客户端窗口尚未接入（见 crafting.go 的合成器说明），因此本文件只
// 断言服务端权威状态：方块实体的槽位内容、掉落物与红石计划刻时序。
// 原版的计划刻延迟未在本环境核实，实现取 1 tick（crafterCraftDelayTicks）。

// crafterRig 是一次合成器测试的场地：合成器坐标与所在服务器。
type crafterRig struct {
	instance *Server
	pos      [3]int
}

// newCrafterRig 在出生点附近的空地上放置一台合成器。
func newCrafterRig(t *testing.T) *crafterRig {
	t.Helper()
	instance := newHopperTestServer(t)
	spawnX, _, spawnZ := instance.spawnPositionFor(world.DimensionOverworld)
	x, z := int(math.Floor(spawnX))+8, int(math.Floor(spawnZ))+8
	groundY := hopperTestPad(t, instance, x, z, 4)
	placeBlockAt(t, instance, x, groundY, z, crafterBlockName)
	return &crafterRig{instance: instance, pos: [3]int{x, groundY, z}}
}

// setPower 在合成器东侧放置或移除红石块，并按方块更新路径刷新红石
// （上电沿安排合成计划刻，断电沿清除上升沿锁存）。
func (rig *crafterRig) setPower(t *testing.T, on bool) {
	t.Helper()
	source := [3]int{rig.pos[0] + 1, rig.pos[1], rig.pos[2]}
	state := uint16(world.AirBlock)
	if on {
		state = registry.BlockStateIDs["minecraft:redstone_block"]
	}
	if !rig.instance.testWorld().SetBlock(source[0], source[1], source[2], state) {
		t.Fatalf("SetBlock(%d,%d,%d) 失败", source[0], source[1], source[2])
	}
	rig.instance.updateRedstoneAround(world.DimensionOverworld, source[0], source[1], source[2])
}

// rise 制造一次上电沿并推进红石计划刻（计划刻到点后合成一次）。
func (rig *crafterRig) rise(t *testing.T) {
	t.Helper()
	rig.setPower(t, true)
	rig.instance.tickRedstone()
}

// setContents 把槽位内容写入合成器的方块实体（0–8 输入槽，9 输出槽）。
func (rig *crafterRig) setContents(t *testing.T, stacks [crafterSlots]item.Stack) {
	t.Helper()
	items := make([]world.ContainerItem, crafterSlots)
	for i, stack := range stacks {
		items[i] = containerItemFromStack(stack)
	}
	if err := rig.instance.testWorld().SetBlockEntity(rig.pos[0], rig.pos[1], rig.pos[2], world.BlockEntity{
		TypeID: crafterBlockEntityTypeID(),
		Items:  items,
	}); err != nil {
		t.Fatal(err)
	}
}

// contents 读取合成器方块实体的槽位内容。
func (rig *crafterRig) contents(t *testing.T) [crafterSlots]item.Stack {
	t.Helper()
	entity, err := rig.instance.testWorld().BlockEntityAt(rig.pos[0], rig.pos[1], rig.pos[2])
	if err != nil {
		t.Fatal(err)
	}
	var out [crafterSlots]item.Stack
	for i := 0; i < crafterSlots && i < len(entity.Items); i++ {
		out[i] = stackFromContainer(entity.Items[i])
	}
	return out
}

// droppedCount 返回世界中掉落物的物品总数。
func (rig *crafterRig) droppedCount() int32 {
	rig.instance.entityMu.Lock()
	defer rig.instance.entityMu.Unlock()
	var total int32
	for _, entity := range rig.instance.items {
		total += entity.Stack.Count
	}
	return total
}

// TestCrafterCraftsOnceOnRisingEdge 验证合成主流程与“上升沿只触发一次”：
// 竖排两块橡木木板 → 4 根木棍；同一上电状态下的重复邻居变化不再合成；
// 断电再上电才再次合成（产物并入输出槽）。
func TestCrafterCraftsOnceOnRisingEdge(t *testing.T) {
	rig := newCrafterRig(t)
	plank := mustItemID(t, "minecraft:oak_planks")
	stick := mustItemID(t, "minecraft:stick")
	var contents [crafterSlots]item.Stack
	contents[0] = item.Stack{ItemID: plank, Count: 2}
	contents[3] = item.Stack{ItemID: plank, Count: 2}
	rig.setContents(t, contents)

	rig.rise(t)
	got := rig.contents(t)
	if got[crafterOutputSlot].ItemID != stick || got[crafterOutputSlot].Count != 4 {
		t.Fatalf("输出槽 = %+v, want 4 根木棍", got[crafterOutputSlot])
	}
	if got[0].Count != 1 || got[3].Count != 1 {
		t.Fatalf("输入槽 = %+v/%+v, want 各剩 1 块木板", got[0], got[3])
	}

	// 仍处于上电状态：邻居变化不得再次触发合成。
	rig.setPower(t, true)
	rig.instance.tickRedstone()
	got = rig.contents(t)
	if got[crafterOutputSlot].Count != 4 || got[0].Count != 1 || got[3].Count != 1 {
		t.Fatalf("上电状态重复变化后 = %+v, want 输出仍为 4 根木棍", got)
	}

	// 断电后再上电：第二次合成，产物并入输出槽。
	rig.setPower(t, false)
	rig.rise(t)
	got = rig.contents(t)
	if got[crafterOutputSlot].Count != 8 {
		t.Fatalf("输出槽 = %d, want 8 根木棍", got[crafterOutputSlot].Count)
	}
	if !got[0].IsEmpty() || !got[3].IsEmpty() {
		t.Fatalf("输入槽应被消耗完：%+v/%+v", got[0], got[3])
	}
	if dropped := rig.droppedCount(); dropped != 0 {
		t.Fatalf("掉落物 = %d, want 0（产物进入输出槽）", dropped)
	}
}

// TestCrafterIgnoresNonRecipe 验证合成格内容不匹配任何配方时什么都不做：
// 不消耗输入、不产生输出、不掉落。
func TestCrafterIgnoresNonRecipe(t *testing.T) {
	rig := newCrafterRig(t)
	diamond := mustItemID(t, "minecraft:diamond")
	coal := mustItemID(t, "minecraft:coal")
	var contents [crafterSlots]item.Stack
	contents[0] = item.Stack{ItemID: diamond, Count: 1}
	contents[1] = item.Stack{ItemID: coal, Count: 1}
	rig.setContents(t, contents)

	rig.rise(t)
	got := rig.contents(t)
	if got[0].ItemID != diamond || got[0].Count != 1 || got[1].ItemID != coal || got[1].Count != 1 {
		t.Fatalf("非配方输入被改动：%+v/%+v", got[0], got[1])
	}
	if !got[crafterOutputSlot].IsEmpty() {
		t.Fatalf("输出槽 = %+v, want 空", got[crafterOutputSlot])
	}
	if dropped := rig.droppedCount(); dropped != 0 {
		t.Fatalf("掉落物 = %d, want 0", dropped)
	}
}

// TestCrafterDisabledSlot 验证禁用槽位既不参与配方匹配也不被消耗：
// 三块木板竖排不匹配木棍配方；禁用其中一块后匹配并只消耗另外两块。
func TestCrafterDisabledSlot(t *testing.T) {
	rig := newCrafterRig(t)
	plank := mustItemID(t, "minecraft:oak_planks")
	stick := mustItemID(t, "minecraft:stick")
	var contents [crafterSlots]item.Stack
	for _, slot := range []int{0, 3, 6} {
		contents[slot] = item.Stack{ItemID: plank, Count: 1}
	}
	rig.setContents(t, contents)

	rig.rise(t)
	if got := rig.contents(t); !got[crafterOutputSlot].IsEmpty() {
		t.Fatalf("三块木板不应匹配木棍配方：%+v", got[crafterOutputSlot])
	}

	rig.setPower(t, false)
	if !rig.instance.setCrafterSlotDisabled(world.DimensionOverworld, rig.pos, 6, true) {
		t.Fatal("禁用合成器槽位失败")
	}
	rig.rise(t)
	got := rig.contents(t)
	if got[crafterOutputSlot].ItemID != stick || got[crafterOutputSlot].Count != 4 {
		t.Fatalf("输出槽 = %+v, want 4 根木棍", got[crafterOutputSlot])
	}
	if !got[0].IsEmpty() || !got[3].IsEmpty() {
		t.Fatalf("启用的输入槽应被消耗：%+v/%+v", got[0], got[3])
	}
	if got[6].ItemID != plank || got[6].Count != 1 {
		t.Fatalf("禁用槽位不应被消耗：%+v", got[6])
	}
}

// TestCrafterOutputFullSkipsCraft 验证输出槽放不下产物时本次不合成：
// 输入不消耗、输出槽不变、不掉落。
func TestCrafterOutputFullSkipsCraft(t *testing.T) {
	plankID := mustItemID(t, "minecraft:oak_planks")
	stickID := mustItemID(t, "minecraft:stick")
	outputs := map[string]item.Stack{
		"同种物品已满": {ItemID: stickID, Count: 64},
		"不同物品占用": {ItemID: mustItemID(t, "minecraft:diamond"), Count: 1},
	}
	for name, output := range outputs {
		t.Run(name, func(t *testing.T) {
			rig := newCrafterRig(t)
			var contents [crafterSlots]item.Stack
			contents[0] = item.Stack{ItemID: plankID, Count: 2}
			contents[3] = item.Stack{ItemID: plankID, Count: 2}
			contents[crafterOutputSlot] = output
			rig.setContents(t, contents)

			rig.rise(t)
			got := rig.contents(t)
			if got[0].Count != 2 || got[3].Count != 2 {
				t.Fatalf("输入槽应保持 2 块木板：%+v/%+v", got[0], got[3])
			}
			if got[crafterOutputSlot].ItemID != output.ItemID || got[crafterOutputSlot].Count != output.Count {
				t.Fatalf("输出槽 = %+v, want %+v", got[crafterOutputSlot], output)
			}
			if dropped := rig.droppedCount(); dropped != 0 {
				t.Fatalf("掉落物 = %d, want 0（输出槽满则不掉）", dropped)
			}
		})
	}
}

// TestCrafterContentsPersistInBlockEntity 验证合成结果写入区块方块实体并可
// 在服务器侧运行时状态丢失后恢复（槽位内容以方块实体为唯一权威）。
func TestCrafterContentsPersistInBlockEntity(t *testing.T) {
	rig := newCrafterRig(t)
	plank := mustItemID(t, "minecraft:oak_planks")
	stick := mustItemID(t, "minecraft:stick")
	var contents [crafterSlots]item.Stack
	contents[0] = item.Stack{ItemID: plank, Count: 2}
	contents[3] = item.Stack{ItemID: plank, Count: 2}
	rig.setContents(t, contents)

	rig.rise(t)
	entity, err := rig.instance.testWorld().BlockEntityAt(rig.pos[0], rig.pos[1], rig.pos[2])
	if err != nil {
		t.Fatal(err)
	}
	if entity.TypeID != crafterBlockEntityTypeID() {
		t.Fatalf("方块实体类型 = %d, want %d", entity.TypeID, crafterBlockEntityTypeID())
	}
	if entity.Items[crafterOutputSlot].ItemID != stick || entity.Items[crafterOutputSlot].Count != 4 {
		t.Fatalf("输出槽未持久化：%+v", entity.Items[crafterOutputSlot])
	}
	if entity.Items[0].Count != 1 || entity.Items[3].Count != 1 {
		t.Fatalf("输入槽未持久化：%+v/%+v", entity.Items[0], entity.Items[3])
	}

	// 模拟重新加载：丢弃服务器侧运行时状态（禁用槽位/上电锁存），
	// 槽位内容仍从方块实体恢复并参与下一次合成。
	key := containerKey{dim: world.DimensionOverworld, x: rig.pos[0], y: rig.pos[1], z: rig.pos[2]}
	rig.instance.containerMu.Lock()
	delete(rig.instance.containers, key)
	rig.instance.containerMu.Unlock()
	rig.setPower(t, false)
	rig.rise(t)
	got := rig.contents(t)
	if got[crafterOutputSlot].Count != 8 {
		t.Fatalf("重载后输出槽 = %d, want 8 根木棍", got[crafterOutputSlot].Count)
	}
	if !got[0].IsEmpty() || !got[3].IsEmpty() {
		t.Fatalf("重载后输入槽应被消耗完：%+v/%+v", got[0], got[3])
	}
}

// TestCrafterRuntimeStateNotReusedAsContainerWindow 验证合成器残留的运行时状态
// 不会被子后来放置的容器窗口复用（registerViewer 必须重建窗口状态）。
func TestCrafterRuntimeStateNotReusedAsContainerWindow(t *testing.T) {
	rig := newCrafterRig(t)
	rig.rise(t) // 建立合成器运行时状态（禁用槽位/上电锁存）
	key := containerKey{dim: world.DimensionOverworld, x: rig.pos[0], y: rig.pos[1], z: rig.pos[2]}
	rig.instance.containerMu.Lock()
	registered := rig.instance.containers[key]
	rig.instance.containerMu.Unlock()
	if registered == nil || registered.crafter == nil {
		t.Fatal("上电沿后应建立合成器运行时状态")
	}

	def := rig.instance.containerDefs["minecraft:chest"]
	if def == nil {
		t.Fatal("缺少箱子容器定义")
	}
	player := &session{server: rig.instance}
	container := rig.instance.registerViewer(world.DimensionOverworld, rig.pos[0], rig.pos[1], rig.pos[2],
		def, make([]item.Stack, def.Slots), player)
	if container == registered {
		t.Fatal("容器窗口不应复用合成器的运行时状态")
	}
	if container.crafter != nil || len(container.slots) != def.Slots {
		t.Fatalf("窗口状态 = %+v, want %d 个槽位且无合成器状态", container, def.Slots)
	}
}
