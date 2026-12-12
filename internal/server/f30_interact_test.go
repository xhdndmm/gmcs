//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"io"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// F30 方块/物品交互残差测试。
//
// 审计结果（基线 23383bb）：
//   - 候选 1 雪层放置叠加已实现（placement_extra.go 的 tryStackSnowLayer，
//     TestF22ContSnowLayerStacking 已覆盖），按“已实现则替换同子系统项”
//     改为同属雪层的“锹削低雪层”；
//   - 候选 2 花盆放入/取出已实现（flower_pot.go 的 tryUseFlowerPot），
//     候选 3 蜡烛叠加/点燃已实现（candles.go 的 tryUseCandle），两者所在
//     文件不在本批允许修改范围，因此不再重复实现；
//   - 候选 4 告示牌放置已实现（placement_extra.go 的 signPlacement /
//     hangingSignPlacement），但编辑需要 serverbound Sign Update 与
//     Block Entity Data 编码，必须修改协议包，超出本批允许范围；
//   - 候选 5 剪刀的蜂巢取蜜脾、雪傀儡取南瓜、羊/哞菇剪取均已实现；
//     仍缺南瓜雕刻与绊线解除，本批补齐。
//
// 因此本文件覆盖 5 个互不依赖的残差：剪刀雕刻南瓜、剪刀解除绊线、
// 斧头去皮原木、锹削雪层、锹整平草方块/泥土。测试名与辅助函数统一使用
// f30Interact 前缀，便于本批回归筛选。

// f30InteractNewPlayer 构造一个不经过网络登录的测试会话（仅依赖读循环
// 串行调用的交互入口）。
func f30InteractNewPlayer(t *testing.T, instance *Server, name string) *session {
	t.Helper()
	return &session{server: instance, name: name, writer: io.Discard}
}

// f30InteractState 返回方块默认状态；缺失时终止测试。
func f30InteractState(t *testing.T, name string) uint16 {
	t.Helper()
	state, ok := registry.BlockStateIDs[name]
	if !ok {
		t.Fatalf("缺少方块状态 %s", name)
	}
	return state
}

// f30InteractPlace 在指定位置写入方块状态。
func f30InteractPlace(t *testing.T, instance *Server, x, y, z int, state uint16) {
	t.Helper()
	if !instance.testWorld().SetBlock(x, y, z, state) {
		t.Fatalf("写入方块 (%d,%d,%d) 失败", x, y, z)
	}
}

// f30InteractHold 把指定物品放到主手选中槽位并返回该堆栈。
func f30InteractHold(t *testing.T, player *session, name string) item.Stack {
	t.Helper()
	stack, err := item.FromName(name, 1)
	if err != nil {
		t.Fatalf("创建物品 %s 失败：%v", name, err)
	}
	player.inventory.Set(player.selectedHotbarSlot(), stack)
	return stack
}

// f30InteractStand 把玩家放到方块南侧一格，保证方块在交互距离内。
func f30InteractStand(player *session, x, y, z int, yaw, pitch float32) {
	player.setPlayerPosition(float64(x)+0.5, float64(y), float64(z)+1.5, yaw, pitch)
}

// f30InteractUse 通过 Use Item On 入口右键方块。
func f30InteractUse(player *session, x, y, z int, face int32) {
	player.server.handleUseItemOn(player, protocol.UseItemOn{
		Hand: 0, X: x, Y: y, Z: z, Direction: face,
		CursorX: 0.5, CursorY: 0.5, CursorZ: 0.5,
	})
}

// f30InteractBlockName 返回方块名；空气等无法命名的状态也会终止测试。
func f30InteractBlockName(t *testing.T, instance *Server, x, y, z int) string {
	t.Helper()
	name, ok := instance.blockNameOf(instance.testWorld().BlockAt(x, y, z))
	if !ok {
		t.Fatalf("(%d,%d,%d) 没有方块名", x, y, z)
	}
	return name
}

// f30InteractDroppedCount 汇总世界中某物品的掉落数量。
func f30InteractDroppedCount(instance *Server, itemName string) int32 {
	instance.entityMu.Lock()
	defer instance.entityMu.Unlock()
	total := int32(0)
	for _, dropped := range instance.items {
		if name, ok := registry.ItemName(dropped.Stack.ItemID); ok && name == itemName {
			total += dropped.Stack.Count
		}
	}
	return total
}

// TestF30InteractShearsCarvePumpkin 验证剪刀雕刻南瓜：点击面决定 carved
// pumpkin 的 facing（点击上下两面时取玩家水平朝向的反方向），掉落 4 个
// 南瓜种子并损耗 1 点耐久；已雕刻的方块、创造模式与非剪刀物品不再生效。
//
// 原版依据：PumpkinBlock.useItemOn 用 SHEARS 分支替换为 CARVED_PUMPKIN，
// 并 spawn 4 个 pumpkin_seeds。
func TestF30InteractShearsCarvePumpkin(t *testing.T) {
	instance := newHopperTestServer(t)
	player := f30InteractNewPlayer(t, instance, "F30InteractCarve")
	w := instance.testWorld()
	const x, y, z = 8, 100, 8
	pumpkin := f30InteractState(t, "minecraft:pumpkin")
	f30InteractPlace(t, instance, x, y, z, pumpkin)
	f30InteractStand(player, x, y, z, 0, 0)
	shears := f30InteractHold(t, player, "minecraft:shears")
	slot := player.selectedHotbarSlot()

	table, ok := registry.PlacementFacing["minecraft:carved_pumpkin"]
	if !ok {
		t.Fatal("缺少雕刻南瓜的朝向状态表")
	}
	// PlacementFacing 的顺序是 down/up/north/south/west/east。
	wantEast := table[2+horizontalFacingIndex("east")]
	f30InteractUse(player, x, y, z, 5) // 点击东面
	if got := w.BlockAt(x, y, z); got != wantEast {
		t.Fatalf("雕刻后方块 = %d, want %d（facing=east）", got, wantEast)
	}
	if held := player.inventory.Get(slot); held.ItemID != shears.ItemID || held.Damage != 1 {
		t.Fatalf("雕刻后剪刀 = %+v, want 未消耗且 damage=1", held)
	}
	if seeds := f30InteractDroppedCount(instance, "minecraft:pumpkin_seeds"); seeds != 4 {
		t.Fatalf("南瓜种子掉落 = %d, want 4", seeds)
	}

	// 第二次右键：方块已经是雕刻南瓜，不应再掉种子或损耗耐久。
	f30InteractUse(player, x, y, z, 5)
	if held := player.inventory.Get(slot); held.Damage != 1 {
		t.Fatalf("第二次雕刻后剪刀 damage = %d, want 1", held.Damage)
	}
	if seeds := f30InteractDroppedCount(instance, "minecraft:pumpkin_seeds"); seeds != 4 {
		t.Fatalf("第二次雕刻后南瓜种子 = %d, want 仍为 4", seeds)
	}

	// 点击顶面：facing 取玩家水平朝向的反方向（yaw=0 → 看向南 → 朝北）。
	const topX, topY, topZ = 9, 100, 8
	f30InteractPlace(t, instance, topX, topY, topZ, pumpkin)
	f30InteractStand(player, topX, topY, topZ, 0, 0)
	f30InteractUse(player, topX, topY, topZ, 1)
	wantNorth := table[2+horizontalFacingIndex("north")]
	if got := w.BlockAt(topX, topY, topZ); got != wantNorth {
		t.Fatalf("点击顶面雕刻后方块 = %d, want %d（facing=north）", got, wantNorth)
	}

	// 创造模式：雕刻仍生效，但剪刀不损耗耐久。
	player.setGameMode(uint8(config.GameModeCreative))
	const creativeX, creativeY, creativeZ = 10, 100, 8
	f30InteractPlace(t, instance, creativeX, creativeY, creativeZ, pumpkin)
	f30InteractStand(player, creativeX, creativeY, creativeZ, 0, 0)
	creativeShears := f30InteractHold(t, player, "minecraft:shears")
	f30InteractUse(player, creativeX, creativeY, creativeZ, 5)
	if got := f30InteractBlockName(t, instance, creativeX, creativeY, creativeZ); got != "minecraft:carved_pumpkin" {
		t.Fatalf("创造模式雕刻后 = %s, want carved_pumpkin", got)
	}
	if held := player.inventory.Get(slot); held.ItemID != creativeShears.ItemID || held.Damage != 0 {
		t.Fatalf("创造模式剪刀 = %+v, want damage=0", held)
	}

	// 非剪刀物品不雕刻。
	player.setGameMode(uint8(config.GameModeSurvival))
	const axeX, axeY, axeZ = 11, 100, 8
	f30InteractPlace(t, instance, axeX, axeY, axeZ, pumpkin)
	f30InteractStand(player, axeX, axeY, axeZ, 0, 0)
	f30InteractHold(t, player, "minecraft:iron_axe")
	f30InteractUse(player, axeX, axeY, axeZ, 5)
	if got := f30InteractBlockName(t, instance, axeX, axeY, axeZ); got != "minecraft:pumpkin" {
		t.Fatalf("非剪刀交互后 = %s, want pumpkin", got)
	}
}

// TestF30InteractShearsDisarmTripwire 验证剪刀切换绊线的 disarmed，并保留
// 其它属性（attached/powered/四向连接）；非剪刀物品与第二次剪刀切换均按
// 原版语义处理。
//
// 原版依据：TripWireBlock.useItemOn 仅在手持 SHEARS 时翻转 DISARMED，
// 播放 item.shears.snip，不损耗耐久。
func TestF30InteractShearsDisarmTripwire(t *testing.T) {
	instance := newHopperTestServer(t)
	player := f30InteractNewPlayer(t, instance, "F30InteractTripwire")
	w := instance.testWorld()
	const x, y, z = 8, 100, 12
	state := f30InteractState(t, "minecraft:tripwire")
	f30InteractPlace(t, instance, x, y, z, state)
	f30InteractStand(player, x, y, z, 0, 0)
	name, before, ok := registry.StateProps(state)
	if !ok || name != "minecraft:tripwire" {
		t.Fatalf("绊线缺少属性状态表：name=%q ok=%v", name, ok)
	}

	f30InteractHold(t, player, "minecraft:shears")
	slot := player.selectedHotbarSlot()
	f30InteractUse(player, x, y, z, 1)
	name, after, ok := registry.StateProps(w.BlockAt(x, y, z))
	if !ok || name != "minecraft:tripwire" {
		t.Fatalf("剪刀后绊线状态无效：name=%q ok=%v", name, ok)
	}
	if after["disarmed"] != "true" {
		t.Fatalf("剪刀后 disarmed = %q, want true", after["disarmed"])
	}
	for key, value := range before {
		if key == "disarmed" {
			continue
		}
		if after[key] != value {
			t.Fatalf("剪刀后属性 %s = %q, want %q（其它属性应保持不变）", key, after[key], value)
		}
	}
	if held := player.inventory.Get(slot); held.Damage != 0 {
		t.Fatalf("绊线切换损耗剪刀耐久 = %d, want 0", held.Damage)
	}

	// 非剪刀物品不切换 disarmed。
	f30InteractHold(t, player, "minecraft:apple")
	f30InteractUse(player, x, y, z, 1)
	if _, props, ok := registry.StateProps(w.BlockAt(x, y, z)); !ok || props["disarmed"] != "true" {
		t.Fatalf("苹果交互后 disarmed = %q, want 仍为 true", props["disarmed"])
	}

	// 再次使用剪刀：切换回未解除状态。
	f30InteractHold(t, player, "minecraft:shears")
	f30InteractUse(player, x, y, z, 1)
	if _, props, ok := registry.StateProps(w.BlockAt(x, y, z)); !ok || props["disarmed"] != "false" {
		t.Fatalf("第二次剪刀后 disarmed = %q, want false", props["disarmed"])
	}
}

// TestF30InteractAxeStripLog 验证斧头去皮：原木/竹块的 stripped 变体保持
// axis，并损耗 1 点耐久；创造模式不损耗；非斧物品不去皮。
//
// 原版依据：AxeItem.useOn 的 STRIPPABLES 表把方块替换为 stripped 变体，
// 保留 ROTATED_PILLAR_AXIS 并播放 item.axe.strip。
func TestF30InteractAxeStripLog(t *testing.T) {
	instance := newHopperTestServer(t)
	player := f30InteractNewPlayer(t, instance, "F30InteractStrip")
	w := instance.testWorld()
	oakLogs, ok := registry.PlacementAxis["minecraft:oak_log"]
	if !ok {
		t.Fatal("缺少橡木原木的 axis 状态表")
	}
	strippedOakLogs, ok := registry.PlacementAxis["minecraft:stripped_oak_log"]
	if !ok {
		t.Fatal("缺少去皮橡木原木的 axis 状态表")
	}
	const x, y, z = 8, 100, 16
	f30InteractPlace(t, instance, x, y, z, oakLogs[0]) // axis=x
	f30InteractStand(player, x, y, z, 0, 0)
	f30InteractHold(t, player, "minecraft:iron_axe")
	slot := player.selectedHotbarSlot()
	f30InteractUse(player, x, y, z, 1)
	if got := w.BlockAt(x, y, z); got != strippedOakLogs[0] {
		t.Fatalf("去皮后方块 = %d, want %d（stripped_oak_log axis=x）", got, strippedOakLogs[0])
	}
	if held := player.inventory.Get(slot); held.Damage != 1 {
		t.Fatalf("去皮后斧头 damage = %d, want 1", held.Damage)
	}

	bamboo, ok := registry.PlacementAxis["minecraft:bamboo_block"]
	if !ok {
		t.Fatal("缺少竹块的 axis 状态表")
	}
	strippedBamboo, ok := registry.PlacementAxis["minecraft:stripped_bamboo_block"]
	if !ok {
		t.Fatal("缺少去皮竹块的 axis 状态表")
	}
	f30InteractPlace(t, instance, x, y, z, bamboo[2]) // axis=z
	f30InteractUse(player, x, y, z, 1)
	if got := w.BlockAt(x, y, z); got != strippedBamboo[2] {
		t.Fatalf("竹块去皮后 = %d, want %d（stripped_bamboo_block axis=z）", got, strippedBamboo[2])
	}

	// 创造模式：去皮生效但不损耗耐久。
	player.setGameMode(uint8(config.GameModeCreative))
	f30InteractPlace(t, instance, x, y, z, oakLogs[1]) // axis=y
	creativeAxe := f30InteractHold(t, player, "minecraft:iron_axe")
	f30InteractUse(player, x, y, z, 1)
	if got := w.BlockAt(x, y, z); got != strippedOakLogs[1] {
		t.Fatalf("创造模式去皮后 = %d, want %d（axis=y）", got, strippedOakLogs[1])
	}
	if held := player.inventory.Get(slot); held.ItemID != creativeAxe.ItemID || held.Damage != 0 {
		t.Fatalf("创造模式斧头 = %+v, want damage=0", held)
	}

	// 非斧物品不去皮。
	player.setGameMode(uint8(config.GameModeSurvival))
	f30InteractPlace(t, instance, x, y, z, oakLogs[1])
	f30InteractStand(player, x, y, z, 0, 0)
	f30InteractHold(t, player, "minecraft:iron_shovel")
	f30InteractUse(player, x, y, z, 1)
	if got := w.BlockAt(x, y, z); got != oakLogs[1] {
		t.Fatalf("非斧交互后 = %d, want %d（原木不变）", got, oakLogs[1])
	}
}

// TestF30InteractShovelSnowLayer 验证锹削低雪层：每次减少一层、最后一层
// 直接移除且不掉落雪球、每次损耗 1 点耐久；创造模式不损耗，点击底面不生效。
//
// 原版依据：ShovelItem.useOn 的 SNOW 分支把 layers 减 1（到 0 时改成空气），
// 播放 block.snow.break；该路径不调用 dropResources。
func TestF30InteractShovelSnowLayer(t *testing.T) {
	instance := newHopperTestServer(t)
	player := f30InteractNewPlayer(t, instance, "F30InteractSnow")
	w := instance.testWorld()
	const x, y, z = 8, 100, 20
	base, ok := snowLayerState(3)
	if !ok {
		t.Fatal("缺少 3 层雪层状态")
	}
	f30InteractPlace(t, instance, x, y, z, base)
	f30InteractStand(player, x, y, z, 0, 0)
	shovel := f30InteractHold(t, player, "minecraft:iron_shovel")
	slot := player.selectedHotbarSlot()

	for want := 2; want >= 1; want-- {
		f30InteractUse(player, x, y, z, 1)
		layers, isSnow := snowLayerCount(w.BlockAt(x, y, z))
		if !isSnow || layers != want {
			t.Fatalf("锹削后雪层 = %d（isSnow=%v）, want %d", layers, isSnow, want)
		}
	}
	f30InteractUse(player, x, y, z, 1)
	if got := w.BlockAt(x, y, z); got != world.AirBlock {
		t.Fatalf("最后一层削除后 = %d, want 空气", got)
	}
	if held := player.inventory.Get(slot); held.ItemID != shovel.ItemID || held.Damage != 3 {
		t.Fatalf("削雪后锹 = %+v, want 未消耗且 damage=3", held)
	}
	if snowballs := f30InteractDroppedCount(instance, "minecraft:snowball"); snowballs != 0 {
		t.Fatalf("锹削雪层产生雪球掉落 = %d, want 0", snowballs)
	}

	// 创造模式：削层仍生效，但不损耗耐久。
	player.setGameMode(uint8(config.GameModeCreative))
	creativeBase, ok := snowLayerState(1)
	if !ok {
		t.Fatal("缺少 1 层雪层状态")
	}
	f30InteractPlace(t, instance, x, y, z, creativeBase)
	creativeShovel := f30InteractHold(t, player, "minecraft:iron_shovel")
	f30InteractUse(player, x, y, z, 1)
	if got := w.BlockAt(x, y, z); got != world.AirBlock {
		t.Fatalf("创造模式削层后 = %d, want 空气", got)
	}
	if held := player.inventory.Get(slot); held.ItemID != creativeShovel.ItemID || held.Damage != 0 {
		t.Fatalf("创造模式锹 = %+v, want damage=0", held)
	}

	// 点击底面：原版 ShovelItem.useOn 直接 PASS，雪层保持不变。
	player.setGameMode(uint8(config.GameModeSurvival))
	keep, ok := snowLayerState(2)
	if !ok {
		t.Fatal("缺少 2 层雪层状态")
	}
	const downX, downY, downZ = 9, 100, 20
	f30InteractPlace(t, instance, downX, downY, downZ, keep)
	f30InteractStand(player, downX, downY, downZ, 0, 0)
	f30InteractHold(t, player, "minecraft:iron_shovel")
	f30InteractUse(player, downX, downY, downZ, 0)
	if got := w.BlockAt(downX, downY, downZ); got != keep {
		t.Fatalf("点击底面后雪层 = %d, want %d（不应削层）", got, keep)
	}
}

// TestF30InteractShovelFlatten 验证锹整平：草方块→土径，泥土类→耕地；
// 上方被占用时不生效；创造模式不损耗耐久。
//
// 原版依据：ShovelItem.useOn 的 FLATTENABLES 表 + 目标上方必须为空气，
// 播放 item.shovel.flatten。
func TestF30InteractShovelFlatten(t *testing.T) {
	instance := newHopperTestServer(t)
	player := f30InteractNewPlayer(t, instance, "F30InteractFlatten")
	w := instance.testWorld()
	const x, y, z = 8, 100, 24
	grass := f30InteractState(t, "minecraft:grass_block")
	dirt := f30InteractState(t, "minecraft:dirt")
	path := f30InteractState(t, "minecraft:dirt_path")
	farmland := f30InteractState(t, "minecraft:farmland")

	f30InteractPlace(t, instance, x, y, z, grass)
	f30InteractPlace(t, instance, x, y+1, z, world.AirBlock)
	f30InteractStand(player, x, y, z, 0, 0)
	shovel := f30InteractHold(t, player, "minecraft:iron_shovel")
	slot := player.selectedHotbarSlot()
	f30InteractUse(player, x, y, z, 1)
	if got := w.BlockAt(x, y, z); got != path {
		t.Fatalf("草方块整平后 = %d, want %d（dirt_path）", got, path)
	}
	if held := player.inventory.Get(slot); held.ItemID != shovel.ItemID || held.Damage != 1 {
		t.Fatalf("整平后锹 = %+v, want damage=1", held)
	}

	// 泥土 → 耕地。
	f30InteractPlace(t, instance, x, y, z, dirt)
	f30InteractPlace(t, instance, x, y+1, z, world.AirBlock)
	f30InteractUse(player, x, y, z, 1)
	if got := w.BlockAt(x, y, z); got != farmland {
		t.Fatalf("泥土整平后 = %d, want %d（farmland）", got, farmland)
	}

	// 上方被占用：草方块保持不变，且不额外损耗耐久。
	f30InteractPlace(t, instance, x, y, z, grass)
	f30InteractPlace(t, instance, x, y+1, z, world.StoneBlock)
	f30InteractUse(player, x, y, z, 1)
	if got := w.BlockAt(x, y, z); got != grass {
		t.Fatalf("上方有方块时 = %d, want %d（草方块不变）", got, grass)
	}
	if held := player.inventory.Get(slot); held.Damage != 2 {
		t.Fatalf("不生效的整平损耗耐久：damage = %d, want 2", held.Damage)
	}

	// 创造模式：整平生效但不损耗耐久。
	player.setGameMode(uint8(config.GameModeCreative))
	f30InteractPlace(t, instance, x, y, z, dirt)
	f30InteractPlace(t, instance, x, y+1, z, world.AirBlock)
	creativeShovel := f30InteractHold(t, player, "minecraft:iron_shovel")
	f30InteractUse(player, x, y, z, 1)
	if got := w.BlockAt(x, y, z); got != farmland {
		t.Fatalf("创造模式整平后 = %d, want %d（farmland）", got, farmland)
	}
	if held := player.inventory.Get(slot); held.ItemID != creativeShovel.ItemID || held.Damage != 0 {
		t.Fatalf("创造模式锹 = %+v, want damage=0", held)
	}
}
