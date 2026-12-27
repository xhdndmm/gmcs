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

// testWrittenBook 构造一本带 written_book_content 组件的成书。
func testWrittenBook(t *testing.T, pages int32, generation int32) item.Stack {
	t.Helper()
	book, err := item.FromName("minecraft:written_book", 1)
	if err != nil {
		t.Fatal(err)
	}
	payload := protocol.AppendVarInt(nil, 4)
	payload = append(payload, []byte("Test")...)
	payload = append(payload, 0) // 无过滤标题
	payload = protocol.AppendVarInt(payload, 6)
	payload = append(payload, []byte("Author")...)
	payload = protocol.AppendVarInt(payload, generation)
	payload = protocol.AppendVarInt(payload, pages)
	for i := int32(0); i < pages; i++ {
		payload = protocol.AppendNBTString(payload, "page")
		payload = append(payload, 0)
	}
	payload = append(payload, 0) // resolved
	return book.WithComponent(item.ComponentWrittenBookContent, payload)
}

func mustItem(t *testing.T, name string, count int32) item.Stack {
	t.Helper()
	stack, err := item.FromName(name, count)
	if err != nil {
		t.Fatal(err)
	}
	return stack
}

// TestArmorDyeRecipe 验证皮革护甲与染料混合。
func TestArmorDyeRecipe(t *testing.T) {
	helmet := mustItem(t, "minecraft:leather_helmet", 1)
	red := mustItem(t, "minecraft:red_dye", 2)
	grid := []item.Stack{helmet, red}
	recipe, ok := specialCrafting(grid)
	if !ok {
		t.Fatal("未匹配护甲染色配方")
	}
	if _, ok := recipe.result.DyedColor(); !ok {
		t.Fatalf("结果缺少染色组件：%+v", recipe.result)
	}
	if recipe.consume[0] != 1 || recipe.consume[1] != 1 {
		t.Fatalf("消耗表 = %v", recipe.consume)
	}
}

// TestBannerDuplicateRecipe 验证图案旗帜 + 空白同色旗帜。
func TestBannerDuplicateRecipe(t *testing.T) {
	patterned := mustItem(t, "minecraft:white_banner", 1).
		WithBannerLayers([]item.BannerLayer{{Pattern: "minecraft:creeper", Color: 14}})
	blank := mustItem(t, "minecraft:white_banner", 1)
	recipe, ok := specialCrafting([]item.Stack{patterned, blank})
	if !ok {
		t.Fatal("未匹配旗帜复制配方")
	}
	layers, ok := recipe.result.BannerLayers()
	if !ok || len(layers) != 1 || layers[0].Pattern != "minecraft:creeper" {
		t.Fatalf("结果图案 = %+v (ok=%v)", layers, ok)
	}
	// 两面都有图案或都没图案时不能匹配。
	if _, ok := specialCrafting([]item.Stack{patterned, patterned}); ok {
		t.Fatal("两面都有图案时不应匹配")
	}
	if _, ok := specialCrafting([]item.Stack{blank, blank}); ok {
		t.Fatal("两面都无图案时不应匹配")
	}
}

// TestShieldDecorationRecipe 验证盾牌 + 图案旗帜。
func TestShieldDecorationRecipe(t *testing.T) {
	shield := mustItem(t, "minecraft:shield", 1)
	banner := mustItem(t, "minecraft:red_banner", 1).
		WithBannerLayers([]item.BannerLayer{{Pattern: "minecraft:border", Color: 0}})
	recipe, ok := specialCrafting([]item.Stack{shield, banner})
	if !ok {
		t.Fatal("未匹配盾牌装饰配方")
	}
	layers, ok := recipe.result.BannerLayers()
	if !ok || len(layers) != 1 {
		t.Fatalf("盾牌图案 = %+v (ok=%v)", layers, ok)
	}
	if color, ok := recipe.result.BaseColor(); !ok || color != 14 {
		t.Fatalf("盾牌底色 = %d (ok=%v)", color, ok)
	}
}

// TestBookCloningRecipe 验证成书 + 书与笔整栈消耗与代数 +1。
func TestBookCloningRecipe(t *testing.T) {
	book := testWrittenBook(t, 2, 0)
	writable := mustItem(t, "minecraft:writable_book", 3)
	recipe, ok := specialCrafting([]item.Stack{book, writable})
	if !ok {
		t.Fatal("未匹配书复制配方")
	}
	if recipe.result.Count != 3 {
		t.Fatalf("结果数量 = %d, want 3", recipe.result.Count)
	}
	content, ok := recipe.result.WrittenBookContent()
	if !ok || content.Generation != 1 || content.Pages != 2 {
		t.Fatalf("复制后内容 = %+v (ok=%v)", content, ok)
	}
	if recipe.consume[0] != 1 || recipe.consume[1] != -1 {
		t.Fatalf("消耗表 = %v", recipe.consume)
	}
	// 代数 ≥ 2 不可复制。
	old := testWrittenBook(t, 1, 2)
	if _, ok := specialCrafting([]item.Stack{old, writable}); ok {
		t.Fatal("代数 2 的成书不应可复制")
	}
}

// TestMapCloningAndExtendingRecipes 验证地图复制与缩放。
func TestMapCloningAndExtendingRecipes(t *testing.T) {
	filled := mustItem(t, "minecraft:filled_map", 1).WithMapID(5)
	empty := mustItem(t, "minecraft:map", 4)
	recipe, ok := specialCrafting([]item.Stack{filled, empty})
	if !ok {
		t.Fatal("未匹配地图复制配方")
	}
	if recipe.result.Count != 5 {
		t.Fatalf("复制数量 = %d, want 5", recipe.result.Count)
	}
	if id, ok := recipe.result.MapID(); !ok || id != 5 {
		t.Fatalf("复制后地图 ID = %d (ok=%v)", id, ok)
	}
	// 3×3：8 张纸 + 地图。
	grid := make([]item.Stack, 9)
	paper := mustItem(t, "minecraft:paper", 8)
	for i := range grid {
		grid[i] = paper
	}
	grid[4] = filled
	recipe, ok = specialCrafting(grid)
	if !ok {
		t.Fatal("未匹配地图缩放配方")
	}
	if flag, ok := recipe.result.MapPostProcessing(); !ok || flag != 1 {
		t.Fatalf("缩放后处理标记 = %d (ok=%v)", flag, ok)
	}
}

// TestFireworkRecipes 验证烟花之星与烟花火箭。
func TestFireworkRecipes(t *testing.T) {
	gunpowder := mustItem(t, "minecraft:gunpowder", 1)
	red := mustItem(t, "minecraft:red_dye", 1)
	feather := mustItem(t, "minecraft:feather", 1)
	recipe, ok := specialCrafting([]item.Stack{gunpowder, red, feather})
	if !ok {
		t.Fatal("未匹配烟花之星配方")
	}
	explosion, ok := recipe.result.FireworkExplosionComponent()
	if !ok || explosion.Shape != 4 || len(explosion.Colors) != 1 {
		t.Fatalf("烟花之星爆炸 = %+v (ok=%v)", explosion, ok)
	}
	paper := mustItem(t, "minecraft:paper", 1)
	gunpowder2 := mustItem(t, "minecraft:gunpowder", 2)
	rocketRecipe, ok := specialCrafting([]item.Stack{paper, gunpowder2, recipe.result})
	if !ok {
		t.Fatal("未匹配烟花火箭配方")
	}
	if rocketRecipe.result.Count != 3 {
		t.Fatalf("火箭数量 = %d, want 3", rocketRecipe.result.Count)
	}
	rocket, ok := rocketRecipe.result.Fireworks()
	if !ok || rocket.Flight != 2 || len(rocket.Explosions) != 1 {
		t.Fatalf("烟花火箭 = %+v (ok=%v)", rocket, ok)
	}
}

// TestLoomStateResult 验证织布机图案选择与结果计算。
func TestLoomStateResult(t *testing.T) {
	state := &loomState{selected: -1, synced: -1}
	banner := mustItem(t, "minecraft:white_banner", 1)
	dye := mustItem(t, "minecraft:red_dye", 1)
	patternItem := mustItem(t, "minecraft:creeper_banner_pattern", 1)
	state.setInput(loomBannerSlot, banner)
	state.setInput(loomDyeSlot, dye)
	state.setInput(loomPatternSlot, patternItem)
	result := state.result()
	layers, ok := result.BannerLayers()
	if !ok || len(layers) != 1 {
		t.Fatalf("织布机结果图案 = %+v (ok=%v)", layers, ok)
	}
	if layers[0].Pattern != "minecraft:creeper" || layers[0].Color != 14 {
		t.Fatalf("图案/颜色 = %+v", layers[0])
	}
	// 连续应用 6 层后不再出结果（原版上限 6 层）。
	banner = banner.WithBannerLayers([]item.BannerLayer{
		{Pattern: "minecraft:base", Color: 0}, {Pattern: "minecraft:base", Color: 1},
		{Pattern: "minecraft:base", Color: 2}, {Pattern: "minecraft:base", Color: 3},
		{Pattern: "minecraft:base", Color: 4}, {Pattern: "minecraft:base", Color: 5},
	})
	state.setInput(loomBannerSlot, banner)
	if !state.result().IsEmpty() {
		t.Fatal("6 层图案后不应再有结果")
	}
	// 消耗：banner/dye/pattern 各 1。
	state.setInput(loomBannerSlot, mustItem(t, "minecraft:white_banner", 1))
	state.setInput(loomDyeSlot, mustItem(t, "minecraft:red_dye", 2))
	state.setInput(loomPatternSlot, mustItem(t, "minecraft:creeper_banner_pattern", 2))
	state.consume()
	if !state.input(loomBannerSlot).IsEmpty() || state.input(loomDyeSlot).Count != 1 || state.input(loomPatternSlot).Count != 1 {
		t.Fatalf("消耗后输入 = %+v / %+v / %+v", state.input(loomBannerSlot), state.input(loomDyeSlot), state.input(loomPatternSlot))
	}
}

// TestCartographyState 验证制图台复制/缩放/锁定。
func TestCartographyState(t *testing.T) {
	instance, _ := newMapTestServer(t)
	mapState := instance.createMap(world.DimensionOverworld, 0, 0)
	state := &cartographyState{server: instance}
	mapItem := mustItem(t, "minecraft:filled_map", 1).WithMapID(mapState.ID)
	state.setInput(cartographyMapSlot, mapItem)
	state.setInput(cartographyAdditionSlot, mustItem(t, "minecraft:map", 1))
	result := state.result()
	if result.Count != 2 {
		t.Fatalf("复制数量 = %d, want 2", result.Count)
	}
	state.setInput(cartographyAdditionSlot, mustItem(t, "minecraft:paper", 1))
	result = state.result()
	if flag, ok := result.MapPostProcessing(); !ok || flag != 1 {
		t.Fatalf("纸的缩放标记 = %d (ok=%v)", flag, ok)
	}
	state.setInput(cartographyAdditionSlot, mustItem(t, "minecraft:glass_pane", 1))
	result = state.result()
	if flag, ok := result.MapPostProcessing(); !ok || flag != 0 {
		t.Fatalf("玻璃板的锁定标记 = %d (ok=%v)", flag, ok)
	}
	state.consume()
	if !state.input(cartographyMapSlot).IsEmpty() || !state.input(cartographyAdditionSlot).IsEmpty() {
		t.Fatal("取出结果后应消耗地图与添加物")
	}
}

// TestLecternWindowFlow 验证讲台放书/翻页/取书与方块状态。
func TestLecternWindowFlow(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.GameMode = "creative"
	instance, conn := joinServer(t, cfg, "Reader")
	x, y, z := buildSpotNearSpawn(t, instance)
	state, ok := registry.BlockStateIDs["minecraft:lectern"]
	if !ok {
		t.Fatal("缺少讲台方块状态")
	}
	if !instance.testWorld().SetBlock(x, y, z, state) {
		t.Fatal("无法放置讲台")
	}
	player := activeSession(t, instance, "Reader")
	book := testWrittenBook(t, 3, 0)
	player.inventory.Set(player.selectedHotbarSlot(), book)

	sendUseItemOn(t, conn, x, y, z, 1)
	waitFor(t, func() bool { return player.getLectern() != nil }, "讲台窗口应打开")
	windowID, menuType := openScreen(t, conn)
	wantMenu, ok := registry.StaticEntryID("minecraft:menu", "minecraft:lectern")
	if !ok || menuType != wantMenu {
		t.Fatalf("讲台菜单类型 = %d, want %d", menuType, wantMenu)
	}
	expectPlayPacket(t, conn, protocol.PlayPacketIDContainerSetContent)
	expectPlayPacket(t, conn, protocol.PlayPacketIDSetContainerProperty)

	entity, err := instance.testWorld().BlockEntityAt(x, y, z)
	if err != nil || len(entity.Items) != 1 {
		t.Fatalf("讲台方块实体未保存书：%+v (err=%v)", entity, err)
	}
	if blockState := instance.testWorld().BlockAt(x, y, z); blockState != mustLecternState(t, true) {
		t.Fatal("讲台 has_book 未置为 true")
	}

	sendContainerButtonClick(t, conn, windowID, lecternButtonNext)
	expectPlayPacket(t, conn, protocol.PlayPacketIDSetContainerProperty)
	// 页码先写入 lecternState，再由 flushLectern 同步到方块实体；等待两者
	// 都更新，避免测试在“窗口页码已变、方块实体尚未写回”的窗口内读取。
	waitFor(t, func() bool {
		st := player.getLectern()
		if st == nil {
			return false
		}
		page, _ := st.pageInfo()
		entity, err := instance.testWorld().BlockEntityAt(x, y, z)
		return err == nil && page == 1 && entity.LecternPage == 1
	}, "下一页后窗口与方块实体页码应为 1")
	entity, _ = instance.testWorld().BlockEntityAt(x, y, z)
	if entity.LecternPage != 1 {
		t.Fatalf("方块实体页码 = %d, want 1", entity.LecternPage)
	}

	// 创造模式取走书：书进入背包，讲台清空、has_book=false。
	// 窗口书槽清空与方块状态更新分属同一处理流程的不同步骤，等待两者都完成，
	// 避免在二者之间的瞬时窗口读到旧的 has_book=true。
	noBookState := mustLecternState(t, false)
	sendContainerButtonClick(t, conn, windowID, lecternButtonTakeBook)
	waitFor(t, func() bool {
		st := player.getLectern()
		if st == nil || !st.bookStack().IsEmpty() ||
			instance.testWorld().BlockAt(x, y, z) != noBookState {
			return false
		}
		entity, err := instance.testWorld().BlockEntityAt(x, y, z)
		return err == nil && len(entity.Items) == 0
	}, "取书后讲台书槽、has_book 与方块实体应同步清空")
	if state := instance.testWorld().BlockAt(x, y, z); state != noBookState {
		t.Fatal("取书后 has_book 应为 false")
	}
	if entity, _ := instance.testWorld().BlockEntityAt(x, y, z); len(entity.Items) != 0 {
		t.Fatal("取书后方块实体不应保留书")
	}
}

func mustLecternState(t *testing.T, hasBook bool) uint16 {
	t.Helper()
	value := "false"
	if hasBook {
		value = "true"
	}
	base, ok := registry.BlockStateIDs["minecraft:lectern"]
	if !ok {
		t.Fatal("缺少讲台方块状态")
	}
	state, ok := registry.LecternStateWithBook(base, hasBook)
	if !ok {
		t.Fatalf("无法构造 has_book=%s 的讲台状态", value)
	}
	return state
}

var _ = world.AirBlock

func TestDecoratedPotRecipe(t *testing.T) {
	brick, err := item.FromName("minecraft:brick", 1)
	if err != nil {
		t.Fatal(err)
	}
	grid := make([]item.Stack, 9)
	for _, slot := range []int{1, 3, 5, 7} {
		grid[slot] = brick
	}
	recipe, ok := specialCrafting(grid)
	if !ok {
		t.Fatal("decorated pot recipe did not match")
	}
	if name, _ := registry.ItemName(recipe.result.ItemID); name != "minecraft:decorated_pot" {
		t.Fatalf("decorated pot result = %s", name)
	}
	if decorations := recipe.result.PotDecorations(); decorations != [4]int32{brick.ItemID, brick.ItemID, brick.ItemID, brick.ItemID} {
		t.Fatalf("decorated pot decorations = %v, want four bricks", decorations)
	}
	for _, slot := range []int{1, 3, 5, 7} {
		if recipe.consume[slot] != 1 {
			t.Fatalf("pot slot %d consume = %d", slot, recipe.consume[slot])
		}
	}
	grid[0] = brick
	if _, ok := specialCrafting(grid); ok {
		t.Fatal("non-cross decorated pot recipe matched")
	}
}
