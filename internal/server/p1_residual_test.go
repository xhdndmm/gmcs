//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/mcnbt"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

func newP1TestServer(t *testing.T) *Server {
	t.Helper()
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = instance.testWorld().Close() })
	w := instance.testWorld()
	for x := 0; x < 16; x++ {
		for z := 0; z < 16; z++ {
			for y := 60; y <= 68; y++ {
				w.SetBlock(x, y, z, world.AirBlock)
			}
			w.SetBlock(x, 63, z, world.StoneBlock)
		}
	}
	return instance
}

func joinP1Server(t *testing.T, name string) (*Server, *session) {
	t.Helper()
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, name)
	return instance, findSession(t, instance, name)
}

func TestP1HeadWallPlacementSupportDropAndProfile(t *testing.T) {
	instance, player := joinP1Server(t, "P1Head")
	w := instance.testWorld()
	const bx, by, bz = 8, 64, 8
	w.SetBlock(bx, by, bz, world.StoneBlock)
	w.SetBlock(bx+1, by, bz, world.AirBlock)
	stack, err := item.FromName("minecraft:player_head", 1)
	if err != nil {
		t.Fatal(err)
	}
	var uuid [16]byte
	uuid[0] = 0x2A
	stack = stack.WithPlayerProfile(item.PlayerProfile{
		Name: "WallOwner", UUID: uuid,
		Properties: []item.ProfileProperty{{Name: "textures", Value: "wallskin"}},
	})
	player.inventory.Set(player.selectedHotbarSlot(), stack)
	player.setPlayerPosition(float64(bx)+2.5, float64(by)+1, float64(bz)+0.5, 0, 0)
	instance.handleUseItemOn(player, protocol.UseItemOn{
		Hand: 0, X: bx, Y: by, Z: bz, Direction: 5,
		CursorX: 1, CursorY: 0.5, CursorZ: 0.5, Sequence: 1,
	})
	state := w.BlockAtNoLoad(bx+1, by, bz)
	name, _ := registry.BlockNameByState(state)
	if name != "minecraft:player_wall_head" {
		t.Fatalf("placed wall head = %q, want player_wall_head", name)
	}
	facing, ok := wallHeadFacingOf(state)
	if !ok || facing != "east" {
		t.Fatalf("wall head facing = %q ok=%v, want east", facing, ok)
	}
	entity, err := w.BlockEntityAt(bx+1, by, bz)
	if err != nil || entity.ProfileName != "WallOwner" || entity.ProfileUUID != uuid {
		t.Fatalf("wall head block entity = %+v err=%v", entity, err)
	}
	// 支撑方块移除后墙面头颅掉落并清理方块实体。
	w.SetBlock(bx, by, bz, world.AirBlock)
	instance.dropUnsupportedAttachedBlocks(world.DimensionOverworld, bx, by, bz)
	if w.BlockAtNoLoad(bx+1, by, bz) != world.AirBlock {
		t.Fatal("wall head should be removed with support")
	}
	if removed, _ := w.BlockEntityAt(bx+1, by, bz); removed.TypeID != 0 || removed.ProfileName != "" {
		t.Fatalf("wall head block entity should be removed, got %+v", removed)
	}
	instance.entityMu.Lock()
	defer instance.entityMu.Unlock()
	for _, drop := range instance.items {
		profile, present, valid := drop.Stack.PlayerProfile()
		if present && valid && profile.Name == "WallOwner" && profile.UUID == uuid {
			if drop.PickupDelayTicks != itemPickupDelayMining {
				t.Fatalf("head drop pickup delay = %d, want %d", drop.PickupDelayTicks, itemPickupDelayMining)
			}
			return
		}
	}
	t.Fatal("wall head support drop did not preserve profile")
}

func TestP1HeadNestedProfileDataMutation(t *testing.T) {
	instance, player := joinP1Server(t, "P1Data")
	w := instance.testWorld()
	headState := registry.BlockStateIDs["minecraft:player_head"]
	const bx, by, bz = 8, 64, 8
	w.SetBlock(bx, by, bz, headState)
	var uuid [16]byte
	uuid[0] = 0x55
	if err := w.SetBlockEntity(bx, by, bz, world.BlockEntity{
		TypeID: 16, ProfileName: "Old", ProfileUUID: uuid,
		ProfileProperties: []world.BlockEntityProfileProperty{{Name: "textures", Value: "oldskin"}},
	}); err != nil {
		t.Fatal(err)
	}
	source := commandSource{dim: world.DimensionOverworld}
	instance.handleDataBlockMutation(player, source, "modify", []string{"modify", "block", "8", "64", "8", "profile.properties[0].value", "set", `"newskin"`})
	entity, err := w.BlockEntityAt(bx, by, bz)
	if err != nil {
		t.Fatal(err)
	}
	if len(entity.ProfileProperties) != 1 || entity.ProfileProperties[0].Value != "newskin" {
		t.Fatalf("nested profile modify = %+v", entity.ProfileProperties)
	}
	instance.handleDataBlockMutation(player, source, "merge", []string{"merge", "block", "8", "64", "8", `{profile:{name:"NewName"}}`})
	entity, err = w.BlockEntityAt(bx, by, bz)
	if err != nil || entity.ProfileName != "NewName" {
		t.Fatalf("profile merge = %+v err=%v", entity, err)
	}
	instance.handleDataBlockMutation(player, source, "remove", []string{"remove", "block", "8", "64", "8", "profile"})
	entity, err = w.BlockEntityAt(bx, by, bz)
	if err == nil && (entity.ProfileName != "" || len(entity.ProfileProperties) > 0) {
		t.Fatalf("profile remove left %+v", entity)
	}
}

func TestP1BlockEntityDataFieldsAndItemComponents(t *testing.T) {
	stack, err := item.FromName("minecraft:diamond_sword", 1)
	if err != nil {
		t.Fatal(err)
	}
	stack.Damage = 7
	stack.CustomName = "Blade"
	stack.Enchantments = []item.EnchantmentEntry{{ID: 33, Level: 5}}
	stack.TrimPattern = "minecraft:bolt"
	stack.TrimMaterial = "minecraft:gold"
	stateID, _ := registry.ItemID("minecraft:diamond_sword")
	slot := containerItemFromStack(stack)
	entries := []world.ContainerItem{{ItemID: stateID, Count: 1}}
	entries[0] = slot
	entity := world.BlockEntity{TypeID: 1, Items: entries, LecternPage: 4}
	data := blockEntityData(entity)
	value, _, err := selectCommandData(data, "Items[0].components")
	if err != nil || !containsAll(value, "minecraft:damage:7", "minecraft:enchantments", "minecraft:trim", "minecraft:custom_name") {
		t.Fatalf("components output = %q err=%v", value, err)
	}
	instance, player := joinP1Server(t, "P1Comp")
	// 解析回写后组件仍完整。
	if err := applyBlockEntityField(&entity, "Items[0].components", value, "set"); err != nil {
		t.Fatalf("set components: %v", err)
	}
	parsed := stackFromContainer(entity.Items[0])
	if parsed.Damage != 7 || parsed.CustomName != "Blade" || len(parsed.Enchantments) != 1 || parsed.TrimPattern != "minecraft:bolt" {
		t.Fatalf("components roundtrip = %+v", parsed)
	}
	// 各特殊方块字段的 get / modify / remove。
	w := instance.testWorld()
	const bx, by, bz = 8, 64, 8
	w.SetBlock(bx, by, bz, registry.BlockStateIDs["minecraft:campfire"])
	if err := w.SetBlockEntity(bx, by, bz, world.BlockEntity{
		TypeID: 1, CampfireCookProgress: [4]int32{1, 2, 3, 4}, CampfireCookTotal: [4]int32{600, 600, 600, 600},
	}); err != nil {
		t.Fatal(err)
	}
	source := commandSource{dim: world.DimensionOverworld}
	instance.handleDataBlockMutation(player, source, "modify", []string{"modify", "block", "8", "64", "8", "CookingTimes", "set", "[I;5,6,7,8]"})
	entity, err = w.BlockEntityAt(bx, by, bz)
	if err != nil || entity.CampfireCookProgress != [4]int32{5, 6, 7, 8} {
		t.Fatalf("CookingTimes = %+v err=%v", entity.CampfireCookProgress, err)
	}
	instance.handleDataBlockMutation(player, source, "remove", []string{"remove", "block", "8", "64", "8", "CookingTotalTimes"})
	entity, _ = w.BlockEntityAt(bx, by, bz)
	if entity.CampfireCookTotal != [4]int32{} {
		t.Fatalf("CookingTotalTimes remove = %+v", entity.CampfireCookTotal)
	}
}

func containsAll(value string, parts ...string) bool {
	for _, part := range parts {
		found := false
		for i := 0; i+len(part) <= len(value); i++ {
			if value[i:i+len(part)] == part {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}

// TestP1ExplosionDropProbabilityAndVelocityBoundary 验证 power=0 不产生方块
// 掉落、power=1 必掉且掉落物速度/拾取延迟在既有范围内。
// TestP1BlockBreakChainEnchantmentCombinations 覆盖一次完整生存破坏链里
// 多附魔的组合：精准采集优先于时运并掉落方块本身，效率不改变掉落，
// 不灭按逐点概率决定是否免除耐久损耗；道具耐久与右键/破坏后的槽位同步
// 均走 destroyBlockByPlayer 的真实路径。
func TestP1BlockBreakChainEnchantmentCombinations(t *testing.T) {
	instance, player := joinP1Server(t, "P1BreakEnch")
	w := instance.testWorld()
	oreState, err := registry.BlockStateID("minecraft:diamond_ore")
	if err != nil {
		t.Fatalf("缺少钻石矿方块：%v", err)
	}
	if !instance.itemsEnabled || !instance.rules.doTileDrops.Load() {
		t.Skip("当前测试服务器未启用掉落物或方块掉落规则")
	}
	silk := mustEnchantmentID(t, "minecraft:silk_touch")
	fortune := mustEnchantmentID(t, "minecraft:fortune")
	efficiency := mustEnchantmentID(t, "minecraft:efficiency")
	unbreaking := mustEnchantmentID(t, "minecraft:unbreaking")
	pick := testStack(t, "minecraft:diamond_pickaxe", 1).
		WithEnchantment(silk, 1).
		WithEnchantment(fortune, 3).
		WithEnchantment(efficiency, 5).
		WithEnchantment(unbreaking, 1)
	slot := player.selectedHotbarSlot()
	player.inventory.Set(slot, pick)
	player.setPlayerPosition(8.5, 64, 8.5, 0, 0)
	dropCount := func(want string) int {
		instance.entityMu.Lock()
		defer instance.entityMu.Unlock()
		count := 0
		for _, entity := range instance.items {
			if entity == nil || entity.Dim != world.DimensionOverworld {
				continue
			}
			if name, ok := registry.ItemName(entity.Stack.ItemID); ok && name == want {
				count++
			}
		}
		return count
	}
	// 连续破坏 3 个钻石矿；每轮把随机状态固定到「生成掉落速度的两次抽样」
	// 之后不灭 I 抽样为 5679（>=5000，不免除耐久），三次都应掉钻石矿。
	for i := 0; i < 3; i++ {
		x, y, z := 8+i, 64, 8
		w.SetBlock(x, y, z, oreState)
		before := dropCount("minecraft:diamond_ore")
		instance.randState.Store(0)
		instance.destroyBlockByPlayer(player, player.inventory.Get(slot), world.DimensionOverworld, x, y, z, oreState)
		if got := w.BlockAtNoLoad(x, y, z); got != world.AirBlock {
			t.Fatalf("第 %d 个钻石矿未被移除，状态=%d", i, got)
		}
		if got := dropCount("minecraft:diamond_ore"); got != before+1 {
			t.Fatalf("第 %d 个钻石矿掉落数量 = %d, want %d", i, got, before+1)
		}
		if got := dropCount("minecraft:diamond"); got != 0 {
			t.Fatalf("精准采集+时运额外掉了 %d 个钻石", got)
		}
		held := player.inventory.Get(slot)
		if held.Damage != int32(i+1) {
			t.Fatalf("第 %d 次破坏后工具耐久 = %d, want %d（不灭 I 按固定种子未免除）", i, held.Damage, i+1)
		}
	}
	// 去掉精准采集，只留时运 III+效率 V：矿石应掉落钻石而不是钻石矿。
	player.inventory.Set(slot, testStack(t, "minecraft:diamond_pickaxe", 1).
		WithEnchantment(fortune, 3).
		WithEnchantment(efficiency, 5))
	w.SetBlock(12, 64, 8, oreState)
	beforeDiamond := dropCount("minecraft:diamond")
	beforeOre := dropCount("minecraft:diamond_ore")
	instance.randState.Store(0)
	instance.destroyBlockByPlayer(player, player.inventory.Get(slot), world.DimensionOverworld, 12, 64, 8, oreState)
	if got := dropCount("minecraft:diamond"); got != beforeDiamond+1 {
		t.Fatalf("时运 III 钻石掉落 = %d, want %d", got, beforeDiamond+1)
	}
	if got := dropCount("minecraft:diamond_ore"); got != beforeOre {
		t.Fatalf("时运 III 不应掉落钻石矿：%d -> %d", beforeOre, got)
	}
}

func TestP1ExplosionDropProbabilityAndVelocityBoundary(t *testing.T) {
	instance := newP1TestServer(t)
	w := instance.testWorld()
	const bx, by, bz = 8, 30, 8
	w.SetBlock(bx, by, bz, world.StoneBlock)
	instance.explode(world.DimensionOverworld, float64(bx)+0.5, float64(by)+0.5, float64(bz)+0.5, 1, 0, "TNT", false)
	instance.entityMu.Lock()
	if len(instance.items) != 0 {
		instance.entityMu.Unlock()
		t.Fatalf("power=0 dropped %d items, want 0", len(instance.items))
	}
	instance.entityMu.Unlock()
	w.SetBlock(bx, by, bz, world.StoneBlock)
	instance.explode(world.DimensionOverworld, float64(bx)+0.5, float64(by)+0.5, float64(bz)+0.5, 1, 1, "TNT", false)
	instance.entityMu.Lock()
	defer instance.entityMu.Unlock()
	if len(instance.items) == 0 {
		t.Fatal("power=1 dropped no block item")
	}
	for _, drop := range instance.items {
		if drop.PickupDelayTicks != itemPickupDelayMining {
			t.Fatalf("explosion drop pickup delay = %d, want %d", drop.PickupDelayTicks, itemPickupDelayMining)
		}
		if drop.VelY != 0.2 || math.Abs(drop.VelX) > 0.1000001 || math.Abs(drop.VelZ) > 0.1000001 {
			t.Fatalf("explosion drop velocity = (%v,%v,%v)", drop.VelX, drop.VelY, drop.VelZ)
		}
	}
}

func TestP1BlockEntityDataComponentAppliedOnPlacement(t *testing.T) {
	instance, player := joinP1Server(t, "P1BED")
	w := instance.testWorld()
	const bx, by, bz = 8, 63, 8
	w.SetBlock(bx, by, bz, world.StoneBlock)
	w.SetBlock(bx, by+1, bz, world.AirBlock)
	typeID, ok := registry.StaticEntryID("minecraft:block_entity_type", "minecraft:lectern")
	if !ok {
		t.Fatal("missing lectern block entity type")
	}
	root := mcnbt.Compound{"Page": int32(9)}
	named, err := mcnbt.EncodeRaw(root)
	if err != nil {
		t.Fatal(err)
	}
	anonymous := append([]byte{named[0]}, named[3:]...)
	payload := protocol.AppendVarInt(nil, typeID)
	payload = append(payload, anonymous...)
	stack, err := item.FromName("minecraft:lectern", 1)
	if err != nil {
		t.Fatal(err)
	}
	stack = stack.WithComponent(item.ComponentBlockEntityData, payload)
	player.inventory.Set(player.selectedHotbarSlot(), stack)
	player.setPlayerPosition(float64(bx)+0.5, float64(by)+1, float64(bz)+1.5, 0, 0)
	instance.handleUseItemOn(player, protocol.UseItemOn{
		Hand: 0, X: bx, Y: by, Z: bz, Direction: 1,
		CursorX: 0.5, CursorY: 1, CursorZ: 0.5, Sequence: 1,
	})
	entity, err := w.BlockEntityAt(bx, by+1, bz)
	if err != nil || entity.LecternPage != 9 {
		t.Fatalf("block_entity_data Page = %d err=%v, want 9", entity.LecternPage, err)
	}
}

func TestP1ExplosionSpecialDropsPickupDelay(t *testing.T) {
	instance := newP1TestServer(t)
	w := instance.testWorld()
	const bx, by, bz = 8, 64, 8
	book, _ := item.FromName("minecraft:written_book", 1)
	disc, _ := item.FromName("minecraft:music_disc_cat", 1)
	bread, _ := item.FromName("minecraft:bread", 1)
	typeID, _ := registry.StaticEntryID("minecraft:block_entity_type", "minecraft:chest")
	cases := []struct {
		block string
		pos   [3]int
		item  item.Stack
	}{
		{"minecraft:lectern", [3]int{bx - 1, by, bz}, book},
		{"minecraft:jukebox", [3]int{bx, by, bz - 1}, disc},
		{"minecraft:chiseled_bookshelf", [3]int{bx + 1, by, bz}, book},
		{"minecraft:crafter", [3]int{bx, by, bz + 1}, bread},
		{"minecraft:campfire", [3]int{bx, by - 1, bz}, bread},
		{"minecraft:oak_shelf", [3]int{bx - 1, by, bz - 1}, bread},
	}
	for _, tc := range cases {
		state, ok := registry.BlockStateIDs[tc.block]
		if !ok {
			t.Fatalf("missing block %s", tc.block)
		}
		w.SetBlock(tc.pos[0], tc.pos[1], tc.pos[2], state)
		if err := w.SetBlockEntity(tc.pos[0], tc.pos[1], tc.pos[2], world.BlockEntity{
			TypeID: typeID, Items: []world.ContainerItem{containerItemFromStack(tc.item)},
		}); err != nil {
			t.Fatal(err)
		}
	}
	instance.explode(world.DimensionOverworld, float64(bx)+0.5, float64(by)+0.5, float64(bz)+0.5, 3, 1, "TNT", false)
	instance.entityMu.Lock()
	defer instance.entityMu.Unlock()
	got := map[string]bool{}
	for _, drop := range instance.items {
		name, _ := registry.ItemName(drop.Stack.ItemID)
		got[name] = true
		if drop.PickupDelayTicks != itemPickupDelayMining {
			t.Fatalf("explosion drop %s pickup delay = %d, want %d", name, drop.PickupDelayTicks, itemPickupDelayMining)
		}
	}
	for _, want := range []string{"minecraft:written_book", "minecraft:music_disc_cat", "minecraft:bread"} {
		if !got[want] {
			t.Fatalf("missing explosion drop %s (got %v)", want, got)
		}
	}
}
