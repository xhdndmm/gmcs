//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"io"
	"strings"
	"testing"

	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// F44 方块交互残差测试。所有测试名使用 f44Blk 前缀，每项只验证一个
// 独立行为，尽量直接走 handleUseItemOn（与客户端右键路径一致）。

// f44BlkPad 在出生点附近清出一块 5×5、高度 5 的石台，返回台面中心坐标
// 与地面高度（groundY 是台面方块本身的 y，台面顶面为 groundY+1）。
func f44BlkPad(t *testing.T, instance *Server) (int, int, int, *world.World) {
	t.Helper()
	x, y, z := buildSpotNearSpawn(t, instance)
	groundY := y - 1
	w := instance.testWorld()
	for dx := -2; dx <= 2; dx++ {
		for dz := -2; dz <= 2; dz++ {
			w.SetBlock(x+dx, groundY, z+dz, world.StoneBlock)
			for dy := 1; dy <= 5; dy++ {
				w.SetBlock(x+dx, groundY+dy, z+dz, world.AirBlock)
			}
		}
	}
	return x, groundY, z, w
}

// f44BlkPlayer 构造不经过网络的测试会话，站在石台边缘的可见范围内。
func f44BlkPlayer(t *testing.T, instance *Server, x, groundY, z int) *session {
	t.Helper()
	player := &session{server: instance, name: "F44Blk", uuid: [16]byte{0xF4}, writer: io.Discard}
	player.joined.Store(true)
	player.setPlayerPosition(float64(x)+0.5, float64(groundY+1), float64(z)+2.5, 0, 0)
	return player
}

// f44BlkHold 把物品放到主手选中槽位。
func f44BlkHold(t *testing.T, player *session, name string, count int32) item.Stack {
	t.Helper()
	stack, err := item.FromName(name, count)
	if err != nil {
		t.Fatalf("创建物品 %s 失败：%v", name, err)
	}
	player.inventory.Set(player.selectedHotbarSlot(), stack)
	return stack
}

// f44BlkUse 通过 Use Item On 入口右键方块。
func f44BlkUse(player *session, x, y, z int, face int32) {
	player.server.handleUseItemOn(player, protocol.UseItemOn{
		Hand: 0, X: x, Y: y, Z: z, Direction: face,
	})
}

// f44BlkStateWith 返回带覆盖属性的方块状态。
func f44BlkStateWith(t *testing.T, name string, overrides map[string]string) uint16 {
	t.Helper()
	state, ok := registry.BlockStateIDs[name]
	if !ok {
		t.Fatalf("缺少方块状态 %s", name)
	}
	_, cached, ok := registry.StateProps(state)
	if !ok {
		t.Fatalf("缺少方块属性 %s", name)
	}
	props := make(map[string]string, len(cached)+len(overrides))
	for key, value := range cached {
		props[key] = value
	}
	for key, value := range overrides {
		props[key] = value
	}
	state, ok = registry.BlockStateWithProps(name, props)
	if !ok {
		t.Fatalf("构造方块状态失败：%s %+v", name, props)
	}
	return state
}

// f44BlkBlockName 返回坐标处方块名。
func f44BlkBlockName(t *testing.T, w *world.World, x, y, z int) string {
	t.Helper()
	state := w.BlockAtNoLoad(x, y, z)
	if state == world.AirBlock {
		return ""
	}
	name, ok := registry.BlockNameByState(state)
	if !ok {
		return ""
	}
	return name
}

// TestF44BlkBedExplosionIgnitesFire 验证非主世界床爆炸后的火焰收尾：
// 火焰只落在空气且有下方支撑的位置；本测试直接调用火焰函数以避免
// 爆炸随机命中概率造成不稳定断言。
func TestF44BlkBedExplosionIgnitesFire(t *testing.T) {
	instance := newHopperTestServer(t)
	x, groundY, z, w := f44BlkPad(t, instance)
	instance.randState.Store(1)
	instance.igniteBedExplosionFire(world.DimensionOverworld, w, x, groundY+1, z)
	fireCount := 0
	for dx := -5; dx <= 5; dx++ {
		for dy := 0; dy <= 6; dy++ {
			for dz := -5; dz <= 5; dz++ {
				if f44BlkBlockName(t, w, x+dx, groundY+dy, z+dz) == "minecraft:fire" {
					fireCount++
				}
			}
		}
	}
	if fireCount == 0 {
		t.Fatal("床爆炸火焰收尾没有生成任何火焰")
	}

	// 爆炸本身必须移除两格床。
	table := registry.PlacementBeds["minecraft:white_bed"]
	foot, head := table[0][bedPartFoot], table[0][bedPartHead]
	if !w.SetBlock(x, groundY+1, z, foot) || !w.SetBlock(x, groundY+1, z-1, head) {
		t.Fatal("放置床失败")
	}
	if !instance.tryBedExplosion(w, world.DimensionOverworld,
		protocol.UseItemOn{X: x, Y: groundY + 1, Z: z, Direction: 1}, foot) {
		t.Fatal("床爆炸未被处理")
	}
	if got := w.BlockAtNoLoad(x, groundY+1, z); got != world.AirBlock {
		t.Fatalf("床脚格爆炸后 = %d, want 空气", got)
	}
}

// TestF44BlkTrapdoorIronNotOpenedByHand 验证铁活板门不能被右键开合，
// 同时木活板门保持可徒手开合。
func TestF44BlkTrapdoorIronNotOpenedByHand(t *testing.T) {
	instance := newHopperTestServer(t)
	x, groundY, z, w := f44BlkPad(t, instance)
	player := f44BlkPlayer(t, instance, x, groundY, z)
	ironClosed := registry.PlacementTrapdoors["minecraft:iron_trapdoor"][0][0]
	if !w.SetBlock(x, groundY+1, z, ironClosed) {
		t.Fatal("放置铁活板门失败")
	}
	f44BlkUse(player, x, groundY+1, z, 1)
	if got := w.BlockAtNoLoad(x, groundY+1, z); got != ironClosed {
		t.Fatalf("铁活板门被徒手开合：state=%d", got)
	}

	oakClosed := registry.PlacementTrapdoors["minecraft:oak_trapdoor"][0][0]
	oakOpen := registry.PlacementTrapdoorsOpen["minecraft:oak_trapdoor"][0][0]
	if !w.SetBlock(x, groundY+1, z, oakClosed) {
		t.Fatal("放置木活板门失败")
	}
	f44BlkUse(player, x, groundY+1, z, 1)
	if got := w.BlockAtNoLoad(x, groundY+1, z); got != oakOpen {
		t.Fatalf("木活板门未开合：state=%d, want %d", got, oakOpen)
	}
}

// TestF44BlkPoweredTrapdoorKeepsPower 验证手动开合通电活板门时保留 powered。
func TestF44BlkPoweredTrapdoorKeepsPower(t *testing.T) {
	instance := newHopperTestServer(t)
	x, groundY, z, w := f44BlkPad(t, instance)
	player := f44BlkPlayer(t, instance, x, groundY, z)
	name := "minecraft:oak_trapdoor"
	closedPowered := registry.PlacementTrapdoorsClosedPowered[name][0][0]
	openPowered := registry.PlacementTrapdoorsPowered[name][0][0]
	if !w.SetBlock(x, groundY+1, z, closedPowered) {
		t.Fatal("放置通电活板门失败")
	}
	f44BlkUse(player, x, groundY+1, z, 1)
	if got := w.BlockAtNoLoad(x, groundY+1, z); got != openPowered {
		t.Fatalf("通电活板门开合后 = %d, want %d", got, openPowered)
	}
}

// TestF44BlkPoweredFenceGateKeepsPower 验证手动开合通电栅栏门时保留 powered。
func TestF44BlkPoweredFenceGateKeepsPower(t *testing.T) {
	instance := newHopperTestServer(t)
	x, groundY, z, w := f44BlkPad(t, instance)
	player := f44BlkPlayer(t, instance, x, groundY, z)
	name := "minecraft:oak_fence_gate"
	openPowered := registry.PlacementFenceGatesPowered[name][0][0]
	closedPowered := registry.PlacementFenceGatesClosedPowered[name][0][0]
	if !w.SetBlock(x, groundY+1, z, openPowered) {
		t.Fatal("放置通电栅栏门失败")
	}
	f44BlkUse(player, x, groundY+1, z, 1)
	if got := w.BlockAtNoLoad(x, groundY+1, z); got != closedPowered {
		t.Fatalf("通电栅栏门开合后 = %d, want %d", got, closedPowered)
	}
}

// TestF44BlkCakeEdibleAtFullHunger 验证饥饿值满时仍可吃一片蛋糕。
func TestF44BlkCakeEdibleAtFullHunger(t *testing.T) {
	instance := newHopperTestServer(t)
	x, groundY, z, w := f44BlkPad(t, instance)
	player := f44BlkPlayer(t, instance, x, groundY, z)
	cake, ok := cakeStateWithBites(0)
	if !ok || !w.SetBlock(x, groundY+1, z, cake) {
		t.Fatal("放置蛋糕失败")
	}
	player.food = maxPlayerFood
	player.saturation = maxPlayerFood
	f44BlkUse(player, x, groundY+1, z, 1)
	bites, ok := cakeBitesOf(w.BlockAtNoLoad(x, groundY+1, z))
	if !ok || bites != 1 {
		t.Fatalf("满饥饿值吃蛋糕后 bites = %d (ok=%v), want 1", bites, ok)
	}
	if player.food != maxPlayerFood {
		t.Fatalf("满饥饿值吃蛋糕后 food = %d, want %d", player.food, maxPlayerFood)
	}
}

// TestF44BlkCauldronWaterBottleAddsLevel 验证水瓶向炼药锅补水并留下玻璃瓶。
func TestF44BlkCauldronWaterBottleAddsLevel(t *testing.T) {
	instance := newHopperTestServer(t)
	x, groundY, z, w := f44BlkPad(t, instance)
	player := f44BlkPlayer(t, instance, x, groundY, z)
	cauldron, ok := registry.BlockStateIDs["minecraft:cauldron"]
	if !ok || !w.SetBlock(x, groundY+1, z, cauldron) {
		t.Fatal("放置炼药锅失败")
	}
	f44BlkHold(t, player, "minecraft:potion", 1)
	f44BlkUse(player, x, groundY+1, z, 1)
	name := f44BlkBlockName(t, w, x, groundY+1, z)
	level, ok := cauldronLevel(w.BlockAtNoLoad(x, groundY+1, z))
	if name != "minecraft:water_cauldron" || !ok || level != 1 {
		t.Fatalf("水瓶补水后 = %s level=%d (ok=%v), want water_cauldron level=1", name, level, ok)
	}
	got := player.inventory.Get(player.selectedHotbarSlot())
	if gotName, _ := registry.ItemName(got.ItemID); gotName != "minecraft:glass_bottle" {
		t.Fatalf("水瓶使用后槽位 = %q, want glass_bottle", gotName)
	}
}

// TestF44BlkComposterSneakSkipsFill 验证潜行且手持物品时不向堆肥桶填料。
func TestF44BlkComposterSneakSkipsFill(t *testing.T) {
	instance := newHopperTestServer(t)
	x, groundY, z, w := f44BlkPad(t, instance)
	player := f44BlkPlayer(t, instance, x, groundY, z)
	composter, ok := composterStateWithLevel(0)
	if !ok || !w.SetBlock(x, groundY+1, z, composter) {
		t.Fatal("放置堆肥桶失败")
	}
	f44BlkHold(t, player, "minecraft:apple", 2)
	player.sneaking = true
	f44BlkUse(player, x, groundY+1, z, 1)
	if level := composterLevelOf(w.BlockAtNoLoad(x, groundY+1, z)); level != 0 {
		t.Fatalf("潜行填料后堆肥桶 level = %d, want 0", level)
	}
	if count := player.inventory.Get(player.selectedHotbarSlot()).Count; count != 2 {
		t.Fatalf("潜行填料后苹果数量 = %d, want 2", count)
	}

	player.sneaking = false
	f44BlkUse(player, x, groundY+1, z, 1)
	if level := composterLevelOf(w.BlockAtNoLoad(x, groundY+1, z)); level != 1 {
		t.Fatalf("非潜行填料后堆肥桶 level = %d, want 1", level)
	}
	if count := player.inventory.Get(player.selectedHotbarSlot()).Count; count != 1 {
		t.Fatalf("非潜行填料后苹果数量 = %d, want 1", count)
	}
}

// TestF44BlkNoteBlockSneakPlacesBlock 验证潜行手持方块右键音符盒时放置方块
// 而不是改变音高。
func TestF44BlkNoteBlockSneakPlacesBlock(t *testing.T) {
	instance := newHopperTestServer(t)
	x, groundY, z, w := f44BlkPad(t, instance)
	player := f44BlkPlayer(t, instance, x, groundY, z)
	note := placeBlockAt(t, instance, x, groundY+1, z, noteBlockName)
	f44BlkHold(t, player, "minecraft:stone", 1)
	player.sneaking = true
	f44BlkUse(player, x, groundY+1, z, 1)
	if got := w.BlockAtNoLoad(x, groundY+1, z); got != note {
		t.Fatalf("潜行右键改变了音符盒状态：%d → %d", note, got)
	}
	if name := f44BlkBlockName(t, w, x, groundY+2, z); name != "minecraft:stone" {
		t.Fatalf("音符盒上方 = %q, want stone", name)
	}
}

// TestF44BlkJukeboxSneakDoesNotInsert 验证潜行时不把唱片插入唱片机。
func TestF44BlkJukeboxSneakDoesNotInsert(t *testing.T) {
	instance := newHopperTestServer(t)
	x, groundY, z, w := f44BlkPad(t, instance)
	player := f44BlkPlayer(t, instance, x, groundY, z)
	jukebox := placeBlockAt(t, instance, x, groundY+1, z, jukeboxBlockName)
	f44BlkHold(t, player, "minecraft:music_disc_cat", 1)
	player.sneaking = true
	f44BlkUse(player, x, groundY+1, z, 1)
	if got := w.BlockAtNoLoad(x, groundY+1, z); got != jukebox {
		t.Fatalf("潜行右键改变了唱片机状态：%d → %d", jukebox, got)
	}
	if count := player.inventory.Get(player.selectedHotbarSlot()).Count; count != 1 {
		t.Fatalf("潜行后唱片数量 = %d, want 1", count)
	}
}

// TestF44BlkLecternEmptyAllowsPlacement 验证空讲台手持非书物品时不吞掉放置：
// 原版 LecternBlock.useItemOn 返回 PASS，物品放置流程继续。
func TestF44BlkLecternEmptyAllowsPlacement(t *testing.T) {
	instance := newHopperTestServer(t)
	x, groundY, z, w := f44BlkPad(t, instance)
	player := f44BlkPlayer(t, instance, x, groundY, z)
	placeBlockAt(t, instance, x, groundY+1, z, "minecraft:lectern")
	f44BlkHold(t, player, "minecraft:stone", 1)
	f44BlkUse(player, x, groundY+1, z, 1)
	if name := f44BlkBlockName(t, w, x, groundY+2, z); name != "minecraft:stone" {
		t.Fatalf("空讲台上方 = %q, want stone（非书物品应继续放置）", name)
	}
}

// TestF44BlkFlowerPotAcceptsAzalea 验证花盆接受杜鹃与盛开的杜鹃：
// 物品名到 potted 方块名不是简单前缀关系。
func TestF44BlkFlowerPotAcceptsAzalea(t *testing.T) {
	instance := newHopperTestServer(t)
	x, groundY, z, w := f44BlkPad(t, instance)
	player := f44BlkPlayer(t, instance, x, groundY, z)
	pot := placeBlockAt(t, instance, x, groundY+1, z, "minecraft:flower_pot")
	cases := []struct {
		item   string
		potted string
	}{
		{"minecraft:azalea", "minecraft:potted_azalea_bush"},
		{"minecraft:flowering_azalea", "minecraft:potted_flowering_azalea_bush"},
	}
	for _, tc := range cases {
		if !w.SetBlock(x, groundY+1, z, pot) {
			t.Fatal("重置花盆失败")
		}
		f44BlkHold(t, player, tc.item, 1)
		f44BlkUse(player, x, groundY+1, z, 1)
		if name := f44BlkBlockName(t, w, x, groundY+1, z); name != tc.potted {
			t.Fatalf("放入 %s 后花盆 = %q, want %q", tc.item, name, tc.potted)
		}
		if count := player.inventory.Get(player.selectedHotbarSlot()).Count; count != 0 {
			t.Fatalf("放入 %s 后物品数量 = %d, want 0", tc.item, count)
		}
	}
}

// TestF44BlkWaterloggedCandleNotLitByFlint 验证含水蜡烛不能被打火石点燃。
func TestF44BlkWaterloggedCandleNotLitByFlint(t *testing.T) {
	instance := newHopperTestServer(t)
	x, groundY, z, w := f44BlkPad(t, instance)
	player := f44BlkPlayer(t, instance, x, groundY, z)
	candle := f44BlkStateWith(t, "minecraft:candle", map[string]string{
		"candles": "1", "lit": "false", "waterlogged": "true",
	})
	if !w.SetBlock(x, groundY+1, z, candle) {
		t.Fatal("放置含水蜡烛失败")
	}
	f44BlkHold(t, player, "minecraft:flint_and_steel", 1)
	f44BlkUse(player, x, groundY+1, z, 1)
	_, props, ok := registry.StateProps(w.BlockAtNoLoad(x, groundY+1, z))
	if !ok || props["lit"] != "false" {
		t.Fatalf("含水蜡烛 lit = %q (ok=%v), want false", props["lit"], ok)
	}
}

// TestF44BlkCampfireSneakSkipsFood 验证潜行时不把食物放到营火上。
func TestF44BlkCampfireSneakSkipsFood(t *testing.T) {
	instance := newHopperTestServer(t)
	x, groundY, z, w := f44BlkPad(t, instance)
	player := f44BlkPlayer(t, instance, x, groundY, z)
	placeBlockAt(t, instance, x, groundY+1, z, campfireBlockName)
	f44BlkHold(t, player, "minecraft:beef", 1)
	player.sneaking = true
	f44BlkUse(player, x, groundY+1, z, 1)
	entity, err := w.BlockEntityAt(x, groundY+1, z)
	if err != nil {
		t.Fatal(err)
	}
	if len(entity.Items) != 0 {
		t.Fatalf("潜行后营火内容 = %d 格, want 0", len(entity.Items))
	}
	if count := player.inventory.Get(player.selectedHotbarSlot()).Count; count != 1 {
		t.Fatalf("潜行后生牛肉数量 = %d, want 1", count)
	}

	player.sneaking = false
	f44BlkUse(player, x, groundY+1, z, 1)
	entity, err = w.BlockEntityAt(x, groundY+1, z)
	if err != nil {
		t.Fatal(err)
	}
	if len(entity.Items) == 0 || entity.Items[0].ItemID == 0 {
		t.Fatal("非潜行时食物未放入营火")
	}
}

// TestF44BlkBeehiveSneakSkipsHarvest 验证潜行时不从满蜜蜂箱取蜂蜜。
func TestF44BlkBeehiveSneakSkipsHarvest(t *testing.T) {
	instance := newHopperTestServer(t)
	x, groundY, z, w := f44BlkPad(t, instance)
	player := f44BlkPlayer(t, instance, x, groundY, z)
	hive := f44BlkStateWith(t, "minecraft:beehive", map[string]string{
		"facing": "north", "honey_level": "5",
	})
	if !w.SetBlock(x, groundY+1, z, hive) {
		t.Fatal("放置蜂箱失败")
	}
	f44BlkHold(t, player, "minecraft:glass_bottle", 1)
	player.sneaking = true
	f44BlkUse(player, x, groundY+1, z, 1)
	_, props, ok := registry.StateProps(w.BlockAtNoLoad(x, groundY+1, z))
	if !ok || props["honey_level"] != "5" {
		t.Fatalf("潜行采集后 honey_level = %q (ok=%v), want 5", props["honey_level"], ok)
	}
	if count := player.inventory.Get(player.selectedHotbarSlot()).Count; count != 1 {
		t.Fatalf("潜行后玻璃瓶数量 = %d, want 1", count)
	}

	player.sneaking = false
	f44BlkUse(player, x, groundY+1, z, 1)
	_, props, ok = registry.StateProps(w.BlockAtNoLoad(x, groundY+1, z))
	if !ok || props["honey_level"] != "0" {
		t.Fatalf("非潜行采集后 honey_level = %q (ok=%v), want 0", props["honey_level"], ok)
	}
}

// TestF44BlkWallSignRequiresFullSupport 验证墙式告示牌不能贴在栅栏等
// 非完整依附面上，而完整方块正常放置。
func TestF44BlkWallSignRequiresFullSupport(t *testing.T) {
	instance := newHopperTestServer(t)
	x, groundY, z, w := f44BlkPad(t, instance)
	player := f44BlkPlayer(t, instance, x, groundY, z)
	placeBlockAt(t, instance, x, groundY+1, z, "minecraft:oak_fence")
	f44BlkHold(t, player, "minecraft:oak_sign", 1)
	f44BlkUse(player, x, groundY+1, z, 5) // 东面：目标 (x+1, y, z)
	if name := f44BlkBlockName(t, w, x+1, groundY+1, z); name != "" {
		t.Fatalf("栅栏侧面放置了 %q，want 无告示牌", name)
	}
	if count := player.inventory.Get(player.selectedHotbarSlot()).Count; count != 1 {
		t.Fatalf("失败放置后告示牌数量 = %d, want 1", count)
	}

	if !w.SetBlock(x, groundY+1, z, world.StoneBlock) {
		t.Fatal("替换为石头失败")
	}
	f44BlkUse(player, x, groundY+1, z, 5)
	if name := f44BlkBlockName(t, w, x+1, groundY+1, z); !strings.HasSuffix(name, "_wall_sign") {
		t.Fatalf("石头侧面告示牌 = %q, want 墙式告示牌", name)
	}
}

// TestF44BlkSnowLayerRequiresSupport 验证雪层不能贴在栅栏顶面，完整方块
// 顶面可以正常放置。
func TestF44BlkSnowLayerRequiresSupport(t *testing.T) {
	instance := newHopperTestServer(t)
	x, groundY, z, w := f44BlkPad(t, instance)
	player := f44BlkPlayer(t, instance, x, groundY, z)
	placeBlockAt(t, instance, x, groundY+1, z, "minecraft:oak_fence")
	f44BlkHold(t, player, "minecraft:snow", 1)
	f44BlkUse(player, x, groundY+1, z, 1)
	if name := f44BlkBlockName(t, w, x, groundY+2, z); name != "" {
		t.Fatalf("栅栏上方放置了 %q，want 无雪层", name)
	}
	if count := player.inventory.Get(player.selectedHotbarSlot()).Count; count != 1 {
		t.Fatalf("失败放置后雪层数量 = %d, want 1", count)
	}

	if !w.SetBlock(x, groundY+1, z, world.StoneBlock) {
		t.Fatal("替换为石头失败")
	}
	f44BlkUse(player, x, groundY+1, z, 1)
	if name := f44BlkBlockName(t, w, x, groundY+2, z); name != "minecraft:snow" {
		t.Fatalf("石头顶面雪层 = %q, want minecraft:snow", name)
	}
}

// TestF44BlkPowderSnowBucketPlacesBlock 验证细雪桶放置细雪方块并退还空桶。
func TestF44BlkPowderSnowBucketPlacesBlock(t *testing.T) {
	instance := newHopperTestServer(t)
	x, groundY, z, w := f44BlkPad(t, instance)
	player := f44BlkPlayer(t, instance, x, groundY, z)
	f44BlkHold(t, player, powderSnowBucketItemName, 1)
	f44BlkUse(player, x, groundY, z, 1)
	if name := f44BlkBlockName(t, w, x, groundY+1, z); name != "minecraft:powder_snow" {
		t.Fatalf("细雪桶放置结果 = %q, want powder_snow", name)
	}
	got := player.inventory.Get(player.selectedHotbarSlot())
	if name, _ := registry.ItemName(got.ItemID); name != bucketItemName {
		t.Fatalf("细雪桶使用后槽位 = %q, want bucket", name)
	}
}

// TestF44BlkScaffoldingBottomRefresh 验证在脚手架下方放水后 bottom 属性
// 会随脚手架状态刷新（原版 ScaffoldingBlock.updateShape）。
func TestF44BlkScaffoldingBottomRefresh(t *testing.T) {
	instance := newHopperTestServer(t)
	x, groundY, z, w := f44BlkPad(t, instance)
	player := f44BlkPlayer(t, instance, x, groundY, z)
	// 右邻脚手架由下方石头支撑（distance=0），左邻脚手架距离为 1。
	if !w.SetBlock(x+1, groundY+1, z, world.StoneBlock) {
		t.Fatal("放置支撑石头失败")
	}
	root, ok := scaffoldingPlacementState(w, x+1, groundY+2, z)
	if !ok || !w.SetBlock(x+1, groundY+2, z, root) {
		t.Fatal("放置根部脚手架失败")
	}
	scaffold, ok := scaffoldingPlacementState(w, x, groundY+2, z)
	if !ok || !w.SetBlock(x, groundY+2, z, scaffold) {
		t.Fatal("放置相邻脚手架失败")
	}
	_, props, ok := registry.StateProps(w.BlockAtNoLoad(x, groundY+2, z))
	if !ok || props["bottom"] != "false" {
		t.Fatalf("放水前脚手架 bottom = %q (ok=%v), want false", props["bottom"], ok)
	}

	f44BlkHold(t, player, waterBucketItemName, 1)
	f44BlkUse(player, x, groundY, z, 1) // 在脚手架正下方放水
	if name := f44BlkBlockName(t, w, x, groundY+1, z); name != "minecraft:water" {
		t.Fatalf("脚手架下方方块 = %q, want water", name)
	}
	_, props, ok = registry.StateProps(w.BlockAtNoLoad(x, groundY+2, z))
	if !ok || props["bottom"] != "true" {
		t.Fatalf("放水后脚手架 bottom = %q (ok=%v), want true", props["bottom"], ok)
	}
}

// TestF44BlkLadderRequiresFullSupport 验证梯子不能贴在栅栏侧面，完整
// 方块侧面可以正常放置。
func TestF44BlkLadderRequiresFullSupport(t *testing.T) {
	instance := newHopperTestServer(t)
	x, groundY, z, w := f44BlkPad(t, instance)
	player := f44BlkPlayer(t, instance, x, groundY, z)
	placeBlockAt(t, instance, x, groundY+1, z, "minecraft:oak_fence")
	f44BlkHold(t, player, "minecraft:ladder", 1)
	f44BlkUse(player, x, groundY+1, z, 5)
	if name := f44BlkBlockName(t, w, x+1, groundY+1, z); name != "" {
		t.Fatalf("栅栏侧面放置了 %q，want 无梯子", name)
	}
	if count := player.inventory.Get(player.selectedHotbarSlot()).Count; count != 1 {
		t.Fatalf("失败放置后梯子数量 = %d, want 1", count)
	}

	if !w.SetBlock(x, groundY+1, z, world.StoneBlock) {
		t.Fatal("替换为石头失败")
	}
	f44BlkUse(player, x, groundY+1, z, 5)
	if name := f44BlkBlockName(t, w, x+1, groundY+1, z); name != "minecraft:ladder" {
		t.Fatalf("石头侧面梯子 = %q, want ladder", name)
	}
}

// TestF44BlkChestBlockedAbove 验证箱子正上方有导强充能方块时无法打开，
// 移除上方方块后恢复。
func TestF44BlkChestBlockedAbove(t *testing.T) {
	instance := newHopperTestServer(t)
	x, groundY, z, w := f44BlkPad(t, instance)
	player := f44BlkPlayer(t, instance, x, groundY, z)
	placeBlockAt(t, instance, x, groundY+1, z, "minecraft:chest")
	if !w.SetBlock(x, groundY+2, z, world.StoneBlock) {
		t.Fatal("放置箱子上的石头失败")
	}
	f44BlkUse(player, x, groundY+1, z, 1)
	if player.connContainer() != nil {
		t.Fatal("箱子被方块压住时仍然打开了窗口")
	}

	if !w.SetBlock(x, groundY+2, z, world.AirBlock) {
		t.Fatal("移除箱子上方石头失败")
	}
	f44BlkUse(player, x, groundY+1, z, 1)
	if player.connContainer() == nil {
		t.Fatal("移除上方方块后箱子仍无法打开")
	}
	instance.closeContainer(player, false)
}
