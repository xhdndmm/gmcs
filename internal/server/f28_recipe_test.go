//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
)

// f28RecipeStack 按物品名创建测试堆栈（未知名直接失败）。
func f28RecipeStack(t *testing.T, name string, count int32) item.Stack {
	t.Helper()
	stack, err := item.FromName(name, count)
	if err != nil {
		t.Fatalf("创建物品 %s 失败：%v", name, err)
	}
	return stack
}

// f28RecipeTestServer 构造带配方书的最小服务器与会话；WorldDir 留空，
// 避免 /recipe 路径写 players.json。会话登记到 players 表，使 @s 目标可用。
func f28RecipeTestServer(t *testing.T) (*Server, *bytes.Buffer, *session) {
	t.Helper()
	cfg := config.Default()
	cfg.WorldDir = ""
	server := &Server{config: cfg}
	server.buildRecipeBook()
	if server.recipeBook == nil {
		t.Fatal("配方书未构建")
	}
	buffer := &bytes.Buffer{}
	player := &session{
		server: server,
		writer: buffer,
		name:   "Chef",
		uuid:   [16]byte{0x28, 0x72, 0x65, 0x63, 0x69, 0x70, 0x65},
	}
	player.markJoined()
	server.players = map[[16]byte]*session{player.uuid: player}
	return server, buffer, player
}

// f28RecipePacket 是一个从会话写缓冲读出的完整数据包。
type f28RecipePacket struct {
	id      int32
	payload []byte
}

// f28RecipeDrainPackets 读出缓冲中的全部数据包（含包 ID 的完整载荷）。
func f28RecipeDrainPackets(t *testing.T, buffer *bytes.Buffer) []f28RecipePacket {
	t.Helper()
	var packets []f28RecipePacket
	for buffer.Len() > 0 {
		payload, err := protocol.ReadPacketWithCompression(buffer, compressionThreshold)
		if err != nil {
			t.Fatalf("读取数据包失败：%v", err)
		}
		id, _, err := protocol.DecodeVarInt(payload)
		if err != nil {
			t.Fatalf("解析数据包 ID 失败：%v", err)
		}
		packets = append(packets, f28RecipePacket{id: id, payload: payload})
	}
	return packets
}

// f28RecipePacketEntryCount 解析 Recipe Book Add/Remove 的条目数量。
func f28RecipePacketEntryCount(t *testing.T, payload []byte) int32 {
	t.Helper()
	_, offset, err := protocol.DecodeVarInt(payload) // 包 ID
	if err != nil {
		t.Fatalf("解析包 ID：%v", err)
	}
	count, _, err := protocol.DecodeVarInt(payload[offset:])
	if err != nil {
		t.Fatalf("解析条目数：%v", err)
	}
	return count
}

// TestF28RecipeGiveTakeWildcard 验证 /recipe give|take 的 "*" 通配符：
// take * 下发移除全部显示条目的 Recipe Book Remove，并把 "*" 覆盖持久化为
// 全部加锁；give * 下发全部配方并清除覆盖（默认即全部解锁）。
func TestF28RecipeGiveTakeWildcard(t *testing.T) {
	server, buffer, player := f28RecipeTestServer(t)
	book := server.recipeBook
	all := int32(len(book.entries))
	source := commandSourceForSession(player)

	server.handleRecipeCommand(player, source, "take @s *")
	removeCount := int32(-1)
	for _, packet := range f28RecipeDrainPackets(t, buffer) {
		if packet.id == protocol.PlayPacketIDRecipeBookRemove {
			removeCount = f28RecipePacketEntryCount(t, packet.payload)
		}
	}
	if removeCount != all {
		t.Fatalf("take * 移除条目数 = %d, want %d", removeCount, all)
	}
	overrides := player.recipeOverrideSnapshot()
	if len(overrides) != 1 || overrides["*"] {
		t.Fatalf("take * 后配方覆盖 = %v, want {\"*\": false}", overrides)
	}
	records := storedRecipeOverrides(player)
	if len(records) != 1 || records[0].Name != "*" || records[0].Unlocked {
		t.Fatalf("take * 持久化记录 = %+v, want * 加锁", records)
	}
	restoredPlayer := &session{}
	server.restoreRecipeOverrides(restoredPlayer, records)
	if restored := restoredPlayer.recipeOverrideSnapshot(); len(restored) != 1 || restored["*"] {
		t.Fatalf("重连恢复的 * 覆盖 = %v, want 全部加锁", restored)
	}
	restore := server.playerRecipeRestorePackets(player)
	if len(restore) != 1 {
		t.Fatalf("take * 重连重放包数 = %d, want 1", len(restore))
	}
	id, _, err := protocol.DecodeVarInt(restore[0])
	if err != nil || id != protocol.PlayPacketIDRecipeBookRemove {
		t.Fatalf("重放包 ID = %d（%v），want 0x%x", id, err, protocol.PlayPacketIDRecipeBookRemove)
	}
	if count := f28RecipePacketEntryCount(t, restore[0]); count != all {
		t.Fatalf("重放移除条目数 = %d, want %d", count, all)
	}

	server.handleRecipeCommand(player, source, "give @s *")
	addCount := int32(-1)
	for _, packet := range f28RecipeDrainPackets(t, buffer) {
		if packet.id == protocol.PlayPacketIDRecipeBookAdd {
			addCount = f28RecipePacketEntryCount(t, packet.payload)
		}
	}
	if addCount != all {
		t.Fatalf("give * 下发条目数 = %d, want %d", addCount, all)
	}
	if overrides := player.recipeOverrideSnapshot(); len(overrides) != 0 {
		t.Fatalf("give * 后配方覆盖 = %v, want 空（默认全部解锁）", overrides)
	}
	if restore := server.playerRecipeRestorePackets(player); len(restore) != 0 {
		t.Fatalf("give * 后重连重放包数 = %d, want 0", len(restore))
	}
}

// TestF28RecipeCraftingRemainders 验证容器类原料的 crafting remainder：
// 原料格被消耗为空时空桶/玻璃瓶留在原格；原料格仍有余量时剩余物溢出，
// 由合成窗口放入玩家物品栏（原版 Item.Properties#craftRemainder）。
func TestF28RecipeCraftingRemainders(t *testing.T) {
	milk := f28RecipeStack(t, "minecraft:milk_bucket", 1)
	bucket := f28RecipeStack(t, "minecraft:bucket", 1)
	glass := f28RecipeStack(t, "minecraft:glass_bottle", 1)

	// 蛋糕配方：三个牛奶桶格消耗后各留下一个空桶，其余原料清空。
	sugar := f28RecipeStack(t, "minecraft:sugar", 1)
	egg := f28RecipeStack(t, "minecraft:egg", 1)
	wheat := f28RecipeStack(t, "minecraft:wheat", 1)
	cake := []item.Stack{
		milk, milk, milk,
		sugar, egg, sugar,
		wheat, wheat, wheat,
	}
	if result := craftingResultOfGrid(cake, 3); result.ItemID != f28RecipeStack(t, "minecraft:cake", 1).ItemID {
		t.Fatalf("蛋糕配方结果 = %+v, want 蛋糕", result)
	}
	if spilled := consumeCraftingGridWithRemainders(cake); len(spilled) != 0 {
		t.Fatalf("空格消耗不应产生溢出剩余物，got %+v", spilled)
	}
	for i := 0; i < 3; i++ {
		if cake[i].ItemID != bucket.ItemID || cake[i].Count != 1 {
			t.Fatalf("第 %d 格剩余物 = %+v, want 空桶 x1", i, cake[i])
		}
	}
	for i := 3; i < 9; i++ {
		if !cake[i].IsEmpty() {
			t.Fatalf("第 %d 格应被消耗清空，got %+v", i, cake[i])
		}
	}

	// 同一格有多份原料：消耗 1 个后格内仍有余量，剩余物进入溢出列表。
	stacked := []item.Stack{f28RecipeStack(t, "minecraft:honey_bottle", 2)}
	spilled := consumeCraftingGridWithRemainders(stacked)
	if stacked[0].ItemID != f28RecipeStack(t, "minecraft:honey_bottle", 1).ItemID || stacked[0].Count != 1 {
		t.Fatalf("蜂蜜瓶格消耗后 = %+v, want 蜂蜜瓶 x1", stacked[0])
	}
	if len(spilled) != 1 || spilled[0].ItemID != glass.ItemID || spilled[0].Count != 1 {
		t.Fatalf("蜂蜜瓶溢出剩余物 = %+v, want 玻璃瓶 x1", spilled)
	}

	// 合成窗口 apply 路径：单份奶桶留空桶在原格；仍有余量的蜂蜜瓶把
	// 玻璃瓶溢出到物品栏。
	honey := f28RecipeStack(t, "minecraft:honey_bottle", 2)
	state := newCraftingState(2)
	state.grid[0] = f28RecipeStack(t, "minecraft:milk_bucket", 1)
	state.grid[1] = honey
	backing := craftSlotBacking{player: &session{}, state: state, windowZero: true}
	working := make([]item.Stack, backing.SlotCount())
	for i := range working {
		working[i] = backing.Get(i)
	}
	backing.consumeGrid(working)
	if working[1].ItemID != bucket.ItemID || working[1].Count != 1 {
		t.Fatalf("单份原料格 = %+v, want 空桶 x1", working[1])
	}
	if working[2].ItemID != honey.ItemID || working[2].Count != 1 {
		t.Fatalf("多份原料格 = %+v, want 蜂蜜瓶 x1", working[2])
	}
	found := 0
	for slot := 9; slot < 45; slot++ {
		if working[slot].ItemID == glass.ItemID {
			found += int(working[slot].Count)
		}
	}
	if found != 1 {
		t.Fatalf("物品栏中的溢出玻璃瓶 = %d, want 1", found)
	}
}

// TestF28RecipePlaceUpToStackLimit 验证配方书摆料尊重目标格堆叠上限，且不会
// 把候选集合中的不同物品（标签原料，如任意木板）合并到同一堆栈而转换物品。
func TestF28RecipePlaceUpToStackLimit(t *testing.T) {
	planks := f28RecipeStack(t, "minecraft:oak_planks", 64)
	working := make([]item.Stack, 3)
	working[1] = planks
	working[2] = planks
	placeUpTo(working, 1, 3, []int32{planks.ItemID}, 0, 128)
	if working[0].ItemID != planks.ItemID || working[0].Count != 64 {
		t.Fatalf("目标格 = %+v, want 橡木木板 x64", working[0])
	}
	if working[2].Count != 64 {
		t.Fatalf("第二来源槽被多取：%+v, want 保留 64", working[2])
	}

	oak := f28RecipeStack(t, "minecraft:oak_planks", 5)
	birch := f28RecipeStack(t, "minecraft:birch_planks", 10)
	mixed := make([]item.Stack, 3)
	mixed[0] = f28RecipeStack(t, "minecraft:oak_planks", 2)
	mixed[1] = oak
	mixed[2] = birch
	placeUpTo(mixed, 1, 3, []int32{oak.ItemID, birch.ItemID}, 0, 64)
	if mixed[0].ItemID != oak.ItemID || mixed[0].Count != 7 {
		t.Fatalf("混合候选目标格 = %+v, want 橡木木板 x7", mixed[0])
	}
	if mixed[2].ItemID != birch.ItemID || mixed[2].Count != 10 {
		t.Fatalf("白桦木板来源被误合并：%+v, want 白桦木板 x10", mixed[2])
	}
}

// TestF28RecipeTransmuteKeepsContainerContents 验证 crafting_transmute
// （潜影盒/bundle 染色）保留输入物品的数据组件：容器内容与自定义名不丢失
// （原版 TransmuteRecipe.assemble 复制输入组件）。
func TestF28RecipeTransmuteKeepsContainerContents(t *testing.T) {
	shulker := f28RecipeStack(t, "minecraft:shulker_box", 1)
	shulker.CustomName = "Kit"
	shulker = shulker.WithContainerContents([]item.Stack{
		f28RecipeStack(t, "minecraft:diamond", 3),
	})
	result := craftingResultOfGrid([]item.Stack{
		shulker,
		f28RecipeStack(t, "minecraft:blue_dye", 1),
		{},
		{},
	}, 2)
	if result.ItemID != f28RecipeStack(t, "minecraft:blue_shulker_box", 1).ItemID || result.Count != 1 {
		t.Fatalf("染色潜影盒 = %+v, want 蓝色潜影盒 x1", result)
	}
	if result.CustomName != "Kit" {
		t.Fatalf("自定义名 = %q, want Kit", result.CustomName)
	}
	contents, ok := result.ContainerContents()
	if !ok || len(contents) != 1 || contents[0].ItemID != f28RecipeStack(t, "minecraft:diamond", 1).ItemID || contents[0].Count != 3 {
		t.Fatalf("潜影盒内容 = %+v（ok=%v），want 钻石 x3", contents, ok)
	}

	bundle := f28RecipeStack(t, "minecraft:bundle", 1)
	bundle = bundle.WithBundleContents([]item.Stack{
		f28RecipeStack(t, "minecraft:arrow", 5),
	})
	result = craftingResultOfGrid([]item.Stack{
		bundle,
		f28RecipeStack(t, "minecraft:red_dye", 1),
		{},
		{},
	}, 2)
	if result.ItemID != f28RecipeStack(t, "minecraft:red_bundle", 1).ItemID {
		t.Fatalf("染色 bundle = %+v, want 红色 bundle", result)
	}
	if items, ok := result.BundleContents(); !ok || len(items) != 1 ||
		items[0].ItemID != f28RecipeStack(t, "minecraft:arrow", 1).ItemID || items[0].Count != 5 {
		t.Fatalf("bundle 内容 = %+v（ok=%v），want 箭 x5", items, ok)
	}
}

// TestF28RecipeFireworkStarRejectsRepeatedMaterials 验证烟花之星配方拒绝重复的
// 火药/形状材料/萤石粉/钻石（原版 FireworkStarRecipe 用布尔标记，重复出现即
// 不匹配）；染料仍可多份。
func TestF28RecipeFireworkStarRejectsRepeatedMaterials(t *testing.T) {
	gunpowder := f28RecipeStack(t, "minecraft:gunpowder", 1)
	dye := f28RecipeStack(t, "minecraft:red_dye", 1)
	feather := f28RecipeStack(t, "minecraft:feather", 1)
	fireCharge := f28RecipeStack(t, "minecraft:fire_charge", 1)
	glowstone := f28RecipeStack(t, "minecraft:glowstone_dust", 1)
	diamond := f28RecipeStack(t, "minecraft:diamond", 1)
	fireworkStar, err := item.FromName("minecraft:firework_star", 1)
	if err != nil {
		t.Fatal(err)
	}
	grid := func(stacks ...item.Stack) []item.Stack {
		out := make([]item.Stack, 9)
		copy(out, stacks)
		return out
	}

	valid := grid(gunpowder, dye, feather)
	recipe, ok := specialCrafting(valid)
	if !ok || recipe.result.ItemID != fireworkStar.ItemID || recipe.result.Count != 1 {
		t.Fatalf("合法烟花之星配方 = %+v（ok=%v）", recipe.result, ok)
	}
	// 染料可多份：原版允许多个染料格混合颜色。
	blueDye := f28RecipeStack(t, "minecraft:blue_dye", 1)
	if _, ok := specialCrafting(grid(gunpowder, dye, blueDye, feather)); !ok {
		t.Fatal("多份染料应匹配烟花之星配方")
	}

	rejected := map[string][]item.Stack{
		"重复火药":  grid(gunpowder, gunpowder, dye),
		"重复形状":  grid(gunpowder, dye, feather, fireCharge),
		"重复萤石粉": grid(gunpowder, dye, glowstone, glowstone),
		"重复钻石":  grid(gunpowder, dye, diamond, diamond),
	}
	for name, ingredients := range rejected {
		if _, ok := specialCrafting(ingredients); ok {
			t.Fatalf("%s 应不匹配烟花之星配方", name)
		}
	}
}

// TestRecipeBookUnlockFilteringAndPersistence 核实配方书按已解锁集合过滤、
// /recipe take * + give <单条> 语义以及经由 players.json 持久化后的恢复结果。
func TestRecipeBookUnlockFilteringAndPersistence(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.Ops = []string{"Crafter"}
	instance, conn := joinServer(t, cfg, "Crafter")
	defer conn.Close()
	player := findSession(t, instance, "Crafter")

	if !player.hasUnlockedRecipe("minecraft:stick") {
		t.Fatal("默认应解锁 minecraft:stick")
	}
	instance.handleCommand(player, "/recipe take Crafter *")
	if player.hasUnlockedRecipe("minecraft:stick") || player.hasUnlockedRecipe("minecraft:torch") {
		t.Fatal("take * 后所有配方应处于未解锁状态")
	}
	instance.handleCommand(player, "/recipe give Crafter minecraft:stick")
	if !player.hasUnlockedRecipe("minecraft:stick") {
		t.Fatal("显式 give 后 minecraft:stick 应已解锁")
	}
	if player.hasUnlockedRecipe("minecraft:torch") {
		t.Fatal("未 give 的 minecraft:torch 应保持锁定")
	}

	// 持久化并恢复到新会话，验证过滤集合保持一致。
	saved := storedRecipeOverrides(player)
	rejoined := &session{server: instance, name: "Crafter", uuid: player.uuid}
	instance.restoreRecipeOverrides(rejoined, saved)
	if !rejoined.hasUnlockedRecipe("minecraft:stick") || rejoined.hasUnlockedRecipe("minecraft:torch") {
		t.Fatalf("重连恢复后配方解锁过滤不一致: stick=%v torch=%v",
			rejoined.hasUnlockedRecipe("minecraft:stick"), rejoined.hasUnlockedRecipe("minecraft:torch"))
	}
	packets := instance.playerRecipeRestorePackets(rejoined)
	if len(packets) != 2 {
		t.Fatalf("take * + give 单条重放包数 = %d, want 2 (Remove + Add)", len(packets))
	}
}
