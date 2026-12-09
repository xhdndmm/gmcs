//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"io"
	"math"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 信标测试（实现范围与近似见 blocks.go 的信标段首说明）：
//   - 基座等级：1–4 层全部为基座方块（铁/金/钻石/绿宝石/下界合金块）才逐层生效，
//     缺格或非基座方块中断统计；
//   - 激活/失效：基座有效且信标上方能看见天空才生效，遮挡天空或拆掉基座即停止，
//     信标方块被替换/破坏后激活状态被清除；
//   - 效果范围：10+10×层数 格内的玩家获得该等级解锁的效果，范围外与异维度不受影响；
//   - 消耗：支付物品进入支付槽扣 1 个并立即激活；非支付物品被拒绝，基座无效时不扣。
//
// 客户端光束渲染（Beam）与原版 GUI 的按钮包不在验证范围（见 blocks.go 的已知限制）。

// beaconTestSpec 是信标测试的服务端与不接入网络的会话。
type beaconTestSpec struct {
	server *Server
	player *session
}

// newBeaconTestSpec 启动服务端并返回一个已加入但未接入网络的会话
// （可直接调用方块/窗口交互入口）。
func newBeaconTestSpec(t *testing.T) beaconTestSpec {
	t.Helper()
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { instance.closeWorlds() })
	return beaconTestSpec{server: instance, player: newBeaconPlayer(instance, "Beacon")}
}

// newBeaconPlayer 返回一个不接入网络的已加入会话（可接收效果与窗口数据包）。
func newBeaconPlayer(instance *Server, name string) *session {
	player := &session{server: instance, name: name, writer: io.Discard}
	player.joined.Store(true)
	return player
}

// beaconSpot 返回信标测试用的坐标：出生点附近地表上方 8 格
// （保证 4 层基座整体位于地形之上、且信标上方没有遮挡）。
func beaconSpot(t *testing.T, instance *Server) (int, int, int) {
	t.Helper()
	bx, _, bz := instance.spawnPositionFor(world.DimensionOverworld)
	x, z := int(math.Floor(bx))+4, int(math.Floor(bz))+4
	return x, instance.testWorld().SurfaceY(x, z) + 8, z
}

// placeBeaconPyramid 在 (x, y, z) 放置信标，并在其下方建造 layers 层基座方块
// （第 k 层为 (2k+1)² 的方块，与原版基座形状一致）。
func placeBeaconPyramid(t *testing.T, instance *Server, x, y, z, layers int, baseBlock string) {
	t.Helper()
	if layers > beaconMaxLevel {
		layers = beaconMaxLevel
	}
	for k := 1; k <= layers; k++ {
		for dx := -k; dx <= k; dx++ {
			for dz := -k; dz <= k; dz++ {
				placeBlockAt(t, instance, x+dx, y-k, z+dz, baseBlock)
			}
		}
	}
	placeBlockAt(t, instance, x, y, z, beaconBlockName)
}

// setBeaconLayer 把第 layer 层的整层方块换成 baseBlock（基座等级测试用）。
func setBeaconLayer(t *testing.T, instance *Server, x, y, z, layer int, baseBlock string) {
	t.Helper()
	for dx := -layer; dx <= layer; dx++ {
		for dz := -layer; dz <= layer; dz++ {
			placeBlockAt(t, instance, x+dx, y-layer, z+dz, baseBlock)
		}
	}
}

// removeBlockAt 把坐标清成空气。
func removeBlockAt(t *testing.T, instance *Server, x, y, z int) {
	t.Helper()
	if !instance.testWorld().SetBlock(x, y, z, world.AirBlock) {
		t.Fatalf("清除方块失败 (%d, %d, %d)", x, y, z)
	}
}

// beaconStateCount 返回运行时表中已激活信标的数量。
func beaconStateCount(instance *Server) int {
	instance.beaconMu.Lock()
	defer instance.beaconMu.Unlock()
	return len(instance.beacons)
}

// effectDurationOf 返回会话中某效果的剩余时长（tick）；不存在返回 0。
func effectDurationOf(player *session, id int32) int32 {
	player.stateMu.Lock()
	defer player.stateMu.Unlock()
	if id < 0 || id >= mobEffectCount || !player.effects[id].active {
		return 0
	}
	return player.effects[id].duration
}

// openBeaconWindowFor 以服务器侧容器状态打开信标窗口（不经过网络），
// 返回窗口状态，供点击路径直接使用。
func openBeaconWindowFor(t *testing.T, spec beaconTestSpec, x, y, z int) *containerState {
	t.Helper()
	def, ok := spec.server.containerDefs[beaconBlockName]
	if !ok {
		t.Fatal("信标容器定义缺失")
	}
	container := spec.server.registerViewer(world.DimensionOverworld, x, y, z, def, make([]item.Stack, def.Slots), spec.player)
	spec.player.setConnContainer(container)
	spec.player.windowID = 1
	spec.player.windowState = 0
	return container
}

// clickBeaconPaymentSlot 以光标物品左键点击信标支付槽。
func clickBeaconPaymentSlot(spec beaconTestSpec) {
	spec.server.handleContainerClick(spec.player, protocol.ContainerClick{
		WindowID:    spec.player.windowID,
		StateID:     spec.player.windowState,
		Slot:        beaconPaymentSlot,
		Mode:        protocol.ClickModePickup,
		MouseButton: 0,
	})
}

// TestBeaconContainerDefRegistered 验证信标以原版菜单类型注册窗口、只有 1 个支付槽，
// 且被标记为信标容器（支付槽过滤与激活钩子依赖该标记）。
func TestBeaconContainerDefRegistered(t *testing.T) {
	spec := newBeaconTestSpec(t)
	def, ok := spec.server.containerDefs[beaconBlockName]
	if !ok {
		t.Fatal("信标未注册为容器类型")
	}
	if !def.IsBeacon || def.Slots != 1 {
		t.Fatalf("信标容器定义 = %+v，want IsBeacon 且 1 个槽位", def)
	}
	wantMenu, ok := registry.StaticEntryID("minecraft:menu", "minecraft:beacon")
	if !ok {
		t.Fatal("缺少 minecraft:beacon 菜单类型")
	}
	if def.MenuType != wantMenu {
		t.Fatalf("菜单类型 = %d，want %d", def.MenuType, wantMenu)
	}
}

// TestBeaconBaseLevelCountsCompleteLayers 验证基座等级：逐层累计、缺格中断、
// 非基座方块中断。
func TestBeaconBaseLevelCountsCompleteLayers(t *testing.T) {
	spec := newBeaconTestSpec(t)
	w := spec.server.testWorld()
	x, y, z := beaconSpot(t, spec.server)
	placeBlockAt(t, spec.server, x, y, z, beaconBlockName)
	if level := beaconBaseLevel(w, x, y, z); level != 0 {
		t.Fatalf("没有基座时层数 = %d，want 0", level)
	}
	for k := 1; k <= beaconMaxLevel; k++ {
		setBeaconLayer(t, spec.server, x, y, z, k, "minecraft:iron_block")
		if level := beaconBaseLevel(w, x, y, z); level != k {
			t.Fatalf("建成 %d 层基座后层数 = %d，want %d", k, level, k)
		}
	}
	// 第 2 层缺一格：统计停在完整的第 1 层。
	placeBlockAt(t, spec.server, x+2, y-2, z, "minecraft:stone")
	if level := beaconBaseLevel(w, x, y, z); level != 1 {
		t.Fatalf("第 2 层缺格时层数 = %d，want 1", level)
	}
	// 恢复第 2 层，把第 1 层换成非基座方块：整座基座无效。
	setBeaconLayer(t, spec.server, x, y, z, 2, "minecraft:iron_block")
	placeBlockAt(t, spec.server, x-1, y-1, z+1, "minecraft:stone")
	if level := beaconBaseLevel(w, x, y, z); level != 0 {
		t.Fatalf("第 1 层含非基座方块时层数 = %d，want 0", level)
	}
}

// TestBeaconBaseAcceptsAllBaseBlocks 验证 5 种基座方块（铁/金/钻石/绿宝石/下界合金块）
// 都能构成有效基座。
func TestBeaconBaseAcceptsAllBaseBlocks(t *testing.T) {
	spec := newBeaconTestSpec(t)
	w := spec.server.testWorld()
	x, y, z := beaconSpot(t, spec.server)
	placeBlockAt(t, spec.server, x, y, z, beaconBlockName)
	for _, base := range []string{
		"minecraft:iron_block",
		"minecraft:gold_block",
		"minecraft:diamond_block",
		"minecraft:emerald_block",
		"minecraft:netherite_block",
	} {
		setBeaconLayer(t, spec.server, x, y, z, 1, base)
		if level := beaconBaseLevel(w, x, y, z); level != 1 {
			t.Fatalf("基座方块 %s 的层数 = %d，want 1", base, level)
		}
	}
}

// TestBeaconNeedsSkyAccessAndBase 验证激活条件：基座有效 + 天空可见；遮挡天空或
// 拆掉一层基座后失效，恢复后重新生效。
func TestBeaconNeedsSkyAccessAndBase(t *testing.T) {
	spec := newBeaconTestSpec(t)
	w := spec.server.testWorld()
	x, y, z := beaconSpot(t, spec.server)
	placeBeaconPyramid(t, spec.server, x, y, z, 4, "minecraft:iron_block")
	if levels, ok := beaconActiveLevels(w, x, y, z); !ok || levels != 4 {
		t.Fatalf("4 层基座 + 天空可见时 = (%d, %v)，want (4, true)", levels, ok)
	}
	// 信标正上方放石头：天空被遮挡。
	placeBlockAt(t, spec.server, x, y+1, z, "minecraft:stone")
	if levels, ok := beaconActiveLevels(w, x, y, z); ok {
		t.Fatalf("天空被遮挡时仍生效（层数 %d）", levels)
	}
	removeBlockAt(t, spec.server, x, y+1, z)
	if levels, ok := beaconActiveLevels(w, x, y, z); !ok || levels != 4 {
		t.Fatalf("移除遮挡后 = (%d, %v)，want (4, true)", levels, ok)
	}
	// 拆掉第 3 层的一格：基座不完整，信标失效。
	removeBlockAt(t, spec.server, x+3, y-3, z)
	if levels := beaconBaseLevel(w, x, y, z); levels != 2 {
		t.Fatalf("第 3 层缺格时层数 = %d，want 2", levels)
	}
}

// TestBeaconEffectsApplyWithinRange 验证效果范围与按等级解锁的效果集合：
// 范围外与异维度的玩家不受影响。
func TestBeaconEffectsApplyWithinRange(t *testing.T) {
	spec := newBeaconTestSpec(t)
	x, y, z := beaconSpot(t, spec.server)
	placeBeaconPyramid(t, spec.server, x, y, z, 2, "minecraft:iron_block")
	// 2 层基座的作用半径为 10+10×2 = 30 格。
	inside := spec.player
	inside.setPlayerPosition(float64(x)+29.5, float64(y), float64(z)+0.5, 0, 0)
	outside := newBeaconPlayer(spec.server, "Outside")
	outside.setPlayerPosition(float64(x)+31.5, float64(y), float64(z)+0.5, 0, 0)
	otherDim := newBeaconPlayer(spec.server, "Nether")
	otherDim.setPlayerPosition(float64(x)+0.5, float64(y), float64(z)+0.5, 0, 0)
	otherDim.setDimension(world.DimensionNether)

	spec.server.applyBeaconEffects([]*session{inside, outside, otherDim}, world.DimensionOverworld, [3]int{x, y, z}, 2)

	// 2 层基座解锁：速度/急迫/抗性/跳跃提升；力量需要 3 层。
	for _, effect := range []int32{registry.MobEffectSpeed, registry.MobEffectHaste, registry.MobEffectResistance, registry.MobEffectJumpBoost} {
		if !inside.hasEffect(effect) {
			t.Fatalf("范围内玩家缺少效果 %d", effect)
		}
		if level := inside.effectLevel(effect); level != 1 {
			t.Fatalf("效果 %d 的等级 = %d，want 1", effect, level)
		}
	}
	if inside.hasEffect(registry.MobEffectStrength) {
		t.Fatal("2 层基座不应提供力量")
	}
	if got := effectDurationOf(inside, registry.MobEffectSpeed); got != beaconEffectDuration(2) {
		t.Fatalf("效果时长 = %d，want %d", got, beaconEffectDuration(2))
	}
	if outside.hasEffect(registry.MobEffectSpeed) {
		t.Fatal("范围外玩家不应获得效果")
	}
	if otherDim.hasEffect(registry.MobEffectSpeed) {
		t.Fatal("异维度玩家不应获得效果")
	}

	// 3 层基座增加力量；1 层基座只有速度与急迫。
	placeBeaconPyramid(t, spec.server, x, y, z, 3, "minecraft:iron_block")
	spec.server.applyBeaconEffects([]*session{inside}, world.DimensionOverworld, [3]int{x, y, z}, 3)
	if !inside.hasEffect(registry.MobEffectStrength) {
		t.Fatal("3 层基座应提供力量")
	}
	weak := newBeaconPlayer(spec.server, "Weak")
	weak.setPlayerPosition(float64(x)+0.5, float64(y), float64(z)+0.5, 0, 0)
	spec.server.applyBeaconEffects([]*session{weak}, world.DimensionOverworld, [3]int{x, y, z}, 1)
	if !weak.hasEffect(registry.MobEffectSpeed) || !weak.hasEffect(registry.MobEffectHaste) {
		t.Fatal("1 层基座应提供速度与急迫")
	}
	if weak.hasEffect(registry.MobEffectResistance) || weak.hasEffect(registry.MobEffectJumpBoost) {
		t.Fatal("1 层基座不应提供抗性与跳跃提升")
	}
}

// TestBeaconTickReappliesAndStopsWhenInvalid 验证 80 tick 周期的效果刷新：
// 未激活时不施加，激活后按周期刷新，基座失效后停止，信标方块消失后清除激活状态。
func TestBeaconTickReappliesAndStopsWhenInvalid(t *testing.T) {
	spec := newBeaconTestSpec(t)
	x, y, z := beaconSpot(t, spec.server)
	placeBeaconPyramid(t, spec.server, x, y, z, 2, "minecraft:iron_block")
	player := spec.player
	player.setPlayerPosition(float64(x)+0.5, float64(y), float64(z)+0.5, 0, 0)
	players := []*session{player}

	// 没有支付物品（未登记激活）时不施加效果。
	spec.server.gameTicks.Store(beaconEffectInterval)
	spec.server.tickBeacons(players)
	if player.hasEffect(registry.MobEffectSpeed) {
		t.Fatal("未激活的信标不应施加效果")
	}

	if !spec.server.registerBeacon(world.DimensionOverworld, x, y, z) {
		t.Fatal("注册信标激活状态失败")
	}
	spec.server.tickBeacons(players)
	if !player.hasEffect(registry.MobEffectSpeed) {
		t.Fatal("激活的信标应在 80 tick 周期施加效果")
	}

	// 非周期 tick 不重复施加。
	player.clearEffects()
	spec.server.gameTicks.Store(beaconEffectInterval + 1)
	spec.server.tickBeacons(players)
	if player.hasEffect(registry.MobEffectSpeed) {
		t.Fatal("非 80 tick 周期不应施加效果")
	}

	// 拆掉一层基座：信标失效，不再施加效果。
	spec.server.gameTicks.Store(2 * beaconEffectInterval)
	removeBlockAt(t, spec.server, x+1, y-1, z)
	spec.server.tickBeacons(players)
	if player.hasEffect(registry.MobEffectSpeed) {
		t.Fatal("基座失效的信标不应施加效果")
	}
	if beaconStateCount(spec.server) != 1 {
		t.Fatal("基座失效不应清除激活状态（修好后继续生效）")
	}

	// 修好基座后恢复生效。
	placeBlockAt(t, spec.server, x+1, y-1, z, "minecraft:iron_block")
	spec.server.gameTicks.Store(3 * beaconEffectInterval)
	spec.server.tickBeacons(players)
	if !player.hasEffect(registry.MobEffectSpeed) {
		t.Fatal("基座修好后应继续施加效果")
	}

	// 信标方块被替换：激活状态被清除。
	player.clearEffects()
	placeBlockAt(t, spec.server, x, y, z, "minecraft:stone")
	spec.server.gameTicks.Store(4 * beaconEffectInterval)
	spec.server.tickBeacons(players)
	if player.hasEffect(registry.MobEffectSpeed) {
		t.Fatal("信标方块不存在时不应施加效果")
	}
	if beaconStateCount(spec.server) != 0 {
		t.Fatal("信标方块被替换后应清除激活状态")
	}
}

// TestBeaconPaymentSlotConsumesPayment 验证支付物品进入支付槽：只放入 1 个
// （原版支付槽堆叠上限 1）、扣 1 个、激活信标并立即施加效果。
func TestBeaconPaymentSlotConsumesPayment(t *testing.T) {
	spec := newBeaconTestSpec(t)
	x, y, z := beaconSpot(t, spec.server)
	placeBeaconPyramid(t, spec.server, x, y, z, 1, "minecraft:iron_block")
	spec.player.setPlayerPosition(float64(x)+0.5, float64(y)+1, float64(z)+0.5, 0, 0)
	container := openBeaconWindowFor(t, spec, x, y, z)

	spec.player.setCursor(testStack(t, "minecraft:iron_ingot", 3))
	clickBeaconPaymentSlot(spec)

	cursor := spec.player.getCursor()
	if name, ok := registry.ItemName(cursor.ItemID); !ok || name != "minecraft:iron_ingot" || cursor.Count != 2 {
		t.Fatalf("点击后光标 = %+v，want 2 个铁锭（1 个被扣除）", cursor)
	}
	container.mu.Lock()
	slot := container.slots[beaconPaymentSlot]
	container.mu.Unlock()
	if !slot.IsEmpty() {
		t.Fatalf("支付槽 = %+v，want 空（支付物品已被扣除）", slot)
	}
	if beaconStateCount(spec.server) != 1 {
		t.Fatal("支付后信标应被激活")
	}
	// 效果由 80 tick 周期施加（原版同样最多等 4 秒）。
	spec.server.gameTicks.Store(beaconEffectInterval)
	spec.server.tickBeacons([]*session{spec.player})
	for _, effect := range []int32{registry.MobEffectSpeed, registry.MobEffectHaste} {
		if !spec.player.hasEffect(effect) {
			t.Fatalf("激活后缺少效果 %d", effect)
		}
	}
	if spec.player.hasEffect(registry.MobEffectResistance) {
		t.Fatal("1 层基座不应提供抗性")
	}
	if got := effectDurationOf(spec.player, registry.MobEffectSpeed); got != beaconEffectDuration(1) {
		t.Fatalf("效果时长 = %d，want %d", got, beaconEffectDuration(1))
	}
}

// TestBeaconPaymentSlotRejectsNonPaymentItem 验证支付槽只接受 5 种支付物品：
// 其它物品不会被放入，也不会激活信标。
func TestBeaconPaymentSlotRejectsNonPaymentItem(t *testing.T) {
	spec := newBeaconTestSpec(t)
	x, y, z := beaconSpot(t, spec.server)
	placeBeaconPyramid(t, spec.server, x, y, z, 1, "minecraft:iron_block")
	spec.player.setPlayerPosition(float64(x)+0.5, float64(y)+1, float64(z)+0.5, 0, 0)
	container := openBeaconWindowFor(t, spec, x, y, z)

	spec.player.setCursor(testStack(t, "minecraft:stone", 2))
	clickBeaconPaymentSlot(spec)

	cursor := spec.player.getCursor()
	if name, ok := registry.ItemName(cursor.ItemID); !ok || name != "minecraft:stone" || cursor.Count != 2 {
		t.Fatalf("点击后光标 = %+v，want 2 个石头（被拒绝）", cursor)
	}
	container.mu.Lock()
	slot := container.slots[beaconPaymentSlot]
	container.mu.Unlock()
	if !slot.IsEmpty() {
		t.Fatalf("支付槽 = %+v，want 空（非支付物品被拒绝）", slot)
	}
	if beaconStateCount(spec.server) != 0 {
		t.Fatal("非法物品不应激活信标")
	}
	if spec.player.hasEffect(registry.MobEffectSpeed) {
		t.Fatal("非法物品不应施加效果")
	}
}

// TestBeaconPaymentWithInvalidBaseIsNotConsumed 验证基座无效时不扣除支付物品、
// 也不激活（原版的确认按钮同样只在基座有效时可用）。
func TestBeaconPaymentWithInvalidBaseIsNotConsumed(t *testing.T) {
	spec := newBeaconTestSpec(t)
	x, y, z := beaconSpot(t, spec.server)
	placeBlockAt(t, spec.server, x, y, z, beaconBlockName)
	spec.player.setPlayerPosition(float64(x)+0.5, float64(y)+1, float64(z)+0.5, 0, 0)
	container := openBeaconWindowFor(t, spec, x, y, z)

	spec.player.setCursor(testStack(t, "minecraft:emerald", 1))
	clickBeaconPaymentSlot(spec)

	cursor := spec.player.getCursor()
	if !cursor.IsEmpty() {
		t.Fatalf("光标 = %+v，want 空（物品已放入支付槽）", cursor)
	}
	container.mu.Lock()
	slot := container.slots[beaconPaymentSlot]
	container.mu.Unlock()
	if name, ok := registry.ItemName(slot.ItemID); !ok || name != "minecraft:emerald" || slot.Count != 1 {
		t.Fatalf("支付槽 = %+v，want 1 个绿宝石（未被扣除）", slot)
	}
	if beaconStateCount(spec.server) != 0 {
		t.Fatal("基座无效时不应激活信标")
	}
	if spec.player.hasEffect(registry.MobEffectSpeed) {
		t.Fatal("基座无效时不应施加效果")
	}
}
